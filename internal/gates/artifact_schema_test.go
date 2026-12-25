package gates

import (
	"reflect"
	"testing"
)

func TestDispositionComparisonTreatsArtifactSchemaOneAsAbsent(t *testing.T) {
	before := map[string]any{"id": "001-DL", "title": "Decision", "status": "queued"}
	for name, compare := range map[string]func(map[string]any) map[string]any{
		"archive": dispositionStableFields, "reconcile": dispositionReconcileFields,
	} {
		after := map[string]any{"id": "001-DL", "title": "Decision", "status": "archived", "artifact_schema": 1}
		if !reflect.DeepEqual(compare(before), compare(after)) {
			t.Fatalf("%s: adding artifact_schema 1 counted as a metadata change", name)
		}
		after["artifact_schema"] = 2
		if reflect.DeepEqual(compare(before), compare(after)) {
			t.Fatalf("%s: artifact_schema 2 must remain a change", name)
		}
	}
}
