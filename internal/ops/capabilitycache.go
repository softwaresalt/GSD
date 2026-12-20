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
	"runtime"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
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
	capabilityProbeTimeout  = 5 * time.Second
)

// ErrCapabilityProbeReentrant reports a probe callback that tried to probe the
// same workspace before the outer probe completed.
var ErrCapabilityProbeReentrant = errors.New("capability cache: reentrant probe callback is forbidden")

var errCapabilityProbeAborted = errors.New("capability cache: live probe leader terminated before returning")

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
	ProbeMarker         string                `json:"probe_marker,omitempty"`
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
	ProbeMarker              string            `json:"probe_marker,omitempty"`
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

type capabilityProbeFlight struct {
	done       chan struct{}
	projection CompactSurfaceProjection
	err        error
}

var capabilityProbeCoordinator = struct {
	sync.Mutex
	flights map[string]*capabilityProbeFlight
}{flights: map[string]*capabilityProbeFlight{}}

type capabilityProbeContextKey struct{}

type capabilityProbeContextMarker struct {
	workspaceDigest string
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
	rootDigest := capabilityWorkspaceDigest(root)
	if marker, ok := ctx.Value(capabilityProbeContextKey{}).(capabilityProbeContextMarker); ok &&
		marker.workspaceDigest == rootDigest {
		return CompactSurfaceProjection{}, false, ErrCapabilityProbeReentrant
	}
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
	if err := verifyCapabilityGenerationAllowed(doc.Events, req); err != nil {
		return CompactSurfaceProjection{}, false, err
	}
	if projection, ok := doc.Projections[key]; ok {
		if err := verifyCapabilityProjectionBinding(root, req, projection, doc.Events); err != nil {
			return CompactSurfaceProjection{}, false, err
		}
		reusedProjection, err := recordCapabilityReuse(ctx, root, req, projection)
		if err != nil {
			return CompactSurfaceProjection{}, false, err
		}
		return reusedProjection, true, nil
	}
	if capabilityGenerationProbed(doc.Events, req) {
		return CompactSurfaceProjection{}, false, errors.New("capability cache: live probe exists but its projection is missing")
	}

	flight, leader := beginCapabilityProbeFlight(key)
	if !leader {
		select {
		case <-ctx.Done():
			return CompactSurfaceProjection{}, false, ctx.Err()
		case <-flight.done:
			if flight.err != nil {
				return CompactSurfaceProjection{}, false, flight.err
			}
			projection := flight.projection
			projection.Reused = true
			reusedProjection, err := recordCapabilityReuse(ctx, root, req, projection)
			if err != nil {
				return CompactSurfaceProjection{}, false, err
			}
			return reusedProjection, true, nil
		}
	}
	projection, err := cache.runCapabilityProbeLeader(ctx, root, runtimeRoot, req, probeFn, key, flight)
	return projection, projection.Reused, err
}

func (cache *PhaseCapabilityCache) runCapabilityProbeLeader(
	ctx context.Context,
	root string,
	runtimeRoot *os.Root,
	req CapabilityProbeRequest,
	probeFn func(context.Context) (SurfaceHealthSnapshot, error),
	key string,
	flight *capabilityProbeFlight,
) (projection CompactSurfaceProjection, err error) {
	returned := false
	defer func() {
		if returned {
			completeCapabilityProbeFlight(key, flight, projection, err)
			return
		}
		panicValue := recover()
		flightErr := errCapabilityProbeAborted
		if panicValue != nil {
			flightErr = fmt.Errorf("%w: panic: %v", errCapabilityProbeAborted, panicValue)
		}
		completeCapabilityProbeFlight(key, flight, CompactSurfaceProjection{}, flightErr)
		if panicValue != nil {
			panic(panicValue)
		}
	}()
	projection, err = cache.probeCapabilityGeneration(ctx, root, runtimeRoot, req, probeFn, key)
	returned = true
	return projection, err
}

