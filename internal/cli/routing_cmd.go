package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/jsonschema"
	"github.com/softwaresalt/GSD/internal/modelrouting"
	"github.com/softwaresalt/GSD/internal/schemacontracts"
	"github.com/softwaresalt/GSD/internal/version"
)

func runRouting(args []string, stdout, stderr io.Writer) int {
	const routingUsage = "Usage: gsd routing resolve --workspace PATH --site {stage,ship,orchestrator} [--kind {route,escalation}] [--unavailable FAMILY_OR_ROUTE[,FAMILY_OR_ROUTE...]]... --json"
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		writeln(stdout, routingUsage)
		return 0
	}
	if args[0] != "resolve" {
		writef(stderr, "usage: gsd routing {resolve}\nerror: invalid choice: %q\n", args[0])
		return 2
	}
	rest := args[1:]
	var workspace, site string
	kind := "route"
	hasWorkspace := false
	hasSite := false
	hasJSON := false
	var unavailable []string

	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, routingUsage)
			return 0
		}
		switch arg {
		case "--workspace":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --json")
				return 2
			}
			workspace = rest[i]
			hasWorkspace = true
		case "--site":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --json")
				return 2
			}
			site = rest[i]
			hasSite = true
		case "--kind":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --json")
				return 2
			}
			kind = rest[i]
		case "--unavailable":
			i++
			if i >= len(rest) {
				writeln(stderr, "usage: gsd routing resolve --workspace PATH --site SITE --unavailable FAMILY_OR_ROUTE --json")
				return 2
			}
			for _, tok := range strings.Split(rest[i], ",") {
				if tok = strings.TrimSpace(tok); tok != "" {
					unavailable = append(unavailable, tok)
				}
			}
		case "--json":
			hasJSON = true
		default:
			writef(stderr, "usage: gsd routing resolve\nerror: unrecognized arguments: %s\n", arg)
			return 2
		}
	}
	if !hasWorkspace || workspace == "" || !hasSite || (site != "stage" && site != "ship" && site != "orchestrator") || (kind != "route" && kind != "escalation") || !hasJSON {
		writeln(stderr, routingUsage)
		return 2
	}

	doc := buildRoutingDocument(workspace, site, kind, unavailable)
	b, _ := json.Marshal(doc)
	_, _ = stdout.Write(append(b, '\n'))
	exitCode, _ := doc["exit_code"].(int)
	return exitCode
}

func loadRoutingConfig(workspace string) (map[string]any, []string) {
	cfgPath := filepath.Join(workspace, ".gsd", "config.yaml")
	info, err := os.Lstat(cfgPath)
	if err != nil || !info.Mode().IsRegular() {
		return nil, []string{fmt.Sprintf("CONFIG_UNREADABLE: %s: OSError", cfgPath)}
	}
	if info.Size() > 1024*1024 {
		return nil, []string{fmt.Sprintf("CONFIG_UNREADABLE: %s: ValueError", cfgPath)}
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return nil, []string{fmt.Sprintf("CONFIG_UNREADABLE: %s: OSError", cfgPath)}
	}
	text := string(raw)
	var data map[string]any
	if err := yaml.Unmarshal(raw, &data); err != nil {
		return nil, []string{fmt.Sprintf("CONFIG_UNPARSEABLE: %s", err.Error())}
	}
	if len(data) == 0 {
		return nil, []string{"CONFIG_EMPTY: .gsd/config.yaml is empty or not a mapping"}
	}
	sv, ok := data["schema_version"].(string)
	if !ok || strings.TrimSpace(sv) == "" {
		return nil, []string{"CONFIG_SCHEMA_VERSION_MISSING: schema_version is required"}
	}
	guard := modelrouting.CheckModelRoutingYAML(text, &sv)
	if len(guard.Errors) > 0 || guard.ParseError != nil {
		if len(guard.Errors) > 0 {
			return nil, guard.Errors
		}
		return nil, []string{fmt.Sprintf("CONFIG_UNPARSEABLE: %s", *guard.ParseError)}
	}
	home, hErr := version.HomeE()
	if hErr != nil {
		return nil, []string{"CONFIG_SCHEMA_UNAVAILABLE: " + hErr.Error()}
	}
	rawSchema, err := schemacontracts.ReadContractSchemaBytes("config", home, data)
	if err != nil {
		return nil, []string{"CONFIG_SCHEMA_UNAVAILABLE: OSError"}
	}
	var schema map[string]any
	if json.Unmarshal(rawSchema, &schema) != nil {
		return nil, []string{"CONFIG_SCHEMA_UNAVAILABLE: JSONDecodeError"}
	}
	vErrs := jsonschema.Validate(schema, data)
	var out []string
	for _, ve := range vErrs {
		if cls, payload := schemacontracts.ClassifySchemaError("config", ".gsd/config.yaml", data, fmt.Sprintf("%s: %s", ve.DotPath(), ve.Message)); cls == "warning" {
			if legacy, _ := payload["legacy_value"].(string); schemacontracts.RenamedCapabilityPacks[legacy] != "" {
				continue
			}
		}
		out = append(out, fmt.Sprintf("CONFIG_SCHEMA_INVALID: %s: %s", ve.DotPath(), ve.Message))
	}
	for _, vgErr := range schemacontracts.CheckVersionGatedContractFeatures("config", data) {
		out = append(out, "CONFIG_SCHEMA_INVALID: "+vgErr)
	}
	if len(out) > 0 {
		return nil, out
	}
	return data, nil
}

func buildRoutingDocument(workspace, site, kind string, unavailable []string) map[string]any {
	cfg, errs := loadRoutingConfig(workspace)
	var resolved modelrouting.ResolvedRoute
	if cfg == nil {
		resolved = modelrouting.ResolvedRoute{
			Site:   site,
			Kind:   kind,
			Errors: errs,
		}
	} else {
		// Runtime dispatchability failures are merged only after the on-disk config has passed
		// schema validation.
		if len(unavailable) > 0 {
			mr, _ := cfg["model_routing"].(map[string]any)
			if mr == nil {
				mr = map[string]any{}
				cfg["model_routing"] = mr
			}
			modelrouting.MergeRuntimeUnavailable(mr, unavailable)
		}
		installed := make(map[string]bool)
		for _, role := range []string{"stage", "ship"} {
			ap := filepath.Join(workspace, ".github", "agents", fmt.Sprintf("_%s.agent.md", role))
			if _, err := os.Stat(ap); err == nil {
				installed[role] = true
			}
		}
		resolved = modelrouting.ResolveSite(cfg, site, kind, installed, nil)
	}
	doc := resolved.ToDocument()
	exitCode := 0
	if len(resolved.Errors) > 0 {
		exitCode = 2
	} else if len(resolved.Degraded) > 0 {
		exitCode = 1
	}
	doc["schema_version"] = "1.0.0"
	doc["exit_code"] = exitCode
	return doc
}
