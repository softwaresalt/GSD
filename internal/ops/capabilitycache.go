package ops

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"
)

// CapabilityCacheSchemaVersion identifies the durable projection format.
const CapabilityCacheSchemaVersion = "1.0.0"

// DefaultCapabilityHealthCacheRelPath is the workspace-owned capability
// metadata and health projection cache.
const DefaultCapabilityHealthCacheRelPath = ".gsd/runtime/capability-health-cache.json"

const (
	capabilityProbeLockLeaf = ".capability-health-cache.probe.lock"
	capabilityCacheMaxBytes = 8 << 20
	capabilityLockWait      = 5 * time.Second
)

// SurfaceHealthSnapshot is the live result produced by one tool-surface probe.
type SurfaceHealthSnapshot struct {
	Status          string         `json:"status"`
	LoadedInSession bool           `json:"loaded_in_session,omitempty"`
	Healthy         bool           `json:"healthy,omitempty"`
	Metadata        map[string]any `json:"metadata,omitempty"`
}

// CapabilityProbeRequest binds reuse to session, phase, surface, workspace,
// and one index-freshness generation.
type CapabilityProbeRequest struct {
	WorkspaceRoot       string `json:"workspace_root,omitempty"`
	SessionID           string `json:"session_id"`
	PhaseID             string `json:"phase_id,omitempty"`
	Phase               string `json:"phase,omitempty"`
	ToolSurface         string `json:"tool_surface,omitempty"`
	SurfaceID           string `json:"surface_id,omitempty"`
	IndexFreshnessToken string `json:"index_freshness_token,omitempty"`
}

// CompactSurfaceProjection is the minimal durable cache value.
type CompactSurfaceProjection struct {
	SessionID           string                `json:"session_id"`
	PhaseID             string                `json:"phase_id"`
	ToolSurface         string                `json:"tool_surface"`
	IndexFreshnessToken string                `json:"index_freshness_token,omitempty"`
	WorkspaceRootDigest string                `json:"workspace_root_canonical_digest"`
	Health              SurfaceHealthSnapshot `json:"health"`
	Reused              bool                  `json:"reused,omitempty"`
	DegradedLoggedOnce  bool                  `json:"degraded_logged_once,omitempty"`
	CreatedAtUTC        string                `json:"created_at_utc,omitempty"`
}

// CapabilityProbeEvent is one durable probe, reuse, search, or rebind trace.
type CapabilityProbeEvent struct {
	SessionID                string            `json:"session_id"`
	PhaseID                  string            `json:"phase_id"`
	ToolSurface              string            `json:"tool_surface"`
	IndexFreshnessToken      string            `json:"index_freshness_token,omitempty"`
	EventType                string            `json:"event_type"`
	Reused                   bool              `json:"reused,omitempty"`
	LiveProbe                bool              `json:"live_probe,omitempty"`
	LoadedInSession          bool              `json:"loaded_in_session,omitempty"`
	DynamicSearchHits        int               `json:"dynamic_search_hits,omitempty"`
	DegradedLoggedOnce       bool              `json:"degraded_logged_once,omitempty"`
	RebindRequested          bool              `json:"rebind_requested,omitempty"`
	RebindAttemptsBlocked    int               `json:"rebind_attempts_blocked,omitempty"`
	Verdict                  ToolSearchVerdict `json:"verdict,omitempty"`
	TimestampUTC             string            `json:"timestamp_utc"`
	FalseToolUnavailableHalt bool              `json:"false_tool_unavailable_halt,omitempty"`
}

type capabilityCacheDocument struct {
	SchemaVersion  string                              `json:"schema_version"`
	Projections    map[string]CompactSurfaceProjection `json:"projections,omitempty"`
	Events         []CapabilityProbeEvent              `json:"events,omitempty"`
	DegradedLogged map[string]bool                     `json:"degraded_logged,omitempty"`
	RebindCounts   map[string]int                      `json:"rebind_counts,omitempty"`
	RebindsBlocked map[string]int                      `json:"rebinds_blocked,omitempty"`
}

