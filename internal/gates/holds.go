package gates

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

const (
	// TokenShipmentOnHold blocks pre_claim when the shipment, a member, or a covering container is held.
	TokenShipmentOnHold = "SHIPMENT_ON_HOLD"
	// TokenStashHoldScanUnavailable is a fail-closed integrity error that --force never overrides.
	TokenStashHoldScanUnavailable = "STASH_HOLD_SCAN_UNAVAILABLE"
)

// maxStashScanBytes bounds the stash file read; larger files fail closed.
const maxStashScanBytes = 8 << 20

// HoldRecord is one reason a backlog item is held. Upward records were
// propagated from a held child or member and never hold siblings.
type HoldRecord struct {
	TargetID string
	Source   string
	Reason   string
	Upward   bool
}

var (
	holdClauseRe = regexp.MustCompile(`(?:[^\r\n;|.]|\.\d)+`)
	holdMarkRe   = regexp.MustCompile(`(?i)\bHOLD:\s*`)
	holdPhraseRe = regexp.MustCompile(`(?i)\bmust not be claimed\b|\bdo not claim\b`)
	holdIDRe     = regexp.MustCompile(`\b\d+(?:\.\d+)*-(?:S|F|T|ST)\b`)
	holdLabels   = map[string]bool{"hold": true, "on-hold": true, "held": true, "blocked-on-operator": true}
)

type holdItem struct {
	id, kind, status, parent, title, body string
	archivedStatus, archivedFrom          string
	members                               []string
	direct                                []HoldRecord
}

