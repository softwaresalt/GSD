package checkpoint

import (
	"bufio"
	"bytes"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
)

// InventoryEntry is one typed producer in the inventory. A producer is a marked,
// inventoried surface: a document that merely names the raw create operation in
// order to forbid it is never a producer.
type InventoryEntry struct {
	ID         string   `json:"id"`
	Kind       string   `json:"kind"`
	RawAllowed bool     `json:"raw_allowed"`
	Surfaces   []string `json:"surfaces"`
}

// Inventory is schemas/checkpoint-producer-inventory.json.
type Inventory struct {
	SchemaVersion int              `json:"schema_version"`
	Entries       []InventoryEntry `json:"entries"`
}

// Marker is one bounded machine marker found at a producer site.
type Marker struct {
	ID      string
	Via     string // "adapter" or "raw"
	Surface string // slash-separated path relative to the workspace root
}

// Producer kinds.
const (
	KindAdapter = "adapter"
	KindAgent   = "agent"
)

// Violation codes.
const (
	ViolationMarkerWithoutEntry   = "MARKER_WITHOUT_ENTRY"
	ViolationEntryWithoutMarker   = "ENTRY_WITHOUT_MARKER"
	ViolationSurfaceMismatch      = "SURFACE_MISMATCH"
	ViolationRawAllowedCount      = "RAW_ALLOWED_COUNT"
	ViolationRawAllowedNotAdapter = "RAW_ALLOWED_NOT_ADAPTER"
	ViolationMarkerMalformed      = "MARKER_MALFORMED"
	ViolationProhibitedRaw        = "PROHIBITED_RAW_PRODUCER"
	ViolationDuplicateEntry       = "DUPLICATE_ENTRY"
	ViolationDuplicateMarker      = "DUPLICATE_MARKER"
)

// Violation is one verifier finding.
type Violation struct {
	Code    string `json:"code"`
	ID      string `json:"id,omitempty"`
	Surface string `json:"surface,omitempty"`
	Detail  string `json:"detail,omitempty"`
}

// VerifyOptions toggles the prohibition assertion. It is OFF in the inert
// build-out and switched on by the atomic activation.
type VerifyOptions struct {
	EnforceProhibition bool
}

// InventoryPath is the workspace-relative inventory location.
const InventoryPath = "schemas/checkpoint-producer-inventory.json"

// DefaultScanRoots are the workspace-relative trees searched for markers.
var DefaultScanRoots = []string{"internal/checkpoint", "templates/agents", ".github/agents"}

var (
	idPattern = regexp.MustCompile(`^[a-z0-9][a-z0-9-]*$`)
	// markerCandidate matches ONLY a whole line that is a comment carrying the
	// marker keyword; prose that merely mentions the keyword never matches.
	markerCandidate = regexp.MustCompile(`^\s*(?://|<!--)\s*checkpoint-producer:\s*(.*?)\s*(?:-->)?\s*$`)
	markerBody      = regexp.MustCompile(`^id=([a-z0-9][a-z0-9-]*) via=(adapter|raw)$`)
)

type rawEntry struct {
	ID         *string  `json:"id"`
	Kind       *string  `json:"kind"`
	RawAllowed *bool    `json:"raw_allowed"`
	Surfaces   []string `json:"surfaces"`
}

type rawInventory struct {
	Schema        string          `json:"$schema"`
	Title         string          `json:"title"`
	Description   string          `json:"description"`
	Type          string          `json:"type"`
	Required      json.RawMessage `json:"required"`
	Properties    json.RawMessage `json:"properties"`
	SchemaVersion *int            `json:"schema_version"`
	Entries       []rawEntry      `json:"entries"`
}

