// Package toon provides strict TOON v4.4 encoding and decoding.
package toon

import (
	"bytes"
	"encoding/json"
	"fmt"
	"io"
	"math"
	"reflect"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"
)

const (
	// DefaultMaxInputBytes bounds JSON and TOON ingress.
	DefaultMaxInputBytes = 16 << 20
	// DefaultMaxInputDepth bounds decoded and encoded container nesting.
	DefaultMaxInputDepth = 64
	// maxCanonicalDecimalLength caps exponent expansion while retaining decimal form for ordinary numbers.
	maxCanonicalDecimalLength = 64
)

// Field preserves an object's key and value order.
type Field struct {
	Key   string
	Value any
}

// Object preserves source object ordering during strict round trips.
type Object []Field

// FormatKind identifies an adaptive payload's wire format.
type FormatKind string

const (
	// FormatKindTOON identifies a TOON payload.
	FormatKindTOON FormatKind = "toon"
	// FormatKindJSON identifies a compact JSON payload.
	FormatKindJSON FormatKind = "json"
)

// DecodeError reports strict TOON syntax errors with one-based line context.
type DecodeError struct {
	Line int
	Err  error
}

// Error implements error.
func (e *DecodeError) Error() string {
	return fmt.Sprintf("line %d: %v", e.Line, e.Err)
}

// Unwrap exposes the underlying decode failure.
func (e *DecodeError) Unwrap() error {
	return e.Err
}

type options struct {
	maxInputBytes   int
	maxInputDepth   int
	delimiter       rune
	minUniformity   float64
	maxTabularDepth int
}

// Option configures TOON encoding or decoding.
type Option interface {
	apply(*options)
}

type optionFunc func(*options)

func (f optionFunc) apply(o *options) {
	f(o)
}

// EncodeOption configures an encode operation.
type EncodeOption = Option

// DecodeOption configures a decode operation.
type DecodeOption = Option

// WithMaxInputBytes sets the ingress byte bound.
func WithMaxInputBytes(n int) Option {
	return optionFunc(func(o *options) { o.maxInputBytes = n })
}

// WithMaxInputDepth sets the ingress and in-memory container-depth bound.
func WithMaxInputDepth(n int) Option {
	return optionFunc(func(o *options) { o.maxInputDepth = n })
}

// WithDelimiter selects comma, tab, or pipe tabular delimiters.
func WithDelimiter(delimiter rune) Option {
	return optionFunc(func(o *options) { o.delimiter = delimiter })
}

func setRedMarker(string) {}

func resolvedOptions(opts []Option) options {
	o := options{
		maxInputBytes:   DefaultMaxInputBytes,
		maxInputDepth:   DefaultMaxInputDepth,
		delimiter:       ',',
		minUniformity:   DefaultMinUniformity,
		maxTabularDepth: DefaultMaxTabularDepth,
	}
	for _, opt := range opts {
		if opt != nil {
			opt.apply(&o)
		}
	}
	if o.maxInputBytes <= 0 {
		o.maxInputBytes = DefaultMaxInputBytes
	}
	if o.maxInputDepth <= 0 {
		o.maxInputDepth = DefaultMaxInputDepth
	}
	if o.minUniformity <= 0 || o.minUniformity > 1 {
		o.minUniformity = DefaultMinUniformity
	}
	if o.maxTabularDepth <= 0 {
		o.maxTabularDepth = DefaultMaxTabularDepth
	}
	return o
}

func validateOptions(o options) error {
	switch o.delimiter {
	case ',', '\t', '|':
		return nil
	default:
		return fmt.Errorf("invalid delimiter %q", o.delimiter)
	}
}

// Encode strictly encodes a value as TOON v4.4.
func Encode(v any, opts ...EncodeOption) ([]byte, error) {
	o := resolvedOptions(opts)
	if err := validateOptions(o); err != nil {
		return nil, err
	}
	value, err := normalizeValue(v, o.maxInputDepth)
	if err != nil {
		return nil, err
	}
	return encodeDocument(value, o.delimiter)
}

// EncodeJSONBytes strictly encodes one JSON document as TOON v4.4.
func EncodeJSONBytes(raw []byte, opts ...EncodeOption) ([]byte, error) {
	o := resolvedOptions(opts)
	value, err := decodeJSON(raw, o)
	if err != nil {
		return nil, err
	}
	return Encode(value, opts...)
}

// EncodeJSONStream converts JSONL input to one TOON array document.
func EncodeJSONStream(raw []byte, opts ...EncodeOption) ([]byte, error) {
	o := resolvedOptions(opts)
	value, err := decodeJSONStream(raw, o)
	if err != nil {
		return nil, err
	}
	return Encode(value, opts...)
}

// Decode strictly decodes one TOON v4.4 document.
func Decode(raw []byte, opts ...DecodeOption) (any, error) {
	o := resolvedOptions(opts)
	if err := validateInput(raw, o); err != nil {
		return nil, err
	}
	p := newToonParser(raw, o.maxInputDepth)
	value, err := p.parseDocument()
	if err != nil {
		return nil, err
	}
	normalized, err := normalizeValue(value, o.maxInputDepth)
	if err != nil {
		line := 1
		if len(p.lines) > 0 {
			line = p.lines[len(p.lines)-1].number
		}
		return nil, &DecodeError{Line: line, Err: err}
	}
	return normalized, nil
}

// DecodeToJSON decodes TOON v4.4 and emits compact JSON.
func DecodeToJSON(raw []byte, opts ...DecodeOption) ([]byte, error) {
	value, err := Decode(raw, opts...)
	if err != nil {
		return nil, err
	}
	return marshalJSON(value)
}

func validateInput(raw []byte, o options) error {
	if !utf8.Valid(raw) {
		return fmt.Errorf("input is not valid UTF-8")
	}
	if len(raw) > o.maxInputBytes {
		return fmt.Errorf("input exceeds %d bytes", o.maxInputBytes)
	}
	return nil
}

func normalizeValue(v any, maxDepth int) (any, error) {
	value, err := normalizeAt(v, 0, maxDepth)
	if err != nil {
		return nil, err
	}
	return value, nil
}