// holdArchivedFromValid reports whether archived_from is well-formed provenance: a non-empty,
// workspace-relative, forward-slash path to a Markdown record with no parent traversal.
func holdArchivedFromValid(p string) bool {
	if p == "" || strings.TrimSpace(p) != p || strings.ContainsAny(p, "\\\x00") || strings.HasPrefix(p, "/") ||
		filepath.VolumeName(p) != "" || !strings.HasSuffix(p, ".md") {
		return false
	}
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// holdArchivedCompleted reports whether an archive-resident record is a completed member in either valid
// representation: terminal relocation (status done) or explicit archival (status archived with
// archived_status done and well-formed archived_from provenance). Archived records without
// successful-completion provenance are excluded.
func (it *holdItem) holdArchivedCompleted() bool {
	switch it.status {
	case "done":
		return true
	case "archived":
		return it.archivedStatus == "done" && holdArchivedFromValid(it.archivedFrom)
	}
	return false
}

func holdTerminalStatus(s string) bool {
	return terminalCompletedStatuses[s] || s == "archived" || s == "abandoned"
}

func customFieldHeld(v any) (bool, string) {
	switch t := v.(type) {
	case nil:
		return false, ""
	case bool:
		if t {
			return true, "true"
		}
		return false, ""
	case string:
		s := strings.TrimSpace(t)
		l := strings.ToLower(s)
		if s == "" || l == "false" || l == "none" {
			return false, ""
		}
		return true, s
	}
	// Structured or numeric hold markers fail closed as held.
	return true, fmt.Sprint(v)
}

// parseHoldLabels reads frontmatter labels, failing closed on any shape other
// than null, a string list, or a scalar string (comma-separated or single).
func parseHoldLabels(v any) ([]string, error) {
	switch t := v.(type) {
	case nil:
		return nil, nil
	case string:
		var out []string
		for _, tok := range strings.Split(t, ",") {
			if s := strings.TrimSpace(tok); s != "" {
				out = append(out, s)
			}
		}
		return out, nil
	case []string:
		return t, nil
	case []any:
		out := make([]string, 0, len(t))
		for _, e := range t {
			s, ok := e.(string)
			if !ok {
				return nil, errors.New("malformed labels in frontmatter: non-string element")
			}
			out = append(out, s)
		}
		return out, nil
	}
	return nil, errors.New("malformed labels in frontmatter")
}

func loadHoldItems(queueDir string) (map[string]*holdItem, error) {
	return loadHoldItemsFrom(queueDir, "queue", nil)
}

// loadArchivedDoneHoldItems loads archive-resident completed records (status done, or status archived with
// archived_status done and well-formed archived_from provenance) so a stash HOLD: naming a completed member or
// covering feature of a still-live shipment keeps propagating to that shipment. Archived shipments
// are never returned: they are not live shipments. A missing archive directory
// yields an empty map; an unusable archive fails closed like the queue.
func loadArchivedDoneHoldItems(archiveDir string) (map[string]*holdItem, error) {
	return loadHoldItemsFrom(archiveDir, "archive", func(it *holdItem) bool {
		return it.holdArchivedCompleted() && it.kind != "shipment"
	})
}

// loadHoldItemsFrom parses every regular *.md record under dir. A non-nil keep
// filter drops records it rejects after parsing.
func loadHoldItemsFrom(queueDir, label string, keep func(*holdItem) bool) (map[string]*holdItem, error) {
	qInfo, err := os.Lstat(queueDir)
	if err != nil {
		if os.IsNotExist(err) {
			return map[string]*holdItem{}, nil
		}
		return nil, err
	}
	if qInfo.Mode()&os.ModeSymlink != 0 || !qInfo.IsDir() {
		return nil, fmt.Errorf("%s directory %s is not a regular directory", label, queueDir)
	}
	entries, err := os.ReadDir(queueDir)
	if err != nil {
		return nil, err
	}
	items := map[string]*holdItem{}
	for _, e := range entries {
		if e.Type()&os.ModeSymlink != 0 {
			return nil, fmt.Errorf("%s entry %s is a symlink", label, e.Name())
		}
		if e.IsDir() || !strings.HasSuffix(strings.ToLower(e.Name()), ".md") {
			continue
		}
		path := filepath.Join(queueDir, e.Name())
		info, err := os.Lstat(path)
		if err != nil {
			return nil, err
		}
		if !info.Mode().IsRegular() {
			return nil, fmt.Errorf("%s entry %s is not a regular file", label, e.Name())
		}
		absPath, err := filepath.Abs(path)
		if err != nil {
			return nil, err
		}
		resolved, err := safefs.ResolveContainedPath(filepath.Dir(queueDir), absPath)
		if err != nil {
			return nil, fmt.Errorf("%s entry %s: %w", label, e.Name(), err)
		}
		raw, err := os.ReadFile(resolved)
		if err != nil {
			return nil, err
		}
		m := frontmatterRegex.FindSubmatchIndex(raw)
		if m == nil {
			return nil, fmt.Errorf("%s entry %s: missing YAML frontmatter", label, e.Name())
		}
		var fm map[string]any
		if err := yaml.Unmarshal(raw[m[2]:m[3]], &fm); err != nil || fm == nil {
			return nil, fmt.Errorf("%s entry %s: malformed YAML frontmatter", label, e.Name())
		}
		if fm["id"] == nil || strings.TrimSpace(fmt.Sprint(fm["id"])) == "" {
			return nil, fmt.Errorf("%s entry %s: missing id in frontmatter", label, e.Name())
		}
		it := &holdItem{id: strings.TrimSpace(fmt.Sprint(fm["id"])), kind: "task", status: "pending", body: string(raw[m[1]:])}
		if s, ok := fm["artifact_type"].(string); ok && strings.TrimSpace(s) != "" {
			it.kind = strings.ToLower(strings.TrimSpace(s))
		}
		if s, ok := fm["status"].(string); ok && strings.TrimSpace(s) != "" {
			it.status = strings.ToLower(strings.TrimSpace(s))
		}
		if it.status == "archived" {
			if s, ok := fm["archived_status"].(string); ok {
				it.archivedStatus = strings.ToLower(strings.TrimSpace(s))
			}
			if s, ok := fm["archived_from"].(string); ok {
				it.archivedFrom = s
			}
		}
		if fm["parent_id"] != nil {
			it.parent = strings.TrimSpace(fmt.Sprint(fm["parent_id"]))
		}
		if s, ok := fm["title"].(string); ok {
			it.title = s
		}
		if it.kind == "shipment" {
			it.members = extractShipmentManifestIDs(fm)
		}
		labels, err := parseHoldLabels(fm["labels"])
		if err != nil {
			return nil, fmt.Errorf("%s entry %s: %w", label, e.Name(), err)
		}
		var cf map[string]any
		if fm["custom_fields"] != nil {
			var ok bool
			if cf, ok = fm["custom_fields"].(map[string]any); !ok {
				return nil, fmt.Errorf("%s entry %s: malformed custom_fields in frontmatter", label, e.Name())
			}
		}
		if !holdTerminalStatus(it.status) {
			for _, l := range labels {
				ll := strings.ToLower(strings.TrimSpace(l))
				if holdLabels[ll] || strings.HasPrefix(ll, "hold:") {
					it.direct = append(it.direct, HoldRecord{TargetID: it.id, Source: "label:" + ll, Reason: "label " + ll})
				}
			}
			for _, key := range []string{"hold", "on_hold"} {
				if held, why := customFieldHeld(cf[key]); held {
					it.direct = append(it.direct, HoldRecord{TargetID: it.id, Source: "custom_fields." + key, Reason: why})
				}
			}
		}
		if keep != nil && !keep(it) {
			continue
		}
		if _, exists := items[it.id]; exists {
			return nil, fmt.Errorf("%s entry %s: duplicate id %q in frontmatter", label, e.Name(), it.id)
		}
		items[it.id] = it
	}
	return items, nil
}

// scanStashHolds returns active stash HOLD: clause targets keyed by stash entry id.
func scanStashHolds(workspace, root string) (map[string][]string, error) {
	path := filepath.Join(root, "stash.jsonl")
	info, err := os.Lstat(path)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, fmt.Errorf("stash scan: %w", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, errors.New("stash scan: stash.jsonl is not a regular file")
	}
	if info.Size() > maxStashScanBytes {
		return nil, errors.New("stash scan: stash.jsonl exceeds the 8 MiB scan bound")
	}
	base := workspace
	if os.Getenv("BACKLOGIT_WORKSPACE_DIR") != "" {
		base = filepath.Dir(root)
	}
	absPath, err := filepath.Abs(path)
	if err != nil {
		return nil, fmt.Errorf("stash scan: %w", err)
	}
	resolved, err := safefs.ResolveContainedPath(base, absPath)
	if err != nil {
		return nil, fmt.Errorf("stash scan: %w", err)
	}
	data, err := os.ReadFile(resolved)
	if err != nil {
		return nil, fmt.Errorf("stash scan: %w", err)
	}
	if !utf8.Valid(data) {
		return nil, errors.New("stash scan: stash.jsonl is not valid UTF-8")
	}
	out := map[string][]string{}
	for n, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var e map[string]any
		if err := json.Unmarshal([]byte(line), &e); err != nil {
			return nil, fmt.Errorf("stash scan: malformed JSONL at line %d: %w", n+1, err)
		}
		if e == nil {
			return nil, fmt.Errorf("stash scan: record at line %d is not a JSON object", n+1)
		}
		inactive := false
		for _, k := range []string{"status", "state"} {
			if s, ok := e[k].(string); ok {
				switch strings.ToLower(strings.TrimSpace(s)) {
				case "archived", "harvested", "removed":
					inactive = true
				}
			}
		}
		text, textOK := e["text"].(string)
		if !inactive && !textOK {
			return nil, fmt.Errorf("stash scan: record at line %d has a missing or non-string text field", n+1)
		}
		if inactive || text == "" {
			continue
		}
		id := fmt.Sprint(e["id"])
		for _, clause := range holdClauseRe.FindAllString(text, -1) {
			if holdPhraseRe.MatchString(clause) {
				out[id] = append(out[id], holdIDRe.FindAllString(clause, -1)...)
			} else if loc := holdMarkRe.FindStringIndex(clause); loc != nil {
				out[id] = append(out[id], holdIDRe.FindAllString(clause[loc[1]:], -1)...)
			}
		}
	}
	return out, nil
}

