// Package tokenomics builds deterministic, producer-backed token accounting reports.
package tokenomics

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/telemetry"
	"github.com/softwaresalt/GSD/internal/testgraph"
)

const (
	// ReportSchemaVersion is the tokenomics report wire version.
	ReportSchemaVersion = "1.0.0"
	defaultDurationTSV  = ".gsd/runtime/test-durations.tsv"
	maxProducerFileSize = 8 << 20
)

// ReportOptions scopes producer-backed tokenomics collection.
type ReportOptions struct {
	Workspace  string
	ShipmentID string
	Since      string
	Strict     bool
}

// TokenTotals is the aggregate token and cost evidence for one scope.
type TokenTotals struct {
	InputTokens       int     `json:"input_tokens"`
	CacheReadTokens   int     `json:"cache_read_tokens"`
	OutputTokens      int     `json:"output_tokens"`
	TotalTokens       int     `json:"total_tokens"`
	Turns             int     `json:"turns"`
	AICCost           float64 `json:"ai_cost"`
	ShaperTokensSaved int     `json:"shaper_tokens_saved"`
	ToonTokensSaved   int     `json:"toon_tokens_saved"`
	CacheHitRatio     float64 `json:"cache_hit_ratio"`
}

// ShipmentBilling is the single-count token ledger for one shipment.
type ShipmentBilling struct {
	TokenTotals
	ShipmentID      string                 `json:"shipment_id"`
	EvidenceClass   string                 `json:"evidence_class"`
	SessionAttempts int                    `json:"session_attempts"`
	EpochCount      int                    `json:"epoch_count"`
	StageBreakdown  map[string]TokenTotals `json:"stage_breakdown,omitempty"`
}

// TokenomicsReport is the deterministic result of BuildReport.
type TokenomicsReport struct {
	SchemaVersion  string            `json:"schema_version"`
	GeneratedAtUTC string            `json:"generated_at_utc"`
	LLMCalls       int               `json:"llm_calls"`
	Shipments      []ShipmentBilling `json:"shipments"`
	Totals         TokenTotals       `json:"totals"`
	SourcePaths    []string          `json:"source_paths,omitempty"`
}

// DurationRow contains nearest-rank package timing percentiles in milliseconds.
type DurationRow struct {
	Package     string  `json:"package"`
	P50Ms       float64 `json:"p50_ms"`
	P90Ms       float64 `json:"p90_ms"`
	P99Ms       float64 `json:"p99_ms"`
	SampleCount int     `json:"sample_count"`
}

// DurationExport describes the securely exported package-duration report.
type DurationExport struct {
	Path string        `json:"path"`
	Rows []DurationRow `json:"rows"`
}

type leaseAttempt struct {
	key       string
	shipment  string
	sessionID string
	number    int
	started   time.Time
	ended     time.Time
	usage     session.SessionUsage
}

type billingAccumulator struct {
	billing        ShipmentBilling
	hasExact       bool
	hasApprox      bool
	hasUnavailable bool
	epochs         []telemetry.TaskTelemetryEpoch
}

