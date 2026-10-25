// Package jsonschema provides a Draft-7 JSON Schema validator with Draft7Validator-compatible error formatting.
package jsonschema

import (
	"encoding/json"
	"fmt"
	"math"
	"os"
	"reflect"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"
)

// ValidationError represents a single JSON Schema validation error.
type ValidationError struct {
	Path    []string
	Message string
}

// DotPath returns the dotted path (or "<root>" if empty), matching verify_workspace._schema_errors.
func (e ValidationError) DotPath() string {
	if len(e.Path) == 0 {
		return "<root>"
	}
	return strings.Join(e.Path, ".")
}

// SlashPath returns the slash-separated path (or "<root>" if empty), matching gates/detectors.
func (e ValidationError) SlashPath() string {
	if len(e.Path) == 0 {
		return "<root>"
	}
	return strings.Join(e.Path, "/")
}

// ValidateFile loads a JSON Schema from schemaPath and validates instance against it.
func ValidateFile(schemaPath string, instance any) ([]ValidationError, error) {
	raw, err := os.ReadFile(schemaPath)
	if err != nil {
		return nil, err
	}
	var schema map[string]any
	if err := json.Unmarshal(raw, &schema); err != nil {
		return nil, err
	}
	return Validate(schema, instance), nil
}

// Validate validates an unmarshaled JSON/YAML instance against a parsed Draft-7 schema map.
func Validate(rootSchema map[string]any, instance any) []ValidationError {
	norm := normalizeValue(instance)
	errs := validateNode(rootSchema, rootSchema, norm, nil)
	sort.SliceStable(errs, func(i, j int) bool {
		return comparePaths(errs[i].Path, errs[j].Path) < 0
	})
	return errs
}

func comparePaths(a, b []string) int {
	minLen := len(a)
	if len(b) < minLen {
		minLen = len(b)
	}
	for i := 0; i < minLen; i++ {
		if a[i] != b[i] {
			if a[i] < b[i] {
				return -1
			}
			return 1
		}
	}
	if len(a) < len(b) {
		return -1
	}
	if len(a) > len(b) {
		return 1
	}
	return 0
}

func normalizeValue(v any) any {
	if v == nil {
		return nil
	}
	switch val := v.(type) {
	case map[string]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[k] = normalizeValue(item)
		}
		return out
	case map[any]any:
		out := make(map[string]any, len(val))
		for k, item := range val {
			out[fmt.Sprint(k)] = normalizeValue(item)
		}
		return out
	case []any:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = normalizeValue(item)
		}
		return out
	case []string:
		out := make([]any, len(val))
		for i, item := range val {
			out[i] = item
		}
		return out
	case int:
		return int64(val)
	case int32:
		return int64(val)
	case int64:
		return val
	case uint:
		return int64(val)
	case uint64:
		return int64(val)
	case float32:
		return float64(val)
	case float64:
		return val
	case json.Number:
		if i, err := val.Int64(); err == nil {
			return i
		}
		if f, err := val.Float64(); err == nil {
			return f
		}
		return val.String()
	default:
		rv := reflect.ValueOf(v)
		if rv.Kind() == reflect.Slice {
			out := make([]any, rv.Len())
			for i := 0; i < rv.Len(); i++ {
				out[i] = normalizeValue(rv.Index(i).Interface())
			}
			return out
		}
		if rv.Kind() == reflect.Map {
			out := make(map[string]any, rv.Len())
			iter := rv.MapRange()
			for iter.Next() {
				out[fmt.Sprint(iter.Key().Interface())] = normalizeValue(iter.Value().Interface())
			}
			return out
		}
		return v
	}
}

func resolveRef(root map[string]any, ref string) map[string]any {
	if !strings.HasPrefix(ref, "#/") {
		return nil
	}
	parts := strings.Split(strings.TrimPrefix(ref, "#/"), "/")
	var cur any = root
	for _, part := range parts {
		part = strings.ReplaceAll(strings.ReplaceAll(part, "~1", "/"), "~0", "~")
		m, ok := cur.(map[string]any)
		if !ok {
			return nil
		}
		cur = m[part]
	}
	res, _ := cur.(map[string]any)
	return res
}

