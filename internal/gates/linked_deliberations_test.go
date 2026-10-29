package gates

import (
	"reflect"
	"testing"
)

func TestDiscoverLinkedDeliberationsSourceDeliberationID(t *testing.T) {
	ship := map[string]any{"id": "001-S"}
	members := map[string]map[string]any{
		"001.001-T": {"custom_fields": map[string]any{"source_deliberation_id": "010-DL"}},
		"001.002-T": {"custom_fields": map[string]any{"source_deliberation_id": []any{"011-DL", "010-DL"}}},
		"001.003-T": {"custom_fields": map[string]any{"source_deliberation_id": "not-a-deliberation"}},
	}
	got := discoverLinkedDeliberations(ship, members)
	want := map[string][]string{
		"010-DL": {"001.001-T", "001.002-T"},
		"011-DL": {"001.002-T"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %v, want %v", got, want)
	}
}
