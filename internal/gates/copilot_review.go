package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"time"
)

// Severity levels for Copilot review findings.
const (
	SeverityCritical   = "critical"
	SeverityHigh       = "high"
	SeverityMedium     = "medium"
	SeverityLow        = "low"
	SeveritySuggestion = "suggestion"
	SeverityNit        = "nit"
)

var (
	// CopilotBotLoginPrefixes identifies GitHub Copilot review bot accounts.
	CopilotBotLoginPrefixes = []string{
		"copilot-pull-request-reviewer",
		"github-copilot",
	}
	// SeverityOrdered orders severities from highest to lowest.
	SeverityOrdered = []string{
		SeverityCritical,
		SeverityHigh,
		SeverityMedium,
		SeverityLow,
		SeveritySuggestion,
		SeverityNit,
	}
	// BlockingSeverities is the set of severities that block merge when unresolved.
	BlockingSeverities = map[string]bool{
		SeverityCritical: true,
		SeverityHigh:     true,
		SeverityMedium:   true,
	}
	explicitSeverityMarkerRe = regexp.MustCompile(`(?i)(?:\[\s*(?:severity\s*:\s*)?(critical|high|medium|low|suggestion|nit|nitpick)\s*\]|\*\*\s*(?:severity\s*:\s*)?(critical|high|medium|low|suggestion|nit|nitpick)\s*\*\*|(?:^|\s)severity\s*:\s*(critical|high|medium|low|suggestion|nit|nitpick)\b)`)
	highSeverityKeywordsRe   = regexp.MustCompile(`(?i)\b(security|vulnerability|injection|traversal|crash|data\s+loss|race\s+condition|deadlock|auth\s+bypass|memory\s+leak|unhandled\s+exception)\b`)
	lowSeverityKeywordsRe    = regexp.MustCompile(`(?i)\b(nit|nitpick|minor|typo|style|formatting|cosmetic|consider\s+renaming|optional)\b`)
	suggestionFenceRe        = regexp.MustCompile("(?i)```suggestion\\b")
	structuredBodyFindingRe  = regexp.MustCompile(`(?im)^\s*(?:[-*]\s+|\d+\.\s+|#{2,4}\s+)?(?:\[\s*(critical|high|medium|low|suggestion|nit|nitpick)\s*\]|\*\*\s*(critical|high|medium|low|suggestion|nit|nitpick)\s*\*\*)\s*(?::|-|—)?\s*(.+)$`)
)

// CopilotFinding is a single classified finding from a Copilot PR review.
type CopilotFinding struct {
	CommentID  string `json:"comment_id"`
	Author     string `json:"author"`
	Path       string `json:"path"`
	Line       int    `json:"line"`
	Body       string `json:"body"`
	Severity   string `json:"severity"`
	IsResolved bool   `json:"is_resolved"`
	IsBlocking bool   `json:"is_blocking"`
	ThreadID   string `json:"thread_id"`
	Source     string `json:"source"`
}

// ReviewCheckResult is the result of evaluating Copilot automated review status on a PR.
type ReviewCheckResult struct {
	PRNumber             int              `json:"pr_number"`
	CopilotReviewPresent bool             `json:"copilot_review_present"`
	ReviewState          string           `json:"review_state"`
	TotalFindings        int              `json:"total_findings"`
	UnresolvedBlocking   int              `json:"unresolved_blocking"`
	UnresolvedAdvisory   int              `json:"unresolved_advisory"`
	ResolvedCount        int              `json:"resolved_count"`
	Passed               bool             `json:"passed"`
	Summary              string           `json:"summary"`
	Findings             []CopilotFinding `json:"findings"`
	SeverityCounts       map[string]int   `json:"severity_counts"`
}

func isCopilotAuthor(login string) bool {
	norm := strings.ToLower(strings.TrimSpace(login))
	for _, p := range CopilotBotLoginPrefixes {
		if strings.HasPrefix(norm, p) {
			return true
		}
	}
	return false
}

