// Package ops is the agent-safe operation substrate: typed operation results,
// a single operation registry, and the parameter validation shared by the
// CLI (`gsd op`) and MCP (`gsd mcp`) transports.
package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"math/big"
	"sort"
	"strings"
)

// ParamType is the declared type of an operation parameter.
type ParamType string

// Supported parameter types.
const (
	ParamString ParamType = "string"
	ParamInt    ParamType = "integer"
	ParamBool   ParamType = "boolean"
)

// ParamSpec declares one operation parameter.
type ParamSpec struct {
	Name        string    `json:"name"`
	Type        ParamType `json:"type"`
	Required    bool      `json:"required"`
	Description string    `json:"description"`
}

// OperationResult is the typed outcome every operation returns.
type OperationResult struct {
	Outcome string         `json:"outcome"`
	OK      bool           `json:"ok"`
	Code    string         `json:"code,omitempty"`
	Message string         `json:"message,omitempty"`
	Data    map[string]any `json:"data,omitempty"`
}

// ParamError is the fail-closed error returned for invalid parameters.
type ParamError struct {
	Code    string
	Message string
}

func (e *ParamError) Error() string { return e.Code + ": " + e.Message }

// ValidateResult rejects a result without an Outcome token.
func ValidateResult(res OperationResult) error {
	if strings.TrimSpace(res.Outcome) == "" {
		return errors.New("operation result has an empty outcome token")
	}
	if _, err := json.Marshal(res); err != nil {
		return fmt.Errorf("operation result is not JSON-serializable: %w", err)
	}
	return nil
}

func invalid(format string, a ...any) error {
	return &ParamError{Code: "INVALID_PARAMS", Message: fmt.Sprintf(format, a...)}
}

// ValidateParams validates raw against specs and returns a new map of
// normalized values (strings, ints, bools). It fails closed on unknown keys,
// missing required parameters, and wrong-typed values; raw is never mutated.
func ValidateParams(specs []ParamSpec, raw map[string]any) (map[string]any, error) {
	declared := make(map[string]ParamSpec, len(specs))
	for _, s := range specs {
		declared[s.Name] = s
	}
	keys := make([]string, 0, len(raw))
	for k := range raw {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	for _, k := range keys {
		if _, ok := declared[k]; !ok {
			return nil, invalid("unknown parameter %q", k)
		}
	}
	out := make(map[string]any, len(raw))
	for _, s := range specs {
		v, present := raw[s.Name]
		if !present {
			if s.Required {
				return nil, invalid("missing required parameter %q", s.Name)
			}
			continue
		}
		norm, err := normalize(s, v)
		if err != nil {
			return nil, err
		}
		out[s.Name] = norm
	}
	return out, nil
}

func normalize(s ParamSpec, v any) (any, error) {
	switch s.Type {
	case ParamString:
		if str, ok := v.(string); ok {
			return str, nil
		}
	case ParamBool:
		if b, ok := v.(bool); ok {
			return b, nil
		}
	case ParamInt:
		if n, ok := toInt(v); ok {
			return n, nil
		}
	default:
		return nil, invalid("parameter %q has unsupported type %q", s.Name, s.Type)
	}
	return nil, invalid("parameter %q must be of type %s", s.Name, s.Type)
}

// jsonNumberToInt converts a JSON number literal to int using exact rational
// arithmetic, so integrality and int bounds are decided before any conversion
// (no float64 rounding of values such as 1.0000000000000001 or 2^53+1).
func jsonNumberToInt(lit string) (int, bool) {
	// Bound the literal so a huge exponent cannot force a huge allocation.
	if lit == "" || len(lit) > 64 || strings.ContainsAny(lit, "/ ") {
		return 0, false
	}
	r, ok := new(big.Rat).SetString(lit)
	if !ok || !r.IsInt() {
		return 0, false
	}
	num := r.Num()
	if !num.IsInt64() {
		return 0, false
	}
	i := num.Int64()
	if i < math.MinInt || i > math.MaxInt {
		return 0, false
	}
	return int(i), true
}

func toInt(v any) (int, bool) {
	switch n := v.(type) {
	case int:
		return n, true
	case int64:
		if n < math.MinInt || n > math.MaxInt {
			return 0, false
		}
		return int(n), true
	case json.Number:
		return jsonNumberToInt(n.String())
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) || n != math.Trunc(n) {
			return 0, false
		}
		// float64(math.MaxInt) rounds up to 2^63, so use a strict upper bound.
		if n < float64(math.MinInt) || n >= float64(math.MaxInt) {
			return 0, false
		}
		return int(n), true
	}
	return 0, false
}