// LoadInventory reads and shape-validates the inventory, failing closed.
func LoadInventory(p string) (Inventory, error) {
	res := ops.ReadBoundedJSON(p, ops.BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 16})
	if res.Quarantine != nil {
		return Inventory{}, fmt.Errorf("inventory unreadable (%s): %s", res.Quarantine.Reason, res.Quarantine.Detail)
	}
	data, err := os.ReadFile(p)
	if err != nil {
		return Inventory{}, err
	}
	dec := json.NewDecoder(bytes.NewReader(data))
	dec.DisallowUnknownFields()
	var raw rawInventory
	if err := dec.Decode(&raw); err != nil {
		return Inventory{}, fmt.Errorf("inventory shape: %w", err)
	}
	if raw.SchemaVersion == nil || *raw.SchemaVersion != 1 {
		return Inventory{}, fmt.Errorf("inventory schema_version must be 1")
	}
	inv := Inventory{SchemaVersion: 1}
	for i, e := range raw.Entries {
		switch {
		case e.ID == nil || !idPattern.MatchString(*e.ID):
			return Inventory{}, fmt.Errorf("entry %d: id missing or invalid", i)
		case e.Kind == nil || (*e.Kind != KindAdapter && *e.Kind != KindAgent):
			return Inventory{}, fmt.Errorf("entry %q: kind must be %q or %q", *e.ID, KindAdapter, KindAgent)
		case e.RawAllowed == nil:
			return Inventory{}, fmt.Errorf("entry %q: raw_allowed is required", *e.ID)
		case len(e.Surfaces) == 0:
			return Inventory{}, fmt.Errorf("entry %q: at least one surface is required", *e.ID)
		}
		for _, s := range e.Surfaces {
			if s == "" || path.IsAbs(s) || strings.Contains(s, `\`) || path.Clean(s) != s || strings.HasPrefix(s, "..") {
				return Inventory{}, fmt.Errorf("entry %q: surface %q must be a clean workspace-relative slash path", *e.ID, s)
			}
		}
		inv.Entries = append(inv.Entries, InventoryEntry{ID: *e.ID, Kind: *e.Kind, RawAllowed: *e.RawAllowed, Surfaces: e.Surfaces})
	}
	return inv, nil
}

func markerSurfaceFile(name string) bool {
	if strings.HasSuffix(name, "_test.go") {
		return false
	}
	switch strings.ToLower(filepath.Ext(name)) {
	case ".go", ".md", ".tmpl":
		return true
	}
	return false
}

// DiscoverMarkersInWorkspace finds bounded markers under scanRoots (relative to root).
func DiscoverMarkersInWorkspace(root string, scanRoots []string) ([]Marker, []Violation, error) {
	return nil, nil, errors.New("234.015-T: unimplemented")
}

// DiscoverMarkers finds bounded markers under scanRoots (relative to root).
// Marker-shaped lines that do not parse are reported as MARKER_MALFORMED so a
// typo can never hide a producer.
func DiscoverMarkers(root string, scanRoots []string) ([]Marker, []Violation, error) {
	var markers []Marker
	var bad []Violation
	for _, sr := range scanRoots {
		base := filepath.Join(root, filepath.FromSlash(sr))
		st, err := os.Stat(base)
		if err != nil || !st.IsDir() {
			return nil, nil, fmt.Errorf("scan root %q is not a directory", sr)
		}
		err = filepath.WalkDir(base, func(p string, d fs.DirEntry, werr error) error {
			if werr != nil {
				return werr
			}
			if d.IsDir() || !markerSurfaceFile(d.Name()) {
				return nil
			}
			rel, rerr := filepath.Rel(root, p)
			if rerr != nil {
				return rerr
			}
			rel = filepath.ToSlash(rel)
			if info, ierr := d.Info(); ierr != nil || info.Size() > 4<<20 {
				return fmt.Errorf("marker surface %s is unreadable or oversized", rel)
			}
			f, oerr := os.Open(p)
			if oerr != nil {
				return oerr
			}
			defer f.Close()
			sc := bufio.NewScanner(f)
			sc.Buffer(make([]byte, 0, 64*1024), 1<<20)
			for sc.Scan() {
				m := markerCandidate.FindStringSubmatch(sc.Text())
				if m == nil {
					continue
				}
				body := markerBody.FindStringSubmatch(m[1])
				if body == nil {
					bad = append(bad, Violation{Code: ViolationMarkerMalformed, Surface: rel, Detail: m[1]})
					continue
				}
				markers = append(markers, Marker{ID: body[1], Via: body[2], Surface: rel})
			}
			return sc.Err()
		})
		if err != nil {
			return nil, nil, err
		}
	}
	return markers, bad, nil
}

func sortViolations(vs []Violation) []Violation {
	sort.SliceStable(vs, func(i, j int) bool {
		a, b := vs[i], vs[j]
		if a.Code != b.Code {
			return a.Code < b.Code
		}
		if a.ID != b.ID {
			return a.ID < b.ID
		}
		return a.Surface < b.Surface
	})
	return vs
}

// VerifyInventory reconciles markers against inventory entries as a BIJECTION
// and, when enabled, asserts the prohibition: only a marked, inventoried
// raw-allowed surface may reach the raw create operation.
func VerifyInventory(inv Inventory, markers []Marker, opts VerifyOptions) []Violation {
	var vs []Violation
	byID := map[string]InventoryEntry{}
	rawAllowed := 0
	for _, e := range inv.Entries {
		if _, dup := byID[e.ID]; dup {
			vs = append(vs, Violation{Code: ViolationDuplicateEntry, ID: e.ID})
			continue
		}
		byID[e.ID] = e
		if e.RawAllowed {
			rawAllowed++
			if e.Kind != KindAdapter {
				vs = append(vs, Violation{Code: ViolationRawAllowedNotAdapter, ID: e.ID, Detail: "the only raw-allowed entry must be the adapter implementation"})
			}
		}
	}
	if rawAllowed != 1 {
		vs = append(vs, Violation{Code: ViolationRawAllowedCount, Detail: fmt.Sprintf("exactly one raw-allowed entry is required, found %d", rawAllowed)})
	}
	seen := map[string]map[string]bool{}
	markerCount := map[[2]string]int{}
	for _, m := range markers {
		markerCount[[2]string{m.ID, m.Surface}]++
		if markerCount[[2]string{m.ID, m.Surface}] == 2 {
			vs = append(vs, Violation{Code: ViolationDuplicateMarker, ID: m.ID, Surface: m.Surface, Detail: "the same marker appears more than once on one surface"})
		}
		e, ok := byID[m.ID]
		if !ok {
			vs = append(vs, Violation{Code: ViolationMarkerWithoutEntry, ID: m.ID, Surface: m.Surface})
			continue
		}
		if seen[m.ID] == nil {
			seen[m.ID] = map[string]bool{}
		}
		seen[m.ID][m.Surface] = true
		declared := false
		for _, s := range e.Surfaces {
			if s == m.Surface {
				declared = true
			}
		}
		if !declared {
			vs = append(vs, Violation{Code: ViolationSurfaceMismatch, ID: m.ID, Surface: m.Surface, Detail: "marker is on a surface the entry does not declare"})
		}
		if opts.EnforceProhibition && m.Via == "raw" && !e.RawAllowed {
			vs = append(vs, Violation{Code: ViolationProhibitedRaw, ID: m.ID, Surface: m.Surface, Detail: "producer reaches the raw create operation; it must use the adapter"})
		}
	}
	for id, e := range byID {
		for _, s := range e.Surfaces {
			if !seen[id][s] {
				vs = append(vs, Violation{Code: ViolationEntryWithoutMarker, ID: id, Surface: s})
			}
		}
	}
	return sortViolations(vs)
}

// VerifyWorkspace loads the inventory, discovers markers over DefaultScanRoots
// and reconciles them.
func VerifyWorkspace(root string, opts VerifyOptions) ([]Violation, error) {
	inv, err := LoadInventory(filepath.Join(root, filepath.FromSlash(InventoryPath)))
	if err != nil {
		return nil, err
	}
	markers, bad, err := DiscoverMarkers(root, DefaultScanRoots)
	if err != nil {
		return nil, err
	}
	return sortViolations(append(bad, VerifyInventory(inv, markers, opts)...)), nil
}
