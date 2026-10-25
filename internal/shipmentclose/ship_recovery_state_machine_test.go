package shipmentclose

import (
	"encoding/json"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
)

type recEvent struct {
	Type               string `json:"type"`
	Candidates         int    `json:"candidates"`
	Anomaly            bool   `json:"anomaly"`
	RestoresNextAction bool   `json:"restores_next_action"`
}

type recTrace struct {
	ID     string     `json:"id"`
	Expect string     `json:"expect"`
	Reason string     `json:"reason"`
	Rule   string     `json:"rule"`
	Events []recEvent `json:"events"`
}

type recFixture struct {
	Mirror           string     `json:"mirror"`
	MirrorForbidden  []string   `json:"mirror_forbidden"`
	MirrorAnchors    []string   `json:"mirror_anchors"`
	FI13Order        []string   `json:"fi13_order"`
	ClosedVocabulary []string   `json:"closed_vocabulary"`
	Traces           []recTrace `json:"traces"`
}

func recRoot(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("cannot resolve test file path")
	}
	return filepath.Join(filepath.Dir(file), "..", "..")
}

func loadRecovery(t *testing.T) recFixture {
	t.Helper()
	data, err := os.ReadFile(filepath.Join(recRoot(t), "tests", "fixtures", "ship_activation", "recovery_traces.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f recFixture
	if err := json.Unmarshal(data, &f); err != nil {
		t.Fatal(err)
	}
	return f
}

// recoveryCheck models the Restore Contract and recovery protocol. It returns
// "" when the trace is accepted, otherwise the rejection reason.
func recoveryCheck(f recFixture, events []recEvent) string {
	vocab := map[string]bool{}
	for _, v := range f.ClosedVocabulary {
		vocab[v] = true
	}
	stage := map[string]int{}
	for i, s := range f.FI13Order {
		stage[s] = i + 1
	}
	last, candidates, anomaly := 0, 0, false
	for _, e := range events {
		if !vocab[e.Type] {
			return "unknown_event"
		}
		if anomaly {
			return "anomaly_requires_handoff"
		}
		confirmed := last >= stage["confirm"]
		switch e.Type {
		case "memory_restore", "next_action_restore", "context_overflow_resume":
			if last < stage["anomaly_check"] {
				if e.Type == "context_overflow_resume" {
					return "context_overflow_resume_without_validated_checkpoint"
				}
				return "memory_restore_before_enumeration_and_anomaly_check"
			}
			if candidates == 0 {
				return "context_overflow_resume_without_validated_checkpoint"
			}
			if !confirmed {
				return "candidate_without_select_owner_confirm"
			}
			if last < stage["prune"] {
				return "memory_restore_before_restore_and_prune"
			}
			if e.Type == "memory_restore" {
				return "docs_memory_restore_forbidden"
			}
			continue
		}
		s := stage[e.Type]
		if s != last+1 {
			return "out_of_order:" + e.Type
		}
		if s > stage["anomaly_check"] && candidates == 0 {
			return "no_candidate"
		}
		last = s
		switch e.Type {
		case "enumerate":
			candidates = e.Candidates
		case "anomaly_check":
			anomaly = e.Anomaly
		}
	}
	return ""
}

func TestRecoveryMirrorAnchors(t *testing.T) {
	f := loadRecovery(t)
	data, err := os.ReadFile(filepath.Join(recRoot(t), filepath.FromSlash(f.Mirror)))
	if err != nil {
		t.Fatal(err)
	}
	text := strings.Join(strings.Fields(string(data)), " ")
	for _, bad := range f.MirrorForbidden {
		if strings.Contains(text, bad) {
			t.Errorf("rendered mirror contains %q", bad)
		}
	}
	for _, a := range f.MirrorAnchors {
		if !strings.Contains(text, strings.Join(strings.Fields(a), " ")) {
			t.Errorf("mirror missing anchor %q", a)
		}
	}
	if !strings.Contains(text, "docs/memory/") {
		t.Error("mirror should say docs/memory/")
	}
}

func TestRecoveryFixtureTraces(t *testing.T) {
	f := loadRecovery(t)
	for _, tr := range f.Traces {
		t.Run(tr.ID, func(t *testing.T) {
			if tr.Rule == "" {
				t.Error("trace must cite a rule")
			}
			got := recoveryCheck(f, tr.Events)
			switch tr.Expect {
			case "accept":
				if got != "" {
					t.Errorf("expected accept, rejected: %s", got)
				}
			case "reject":
				if got != tr.Reason {
					t.Errorf("expected reject %q, got %q", tr.Reason, got)
				}
			default:
				t.Fatalf("bad expect %q", tr.Expect)
			}
		})
	}
}

func TestRecoveryEveryAdjacentSwapRejected(t *testing.T) {
	f := loadRecovery(t)
	if len(f.FI13Order) != 9 {
		t.Fatalf("FI-13 order has %d steps, want 9", len(f.FI13Order))
	}
	build := func(order []string) []recEvent {
		ev := make([]recEvent, len(order))
		for i, s := range order {
			ev[i] = recEvent{Type: s}
			if s == "enumerate" {
				ev[i].Candidates = 1
			}
		}
		return ev
	}
	if got := recoveryCheck(f, build(f.FI13Order)); got != "" {
		t.Fatalf("canonical order rejected: %s", got)
	}
	for i := 0; i+1 < len(f.FI13Order); i++ {
		order := append([]string(nil), f.FI13Order...)
		order[i], order[i+1] = order[i+1], order[i]
		if got := recoveryCheck(f, build(order)); got == "" {
			t.Errorf("swap of %s/%s accepted", f.FI13Order[i], f.FI13Order[i+1])
		}
	}
}