// PhaseCapabilityCache provides single-process and cross-process capability
// projection reuse.
type PhaseCapabilityCache struct {
	WorkspaceRoot string
	mu            sync.Mutex
}

// NewPhaseCapabilityCache creates a cache bound to one canonical workspace.
func NewPhaseCapabilityCache(workspaceRoot string) *PhaseCapabilityCache {
	return &PhaseCapabilityCache{WorkspaceRoot: workspaceRoot}
}

// DynamicToolSearchRequest carries a dynamic empty-search result and loaded
// tool-surface state.
type DynamicToolSearchRequest struct {
	CapabilityProbeRequest
	LoadedInSession   bool `json:"loaded_in_session,omitempty"`
	DynamicSearchHits int  `json:"dynamic_search_hits,omitempty"`
	ToolAvailable     bool `json:"tool_available,omitempty"`
	RebindRequested   bool `json:"rebind_requested,omitempty"`
}

// ToolSearchVerdict is the deterministic dynamic-search result.
type ToolSearchVerdict string

// Tool-search verdicts.
const (
	ToolVerdictOKLoaded      ToolSearchVerdict = "TOOL_OK: loaded"
	ToolVerdictOK            ToolSearchVerdict = "TOOL_OK"
	ToolVerdictDegraded      ToolSearchVerdict = "TOOL_DEGRADED"
	ToolVerdictUnavailable   ToolSearchVerdict = "TOOL_UNAVAILABLE"
	ToolVerdictRebindBlocked ToolSearchVerdict = "TOOL_REBIND_BLOCKED"
)

// PhaseCapabilityTraceReport summarizes a cache freshness/transition trace.
type PhaseCapabilityTraceReport struct {
	Valid                              bool `json:"valid"`
	MaxProbesPerSurfacePhaseGeneration int  `json:"max_probes_per_surface_phase_generation"`
	FalseToolUnavailableHalts          int  `json:"false_tool_unavailable_halts"`
	DuplicateRebindRetries             int  `json:"duplicate_rebind_retries"`
	RebindAttemptsBlocked              int  `json:"rebind_attempts_blocked"`
	ProbeGenerations                   int  `json:"probe_generations,omitempty"`
}

