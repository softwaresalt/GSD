// Package ops is the agent-safe operation substrate: typed operation results,
// a single operation registry, and the parameter validation shared by the
// CLI (`gsd op`) and MCP (`gsd mcp`) transports.
package ops

import (
	"encoding/json"
	"errors"
	"fmt"
	"math"
	"sort"
	"strconv"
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
		i, err := strconv.ParseInt(n.String(), 10, 64)
		if err == nil {
			return toInt(i)
		}
		f, ferr := n.Float64()
		if ferr != nil {
			return 0, false
		}
		return toInt(f)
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