// InferSeverityFromText infers a canonical severity level from a review comment body.
func InferSeverityFromText(body string) string {
	if m := explicitSeverityMarkerRe.FindStringSubmatch(body); m != nil {
		raw := strings.ToLower(firstNonEmpty(m[1], m[2], m[3]))
		if raw == "nitpick" {
			return SeverityNit
		}
		return raw
	}
	if highSeverityKeywordsRe.MatchString(body) {
		return SeverityHigh
	}
	if lowSeverityKeywordsRe.MatchString(body) {
		return SeverityLow
	}
	if suggestionFenceRe.MatchString(body) {
		return SeveritySuggestion
	}
	return SeverityMedium
}

func firstNonEmpty(vals ...string) string {
	for _, v := range vals {
		if v != "" {
			return v
		}
	}
	return ""
}

// ClassifyFinding classifies a single review comment dictionary into a CopilotFinding.
func ClassifyFinding(comment map[string]any, source, threadID string) CopilotFinding {
	body := strings.TrimSpace(fmt.Sprintf("%v", comment["body"]))
	if comment["body"] == nil {
		body = ""
	}
	isResolved, _ := comment["is_resolved"].(bool)
	if !isResolved {
		if r, ok := comment["resolved"].(bool); ok {
			isResolved = r
		}
	}
	var severity string
	if rawSev, ok := comment["severity"].(string); ok && strings.TrimSpace(rawSev) != "" {
		cand := strings.ToLower(strings.TrimSpace(rawSev))
		if cand == "nitpick" {
			cand = SeverityNit
		}
		for _, s := range SeverityOrdered {
			if cand == s {
				severity = cand
				break
			}
		}
	}
	if severity == "" {
		severity = InferSeverityFromText(body)
	}
	isBlocking := BlockingSeverities[severity] && !isResolved
	lineVal := 0
	if rawLine := comment["line"]; rawLine != nil {
		lineVal = toInt(rawLine)
	} else if rawOrig := comment["original_line"]; rawOrig != nil {
		lineVal = toInt(rawOrig)
	}
	tid := threadID
	if tid == "" {
		if s, ok := comment["thread_id"].(string); ok {
			tid = s
		}
	}
	src := source
	if src == "" {
		src = "inline_thread"
	}
	if s, ok := comment["source"].(string); ok && s != "" {
		src = s
	}
	cid := ""
	if comment["id"] != nil {
		cid = fmt.Sprintf("%v", comment["id"])
	}
	author := extractAuthorLogin(comment)
	pathStr, _ := comment["path"].(string)

	return CopilotFinding{
		CommentID:  cid,
		Author:     author,
		Path:       pathStr,
		Line:       lineVal,
		Body:       body,
		Severity:   severity,
		IsResolved: isResolved,
		IsBlocking: isBlocking,
		ThreadID:   tid,
		Source:     src,
	}
}

func toInt(v any) int {
	switch val := v.(type) {
	case int:
		return val
	case float64:
		return int(val)
	case string:
		n, _ := strconv.Atoi(val)
		return n
	}
	return 0
}

func extractAuthorLogin(item map[string]any) string {
	if u, ok := item["user"].(map[string]any); ok {
		if l, ok := u["login"].(string); ok {
			return l
		}
	}
	if a, ok := item["author"].(map[string]any); ok {
		if l, ok := a["login"].(string); ok {
			return l
		}
	}
	if aStr, ok := item["author"].(string); ok {
		return aStr
	}
	return ""
}

// ParseStructuredBodyFindings extracts structured severity-tagged findings from a top-level review summary body.
func ParseStructuredBodyFindings(reviewID, author, body string) []CopilotFinding {
	if strings.TrimSpace(body) == "" {
		return nil
	}
	var findings []CopilotFinding
	matches := structuredBodyFindingRe.FindAllStringSubmatch(body, -1)
	for idx, m := range matches {
		rawSev := strings.ToLower(firstNonEmpty(m[1], m[2]))
		if rawSev == "nitpick" {
			rawSev = SeverityNit
		}
		summaryText := strings.TrimSpace(m[3])
		isBlocking := BlockingSeverities[rawSev]
		findings = append(findings, CopilotFinding{
			CommentID:  fmt.Sprintf("%s:body:%d", reviewID, idx+1),
			Author:     author,
			Path:       "",
			Line:       0,
			Body:       summaryText,
			Severity:   rawSev,
			IsResolved: false,
			IsBlocking: isBlocking,
			ThreadID:   "",
			Source:     "review_body",
		})
	}
	return findings
}