// ProbeOrReuseCapabilitySurface resolves the exact freshness generation once
// and coordinates concurrent cold misses with a bounded OS lock.
func (cache *PhaseCapabilityCache) ProbeOrReuseCapabilitySurface(ctx context.Context, req CapabilityProbeRequest, probeFn func(context.Context) (SurfaceHealthSnapshot, error)) (CompactSurfaceProjection, bool, error) {
	if cache == nil || probeFn == nil {
		return CompactSurfaceProjection{}, false, errors.New("capability cache and probe function are required")
	}
	if ctx == nil {
		return CompactSurfaceProjection{}, false, errors.New("capability cache: nil context")
	}
	if err := ctx.Err(); err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	root, normalized, err := cache.resolveRequest(req)
	if err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	req = normalized
	cache.mu.Lock()
	defer cache.mu.Unlock()
	runtimeRoot, err := ensureCapabilityRuntime(root)
	if err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	defer func() { _ = runtimeRoot.Close() }()

	doc, err := readCapabilityDocument(root)
	if err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	key := capabilityProjectionKey(root, req)
	if projection, ok := doc.Projections[key]; ok {
		projection.Reused = true
		event := capabilityEvent(req, "reuse", false)
		event.Reused = true
		event.LoadedInSession = projection.Health.LoadedInSession
		if err := recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
			current.Events = append(current.Events, event)
			return nil
		}); err != nil {
			return CompactSurfaceProjection{}, false, err
		}
		return projection, true, nil
	}
	if err := verifyCapabilityGenerationAllowed(doc.Events, req); err != nil {
		return CompactSurfaceProjection{}, false, err
	}

	lockCtx, cancel := context.WithTimeout(ctx, capabilityLockWait)
	defer cancel()
	var release func()
	for attempt := 1; ; attempt++ {
		release, err = acquireOSLockFileInRoot(runtimeRoot, capabilityProbeLockLeaf)
		if err == nil {
			break
		}
		if !errors.Is(err, ErrRecordingActive) {
			return CompactSurfaceProjection{}, false, err
		}
		doc, err = readCapabilityDocument(root)
		if err != nil {
			return CompactSurfaceProjection{}, false, err
		}
		if projection, ok := doc.Projections[key]; ok {
			projection.Reused = true
			event := capabilityEvent(req, "reuse", false)
			event.Reused = true
			event.LoadedInSession = projection.Health.LoadedInSession
			if err := recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
				current.Events = append(current.Events, event)
				return nil
			}); err != nil {
				return CompactSurfaceProjection{}, false, err
			}
			return projection, true, nil
		}
		if sleepErr := casSleep(lockCtx, CASBackoffConfig{}, attempt); sleepErr != nil {
			return CompactSurfaceProjection{}, false, fmt.Errorf("capability cache: lock contention: %w", sleepErr)
		}
	}
	defer release()

	// Re-read after lock acquisition: another process may have populated the
	// generation immediately before the lock became ours.
	doc, err = readCapabilityDocument(root)
	if err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	if projection, ok := doc.Projections[key]; ok {
		projection.Reused = true
		event := capabilityEvent(req, "reuse", false)
		event.Reused = true
		event.LoadedInSession = projection.Health.LoadedInSession
		if err := recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
			current.Events = append(current.Events, event)
			return nil
		}); err != nil {
			return CompactSurfaceProjection{}, false, err
		}
		return projection, true, nil
	}
	if err := verifyCapabilityGenerationAllowed(doc.Events, req); err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	health, probeErr := probeFn(ctx)
	if err := ctx.Err(); err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	if probeErr != nil {
		return CompactSurfaceProjection{}, false, probeErr
	}
	rootDigest := capabilityWorkspaceDigest(root)
	projection := CompactSurfaceProjection{
		SessionID: req.SessionID, PhaseID: req.PhaseID, ToolSurface: req.ToolSurface,
		IndexFreshnessToken: req.IndexFreshnessToken, WorkspaceRootDigest: rootDigest,
		Health: health, CreatedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
	}
	event := capabilityEvent(req, "probe", true)
	event.LoadedInSession = health.LoadedInSession
	if err := recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
		if _, exists := current.Projections[key]; exists {
			return errors.New("capability cache generation appeared during publication")
		}
		current.Projections[key] = projection
		current.Events = append(current.Events, event)
		return nil
	}); err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	return projection, false, nil
}

// ProbeOrReuseSurface is the concise convenience wrapper.
func (cache *PhaseCapabilityCache) ProbeOrReuseSurface(ctx context.Context, req CapabilityProbeRequest, probeFn func(context.Context) (SurfaceHealthSnapshot, error)) (CompactSurfaceProjection, bool, error) {
	return cache.ProbeOrReuseCapabilitySurface(ctx, req, probeFn)
}

