package reviewescape

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const EscapeSchemaVersion = "1.0.0"

type EscapeObservation struct {
	ID          string   `json:"id"`
	PRNumber    int      `json:"pr_number"`
	SourceKind  string   `json:"source_kind"`
	SourceID    string   `json:"source_id"`
	RCClass     string   `json:"rc_class"`
	RuleSlug    string   `json:"rule_slug"`
	Occurrences int      `json:"occurrences"`
	PathGlobs   []string `json:"path_globs,omitempty"`
}

type EscapeIndex struct {
	SchemaVersion      string              `json:"schema_version"`
	Observations       []EscapeObservation `json:"observations"`
	GraduatedDetectors []string            `json:"graduated_detectors,omitempty"`
}

type HarvestOptions struct {
	Workspace string
	PRNumber  int
	Repo      string
	InputJSON string
	GHPath    string
}

type HarvestSummary struct {
	Added     int `json:"added"`
	Unchanged int `json:"unchanged"`
	Rejected  int `json:"rejected"`
}

func indexPath(workspace string) (string, error) {
	return safefs.ResolveContainedPath(workspace, filepath.FromSlash(".gsd/continuous-learning/pr-escapes.json"))
}

func HarvestPREscapes(ctx context.Context, opts HarvestOptions) (EscapeIndex, HarvestSummary, error) {
	index, err := ReadEscapeIndex(opts.Workspace)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return EscapeIndex{}, HarvestSummary{}, err
	}
	if index.SchemaVersion == "" {
		index = EscapeIndex{SchemaVersion: EscapeSchemaVersion}
	}
	raw, err := harvestInput(ctx, opts)
	if err != nil {
		return EscapeIndex{}, HarvestSummary{}, err
	}
	parsed := safefs.ParseBoundedJSON(raw, opts.InputJSON, safefs.BoundedLimits{MaxBytes: 8 << 20, MaxDepth: 64})
	if parsed.Quarantine != nil {
		return EscapeIndex{}, HarvestSummary{}, fmt.Errorf("harvest JSON quarantined: %s", parsed.Quarantine.Reason)
	}
	observations, rejected := extractObservationSet(parsed.Value, opts.PRNumber)
	known := map[string]bool{}
	for i := range index.Observations {
		known[index.Observations[i].ID] = true
		index.Observations[i].Occurrences = 1
	}
	summary := HarvestSummary{Rejected: rejected}
	for _, observation := range observations {
		if known[observation.ID] {
			summary.Unchanged++
			continue
		}
		known[observation.ID] = true
		index.Observations = append(index.Observations, observation)
		summary.Added++
	}
	sort.Slice(index.Observations, func(i, j int) bool { return index.Observations[i].ID < index.Observations[j].ID })
	path, err := indexPath(opts.Workspace)
	if err != nil {
		return EscapeIndex{}, summary, err
	}
	if err := writeIndex(path, index); err != nil {
		return EscapeIndex{}, summary, err
	}
	return index, summary, nil
}

func harvestInput(ctx context.Context, opts HarvestOptions) ([]byte, error) {
	if opts.InputJSON != "" {
		data, _, err := safefs.ReadContainedReviewFile(opts.Workspace, opts.InputJSON, 8<<20)
		return data, err
	}
	gh := opts.GHPath
	if gh == "" {
		gh = "gh"
	}
	if opts.PRNumber <= 0 || !validRepo(opts.Repo) {
		return nil, errors.New("invalid PR number or repository")
	}
	query := `query($owner:String!,$repo:String!,$pr:Int!){repository(owner:$owner,name:$repo){pullRequest(number:$pr){reviewThreads(first:100){nodes{comments(first:100){nodes{id databaseId body path author{__typename login}}}}}reviews(last:100){nodes{id databaseId body state author{__typename login}}}comments(last:100){nodes{id databaseId body author{__typename login} authorAssociation}}}}}`
	owner, repo, _ := strings.Cut(opts.Repo, "/")
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"gh"}, Argv: []string{gh, "api", "graphql", "-f", "query=" + query, "-f", "owner=" + owner, "-f", "repo=" + repo, "-F", "pr=" + strconv.Itoa(opts.PRNumber)},
		Dir: opts.Workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: opts.Workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("gh api: %s", strings.TrimSpace(string(result.Stderr)))
	}
	parsed := safefs.ParseBoundedJSON(result.Stdout, "graphql harvest", safefs.BoundedLimits{MaxBytes: 8 << 20, MaxDepth: 64})
	if parsed.Quarantine != nil {
		return nil, fmt.Errorf("harvest GraphQL response quarantined: %s", parsed.Quarantine.Reason)
	}
	if err := enrichDispositionPermissions(ctx, opts, gh, owner, repo, parsed.Value); err != nil {
		return nil, err
	}
	return json.Marshal(parsed.Value)
}

func validRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) == 2 && parts[0] != "" && parts[1] != ""
}

func extractObservations(v any, pr int) []EscapeObservation {
	observations, _ := extractObservationSet(v, pr)
	return observations
}

func extractObservationSet(v any, pr int) ([]EscapeObservation, int) {
	observations := []EscapeObservation{}
	rejected := 0
	trustedDisposition := trustedDispositionReviewIDs(v)
	walk(v, func(m map[string]any) {
		author, _ := nestedString(m, "author", "login")
		body, _ := m["body"].(string)
		if !isCopilotAuthor(author) || !strings.Contains(strings.ToLower(body), "escaped_local_review: true") {
			return
		}
		rc, slug := classify(body)
		if rc == "" || slug == "" {
			rejected++
			return
		}
		sourceID := observationSourceID(m)
		sourceKind := "inline"
		if sourceID == "" {
			rejected++
			return
		}
		if p, ok := m["path"].(string); ok && p != "" {
			obs := makeObservation(pr, sourceKind, sourceID, rc, slug, []string{p})
			observations = append(observations, obs)
		} else if trustedDisposition[sourceID] {
			sourceKind = "review_body"
			observations = append(observations, makeObservation(pr, sourceKind, sourceID, rc, slug, nil))
		} else if sourceID != "" && reviewNode(m) {
			rejected++
		}
	})
	return observations, rejected
}

func trustedDispositionReviewIDs(v any) map[string]bool {
	trusted := map[string]bool{}
	walk(v, func(m map[string]any) {
		body, _ := m["body"].(string)
		match := dispositionReviewPattern.FindStringSubmatch(body)
		if len(match) != 2 {
			return
		}
		association, _ := m["authorAssociation"].(string)
		permission, _ := m["permission"].(string)
		authorType, _ := nestedString(m, "author", "__typename")
		if gates.TrustedDispositionAssociations[strings.ToUpper(strings.TrimSpace(association))] &&
			gates.TrustedDispositionPermissions[strings.ToLower(strings.TrimSpace(permission))] &&
			(authorType == "" || authorType == "User") {
			trusted[match[1]] = true
		}
	})
	return trusted
}

var (
	dispositionReviewPattern = regexp.MustCompile(`(?m)^Copilot-Review-Body-Disposition:\s*([0-9]+)\s*$`)
	rcClassPattern           = regexp.MustCompile(`(?i)\bRC-((?:0?[1-9])|(?:1[0-2]))\b`)
)

func observationSourceID(m map[string]any) string {
	for _, key := range []string{"databaseId", "id"} {
		value := stringValue(m[key])
		value = strings.TrimSpace(value)
		if value != "" && value != "<nil>" {
			return value
		}
	}
	return ""
}

func reviewNode(m map[string]any) bool {
	_, hasState := m["state"].(string)
	_, hasCommit := m["commit"].(map[string]any)
	return hasState || hasCommit
}

func makeObservation(pr int, kind, sourceID, rc, slug string, globs []string) EscapeObservation {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\n%s\n%s\n%s\n%s", pr, kind, sourceID, rc, slug)))
	return EscapeObservation{ID: hex.EncodeToString(sum[:]), PRNumber: pr, SourceKind: kind, SourceID: sourceID, RCClass: rc, RuleSlug: slug, Occurrences: 1, PathGlobs: globs}
}