// EvaluateReviewPayload evaluates PR reviews and review comments from GitHub API JSON payloads.
func EvaluateReviewPayload(prNumber int, reviews, comments []map[string]any, requireCopilotReview bool) ReviewCheckResult {
	var copilotReviews []map[string]any
	for _, r := range reviews {
		if isCopilotAuthor(extractAuthorLogin(r)) {
			copilotReviews = append(copilotReviews, r)
		}
	}
	copilotPresent := len(copilotReviews) > 0
	latestState := "NONE"
	if copilotPresent {
		last := copilotReviews[len(copilotReviews)-1]
		if st, ok := last["state"].(string); ok && st != "" {
			latestState = st
		} else {
			latestState = "COMMENTED"
		}
	}

	var findings []CopilotFinding
	for _, c := range comments {
		if isCopilotAuthor(extractAuthorLogin(c)) {
			findings = append(findings, ClassifyFinding(c, "inline_thread", ""))
		}
	}
	inlineBodySnippets := make(map[string]bool, len(findings))
	for _, f := range findings {
		if f.Body != "" {
			inlineBodySnippets[f.Body] = true
		}
	}
	for _, r := range copilotReviews {
		rAuthor := extractAuthorLogin(r)
		rBody, _ := r["body"].(string)
		rID := "review"
		if r["id"] != nil {
			rID = fmt.Sprintf("%v", r["id"])
		}
		for _, bf := range ParseStructuredBodyFindings(rID, rAuthor, rBody) {
			if !inlineBodySnippets[bf.Body] {
				findings = append(findings, bf)
			}
		}
	}

	unresolvedBlocking := 0
	unresolvedAdvisory := 0
	resolvedCount := 0
	sevCounts := make(map[string]int, len(SeverityOrdered))
	for _, s := range SeverityOrdered {
		sevCounts[s] = 0
	}
	for _, f := range findings {
		if f.IsBlocking {
			unresolvedBlocking++
		} else if !f.IsResolved {
			unresolvedAdvisory++
		}
		if f.IsResolved {
			resolvedCount++
		}
		if !f.IsResolved {
			sevCounts[f.Severity]++
		}
	}

	var passed bool
	var summary string
	if requireCopilotReview && !copilotPresent {
		passed = false
		summary = fmt.Sprintf("PR #%d: No Copilot automated review detected yet.", prNumber)
	} else if unresolvedBlocking > 0 {
		passed = false
		summary = fmt.Sprintf(
			"PR #%d: %d unresolved blocking Copilot finding(s) must be addressed before merge (%d advisory, %d resolved).",
			prNumber, unresolvedBlocking, unresolvedAdvisory, resolvedCount,
		)
	} else {
		passed = true
		summary = fmt.Sprintf(
			"PR #%d: Copilot review gate PASSED (0 unresolved blocking findings, %d advisory, %d resolved).",
			prNumber, unresolvedAdvisory, resolvedCount,
		)
	}

	return ReviewCheckResult{
		PRNumber:             prNumber,
		CopilotReviewPresent: copilotPresent,
		ReviewState:          latestState,
		TotalFindings:        len(findings),
		UnresolvedBlocking:   unresolvedBlocking,
		UnresolvedAdvisory:   unresolvedAdvisory,
		ResolvedCount:        resolvedCount,
		Passed:               passed,
		Summary:              summary,
		Findings:             findings,
		SeverityCounts:       sevCounts,
	}
}

