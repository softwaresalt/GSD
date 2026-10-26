package verifyworkspace

import (
	"encoding/json"
	"fmt"
	"regexp"
	"sort"
	"strings"

	"gopkg.in/yaml.v3"
)

// Tool-scoped block construct (SHIP-6 57A43F55, option B).
//
// A template wraps a branch that belongs to one backlog tool in a block whose
// header declares that tool exactly once:
//
//	{{#TOOL_SCOPE backlog-md}}
//	...generic {{OP_*}} / {{STATUS_*}} / {{FIELD_*}} tokens bind to backlog-md...
//	{{/TOOL_SCOPE}}
//
// The marker lines are removed from the output. This is the only new
// construct: no expressions, no eval, no nesting, and the declared tool is
// resolved by pure lookup against names derived at check time.

const (
	registriesPath      = "templates/backlog/registries"
	workspaceProfileSch = "schemas/workspace-profile.schema.json"
	harnessConfigSch    = "schemas/harness-config.schema.json"
)

var (
	scopeOpenRe  = regexp.MustCompile(`^\s*\{\{#TOOL_SCOPE(?:\s+([^\s{}]+))?\s*\}\}\s*$`)
	scopeCloseRe = regexp.MustCompile(`^\s*\{\{/TOOL_SCOPE\}\}\s*$`)
	// noRegistryRe reads the sentinel name out of the schema's own definition of
	// it ("When 'X', no registry is expected."), so it is never hardcoded here.
	noRegistryRe = regexp.MustCompile(`When '([^']+)', no registry is expected`)
)

// SourceFS is the read-only view of the gsd home (a directory or a zip bundle)
// the tool-scope context is derived from at check time.
type SourceFS interface {
	ReadFile(relPath string) ([]byte, error)
	List(prefix string) ([]string, error)
}

// ToolScopeContext is the check-time-derived binding context for tool-scoped
// blocks. Accepted is Source A (registry tool_name values) union Source B (the
// schema-declared no-registry sentinel). It is never a literal list (H6a).
type ToolScopeContext struct {
	Accepted   map[string]bool
	Vars       map[string]map[string]string
	ScopedKeys map[string]bool
	Err        error
}

// registryScopedVariables derives the registry-bound template variables
// (operations, CLI operations, extended operations table, status values and
// field mapping) from one registry. It binds tool identity data only and never
// reads registry feature flags (H6b).
func registryScopedVariables(registry map[string]any) map[string]string {
	out := map[string]string{}
	opsMap, _ := registry["operations"].(map[string]any)
	for opName, varName := range operationVariables {
		opEntry, _ := opsMap[opName].(map[string]any)
		out[varName] = strOr(opEntry["mcp_tool"], "")
	}
	for opName, varName := range cliOperationVariables {
		opEntry, _ := opsMap[opName].(map[string]any)
		out[varName] = strOr(opEntry["cli_command"], "")
	}
	out["EXTENDED_OPERATIONS_TABLE"] = buildExtendedOperationsTable(opsMap)
	statusVals, _ := registry["status_values"].(map[string]any)
	for varName, aliases := range statusVariables {
		out[varName] = ""
		for _, alias := range aliases {
			if statusVals != nil && statusVals[alias] != nil {
				out[varName] = fmt.Sprintf("%v", statusVals[alias])
				break
			}
		}
	}
	fieldMap, _ := registry["field_mapping"].(map[string]any)
	for varName, aliases := range fieldVariables {
		out[varName] = ""
		for _, alias := range aliases {
			if fieldMap != nil && fieldMap[alias] != nil {
				out[varName] = fmt.Sprintf("%v", fieldMap[alias])
				break
			}
		}
	}
	return out
}

func sourcesDescription() string {
	return fmt.Sprintf("registry directory %s (tool_name) and the backlog tool enums in the schema files %s and %s",
		registriesPath, workspaceProfileSch, harnessConfigSch)
}

// schemaToolEnum returns the enum strings and description at
// properties.<section>.properties.<prop> of a JSON schema.
func schemaToolEnum(raw []byte, section, prop string) ([]string, string, error) {
	var doc map[string]any
	if err := json.Unmarshal(raw, &doc); err != nil {
		return nil, "", err
	}
	props, _ := doc["properties"].(map[string]any)
	sec, _ := props[section].(map[string]any)
	secProps, _ := sec["properties"].(map[string]any)
	p, _ := secProps[prop].(map[string]any)
	enum, ok := p["enum"].([]any)
	if !ok {
		return nil, "", fmt.Errorf("no enum at properties.%s.properties.%s", section, prop)
	}
	var vals []string
	for _, e := range enum {
		if s, ok := e.(string); ok {
			vals = append(vals, s)
		}
	}
	desc, _ := p["description"].(string)
	return vals, desc, nil
}