// RunMandatoryIndexSync always performs the authoritative index freshness
// synchronization; it is deliberately never cached.
func RunMandatoryIndexSync(ctx context.Context, workspaceRoot string, syncFn func(context.Context) error) error {
	if syncFn == nil {
		return errors.New("mandatory index sync function is required")
	}
	if ctx == nil {
		return errors.New("mandatory index sync: nil context")
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	root, err := resolveCapabilityRoot(workspaceRoot)
	if err != nil {
		return err
	}
	if _, err := ResolveContainedPath(root, "."); err != nil {
		return fmt.Errorf("mandatory index sync root: %w", err)
	}
	if err := syncFn(ctx); err != nil {
		return err
	}
	return ctx.Err()
}

// EvaluateDynamicToolSearch avoids false TOOL_UNAVAILABLE classifications for
// a tool that is loaded in the current session but returns zero search hits.
func EvaluateDynamicToolSearch(req DynamicToolSearchRequest) ToolSearchVerdict {
	if req.LoadedInSession && req.DynamicSearchHits == 0 {
		return ToolVerdictOKLoaded
	}
	if req.ToolAvailable || req.DynamicSearchHits > 0 {
		return ToolVerdictOK
	}
	return ToolVerdictDegraded
}

// EvaluateAndRecordDynamicToolSearch persists transition logging and same-phase
// rebind blocking across cache instances.
func (cache *PhaseCapabilityCache) EvaluateAndRecordDynamicToolSearch(ctx context.Context, req DynamicToolSearchRequest) (ToolSearchVerdict, error) {
	if cache == nil {
		return "", errors.New("capability cache is required")
	}
	if ctx == nil {
		return "", errors.New("capability cache: nil context")
	}
	root, normalized, err := cache.resolveRequest(req.CapabilityProbeRequest)
	if err != nil {
		return "", err
	}
	req.CapabilityProbeRequest = normalized
	cache.mu.Lock()
	defer cache.mu.Unlock()
	runtimeRoot, err := ensureCapabilityRuntime(root)
	if err != nil {
		return "", err
	}
	defer func() { _ = runtimeRoot.Close() }()
	verdict := EvaluateDynamicToolSearch(req)
	groupKey := capabilityGroupKey(req.CapabilityProbeRequest)
	var record ToolSearchVerdict
	err = recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
		if req.RebindRequested && current.RebindCounts[groupKey] > 0 {
			current.RebindsBlocked[groupKey]++
			event := capabilityEvent(req.CapabilityProbeRequest, "rebind_blocked", false)
			event.RebindRequested = true
			event.RebindAttemptsBlocked = current.RebindsBlocked[groupKey]
			event.Verdict = ToolVerdictRebindBlocked
			current.Events = append(current.Events, event)
			record = ToolVerdictRebindBlocked
			return nil
		}
		if req.RebindRequested {
			current.RebindCounts[groupKey]++
			event := capabilityEvent(req.CapabilityProbeRequest, "rebind", false)
			event.RebindRequested = true
			event.Verdict = verdict
			current.Events = append(current.Events, event)
		}
		event := capabilityEvent(req.CapabilityProbeRequest, "search", false)
		event.LoadedInSession = req.LoadedInSession
		event.DynamicSearchHits = req.DynamicSearchHits
		event.Verdict = verdict
		if verdict == ToolVerdictDegraded && !current.DegradedLogged[groupKey] {
			current.DegradedLogged[groupKey] = true
			event.EventType = "TOOL_DEGRADED"
			event.DegradedLoggedOnce = true
		}
		if verdict == ToolVerdictOKLoaded || verdict == ToolVerdictOK {
			current.DegradedLogged[groupKey] = false
			event.FalseToolUnavailableHalt = false
		}
		current.Events = append(current.Events, event)
		record = verdict
		return nil
	})
	if err != nil {
		return "", err
	}
	return record, nil
}