// BuildGraphQLReviewThreadsQuery returns the GraphQL query for fetching PR reviews and reviewThreads.
func BuildGraphQLReviewThreadsQuery() string {
	return `query($owner: String!, $name: String!, $prNumber: Int!) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $prNumber) {
      reviews(last: 50) {
        nodes {
          id
          state
          body
          author {
            login
          }
        }
      }
      reviewThreads(last: 100) {
        nodes {
          id
          isResolved
          isOutdated
          path
          line
          comments(first: 20) {
            nodes {
              id
              body
              path
              line
              author {
                login
              }
            }
          }
        }
      }
    }
  }
}`
}

// ParseGraphQLReviewThreadsResponse normalizes a GitHub GraphQL pullRequest response into (reviews, comments).
func ParseGraphQLReviewThreadsResponse(payload map[string]any) ([]map[string]any, []map[string]any) {
	data, _ := payload["data"].(map[string]any)
	repo, _ := data["repository"].(map[string]any)
	pr, _ := repo["pullRequest"].(map[string]any)
	reviewsBlock, _ := pr["reviews"].(map[string]any)
	reviewNodes, _ := reviewsBlock["nodes"].([]any)
	threadsBlock, _ := pr["reviewThreads"].(map[string]any)
	threadNodes, _ := threadsBlock["nodes"].([]any)

	var reviews []map[string]any
	for _, rawR := range reviewNodes {
		node, ok := rawR.(map[string]any)
		if !ok {
			continue
		}
		authorObj, _ := node["author"].(map[string]any)
		login, _ := authorObj["login"].(string)
		state, _ := node["state"].(string)
		if state == "" {
			state = "COMMENTED"
		}
		body, _ := node["body"].(string)
		reviews = append(reviews, map[string]any{
			"id":    fmt.Sprintf("%v", node["id"]),
			"state": state,
			"body":  body,
			"user":  map[string]any{"login": login},
		})
	}

	var comments []map[string]any
	for _, rawT := range threadNodes {
		thread, ok := rawT.(map[string]any)
		if !ok {
			continue
		}
		threadID := fmt.Sprintf("%v", thread["id"])
		isResolved, _ := thread["isResolved"].(bool)
		tPath, _ := thread["path"].(string)
		tLine := toInt(thread["line"])
		cBlock, _ := thread["comments"].(map[string]any)
		cNodes, _ := cBlock["nodes"].([]any)
		for _, rawC := range cNodes {
			cNode, ok := rawC.(map[string]any)
			if !ok {
				continue
			}
			cAuthor, _ := cNode["author"].(map[string]any)
			cLogin, _ := cAuthor["login"].(string)
			cPath, _ := cNode["path"].(string)
			if cPath == "" {
				cPath = tPath
			}
			cLine := toInt(cNode["line"])
			if cLine == 0 {
				cLine = tLine
			}
			cBody, _ := cNode["body"].(string)
			comments = append(comments, map[string]any{
				"id":          fmt.Sprintf("%v", cNode["id"]),
				"thread_id":   threadID,
				"path":        cPath,
				"line":        cLine,
				"body":        cBody,
				"is_resolved": isResolved,
				"source":      "inline_thread",
				"user":        map[string]any{"login": cLogin},
			})
		}
	}
	return reviews, comments
}

// RunGhSubprocessFunc is an injectable seam for gh CLI execution in copilot review checks.
var RunGhSubprocessFunc = func(args []string, cwd string, timeout time.Duration) (int, string, string, error) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), stdout.String(), stderr.String(), nil
		}
		return 127, "", err.Error(), err
	}
	return 0, stdout.String(), stderr.String(), nil
}

