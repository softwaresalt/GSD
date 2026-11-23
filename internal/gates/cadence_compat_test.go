package gates

import (
	"errors"
	"strings"
	"testing"
)

func TestSimulatePlanCadenceCompatibility(t *testing.T) {
	const marker = "240.002-T:TestSimulatePlanCadenceCompatibility"

	plan := []byte(`---
plan_id: cadence-plan
plan_revision: 7
---

### U1 (240.001-T): first

* **Wave**: ` + "`A`" + `
* **Cadence**: ` + "`per_task_full`" + `
* **Depends On**: none

### U2 (240.002-T): second

* **Wave**: ` + "`A`" + `
* **Cadence**: ` + "`wave_deferred`" + `
* **Depends On**: U1
* **Cadence Linkage**: ` + "`open_red`" + ` (IntroducedByTaskID: 240.001-T -> GreenMakerTaskID: 240.002-T)

### U3 (240.003-T): closing

* **Wave**: ` + "`A`" + `
* **Cadence**: ` + "`per_task_full`" + `
* **Depends On**: U2
`)

	graph, digest, err := ParsePlanUnitCadenceGraph(plan)
	if err != nil {
		t.Fatalf("%s: parse plan: %v", marker, err)
	}
	if len(graph.Tasks) != 3 || digest == "" {
		t.Fatalf("%s: parsed graph is incomplete: %#v digest=%q", marker, graph, digest)
	}
	result, err := SimulatePlanCadenceCompatibility(graph)
	if err != nil || !result.Valid {
		t.Fatalf("%s: pre-approval simulation failed: %#v %v", marker, result, err)
	}
	manifest := []byte("---\nplan_id: cadence-plan\nplan_revision: 7\nlatest_attempt: 1\nverdict: PASS\nlatest_artifact: review.md\nattempts:\n  - attempt: 1\n    verdict: PASS\n    plan_revision: 7\n    artifact: review.md\n---\n\n## Latest Review Summary\n\n* `plan_graph_digest_sha256: " + digest + "`\n")
	extracted, err := ExtractManifestPlanGraphDigest(manifest)
	if err != nil || extracted != digest {
		t.Fatalf("%s: manifest digest = %q, %v; want %q", marker, extracted, err, digest)
	}
	reconciled, err := ReconcileHarvestedCadenceGraph(graph, digest, CadenceApprovalAttestation{
		PlanID:           "cadence-plan",
		PlanRevision:     7,
		ManifestRaw:      manifest,
		ManifestPath:     "docs/reviews/cadence-plan-review.md",
		RecomputedDigest: digest,
	}, []TaskCadenceSpec{
		{TaskID: "240.001-T", ArtifactType: "task", UnitID: "U1", Wave: "A", Mode: CadencePerTaskFull},
		{TaskID: "240.002-T", ArtifactType: "task", UnitID: "U2", Wave: "A", Mode: CadenceWaveDeferred, DependsOn: []string{"240.001-T"}, OpenRed: []OpenRedAssertion{{IntroducedByTaskID: "240.001-T", GreenMakerTaskID: "240.002-T"}}},
		{TaskID: "240.003-T", ArtifactType: "task", UnitID: "U3", Wave: "A", Mode: CadencePerTaskFull, DependsOn: []string{"240.002-T"}},
		{TaskID: "240-F", ArtifactType: "feature"},
	})
	if err != nil || !reconciled.Valid {
		t.Fatalf("%s: pre-claim reconciliation failed: %#v %v", marker, reconciled, err)
	}

	jsonReceipt := `{"Time":"2026-11-22T00:00:00Z","Action":"run","Package":"example","Test":"TestExecutorRed"}
{"Time":"2026-11-22T00:00:00Z","Action":"output","Package":"example","Test":"TestExecutorRed","Output":"240.002-T:TestExecutorRed\n"}
{"Time":"2026-11-22T00:00:00Z","Action":"fail","Package":"example","Test":"TestExecutorRed","Elapsed":0.01}
{"Time":"2026-11-22T00:00:00Z","Action":"fail","Package":"example","Elapsed":0.01}
`
	if err := ValidateExecutorRedReceipt(RedReceiptProof{
		RawStdout:                  []byte(jsonReceipt),
		ExpectedRosterAssertionIDs: []string{"240.002-T:TestExecutorRed"},
		ExitCode:                   1,
	}); err != nil {
		t.Fatalf("%s: genuine JSON receipt rejected: %v", marker, err)
	}

	err = ValidateExecutorRedReceipt(RedReceiptProof{
		RawStdout:                  []byte("240.002-T:TestExecutorRed\n"),
		ExpectedRosterAssertionIDs: []string{"240.002-T:TestExecutorRed"},
		ExitCode:                   1,
	})
	if !errors.Is(err, ErrVacuousRedReceipt) || !strings.Contains(err.Error(), "RED_RECEIPT_VACUOUS") {
		t.Fatalf("%s: sentinel-only receipt accepted or misclassified: %v", marker, err)
	}
}