// BuildReport reads local producer records and bills every attributed session attempt once.
func BuildReport(ctx context.Context, opts ReportOptions) (TokenomicsReport, error) {
	if ctx == nil {
		return TokenomicsReport{}, fmt.Errorf("context is required")
	}
	if err := ctx.Err(); err != nil {
		return TokenomicsReport{}, err
	}
	workspace := strings.TrimSpace(opts.Workspace)
	if workspace == "" {
		workspace = "."
	}
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		return TokenomicsReport{}, fmt.Errorf("resolve workspace: %w", err)
	}
	since, err := parseSince(opts.Since)
	if err != nil {
		return TokenomicsReport{}, err
	}

	leases, leasePaths, err := loadLeases(ctx, wsAbs)
	if err != nil {
		return TokenomicsReport{}, fmt.Errorf("load session producers: %w", err)
	}
	jsonEpochs, jsonPaths, err := loadJSONLEpochs(ctx, wsAbs, opts.Strict)
	if err != nil {
		return TokenomicsReport{}, fmt.Errorf("load JSONL telemetry: %w", err)
	}
	sqliteBatch, err := telemetry.LoadFromSQLite(filepath.Join(wsAbs, ".gsd", "telemetry", "epochs.sqlite3"), opts.Strict, 100000)
	if err != nil {
		return TokenomicsReport{}, fmt.Errorf("load SQLite telemetry: %w", err)
	}
	epochs := deduplicateEpochs(append(jsonEpochs, sqliteBatch.Epochs...))
	paths := append(append(leasePaths, jsonPaths...), sqliteBatch.SourcePaths...)

	attempts := buildAttempts(leases, opts.ShipmentID, since)
	epochByAttempt := associateEpochs(epochs, attempts, since)
	accumulators := make(map[string]*billingAccumulator)
	seenAttempts := make(map[string]bool)
	for _, attempt := range attempts {
		if seenAttempts[attempt.key] {
			continue
		}
		seenAttempts[attempt.key] = true
		acc := accumulators[attempt.shipment]
		if acc == nil {
			acc = &billingAccumulator{billing: ShipmentBilling{
				ShipmentID:     attempt.shipment,
				StageBreakdown: make(map[string]TokenTotals),
			}}
			accumulators[attempt.shipment] = acc
		}
		acc.billing.SessionAttempts++
		matched := epochByAttempt[attempt.key]
		acc.epochs = append(acc.epochs, matched...)
		switch attempt.usage.EvidenceClass {
		case session.EvidenceExact:
			addSessionUsage(&acc.billing.TokenTotals, attempt.usage)
			acc.hasExact = true
		case session.EvidenceApproximate:
			addSessionUsage(&acc.billing.TokenTotals, attempt.usage)
			acc.hasApprox = true
		default:
			fallback := sumLeafEpochUsage(matched)
			addTotals(&acc.billing.TokenTotals, fallback)
			if fallback.TotalTokens > 0 {
				acc.hasApprox = true
			} else {
				acc.hasUnavailable = true
			}
		}
	}

	if err := addSavings(ctx, wsAbs, accumulators, since, opts.ShipmentID); err != nil {
		return TokenomicsReport{}, fmt.Errorf("load savings producers: %w", err)
	}
	shipmentIDs := make([]string, 0, len(accumulators))
	for id := range accumulators {
		shipmentIDs = append(shipmentIDs, id)
	}
	sort.Strings(shipmentIDs)
	report := TokenomicsReport{
		SchemaVersion:  ReportSchemaVersion,
		GeneratedAtUTC: time.Now().UTC().Format(time.RFC3339),
		LLMCalls:       0,
		Shipments:      make([]ShipmentBilling, 0, len(shipmentIDs)),
		SourcePaths:    uniqueStrings(paths),
	}
	for _, shipmentID := range shipmentIDs {
		acc := accumulators[shipmentID]
		seenEpochs := make(map[string]bool)
		for _, epoch := range acc.epochs {
			if seenEpochs[epoch.EpochID] {
				continue
			}
			seenEpochs[epoch.EpochID] = true
			acc.billing.EpochCount++
			stage := epoch.PrimaryStage
			if stage == "" {
				stage = "unknown"
			}
			totals := acc.billing.StageBreakdown[stage]
			addEpochUsage(&totals, epoch)
			acc.billing.StageBreakdown[stage] = totals
		}
		acc.billing.EvidenceClass = evidenceClass(acc.hasExact, acc.hasApprox, acc.hasUnavailable)
		acc.billing.CacheHitRatio = cacheHitRatio(acc.billing.TokenTotals)
		report.Shipments = append(report.Shipments, acc.billing)
		addTotals(&report.Totals, acc.billing.TokenTotals)
	}
	report.Totals.CacheHitRatio = cacheHitRatio(report.Totals)
	return report, nil
}

func parseSince(raw string) (time.Time, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return time.Time{}, nil
	}
	value, err := time.Parse(time.RFC3339, raw)
	if err != nil {
		value, err = time.Parse(time.RFC3339Nano, raw)
	}
	if err != nil {
		return time.Time{}, fmt.Errorf("invalid --since %q: %w", raw, err)
	}
	return value, nil
}

