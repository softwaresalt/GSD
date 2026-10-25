package harnesssurfaces

import (
	"encoding/json"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

type shipAnchor struct {
	ID          string `json:"id"`
	Kind        string `json:"kind"`
	Preserved   bool   `json:"preserved"`
	Description string `json:"description"`
	Text        string `json:"text"`
	Template    string `json:"template"`
	Mirror      string `json:"mirror"`
}

type shipAnchorFile struct {
	Surfaces      map[string]string `json:"surfaces"`
	RecoveryOrder []string          `json:"recovery_order"`
	ClaimMarker   map[string]string `json:"claim_marker"`
	Anchors       []shipAnchor      `json:"anchors"`
}

var wsRun = regexp.MustCompile(`\s+`)

func normShip(s string) string {
	return wsRun.ReplaceAllString(strings.ReplaceAll(s, "\r\n", "\n"), " ")
}

func loadShipActivation(t *testing.T) (shipAnchorFile, map[string]string) {
	t.Helper()
	root := repoRootFromTest(t)
	raw, err := os.ReadFile(filepath.Join(root, "tests", "fixtures", "ship_activation", "expected_anchors.json"))
	if err != nil {
		t.Fatal(err)
	}
	var f shipAnchorFile
	if err := json.Unmarshal(raw, &f); err != nil {
		t.Fatal(err)
	}
	texts := map[string]string{}
	for name, rel := range f.Surfaces {
		b, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(rel)))
		if err != nil {
			t.Fatal(err)
		}
		texts[name] = normShip(string(b))
	}
	return f, texts
}

func (a shipAnchor) textFor(surface string) string {
	v := a.Text
	if surface == "template" && a.Template != "" {
		v = a.Template
	}
	if surface == "mirror" && a.Mirror != "" {
		v = a.Mirror
	}
	return normShip(v)
}

func TestShipHarnessActivationAnchors(t *testing.T) {
	f, texts := loadShipActivation(t)
	for _, surface := range []string{"template", "mirror"} {
		for _, a := range f.Anchors {
			want := a.textFor(surface)
			if strings.TrimSpace(want) == "" {
				continue
			}
			has := strings.Contains(texts[surface], want)
			switch {
			case a.Kind == "present" && !has:
				t.Errorf("%s: missing anchor %s (%s): %q", surface, a.ID, a.Description, want)
			case a.Kind == "absent" && has:
				t.Errorf("%s: anchor %s must be removed (%s): %q", surface, a.ID, a.Description, want)
			}
		}
	}
}

func TestShipHarnessActivationRecoveryOrder(t *testing.T) {
	f, texts := loadShipActivation(t)
	for surface, text := range texts {
		pos := -1
		for _, key := range f.RecoveryOrder {
			i := strings.Index(text, key)
			if i < 0 {
				t.Errorf("%s: recovery order key %q missing", surface, key)
				continue
			}
			if i <= pos {
				t.Errorf("%s: recovery order key %q out of order (FI-13)", surface, key)
			}
			pos = i
		}
	}
}

// The recovery protocol precedes the per-task pre-claim step, which precedes the Claim step.
func TestShipHarnessActivationPreClaimPlacement(t *testing.T) {
	f, texts := loadShipActivation(t)
	for surface, text := range texts {
		rec := strings.Index(text, "### Crash-Resumption / Startup Recovery Protocol")
		t1 := strings.Index(text, "T1 -> T2 -> T3 -> Claim")
		claim := strings.Index(text, normShip(f.ClaimMarker[surface]))
		if t1 < 0 {
			t.Errorf("%s: missing anchor PRECLAIM-ORDER, placement not checkable", surface)
			continue
		}
		if claim < 0 {
			t.Errorf("%s: claim marker %q not found", surface, f.ClaimMarker[surface])
			continue
		}
		if surface == "mirror" && rec >= 0 && rec > t1 {
			t.Errorf("%s: PRECLAIM-ORDER precedes the recovery protocol", surface)
		}
		if t1 > claim {
			t.Errorf("%s: PRECLAIM-ORDER appears after the Claim step (T1 -> T2 -> T3 -> Claim)", surface)
		}
	}
}

func TestShipHarnessActivationSemanticEquality(t *testing.T) {
	f, texts := loadShipActivation(t)
	for _, a := range f.Anchors {
		if a.Kind != "present" || a.Preserved || a.Template != "" || a.Mirror != "" {
			continue
		}
		in := map[string]bool{
			"template": strings.Contains(texts["template"], a.textFor("template")),
			"mirror":   strings.Contains(texts["mirror"], a.textFor("mirror")),
		}
		if in["template"] != in["mirror"] {
			t.Errorf("anchor %s present on only one surface (template=%v mirror=%v)", a.ID, in["template"], in["mirror"])
		}
	}
}