// VerifyPhaseCapabilityTrace enforces one live probe per freshness
// generation, transition monotonicity, and zero false/repeated rebind halts.
func VerifyPhaseCapabilityTrace(trace []CapabilityProbeEvent) (PhaseCapabilityTraceReport, error) {
	report := PhaseCapabilityTraceReport{Valid: true}
	type groupState struct {
		probeTokens map[string]bool
		tokenOrder  []string
		rebinds     int
	}
	groups := map[string]*groupState{}
	invalid := []string{}
	for _, event := range trace {
		key := strings.Join([]string{event.SessionID, event.PhaseID, event.ToolSurface}, "\x00")
		state := groups[key]
		if state == nil {
			state = &groupState{probeTokens: map[string]bool{}}
			groups[key] = state
		}
		if event.LiveProbe && !event.Reused {
			report.ProbeGenerations++
			if state.probeTokens[event.IndexFreshnessToken] {
				invalid = append(invalid, "duplicate live probe for "+event.IndexFreshnessToken)
				report.MaxProbesPerSurfacePhaseGeneration = 2
			} else {
				for _, old := range state.tokenOrder {
					if old == event.IndexFreshnessToken && old != state.tokenOrder[len(state.tokenOrder)-1] {
						invalid = append(invalid, "freshness token reverted to "+event.IndexFreshnessToken)
					}
				}
				if event.IndexFreshnessToken == "" && len(state.tokenOrder) > 0 {
					invalid = append(invalid, "empty freshness token follows a prior generation")
				}
				state.probeTokens[event.IndexFreshnessToken] = true
				state.tokenOrder = append(state.tokenOrder, event.IndexFreshnessToken)
				if report.MaxProbesPerSurfacePhaseGeneration == 0 {
					report.MaxProbesPerSurfacePhaseGeneration = 1
				}
			}
		}
		if event.FalseToolUnavailableHalt || (event.LoadedInSession && event.DynamicSearchHits == 0 && event.Verdict == ToolVerdictUnavailable) {
			report.FalseToolUnavailableHalts++
			invalid = append(invalid, "loaded empty search was classified unavailable")
		}
		if event.RebindRequested && event.EventType == "rebind" {
			state.rebinds++
			if state.rebinds > 1 {
				report.DuplicateRebindRetries++
				invalid = append(invalid, "duplicate same-phase rebind")
			}
		}
		report.RebindAttemptsBlocked += event.RebindAttemptsBlocked
	}
	report.Valid = len(invalid) == 0 && report.FalseToolUnavailableHalts == 0 && report.DuplicateRebindRetries == 0
	if !report.Valid {
		return report, errors.New(strings.Join(invalid, "; "))
	}
	return report, nil
}

// ReadCapabilityTrace returns a durable copy of the current phase trace.
func (cache *PhaseCapabilityCache) ReadCapabilityTrace(ctx context.Context) ([]CapabilityProbeEvent, error) {
	if cache == nil || ctx == nil {
		return nil, errors.New("capability cache and context are required")
	}
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	root, err := resolveCapabilityRoot(cache.WorkspaceRoot)
	if err != nil {
		return nil, err
	}
	doc, err := readCapabilityDocument(root)
	if err != nil {
		return nil, err
	}
	return append([]CapabilityProbeEvent(nil), doc.Events...), nil
}

func (cache *PhaseCapabilityCache) resolveRequest(req CapabilityProbeRequest) (string, CapabilityProbeRequest, error) {
	requestRoot := strings.TrimSpace(req.WorkspaceRoot)
	boundRoot := strings.TrimSpace(cache.WorkspaceRoot)
	if requestRoot == "" {
		requestRoot = boundRoot
	}
	if requestRoot == "" {
		return "", req, errors.New("capability cache: workspace root is required")
	}
	root, err := resolveCapabilityRoot(requestRoot)
	if err != nil {
		return "", req, err
	}
	if boundRoot != "" {
		bound, err := resolveCapabilityRoot(boundRoot)
		if err != nil {
			return "", req, err
		}
		if !sameCapabilityPathFile(root, bound) {
			return "", req, errors.New("capability cache: request root differs from bound workspace")
		}
	}
	req.WorkspaceRoot = root
	req.SessionID = strings.TrimSpace(req.SessionID)
	req.PhaseID = firstCapabilityString(req.PhaseID, req.Phase)
	req.ToolSurface = firstCapabilityString(req.ToolSurface, req.SurfaceID)
	req.IndexFreshnessToken = strings.TrimSpace(req.IndexFreshnessToken)
	if req.SessionID == "" || req.PhaseID == "" || req.ToolSurface == "" {
		return "", req, errors.New("capability cache: session_id, phase_id, and tool_surface are required")
	}
	return root, req, nil
}