// RunGhGraphQLReviewCheck queries GitHub PR reviews and reviewThreads via `gh api graphql`.
func RunGhGraphQLReviewCheck(prNumber int, repo, workspace string, requireCopilotReview bool) (ReviewCheckResult, error) {
	var owner, name string
	if strings.Contains(repo, "/") {
		owner, name, _ = strings.Cut(repo, "/")
	} else {
		rc, out, _, err := RunGhSubprocessFunc([]string{"gh", "repo", "view", "--json", "owner,name"}, workspace, 30*time.Second)
		if err != nil || rc != 0 {
			return ReviewCheckResult{}, fmt.Errorf("unable to determine repository owner/name")
		}
		var meta map[string]any
		if json.Unmarshal([]byte(out), &meta) != nil {
			return ReviewCheckResult{}, fmt.Errorf("unable to parse repo metadata")
		}
		if o, ok := meta["owner"].(map[string]any); ok {
			owner, _ = o["login"].(string)
		}
		name, _ = meta["name"].(string)
	}
	if owner == "" || name == "" {
		return ReviewCheckResult{}, fmt.Errorf("empty owner or repository name")
	}
	query := BuildGraphQLReviewThreadsQuery()
	cmdArgs := []string{
		"gh", "api", "graphql",
		"-f", fmt.Sprintf("query=%s", query),
		"-F", fmt.Sprintf("owner=%s", owner),
		"-F", fmt.Sprintf("name=%s", name),
		"-F", fmt.Sprintf("prNumber=%d", prNumber),
	}
	rc, out, stderr, err := RunGhSubprocessFunc(cmdArgs, workspace, 60*time.Second)
	if err != nil || rc != 0 {
		return ReviewCheckResult{}, fmt.Errorf("gh api graphql failed: %s", strings.TrimSpace(stderr))
	}
	var payload map[string]any
	if err := json.Unmarshal([]byte(out), &payload); err != nil {
		return ReviewCheckResult{}, err
	}
	reviews, comments := ParseGraphQLReviewThreadsResponse(payload)
	return EvaluateReviewPayload(prNumber, reviews, comments, requireCopilotReview), nil
}

// RunGhReviewCheck queries GitHub PR reviews and comments via `gh` CLI (GraphQL first, REST fallback).
func RunGhReviewCheck(prNumber int, repo, workspace string, requireCopilotReview bool) ReviewCheckResult {
	if gqlRes, err := RunGhGraphQLReviewCheck(prNumber, repo, workspace, requireCopilotReview); err == nil {
		return gqlRes
	}
	repoSlug := repo
	if repoSlug == "" {
		repoSlug = "{owner}/{repo}"
	}
	reviewsEndpoint := fmt.Sprintf("repos/%s/pulls/%d/reviews", repoSlug, prNumber)
	commentsEndpoint := fmt.Sprintf("repos/%s/pulls/%d/comments", repoSlug, prNumber)

	rc1, out1, err1Str, err1 := RunGhSubprocessFunc([]string{"gh", "api", reviewsEndpoint}, workspace, 60*time.Second)
	rc2, out2, _, err2 := RunGhSubprocessFunc([]string{"gh", "api", commentsEndpoint}, workspace, 60*time.Second)
	if err1 != nil || err2 != nil {
		return ReviewCheckResult{
			PRNumber:       prNumber,
			ReviewState:    "ERROR",
			Passed:         false,
			Summary:        "Failed to invoke `gh api` (timeout or `gh` CLI not installed).",
			SeverityCounts: map[string]int{},
		}
	}
	if rc1 != 0 {
		return ReviewCheckResult{
			PRNumber:       prNumber,
			ReviewState:    "ERROR",
			Passed:         false,
			Summary:        fmt.Sprintf("Failed to fetch PR reviews via gh api: %s", strings.TrimSpace(err1Str)),
			SeverityCounts: map[string]int{},
		}
	}
	var reviews []map[string]any
	if json.Unmarshal([]byte(out1), &reviews) != nil {
		return ReviewCheckResult{
			PRNumber:       prNumber,
			ReviewState:    "ERROR",
			Passed:         false,
			Summary:        "Failed to parse JSON response from `gh api`.",
			SeverityCounts: map[string]int{},
		}
	}
	var comments []map[string]any
	if rc2 == 0 && strings.TrimSpace(out2) != "" {
		_ = json.Unmarshal([]byte(out2), &comments)
	}
	return EvaluateReviewPayload(prNumber, reviews, comments, requireCopilotReview)
}