func (cache *PhaseCapabilityCache) probeCapabilityGeneration(ctx context.Context, root string, runtimeRoot *os.Root, req CapabilityProbeRequest, probeFn func(context.Context) (SurfaceHealthSnapshot, error), key string) (CompactSurfaceProjection, error) {
	lockCtx, cancel := context.WithTimeout(ctx, capabilityLockWait)
	defer cancel()
	var release func()
	var err error
	for attempt := 1; ; attempt++ {
		release, err = safefs.AcquireRootedFileLock(runtimeRoot, capabilityProbeLockLeaf)
		if err == nil {
			break
		}
		if !errors.Is(err, safefs.ErrRecordingActive) {
			return CompactSurfaceProjection{}, err
		}
		doc, err := readCapabilityDocument(root)
		if err != nil {
			return CompactSurfaceProjection{}, err
		}
		if err := verifyCapabilityGenerationAllowed(doc.Events, req); err != nil {
			return CompactSurfaceProjection{}, err
		}
		if projection, ok := doc.Projections[key]; ok {
			if err := verifyCapabilityProjectionBinding(root, req, projection, doc.Events); err != nil {
				return CompactSurfaceProjection{}, err
			}
			reusedProjection, err := recordCapabilityReuse(ctx, root, req, projection)
			if err != nil {
				return CompactSurfaceProjection{}, err
			}
			return reusedProjection, nil
		}
		if sleepErr := safefs.WaitCASRetry(lockCtx, safefs.CASBackoffConfig{}, attempt); sleepErr != nil {
			return CompactSurfaceProjection{}, fmt.Errorf("capability cache: lock contention: %w", sleepErr)
		}
	}
	defer release()

	// Re-read after lock acquisition: another process may have populated the
	// generation immediately before the lock became ours.
	doc, err := readCapabilityDocument(root)
	if err != nil {
		return CompactSurfaceProjection{}, err
	}
	if err := verifyCapabilityGenerationAllowed(doc.Events, req); err != nil {
		return CompactSurfaceProjection{}, err
	}
	if projection, ok := doc.Projections[key]; ok {
		if err := verifyCapabilityProjectionBinding(root, req, projection, doc.Events); err != nil {
			return CompactSurfaceProjection{}, err
		}
		reusedProjection, err := recordCapabilityReuse(ctx, root, req, projection)
		if err != nil {
			return CompactSurfaceProjection{}, err
		}
		return reusedProjection, nil
	}
	if capabilityGenerationProbed(doc.Events, req) {
		return CompactSurfaceProjection{}, errors.New("capability cache: live probe exists but its projection is missing")
	}
	probeCtx, probeCancel := context.WithTimeout(ctx, capabilityProbeTimeout)
	probeCtx = context.WithValue(probeCtx, capabilityProbeContextKey{}, capabilityProbeContextMarker{
		workspaceDigest: capabilityWorkspaceDigest(root),
	})
	health, probeErr := probeFn(probeCtx)
	probeCancel()
	if ctxErr := ctx.Err(); ctxErr != nil {
		return CompactSurfaceProjection{}, ctxErr
	}
	if probeErr != nil {
		return CompactSurfaceProjection{}, probeErr
	}
	rootDigest := capabilityWorkspaceDigest(root)
	marker, err := capabilitySuccessfulProbeMarker(rootDigest, req, health)
	if err != nil {
		return CompactSurfaceProjection{}, err
	}
	projection := CompactSurfaceProjection{
		SessionID: req.SessionID, PhaseID: req.PhaseID, ToolSurface: req.ToolSurface,
		IndexFreshnessToken: req.IndexFreshnessToken, WorkspaceRootDigest: rootDigest,
		Health: health, ProbeMarker: marker, CreatedAtUTC: time.Now().UTC().Format(time.RFC3339Nano),
	}
	event := capabilityEvent(req, "probe", true)
	event.ProbeMarker = marker
	event.LoadedInSession = health.LoadedInSession
	if err := recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
		if err := verifyCapabilityGenerationAllowed(current.Events, req); err != nil {
			return err
		}
		if _, exists := current.Projections[key]; exists {
			return errors.New("capability cache generation appeared during publication")
		}
		current.Projections[key] = projection
		current.Events = append(current.Events, event)
		return nil
	}); err != nil {
		return CompactSurfaceProjection{}, err
	}
	return projection, nil
}

func recordCapabilityReuse(ctx context.Context, root string, req CapabilityProbeRequest, projection CompactSurfaceProjection) (CompactSurfaceProjection, error) {
	key := capabilityProjectionKey(root, req)
	var reused CompactSurfaceProjection
	err := recordCapabilityMutation(ctx, root, func(current *capabilityCacheDocument) error {
		if err := verifyCapabilityGenerationAllowed(current.Events, req); err != nil {
			return err
		}
		durable, ok := current.Projections[key]
		if !ok {
			return errors.New("capability cache: reusable projection disappeared before reuse publication")
		}
		if err := verifyCapabilityProjectionBinding(root, req, durable, current.Events); err != nil {
			return err
		}
		expectedMarker, markerErr := capabilitySuccessfulProbeMarker(capabilityWorkspaceDigest(root), req, durable.Health)
		if markerErr != nil {
			return markerErr
		}
		if !strings.EqualFold(durable.ProbeMarker, expectedMarker) ||
			!strings.EqualFold(durable.ProbeMarker, projection.ProbeMarker) {
			return errors.New("capability cache: durable reuse marker changed")
		}
		durable.Reused = true
		event := capabilityEvent(req, "reuse", false)
		event.Reused = true
		event.ProbeMarker = durable.ProbeMarker
		event.LoadedInSession = durable.Health.LoadedInSession
		current.Events = append(current.Events, event)
		reused = durable
		return nil
	})
	return reused, err
}

