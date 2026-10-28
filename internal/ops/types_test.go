package ops

import (
	"encoding/json"
	"errors"
	"math"
	"reflect"
	"testing"
)

func TestOperationResultJSONRoundTrip(t *testing.T) {
	in := OperationResult{Outcome: "DONE", OK: true, Code: "C", Message: "m", Data: map[string]any{"k": "v"}}
	b, err := json.Marshal(in)
	if err != nil {
		t.Fatal(err)
	}
	var out OperationResult
	if err := json.Unmarshal(b, &out); err != nil {
		t.Fatal(err)
	}
	if !reflect.DeepEqual(in, out) {
		t.Fatalf("round trip mismatch: %+v vs %+v", in, out)
	}
}

func TestValidateResultRejectsEmptyOutcome(t *testing.T) {
	if err := ValidateResult(OperationResult{OK: true}); err == nil {
		t.Fatal("expected error for empty outcome")
	}
	if err := ValidateResult(OperationResult{Outcome: "X"}); err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
}

func TestValidateParams(t *testing.T) {
	specs := []ParamSpec{
		{Name: "title", Type: ParamString, Required: true},
		{Name: "max_len", Type: ParamInt},
		{Name: "force", Type: ParamBool},
	}
	tests := []struct {
		name    string
		raw     map[string]any
		want    map[string]any
		wantErr bool
	}{
		{"valid", map[string]any{"title": "t", "max_len": 5, "force": true}, map[string]any{"title": "t", "max_len": 5, "force": true}, false},
		{"required only", map[string]any{"title": "t"}, map[string]any{"title": "t"}, false},
		{"nil raw with required", nil, nil, true},
		{"missing required", map[string]any{"max_len": 1}, nil, true},
		{"unknown key", map[string]any{"title": "t", "bogus": 1}, nil, true},
		{"empty string ok", map[string]any{"title": ""}, map[string]any{"title": ""}, false},
		{"int for string", map[string]any{"title": 3}, nil, true},
		{"string for int", map[string]any{"title": "t", "max_len": "5"}, nil, true},
		{"bool for int", map[string]any{"title": "t", "max_len": true}, nil, true},
		{"string for bool", map[string]any{"title": "t", "force": "true"}, nil, true},
		{"int64", map[string]any{"title": "t", "max_len": int64(7)}, map[string]any{"title": "t", "max_len": 7}, false},
		{"integral float64", map[string]any{"title": "t", "max_len": float64(15)}, map[string]any{"title": "t", "max_len": 15}, false},
		{"json.Number", map[string]any{"title": "t", "max_len": json.Number("9")}, map[string]any{"title": "t", "max_len": 9}, false},
		{"json.Number fractional", map[string]any{"title": "t", "max_len": json.Number("1.5")}, nil, true},
		{"json.Number sub-ulp fraction", map[string]any{"title": "t", "max_len": json.Number("1.0000000000000001")}, nil, true},
		{"json.Number 2^53+1 decimal", map[string]any{"title": "t", "max_len": json.Number("9007199254740993.5")}, nil, true},
		{"json.Number below MinInt64", map[string]any{"title": "t", "max_len": json.Number("-9223372036854775809")}, nil, true},
		{"json.Number above MaxInt64", map[string]any{"title": "t", "max_len": json.Number("9223372036854775808")}, nil, true},
		{"json.Number integral exponent", map[string]any{"title": "t", "max_len": json.Number("1e2")}, map[string]any{"title": "t", "max_len": 100}, false},
		{"json.Number integral decimal", map[string]any{"title": "t", "max_len": json.Number("12.0")}, map[string]any{"title": "t", "max_len": 12}, false},
		{"json.Number huge exponent", map[string]any{"title": "t", "max_len": json.Number("1e999999999")}, nil, true},
		{"json.Number fraction literal", map[string]any{"title": "t", "max_len": json.Number("4/2")}, nil, true},
		{"fractional float", map[string]any{"title": "t", "max_len": 1.5}, nil, true},
		{"NaN", map[string]any{"title": "t", "max_len": math.NaN()}, nil, true},
		{"Inf", map[string]any{"title": "t", "max_len": math.Inf(1)}, nil, true},
		{"huge float", map[string]any{"title": "t", "max_len": 1e30}, nil, true},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			got, err := ValidateParams(specs, tc.raw)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error, got %v", got)
				}
				var pe *ParamError
				if !errors.As(err, &pe) || pe.Code != "INVALID_PARAMS" {
					t.Fatalf("expected ParamError INVALID_PARAMS, got %v", err)
				}
				return
			}
			if err != nil {
				t.Fatalf("unexpected error: %v", err)
			}
			if !reflect.DeepEqual(got, tc.want) {
				t.Fatalf("got %#v want %#v", got, tc.want)
			}
		})
	}
}

func TestValidateParamsDoesNotMutateInput(t *testing.T) {
	raw := map[string]any{"n": float64(3)}
	if _, err := ValidateParams([]ParamSpec{{Name: "n", Type: ParamInt}}, raw); err != nil {
		t.Fatal(err)
	}
	if _, ok := raw["n"].(float64); !ok {
		t.Fatal("input map was mutated")
	}
}

func TestValidateResultRejectsNonSerializableData(t *testing.T) {
	for name, data := range map[string]any{
		"nan": math.NaN(), "posinf": math.Inf(1), "chan": make(chan int), "func": func() {},
	} {
		if err := ValidateResult(OperationResult{Outcome: "X", Data: map[string]any{"k": data}}); err == nil {
			t.Fatalf("%s: expected serialization error", name)
		}
	}
}