// FormatReviewReport formats a ReviewCheckResult as Markdown.
func FormatReviewReport(result ReviewCheckResult) string {
	statusLabel := "FAIL"
	if result.Passed {
		statusLabel = "PASS"
	}
	lines := []string{
		fmt.Sprintf("# Copilot Automated Review Gate — PR #%d", result.PRNumber),
		"",
		fmt.Sprintf("- **Gate Status**: `%s`", statusLabel),
		fmt.Sprintf("- **Copilot Review Present**: `%v`", result.CopilotReviewPresent),
		fmt.Sprintf("- **Latest Review State**: `%s`", result.ReviewState),
		fmt.Sprintf("- **Findings**: %d total (%d unresolved blocking, %d unresolved advisory, %d resolved)", result.TotalFindings, result.UnresolvedBlocking, result.UnresolvedAdvisory, result.ResolvedCount),
		fmt.Sprintf("- **Summary**: %s", result.Summary),
	}
	if len(result.SeverityCounts) > 0 {
		var breakdown []string
		for _, sev := range SeverityOrdered {
			if c := result.SeverityCounts[sev]; c > 0 {
				breakdown = append(breakdown, fmt.Sprintf("%s=%d", sev, c))
			}
		}
		if len(breakdown) > 0 {
			lines = append(lines, fmt.Sprintf("- **Unresolved by Severity**: %s", strings.Join(breakdown, ", ")))
		}
	}
	if len(result.Findings) > 0 {
		lines = append(lines,
			"",
			"| ID | Source | File | Line | Severity | Resolved | Blocking | Excerpt |",
			"|----|--------|------|------|----------|----------|----------|---------|",
		)
		for _, f := range result.Findings {
			excerpt := strings.ReplaceAll(strings.TrimSpace(f.Body), "\n", " ")
			if len(excerpt) > 80 {
				excerpt = excerpt[:80]
			}
			p := f.Path
			if p == "" {
				p = "(summary)"
			}
			resStr := "no"
			if f.IsResolved {
				resStr = "yes"
			}
			blkStr := "no"
			if f.IsBlocking {
				blkStr = "yes"
			}
			lines = append(lines, fmt.Sprintf(
				"| `%s` | `%s` | `%s` | %d | `%s` | %s | %s | %s |",
				f.CommentID, f.Source, p, f.Line, f.Severity, resStr, blkStr, excerpt,
			))
		}
	}
	return strings.Join(lines, "\n") + "\n"
}

// FormatReviewReportJSON formats a ReviewCheckResult as JSON.
func FormatReviewReportJSON(result ReviewCheckResult) string {
	status := "FAIL"
	if result.Passed {
		status = "PASS"
	}
	findings := make([]map[string]any, len(result.Findings))
	for i, f := range result.Findings {
		findings[i] = map[string]any{
			"comment_id":  f.CommentID,
			"author":      f.Author,
			"path":        f.Path,
			"line":        f.Line,
			"severity":    f.Severity,
			"is_resolved": f.IsResolved,
			"is_blocking": f.IsBlocking,
			"thread_id":   f.ThreadID,
			"source":      f.Source,
			"body":        f.Body,
		}
	}
	sc := result.SeverityCounts
	if sc == nil {
		sc = map[string]int{}
	}
	payload := map[string]any{
		"status":                 status,
		"pr_number":              result.PRNumber,
		"copilot_review_present": result.CopilotReviewPresent,
		"review_state":           result.ReviewState,
		"total_findings":         result.TotalFindings,
		"unresolved_blocking":    result.UnresolvedBlocking,
		"unresolved_advisory":    result.UnresolvedAdvisory,
		"resolved_count":         result.ResolvedCount,
		"severity_counts":        sc,
		"summary":                result.Summary,
		"findings":               findings,
	}
	b, _ := json.MarshalIndent(payload, "", "  ")
	return string(b) + "\n"
}