// LoadToolScopeContext derives the accepted tool-name set and per-tool
// variables from the registry directory and the schema enums. Any divergence
// is recorded in Err and makes rendering of tool-scoped blocks fail closed.
func LoadToolScopeContext(src SourceFS) *ToolScopeContext {
	ctx := &ToolScopeContext{
		Accepted:   map[string]bool{},
		Vars:       map[string]map[string]string{},
		ScopedKeys: map[string]bool{},
	}
	for k := range registryScopedVariables(map[string]any{}) {
		ctx.ScopedKeys[k] = true
	}
	files, err := src.List(registriesPath)
	if err != nil {
		ctx.Err = fmt.Errorf("list %s: %w", registriesPath, err)
		return ctx
	}
	sort.Strings(files)
	origin := map[string]string{}
	for _, f := range files {
		if !strings.HasSuffix(f, ".registry.yaml") {
			continue
		}
		raw, err := src.ReadFile(f)
		if err != nil {
			ctx.Err = fmt.Errorf("read %s: %w", f, err)
			return ctx
		}
		var reg map[string]any
		if err := yaml.Unmarshal(raw, &reg); err != nil {
			ctx.Err = fmt.Errorf("parse %s: %w", f, err)
			return ctx
		}
		name := strings.TrimSpace(strOr(reg["tool_name"], ""))
		if name == "" {
			ctx.Err = fmt.Errorf("%s declares no tool_name", f)
			return ctx
		}
		if prev, dup := origin[name]; dup {
			ctx.Err = fmt.Errorf("tool_name %q is declared by both %s and %s", name, prev, f)
			return ctx
		}
		origin[name] = f
		ctx.Accepted[name] = true
		ctx.Vars[name] = registryScopedVariables(reg)
	}

	wpRaw, err := src.ReadFile(workspaceProfileSch)
	if err != nil {
		ctx.Err = fmt.Errorf("read %s: %w", workspaceProfileSch, err)
		return ctx
	}
	wpEnum, wpDesc, err := schemaToolEnum(wpRaw, "backlog_tool", "tool_name")
	if err != nil {
		ctx.Err = fmt.Errorf("%s: %w", workspaceProfileSch, err)
		return ctx
	}
	m := noRegistryRe.FindStringSubmatch(wpDesc)
	if m == nil {
		ctx.Err = fmt.Errorf("%s: backlog tool enum description declares no no-registry sentinel (expected the sentence \"When '<name>', no registry is expected\")", workspaceProfileSch)
		return ctx
	}
	sentinel := m[1]
	if _, isReg := ctx.Vars[sentinel]; isReg {
		ctx.Err = fmt.Errorf("no-registry sentinel %q must not also be a registry tool_name (%s)", sentinel, origin[sentinel])
		return ctx
	}
	ctx.Accepted[sentinel] = true

	hcRaw, err := src.ReadFile(harnessConfigSch)
	if err != nil {
		ctx.Err = fmt.Errorf("read %s: %w", harnessConfigSch, err)
		return ctx
	}
	hcEnum, _, err := schemaToolEnum(hcRaw, "backlog", "tool")
	if err != nil {
		ctx.Err = fmt.Errorf("%s: %w", harnessConfigSch, err)
		return ctx
	}
	for _, sch := range []struct {
		file string
		vals []string
	}{{workspaceProfileSch, wpEnum}, {harnessConfigSch, hcEnum}} {
		for _, v := range sch.vals {
			if !ctx.Accepted[v] {
				ctx.Err = fmt.Errorf("%s enum value %q is neither a registry tool_name nor the declared no-registry sentinel; sources consulted: %s",
					sch.file, v, sourcesDescription())
				return ctx
			}
		}
	}
	return ctx
}