func loadLeases(ctx context.Context, workspace string) ([]session.Lease, []string, error) {
	dirRel := filepath.Join(".gsd", "runtime", "sessions")
	entries, err := readRootedDir(workspace, dirRel)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var leases []session.Lease
	var paths []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		path := filepath.Join(workspace, dirRel, entry.Name())
		raw, err := readBoundedRegular(workspace, path)
		if err != nil {
			return nil, nil, err
		}
		var lease session.Lease
		if err := json.Unmarshal(raw, &lease); err != nil {
			return nil, nil, fmt.Errorf("%s: %w", path, err)
		}
		leases = append(leases, lease)
		paths = append(paths, path)
	}
	return leases, paths, nil
}

func loadJSONLEpochs(ctx context.Context, workspace string, strict bool) ([]telemetry.TaskTelemetryEpoch, []string, error) {
	dirRel := filepath.Join(".gsd", "telemetry", "epochs")
	entries, err := readRootedDir(workspace, dirRel)
	if os.IsNotExist(err) {
		return nil, nil, nil
	}
	if err != nil {
		return nil, nil, err
	}
	var epochs []telemetry.TaskTelemetryEpoch
	var paths []string
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return nil, nil, err
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".jsonl") {
			continue
		}
		path := filepath.Join(workspace, dirRel, entry.Name())
		raw, err := readBoundedRegular(workspace, path)
		if err != nil {
			return nil, nil, err
		}
		for _, line := range strings.Split(string(raw), "\n") {
			line = strings.TrimSpace(line)
			if line == "" {
				continue
			}
			epoch, parseErr := telemetry.EpochFromJSON(line)
			if parseErr != nil {
				if strict {
					return nil, nil, fmt.Errorf("%s: %w", path, parseErr)
				}
				continue
			}
			epochs = append(epochs, epoch)
		}
		paths = append(paths, path)
	}
	return epochs, paths, nil
}

func readBoundedRegular(workspace, path string) ([]byte, error) {
	raw, _, err := readBoundedRegularInfo(workspace, path)
	return raw, err
}

func readBoundedRegularInfo(workspace, path string) ([]byte, os.FileInfo, error) {
	raw, info, err := safefs.ReadContainedReviewFile(workspace, path, maxProducerFileSize)
	if err != nil {
		return nil, nil, err
	}
	if !utf8.Valid(raw) {
		return nil, info, fmt.Errorf("%s is not valid UTF-8", path)
	}
	return raw, info, nil
}

func readRootedDir(workspace, rel string) ([]os.DirEntry, error) {
	dir, closeDir, err := openRootedDir(workspace, rel, false)
	if err != nil {
		return nil, err
	}
	defer closeDir()
	handle, err := dir.Open(".")
	if err != nil {
		return nil, err
	}
	defer func() { _ = handle.Close() }()
	return handle.ReadDir(-1)
}

func openRootedDir(workspace, rel string, create bool) (*os.Root, func(), error) {
	root, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, nil, err
	}
	roots := []*os.Root{root}
	closeAll := func() {
		for i := len(roots) - 1; i >= 0; i-- {
			_ = roots[i].Close()
		}
	}
	current := root
	clean := filepath.Clean(rel)
	if filepath.IsAbs(clean) || clean == ".." || strings.HasPrefix(clean, ".."+string(filepath.Separator)) {
		closeAll()
		return nil, nil, fmt.Errorf("%w: directory escapes workspace", safefs.ErrPathEscape)
	}
	if clean == "." {
		return current, closeAll, nil
	}
	for _, segment := range strings.Split(clean, string(filepath.Separator)) {
		before, statErr := current.Lstat(segment)
		if errors.Is(statErr, fs.ErrNotExist) && create {
			if err := current.Mkdir(segment, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
				closeAll()
				return nil, nil, err
			}
			before, statErr = current.Lstat(segment)
		}
		if statErr != nil {
			closeAll()
			return nil, nil, statErr
		}
		if !before.IsDir() || before.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			closeAll()
			return nil, nil, fmt.Errorf("%w: ancestor %s is not a regular directory", safefs.ErrPathEscape, segment)
		}
		next, err := current.OpenRoot(segment)
		if err != nil {
			closeAll()
			return nil, nil, err
		}
		after, err := next.Stat(".")
		if err != nil || !os.SameFile(before, after) {
			_ = next.Close()
			closeAll()
			return nil, nil, fmt.Errorf("%w: ancestor %s changed during lookup", safefs.ErrPathEscape, segment)
		}
		roots = append(roots, next)
		current = next
	}
	return current, closeAll, nil
}

