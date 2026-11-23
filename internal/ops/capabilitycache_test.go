package ops

import (
	"context"
	"errors"
	"os"
	"path/filepath"
	"runtime"
	"sync/atomic"
	"testing"
	"time"
)

func TestProbeWorkspaceLocalCapability(t *testing.T) {
	root := t.TempDir()
	binDir := filepath.Join(root, ".bin")
	if err := os.MkdirAll(binDir, 0o700); err != nil {
		t.Fatal(err)
	}
	testExecutable, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	leaf := "gsd"
	if runtime.GOOS == "windows" {
		leaf += ".exe"
	}
	raw, err := os.ReadFile(testExecutable)
	if err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(binDir, leaf), raw, 0o700); err != nil {
		t.Fatal(err)
	}
	health, err := ProbeWorkspaceLocalCapability(context.Background(), root, "gsd", "healthy")
	if err != nil || !health.Healthy || health.Status != "ok" {
		t.Fatalf("workspace-local capability probe: %#v %v", health, err)
	}
	if _, err := ProbeWorkspaceLocalCapability(context.Background(), root, "gsd", "fabricated"); err == nil {
		t.Fatal("unverified caller-declared status was accepted")
	}
}

func TestPhaseCapabilityCache(t *testing.T) {
	const marker = "240.006-T:TestPhaseCapabilityCache"

	t.Run("concurrent cold miss and durable reload", func(t *testing.T) {
		root := t.TempDir()
		cache := NewPhaseCapabilityCache(root)
		req := CapabilityProbeRequest{
			SessionID: "session-1", PhaseID: "ship-step-1", ToolSurface: "engram",
			IndexFreshnessToken: "token-v1",
		}
		var probes atomic.Int32
		probe := func(ctx context.Context) (SurfaceHealthSnapshot, error) {
			probes.Add(1)
			select {
			case <-time.After(50 * time.Millisecond):
				return SurfaceHealthSnapshot{Status: "ok", Healthy: true, LoadedInSession: true}, nil
			case <-ctx.Done():
				return SurfaceHealthSnapshot{}, ctx.Err()
			}
		}
		type outcome struct {
			reused bool
			err    error
		}
		ready := make(chan struct{})
		results := make(chan outcome, 2)
		for i := 0; i < 2; i++ {
			go func() {
				<-ready
				_, reused, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, probe)
				results <- outcome{reused: reused, err: err}
			}()
		}
		close(ready)
		first, second := <-results, <-results
		if first.err != nil || second.err != nil {
			t.Fatalf("%s: concurrent cache: %#v %#v", marker, first, second)
		}
		if probes.Load() != 1 || first.reused == second.reused {
			t.Fatalf("%s: probe count/reuse: probes=%d first=%#v second=%#v", marker, probes.Load(), first, second)
		}
		reloaded := NewPhaseCapabilityCache(root)
		_, reused, err := reloaded.ProbeOrReuseCapabilitySurface(context.Background(), req, probe)
		if err != nil || !reused || probes.Load() != 1 {
			t.Fatalf("%s: durable reload reused=%t probes=%d err=%v", marker, reused, probes.Load(), err)
		}
		trace, err := reloaded.ReadCapabilityTrace(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		probesInTrace, reusesInTrace := 0, 0
		for _, event := range trace {
			switch {
			case event.LiveProbe && !event.Reused:
				probesInTrace++
			case event.Reused:
				reusesInTrace++
			}
		}
		if probesInTrace != 1 || reusesInTrace < 2 {
			t.Fatalf("%s: durable follower reuse trace probes=%d reuses=%d events=%#v", marker, probesInTrace, reusesInTrace, trace)
		}
	})

	t.Run("generation change and revert admission", func(t *testing.T) {
		root := t.TempDir()
		cache := NewPhaseCapabilityCache(root)
		base := CapabilityProbeRequest{
			SessionID: "session-2", PhaseID: "stage-step-0", ToolSurface: "engram",
			IndexFreshnessToken: "token-v1",
		}
		probeOK := func(context.Context) (SurfaceHealthSnapshot, error) {
			return SurfaceHealthSnapshot{Status: "ok", Healthy: true, LoadedInSession: true}, nil
		}
		if _, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), base, probeOK); err != nil {
			t.Fatal(err)
		}
		if _, reused, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), base, probeOK); err != nil || !reused {
			t.Fatalf("%s: same generation reuse=%t err=%v", marker, reused, err)
		}
		if err := RunMandatoryIndexSync(context.Background(), root, func(context.Context) error { return nil }); err != nil {
			t.Fatal(err)
		}
		refreshed := base
		refreshed.IndexFreshnessToken = "token-v2"
		if _, reused, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), refreshed, probeOK); err != nil || reused {
			t.Fatalf("%s: refreshed generation reused=%t err=%v", marker, reused, err)
		}
		var admitted atomic.Int32
		duplicate := refreshed
		if _, reused, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), duplicate, func(context.Context) (SurfaceHealthSnapshot, error) {
			admitted.Add(1)
			return SurfaceHealthSnapshot{}, nil
		}); err != nil || !reused || admitted.Load() != 0 {
			t.Fatalf("%s: duplicate access did not reuse: reused=%t admitted=%d err=%v", marker, reused, admitted.Load(), err)
		}
		if _, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), base, probeOK); err == nil {
			t.Fatalf("%s: freshness-token revert after token-v2 was accepted", marker)
		}
		cleanTrace, err := cache.ReadCapabilityTrace(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		if cleanReport, verifyErr := VerifyPhaseCapabilityTrace(cleanTrace); verifyErr != nil || !cleanReport.Valid {
			t.Fatalf("%s: clean trace=%#v err=%v", marker, cleanReport, verifyErr)
		}
		if err := recordCapabilityMutation(context.Background(), root, func(current *capabilityCacheDocument) error {
			duplicateEvent := capabilityEvent(refreshed, "probe", true)
			duplicateEvent.TimestampUTC = time.Now().UTC().Format(time.RFC3339Nano)
			current.Events = append(current.Events, duplicateEvent)
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		next := refreshed
		next.IndexFreshnessToken = "token-v3"
		if _, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), next, func(context.Context) (SurfaceHealthSnapshot, error) {
			admitted.Add(1)
			return SurfaceHealthSnapshot{}, nil
		}); err == nil || admitted.Load() != 0 {
			t.Fatalf("%s: duplicate trace reached new admission: admitted=%d err=%v", marker, admitted.Load(), err)
		}
		trace, err := cache.ReadCapabilityTrace(context.Background())
		if err != nil {
			t.Fatal(err)
		}
		report, err := VerifyPhaseCapabilityTrace(trace)
		if err == nil || report.Valid {
			t.Fatalf("%s: trace=%#v err=%v events=%#v", marker, report, err, trace)
		}
		duplicateTrace := append(append([]CapabilityProbeEvent(nil), trace...), trace[len(trace)-1])
		if report, err := VerifyPhaseCapabilityTrace(duplicateTrace); err == nil || report.Valid {
			t.Fatalf("%s: duplicate trace accepted: %#v %v", marker, report, err)
		}
	})

	t.Run("failed and cancelled probes are not cached", func(t *testing.T) {
		root := t.TempDir()
		cache := NewPhaseCapabilityCache(root)
		req := CapabilityProbeRequest{
			SessionID: "session-3", PhaseID: "step", ToolSurface: "kbdb", IndexFreshnessToken: "token-v1",
		}
		probeFailure := errors.New("probe failed")
		if _, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (SurfaceHealthSnapshot, error) {
			return SurfaceHealthSnapshot{}, probeFailure
		}); !errors.Is(err, probeFailure) {
			t.Fatalf("%s: probe failure=%v", marker, err)
		}
		_, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (SurfaceHealthSnapshot, error) {
			return SurfaceHealthSnapshot{Status: "ok", Healthy: true}, nil
		})
		if err != nil {
			t.Fatalf("%s: retry after failure: %v", marker, err)
		}

		cancelReq := req
		cancelReq.SessionID = "session-cancel"
		cancelCtx, cancel := context.WithCancel(context.Background())
		cancelledCallback := make(chan struct{})
		release := make(chan struct{})
		go func() {
			close(cancelledCallback)
			time.Sleep(10 * time.Millisecond)
			cancel()
			close(release)
		}()
		_, _, err = cache.ProbeOrReuseCapabilitySurface(cancelCtx, cancelReq, func(ctx context.Context) (SurfaceHealthSnapshot, error) {
			<-cancelledCallback
			<-ctx.Done()
			return SurfaceHealthSnapshot{}, ctx.Err()
		})
		<-release
		if !errors.Is(err, context.Canceled) {
			t.Fatalf("%s: cancellation=%v", marker, err)
		}
		if _, reused, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), cancelReq, func(context.Context) (SurfaceHealthSnapshot, error) {
			return SurfaceHealthSnapshot{Status: "ok", Healthy: true}, nil
		}); err != nil || reused {
			t.Fatalf("%s: cancelled generation cached: reused=%t err=%v", marker, reused, err)
		}
	})

	t.Run("probe callback can mutate cache trace without deadlock", func(t *testing.T) {
		root := t.TempDir()
		cache := NewPhaseCapabilityCache(root)
		req := CapabilityProbeRequest{
			SessionID: "session-reentrant", PhaseID: "step", ToolSurface: "engram", IndexFreshnessToken: "token-v1",
		}
		verdictSeen := ToolSearchVerdict("")
		_, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(ctx context.Context) (SurfaceHealthSnapshot, error) {
			verdict, err := cache.EvaluateAndRecordDynamicToolSearch(ctx, DynamicToolSearchRequest{
				CapabilityProbeRequest: req, LoadedInSession: true, DynamicSearchHits: 0,
			})
			verdictSeen = verdict
			if err != nil {
				return SurfaceHealthSnapshot{}, err
			}
			return SurfaceHealthSnapshot{Status: "ok", Healthy: true, LoadedInSession: true}, nil
		})
		if err != nil || verdictSeen != ToolVerdictOKLoaded {
			t.Fatalf("%s: reentrant callback verdict=%q err=%v", marker, verdictSeen, err)
		}
	})

	t.Run("nested same-root probe fails without deadlocking", func(t *testing.T) {
		root := t.TempDir()
		cache := NewPhaseCapabilityCache(root)
		req := CapabilityProbeRequest{
			SessionID: "session-nested", PhaseID: "step", ToolSurface: "engram", IndexFreshnessToken: "token-v1",
		}
		ctx, cancel := context.WithTimeout(context.Background(), time.Second)
		defer cancel()
		nestedRejected := false
		_, _, err := cache.ProbeOrReuseCapabilitySurface(ctx, req, func(probeCtx context.Context) (SurfaceHealthSnapshot, error) {
			_, _, nestedErr := cache.ProbeOrReuseCapabilitySurface(probeCtx, req, func(context.Context) (SurfaceHealthSnapshot, error) {
				t.Fatal("nested probe callback was admitted")
				return SurfaceHealthSnapshot{}, nil
			})
			nestedRejected = errors.Is(nestedErr, ErrCapabilityProbeReentrant)
			return SurfaceHealthSnapshot{Status: "ok", Healthy: true, LoadedInSession: true}, nil
		})
		if err != nil || !nestedRejected {
			t.Fatalf("%s: nested probe err=%v rejected=%t", marker, err, nestedRejected)
		}
	})

	t.Run("panicking and exiting leaders finalize followers", func(t *testing.T) {
		t.Run("panic", func(t *testing.T) {
			root := t.TempDir()
			cache := NewPhaseCapabilityCache(root)
			req := CapabilityProbeRequest{
				SessionID: "session-panic", PhaseID: "step", ToolSurface: "engram", IndexFreshnessToken: "token-v1",
			}
			started := make(chan struct{})
			release := make(chan struct{})
			panicRecovered := make(chan any, 1)
			go func() {
				defer func() { panicRecovered <- recover() }()
				_, _, _ = cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (SurfaceHealthSnapshot, error) {
					close(started)
					<-release
					panic("probe boom")
				})
			}()
			<-started
			close(release)
			if recovered := <-panicRecovered; recovered != "probe boom" {
				t.Fatalf("%s: panic value=%v", marker, recovered)
			}
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, reused, err := cache.ProbeOrReuseCapabilitySurface(ctx, req, func(context.Context) (SurfaceHealthSnapshot, error) {
				return SurfaceHealthSnapshot{Status: "ok", Healthy: true}, nil
			})
			if err != nil || reused {
				t.Fatalf("%s: retry after panic reused=%t err=%v", marker, reused, err)
			}
		})
		t.Run("Goexit", func(t *testing.T) {
			root := t.TempDir()
			cache := NewPhaseCapabilityCache(root)
			req := CapabilityProbeRequest{
				SessionID: "session-goexit", PhaseID: "step", ToolSurface: "engram", IndexFreshnessToken: "token-v1",
			}
			exited := make(chan struct{})
			go func() {
				defer close(exited)
				_, _, _ = cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (SurfaceHealthSnapshot, error) {
					runtime.Goexit()
					return SurfaceHealthSnapshot{}, nil
				})
			}()
			<-exited
			ctx, cancel := context.WithTimeout(context.Background(), time.Second)
			defer cancel()
			_, reused, err := cache.ProbeOrReuseCapabilitySurface(ctx, req, func(context.Context) (SurfaceHealthSnapshot, error) {
				return SurfaceHealthSnapshot{Status: "ok", Healthy: true}, nil
			})
			if err != nil || reused {
				t.Fatalf("%s: retry after Goexit reused=%t err=%v", marker, reused, err)
			}
		})
	})

	t.Run("preseeded healthy projection is refused", func(t *testing.T) {
		root := t.TempDir()
		cache := NewPhaseCapabilityCache(root)
		req := CapabilityProbeRequest{
			SessionID: "session-preseed", PhaseID: "step", ToolSurface: "engram", IndexFreshnessToken: "token-v1",
		}
		resolved, err := resolveCapabilityRoot(root)
		if err != nil {
			t.Fatal(err)
		}
		runtimeRoot, err := ensureCapabilityRuntime(resolved)
		if err != nil {
			t.Fatal(err)
		}
		if err := runtimeRoot.Close(); err != nil {
			t.Fatal(err)
		}
		key := capabilityProjectionKey(resolved, req)
		seeded := CompactSurfaceProjection{
			SessionID: req.SessionID, PhaseID: req.PhaseID, ToolSurface: req.ToolSurface,
			IndexFreshnessToken: req.IndexFreshnessToken, WorkspaceRootDigest: capabilityWorkspaceDigest(resolved),
			Health: SurfaceHealthSnapshot{Status: "ok", Healthy: true, LoadedInSession: true},
		}
		if err := recordCapabilityMutation(context.Background(), resolved, func(current *capabilityCacheDocument) error {
			current.Projections[key] = seeded
			return nil
		}); err != nil {
			t.Fatal(err)
		}
		probed := false
		_, reused, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (SurfaceHealthSnapshot, error) {
			probed = true
			return SurfaceHealthSnapshot{}, nil
		})
		if err == nil || reused || probed {
			t.Fatalf("%s: unauthenticated projection err=%v reused=%t probed=%t", marker, err, reused, probed)
		}
	})

	t.Run("multi root and duplicate rebind isolation", func(t *testing.T) {
		for _, root := range []string{t.TempDir(), t.TempDir()} {
			cache := NewPhaseCapabilityCache(root)
			req := CapabilityProbeRequest{
				SessionID: "same", PhaseID: "step", ToolSurface: "engram", IndexFreshnessToken: "token-v1",
			}
			if _, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (SurfaceHealthSnapshot, error) {
				return SurfaceHealthSnapshot{Status: "ok", Healthy: true}, nil
			}); err != nil {
				t.Fatalf("%s: multi-root probe: %v", marker, err)
			}
			search := DynamicToolSearchRequest{CapabilityProbeRequest: req, LoadedInSession: true, RebindRequested: true}
			if verdict, err := cache.EvaluateAndRecordDynamicToolSearch(context.Background(), search); err != nil || verdict != ToolVerdictOKLoaded {
				t.Fatalf("%s: first rebind verdict=%q err=%v", marker, verdict, err)
			}
			if verdict, err := cache.EvaluateAndRecordDynamicToolSearch(context.Background(), search); err != nil || verdict != ToolVerdictRebindBlocked {
				t.Fatalf("%s: duplicate rebind verdict=%q err=%v", marker, verdict, err)
			}
		}
	})

	t.Run("token is required at admission", func(t *testing.T) {
		cache := NewPhaseCapabilityCache(t.TempDir())
		_, _, err := cache.ProbeOrReuseCapabilitySurface(context.Background(), CapabilityProbeRequest{
			SessionID: "session", PhaseID: "step", ToolSurface: "engram",
		}, func(context.Context) (SurfaceHealthSnapshot, error) {
			t.Fatal("probe callback reached despite missing token")
			return SurfaceHealthSnapshot{}, nil
		})
		if err == nil {
			t.Fatalf("%s: missing freshness token accepted", marker)
		}
	})

	t.Run("mandatory sync is never cached", func(t *testing.T) {
		root := t.TempDir()
		var syncs atomic.Int32
		for i := 0; i < 2; i++ {
			if err := RunMandatoryIndexSync(context.Background(), root, func(context.Context) error {
				syncs.Add(1)
				return nil
			}); err != nil {
				t.Fatalf("%s: mandatory sync: %v", marker, err)
			}
		}
		if syncs.Load() != 2 {
			t.Fatalf("%s: mandatory sync count=%d, want 2", marker, syncs.Load())
		}
	})
}
