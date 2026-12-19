package session

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"log/slog"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	briefRelPath      = `.gsd/runtime/shipment-brief.md`
	maxBriefBytes     = 1280
	maxBriefTokens    = 320
	defaultSessionID  = "session-lease-capability-health"
	defaultPhaseID    = "shipment"
	defaultIndexToken = "workspace-local"
)

// BriefOptions carries optional compact previews for a shipment brief.
type BriefOptions struct {
	ShipmentID string   `json:"shipment_id,omitempty"`
	Tasks      []string `json:"tasks,omitempty"`
	Roots      []string `json:"roots,omitempty"`
	Packages   []string `json:"packages,omitempty"`
}

// EmitBriefOptions identifies the lease whose brief is being emitted.
type EmitBriefOptions struct {
	ShipmentID string
	Force      bool
	Brief      BriefOptions
}

// BriefResult describes the deterministic brief file projection.
type BriefResult struct {
	Path      string `json:"path"`
	Content   string `json:"-"`
	Tokens    int    `json:"tokens"`
	Emitted   bool   `json:"emitted"`
	Skipped   bool   `json:"skipped,omitempty"`
	Recovered bool   `json:"recovered,omitempty"`
	Warning   string `json:"warning,omitempty"`
}

// CapabilityStatus is the compact R6.1 health projection state.
type CapabilityStatus string

// Capability health states.
const (
	CapabilityReady       CapabilityStatus = "READY"
	CapabilityDegraded    CapabilityStatus = "DEGRADED"
	CapabilityUnavailable CapabilityStatus = "UNAVAILABLE"
)

// CapabilityHealthOptions identifies the exact cache generation to project.
type CapabilityHealthOptions struct {
	SessionID           string
	PhaseID             string
	Phase               string
	IndexFreshnessToken string
}

// CapabilityHealth is the unified engram and kbdb projection.
type CapabilityHealth struct {
	Engram CapabilityStatus `json:"engram"`
	KBDB   CapabilityStatus `json:"kbdb"`
	Reused struct {
		Engram bool `json:"engram"`
		KBDB   bool `json:"kbdb"`
	} `json:"reused"`
}

// Header formats the required CAPABILITY_HEALTH projection.
func (health CapabilityHealth) Header() string {
	return fmt.Sprintf("CAPABILITY_HEALTH: engram=%s kbdb=%s", health.Engram, health.KBDB)
}

// EmitShipmentBrief emits or reads the first-attempt shipment brief.
func EmitShipmentBrief(ctx context.Context, workspaceRoot string, options EmitBriefOptions) (BriefResult, error) {
	return withSessionRoot(ctx, workspaceRoot, func(root *os.Root, canonical string) (BriefResult, error) {
		lease, err := readLease(root, options.ShipmentID)
		if err != nil {
			return BriefResult{}, err
		}
		wasEmitted := lease.BriefEmitted
		if lease.Attempt != 1 || wasEmitted {
			content, readErr := readBrief(canonical, lease.ShipmentID)
			if readErr != nil {
				return unavailableShipmentBrief(ctx, readErr)
			}
			return BriefResult{
				Path: briefRelPath, Content: content, Tokens: outputshape.EstimateTokens(content),
				Skipped: lease.Attempt != 1,
			}, nil
		}
		result, err := emitBriefLocked(ctx, canonical, root, lease, options.Brief)
		if err != nil {
			return unavailableShipmentBrief(ctx, err)
		}
		lease.BriefEmitted = true
		lease.BriefTokens = result.Tokens
		lease.UpdatedAtUTC = utcNow()
		if err := writeLease(root, lease); err != nil {
			return BriefResult{}, err
		}
		result.Emitted = true
		result.Recovered = !wasEmitted
		return result, nil
	})
}

func unavailableShipmentBrief(ctx context.Context, err error) (BriefResult, error) {
	if ctxErr := ctx.Err(); ctxErr != nil {
		return BriefResult{}, ctxErr
	}
	slog.Warn("shipment brief unavailable", "error", err)
	return BriefResult{Path: briefRelPath, Skipped: true, Warning: err.Error()}, nil
}

