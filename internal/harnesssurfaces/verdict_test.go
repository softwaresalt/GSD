package harnesssurfaces

import (
	"bytes"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

// fixtureWorkspace builds a workspace whose 100-S shipment resolves to exit 0
// ("ready"), 1 ("noharness") or 2 ("unresolved").
func fixtureWorkspace(t *testing.T, kind string) string {
	t.Helper()
	ws := t.TempDir()
	queue := filepath.Join(ws, ".backlogit", "queue")
	if err := os.MkdirAll(queue, 0o755); err != nil {
		t.Fatal(err)
	}
	label := "harness-surface:none"
	if kind == "noharness" {
		label = "harness-surface:harness-architect"
		if err := os.MkdirAll(filepath.Join(ws, ".gsd"), 0o755); err != nil {
			t.Fatal(err)
		}
		manifest := "artifacts: []\nvariables_used:\n  PROJECT_NAME: Demo\n"
		if err := os.WriteFile(filepath.Join(ws, ".gsd", "harness-manifest.yaml"), []byte(manifest), 0o644); err != nil {
			t.Fatal(err)
		}
	}
	ship := "---\nid: 100-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 100.001-T\n---\n"
	task := "---\nid: 100.001-T\nartifact_type: task\nlabels:\n  - " + label + "\n---\n"
	if kind == "unresolved" {
		ship = "---\nid: 999-S\nartifact_type: shipment\ncustom_fields:\n  items:\n    - 999.001-T\n---\n"
		task = "---\nid: 999.001-T\nartifact_type: task\nlabels:\n  - harness-surface:none\n---\n"
		if err := os.WriteFile(filepath.Join(queue, "999-S.md"), []byte(ship), 0o644); err != nil {
			t.Fatal(err)
		}
		return ws
	}
	if err := os.WriteFile(filepath.Join(queue, "100-S.md"), []byte(ship), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(queue, "100.001-T.md"), []byte(task), 0o644); err != nil {
		t.Fatal(err)
	}
	return ws
}

func genuineDoc(t *testing.T, kind string) (doc []byte, exit int) {
	t.Helper()
	res, err := ResolveShipment(fixtureWorkspace(t, kind), "100-S", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res.ToDocument())
	if err != nil {
		t.Fatal(err)
	}
	return append(b, '\n'), res.ExitCode
}

func TestAcceptResolutionGenuinePerState(t *testing.T) {
	for kind, want := range map[string]ResolutionState{
		"ready": StateHarnessReady, "noharness": StateNoHarness, "unresolved": StateUnresolved,
	} {
		doc, exit := genuineDoc(t, kind)
		if StateExit[want] != exit {
			t.Fatalf("%s: fixture produced exit %d, want %d", kind, exit, StateExit[want])
		}
		v := AcceptResolution("100-S", exit, doc, nil)
		if v.Accepted == nil || v.Accepted.State != want || v.Accepted.ExitCode != exit {
			t.Fatalf("%s: expected accepted %s, got %+v", kind, want, v)
		}
		// A document with no trailing LF is also acceptable.
		if v := AcceptResolution("100-S", exit, bytes.TrimSuffix(doc, []byte("\n")), nil); v.Accepted == nil {
			t.Fatalf("%s: no-LF document rejected: %+v", kind, v)
		}
	}
}

func TestAcceptResolutionInvalidShipmentID(t *testing.T) {
	res, err := ResolveShipment(fixtureWorkspace(t, "ready"), "bad", nil)
	if err != nil {
		t.Fatal(err)
	}
	b, err := json.Marshal(res.ToDocument())
	if err != nil {
		t.Fatal(err)
	}
	v := AcceptResolution("bad", res.ExitCode, append(b, '\n'), nil)
	if v.Accepted == nil || v.Accepted.ReasonCode != "SHIPMENT_ID_INVALID" {
		t.Fatalf("genuine SHIPMENT_ID_INVALID outcome not accepted: %+v", v)
	}
}

func TestAcceptResolutionNotObserved(t *testing.T) {
	good, exit := genuineDoc(t, "ready")
	body := bytes.TrimSuffix(good, []byte("\n"))
	mutate := func(old, repl string) []byte {
		s := string(body)
		if !strings.Contains(s, old) {
			t.Fatalf("fixture lacks %q in %s", old, s)
		}
		return []byte(strings.Replace(s, old, repl, 1))
	}
	deep := strings.Repeat("[", 100000) + strings.Repeat("]", 100000)
	cases := []struct {
		name     string
		status   int
		stdout   []byte
		stderr   []byte
		shipment string
	}{
		{"startup failure", 1, nil, []byte("panic: boom\n"), "100-S"},
		{"unknown command", 2, nil, []byte("usage: gsd\ngsd: unknown command\n"), "100-S"},
		{"usage error", 2, nil, []byte("usage: gsd harness resolve ...\n"), "100-S"},
		{"help text", 0, []byte("Usage: gsd harness resolve --workspace PATH --shipment ID --json\n"), nil, "100-S"},
		{"empty stdout", exit, nil, nil, "100-S"},
		{"malformed json", exit, []byte(`{"state":`), nil, "100-S"},
		{"two documents", exit, append(append(append([]byte{}, body...), '\n'), good...), nil, "100-S"},
		{"leading output", exit, append([]byte("note\n"), good...), nil, "100-S"},
		{"leading whitespace", exit, append([]byte(" "), good...), nil, "100-S"},
		{"trailing output", exit, append(append([]byte{}, good...), []byte("done\n")...), nil, "100-S"},
		{"status mismatch", 1, good, nil, "100-S"},
		{"shipment mismatch", exit, good, nil, "200-S"},
		{"doc shipment differs", exit, mutate(`"shipment_id":"100-S"`, `"shipment_id":"200-S"`), nil, "100-S"},
		{"state mismatch", exit, mutate(`"state":"HARNESS_READY"`, `"state":"NO_HARNESS"`), nil, "100-S"},
		{"schema invalid", exit, mutate(`"schema_version":"1.0.0"`, `"schema_version":"2.0.0"`), nil, "100-S"},
		{"extra field", exit, mutate(`"state":`, `"extra":1,"state":`), nil, "100-S"},
		{"stderr non-empty", exit, good, []byte("warn\n"), "100-S"},
		{"float exit_code", exit, mutate(`"exit_code":0`, `"exit_code":0.0`), nil, "100-S"},
		{"exponent exit_code", exit, mutate(`"exit_code":0`, `"exit_code":0e0`), nil, "100-S"},
		{"deep nesting", exit, []byte(deep), nil, "100-S"},
		{"oversized", exit, append(append([]byte(`{"x":"`), bytes.Repeat([]byte("a"), MaxVerdictInputBytes)...), []byte(`"}`)...), nil, "100-S"},
		{"duplicate keys", exit, mutate(`"state":"HARNESS_READY"`, `"state":"HARNESS_READY","state":"HARNESS_READY"`), nil, "100-S"},
		{"NaN", exit, mutate(`"exit_code":0`, `"exit_code":NaN`), nil, "100-S"},
		{"diagnostics out-of-range number", exit, mutate(`"diagnostics":[]`, `"diagnostics":[1e1000]`), nil, "100-S"},
		{"Infinity", exit, mutate(`"exit_code":0`, `"exit_code":Infinity`), nil, "100-S"},
		{"second trailing LF", exit, append(append([]byte{}, good...), '\n'), nil, "100-S"},
		{"CRLF", exit, append(append([]byte{}, body...), '\r', '\n'), nil, "100-S"},
		{"invalid utf8", exit, append(append([]byte{}, body...), 0xff), nil, "100-S"},
		{"not an object", exit, []byte("[]\n"), nil, "100-S"},
	}
	for _, c := range cases {
		v := AcceptResolution(c.shipment, c.status, c.stdout, c.stderr)
		if v.Accepted != nil || v.NotObserved == nil || v.NotObserved.SubCode == "" {
			t.Errorf("%s: expected resolver-not-observed, got %+v", c.name, v)
			continue
		}
		if line := FormatVerdictLine(v); !strings.HasPrefix(line, "resolver-not-observed ") {
			t.Errorf("%s: bad line %q", c.name, line)
		}
	}
}
