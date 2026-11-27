package reviewescape

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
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
	return ops.ResolveContainedPath(workspace, filepath.FromSlash(".gsd/continuous-learning/pr-escapes.json"))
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
	parsed := ops.ParseBoundedJSON(raw, opts.InputJSON, ops.BoundedLimits{MaxBytes: 8 << 20, MaxDepth: 64})
	if parsed.Quarantine != nil {
		return EscapeIndex{}, HarvestSummary{}, fmt.Errorf("harvest JSON quarantined: %s", parsed.Quarantine.Reason)
	}
	observations := extractObservations(parsed.Value, opts.PRNumber)
	known := map[string]bool{}
	for i := range index.Observations {
		known[index.Observations[i].ID] = true
		index.Observations[i].Occurrences = 1
	}
	summary := HarvestSummary{}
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
		data, _, err := ops.ReadContainedReviewFile(opts.Workspace, opts.InputJSON, 8<<20)
		return data, err
	}
	gh := opts.GHPath
	if gh == "" {
		gh = "gh"
	}
	if opts.PRNumber <= 0 || !validRepo(opts.Repo) {
		return nil, errors.New("invalid PR number or repository")
	}
	query := `query($owner:String!,$repo:String!,$pr:Int!){repository(owner:$owner,name:$repo){pullRequest(number:$pr){reviewThreads(first:100){nodes{comments(first:100){nodes{id body path author{login}}}}}reviews(last:100){nodes{id databaseId body author{login}}}comments(last:100){nodes{id databaseId body author{login} authorAssociation}}}}}`
	owner, repo, _ := strings.Cut(opts.Repo, "/")
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"gh"}, Argv: []string{gh, "api", "graphql", "-f", "query=" + query, "-f", "owner=" + owner, "-f", "repo=" + repo, "-F", "pr=" + strconv.Itoa(opts.PRNumber)},
		Dir: opts.Workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: opts.Workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("gh api: %s", strings.TrimSpace(string(result.Stderr)))
	}
	return result.Stdout, nil
}

func validRepo(repo string) bool {
	parts := strings.Split(repo, "/")
	return len(parts) == 2 && parts[0] != "" && parts[1] != ""
}

func extractObservations(v any, pr int) []EscapeObservation {
	observations := []EscapeObservation{}
	trustedDisposition := hasTrustedDisposition(v)
	walk(v, func(m map[string]any) {
		author, _ := nestedString(m, "author", "login")
		body, _ := m["body"].(string)
		if !isCopilotAuthor(author) || !strings.Contains(strings.ToLower(body), "escaped_local_review: true") {
			return
		}
		rc, slug := classify(body)
		sourceKind, sourceID := "inline", stringValue(m["id"])
		if p, ok := m["path"].(string); ok && p != "" {
			obs := makeObservation(pr, sourceKind, sourceID, rc, slug, []string{p})
			observations = append(observations, obs)
		} else if trustedDisposition {
			sourceKind = "review_body"
			observations = append(observations, makeObservation(pr, sourceKind, sourceID, rc, slug, nil))
		}
	})
	return observations
}

func hasTrustedDisposition(v any) bool {
	trusted := false
	walk(v, func(m map[string]any) {
		body, _ := m["body"].(string)
		if !strings.Contains(body, "Copilot-Review-Body-Disposition:") {
			return
		}
		association, _ := m["authorAssociation"].(string)
		permission, _ := m["permission"].(string)
		if gates.TrustedDispositionAssociations[strings.ToUpper(strings.TrimSpace(association))] &&
			gates.TrustedDispositionPermissions[strings.ToLower(strings.TrimSpace(permission))] {
			trusted = true
		}
	})
	return trusted
}

func makeObservation(pr int, kind, sourceID, rc, slug string, globs []string) EscapeObservation {
	sum := sha256.Sum256([]byte(fmt.Sprintf("%d\n%s\n%s\n%s\n%s", pr, kind, sourceID, rc, slug)))
	return EscapeObservation{ID: hex.EncodeToString(sum[:]), PRNumber: pr, SourceKind: kind, SourceID: sourceID, RCClass: rc, RuleSlug: slug, Occurrences: 1, PathGlobs: globs}
}

func classify(body string) (string, string) {
	low := strings.ToLower(body)
	for i := 1; i <= 12; i++ {
		class := fmt.Sprintf("RC-%d", i)
		if strings.Contains(strings.ToUpper(body), class) {
			switch {
			case strings.Contains(low, "authority") || strings.Contains(low, "p-014") || strings.Contains(low, "p014"):
				return class, "p014-authority-leak"
			case strings.Contains(low, "role") || strings.Contains(low, "boundary"):
				return class, "role-boundary-drift"
			}
		}
	}
	return "RC-01", "role-boundary-drift"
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