// ProjectCapabilityHealth probes or reuses the two canonical workspace capability surfaces.
func ProjectCapabilityHealth(ctx context.Context, workspaceRoot string, options CapabilityHealthOptions) (CapabilityHealth, error) {
	if ctx == nil {
		return CapabilityHealth{}, errors.New("capability health: nil context")
	}
	if err := ctx.Err(); err != nil {
		return CapabilityHealth{}, err
	}
	canonical, err := resolveWorkspaceRoot(workspaceRoot)
	if err != nil {
		return CapabilityHealth{}, err
	}
	sessionID := options.SessionID
	if sessionID == "" {
		sessionID = defaultSessionID
	}
	phaseID := options.PhaseID
	if phaseID == "" {
		phaseID = defaultPhaseID
	}
	cache := ops.NewPhaseCapabilityCache(canonical)
	indexToken := options.IndexFreshnessToken
	if indexToken == "" {
		indexToken = defaultIndexToken
	}
	health := CapabilityHealth{}
	for _, item := range []struct {
		surface string
		target  *CapabilityStatus
		reused  *bool
	}{
		{surface: "engram", target: &health.Engram, reused: &health.Reused.Engram},
		{surface: "kbdb", target: &health.KBDB, reused: &health.Reused.KBDB},
	} {
		request := ops.CapabilityProbeRequest{
			WorkspaceRoot: canonical, SessionID: sessionID, PhaseID: phaseID,
			Phase: options.Phase, ToolSurface: item.surface,
			IndexFreshnessToken: indexToken,
		}
		projection, reused, probeErr := cache.ProbeOrReuseCapabilitySurface(ctx, request, func(probeCtx context.Context) (ops.SurfaceHealthSnapshot, error) {
			snapshot, err := ops.ProbeWorkspaceLocalCapability(probeCtx, canonical, item.surface, "")
			if err == nil {
				return snapshot, nil
			}
			status := CapabilityDegraded
			if capabilityExecutableMissing(canonical, item.surface) {
				status = CapabilityUnavailable
			}
			return ops.SurfaceHealthSnapshot{
				Status: strings.ToLower(string(status)), Healthy: false,
				Metadata: map[string]any{"probe_error": err.Error()},
			}, nil
		})
		if probeErr != nil {
			if ctx.Err() != nil {
				return CapabilityHealth{}, ctx.Err()
			}
			slog.Warn("optional capability health unavailable", "surface", item.surface, "error", probeErr)
			*item.target = classifyCapability(canonical, item.surface, ops.SurfaceHealthSnapshot{}, probeErr)
			continue
		}
		*item.reused = reused
		*item.target = classifyCapability(canonical, item.surface, projection.Health, probeErr)
	}
	return health, nil
}

func emitBriefLocked(ctx context.Context, workspaceRoot string, _ *os.Root, lease *Lease, options BriefOptions) (BriefResult, error) {
	if err := ctx.Err(); err != nil {
		return BriefResult{}, err
	}
	if lease.Attempt != 1 {
		content, err := readBrief(workspaceRoot, lease.ShipmentID)
		if err != nil {
			return unavailableShipmentBrief(ctx, err)
		}
		return BriefResult{Path: briefRelPath, Content: content, Tokens: outputshape.EstimateTokens(content), Skipped: true}, nil
	}
	content := renderBrief(lease, options)
	runtimeRoot, closeRoot, err := openRuntimeRoot(workspaceRoot)
	if err != nil {
		return BriefResult{}, leaseInput(SessionPersistenceFailure, "open shipment brief runtime root", err)
	}
	defer closeRoot()
	if err := safefs.RetryWindowsFileContention(ctx, func() error {
		return writeRootedFile(runtimeRoot, "shipment-brief.md", []byte(content), 0o600)
	}); err != nil {
		return BriefResult{}, leaseInput(SessionPersistenceFailure, "write shipment brief", err)
	}
	return BriefResult{Path: briefRelPath, Content: content, Tokens: outputshape.EstimateTokens(content), Emitted: true}, nil
}

func renderBrief(lease *Lease, options BriefOptions) string {
	parts := []string{shipmentBriefHeader(lease.ShipmentID)}
	addLine := func(label, value string) {
		if value == "" {
			return
		}
		parts = append(parts, fmt.Sprintf("- %s: %s\n", label, sanitizeBriefValue(value)))
	}
	addLine("role", string(lease.Role))
	addLine("mode", lease.PRMode)
	addLine("base", lease.BaseSHA)
	addLine("anchor", lease.AnchorSHA)
	parts = append(parts, "- attempt: 1\n")
	appendPreview := func(title string, values []string) {
		if len(values) == 0 {
			return
		}
		parts = append(parts, "\n## "+title+"\n")
		for _, value := range values {
			value = sanitizeBriefValue(value)
			if value != "" {
				parts = append(parts, "- "+value+"\n")
			}
		}
	}
	appendPreview("Tasks", options.Tasks)
	appendPreview("Roots", options.Roots)
	appendPreview("Packages", options.Packages)
	brief := strings.Join(parts, "")
	for outputshape.EstimateTokens(brief) > maxBriefTokens || len(brief) > maxBriefBytes {
		options.Tasks = trimLast(options.Tasks)
		options.Roots = trimLast(options.Roots)
		options.Packages = trimLast(options.Packages)
		next := renderBriefBase(lease, options)
		if next == brief {
			break
		}
		brief = next
	}
	return clampBrief(brief)
}