// RenderTemplateWithToolScopes renders a template, resolving each tool-scoped
// block against the tool the block itself declares (H1), failing closed on any
// unbound, unknown, nested, malformed or unresolved construct. A template with
// no tool-scoped block renders exactly as renderTemplate does (H3).
func RenderTemplateWithToolScopes(file, source string, variables map[string]string, ctx *ToolScopeContext) (string, error) {
	if !strings.Contains(source, "{{#TOOL_SCOPE") && !strings.Contains(source, "{{/TOOL_SCOPE") {
		return renderTemplate(source, variables), nil
	}
	if ctx == nil {
		return "", fmt.Errorf("%s: tool-scoped block present but no tool-scope context is available", file)
	}
	if ctx.Err != nil {
		return "", fmt.Errorf("%s: tool-scope context is invalid: %w", file, ctx.Err)
	}

	type segment struct {
		tool  string
		start int
		lines []string
	}
	lines := strings.Split(source, "\n")
	segs := []*segment{{}}
	var open *segment
	for i, raw := range lines {
		line := strings.TrimSuffix(raw, "\r")
		lineNo := i + 1
		if om := scopeOpenRe.FindStringSubmatch(line); om != nil {
			if open != nil {
				return "", fmt.Errorf("%s: line %d: nested tool-scoped block inside the block opened at line %d (exactly one level is supported)", file, lineNo, open.start)
			}
			if om[1] == "" {
				return "", fmt.Errorf("%s: line %d: tool-scoped block declares no tool", file, lineNo)
			}
			if !ctx.Accepted[om[1]] {
				return "", fmt.Errorf("%s: line %d: tool-scoped block declares tool %q which is not an accepted backlog tool; sources consulted: %s",
					file, lineNo, om[1], sourcesDescription())
			}
			open = &segment{tool: om[1], start: lineNo}
			segs = append(segs, open)
			continue
		}
		if scopeCloseRe.MatchString(line) {
			if open == nil {
				return "", fmt.Errorf("%s: line %d: closing tool-scope marker with no open block", file, lineNo)
			}
			open = nil
			segs = append(segs, &segment{})
			continue
		}
		if strings.Contains(line, "{{#TOOL_SCOPE") || strings.Contains(line, "{{/TOOL_SCOPE") {
			return "", fmt.Errorf("%s: line %d: malformed tool-scope marker (a marker must be alone on its line)", file, lineNo)
		}
		if open != nil && strings.HasPrefix(line, omitMarker) {
			return "", fmt.Errorf("%s: line %d: conditional construct nested inside the tool-scoped block opened at line %d", file, lineNo, open.start)
		}
		cur := segs[len(segs)-1]
		cur.lines = append(cur.lines, raw)
	}
	if open != nil {
		return "", fmt.Errorf("%s: line %d: tool-scoped block for %q is never closed", file, open.start, open.tool)
	}

	var parts []string
	for _, s := range segs {
		if len(s.lines) == 0 {
			continue
		}
		body := strings.Join(s.lines, "\n")
		if s.tool == "" {
			parts = append(parts, renderTemplate(body, variables))
			continue
		}
		vars := variables
		if variables["BACKLOG_TOOL_NAME"] != s.tool {
			rv, hasRegistry := ctx.Vars[s.tool]
			if !hasRegistry {
				for _, m := range placeholderNameRe.FindAllStringSubmatch(body, -1) {
					if ctx.ScopedKeys[m[1]] {
						return "", fmt.Errorf("%s: line %d: block for no-registry tool %q uses registry-bound token {{%s}} but that tool has no registry", file, s.start, s.tool, m[1])
					}
				}
			}
			vars = make(map[string]string, len(variables)+len(rv)+1)
			for k, v := range variables {
				vars[k] = v
			}
			for k, v := range rv {
				vars[k] = v
			}
			vars["BACKLOG_TOOL_NAME"] = s.tool
		}
		for _, m := range placeholderNameRe.FindAllStringSubmatch(body, -1) {
			if ctx.ScopedKeys[m[1]] && vars[m[1]] == "" {
				return "", fmt.Errorf("%s: line %d: tool-scoped block for %q uses {{%s}} but that tool's registry defines no value for it", file, s.start, s.tool, m[1])
			}
		}
		out := renderTemplate(body, vars)
		if left := placeholderTokenRe.FindAllString(out, -1); len(left) != 0 {
			return "", fmt.Errorf("%s: line %d: tool-scoped block for %q leaves unresolved placeholders %v", file, s.start, s.tool, left)
		}
		parts = append(parts, out)
	}
	return strings.Join(parts, "\n"), nil
}
