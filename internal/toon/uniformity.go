package toon

import (
	"bytes"
	"encoding/json"
)

const (
	// DefaultMinUniformity is the minimum adaptive object-collection uniformity.
	DefaultMinUniformity = 0.60
	// DefaultMaxTabularDepth is the deepest shape allowed to remain tabular.
	DefaultMaxTabularDepth = 4
)

// ShapeMetrics describes adaptive TOON suitability.
type ShapeMetrics struct {
	MaxDepth          int
	Uniformity        float64
	ObjectCollections int
}

// WithMinUniformity sets the adaptive object-collection uniformity threshold.
func WithMinUniformity(uniformity float64) Option {
	return optionFunc(func(o *options) { o.minUniformity = uniformity })
}

// WithMaxTabularDepth sets the adaptive tabular depth threshold.
func WithMaxTabularDepth(depth int) Option {
	return optionFunc(func(o *options) { o.maxTabularDepth = depth })
}

// AnalyzeShape reports container depth and object-collection uniformity.
func AnalyzeShape(v any) ShapeMetrics {
	normalized, err := normalizeValue(v, DefaultMaxInputDepth)
	if err != nil {
		return ShapeMetrics{Uniformity: 1}
	}
	return analyzeNormalizedShape(normalized)
}

func analyzeNormalizedShape(normalized any) ShapeMetrics {
	metrics := shapeMetrics{}
	metrics.visit(normalized, 0)
	uniformity := 1.0
	if metrics.collections > 0 {
		uniformity = float64(metrics.uniform) / float64(metrics.collections)
	}
	return ShapeMetrics{
		MaxDepth:          metrics.maxDepth,
		Uniformity:        uniformity,
		ObjectCollections: metrics.collections,
	}
}

type shapeMetrics struct {
	maxDepth    int
	collections int
	uniform     int
}

func (m *shapeMetrics) visit(value any, depth int) {
	switch typed := value.(type) {
	case Object:
		next := depth + 1
		if next > m.maxDepth {
			m.maxDepth = next
		}
		if len(typed) >= 2 && allObjectFields(typed) && uniformObjectRows(objectValues(typed)) {
			m.collections++
			m.uniform++
		} else if len(typed) >= 2 && allObjectFields(typed) {
			m.collections++
		}
		for _, field := range typed {
			m.visit(field.Value, next)
		}
	case []any:
		next := depth + 1
		if next > m.maxDepth {
			m.maxDepth = next
		}
		containsObject := false
		for _, item := range typed {
			if _, ok := item.(Object); ok {
				containsObject = true
				break
			}
		}
		if containsObject {
			m.collections++
			if uniformObjectRows(typed) {
				m.uniform++
			}
		}
		for _, item := range typed {
			m.visit(item, next)
		}
	}
}

func allObjectFields(object Object) bool {
	for _, field := range object {
		value, ok := field.Value.(Object)
		if !ok || len(value) == 0 {
			return false
		}
	}
	return true
}

func objectValues(object Object) []any {
	values := make([]any, len(object))
	for i, field := range object {
		values[i] = field.Value
	}
	return values
}

func uniformObjectRows(values []any) bool {
	if len(values) == 0 {
		return false
	}
	first, ok := values[0].(Object)
	if !ok || len(first) == 0 {
		return false
	}
	for _, raw := range values[1:] {
		object, ok := raw.(Object)
		if !ok || len(object) != len(first) {
			return false
		}
		for _, field := range first {
			value, exists := findObjectValue(object, field.Key)
			if !exists {
				return false
			}
			if !sameShape(field.Value, value) {
				return false
			}
		}
	}
	return true
}

func findObjectValue(object Object, key string) (any, bool) {
	for _, field := range object {
		if field.Key == key {
			return field.Value, true
		}
	}
	return nil, false
}

func sameShape(left, right any) bool {
	switch left := left.(type) {
	case Object:
		right, ok := right.(Object)
		return ok && uniformObjectRows([]any{left, right})
	case []any:
		right, ok := right.([]any)
		if !ok {
			return false
		}
		if len(left) != len(right) {
			return false
		}
		for i := range left {
			switch left[i].(type) {
			case Object, []any:
				if !sameShape(left[i], right[i]) {
					return false
				}
			default:
				switch right[i].(type) {
				case Object, []any:
					return false
				}
			}
		}
		return true
	default:
		switch right.(type) {
		case Object, []any:
			return false
		default:
			return true
		}
	}
}

func hasEmptyObjectKey(value any) bool {
	switch typed := value.(type) {
	case Object:
		for _, field := range typed {
			if field.Key == "" || hasEmptyObjectKey(field.Value) {
				return true
			}
		}
	case []any:
		for _, item := range typed {
			if hasEmptyObjectKey(item) {
				return true
			}
		}
	}
	return false
}

// EncodeAdaptive emits TOON when the shape is suitable and compact JSON otherwise.
func EncodeAdaptive(v any, opts ...EncodeOption) ([]byte, FormatKind, error) {
	o := resolvedOptions(opts)
	if err := validateOptions(o); err != nil {
		return nil, "", err
	}
	normalized, err := normalizeValue(v, o.maxInputDepth)
	if err != nil {
		return nil, "", err
	}
	metrics := analyzeNormalizedShape(normalized)
	if hasEmptyObjectKey(normalized) ||
		metrics.MaxDepth > o.maxTabularDepth ||
		(metrics.ObjectCollections > 0 && metrics.Uniformity < o.minUniformity) {
		payload, err := marshalJSON(normalized)
		return payload, FormatKindJSON, err
	}
	payload, err := encodeDocument(normalized, o.delimiter)
	return payload, FormatKindTOON, err
}

// EncodeJSONBytesAdaptive adaptively encodes one JSON document.
func EncodeJSONBytesAdaptive(raw []byte, opts ...EncodeOption) ([]byte, FormatKind, error) {
	o := resolvedOptions(opts)
	value, err := decodeJSON(raw, o)
	if err != nil {
		return nil, "", err
	}
	return EncodeAdaptive(value, opts...)
}

// EncodeJSONStreamAdaptive adaptively encodes a JSONL stream.
func EncodeJSONStreamAdaptive(raw []byte, opts ...EncodeOption) ([]byte, FormatKind, error) {
	o := resolvedOptions(opts)
	value, err := decodeJSONStream(raw, o)
	if err != nil {
		return nil, "", err
	}
	return EncodeAdaptive(value, opts...)
}

// DecodeAdaptive losslessly decodes either adaptive TOON or compact JSON.
func DecodeAdaptive(raw []byte, opts ...DecodeOption) (any, error) {
	o := resolvedOptions(opts)
	if err := validateInput(raw, o); err != nil {
		return nil, err
	}
	trimmed := bytes.TrimSpace(raw)
	if len(trimmed) == 0 {
		return Decode(raw, opts...)
	}
	if trimmed[0] == '{' || (trimmed[0] == '[' && json.Valid(trimmed)) {
		return decodeJSON(trimmed, o)
	}
	return Decode(raw, opts...)
}