func resolveCapabilityRoot(workspaceRoot string) (string, error) {
	abs, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("capability cache root: %w", err)
	}
	real, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("capability cache root: %w", err)
	}
	info, err := os.Stat(real)
	if err != nil || !info.IsDir() {
		return "", errors.New("capability cache: workspace root is not a directory")
	}
	contained, err := ResolveContainedPath(real, ".")
	if err != nil {
		return "", fmt.Errorf("capability cache root containment: %w", err)
	}
	return contained, nil
}

func sameCapabilityPathFile(left, right string) bool {
	leftInfo, leftErr := os.Stat(left)
	rightInfo, rightErr := os.Stat(right)
	return leftErr == nil && rightErr == nil && os.SameFile(leftInfo, rightInfo)
}

func ensureCapabilityRuntime(root string) (*os.Root, error) {
	ws, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("capability cache: open workspace root: %w", err)
	}
	gsdPath := ".gsd"
	runtimePath := ".gsd/runtime"
	ensure := func(parent *os.Root, leaf, abs string) (*os.Root, error) {
		if err := parent.Mkdir(leaf, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, fmt.Errorf("capability cache: create %s: %w", abs, err)
		}
		info, err := parent.Lstat(leaf)
		if err != nil || !info.IsDir() {
			return nil, fmt.Errorf("capability cache: %s is not a directory", abs)
		}
		next, err := parent.OpenRoot(leaf)
		if err != nil {
			return nil, fmt.Errorf("capability cache: open %s: %w", abs, err)
		}
		dot, statErr := next.Stat(".")
		pathInfo, pathErr := os.Lstat(abs)
		if statErr != nil || pathErr != nil || !os.SameFile(dot, pathInfo) {
			_ = next.Close()
			return nil, fmt.Errorf("capability cache: %s changed identity", abs)
		}
		return next, nil
	}
	gsdRoot, err := ensure(ws, ".gsd", filepath.Join(root, filepath.FromSlash(gsdPath)))
	_ = ws.Close()
	if err != nil {
		return nil, err
	}
	runtimeRoot, err := ensure(gsdRoot, "runtime", filepath.Join(root, filepath.FromSlash(runtimePath)))
	_ = gsdRoot.Close()
	if err != nil {
		return nil, err
	}
	return runtimeRoot, nil
}