func writeRootedFile(workspace, rel string, data []byte, perm fs.FileMode) error {
	clean := filepath.Clean(rel)
	leaf := filepath.Base(clean)
	parentRel := filepath.Dir(clean)
	parent, closeParent, err := openRootedDir(workspace, parentRel, true)
	if err != nil {
		return err
	}
	defer closeParent()

	existing, err := parent.Lstat(leaf)
	flags := os.O_WRONLY | os.O_CREATE | os.O_EXCL
	if err == nil {
		if !existing.Mode().IsRegular() || existing.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return fmt.Errorf("%w: destination %s is not a regular file", safefs.ErrPathEscape, leaf)
		}
		flags = os.O_WRONLY
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	file, err := parent.OpenFile(leaf, flags, perm)
	if err != nil {
		return err
	}
	defer func() { _ = file.Close() }()
	if err := safefs.InspectRegularSingleLinkFile(file); err != nil {
		return err
	}
	opened, err := file.Stat()
	if err != nil {
		return err
	}
	if existing != nil && !os.SameFile(existing, opened) {
		return fmt.Errorf("%w: destination %s changed during open", safefs.ErrPathEscape, leaf)
	}
	if err := file.Truncate(0); err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	current, err := parent.Lstat(leaf)
	if err != nil || !os.SameFile(opened, current) || current.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return fmt.Errorf("%w: destination %s changed during write", safefs.ErrPathEscape, leaf)
	}
	return nil
}

func deduplicateEpochs(epochs []telemetry.TaskTelemetryEpoch) []telemetry.TaskTelemetryEpoch {
	byID := make(map[string]telemetry.TaskTelemetryEpoch, len(epochs))
	order := make([]string, 0, len(epochs))
	for _, epoch := range epochs {
		key := epoch.EpochID
		if key == "" {
			key = epoch.TaskID + "\x00" + epoch.StartedAt + "\x00" + epoch.Subagent
		}
		if _, exists := byID[key]; exists {
			continue
		}
		byID[key] = epoch
		order = append(order, key)
	}
	result := make([]telemetry.TaskTelemetryEpoch, 0, len(order))
	for _, key := range order {
		result = append(result, byID[key])
	}
	return result
}