func normalizeAt(v any, depth, maxDepth int) (any, error) {
	switch value := v.(type) {
	case nil:
		return nil, nil
	case Object:
		return normalizeObject(value, depth, maxDepth)
	case map[string]any:
		keys := make([]string, 0, len(value))
		for key := range value {
			keys = append(keys, key)
		}
		sort.Strings(keys)
		fields := make(Object, 0, len(keys))
		for _, key := range keys {
			fields = append(fields, Field{Key: key, Value: value[key]})
		}
		return normalizeObject(fields, depth, maxDepth)
	case json.Number:
		return canonicalNumber(string(value))
	case string:
		if !utf8.ValidString(value) {
			return nil, fmt.Errorf("string is not valid UTF-8")
		}
		return value, nil
	case bool:
		return value, nil
	case float32:
		return normalizeFloat(float64(value), 32)
	case float64:
		return normalizeFloat(value, 64)
	case int:
		return json.Number(strconv.FormatInt(int64(value), 10)), nil
	case int8:
		return json.Number(strconv.FormatInt(int64(value), 10)), nil
	case int16:
		return json.Number(strconv.FormatInt(int64(value), 10)), nil
	case int32:
		return json.Number(strconv.FormatInt(int64(value), 10)), nil
	case int64:
		return json.Number(strconv.FormatInt(value, 10)), nil
	case uint:
		return json.Number(strconv.FormatUint(uint64(value), 10)), nil
	case uint8:
		return json.Number(strconv.FormatUint(uint64(value), 10)), nil
	case uint16:
		return json.Number(strconv.FormatUint(uint64(value), 10)), nil
	case uint32:
		return json.Number(strconv.FormatUint(uint64(value), 10)), nil
	case uint64:
		return json.Number(strconv.FormatUint(value, 10)), nil
	case []Object:
		out := make([]any, len(value))
		for i := range value {
			out[i] = value[i]
		}
		return normalizeSequence(out, depth, maxDepth)
	case []any:
		return normalizeSequence(value, depth, maxDepth)
	}

	rv := reflect.ValueOf(v)
	if rv.Kind() == reflect.Slice || rv.Kind() == reflect.Array {
		out := make([]any, rv.Len())
		for i := range out {
			out[i] = rv.Index(i).Interface()
		}
		return normalizeSequence(out, depth, maxDepth)
	}

	raw, err := json.Marshal(v)
	if err != nil {
		return nil, fmt.Errorf("cannot encode value: %w", err)
	}
	return decodeJSON(raw, options{
		maxInputBytes: max(DefaultMaxInputBytes, len(raw)),
		maxInputDepth: maxDepth,
		delimiter:     ',',
	})
}

func normalizeSequence(values []any, depth, maxDepth int) ([]any, error) {
	if depth+1 > maxDepth {
		return nil, fmt.Errorf("container depth %d exceeds limit %d", depth+1, maxDepth)
	}
	out := make([]any, len(values))
	for i := range values {
		normalized, err := normalizeAt(values[i], depth+1, maxDepth)
		if err != nil {
			return nil, err
		}
		out[i] = normalized
	}
	return out, nil
}

func normalizeObject(fields Object, depth, maxDepth int) (Object, error) {
	if depth+1 > maxDepth {
		return Object{}, fmt.Errorf("container depth %d exceeds limit %d", depth+1, maxDepth)
	}
	seen := make(map[string]struct{}, len(fields))
	out := make(Object, 0, len(fields))
	for _, field := range fields {
		if !utf8.ValidString(field.Key) {
			return nil, fmt.Errorf("object key is not valid UTF-8")
		}
		if _, exists := seen[field.Key]; exists {
			return nil, fmt.Errorf("duplicate object key %q", field.Key)
		}
		seen[field.Key] = struct{}{}
		value, err := normalizeAt(field.Value, depth+1, maxDepth)
		if err != nil {
			return nil, err
		}
		out = append(out, Field{Key: field.Key, Value: value})
	}
	return out, nil
}

func normalizeFloat(value float64, bits int) (json.Number, error) {
	if math.IsNaN(value) || math.IsInf(value, 0) {
		return "", fmt.Errorf("non-finite float is not a JSON number")
	}
	if value == 0 {
		return json.Number("0"), nil
	}
	return canonicalNumber(strconv.FormatFloat(value, 'g', -1, bits))
}

func canonicalNumber(raw string) (json.Number, error) {
	if raw == "" {
		return "", fmt.Errorf("empty number")
	}
	sign := ""
	body := raw
	if body[0] == '+' {
		return "", fmt.Errorf("invalid JSON number %q", raw)
	}
	if body[0] == '-' {
		sign = "-"
		body = body[1:]
	}
	exponent := 0
	hasExponent := false
	if index := strings.IndexAny(body, "eE"); index >= 0 {
		hasExponent = true
		value, err := strconv.ParseInt(body[index+1:], 10, 32)
		if err != nil {
			return "", fmt.Errorf("invalid number exponent %q", raw)
		}
		exponent = int(value)
		body = body[:index]
	}
	parts := strings.Split(body, ".")
	if len(parts) > 2 || parts[0] == "" || (len(parts[0]) > 1 && parts[0][0] == '0') {
		return "", fmt.Errorf("invalid JSON number %q", raw)
	}
	intPart := parts[0]
	fracPart := ""
	if len(parts) == 2 {
		fracPart = parts[1]
		if fracPart == "" {
			return "", fmt.Errorf("invalid JSON number %q", raw)
		}
	}
	for _, part := range []string{intPart, fracPart} {
		for i := range part {
			if part[i] < '0' || part[i] > '9' {
				return "", fmt.Errorf("invalid JSON number %q", raw)
			}
		}
	}
	digits := intPart + fracPart
	decimalPos := int64(len(intPart)) + int64(exponent)
	allZero := strings.Trim(digits, "0") == ""
	if allZero {
		return json.Number("0"), nil
	}

	expandedLength := int64(len(digits))
	switch {
	case decimalPos <= 0:
		expandedLength = 2 - decimalPos + int64(len(digits))
	case decimalPos >= int64(len(digits)):
		expandedLength = decimalPos
	default:
		expandedLength++
	}
	if hasExponent && expandedLength > maxCanonicalDecimalLength {
		return canonicalScientificNumber(sign, digits, decimalPos), nil
	}

	var rendered string
	switch {
	case decimalPos <= 0:
		rendered = "0." + strings.Repeat("0", int(-decimalPos)) + digits
	case decimalPos >= int64(len(digits)):
		rendered = digits + strings.Repeat("0", int(decimalPos)-len(digits))
	default:
		rendered = digits[:int(decimalPos)] + "." + digits[int(decimalPos):]
	}
	if dot := strings.IndexByte(rendered, '.'); dot >= 0 {
		rendered = strings.TrimRight(rendered, "0")
		rendered = strings.TrimSuffix(rendered, ".")
	}
	return json.Number(sign + rendered), nil
}

func canonicalScientificNumber(sign, digits string, decimalPos int64) json.Number {
	first := 0
	for first < len(digits) && digits[first] == '0' {
		first++
	}
	last := len(digits)
	for last > first+1 && digits[last-1] == '0' {
		last--
	}
	significand := digits[first:last]
	if len(significand) > 1 {
		significand = significand[:1] + "." + significand[1:]
	}
	scientificExponent := decimalPos - int64(first) - 1
	exponentSign := "+"
	if scientificExponent < 0 {
		exponentSign = "-"
		scientificExponent = -scientificExponent
	}
	return json.Number(sign + significand + "e" + exponentSign + strconv.FormatInt(scientificExponent, 10))
}

type fieldNode struct {
	name     string
	children []fieldNode
}

func encodeDocument(value any, delimiter rune) ([]byte, error) {
	var lines []string
	encodeValueLines(&lines, value, "", 0, delimiter)
	return []byte(strings.Join(lines, "\n")), nil
}

func encodeValueLines(lines *[]string, value any, key string, depth int, delimiter rune) {
	indent := strings.Repeat("  ", depth)
	switch typed := value.(type) {
	case Object:
		if key == "" {
			if fields := extractKeyedFields(typed); fields != nil {
				encodeKeyed(lines, "", typed, fields, depth, delimiter)
				return
			}
			encodeObject(lines, typed, depth, delimiter)
			return
		}
		if fields := extractKeyedFields(typed); fields != nil {
			encodeKeyed(lines, key, typed, fields, depth, delimiter)
			return
		}
		*lines = append(*lines, indent+encodeKey(key)+":")
		encodeObject(lines, typed, depth+1, delimiter)
	case []any:
		encodeArray(lines, key, typed, depth, delimiter)
	default:
		encoded := encodePrimitive(typed, delimiter)
		if key == "" {
			*lines = append(*lines, encoded)
		} else {
			*lines = append(*lines, indent+encodeKey(key)+": "+encoded)
		}
	}
}