func validateNode(root, schema map[string]any, instance any, path []string) []ValidationError {
	if schema == nil {
		return nil
	}
	if ref, ok := schema["$ref"].(string); ok {
		target := resolveRef(root, ref)
		if target != nil {
			return validateNode(root, target, instance, path)
		}
	}

	var errs []ValidationError

	if rawType, hasType := schema["type"]; hasType {
		if !matchesType(rawType, instance) {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is not of type %s", pyRepr(instance), formatSchemaType(rawType)),
			})
			return errs
		}
	}

	if constVal, hasConst := schema["const"]; hasConst {
		normConst := normalizeValue(constVal)
		if !jsonEqual(instance, normConst) {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s was expected", pyRepr(normConst)),
			})
		}
	}

	if rawEnum, hasEnum := schema["enum"].([]any); hasEnum {
		matched := false
		for _, item := range rawEnum {
			if jsonEqual(instance, normalizeValue(item)) {
				matched = true
				break
			}
		}
		if !matched {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is not one of %s", pyRepr(instance), pyReprSlice(rawEnum)),
			})
		}
	}

	if strVal, isStr := instance.(string); isStr {
		runeLen := utf8.RuneCountInString(strVal)
		if minLen, ok := toInt(schema["minLength"]); ok && runeLen < minLen {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is too short", pyRepr(strVal)),
			})
		}
		if maxLen, ok := toInt(schema["maxLength"]); ok && runeLen > maxLen {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is too long", pyRepr(strVal)),
			})
		}
		if pat, ok := schema["pattern"].(string); ok {
			if re, err := regexp.Compile(pat); err == nil {
				if !re.MatchString(strVal) {
					errs = append(errs, ValidationError{
						Path:    clonePath(path),
						Message: fmt.Sprintf("%s does not match %s", pyRepr(strVal), pyRepr(pat)),
					})
				}
			}
		}
	}

	if numVal, isNum := toFloat(instance); isNum {
		if minVal, ok := toFloat(schema["minimum"]); ok && numVal < minVal {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%v is less than the minimum of %v", instance, schema["minimum"]),
			})
		}
		if maxVal, ok := toFloat(schema["maximum"]); ok && numVal > maxVal {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%v is greater than the maximum of %v", instance, schema["maximum"]),
			})
		}
		if exMin, ok := toFloat(schema["exclusiveMinimum"]); ok && numVal <= exMin {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%v is less than or equal to the minimum of %v", instance, schema["exclusiveMinimum"]),
			})
		}
		if exMax, ok := toFloat(schema["exclusiveMaximum"]); ok && numVal >= exMax {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%v is greater than or equal to the maximum of %v", instance, schema["exclusiveMaximum"]),
			})
		}
	}

	if arrVal, isArr := instance.([]any); isArr {
		if minItems, ok := toInt(schema["minItems"]); ok && len(arrVal) < minItems {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is too short", pyReprSlice(arrVal)),
			})
		}
		if maxItems, ok := toInt(schema["maxItems"]); ok && len(arrVal) > maxItems {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is too long", pyReprSlice(arrVal)),
			})
		}
		if uniq, ok := schema["uniqueItems"].(bool); ok && uniq {
			for i := 0; i < len(arrVal); i++ {
				for j := i + 1; j < len(arrVal); j++ {
					if jsonEqual(arrVal[i], arrVal[j]) {
						errs = append(errs, ValidationError{
							Path:    clonePath(path),
							Message: fmt.Sprintf("%s has non-unique elements", pyReprSlice(arrVal)),
						})
						i = len(arrVal)
						break
					}
				}
			}
		}
		if containsSchema, ok := schema["contains"].(map[string]any); ok {
			matchedAny := false
			for _, elem := range arrVal {
				if len(validateNode(root, containsSchema, elem, path)) == 0 {
					matchedAny = true
					break
				}
			}
			if !matchedAny {
				errs = append(errs, ValidationError{
					Path:    clonePath(path),
					Message: fmt.Sprintf("None of %s are valid under the given schema", pyReprSlice(arrVal)),
				})
			}
		}
		if itemsSchema, ok := schema["items"].(map[string]any); ok {
			for idx, elem := range arrVal {
				childPath := append(clonePath(path), fmt.Sprintf("%d", idx))
				errs = append(errs, validateNode(root, itemsSchema, elem, childPath)...)
			}
		}
	}

	if objVal, isObj := instance.(map[string]any); isObj {
		if reqList, ok := schema["required"].([]any); ok {
			for _, r := range reqList {
				reqKey, ok := r.(string)
				if !ok {
					continue
				}
				if _, exists := objVal[reqKey]; !exists {
					errs = append(errs, ValidationError{
						Path:    clonePath(path),
						Message: fmt.Sprintf("'%s' is a required property", reqKey),
					})
				}
			}
		}

		props, _ := schema["properties"].(map[string]any)
		patProps, _ := schema["patternProperties"].(map[string]any)
		var compiledPatProps []struct {
			re     *regexp.Regexp
			schema map[string]any
		}
		for pat, rawPS := range patProps {
			if ps, ok := rawPS.(map[string]any); ok {
				if re, err := regexp.Compile(pat); err == nil {
					compiledPatProps = append(compiledPatProps, struct {
						re     *regexp.Regexp
						schema map[string]any
					}{re: re, schema: ps})
				}
			}
		}

		if propNamesSchema, ok := schema["propertyNames"].(map[string]any); ok {
			for _, k := range sortedKeys(objVal) {
				errs = append(errs, validateNode(root, propNamesSchema, k, clonePath(path))...)
			}
		}

		var unexpectedKeys []string
		for _, k := range sortedKeys(objVal) {
			val := objVal[k]
			matchedProp := false
			if props != nil {
				if propSchema, ok := props[k].(map[string]any); ok {
					matchedProp = true
					childPath := append(clonePath(path), k)
					errs = append(errs, validateNode(root, propSchema, val, childPath)...)
				}
			}
			for _, pp := range compiledPatProps {
				if pp.re.MatchString(k) {
					matchedProp = true
					childPath := append(clonePath(path), k)
					errs = append(errs, validateNode(root, pp.schema, val, childPath)...)
				}
			}
			if !matchedProp {
				if addProps, hasAdd := schema["additionalProperties"]; hasAdd {
					switch ap := addProps.(type) {
					case bool:
						if !ap {
							unexpectedKeys = append(unexpectedKeys, fmt.Sprintf("'%s'", k))
						}
					case map[string]any:
						childPath := append(clonePath(path), k)
						errs = append(errs, validateNode(root, ap, val, childPath)...)
					}
				}
			}
		}
		if len(unexpectedKeys) > 0 {
			verb := "was"
			if len(unexpectedKeys) > 1 {
				verb = "were"
			}
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("Additional properties are not allowed (%s %s unexpected)", strings.Join(unexpectedKeys, ", "), verb),
			})
		}

		if deps, ok := schema["dependencies"].(map[string]any); ok {
			for depKey, depSpec := range deps {
				if _, present := objVal[depKey]; !present {
					continue
				}
				switch ds := depSpec.(type) {
				case []any:
					for _, reqItem := range ds {
						if reqStr, ok := reqItem.(string); ok {
							if _, hasReq := objVal[reqStr]; !hasReq {
								errs = append(errs, ValidationError{
									Path:    clonePath(path),
									Message: fmt.Sprintf("'%s' is a dependency of '%s'", reqStr, depKey),
								})
							}
						}
					}
				case map[string]any:
					errs = append(errs, validateNode(root, ds, objVal, path)...)
				}
			}
		}
	}

	if allOf, ok := schema["allOf"].([]any); ok {
		for _, sub := range allOf {
			if subMap, ok := sub.(map[string]any); ok {
				errs = append(errs, validateNode(root, subMap, instance, path)...)
			}
		}
	}
	if anyOf, ok := schema["anyOf"].([]any); ok {
		passed := false
		for _, sub := range anyOf {
			if subMap, ok := sub.(map[string]any); ok {
				if len(validateNode(root, subMap, instance, path)) == 0 {
					passed = true
					break
				}
			}
		}
		if !passed {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is not valid under any of the given schemas", pyRepr(instance)),
			})
		}
	}
	if oneOf, ok := schema["oneOf"].([]any); ok {
		matchCount := 0
		for _, sub := range oneOf {
			if subMap, ok := sub.(map[string]any); ok {
				if len(validateNode(root, subMap, instance, path)) == 0 {
					matchCount++
				}
			}
		}
		if matchCount != 1 {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s is not valid under exactly one of the given schemas", pyRepr(instance)),
			})
		}
	}
	if notSchema, ok := schema["not"].(map[string]any); ok {
		if len(validateNode(root, notSchema, instance, path)) == 0 {
			errs = append(errs, ValidationError{
				Path:    clonePath(path),
				Message: fmt.Sprintf("%s should not be valid under %v", pyRepr(instance), notSchema),
			})
		}
	}
	if ifSchema, ok := schema["if"].(map[string]any); ok {
		if len(validateNode(root, ifSchema, instance, path)) == 0 {
			if thenSchema, ok := schema["then"].(map[string]any); ok {
				errs = append(errs, validateNode(root, thenSchema, instance, path)...)
			}
		} else {
			if elseSchema, ok := schema["else"].(map[string]any); ok {
				errs = append(errs, validateNode(root, elseSchema, instance, path)...)
			}
		}
	}

	return errs
}