func buildAttempts(leases []session.Lease, shipmentFilter string, since time.Time) []leaseAttempt {
	var result []leaseAttempt
	for _, lease := range leases {
		if shipmentFilter != "" && lease.ShipmentID != shipmentFilter {
			continue
		}
		seen := make(map[string]leaseAttempt)
		for _, record := range lease.History {
			attempt := leaseAttempt{
				shipment:  lease.ShipmentID,
				sessionID: record.SessionID,
				number:    record.Attempt,
				started:   parseTime(record.StartedAtUTC),
				ended:     parseTime(record.ArchivedAtUTC),
				usage:     record.Usage,
			}
			attempt.key = attemptKey(attempt.sessionID, attempt.number)
			if !since.IsZero() && !attempt.started.IsZero() && attempt.started.Before(since) {
				continue
			}
			seen[attempt.key] = attempt
		}
		current := leaseAttempt{
			shipment:  lease.ShipmentID,
			sessionID: lease.SessionID,
			number:    lease.Attempt,
			started:   parseTime(lease.StartedAtUTC),
			ended:     parseTime(lease.ClosedAtUTC),
			usage:     lease.Usage,
		}
		if current.ended.IsZero() {
			current.ended = parseTime(lease.UpdatedAtUTC)
		}
		current.key = attemptKey(current.sessionID, current.number)
		if since.IsZero() || current.started.IsZero() || !current.started.Before(since) {
			seen[current.key] = current
		}
		keys := make([]string, 0, len(seen))
		for key := range seen {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		for _, key := range keys {
			result = append(result, seen[key])
		}
	}
	return result
}

func attemptKey(sessionID string, attempt int) string {
	return strings.TrimSpace(sessionID) + "\x00" + strconv.Itoa(attempt)
}

func associateEpochs(epochs []telemetry.TaskTelemetryEpoch, attempts []leaseAttempt, since time.Time) map[string][]telemetry.TaskTelemetryEpoch {
	result := make(map[string][]telemetry.TaskTelemetryEpoch)
	for _, epoch := range epochs {
		started := parseTime(epoch.StartedAt)
		if !since.IsZero() && !started.IsZero() && started.Before(since) {
			continue
		}
		primaryMatched := false
		for _, attempt := range attempts {
			if epoch.SessionID != "" && epoch.SessionAttempt > 0 &&
				epoch.SessionID == attempt.sessionID && epoch.SessionAttempt == attempt.number {
				result[attempt.key] = append(result[attempt.key], epoch)
				primaryMatched = true
			}
		}
		if primaryMatched || epoch.SessionID != "" || epoch.SessionAttempt != 0 {
			continue
		}
		var candidates []leaseAttempt
		for _, attempt := range attempts {
			if epoch.ShipmentID != "" && epoch.ShipmentID != attempt.shipment {
				continue
			}
			if started.IsZero() || attempt.started.IsZero() || started.Before(attempt.started) {
				continue
			}
			if !attempt.ended.IsZero() && started.After(attempt.ended) {
				continue
			}
			candidates = append(candidates, attempt)
		}
		if len(candidates) == 1 {
			result[candidates[0].key] = append(result[candidates[0].key], epoch)
		}
	}
	return result
}

func parseTime(raw string) time.Time {
	parsed, err := time.Parse(time.RFC3339Nano, strings.TrimSpace(raw))
	if err != nil {
		return time.Time{}
	}
	return parsed
}

func sumLeafEpochUsage(epochs []telemetry.TaskTelemetryEpoch) TokenTotals {
	var totals TokenTotals
	for _, epoch := range epochs {
		if epoch.Subagent == "_Orchestrator" {
			continue
		}
		addEpochUsage(&totals, epoch)
	}
	return totals
}

func addSessionUsage(dst *TokenTotals, usage session.SessionUsage) {
	dst.InputTokens += usage.InputTokens
	dst.CacheReadTokens += usage.CacheReadTokens
	dst.OutputTokens += usage.OutputTokens
	dst.TotalTokens += usage.InputTokens + usage.CacheReadTokens + usage.OutputTokens
	dst.Turns += usage.Turns
	dst.AICCost += usage.AICCost
}

func addEpochUsage(dst *TokenTotals, epoch telemetry.TaskTelemetryEpoch) {
	usage := epoch.TokenUsage
	if usage.InputTokens != nil {
		dst.InputTokens += *usage.InputTokens
	}
	if usage.CachedTokens != nil {
		dst.CacheReadTokens += *usage.CachedTokens
	}
	if usage.OutputTokens != nil {
		dst.OutputTokens += *usage.OutputTokens
	}
	if usage.TotalTokens != nil {
		dst.TotalTokens += *usage.TotalTokens
	} else {
		if usage.InputTokens != nil {
			dst.TotalTokens += *usage.InputTokens
		}
		if usage.OutputTokens != nil {
			dst.TotalTokens += *usage.OutputTokens
		}
		if usage.CachedTokens != nil {
			dst.TotalTokens += *usage.CachedTokens
		}
	}
}

func addTotals(dst *TokenTotals, src TokenTotals) {
	dst.InputTokens += src.InputTokens
	dst.CacheReadTokens += src.CacheReadTokens
	dst.OutputTokens += src.OutputTokens
	dst.TotalTokens += src.TotalTokens
	dst.Turns += src.Turns
	dst.AICCost += src.AICCost
	dst.ShaperTokensSaved += src.ShaperTokensSaved
	dst.ToonTokensSaved += src.ToonTokensSaved
}

func cacheHitRatio(totals TokenTotals) float64 {
	input := totals.InputTokens + totals.CacheReadTokens
	if input == 0 {
		return 0
	}
	return float64(totals.CacheReadTokens) / float64(input)
}

func evidenceClass(hasExact, hasApprox, hasUnavailable bool) string {
	if hasUnavailable && !hasExact && !hasApprox {
		return session.EvidenceUnavailable
	}
	if hasApprox || hasUnavailable {
		return session.EvidenceApproximate
	}
	if hasExact {
		return session.EvidenceExact
	}
	return session.EvidenceUnavailable
}

func addSavings(ctx context.Context, workspace string, accumulators map[string]*billingAccumulator, since time.Time, shipmentFilter string) error {
	roots := []string{
		filepath.Join(".gsd", "runtime", "receipts", "tasks"),
		filepath.Join(".gsd", "runtime", "receipts", "pre-pr"),
	}
	for _, relRoot := range roots {
		entries, err := readRootedDir(workspace, relRoot)
		if errors.Is(err, fs.ErrNotExist) {
			continue
		}
		if err != nil {
			return err
		}
		for _, entry := range entries {
			if ctx.Err() != nil || entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
				if err := ctx.Err(); err != nil {
					return err
				}
				continue
			}
			path := filepath.Join(workspace, relRoot, entry.Name())
			raw, info, err := readBoundedRegularInfo(workspace, path)
			if err != nil {
				return err
			}
			if info.ModTime().Before(since) {
				continue
			}
			var value any
			if json.Unmarshal(raw, &value) != nil {
				continue
			}
			shipmentID, found := receiptShipment(value)
			if !found {
				if len(accumulators) == 1 {
					for id := range accumulators {
						shipmentID = id
					}
				} else {
					continue
				}
			}
			if shipmentFilter != "" && shipmentID != shipmentFilter {
				continue
			}
			acc := accumulators[shipmentID]
			if acc == nil {
				continue
			}
			shaper, toon := extractSavings(value)
			acc.billing.ShaperTokensSaved += maxInt(shaper, 0)
			acc.billing.ToonTokensSaved += maxInt(toon, 0)
		}
	}
	return nil
}