func encodeObject(lines *[]string, object Object, depth int, delimiter rune) {
	for _, field := range object {
		encodeValueLines(lines, field.Value, field.Key, depth, delimiter)
	}
}

func encodeArray(lines *[]string, key string, values []any, depth int, delimiter rune) {
	indent := strings.Repeat("  ", depth)
	if len(values) == 0 {
		if key == "" {
			*lines = append(*lines, indent+"[]")
		} else {
			*lines = append(*lines, indent+encodeKey(key)+": []")
		}
		return
	}
	if allPrimitive(values) {
		joined := make([]string, len(values))
		for i := range values {
			joined[i] = encodePrimitive(values[i], delimiter)
		}
		*lines = append(*lines, indent+formatArrayHeader(key, len(values), nil, false, delimiter)+" "+strings.Join(joined, string(delimiter)))
		return
	}
	if fields := extractTabularFields(values); fields != nil {
		*lines = append(*lines, indent+formatArrayHeader(key, len(values), fields, false, delimiter))
		for _, raw := range values {
			leaves := collectLeaves(raw.(Object), fields)
			cells := make([]string, len(leaves))
			for i := range leaves {
				cells[i] = encodePrimitive(leaves[i], delimiter)
			}
			*lines = append(*lines, strings.Repeat("  ", depth+1)+strings.Join(cells, string(delimiter)))
		}
		return
	}
	*lines = append(*lines, indent+formatArrayHeader(key, len(values), nil, false, delimiter))
	for _, item := range values {
		encodeListItem(lines, item, depth+1, delimiter)
	}
}

func encodeListItem(lines *[]string, item any, depth int, delimiter rune) {
	indent := strings.Repeat("  ", depth)
	switch typed := item.(type) {
	case Object:
		if len(typed) == 0 {
			*lines = append(*lines, indent+"-")
			return
		}
		first := typed[0]
		rest := typed[1:]
		switch firstValue := first.Value.(type) {
		case []any:
			if fields := extractTabularFields(firstValue); fields != nil {
				*lines = append(*lines, indent+"- "+formatArrayHeader(first.Key, len(firstValue), fields, false, delimiter))
				for _, row := range firstValue {
					leaves := collectLeaves(row.(Object), fields)
					cells := make([]string, len(leaves))
					for i := range leaves {
						cells[i] = encodePrimitive(leaves[i], delimiter)
					}
					*lines = append(*lines, strings.Repeat("  ", depth+2)+strings.Join(cells, string(delimiter)))
				}
				encodeObject(lines, rest, depth+1, delimiter)
				return
			}
		}
		*lines = append(*lines, encodeFirstObjectLine(first, depth, delimiter))
		encodeRemainingFirstValue(lines, first.Value, depth+2, delimiter)
		encodeObject(lines, rest, depth+1, delimiter)
	case []any:
		if allPrimitive(typed) {
			parts := make([]string, len(typed))
			for i := range typed {
				parts[i] = encodePrimitive(typed[i], delimiter)
			}
			line := formatArrayHeader("", len(typed), nil, false, delimiter)
			if len(typed) > 0 {
				line += " " + strings.Join(parts, string(delimiter))
			}
			*lines = append(*lines, indent+"- "+line)
		} else {
			*lines = append(*lines, indent+"- "+formatArrayHeader("", len(typed), nil, false, delimiter))
			for _, nested := range typed {
				encodeListItem(lines, nested, depth+1, delimiter)
			}
		}
	default:
		*lines = append(*lines, indent+"- "+encodePrimitive(item, delimiter))
	}
}

func encodeFirstObjectLine(field Field, depth int, delimiter rune) string {
	indent := strings.Repeat("  ", depth)
	key := encodeKey(field.Key)
	switch value := field.Value.(type) {
	case Object:
		return indent + "- " + key + ":"
	case []any:
		if len(value) == 0 {
			return indent + "- " + key + ": []"
		}
		if allPrimitive(value) {
			parts := make([]string, len(value))
			for i := range value {
				parts[i] = encodePrimitive(value[i], delimiter)
			}
			return indent + "- " + formatArrayHeader(field.Key, len(value), nil, false, delimiter) + " " + strings.Join(parts, string(delimiter))
		}
		return indent + "- " + formatArrayHeader(field.Key, len(value), nil, false, delimiter)
	default:
		return indent + "- " + key + ": " + encodePrimitive(value, delimiter)
	}
}

func encodeRemainingFirstValue(lines *[]string, value any, depth int, delimiter rune) {
	switch typed := value.(type) {
	case Object:
		encodeObject(lines, typed, depth, delimiter)
	case []any:
		if len(typed) > 0 && !allPrimitive(typed) && extractTabularFields(typed) == nil {
			for _, nested := range typed {
				encodeListItem(lines, nested, depth, delimiter)
			}
		}
	}
}

func encodeKeyed(lines *[]string, key string, object Object, fields []fieldNode, depth int, delimiter rune) {
	*lines = append(*lines, strings.Repeat("  ", depth)+formatArrayHeader(key, len(object), fields, true, delimiter))
	for _, field := range object {
		leaves := collectLeaves(field.Value.(Object), fields)
		cells := make([]string, len(leaves))
		for i := range leaves {
			cells[i] = encodePrimitive(leaves[i], delimiter)
		}
		*lines = append(*lines, strings.Repeat("  ", depth+1)+encodeKey(field.Key)+": "+strings.Join(cells, string(delimiter)))
	}
}

func allPrimitive(values []any) bool {
	for _, value := range values {
		if _, ok := value.(Object); ok {
			return false
		}
		if _, ok := value.([]any); ok {
			return false
		}
	}
	return true
}

func extractTabularFields(values []any) []fieldNode {
	if len(values) == 0 {
		return nil
	}
	rows := make([]Object, len(values))
	for i, value := range values {
		row, ok := value.(Object)
		if !ok || len(row) == 0 {
			return nil
		}
		rows[i] = row
	}
	return classifyRows(rows)
}

func extractKeyedFields(object Object) []fieldNode {
	if len(object) < 2 {
		return nil
	}
	rows := make([]Object, len(object))
	for i, field := range object {
		row, ok := field.Value.(Object)
		if !ok || len(row) == 0 {
			return nil
		}
		rows[i] = row
	}
	return classifyRows(rows)
}

func classifyRows(rows []Object) []fieldNode {
	first := rows[0]
	for _, row := range rows[1:] {
		if len(row) != len(first) {
			return nil
		}
		seen := objectKeys(row)
		for _, field := range first {
			if _, ok := seen[field.Key]; !ok {
				return nil
			}
		}
	}
	fields := make([]fieldNode, 0, len(first))
	for _, field := range first {
		column := make([]any, len(rows))
		for i, row := range rows {
			column[i] = objectValue(row, field.Key)
		}
		node, ok := classifyColumn(field.Key, column)
		if !ok {
			return nil
		}
		fields = append(fields, node)
	}
	return fields
}