func matchesType(rawType any, instance any) bool {
	switch t := rawType.(type) {
	case string:
		return matchesSingleType(t, instance)
	case []any:
		for _, item := range t {
			if s, ok := item.(string); ok && matchesSingleType(s, instance) {
				return true
			}
		}
		return false
	default:
		return true
	}
}

func matchesSingleType(typeName string, instance any) bool {
	switch typeName {
	case "null":
		return instance == nil
	case "boolean":
		_, ok := instance.(bool)
		return ok
	case "string":
		_, ok := instance.(string)
		return ok
	case "integer":
		if _, isBool := instance.(bool); isBool {
			return false
		}
		if _, ok := instance.(int64); ok {
			return true
		}
		if f, ok := instance.(float64); ok {
			return !math.IsNaN(f) && !math.IsInf(f, 0) && math.Trunc(f) == f
		}
		return false
	case "number":
		if _, isBool := instance.(bool); isBool {
			return false
		}
		if _, ok := instance.(int64); ok {
			return true
		}
		if f, ok := instance.(float64); ok {
			return !math.IsNaN(f) && !math.IsInf(f, 0)
		}
		return false
	case "array":
		_, ok := instance.([]any)
		return ok
	case "object":
		_, ok := instance.(map[string]any)
		return ok
	default:
		return false
	}
}