func classify(body string) (string, string) {
	rc, slug, ok := classifyClosed(body)
	if ok {
		return rc, slug
	}
	return "", ""
}

func classifyClosed(body string) (string, string, bool) {
	match := rcClassPattern.FindStringSubmatch(body)
	if len(match) != 2 {
		return "", "", false
	}
	classNumber, err := strconv.Atoi(match[1])
	if err != nil || classNumber != 1 {
		return "", "", false
	}
	low := strings.ToLower(body)
	switch {
	case strings.Contains(low, "authority") || strings.Contains(low, "p-014") || strings.Contains(low, "p014"):
		return "RC-01", "p014-authority-leak", true
	case strings.Contains(low, "role") || strings.Contains(low, "boundary"):
		return "RC-01", "role-boundary-drift", true
	default:
		return "", "", false
	}
}

func isCopilotAuthor(login string) bool {
	norm := strings.ToLower(strings.TrimSpace(login))
	for _, prefix := range gates.CopilotBotLoginPrefixes {
		if strings.HasPrefix(norm, prefix) {
			return true
		}
	}
	return false
}

func nestedString(m map[string]any, keys ...string) (string, bool) {
	var cur any = m
	for _, key := range keys {
		obj, ok := cur.(map[string]any)
		if !ok {
			return "", false
		}
		cur, ok = obj[key]
		if !ok {
			return "", false
		}
	}
	s, ok := cur.(string)
	return s, ok
}

func stringValue(v any) string {
	switch x := v.(type) {
	case string:
		return x
	case json.Number:
		return x.String()
	case float64:
		return strconv.FormatInt(int64(x), 10)
	default:
		return fmt.Sprint(x)
	}
}

func enrichDispositionPermissions(ctx context.Context, opts HarvestOptions, gh, owner, repo string, value any) error {
	lookups := map[string]string{}
	walk(value, func(m map[string]any) {
		body, _ := m["body"].(string)
		if !dispositionReviewPattern.MatchString(body) {
			return
		}
		association, _ := m["authorAssociation"].(string)
		authorType, _ := nestedString(m, "author", "__typename")
		if !gates.TrustedDispositionAssociations[strings.ToUpper(strings.TrimSpace(association))] ||
			(authorType != "" && authorType != "User") {
			return
		}
		login, _ := nestedString(m, "author", "login")
		login = strings.TrimSpace(login)
		if login != "" {
			lookups[login] = ""
		}
	})
	for login := range lookups {
		result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist: []string{"gh"},
			Argv:      []string{gh, "api", fmt.Sprintf("repos/%s/%s/collaborators/%s/permission", owner, repo, url.PathEscape(login))},
			Dir:       opts.Workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: opts.Workspace,
		})
		if err != nil {
			return fmt.Errorf("verify disposition permission for %s: %w", login, err)
		}
		if result.ExitCode != 0 {
			return fmt.Errorf("verify disposition permission for %s: %s", login, strings.TrimSpace(string(result.Stderr)))
		}
		var payload struct {
			Permission string `json:"permission"`
		}
		if err := json.Unmarshal(result.Stdout, &payload); err != nil {
			return fmt.Errorf("verify disposition permission for %s: %w", login, err)
		}
		permission := strings.ToLower(strings.TrimSpace(payload.Permission))
		if !gates.TrustedDispositionPermissions[permission] {
			return fmt.Errorf("disposition author %s lacks repository write permission", login)
		}
		lookups[login] = permission
	}
	walk(value, func(m map[string]any) {
		login, _ := nestedString(m, "author", "login")
		if permission := lookups[strings.TrimSpace(login)]; permission != "" {
			m["permission"] = permission
		}
	})
	return nil
}

func walk(v any, visit func(map[string]any)) {
	switch x := v.(type) {
	case map[string]any:
		visit(x)
		for _, child := range x {
			walk(child, visit)
		}
	case []any:
		for _, child := range x {
			walk(child, visit)
		}
	}
}