func receiptShipment(value any) (string, bool) {
	object, ok := value.(map[string]any)
	if !ok {
		return "", false
	}
	for _, key := range []string{"shipment_id", "shipment", "shipmentId"} {
		if raw, ok := object[key].(string); ok && strings.TrimSpace(raw) != "" {
			return strings.TrimSpace(raw), true
		}
	}
	return "", false
}

func extractSavings(value any) (int, int) {
	object, ok := value.(map[string]any)
	if !ok {
		return 0, 0
	}
	var shaper, toon int
	for _, key := range sortedKeys(object) {
		child := object[key]
		switch strings.ToLower(key) {
		case "shaper_tokens_saved":
			shaper = firstNonNegativeInt(shaper, child)
		case "toon_tokens_saved":
			toon = firstNonNegativeInt(toon, child)
		case "shaper":
			s, _ := extractSavings(child)
			shaper = firstNonNegativeInt(shaper, s)
		case "toon":
			_, t := extractSavings(child)
			toon = firstNonNegativeInt(toon, t)
		}
		switch nested := child.(type) {
		case map[string]any:
			s, t := extractSavings(nested)
			shaper = firstNonNegativeInt(shaper, s)
			toon = firstNonNegativeInt(toon, t)
		case []any:
			for _, item := range nested {
				s, t := extractSavings(item)
				shaper = firstNonNegativeInt(shaper, s)
				toon = firstNonNegativeInt(toon, t)
			}
		}
	}
	return shaper, toon
}

func firstNonNegativeInt(current int, value any) int {
	if current > 0 {
		return current
	}
	number, ok := value.(float64)
	if ok && number >= 0 && number == float64(int(number)) {
		return int(number)
	}
	integer, ok := value.(int)
	if ok && integer >= 0 {
		return integer
	}
	return current
}

func maxInt(left, right int) int {
	if left > right {
		return left
	}
	return right
}

func sortedKeys(object map[string]any) []string {
	keys := make([]string, 0, len(object))
	for key := range object {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	return keys
}

func uniqueStrings(values []string) []string {
	seen := make(map[string]bool, len(values))
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value == "" || seen[value] {
			continue
		}
		seen[value] = true
		result = append(result, value)
	}
	sort.Strings(result)
	return result
}