func jsonEqual(a, b any) bool {
	if a == nil && b == nil {
		return true
	}
	if a == nil || b == nil {
		return false
	}
	af, aNum := toFloat(a)
	bf, bNum := toFloat(b)
	if aNum && bNum {
		return af == bf
	}
	return reflect.DeepEqual(a, b)
}

func toFloat(v any) (float64, bool) {
	switch n := v.(type) {
	case int64:
		return float64(n), true
	case int:
		return float64(n), true
	case float64:
		if math.IsNaN(n) || math.IsInf(n, 0) {
			return 0, false
		}
		return n, true
	default:
		return 0, false
	}
}

func toInt(v any) (int, bool) {
	if f, ok := toFloat(v); ok {
		return int(f), true
	}
	return 0, false
}

func clonePath(p []string) []string {
	if len(p) == 0 {
		return nil
	}
	c := make([]string, len(p))
	copy(c, p)
	return c
}

func sortedKeys(m map[string]any) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}

func pyRepr(v any) string {
	switch val := v.(type) {
	case nil:
		return "None"
	case string:
		return "'" + strings.ReplaceAll(val, "'", "\\'") + "'"
	case bool:
		if val {
			return "True"
		}
		return "False"
	case []any:
		return pyReprSlice(val)
	default:
		b, err := json.Marshal(val)
		if err != nil {
			return fmt.Sprintf("%v", val)
		}
		return string(b)
	}
}

func pyReprSlice(items []any) string {
	parts := make([]string, len(items))
	for i, item := range items {
		parts[i] = pyRepr(normalizeValue(item))
	}
	return "[" + strings.Join(parts, ", ") + "]"
}

func formatSchemaType(rawType any) string {
	switch t := rawType.(type) {
	case string:
		return pyRepr(t)
	case []any:
		parts := make([]string, len(t))
		for i, item := range t {
			parts[i] = pyRepr(item)
		}
		return strings.Join(parts, ", ")
	default:
		return fmt.Sprintf("%v", rawType)
	}
}