// EvaluateWorkspaceHolds returns every hold keyed by target id after
// bidirectional propagation. A non-nil error means the stash could not be
// scanned and eligibility cannot be established (fail closed).
func EvaluateWorkspaceHolds(workspace string) (map[string][]HoldRecord, error) {
	holds := map[string][]HoldRecord{}
	root, rerr := backlogroot.Resolve(workspace, nil)
	if rerr != nil {
		return nil, fmt.Errorf("hold scan: %w", rerr)
	}
	if root == "" {
		return nil, errors.New("hold scan: backlog storage root not found")
	}
	items, err := loadHoldItems(filepath.Join(root, "queue"))
	if err != nil {
		return nil, fmt.Errorf("hold scan: %w", err)
	}
	// Archive-resident done members and covering features stay addressable so a
	// stash HOLD: naming one still reaches a live shipment that manifests it.
	archivedDone, err := loadArchivedDoneHoldItems(filepath.Join(root, "archive"))
	if err != nil {
		return nil, fmt.Errorf("hold scan: %w", err)
	}
	archivedIDs := map[string]bool{}
	for id, it := range archivedDone {
		if _, inQueue := items[id]; !inQueue {
			items[id] = it
			archivedIDs[id] = true
		}
	}
	stash, err := scanStashHolds(workspace, root)
	if err != nil {
		return nil, err
	}

	seen := map[string]bool{}
	add := func(r HoldRecord) {
		k := r.TargetID + "\x00" + r.Source
		if !seen[k] {
			seen[k] = true
			holds[r.TargetID] = append(holds[r.TargetID], r)
		}
	}
	for _, it := range items {
		for _, r := range it.direct {
			add(r)
		}
		if it.kind == "shipment" && it.status == "queued" && strings.HasPrefix(strings.ToUpper(strings.TrimSpace(it.title)), "HOLD GATE") {
			src := "hold_gate:" + it.id
			add(HoldRecord{TargetID: it.id, Source: src, Reason: "HOLD GATE shipment"})
			for _, id := range holdIDRe.FindAllString(it.title+"\n"+it.body, -1) {
				if t, live := items[id]; live && id != it.id && !holdTerminalStatus(t.status) {
					add(HoldRecord{TargetID: id, Source: src, Reason: "named by HOLD GATE shipment " + it.id})
				}
			}
		}
	}
	for entry, ids := range stash {
		for _, id := range ids {
			if it, live := items[id]; live && (!holdTerminalStatus(it.status) || archivedIDs[id]) {
				add(HoldRecord{TargetID: id, Source: "stash:" + entry, Reason: "active stash HOLD: clause"})
			}
		}
	}

	children := map[string][]string{}
	for id, it := range items {
		if it.parent != "" {
			children[it.parent] = append(children[it.parent], id)
		}
	}
	var descendants func(id string, visited map[string]bool, out *[]string)
	descendants = func(id string, visited map[string]bool, out *[]string) {
		for _, c := range children[id] {
			if !visited[c] {
				visited[c] = true
				*out = append(*out, c)
				descendants(c, visited, out)
			}
		}
	}
	ancestors := func(id string) []string {
		var out []string
		seenA := map[string]bool{id: true}
		for p := items[id]; p != nil && p.parent != "" && !seenA[p.parent]; p = items[p.parent] {
			seenA[p.parent] = true
			out = append(out, p.parent)
		}
		return out
	}
	var shipments []string
	for id, it := range items {
		if it.kind == "shipment" {
			shipments = append(shipments, id)
		}
	}
	sort.Strings(shipments)

	direct := map[string][]HoldRecord{}
	for id, rs := range holds {
		direct[id] = append([]HoldRecord(nil), rs...)
	}
	directIDs := make([]string, 0, len(direct))
	for id := range direct {
		directIDs = append(directIDs, id)
	}
	sort.Strings(directIDs)

	coverUp := func(covered []string, exclude, via string, rec HoldRecord) {
		for _, sid := range shipments {
			if sid == exclude || holdTerminalStatus(items[sid].status) {
				continue
			}
			for _, m := range items[sid].members {
				for _, c := range covered {
					if m == c {
						add(HoldRecord{TargetID: sid, Source: "member:" + via + " (" + rec.Source + ")", Reason: rec.Reason, Upward: true})
					}
				}
			}
		}
	}
	for _, id := range directIDs {
		it, ok := items[id]
		if !ok {
			continue
		}
		for _, rec := range direct[id] {
			// Downward: held container -> members and every descendant.
			var targets []string
			visited := map[string]bool{id: true}
			if it.kind == "shipment" {
				for _, m := range it.members {
					if !visited[m] {
						visited[m] = true
						targets = append(targets, m)
					}
					descendants(m, visited, &targets)
				}
				src := "shipment:" + id + " (" + rec.Source + ")"
				for _, t := range targets {
					add(HoldRecord{TargetID: t, Source: src, Reason: rec.Reason})
					covered := []string{t}
					descendants(t, map[string]bool{t: true}, &covered)
					coverUp(covered, id, t, rec)
				}
			} else {
				descendants(id, visited, &targets)
				src := "parent:" + id + " (" + rec.Source + ")"
				for _, t := range targets {
					add(HoldRecord{TargetID: t, Source: src, Reason: rec.Reason})
				}
			}
			// Upward: held member/child -> ancestors and covering shipments.
			if it.kind == "shipment" {
				continue
			}
			chain := append([]string{id}, ancestors(id)...)
			for _, a := range chain[1:] {
				add(HoldRecord{TargetID: a, Source: "child:" + id + " (" + rec.Source + ")", Reason: rec.Reason, Upward: true})
			}
			// A held container also holds shipments that manifest only its descendants.
			covered := append([]string(nil), chain...)
			descendants(id, map[string]bool{id: true}, &covered)
			coverUp(covered, "", id, rec)
		}
	}
	for id := range holds {
		sort.Slice(holds[id], func(i, j int) bool { return holds[id][i].Source < holds[id][j].Source })
	}
	return holds, nil
}

