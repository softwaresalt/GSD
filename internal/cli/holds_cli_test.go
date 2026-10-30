package cli

import (
	"bytes"
	"encoding/json"
	"testing"
)

const holdTaskFM = "---\nartifact_type: task\nid: 9.001-T\nstatus: queued\ntitle: t\n---\n"

func TestGatePreClaimHoldShapeHardening(t *testing.T) {
	cases := []struct {
		name, shipmentFields, rawLabels string
		extraQueue                      map[string]string
		wantToken                       string
	}{
		{name: "structured custom_fields.hold", shipmentFields: "    hold:\n        reason: wait\n    items:\n        - 9.001-T\n", wantToken: "SHIPMENT_ON_HOLD"},
		{name: "numeric custom_fields.on_hold", shipmentFields: "    on_hold: 1\n    items:\n        - 9.001-T\n", wantToken: "SHIPMENT_ON_HOLD"},
		{name: "scalar labels on-hold", shipmentFields: "    items:\n        - 9.001-T\n", rawLabels: "labels: on-hold\n", wantToken: "SHIPMENT_ON_HOLD"},
		{name: "non-string labels element", shipmentFields: "    items:\n        - 9.001-T\n", rawLabels: "labels:\n    - {a: b}\n", wantToken: "STASH_HOLD_SCAN_UNAVAILABLE"},
		{name: "non-map custom_fields", extraQueue: map[string]string{"bad.md": "---\nartifact_type: task\nid: 8.001-T\nstatus: queued\ncustom_fields: nope\n---\n"}, shipmentFields: "    items:\n        - 9.001-T\n", wantToken: "STASH_HOLD_SCAN_UNAVAILABLE"},
		{name: "duplicate queue id", extraQueue: map[string]string{"copy.md": holdTaskFM}, shipmentFields: "    items:\n        - 9.001-T\n", wantToken: "STASH_HOLD_SCAN_UNAVAILABLE"},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			ws := topoFixture(t, "feat/nine", c.shipmentFields)
			if c.rawLabels != "" {
				holdWriteFile(t, ws, ".backlogit/queue/9-S.md", "---\nartifact_type: shipment\nid: 9-S\nstatus: active\ntitle: Nine\n"+c.rawLabels+"custom_fields:\n"+c.shipmentFields+"---\n")
			}
			holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", holdTaskFM)
			for name, body := range c.extraQueue {
				holdWriteFile(t, ws, ".backlogit/queue/"+name, body)
			}
			p, rc := runTopo(t, ws, "pre_claim")
			if rc != 1 || p["status"] != "block" || p["token"] != c.wantToken {
				t.Fatalf("want block %s: rc=%d %v", c.wantToken, rc, p)
			}
		})
	}
}

func TestGateDAGReadinessDegradesOnDuplicateQueueID(t *testing.T) {
	ws := t.TempDir()
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T.md", holdTaskFM)
	holdWriteFile(t, ws, ".backlogit/queue/9.001-T-copy.md", holdTaskFM)
	assertDAGReadinessDegraded(t, ws)
}

// With no queue directory the hold scan sees an empty queue, so only the DAG load
// (which reads the archive directory) can detect the duplicate id.
func TestGateDAGReadinessDegradesOnDAGLoadError(t *testing.T) {
	ws := t.TempDir()
	holdWriteFile(t, ws, ".backlogit/archive/9.001-T.md", holdTaskFM)
	holdWriteFile(t, ws, ".backlogit/archive/9.001-T-copy.md", holdTaskFM)
	assertDAGReadinessDegraded(t, ws)
}

func assertDAGReadinessDegraded(t *testing.T, ws string) {
	t.Helper()
	var out, errb bytes.Buffer
	if rc := Run([]string{"gate", "dag-readiness", "--workspace", ws, "--json"}, &out, &errb); rc != 0 {
		t.Fatalf("rc=%d %s", rc, errb.String())
	}
	var p map[string]any
	if err := json.Unmarshal(out.Bytes(), &p); err != nil {
		t.Fatal(err)
	}
	if p["status"] != "degraded" || p["authorizes_claim"] != false || p["next_eligible"] != nil {
		t.Fatalf("must degrade dag-readiness: %v", p)
	}
}