func readCapabilityDocument(root string) (capabilityCacheDocument, error) {
	empty := newCapabilityDocument()
	state, err := CaptureFilePreState(root, DefaultCapabilityHealthCacheRelPath)
	if err != nil {
		return empty, fmt.Errorf("capability cache read: %w", err)
	}
	if !state.Exists {
		return empty, nil
	}
	if state.Size > capabilityCacheMaxBytes {
		return empty, errors.New("capability cache exceeds size bound")
	}
	var doc capabilityCacheDocument
	decoder := json.NewDecoder(strings.NewReader(string(state.RawBytes)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&doc); err != nil {
		return empty, fmt.Errorf("capability cache decode: %w", err)
	}
	ensureCapabilityMaps(&doc)
	if doc.SchemaVersion != CapabilityCacheSchemaVersion {
		return empty, fmt.Errorf("capability cache schema %q is unsupported", doc.SchemaVersion)
	}
	return doc, nil
}

func recordCapabilityMutation(ctx context.Context, root string, mutate func(*capabilityCacheDocument) error) error {
	if mutate == nil {
		return errors.New("capability cache mutation is required")
	}
	_, err := CASWriteWithBackoff(ctx, root, DefaultCapabilityHealthCacheRelPath, CASBackoffConfig{}, func(pre FilePreState) ([]byte, error) {
		doc := newCapabilityDocument()
		if pre.Exists {
			if pre.Size > capabilityCacheMaxBytes {
				return nil, errors.New("capability cache exceeds size bound")
			}
			decoder := json.NewDecoder(strings.NewReader(string(pre.RawBytes)))
			decoder.DisallowUnknownFields()
			if err := decoder.Decode(&doc); err != nil {
				return nil, fmt.Errorf("capability cache decode: %w", err)
			}
		}
		ensureCapabilityMaps(&doc)
		if doc.SchemaVersion != CapabilityCacheSchemaVersion {
			return nil, fmt.Errorf("capability cache schema %q is unsupported", doc.SchemaVersion)
		}
		if err := mutate(&doc); err != nil {
			return nil, err
		}
		doc.SchemaVersion = CapabilityCacheSchemaVersion
		raw, err := json.MarshalIndent(doc, "", "  ")
		if err != nil {
			return nil, err
		}
		return append(raw, '\n'), nil
	})
	return err
}

func newCapabilityDocument() capabilityCacheDocument {
	return capabilityCacheDocument{
		SchemaVersion:  CapabilityCacheSchemaVersion,
		Projections:    map[string]CompactSurfaceProjection{},
		DegradedLogged: map[string]bool{},
		RebindCounts:   map[string]int{},
		RebindsBlocked: map[string]int{},
	}
}

func ensureCapabilityMaps(doc *capabilityCacheDocument) {
	if doc.SchemaVersion == "" {
		doc.SchemaVersion = CapabilityCacheSchemaVersion
	}
	if doc.Projections == nil {
		doc.Projections = map[string]CompactSurfaceProjection{}
	}
	if doc.DegradedLogged == nil {
		doc.DegradedLogged = map[string]bool{}
	}
	if doc.RebindCounts == nil {
		doc.RebindCounts = map[string]int{}
	}
	if doc.RebindsBlocked == nil {
		doc.RebindsBlocked = map[string]int{}
	}
}

func capabilityEvent(req CapabilityProbeRequest, eventType string, liveProbe bool) CapabilityProbeEvent {
	return CapabilityProbeEvent{
		SessionID: req.SessionID, PhaseID: req.PhaseID, ToolSurface: req.ToolSurface,
		IndexFreshnessToken: req.IndexFreshnessToken, EventType: eventType, LiveProbe: liveProbe,
		TimestampUTC: time.Now().UTC().Format(time.RFC3339Nano),
	}
}

func capabilityProjectionKey(root string, req CapabilityProbeRequest) string {
	return strings.Join([]string{
		req.SessionID, req.PhaseID, capabilityWorkspaceDigest(root),
		req.IndexFreshnessToken, req.ToolSurface,
	}, "\x00")
}

func capabilityGroupKey(req CapabilityProbeRequest) string {
	return strings.Join([]string{req.SessionID, req.PhaseID, req.ToolSurface}, "\x00")
}

func capabilityWorkspaceDigest(root string) string {
	sum := sha256.Sum256([]byte(filepath.Clean(root)))
	return hex.EncodeToString(sum[:])
}

func verifyCapabilityGenerationAllowed(events []CapabilityProbeEvent, req CapabilityProbeRequest) error {
	seen := map[string]bool{}
	group := capabilityGroupKey(req)
	var last string
	for _, event := range events {
		eventGroup := strings.Join([]string{event.SessionID, event.PhaseID, event.ToolSurface}, "\x00")
		if eventGroup != group || !event.LiveProbe || event.Reused {
			continue
		}
		if event.IndexFreshnessToken == req.IndexFreshnessToken {
			return errors.New("capability cache: duplicate live probe for the same freshness generation")
		}
		seen[event.IndexFreshnessToken] = true
		last = event.IndexFreshnessToken
	}
	if req.IndexFreshnessToken == "" && last != "" {
		return errors.New("capability cache: empty freshness token follows an established generation")
	}
	_ = seen
	return nil
}

func firstCapabilityString(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func sortedCapabilityEvents(events []CapabilityProbeEvent) []CapabilityProbeEvent {
	out := append([]CapabilityProbeEvent(nil), events...)
	sort.SliceStable(out, func(i, j int) bool { return out[i].TimestampUTC < out[j].TimestampUTC })
	return out
}