// ExportDurationTSV writes nearest-rank package P50/P90/P99 samples from completed graph runs.
func ExportDurationTSV(ctx context.Context, workspace, outRelPath string) (DurationExport, error) {
	if ctx == nil {
		return DurationExport{}, fmt.Errorf("context is required")
	}
	if err := ctx.Err(); err != nil {
		return DurationExport{}, err
	}
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		return DurationExport{}, fmt.Errorf("resolve workspace: %w", err)
	}
	rel := filepath.Clean(filepath.FromSlash(strings.TrimSpace(outRelPath)))
	if rel == "." || rel == "" {
		rel = filepath.FromSlash(defaultDurationTSV)
	}
	if filepath.IsAbs(rel) || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return DurationExport{}, fmt.Errorf("duration TSV path must remain inside workspace: %q", outRelPath)
	}
	target := filepath.Join(wsAbs, rel)
	inside, err := filepath.Rel(wsAbs, target)
	if err != nil || inside == ".." || strings.HasPrefix(inside, ".."+string(filepath.Separator)) {
		return DurationExport{}, fmt.Errorf("duration TSV path escapes workspace")
	}

	graphDirRel := filepath.Join(".gsd", "test-graphs")
	entries, err := readRootedDir(wsAbs, graphDirRel)
	if err != nil && !os.IsNotExist(err) {
		return DurationExport{}, fmt.Errorf("read test graphs: %w", err)
	}
	samples := make(map[string][]float64)
	for _, entry := range entries {
		if err := ctx.Err(); err != nil {
			return DurationExport{}, err
		}
		if entry.IsDir() || !strings.HasSuffix(strings.ToLower(entry.Name()), ".json") {
			continue
		}
		path := filepath.Join(wsAbs, graphDirRel, entry.Name())
		raw, err := readBoundedRegular(wsAbs, path)
		if err != nil {
			return DurationExport{}, err
		}
		var graph testgraph.Graph
		if err := json.Unmarshal(raw, &graph); err != nil {
			return DurationExport{}, fmt.Errorf("decode %s: %w", path, err)
		}
		for _, run := range graph.ExecutionLog {
			if run.TimedOut || (!run.Completed && len(run.PackageDurationsMs) == 0) {
				continue
			}
			for nodeID, duration := range run.PackageDurationsMs {
				if duration < 0 {
					continue
				}
				pkg := nodeID
				if node, ok := graph.Nodes[nodeID]; ok && node.ImportPath != "" {
					pkg = node.ImportPath
					if nodeID == "." && graph.ModulePath != "" {
						pkg = graph.ModulePath
					}
				}
				samples[pkg] = append(samples[pkg], duration)
			}
		}
	}

	packages := make([]string, 0, len(samples))
	for pkg := range samples {
		packages = append(packages, pkg)
	}
	sort.Strings(packages)
	rows := make([]DurationRow, 0, len(packages))
	var output strings.Builder
	output.WriteString("package\tp50_ms\tp90_ms\tp99_ms\tsamples\n")
	for _, pkg := range packages {
		values := samples[pkg]
		sort.Float64s(values)
		row := DurationRow{
			Package:     pkg,
			P50Ms:       nearestRank(values, 50),
			P90Ms:       nearestRank(values, 90),
			P99Ms:       nearestRank(values, 99),
			SampleCount: len(values),
		}
		rows = append(rows, row)
		fmt.Fprintf(&output, "%s\t%s\t%s\t%s\t%d\n",
			pkg,
			strconv.FormatFloat(row.P50Ms, 'f', 3, 64),
			strconv.FormatFloat(row.P90Ms, 'f', 3, 64),
			strconv.FormatFloat(row.P99Ms, 'f', 3, 64),
			row.SampleCount,
		)
	}
	if err := writeRootedFile(wsAbs, rel, []byte(output.String()), 0o600); err != nil {
		return DurationExport{}, fmt.Errorf("write duration TSV: %w", err)
	}
	return DurationExport{Path: target, Rows: rows}, nil
}

func nearestRank(samples []float64, percentile int) float64 {
	if len(samples) == 0 {
		return 0
	}
	index := (percentile*len(samples)+99)/100 - 1
	if index < 0 {
		index = 0
	}
	if index >= len(samples) {
		index = len(samples) - 1
	}
	return samples[index]
}
