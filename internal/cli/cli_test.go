package cli

import (
	"bytes"
	"encoding/json"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func TestCLIBasicCommands(t *testing.T) {
	var out, errBuf bytes.Buffer
	rc := Run([]string{"version"}, &out, &errBuf)
	if rc != 0 || strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("version failed: rc=%d, out=%q", rc, out.String())
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"home"}, &out, &errBuf)
	if rc != 0 || strings.TrimSpace(out.String()) != version.Home() {
		t.Fatalf("home failed: rc=%d, out=%q", rc, out.String())
	}

	out.Reset()
	errBuf.Reset()
	rc = Run([]string{"help"}, &out, &errBuf)
	if rc != 0 || !strings.Contains(out.String(), "gsd — agent harness framework") {
		t.Fatalf("help failed: rc=%d, out=%q", rc, out.String())
	}
}

func TestCLIRoutingResolveAndHarnessResolve(t *testing.T) {
	home := version.Home()
	var out, errBuf bytes.Buffer
	rc := Run([]string{"routing", "resolve", "--workspace", home, "--site", "stage", "--json"}, &out, &errBuf)
	if rc != 0 {
		t.Fatalf("routing resolve failed: rc=%d, out=%s, err=%s", rc, out.String(), errBuf.String())
	}
	var doc map[string]any
	if err := json.Unmarshal(out.Bytes(), &doc); err != nil {
		t.Fatalf("invalid routing JSON: %v", err)
	}
	if doc["site"] != "stage" || doc["schema_version"] != "1.0.0" {
		t.Fatalf("unexpected routing doc: %+v", doc)
	}
}

func TestStripJSONC(t *testing.T) {
	input := `{
  // Line comment with "quotes"
  "url": "https://example.com//not-a-comment",
  /* Block comment */
  "list": [1, 2, ],
}`
	cleaned, err := StripJSONC(input)
	if err != nil {
		t.Fatalf("StripJSONC failed: %v", err)
	}
	var parsed map[string]any
	if err := json.Unmarshal([]byte(cleaned), &parsed); err != nil {
		t.Fatalf("cleaned JSON failed to parse: %v (%s)", err, cleaned)
	}
	if parsed["url"] != "https://example.com//not-a-comment" {
		t.Fatalf("unexpected url: %v", parsed["url"])
	}
}