func beginCapabilityProbeFlight(key string) (*capabilityProbeFlight, bool) {
	capabilityProbeCoordinator.Lock()
	defer capabilityProbeCoordinator.Unlock()
	if flight := capabilityProbeCoordinator.flights[key]; flight != nil {
		return flight, false
	}
	flight := &capabilityProbeFlight{done: make(chan struct{})}
	capabilityProbeCoordinator.flights[key] = flight
	return flight, true
}

func completeCapabilityProbeFlight(key string, flight *capabilityProbeFlight, projection CompactSurfaceProjection, err error) {
	capabilityProbeCoordinator.Lock()
	flight.projection = projection
	flight.err = err
	close(flight.done)
	delete(capabilityProbeCoordinator.flights, key)
	capabilityProbeCoordinator.Unlock()
}

func capabilitySuccessfulProbeMarker(workspaceDigest string, req CapabilityProbeRequest, health SurfaceHealthSnapshot) (string, error) {
	binding := struct {
		WorkspaceRootDigest string                `json:"workspace_root_canonical_digest"`
		SessionID           string                `json:"session_id"`
		PhaseID             string                `json:"phase_id"`
		ToolSurface         string                `json:"tool_surface"`
		IndexFreshnessToken string                `json:"index_freshness_token"`
		Health              SurfaceHealthSnapshot `json:"health"`
	}{
		WorkspaceRootDigest: workspaceDigest,
		SessionID:           req.SessionID,
		PhaseID:             req.PhaseID,
		ToolSurface:         req.ToolSurface,
		IndexFreshnessToken: req.IndexFreshnessToken,
		Health:              health,
	}
	raw, err := json.Marshal(binding)
	if err != nil {
		return "", fmt.Errorf("capability cache probe marker: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func verifyCapabilityProjectionBinding(root string, req CapabilityProbeRequest, projection CompactSurfaceProjection, events []CapabilityProbeEvent) error {
	rootDigest := capabilityWorkspaceDigest(root)
	expectedMarker, err := capabilitySuccessfulProbeMarker(rootDigest, req, projection.Health)
	if err != nil {
		return err
	}
	if projection.SessionID != req.SessionID ||
		projection.PhaseID != req.PhaseID ||
		projection.ToolSurface != req.ToolSurface ||
		projection.IndexFreshnessToken != req.IndexFreshnessToken ||
		!strings.EqualFold(projection.WorkspaceRootDigest, rootDigest) ||
		!strings.EqualFold(projection.ProbeMarker, expectedMarker) {
		return errors.New("capability cache: projection is not bound to the successful probe")
	}
	for _, event := range events {
		if event.EventType == "probe" && event.LiveProbe && !event.Reused &&
			event.SessionID == req.SessionID && event.PhaseID == req.PhaseID &&
			event.ToolSurface == req.ToolSurface && event.IndexFreshnessToken == req.IndexFreshnessToken &&
			strings.EqualFold(event.ProbeMarker, expectedMarker) {
			return nil
		}
	}
	return errors.New("capability cache: projection has no successful probe marker")
}

// ProbeOrReuseSurface is the concise convenience wrapper.
func (cache *PhaseCapabilityCache) ProbeOrReuseSurface(ctx context.Context, req CapabilityProbeRequest, probeFn func(context.Context) (SurfaceHealthSnapshot, error)) (CompactSurfaceProjection, bool, error) {
	return cache.ProbeOrReuseCapabilitySurface(ctx, req, probeFn)
}

// ProbeWorkspaceLocalCapability verifies one configured workspace-local
// executable with a bounded help invocation before returning healthy state.
func ProbeWorkspaceLocalCapability(ctx context.Context, workspaceRoot, toolSurface, declaredStatus string) (SurfaceHealthSnapshot, error) {
	if ctx == nil {
		return SurfaceHealthSnapshot{}, errors.New("capability local probe: nil context")
	}
	if err := ctx.Err(); err != nil {
		return SurfaceHealthSnapshot{}, err
	}
	root, err := resolveCapabilityRoot(workspaceRoot)
	if err != nil {
		return SurfaceHealthSnapshot{}, err
	}
	toolName, err := capabilityLocalToolName(toolSurface)
	if err != nil {
		return SurfaceHealthSnapshot{}, err
	}
	status := strings.ToLower(strings.TrimSpace(declaredStatus))
	switch status {
	case "", "ok", "pass", "healthy":
	default:
		return SurfaceHealthSnapshot{}, fmt.Errorf("capability local probe: unsupported declared status %q", declaredStatus)
	}
	executable, leaf, err := resolveWorkspaceCapabilityExecutable(root, toolName)
	if err != nil {
		return SurfaceHealthSnapshot{}, err
	}
	tempRoot, err := ensureCapabilityProbeTemp(root)
	if err != nil {
		return SurfaceHealthSnapshot{}, err
	}
	probeCtx, cancel := context.WithTimeout(ctx, capabilityProbeTimeout)
	defer cancel()
	result, err := procexec.ExecFixedArgv(probeCtx, procexec.ExecSpec{
		Allowlist:      []string{executable},
		Argv:           []string{executable, "--help"},
		Dir:            ".",
		Env:            sanitizedCapabilityProbeEnv(root, tempRoot),
		MaxOutputBytes: 64 << 10,
		WorkspaceRoot:  root,
	})
	if err != nil {
		return SurfaceHealthSnapshot{}, fmt.Errorf("capability local probe %s: %w", leaf, err)
	}
	if result.ExitCode != 0 {
		return SurfaceHealthSnapshot{}, fmt.Errorf(
			"capability local probe %s --help exited %d: %s",
			leaf, result.ExitCode, strings.TrimSpace(string(result.Stderr)),
		)
	}
	metadata := map[string]any{
		"probe":      "workspace-local-help",
		"executable": filepath.ToSlash(filepath.Join(".bin", leaf)),
		"status":     "verified",
	}
	if status != "" {
		metadata["declared_status"] = status
	}
	return SurfaceHealthSnapshot{
		Status: "ok", Healthy: true, LoadedInSession: false, Metadata: metadata,
	}, nil
}

func capabilityLocalToolName(surface string) (string, error) {
	name := strings.ToLower(strings.TrimSpace(surface))
	switch name {
	case "agent-engram":
		name = "engram"
	case "graphtor-docs":
		name = "kbdb"
	}
	if name == "" || len(name) > 64 || strings.HasPrefix(name, ".") {
		return "", errors.New("capability local probe: invalid tool surface")
	}
	for _, char := range name {
		if char >= 'a' && char <= 'z' || char >= '0' && char <= '9' ||
			char == '-' || char == '_' || char == '.' {
			continue
		}
		return "", errors.New("capability local probe: tool surface must name one workspace-local executable")
	}
	return name, nil
}

func resolveWorkspaceCapabilityExecutable(root, toolName string) (string, string, error) {
	leaf := toolName
	if runtime.GOOS == "windows" && !strings.HasSuffix(strings.ToLower(leaf), ".exe") {
		leaf += ".exe"
	}
	relative := filepath.Join(".bin", leaf)
	resolved, err := safefs.ResolveContainedPath(root, relative)
	if err != nil {
		return "", "", fmt.Errorf("capability local probe: resolve %s: %w", relative, err)
	}
	info, err := os.Lstat(resolved)
	if err != nil {
		return "", "", fmt.Errorf("capability local probe executable %s is unavailable: %w", filepath.ToSlash(relative), err)
	}
	if !info.Mode().IsRegular() {
		return "", "", fmt.Errorf("capability local probe executable %s is not a regular file", filepath.ToSlash(relative))
	}
	if runtime.GOOS != "windows" && info.Mode().Perm()&0o111 == 0 {
		return "", "", fmt.Errorf("capability local probe executable %s is not executable", filepath.ToSlash(relative))
	}
	return resolved, leaf, nil
}

func ensureCapabilityProbeTemp(root string) (string, error) {
	runtimeRoot, err := ensureCapabilityRuntime(root)
	if err != nil {
		return "", err
	}
	defer func() { _ = runtimeRoot.Close() }()
	if err := runtimeRoot.Mkdir("tmp", 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
		return "", fmt.Errorf("capability local probe: create runtime temp directory: %w", err)
	}
	info, err := runtimeRoot.Lstat("tmp")
	if err != nil || !info.IsDir() {
		return "", errors.New("capability local probe: runtime temp path is not a directory")
	}
	tempRoot, err := runtimeRoot.OpenRoot("tmp")
	if err != nil {
		return "", fmt.Errorf("capability local probe: open runtime temp directory: %w", err)
	}
	defer func() { _ = tempRoot.Close() }()
	dot, dotErr := tempRoot.Stat(".")
	pathInfo, pathErr := os.Lstat(filepath.Join(root, ".gsd", "runtime", "tmp"))
	if dotErr != nil || pathErr != nil || !os.SameFile(dot, pathInfo) || !os.SameFile(info, pathInfo) {
		return "", errors.New("capability local probe: runtime temp directory changed identity")
	}
	return filepath.Join(root, ".gsd", "runtime", "tmp"), nil
}

func sanitizedCapabilityProbeEnv(root, tempRoot string) []string {
	binRoot := filepath.Join(root, ".bin")
	env := []string{
		"PATH=" + binRoot,
		"HOME=" + tempRoot,
		"USERPROFILE=" + tempRoot,
		"XDG_CONFIG_HOME=" + tempRoot,
		"XDG_CACHE_HOME=" + tempRoot,
		"TEMP=" + tempRoot,
		"TMP=" + tempRoot,
		"TMPDIR=" + tempRoot,
		"GIT_CEILING_DIRECTORIES=" + filepath.Dir(root),
		"NO_COLOR=1",
		"CI=1",
	}
	for _, key := range []string{"SystemRoot", "SYSTEMROOT", "WINDIR", "PATHEXT"} {
		if value, ok := os.LookupEnv(key); ok && value != "" {
			env = append(env, key+"="+value)
		}
	}
	return env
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
	if _, err := safefs.ResolveContainedPath(root, "."); err != nil {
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
		latestToken string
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
		liveProbe := event.LiveProbe && !event.Reused
		if !liveProbe && state.latestToken != "" &&
			(strings.TrimSpace(event.IndexFreshnessToken) == "" || event.IndexFreshnessToken != state.latestToken) {
			invalid = append(invalid, "stale capability event after generation "+state.latestToken+": "+event.IndexFreshnessToken)
		}
		if liveProbe {
			report.ProbeGenerations++
			if strings.TrimSpace(event.ProbeMarker) == "" {
				invalid = append(invalid, "successful probe marker is missing for "+event.IndexFreshnessToken)
			}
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
				state.latestToken = event.IndexFreshnessToken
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
	if req.SessionID == "" || req.PhaseID == "" || req.ToolSurface == "" || req.IndexFreshnessToken == "" {
		return "", req, errors.New("capability cache: session_id, phase_id, tool_surface, and index_freshness_token are required")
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
	contained, err := safefs.ResolveContainedPath(real, ".")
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
	state, err := safefs.CaptureFilePreState(root, DefaultCapabilityHealthCacheRelPath)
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
	_, err := safefs.CASWriteWithBackoff(ctx, root, DefaultCapabilityHealthCacheRelPath, safefs.CASBackoffConfig{}, func(pre safefs.FilePreState) ([]byte, error) {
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
	last := ""
	for _, event := range events {
		eventGroup := strings.Join([]string{event.SessionID, event.PhaseID, event.ToolSurface}, "\x00")
		if eventGroup != group || !event.LiveProbe || event.Reused {
			continue
		}
		if event.IndexFreshnessToken == "" {
			return errors.New("capability cache: live probe trace contains an empty freshness token")
		}
		if seen[event.IndexFreshnessToken] {
			return fmt.Errorf("capability cache: duplicate live probe or freshness-token revert for %q", event.IndexFreshnessToken)
		}
		seen[event.IndexFreshnessToken] = true
		last = event.IndexFreshnessToken
	}
	if req.IndexFreshnessToken == last {
		return nil
	}
	if seen[req.IndexFreshnessToken] {
		return fmt.Errorf("capability cache: freshness token %q reverted after %q", req.IndexFreshnessToken, last)
	}
	return nil
}

func capabilityGenerationProbed(events []CapabilityProbeEvent, req CapabilityProbeRequest) bool {
	group := capabilityGroupKey(req)
	for _, event := range events {
		eventGroup := strings.Join([]string{event.SessionID, event.PhaseID, event.ToolSurface}, "\x00")
		if eventGroup == group && event.LiveProbe && !event.Reused &&
			event.IndexFreshnessToken == req.IndexFreshnessToken {
			return true
		}
	}
	return false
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