func classifyColumn(name string, values []any) (fieldNode, bool) {
	primitive := true
	for _, value := range values {
		switch value.(type) {
		case Object, []any:
			primitive = false
		}
	}
	if primitive {
		return fieldNode{name: name}, true
	}
	rows := make([]Object, len(values))
	for i, value := range values {
		object, ok := value.(Object)
		if !ok || len(object) == 0 {
			return fieldNode{}, false
		}
		rows[i] = object
	}
	children := classifyRows(rows)
	if children == nil {
		return fieldNode{}, false
	}
	return fieldNode{name: name, children: children}, true
}

func objectKeys(object Object) map[string]struct{} {
	keys := make(map[string]struct{}, len(object))
	for _, field := range object {
		keys[field.Key] = struct{}{}
	}
	return keys
}

func objectValue(object Object, key string) any {
	for _, field := range object {
		if field.Key == key {
			return field.Value
		}
	}
	return nil
}

func collectLeaves(object Object, fields []fieldNode) []any {
	leaves := make([]any, 0, leafCount(fields))
	for _, field := range fields {
		value := objectValue(object, field.name)
		if field.children != nil {
			leaves = append(leaves, collectLeaves(value.(Object), field.children)...)
		} else {
			leaves = append(leaves, value)
		}
	}
	return leaves
}

func leafCount(fields []fieldNode) int {
	count := 0
	for _, field := range fields {
		if field.children != nil {
			count += leafCount(field.children)
		} else {
			count++
		}
	}
	return count
}

func formatArrayHeader(key string, count int, fields []fieldNode, keyed bool, delimiter rune) string {
	var builder strings.Builder
	if key != "" {
		builder.WriteString(encodeKey(key))
	}
	builder.WriteByte('[')
	builder.WriteString(strconv.Itoa(count))
	if keyed {
		builder.WriteByte(':')
	}
	if delimiter != ',' {
		builder.WriteRune(delimiter)
	}
	builder.WriteByte(']')
	if fields != nil {
		builder.WriteByte('{')
		builder.WriteString(formatFields(fields, delimiter))
		builder.WriteByte('}')
	}
	builder.WriteByte(':')
	return builder.String()
}

func formatFields(fields []fieldNode, delimiter rune) string {
	parts := make([]string, len(fields))
	for i, field := range fields {
		parts[i] = encodeKey(field.name)
		if field.children != nil {
			parts[i] += "{" + formatFields(field.children, delimiter) + "}"
		}
	}
	return strings.Join(parts, string(delimiter))
}

var numericLike = regexp.MustCompile(`^[+-]?[0-9]+(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)
var numericLiteral = regexp.MustCompile(`^-?(?:0|[1-9][0-9]*)(?:\.[0-9]+)?(?:[eE][+-]?[0-9]+)?$`)

func encodePrimitive(value any, delimiter rune) string {
	switch typed := value.(type) {
	case nil:
		return "null"
	case bool:
		return strconv.FormatBool(typed)
	case json.Number:
		number, _ := canonicalNumber(string(typed))
		return string(number)
	case string:
		if safeUnquoted(typed, delimiter) {
			return typed
		}
		return `"` + escapeString(typed) + `"`
	default:
		return fmt.Sprint(value)
	}
}

func safeUnquoted(value string, delimiter rune) bool {
	if value == "" || value[0] == ' ' || value[0] == '\t' || value[len(value)-1] == ' ' || value[len(value)-1] == '\t' {
		return false
	}
	switch value {
	case "true", "false", "null":
		return false
	}
	if numericLike.MatchString(value) || strings.HasPrefix(value, "-") || strings.HasPrefix(value, "#") || strings.HasPrefix(value, "\ufeff") {
		return false
	}
	if strings.ContainsRune(value, delimiter) {
		return false
	}
	for _, r := range value {
		if r <= 0x1f || strings.ContainsRune(":\"\\[]{}", r) {
			return false
		}
	}
	return true
}

func encodeKey(key string) string {
	if validKey(key) {
		return key
	}
	return `"` + escapeString(key) + `"`
}

func validKey(key string) bool {
	if key == "" || !((key[0] >= 'A' && key[0] <= 'Z') || (key[0] >= 'a' && key[0] <= 'z') || key[0] == '_') {
		return false
	}
	for i := 1; i < len(key); i++ {
		c := key[i]
		if !((c >= 'A' && c <= 'Z') || (c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '_' || c == '.') {
			return false
		}
	}
	return true
}

func escapeString(value string) string {
	var builder strings.Builder
	for _, r := range value {
		switch r {
		case '\\':
			builder.WriteString(`\\`)
		case '"':
			builder.WriteString(`\"`)
		case '\n':
			builder.WriteString(`\n`)
		case '\r':
			builder.WriteString(`\r`)
		case '\t':
			builder.WriteString(`\t`)
		default:
			if r < 0x20 {
				fmt.Fprintf(&builder, `\u%04x`, r)
			} else {
				builder.WriteRune(r)
			}
		}
	}
	return builder.String()
}

func decodeJSON(raw []byte, o options) (any, error) {
	if err := validateInput(raw, o); err != nil {
		return nil, err
	}
	if len(bytes.TrimSpace(raw)) == 0 {
		return nil, fmt.Errorf("JSON input is empty")
	}
	if err := validateJSONSurrogates(raw); err != nil {
		return nil, err
	}
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.UseNumber()
	value, err := decodeJSONTokens(decoder, o.maxInputDepth)
	if err != nil {
		return nil, err
	}
	if _, err := decoder.Token(); err != io.EOF {
		if err == nil {
			return nil, fmt.Errorf("trailing JSON content")
		}
		return nil, fmt.Errorf("invalid trailing JSON content: %w", err)
	}
	normalized, err := normalizeValue(value, o.maxInputDepth)
	if err != nil {
		return nil, err
	}
	return normalized, nil
}

func decodeJSONTokens(decoder *json.Decoder, maxDepth int) (any, error) {
	token, err := decoder.Token()
	if err != nil {
		return nil, err
	}
	return decodeJSONTokenValue(decoder, token, 0, maxDepth)
}