func renderBriefBase(lease *Lease, options BriefOptions) string {
	var builder strings.Builder
	builder.WriteString(shipmentBriefHeader(lease.ShipmentID))
	for _, field := range []struct{ label, value string }{
		{"role", string(lease.Role)}, {"mode", lease.PRMode},
		{"base", lease.BaseSHA}, {"anchor", lease.AnchorSHA}, {"attempt", "1"},
	} {
		if field.value != "" {
			fmt.Fprintf(&builder, "- %s: %s\n", field.label, sanitizeBriefValue(field.value))
		}
	}
	for _, section := range []struct {
		name   string
		values []string
	}{{"Tasks", options.Tasks}, {"Roots", options.Roots}, {"Packages", options.Packages}} {
		if len(section.values) == 0 {
			continue
		}
		fmt.Fprintf(&builder, "\n## %s\n", section.name)
		for _, value := range section.values {
			value = sanitizeBriefValue(value)
			if value != "" {
				fmt.Fprintf(&builder, "- %s\n", value)
			}
		}
	}
	return builder.String()
}

func trimLast(values []string) []string {
	if len(values) == 0 {
		return values
	}
	return values[:len(values)-1]
}

func sanitizeBriefValue(value string) string {
	value = strings.ToValidUTF8(value, "�")
	value = strings.ReplaceAll(value, "\r", " ")
	value = strings.ReplaceAll(value, "\n", " ")
	return strings.TrimSpace(value)
}

func clampBrief(brief string) string {
	brief = strings.ToValidUTF8(brief, "�")
	if len(brief) > maxBriefBytes {
		brief = brief[:maxBriefBytes]
		for !utf8.ValidString(brief) {
			_, size := utf8.DecodeLastRuneInString(brief)
			brief = brief[:len(brief)-size]
		}
	}
	for outputshape.EstimateTokens(brief) > maxBriefTokens {
		if len(brief) <= 1 {
			return ""
		}
		_, size := utf8.DecodeLastRuneInString(brief)
		brief = brief[:len(brief)-size]
	}
	return brief
}

func shipmentBriefHeader(shipmentID string) string {
	return "# Shipment Brief\n- shipment: " + sanitizeBriefValue(shipmentID) + "\n"
}

func readBrief(workspaceRoot, shipmentID string) (string, error) {
	runtimeRoot, closeRoot, err := openRuntimeRoot(workspaceRoot)
	if err != nil {
		return "", leaseInput(SessionPersistenceFailure, "open runtime brief root", err)
	}
	defer closeRoot()
	info, err := runtimeRoot.Lstat("shipment-brief.md")
	if err != nil {
		return "", leaseInput(SessionPersistenceFailure, "read shipment brief", err)
	}
	if !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 || info.Size() > maxBriefBytes {
		return "", leaseInput(SessionPersistenceFailure, "shipment brief is unsafe or too large", nil)
	}
	raw, err := readRootFile(runtimeRoot, "shipment-brief.md", maxBriefBytes)
	if err != nil {
		return "", leaseInput(SessionPersistenceFailure, "read shipment brief", err)
	}
	if len(raw) > maxBriefBytes {
		return "", leaseInput(SessionPersistenceFailure, "shipment brief exceeds size bound", nil)
	}
	if !utf8.Valid(raw) {
		return "", leaseInput(SessionPersistenceFailure, "shipment brief is not UTF-8", nil)
	}
	content := string(raw)
	if !strings.HasPrefix(content, shipmentBriefHeader(shipmentID)) {
		return "", leaseInput(SessionPersistenceFailure, "shipment brief does not match the lease shipment", nil)
	}
	return content, nil
}

func classifyCapability(workspaceRoot, surface string, snapshot ops.SurfaceHealthSnapshot, probeErr error) CapabilityStatus {
	executable := surface
	if surface == "agent-engram" {
		executable = "engram"
	}
	if snapshot.Healthy && strings.EqualFold(snapshot.Status, "ok") {
		return CapabilityReady
	}
	switch strings.ToUpper(snapshot.Status) {
	case string(CapabilityUnavailable):
		return CapabilityUnavailable
	case string(CapabilityDegraded):
		return CapabilityDegraded
	}
	if probeErr == nil {
		return CapabilityDegraded
	}
	leaf := executable
	if runtime.GOOS == "windows" {
		leaf += ".exe"
	}
	info, err := os.Lstat(filepath.Join(workspaceRoot, ".bin", leaf))
	if errors.Is(err, fs.ErrNotExist) || (err == nil && (!info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0)) {
		return CapabilityUnavailable
	}
	return CapabilityDegraded
}

func capabilityExecutableMissing(workspaceRoot, surface string) bool {
	leaf := surface
	if runtime.GOOS == "windows" {
		leaf += ".exe"
	}
	_, err := os.Lstat(filepath.Join(workspaceRoot, ".bin", leaf))
	return errors.Is(err, fs.ErrNotExist)
}