// LoadShipmentCoverage maps every queued manifest member to its covering
// shipments. It returns an empty map when the coverage cannot be established;
// callers that must fail closed use LoadShipmentCoverageChecked.
//
// Deprecated: use LoadShipmentCoverageChecked, which returns errors instead of an empty map.
func LoadShipmentCoverage(workspace string) map[string][]string {
	cov, err := LoadShipmentCoverageChecked(workspace)
	if err != nil {
		return map[string][]string{}
	}
	return cov
}

// LoadShipmentCoverageChecked maps every queued manifest member to its covering
// shipments, failing closed when the backlog root or a queue item is unusable.
func LoadShipmentCoverageChecked(workspace string) (map[string][]string, error) {
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("shipment coverage: %w", err)
	}
	if root == "" {
		return nil, errors.New("shipment coverage: backlog storage root not found")
	}
	items, err := loadHoldItems(filepath.Join(root, "queue"))
	if err != nil {
		return nil, fmt.Errorf("shipment coverage: %w", err)
	}
	cov := map[string][]string{}
	for id, it := range items {
		for _, m := range it.members {
			cov[m] = append(cov[m], id)
		}
	}
	for m := range cov {
		sort.Strings(cov[m])
	}
	return cov, nil
}

// SelectNextEligibleTasksWithHolds removes held tasks from the eligible set. A
// candidate is held by a record on its own id, or by a non-upward record on
// any parent_id ancestor or covering shipment, so a held child never holds its
// siblings. The returned map lists the excluded candidates and their sources.
func SelectNextEligibleTasksWithHolds(nodes map[string]DAGNode, archivedCompletedIDs map[string]bool, holds map[string][]HoldRecord, coveringShipments map[string][]string) (EligibilityResult, map[string][]string) {
	res := SelectNextEligibleTasks(nodes, archivedCompletedIDs)
	held := map[string][]string{}
	collect := func(id string, includeUpward bool, into *[]string) {
		for _, r := range holds[id] {
			if includeUpward || !r.Upward {
				*into = append(*into, r.Source)
			}
		}
	}
	var eligible []string
	for _, id := range res.EligibleTasks {
		var src []string
		collect(id, true, &src)
		seenA := map[string]bool{id: true}
		for p := nodes[id].ParentID; p != "" && !seenA[p]; p = nodes[p].ParentID {
			seenA[p] = true
			collect(p, false, &src)
		}
		for _, sid := range coveringShipments[id] {
			collect(sid, false, &src)
		}
		if len(src) == 0 {
			eligible = append(eligible, id)
			continue
		}
		held[id] = src
		res.BlockedTasks[id] = append(res.BlockedTasks[id], "hold:"+strings.Join(src, ","))
	}
	res.EligibleTasks = eligible
	return res, held
}