func decodeJSONTokenValue(decoder *json.Decoder, token json.Token, depth, maxDepth int) (any, error) {
	delim, ok := token.(json.Delim)
	if !ok {
		return token, nil
	}
	switch delim {
	case '{':
		if depth+1 > maxDepth {
			return nil, fmt.Errorf("container depth %d exceeds limit %d", depth+1, maxDepth)
		}
		object := Object{}
		seen := make(map[string]struct{})
		for decoder.More() {
			keyToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			key, ok := keyToken.(string)
			if !ok {
				return nil, fmt.Errorf("object key is not a string")
			}
			if _, duplicate := seen[key]; duplicate {
				return nil, fmt.Errorf("duplicate object key %q", key)
			}
			seen[key] = struct{}{}
			valueToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			value, err := decodeJSONTokenValue(decoder, valueToken, depth+1, maxDepth)
			if err != nil {
				return nil, err
			}
			object = append(object, Field{Key: key, Value: value})
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim('}') {
			return nil, fmt.Errorf("unterminated JSON object")
		}
		return object, nil
	case '[':
		if depth+1 > maxDepth {
			return nil, fmt.Errorf("container depth %d exceeds limit %d", depth+1, maxDepth)
		}
		array := make([]any, 0)
		for decoder.More() {
			valueToken, err := decoder.Token()
			if err != nil {
				return nil, err
			}
			value, err := decodeJSONTokenValue(decoder, valueToken, depth+1, maxDepth)
			if err != nil {
				return nil, err
			}
			array = append(array, value)
		}
		end, err := decoder.Token()
		if err != nil || end != json.Delim(']') {
			return nil, fmt.Errorf("unterminated JSON array")
		}
		return array, nil
	default:
		return nil, fmt.Errorf("unexpected JSON delimiter %q", delim)
	}
}

func decodeJSONStream(raw []byte, o options) (any, error) {
	if err := validateInput(raw, o); err != nil {
		return nil, err
	}
	lines := bytes.Split(raw, []byte{'\n'})
	values := make([]any, 0, min(len(lines), 256))
	saw := false
	for _, line := range lines {
		line = bytes.TrimSpace(line)
		if len(line) == 0 {
			continue
		}
		value, err := decodeJSON(line, o)
		if err != nil {
			return nil, fmt.Errorf("invalid JSONL record %d: %w", len(values)+1, err)
		}
		saw = true
		values = append(values, value)
	}
	if !saw {
		return nil, fmt.Errorf("JSONL input is empty")
	}
	return normalizeSequence(values, 0, o.maxInputDepth)
}

func validateJSONSurrogates(raw []byte) error {
	inString := false
	escaped := false
	for i := 0; i < len(raw); i++ {
		c := raw[i]
		if !inString {
			if c == '"' {
				inString = true
			}
			continue
		}
		if escaped {
			if c != 'u' {
				escaped = false
				continue
			}
			if i+4 >= len(raw) {
				return fmt.Errorf("truncated Unicode escape")
			}
			code, err := strconv.ParseUint(string(raw[i+1:i+5]), 16, 16)
			if err != nil {
				return fmt.Errorf("invalid Unicode escape")
			}
			i += 4
			if code >= 0xD800 && code <= 0xDBFF {
				if i+6 >= len(raw) || raw[i+1] != '\\' || raw[i+2] != 'u' {
					return fmt.Errorf("unpaired high surrogate")
				}
				low, err := strconv.ParseUint(string(raw[i+3:i+7]), 16, 16)
				if err != nil || low < 0xDC00 || low > 0xDFFF {
					return fmt.Errorf("unpaired high surrogate")
				}
				i += 6
			} else if code >= 0xDC00 && code <= 0xDFFF {
				return fmt.Errorf("unpaired low surrogate")
			}
			escaped = false
			continue
		}
		switch c {
		case '\\':
			escaped = true
		case '"':
			inString = false
		}
	}
	return nil
}

func marshalJSON(value any) ([]byte, error) {
	var buffer bytes.Buffer
	if err := appendJSON(&buffer, value); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func appendJSON(buffer *bytes.Buffer, value any) error {
	switch typed := value.(type) {
	case nil:
		buffer.WriteString("null")
	case bool:
		buffer.WriteString(strconv.FormatBool(typed))
	case json.Number:
		number, err := canonicalNumber(string(typed))
		if err != nil {
			return err
		}
		buffer.WriteString(string(number))
	case string:
		encoded, err := jsonString(typed)
		if err != nil {
			return err
		}
		buffer.Write(encoded)
	case Object:
		buffer.WriteByte('{')
		seen := make(map[string]struct{}, len(typed))
		for i, field := range typed {
			if _, duplicate := seen[field.Key]; duplicate {
				return fmt.Errorf("duplicate object key %q", field.Key)
			}
			seen[field.Key] = struct{}{}
			if i > 0 {
				buffer.WriteByte(',')
			}
			key, err := jsonString(field.Key)
			if err != nil {
				return err
			}
			buffer.Write(key)
			buffer.WriteByte(':')
			if err := appendJSON(buffer, field.Value); err != nil {
				return err
			}
		}
		buffer.WriteByte('}')
	case []any:
		buffer.WriteByte('[')
		for i, item := range typed {
			if i > 0 {
				buffer.WriteByte(',')
			}
			if err := appendJSON(buffer, item); err != nil {
				return err
			}
		}
		buffer.WriteByte(']')
	default:
		return fmt.Errorf("unsupported normalized JSON type %T", value)
	}
	return nil
}

func jsonString(value string) ([]byte, error) {
	if !utf8.ValidString(value) {
		return nil, fmt.Errorf("string is not valid UTF-8")
	}
	var buffer bytes.Buffer
	encoder := json.NewEncoder(&buffer)
	encoder.SetEscapeHTML(false)
	if err := encoder.Encode(value); err != nil {
		return nil, err
	}
	return bytes.TrimSuffix(buffer.Bytes(), []byte{'\n'}), nil
}

type toonLine struct {
	raw     string
	content string
	depth   int
	number  int
}

type toonParser struct {
	lines      []toonLine
	blankLines []int
	index      int
	maxDepth   int
}

func newToonParser(raw []byte, maxDepth int) *toonParser {
	rawLines := strings.Split(string(raw), "\n")
	lines := make([]toonLine, 0, len(rawLines))
	blankLines := make([]int, 0)
	for i, rawLine := range rawLines {
		rawLine = strings.TrimSuffix(rawLine, "\r")
		if i == 0 {
			rawLine = strings.TrimPrefix(rawLine, "\ufeff")
		}
		space := 0
		for space < len(rawLine) && rawLine[space] == ' ' {
			space++
		}
		if space < len(rawLine) && rawLine[space] == '\t' {
			lines = append(lines, toonLine{raw: rawLine, number: i + 1, depth: -1, content: strings.TrimRight(rawLine[space:], " ")})
			continue
		}
		content := strings.TrimRight(rawLine[space:], " ")
		if content == "" {
			blankLines = append(blankLines, i+1)
			continue
		}
		if strings.HasPrefix(content, "#") {
			continue
		}
		lines = append(lines, toonLine{raw: rawLine, content: content, depth: space / 2, number: i + 1})
		if space%2 != 0 {
			lines[len(lines)-1].depth = -1
		}
	}
	return &toonParser{lines: lines, blankLines: blankLines, maxDepth: maxDepth}
}

func (p *toonParser) parseDocument() (any, error) {
	for _, line := range p.lines {
		if line.depth < 0 {
			return nil, p.decodeError(line, "invalid indentation")
		}
		if line.depth > p.maxDepth {
			return nil, p.decodeError(line, "container depth %d exceeds limit %d", line.depth, p.maxDepth)
		}
	}
	if len(p.lines) == 0 {
		return Object{}, nil
	}
	first := p.lines[0]
	if first.depth != 0 {
		return nil, p.decodeError(first, "over-indented root line")
	}
	if first.content == "[]" {
		p.index++
		return p.finishRoot([]any{}, first)
	}
	header, isHeader, err := parseArrayHeader(first.content, p.maxDepth)
	if err != nil {
		return nil, p.decodeError(first, "%v", err)
	}
	if isHeader {
		p.index++
		if header.key == "" {
			value, err := p.parseHeaderValue(header, first, 0)
			if err != nil {
				return nil, err
			}
			return p.finishRoot(value, first)
		}
	}
	if !containsUnquoted(first.content, ':') {
		if len(p.lines) > 1 {
			return nil, p.decodeError(first, "top-level document must be an object or array")
		}
		p.index++
		value, err := parsePrimitive(first.content)
		if err != nil {
			return nil, p.decodeError(first, "%v", err)
		}
		return value, nil
	}
	p.index = 0
	object, err := p.parseObject(0)
	if err != nil {
		return nil, err
	}
	if p.index != len(p.lines) {
		return nil, p.decodeError(p.lines[p.index], "trailing root garbage")
	}
	return object, nil
}

func (p *toonParser) finishRoot(value any, line toonLine) (any, error) {
	if p.index != len(p.lines) {
		return nil, p.decodeError(p.lines[p.index], "unexpected content after document root")
	}
	return value, nil
}

func (p *toonParser) parseObject(depth int) (Object, error) {
	object := Object{}
	seen := make(map[string]struct{})
	for p.index < len(p.lines) {
		line := p.lines[p.index]
		if line.depth < depth {
			break
		}
		if line.depth != depth {
			return nil, p.decodeError(line, "expected indentation depth %d", depth)
		}
		p.index++
		key, value, err := p.parseLineValue(line, depth)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[key]; duplicate {
			return nil, p.decodeError(line, "duplicate sibling key %q", key)
		}
		seen[key] = struct{}{}
		object = append(object, Field{Key: key, Value: value})
	}
	return object, nil
}

func (p *toonParser) parseLineValue(line toonLine, baseDepth int) (string, any, error) {
	header, isHeader, err := parseArrayHeader(line.content, p.maxDepth)
	if err != nil {
		return "", nil, p.decodeError(line, "%v", err)
	}
	if isHeader {
		if header.key == "" {
			return "", nil, p.decodeError(line, "keyless array header is not valid in an object")
		}
		value, err := p.parseHeaderValue(header, line, baseDepth)
		return header.key, value, err
	}
	key, end, err := parseKey(line.content)
	if err != nil {
		return "", nil, p.decodeError(line, "%v", err)
	}
	rest := trimSpaces(line.content[end:])
	if rest == "" {
		if p.index < len(p.lines) && p.lines[p.index].depth > baseDepth {
			next := p.lines[p.index]
			if next.depth > baseDepth+1 {
				return "", nil, p.decodeError(next, "indentation depth jump")
			}
			value, err := p.parseObject(baseDepth + 1)
			return key, value, err
		}
		return key, Object{}, nil
	}
	if rest == "[]" {
		return key, []any{}, nil
	}
	value, err := parsePrimitive(rest)
	if err != nil {
		return "", nil, p.decodeError(line, "%v", err)
	}
	return key, value, nil
}

type arrayHeader struct {
	key       string
	length    int
	keyed     bool
	delimiter rune
	fields    []fieldNode
	inline    string
}

func (p *toonParser) parseHeaderValue(header arrayHeader, line toonLine, baseDepth int) (any, error) {
	if header.length > len(strings.Join([]string{line.raw}, ""))+p.remainingBytes() {
		return nil, p.decodeError(line, "declared array length %d exceeds input size", header.length)
	}
	if header.keyed {
		return p.parseKeyed(header, line, baseDepth)
	}
	if header.inline != "" {
		values, err := parseDelimited(header.inline, header.delimiter)
		if err != nil {
			return nil, p.decodeError(line, "%v", err)
		}
		if len(values) != header.length {
			return nil, p.decodeError(line, "inline value count %d does not match declared %d", len(values), header.length)
		}
		primitives := make([]any, len(values))
		for i := range values {
			primitives[i], err = parsePrimitive(values[i])
			if err != nil {
				return nil, p.decodeError(line, "%v", err)
			}
		}
		return primitives, nil
	}
	if header.fields != nil {
		return p.parseTabular(header, line, baseDepth)
	}
	return p.parseList(header, line, baseDepth)
}

func (p *toonParser) remainingBytes() int {
	total := 0
	for _, line := range p.lines[p.index:] {
		total += len(line.raw)
	}
	return total
}

func (p *toonParser) parseTabular(header arrayHeader, line toonLine, baseDepth int) ([]any, error) {
	if header.length == 0 {
		return []any{}, nil
	}
	rowDepth, err := p.scopedDepth(baseDepth, line)
	if err != nil {
		return nil, err
	}
	rows := make([]any, 0, min(header.length, 256))
	width := leafCount(header.fields)
	lastLine := line
	startLine := 0
	for len(rows) < header.length && p.index < len(p.lines) && p.lines[p.index].depth > baseDepth {
		rowLine := p.lines[p.index]
		if rowLine.depth != rowDepth {
			return nil, p.decodeError(rowLine, "expected row depth %d", rowDepth)
		}
		p.index++
		if startLine == 0 {
			startLine = rowLine.number
		}
		cells, err := parseDelimited(rowLine.content, header.delimiter)
		if err != nil {
			return nil, p.decodeError(rowLine, "%v", err)
		}
		if len(cells) != width {
			return nil, p.decodeError(rowLine, "tabular row has %d cells, want %d", len(cells), width)
		}
		values := make([]any, len(cells))
		for i := range cells {
			values[i], err = parsePrimitive(cells[i])
			if err != nil {
				return nil, p.decodeError(rowLine, "%v", err)
			}
		}
		rows = append(rows, buildObjectFromFields(header.fields, values))
		lastLine = rowLine
	}
	if len(rows) != header.length {
		return nil, p.decodeError(lastLine, "tabular row count %d does not match declared %d", len(rows), header.length)
	}
	if err := p.rejectBlankLine(startLine, lastLine.number, "tabular array"); err != nil {
		return nil, err
	}
	if p.index < len(p.lines) && p.lines[p.index].depth == rowDepth {
		return nil, p.decodeError(p.lines[p.index], "extra tabular row after declared count")
	}
	return rows, nil
}

func (p *toonParser) parseKeyed(header arrayHeader, line toonLine, baseDepth int) (Object, error) {
	entryDepth, err := p.scopedDepth(baseDepth, line)
	if err != nil {
		return nil, err
	}
	object := Object{}
	seen := make(map[string]struct{})
	lastLine := line
	startLine := 0
	width := leafCount(header.fields)
	for p.index < len(p.lines) && p.lines[p.index].depth > baseDepth {
		entryLine := p.lines[p.index]
		if entryLine.depth != entryDepth {
			return nil, p.decodeError(entryLine, "expected keyed entry depth %d", entryDepth)
		}
		p.index++
		if startLine == 0 {
			startLine = entryLine.number
		}
		key, end, err := parseKey(entryLine.content)
		if err != nil {
			return nil, p.decodeError(entryLine, "%v", err)
		}
		if _, duplicate := seen[key]; duplicate {
			return nil, p.decodeError(entryLine, "duplicate sibling key %q", key)
		}
		seen[key] = struct{}{}
		cells, err := parseDelimited(trimSpaces(entryLine.content[end:]), header.delimiter)
		if err != nil {
			return nil, p.decodeError(entryLine, "%v", err)
		}
		if len(cells) != width {
			return nil, p.decodeError(entryLine, "keyed entry has %d cells, want %d", len(cells), width)
		}
		values := make([]any, len(cells))
		for i := range cells {
			values[i], err = parsePrimitive(cells[i])
			if err != nil {
				return nil, p.decodeError(entryLine, "%v", err)
			}
		}
		object = append(object, Field{Key: key, Value: buildObjectFromFields(header.fields, values)})
		lastLine = entryLine
	}
	if len(object) != header.length {
		return nil, p.decodeError(lastLine, "keyed entry count %d does not match declared %d", len(object), header.length)
	}
	if err := p.rejectBlankLine(startLine, lastLine.number, "keyed tabular object"); err != nil {
		return nil, err
	}
	return object, nil
}

func (p *toonParser) parseList(header arrayHeader, line toonLine, baseDepth int) ([]any, error) {
	if header.length == 0 {
		return []any{}, nil
	}
	itemDepth, err := p.scopedDepth(baseDepth, line)
	if err != nil {
		return nil, err
	}
	items := make([]any, 0, min(header.length, 256))
	lastLine := line
	startLine := 0
	for len(items) < header.length && p.index < len(p.lines) && p.lines[p.index].depth > baseDepth {
		itemLine := p.lines[p.index]
		if itemLine.depth != itemDepth {
			return nil, p.decodeError(itemLine, "expected list item depth %d", itemDepth)
		}
		item, err := p.parseListItem(itemLine, itemDepth)
		if err != nil {
			return nil, err
		}
		items = append(items, item)
		if startLine == 0 {
			startLine = itemLine.number
		}
		if p.index > 0 {
			lastLine = p.lines[p.index-1]
		}
	}
	if len(items) != header.length {
		return nil, p.decodeError(lastLine, "list item count %d does not match declared %d", len(items), header.length)
	}
	if err := p.rejectBlankLine(startLine, lastLine.number, "list-form array"); err != nil {
		return nil, err
	}
	if p.index < len(p.lines) && p.lines[p.index].depth == itemDepth {
		next := p.lines[p.index]
		if strings.HasPrefix(next.content, "- ") || next.content == "-" {
			return nil, p.decodeError(next, "extra list item after declared count")
		}
	}
	return items, nil
}

func (p *toonParser) parseListItem(line toonLine, itemDepth int) (any, error) {
	p.index++
	if line.content == "-" || line.content == "- " {
		return Object{}, nil
	}
	if !strings.HasPrefix(line.content, "- ") {
		return nil, p.decodeError(line, "expected list item")
	}
	after := trimSpaces(line.content[2:])
	if after == "" {
		return Object{}, nil
	}
	if after == "[]" {
		return []any{}, nil
	}
	header, isHeader, err := parseArrayHeader(after, p.maxDepth)
	if err != nil {
		return nil, p.decodeError(line, "%v", err)
	}
	if isHeader && header.key == "" {
		return p.parseHeaderValue(header, line, itemDepth)
	}
	if isHeader && header.key != "" && header.fields != nil {
		value, err := p.parseHeaderValue(header, line, itemDepth+1)
		if err != nil {
			return nil, err
		}
		object := Object{{Key: header.key, Value: value}}
		rest, err := p.parseSiblingObject(itemDepth+1, object)
		return rest, err
	}
	if containsUnquoted(after, ':') {
		synthetic := line
		synthetic.content = after
		key, value, err := p.parseLineValue(synthetic, itemDepth+1)
		if err != nil {
			return nil, err
		}
		object := Object{{Key: key, Value: value}}
		return p.parseSiblingObject(itemDepth+1, object)
	}
	value, err := parsePrimitive(after)
	if err != nil {
		return nil, p.decodeError(line, "%v", err)
	}
	return value, nil
}

func (p *toonParser) parseSiblingObject(depth int, prefix Object) (Object, error) {
	seen := objectKeys(prefix)
	for p.index < len(p.lines) && p.lines[p.index].depth >= depth {
		line := p.lines[p.index]
		if line.depth != depth {
			return nil, p.decodeError(line, "expected sibling field depth %d", depth)
		}
		p.index++
		key, value, err := p.parseLineValue(line, depth)
		if err != nil {
			return nil, err
		}
		if _, duplicate := seen[key]; duplicate {
			return nil, p.decodeError(line, "duplicate sibling key %q", key)
		}
		seen[key] = struct{}{}
		prefix = append(prefix, Field{Key: key, Value: value})
	}
	return prefix, nil
}

func (p *toonParser) scopedDepth(baseDepth int, line toonLine) (int, error) {
	if p.index >= len(p.lines) || p.lines[p.index].depth <= baseDepth {
		return baseDepth + 1, nil
	}
	depth := p.lines[p.index].depth
	if depth > baseDepth+1 {
		return 0, p.decodeError(p.lines[p.index], "indentation depth jump")
	}
	return depth, nil
}

func (p *toonParser) decodeError(line toonLine, format string, args ...any) error {
	return &DecodeError{Line: line.number, Err: fmt.Errorf(format, args...)}
}

func (p *toonParser) rejectBlankLine(startLine, endLine int, context string) error {
	if startLine == 0 || endLine == 0 {
		return nil
	}
	for _, lineNumber := range p.blankLines {
		if lineNumber > startLine && lineNumber < endLine {
			line := toonLine{number: lineNumber}
			return p.decodeError(line, "blank line inside %s is not allowed in strict mode", context)
		}
	}
	return nil
}

func parseArrayHeader(content string, maxDepth int) (arrayHeader, bool, error) {
	bracket := findUnquoted(content, '[')
	if bracket < 0 {
		return arrayHeader{}, false, nil
	}
	end := findUnquotedFrom(content, ']', bracket+1)
	if end < 0 {
		return arrayHeader{}, false, nil
	}
	colonAfter := end + 1
	if colonAfter < len(content) && content[colonAfter] == '{' {
		braceEnd := findMatchingBrace(content, colonAfter)
		if braceEnd < 0 {
			return arrayHeader{}, true, fmt.Errorf("unterminated field list")
		}
		colonAfter = braceEnd + 1
	}
	if colonAfter >= len(content) || content[colonAfter] != ':' {
		return arrayHeader{}, false, nil
	}
	keyText := content[:bracket]
	var key string
	var err error
	if keyText != "" {
		key, err = parseKeyName(keyText)
		if err != nil {
			return arrayHeader{}, true, err
		}
	}
	segment := content[bracket+1 : end]
	delimiter := ','
	if strings.HasSuffix(segment, "|") {
		delimiter = '|'
		segment = strings.TrimSuffix(segment, "|")
	} else if strings.HasSuffix(segment, "\t") {
		delimiter = '\t'
		segment = strings.TrimSuffix(segment, "\t")
	}
	keyed := false
	if strings.HasSuffix(segment, ":") {
		keyed = true
		segment = strings.TrimSuffix(segment, ":")
	}
	if segment == "" || !allDigits(segment) || (len(segment) > 1 && segment[0] == '0') {
		return arrayHeader{}, true, fmt.Errorf("invalid array length %q", segment)
	}
	length64, err := strconv.ParseInt(segment, 10, 32)
	if err != nil || length64 < 0 {
		return arrayHeader{}, true, fmt.Errorf("invalid array length %q", segment)
	}
	var fields []fieldNode
	brace := end + 1
	if brace < len(content) && content[brace] == '{' {
		braceEnd := findMatchingBrace(content, brace)
		fields, err = parseFields(content[brace+1:braceEnd], delimiter, maxDepth, 1)
		if err != nil {
			return arrayHeader{}, true, err
		}
	}
	if keyed && fields == nil {
		return arrayHeader{}, true, fmt.Errorf("keyed header requires fields")
	}
	inline := ""
	if colonAfter+1 < len(content) {
		inline = trimSpaces(content[colonAfter+1:])
	}
	if fields != nil && inline != "" {
		return arrayHeader{}, true, fmt.Errorf("unexpected content after fields header")
	}
	return arrayHeader{key: key, length: int(length64), keyed: keyed, delimiter: delimiter, fields: fields, inline: inline}, true, nil
}

func parseFields(content string, delimiter rune, maxDepth, groupDepth int) ([]fieldNode, error) {
	if groupDepth > maxDepth {
		return nil, fmt.Errorf("field group depth %d exceeds limit %d", groupDepth, maxDepth)
	}
	parts, err := splitQuoted(content, delimiter)
	if err != nil {
		return nil, err
	}
	seen := make(map[string]struct{})
	fields := make([]fieldNode, 0, len(parts))
	for _, part := range parts {
		part = trimSpaces(part)
		brace := findUnquoted(part, '{')
		node := fieldNode{}
		if brace < 0 {
			name, err := parseKeyName(part)
			if err != nil {
				return nil, err
			}
			node.name = name
		} else {
			if brace == 0 || strings.TrimSpace(part[:brace]) != part[:brace] || !strings.HasSuffix(part, "}") {
				return nil, fmt.Errorf("invalid nested field %q", part)
			}
			name, err := parseKeyName(part[:brace])
			if err != nil {
				return nil, err
			}
			node.name = name
			node.children, err = parseFields(part[brace+1:len(part)-1], delimiter, maxDepth, groupDepth+1)
			if err != nil {
				return nil, err
			}
		}
		if node.name == "" {
			return nil, fmt.Errorf("empty field name")
		}
		if _, duplicate := seen[node.name]; duplicate {
			return nil, fmt.Errorf("duplicate field name %q", node.name)
		}
		seen[node.name] = struct{}{}
		fields = append(fields, node)
	}
	return fields, nil
}

func buildObjectFromFields(fields []fieldNode, values []any) Object {
	object := Object{}
	index := 0
	var build func([]fieldNode) Object
	build = func(nodes []fieldNode) Object {
		result := Object{}
		for _, node := range nodes {
			if node.children != nil {
				result = append(result, Field{Key: node.name, Value: build(node.children)})
			} else {
				result = append(result, Field{Key: node.name, Value: values[index]})
				index++
			}
		}
		return result
	}
	object = build(fields)
	return object
}

func parseKey(content string) (string, int, error) {
	colon := findUnquoted(content, ':')
	if colon < 0 {
		return "", 0, fmt.Errorf("missing colon after key")
	}
	key, err := parseKeyName(content[:colon])
	return key, colon + 1, err
}

func parseKeyName(raw string) (string, error) {
	text := trimSpaces(raw)
	if text == "" {
		return "", fmt.Errorf("empty key")
	}
	if text[0] == '"' {
		return parseQuoted(text)
	}
	if !validKey(text) {
		return "", fmt.Errorf("invalid unquoted key %q", text)
	}
	return text, nil
}

func parsePrimitive(raw string) (any, error) {
	token := trimSpaces(raw)
	if token == "" {
		return "", nil
	}
	if token[0] == '"' {
		return parseQuoted(token)
	}
	switch token {
	case "true":
		return true, nil
	case "false":
		return false, nil
	case "null":
		return nil, nil
	}
	if numericLiteral.MatchString(token) {
		return canonicalNumber(token)
	}
	return token, nil
}

func parseQuoted(token string) (string, error) {
	token = trimSpaces(token)
	if token == "" || token[0] != '"' {
		return "", fmt.Errorf("expected quoted string")
	}
	var builder strings.Builder
	for i := 1; i < len(token); i++ {
		c := token[i]
		if c == '"' {
			if i != len(token)-1 {
				return "", fmt.Errorf("unexpected characters after closing quote")
			}
			return builder.String(), nil
		}
		if c != '\\' {
			builder.WriteByte(c)
			continue
		}
		i++
		if i >= len(token) {
			return "", fmt.Errorf("backslash at end of string")
		}
		switch token[i] {
		case 'n':
			builder.WriteByte('\n')
		case 'r':
			builder.WriteByte('\r')
		case 't':
			builder.WriteByte('\t')
		case '\\':
			builder.WriteByte('\\')
		case '"':
			builder.WriteByte('"')
		case 'u':
			if i+4 >= len(token) {
				return "", fmt.Errorf("truncated Unicode escape")
			}
			value, err := strconv.ParseUint(token[i+1:i+5], 16, 16)
			if err != nil {
				return "", fmt.Errorf("invalid Unicode escape")
			}
			if value >= 0xD800 && value <= 0xDFFF {
				return "", fmt.Errorf("Unicode escape is a lone surrogate")
			}
			builder.WriteRune(rune(value))
			i += 4
		default:
			return "", fmt.Errorf("invalid escape sequence \\%c", token[i])
		}
	}
	return "", fmt.Errorf("unterminated string")
}

func parseDelimited(content string, delimiter rune) ([]string, error) {
	if content == "" {
		return nil, nil
	}
	return splitQuoted(content, delimiter)
}

func splitQuoted(content string, delimiter rune) ([]string, error) {
	values := []string{}
	start := 0
	quoted := false
	braceDepth := 0
	for i := 0; i < len(content); i++ {
		switch content[i] {
		case '\\':
			if quoted {
				i++
			}
		case '"':
			quoted = !quoted
		case '{':
			if !quoted {
				braceDepth++
			}
		case '}':
			if !quoted {
				braceDepth--
				if braceDepth < 0 {
					return nil, fmt.Errorf("unmatched closing brace")
				}
			}
		default:
			if !quoted && braceDepth == 0 && rune(content[i]) == delimiter {
				values = append(values, trimSpaces(content[start:i]))
				start = i + 1
			}
		}
	}
	if quoted {
		return nil, fmt.Errorf("unterminated quoted string")
	}
	if braceDepth != 0 {
		return nil, fmt.Errorf("unmatched opening brace")
	}
	values = append(values, trimSpaces(content[start:]))
	return values, nil
}

func findUnquoted(content string, char byte) int {
	return findUnquotedFrom(content, char, 0)
}

func findUnquotedFrom(content string, char byte, start int) int {
	quoted := false
	for i := start; i < len(content); i++ {
		if quoted && content[i] == '\\' {
			i++
			continue
		}
		if content[i] == '"' {
			quoted = !quoted
		} else if !quoted && content[i] == char {
			return i
		}
	}
	return -1
}

func containsUnquoted(content string, char byte) bool {
	return findUnquoted(content, char) >= 0
}

func findMatchingBrace(content string, start int) int {
	quoted := false
	depth := 0
	for i := start; i < len(content); i++ {
		if quoted && content[i] == '\\' {
			i++
			continue
		}
		if content[i] == '"' {
			quoted = !quoted
			continue
		}
		if quoted {
			continue
		}
		switch content[i] {
		case '{':
			depth++
		case '}':
			depth--
			if depth == 0 {
				return i
			}
		}
	}
	return -1
}

func trimSpaces(value string) string {
	return strings.Trim(value, " ")
}

func allDigits(value string) bool {
	for i := range value {
		if value[i] < '0' || value[i] > '9' {
			return false
		}
	}
	return value != ""
}
