package ops

import (
	"context"
	"sync/atomic"
	"testing"
	"time"
)

func TestPhaseCapabilityCache(t *testing.T) {
	const marker = "240.006-T:TestPhaseCapabilityCache"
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
		case <-time.After(100 * time.Millisecond):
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
	first := <-results
	second := <-results
	if first.err != nil || second.err != nil {
		t.Fatalf("%s: concurrent cache: %#v %#v", marker, first, second)
	}
	if probes.Load() != 1 || !(first.reused != second.reused) {
		t.Fatalf("%s: probe count/reuse: probes=%d first=%#v second=%#v", marker, probes.Load(), first, second)
	}
	verdict, err := cache.EvaluateAndRecordDynamicToolSearch(context.Background(), DynamicToolSearchRequest{
		CapabilityProbeRequest: req, LoadedInSession: true, DynamicSearchHits: 0,
	})
	if err != nil || verdict != ToolVerdictOKLoaded {
		t.Fatalf("%s: dynamic search verdict=%q err=%v", marker, verdict, err)
	}
	var syncs atomic.Int32
	if err := RunMandatoryIndexSync(context.Background(), root, func(context.Context) error {
		syncs.Add(1)
		return nil
	}); err != nil || syncs.Load() != 1 {
		t.Fatalf("%s: mandatory sync count=%d err=%v", marker, syncs.Load(), err)
	}
}
