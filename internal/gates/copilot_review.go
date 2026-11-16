package gates

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode"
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

// maxReviewPages bounds pagination loops so a misbehaving API cannot spin forever.
const maxReviewPages = 1000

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
	TrustedDispositionAssociations = map[string]bool{"OWNER": true, "MEMBER": true, "COLLABORATOR": true}
	TrustedDispositionPermissions  = map[string]bool{"admin": true, "maintain": true, "write": true}
	explicitSeverityMarkerRe       = regexp.MustCompile(`(?i)(?:\[\s*(?:severity\s*:\s*)?(critical|high|medium|low|suggestion|nit|nitpick)\s*\]|\*\*\s*(?:severity\s*:\s*)?(critical|high|medium|low|suggestion|nit|nitpick)\s*\*\*|(?:^|\s)severity\s*:\s*(critical|high|medium|low|suggestion|nit|nitpick)\b)`)
	highSeverityKeywordsRe         = regexp.MustCompile(`(?i)\b(security|vulnerability|injection|traversal|crash|data\s+loss|race\s+condition|deadlock|auth\s+bypass|memory\s+leak|unhandled\s+exception)\b`)
	lowSeverityKeywordsRe          = regexp.MustCompile(`(?i)\b(nit|nitpick|minor|typo|style|formatting|cosmetic|consider\s+renaming|optional)\b`)
	suggestionFenceRe              = regexp.MustCompile("(?i)```suggestion\\b")
	structuredBodyFindingRe        = regexp.MustCompile(`(?im)^\s*(?:[-*]\s+|\d+\.\s+|#{2,4}\s+)?(?:\[\s*(critical|high|medium|low|suggestion|nit|nitpick)\s*\]|\*\*\s*(critical|high|medium|low|suggestion|nit|nitpick)\s*\*\*)\s*(?::|-|—)?\s*(.+)$`)

	detailsOpenRe       = regexp.MustCompile(`(?i)<details\b[^>]*>`)
	detailsCloseRe      = regexp.MustCompile(`(?i)</details\s*>`)
	summaryOpenRe       = regexp.MustCompile(`(?i)<summary\b[^>]*>`)
	summaryCloseRe      = regexp.MustCompile(`(?i)</summary\s*>`)
	previouslyMissedRe  = regexp.MustCompile(`(?is)<summary[^>]*>(?:\s*<[a-z][^>]*>)*([^<]*previously\s+missed[^<]*)(?:</[a-z]+>\s*)*</summary>`)
	sectionHeadingRe    = regexp.MustCompile(`(?im)^[ ]{0,3}#{1,6}[ \t]*(?:suppressed\s+comments|previously\s+missed)\b.*$`)
	anyHeadingRe        = regexp.MustCompile(`(?m)^[ ]{0,3}#{1,6}[ \t]`)
	htmlTagRe           = regexp.MustCompile(`<[^>]+>`)
	bulletLineRe        = regexp.MustCompile(`^[ ]{0,3}[-*]\s+`)
	sectionCountRe      = regexp.MustCompile(`\((\d+)\)|^\s*(\d+)\s`)
	dispositionMarkerRe = regexp.MustCompile(`(?i)copilot-review-body-disposition\s*:\s*([^\r\n]*)`)
	openFindingsRe      = regexp.MustCompile(`(?i)\b(\d+)\s+open\s+findings?\b`)
	discussionAnchorRe  = regexp.MustCompile(`(?i)#discussion_r(\d+)\b`)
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
	HeadRefOID           string           `json:"head_ref_oid"`
	StateFingerprint     string           `json:"state_fingerprint,omitempty"`
	CopilotReviewPending bool             `json:"copilot_review_pending"`
	CurrentHeadReviewed  bool             `json:"current_head_reviewed"`
	TotalFindings        int              `json:"total_findings"`
	UnresolvedBlocking   int              `json:"unresolved_blocking"`
	UnresolvedAdvisory   int              `json:"unresolved_advisory"`
	ResolvedCount        int              `json:"resolved_count"`
	Passed               bool             `json:"passed"`
	Summary              string           `json:"summary"`
	Findings             []CopilotFinding `json:"findings"`
	SeverityCounts       map[string]int   `json:"severity_counts"`
}

// ComputeSameHeadStateFingerprint computes a deterministic SHA-256 fingerprint
// over the PR head, copilotRequested state, Copilot reviews, inline thread
// comments, and PR conversation/issue comments.
func ComputeSameHeadStateFingerprint(head string, copilotRequested bool, reviews, comments []map[string]any, issueComments ...[]map[string]any) string {
	type fpReview struct {
		ID          string `json:"id"`
		DatabaseID  string `json:"database_id"`
		State       string `json:"state"`
		CommitOID   string `json:"commit_oid"`
		SubmittedAt string `json:"submitted_at"`
		Body        string `json:"body"`
	}
	type fpComment struct {
		ID         string `json:"id"`
		DatabaseID string `json:"database_id"`
		ThreadID   string `json:"thread_id"`
		IsResolved bool   `json:"is_resolved"`
		Body       string `json:"body"`
	}
	type fpIssueComment struct {
		ID                string `json:"id"`
		DatabaseID        string `json:"database_id"`
		AuthorAssociation string `json:"author_association"`
		AuthorLogin       string `json:"author_login"`
		AuthorType        string `json:"author_type"`
		Body              string `json:"body"`
	}
	strField := func(m map[string]any, keys ...string) string {
		for _, k := range keys {
			if s, ok := m[k].(string); ok && s != "" {
				return s
			}
		}
		return ""
	}

	var revs []fpReview
	for _, r := range reviews {
		if !isCopilotAuthor(extractAuthorLogin(r)) {
			continue
		}
		revs = append(revs, fpReview{
			ID:          idString(r["id"]),
			DatabaseID:  firstNonEmpty(idString(r["database_id"]), idString(r["databaseId"])),
			State:       strField(r, "state"),
			CommitOID:   firstNonEmpty(idString(r["commit_oid"]), idString(r["commit_id"])),
			SubmittedAt: strField(r, "submitted_at", "submittedAt"),
			Body:        strField(r, "body"),
		})
	}
	sort.Slice(revs, func(i, j int) bool {
		if revs[i].DatabaseID != revs[j].DatabaseID {
			return revs[i].DatabaseID < revs[j].DatabaseID
		}
		if revs[i].ID != revs[j].ID {
			return revs[i].ID < revs[j].ID
		}
		if revs[i].CommitOID != revs[j].CommitOID {
			return revs[i].CommitOID < revs[j].CommitOID
		}
		if revs[i].State != revs[j].State {
			return revs[i].State < revs[j].State
		}
		if revs[i].SubmittedAt != revs[j].SubmittedAt {
			return revs[i].SubmittedAt < revs[j].SubmittedAt
		}
		return revs[i].Body < revs[j].Body
	})

	var cmts []fpComment
	for _, c := range comments {
		if !isCopilotAuthor(extractAuthorLogin(c)) {
			continue
		}
		resolved, _ := c["is_resolved"].(bool)
		cmts = append(cmts, fpComment{
			ID:         idString(c["id"]),
			DatabaseID: firstNonEmpty(idString(c["database_id"]), idString(c["databaseId"])),
			ThreadID:   idString(c["thread_id"]),
			IsResolved: resolved,
			Body:       strField(c, "body"),
		})
	}
	sort.Slice(cmts, func(i, j int) bool {
		if cmts[i].ThreadID != cmts[j].ThreadID {
			return cmts[i].ThreadID < cmts[j].ThreadID
		}
		if cmts[i].DatabaseID != cmts[j].DatabaseID {
			return cmts[i].DatabaseID < cmts[j].DatabaseID
		}
		if cmts[i].ID != cmts[j].ID {
			return cmts[i].ID < cmts[j].ID
		}
		if cmts[i].IsResolved != cmts[j].IsResolved {
			return !cmts[i].IsResolved && cmts[j].IsResolved
		}
		return cmts[i].Body < cmts[j].Body
	})

	var ics []fpIssueComment
	for _, slice := range issueComments {
		for _, ic := range slice {
			authorType := firstNonEmpty(
				strField(ic, "author_type"),
				strField(asMap(ic["author"]), "__typename", "type"),
				strField(asMap(ic["user"]), "type", "__typename"),
			)
			ics = append(ics, fpIssueComment{
				ID:                idString(ic["id"]),
				DatabaseID:        firstNonEmpty(idString(ic["database_id"]), idString(ic["databaseId"])),
				AuthorAssociation: strField(ic, "author_association", "authorAssociation"),
				AuthorLogin:       extractAuthorLogin(ic),
				AuthorType:        authorType,
				Body:              strField(ic, "body"),
			})
		}
	}
	sort.Slice(ics, func(i, j int) bool {
		if ics[i].DatabaseID != ics[j].DatabaseID {
			return ics[i].DatabaseID < ics[j].DatabaseID
		}
		if ics[i].ID != ics[j].ID {
			return ics[i].ID < ics[j].ID
		}
		if ics[i].AuthorLogin != ics[j].AuthorLogin {
			return ics[i].AuthorLogin < ics[j].AuthorLogin
		}
		if ics[i].AuthorAssociation != ics[j].AuthorAssociation {
			return ics[i].AuthorAssociation < ics[j].AuthorAssociation
		}
		if ics[i].AuthorType != ics[j].AuthorType {
			return ics[i].AuthorType < ics[j].AuthorType
		}
		return ics[i].Body < ics[j].Body
	})

	payload := struct {
		Head             string           `json:"head"`
		CopilotRequested bool             `json:"copilot_requested"`
		Reviews          []fpReview       `json:"reviews"`
		Comments         []fpComment      `json:"comments"`
		IssueComments    []fpIssueComment `json:"issue_comments"`
	}{
		Head:             strings.TrimSpace(head),
		CopilotRequested: copilotRequested,
		Reviews:          revs,
		Comments:         cmts,
		IssueComments:    ics,
	}
	raw, _ := json.Marshal(payload)
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:])
}

func isLaterCopilotReview(cand map[string]any, candIdx int, best map[string]any, bestIdx int) bool {
	parseTS := func(m map[string]any) (time.Time, bool) {
		for _, k := range []string{"submitted_at", "submittedAt"} {
			if s, _ := m[k].(string); s != "" {
				if t, err := time.Parse(time.RFC3339Nano, s); err == nil {
					return t, true
				}
			}
		}
		return time.Time{}, false
	}
	if tCand, okC := parseTS(cand); okC {
		if tBest, okB := parseTS(best); okB && !tCand.Equal(tBest) {
			return tCand.After(tBest)
		}
	}
	parseDBID := func(m map[string]any) (int64, bool) {
		for _, k := range []string{"database_id", "databaseId"} {
			if s := idString(m[k]); s != "" {
				if v, err := strconv.ParseInt(s, 10, 64); err == nil {
					return v, true
				}
			}
		}
		return 0, false
	}
	if dbCand, okC := parseDBID(cand); okC {
		if dbBest, okB := parseDBID(best); okB && dbCand != dbBest {
			return dbCand > dbBest
		}
	}
	return candIdx > bestIdx
}

// VerifySameHeadReviewStateFreshness evaluates same-HEAD Copilot review freshness,
// blocking when the chronologically latest (or highest databaseId) Copilot review
// on head is PENDING or DISMISSED regardless of earlier completed reviews.
func VerifySameHeadReviewStateFreshness(head string, copilotRequested bool, reviews, comments []map[string]any, issueComments ...[]map[string]any) (currentHeadReviewed, pendingOnSameHead bool, stateFingerprint string) {
	stateFingerprint = ComputeSameHeadStateFingerprint(head, copilotRequested, reviews, comments, issueComments...)
	trimmedHead := strings.TrimSpace(head)
	if trimmedHead == "" {
		return false, copilotRequested, stateFingerprint
	}
	var latest map[string]any
	latestIdx := -1
	for i, r := range reviews {
		if !isCopilotAuthor(extractAuthorLogin(r)) {
			continue
		}
		commit := firstNonEmpty(idString(r["commit_oid"]), idString(r["commit_id"]))
		if commit == "" || !strings.EqualFold(commit, trimmedHead) {
			continue
		}
		if latest == nil || isLaterCopilotReview(r, i, latest, latestIdx) {
			latest = r
			latestIdx = i
		}
	}
	if latest == nil {
		return false, copilotRequested, stateFingerprint
	}
	state, _ := latest["state"].(string)
	if strings.EqualFold(state, "PENDING") || strings.EqualFold(state, "DISMISSED") || copilotRequested {
		return false, true, stateFingerprint
	}
	if reviewCompleted(state) {
		return true, false, stateFingerprint
	}
	return false, copilotRequested, stateFingerprint
}

// ReviewMeta carries PR-level freshness and engagement metadata required by every check path.
type ReviewMeta struct {
	HeadRefOID                   string
	CopilotRequested             bool
	IssueComments                []map[string]any
	AuthorPermissions            map[string]string
	PermissionVerificationFailed bool
	PermissionVerificationError  string
}

func trustedDispositionsWithMeta(meta ReviewMeta) (map[string]bool, map[string]bool) {
	trusted, unverified := map[string]bool{}, map[string]bool{}
	for _, ic := range meta.IssueComments {
		if !isUserTypedCommentAuthor(ic) || !trustedDispositionAssociation(ic) {
			continue
		}
		perm, verified := resolveCommentAuthorPermission(ic, meta)
		for _, id := range dispositionIDs(ic) {
			if !verified {
				unverified[id] = true
			} else if TrustedDispositionPermissions[perm] {
				trusted[id] = true
			}
		}
	}
	return trusted, unverified
}

func ParseStructuredBodyFindingsWithAnchors(reviewID, author, body string, validCopilotCommentDBIDs map[string]bool) []CopilotFinding {
	return parseStructuredBodyFindingsWithAnchors(reviewID, author, body, validCopilotCommentDBIDs, map[string]bool{})
}

func parseStructuredBodyFindingsWithAnchors(reviewID, author, body string, validCopilotCommentDBIDs, usedAnchors map[string]bool) []CopilotFinding {
	var findings []CopilotFinding
	var ranges []textRange
	for _, m := range openFindingsRe.FindAllStringSubmatchIndex(body, -1) {
		if inAnyRange(m[0], ranges) {
			continue
		}
		count, _ := strconv.Atoi(body[m[2]:m[3]])
		start, end := m[0], len(body)
		rest := body[m[1]:]
		opens := summaryOpenRe.FindAllStringIndex(body[:m[0]], -1)
		closes := summaryCloseRe.FindAllStringIndex(body[:m[0]], -1)
		inSummary := len(opens) > 0 && (len(closes) == 0 || opens[len(opens)-1][0] > closes[len(closes)-1][0])
		if close := summaryCloseRe.FindStringIndex(rest); inSummary && close != nil {
			contentStart := m[1] + close[1]
			content := balancedContent(body[contentStart:])
			end = contentStart + len(content)
		} else {
			if h := anyHeadingRe.FindStringIndex(rest); h != nil {
				end = m[1] + h[0]
			}
			if missed := previouslyMissedRe.FindStringIndex(body[m[1]:end]); missed != nil {
				missedStart := m[1] + missed[0]
				details := detailsOpenRe.FindAllStringIndex(body[m[1]:missedStart], -1)
				if len(details) > 0 {
					last := details[len(details)-1]
					if strings.TrimSpace(body[m[1]+last[1]:missedStart]) == "" {
						end = m[1] + last[0]
					}
				}
			}
		}
		content := body[m[1]:end]
		ranges = append(ranges, textRange{start, end})
		items := nestedDetailsItems(content)
		if len(items) == 0 {
			items = bulletItems(content)
		}
		anchored := 0
		var unanchored []string
		for _, raw := range items {
			text := plainText(raw)
			if text == "" {
				continue
			}
			valid := false
			for _, a := range discussionAnchorRe.FindAllStringSubmatch(raw, -1) {
				if validCopilotCommentDBIDs[a[1]] && !usedAnchors[a[1]] {
					valid = true
					usedAnchors[a[1]] = true
					break
				}
			}
			if valid {
				anchored++
			} else {
				unanchored = append(unanchored, text)
			}
		}
		remaining := count - anchored
		if remaining < len(unanchored) {
			remaining = len(unanchored)
		}
		for len(unanchored) < remaining {
			unanchored = append(unanchored, "Unanchored open finding")
		}
		for _, text := range unanchored {
			findings = append(findings, CopilotFinding{
				Author: author, Body: text, Severity: InferSeverityFromText(text),
				IsBlocking: true, Source: "review_body",
			})
		}
	}
	var outside strings.Builder
	last := 0
	for _, r := range ranges {
		outside.WriteString(body[last:r.start])
		outside.WriteString("\n")
		last = r.end
	}
	outside.WriteString(body[last:])
	findings = append(findings, ParseStructuredBodyFindings(reviewID, author, outside.String())...)
	for i := range findings {
		findings[i].CommentID = fmt.Sprintf("%s:body:%d", reviewID, i+1)
	}
	return findings
}

func queryCollaboratorPermissions(ctx context.Context, owner, name, workspace string, issueComments, reviews []map[string]any) (map[string]string, error) {
	reviewIDs := map[string]bool{}
	for _, r := range reviews {
		body, _ := r["body"].(string)
		if !isCopilotAuthor(extractAuthorLogin(r)) ||
			len(ParseStructuredBodyFindingsWithAnchors(idString(r["id"]), extractAuthorLogin(r), body, nil)) == 0 {
			continue
		}
		for _, id := range []string{idString(r["id"]), idString(r["database_id"])} {
			if id != "" {
				reviewIDs[strings.ToLower(id)] = true
			}
		}
	}
	perms, seen := map[string]string{}, map[string]bool{}
	var lookupErrors []error
	for _, ic := range issueComments {
		if !isUserTypedCommentAuthor(ic) || !trustedDispositionAssociation(ic) {
			continue
		}
		matches := false
		for _, id := range dispositionIDs(ic) {
			matches = matches || reviewIDs[id]
		}
		login := extractAuthorLogin(ic)
		key := strings.ToLower(login)
		if !matches || seen[key] {
			continue
		}
		seen[key] = true
		rc, out, stderr, err := runGh(ctx, []string{"gh", "api", fmt.Sprintf("repos/%s/%s/collaborators/%s/permission", owner, name, login)}, workspace, 60*time.Second)
		if err != nil || rc != 0 {
			lookupErrors = append(lookupErrors, fmt.Errorf("permission lookup for %s failed: %s %v", login, strings.TrimSpace(stderr), err))
			continue
		}
		var response struct {
			Permission string `json:"permission"`
		}
		if err := decodeJSON(out, &response); err != nil {
			lookupErrors = append(lookupErrors, fmt.Errorf("invalid permission response for %s: %w", login, err))
			continue
		}
		perm := strings.ToLower(strings.TrimSpace(response.Permission))
		if !TrustedDispositionPermissions[perm] && perm != "read" && perm != "triage" && perm != "none" {
			lookupErrors = append(lookupErrors, fmt.Errorf("unrecognized permission for %s", login))
			continue
		}
		perms[key] = perm
	}
	return perms, errors.Join(lookupErrors...)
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

// isCopilotRequester also accepts the "Copilot" display login used by REST requested_reviewers.
func isCopilotRequester(login string) bool {
	return isCopilotAuthor(login) || strings.EqualFold(strings.TrimSpace(login), "copilot")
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

// idString renders JSON scalars (including json.Number and float64) as stable identifier strings.
func idString(v any) string {
	switch val := v.(type) {
	case nil:
		return ""
	case string:
		return val
	case json.Number:
		return val.String()
	case float64:
		return strconv.FormatFloat(val, 'f', -1, 64)
	case int:
		return strconv.Itoa(val)
	case int64:
		return strconv.FormatInt(val, 10)
	}
	return fmt.Sprintf("%v", v)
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
	// Under P-018 every unresolved Copilot inline thread blocks regardless of inferred severity.
	isBlocking := !isResolved
	if src != "inline_thread" {
		isBlocking = BlockingSeverities[severity] && !isResolved
	}
	cid := idString(comment["id"])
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
	case json.Number:
		n, _ := val.Int64()
		return int(n)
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

type textRange struct{ start, end int }

func inAnyRange(idx int, ranges []textRange) bool {
	for _, r := range ranges {
		if idx >= r.start && idx < r.end {
			return true
		}
	}
	return false
}

// balancedContent returns s up to the first </details> that closes an already-open outer <details>.
func balancedContent(s string) string {
	depth := 1
	pos := 0
	for pos < len(s) {
		open := detailsOpenRe.FindStringIndex(s[pos:])
		closeIdx := detailsCloseRe.FindStringIndex(s[pos:])
		if open == nil && closeIdx == nil {
			break
		}
		if open != nil && (closeIdx == nil || open[0] < closeIdx[0]) {
			depth++
			pos += open[1]
			continue
		}
		depth--
		if depth == 0 {
			return s[:pos+closeIdx[0]]
		}
		pos += closeIdx[1]
	}
	return s
}

// nestedDetailsItems returns each top-level <details>…</details> block in s.
func nestedDetailsItems(s string) []string {
	var items []string
	depth, start, pos := 0, -1, 0
	for pos < len(s) {
		open := detailsOpenRe.FindStringIndex(s[pos:])
		closeIdx := detailsCloseRe.FindStringIndex(s[pos:])
		if open == nil && closeIdx == nil {
			break
		}
		if open != nil && (closeIdx == nil || open[0] < closeIdx[0]) {
			if depth == 0 {
				start = pos + open[0]
			}
			depth++
			pos += open[1]
			continue
		}
		if depth > 0 {
			depth--
			if depth == 0 {
				items = append(items, s[start:pos+closeIdx[1]])
			}
		}
		pos += closeIdx[1]
	}
	return items
}

func bulletItems(content string) []string {
	var items, cur []string
	flush := func() {
		if len(cur) > 0 {
			items = append(items, strings.Join(cur, " "))
			cur = nil
		}
	}
	for _, line := range strings.Split(content, "\n") {
		switch {
		case bulletLineRe.MatchString(line):
			flush()
			cur = []string{bulletLineRe.ReplaceAllString(line, "")}
		case strings.TrimSpace(line) != "" && cur != nil:
			cur = append(cur, line)
		}
	}
	flush()
	return items
}

func plainText(s string) string {
	return strings.Join(strings.Fields(htmlTagRe.ReplaceAllString(s, " ")), " ")
}

// sectionItems splits a findings section into items: nested <details>, else bullets, else the whole text.
func sectionItems(content, label string) []string {
	if m := sectionCountRe.FindStringSubmatch(label); m != nil {
		if n, err := strconv.Atoi(firstNonEmpty(m[1], m[2])); err == nil && n == 0 {
			return nil
		}
	}
	var raw []string
	if nested := nestedDetailsItems(content); len(nested) > 0 {
		raw = nested
	} else if bullets := bulletItems(content); len(bullets) > 0 {
		raw = bullets
	} else {
		raw = []string{content}
	}
	var out []string
	for _, r := range raw {
		if t := plainText(r); t != "" {
			out = append(out, t)
		}
	}
	return out
}

// ParseStructuredBodyFindings extracts findings from a top-level review summary body: severity-tagged
// markdown bullets, HTML <details> "previously missed" items, and "### Suppressed comments" sections.
func ParseStructuredBodyFindings(reviewID, author, body string) []CopilotFinding {
	if strings.TrimSpace(body) == "" {
		return nil
	}
	type item struct {
		text     string
		severity string
	}
	var items []item
	var ranges []textRange

	for _, m := range previouslyMissedRe.FindAllStringSubmatchIndex(body, -1) {
		content := balancedContent(body[m[1]:])
		ranges = append(ranges, textRange{m[0], m[1] + len(content)})
		for _, t := range sectionItems(content, body[m[2]:m[3]]) {
			items = append(items, item{text: t})
		}
	}
	for _, m := range sectionHeadingRe.FindAllStringIndex(body, -1) {
		if inAnyRange(m[0], ranges) {
			continue
		}
		rest := body[m[1]:]
		end := len(rest)
		if h := anyHeadingRe.FindStringIndex(rest); h != nil {
			end = h[0]
		}
		content := balancedContent(rest[:end])
		ranges = append(ranges, textRange{m[0], m[1] + end})
		for _, t := range sectionItems(content, body[m[0]:m[1]]) {
			items = append(items, item{text: t})
		}
	}
	for _, m := range structuredBodyFindingRe.FindAllStringSubmatchIndex(body, -1) {
		if inAnyRange(m[0], ranges) {
			continue
		}
		sev := ""
		if m[2] >= 0 {
			sev = strings.ToLower(body[m[2]:m[3]])
		} else {
			sev = strings.ToLower(body[m[4]:m[5]])
		}
		if sev == "nitpick" {
			sev = SeverityNit
		}
		items = append(items, item{text: strings.TrimSpace(body[m[6]:m[7]]), severity: sev})
	}

	var findings []CopilotFinding
	seen := map[string]bool{}
	for _, it := range items {
		if seen[it.text] {
			continue
		}
		seen[it.text] = true
		sev := it.severity
		if sev == "" {
			sev = InferSeverityFromText(it.text)
		}
		findings = append(findings, CopilotFinding{
			CommentID:  fmt.Sprintf("%s:body:%d", reviewID, len(findings)+1),
			Author:     author,
			Body:       it.text,
			Severity:   sev,
			IsResolved: false,
			IsBlocking: true,
			Source:     "review_body",
		})
	}
	return findings
}

func trustedDispositionAssociation(ic map[string]any) bool {
	assoc, _ := ic["author_association"].(string)
	if assoc == "" {
		assoc, _ = ic["authorAssociation"].(string)
	}
	return TrustedDispositionAssociations[strings.ToUpper(strings.TrimSpace(assoc))]
}

func isUserTypedCommentAuthor(ic map[string]any) bool {
	login := strings.TrimSpace(extractAuthorLogin(ic))
	if login == "" || isCopilotRequester(login) || strings.HasSuffix(strings.ToLower(login), "[bot]") {
		return false
	}
	types := []any{ic["author_type"], asMap(ic["author"])["__typename"], asMap(ic["author"])["type"], asMap(ic["user"])["type"], asMap(ic["user"])["__typename"]}
	found := false
	for _, v := range types {
		if v == nil {
			continue
		}
		t, ok := v.(string)
		if !ok || t != "User" {
			return false
		}
		found = true
	}
	return found
}

func resolveCommentAuthorPermission(ic map[string]any, meta ReviewMeta) (string, bool) {
	for _, key := range []string{"author_permission", "permission"} {
		if v, ok := ic[key]; ok {
			p, ok := v.(string)
			p = strings.ToLower(strings.TrimSpace(p))
			return p, ok && p != ""
		}
	}
	login := extractAuthorLogin(ic)
	for name, p := range meta.AuthorPermissions {
		if strings.EqualFold(name, login) {
			p = strings.ToLower(strings.TrimSpace(p))
			return p, p != ""
		}
	}
	return "", false
}

func dispositionIDs(ic map[string]any) []string {
	var ids []string
	body, _ := ic["body"].(string)
	for _, m := range dispositionMarkerRe.FindAllStringSubmatch(body, -1) {
		for _, tok := range strings.FieldsFunc(m[1], func(r rune) bool { return r == ',' || unicode.IsSpace(r) }) {
			tok = strings.Trim(tok, "`*.;:()[]\"'")
			if tok != "" {
				ids = append(ids, strings.ToLower(tok))
			}
		}
	}
	return ids
}

func reviewCompleted(state string) bool {
	switch strings.ToUpper(state) {
	case "COMMENTED", "CHANGES_REQUESTED", "APPROVED":
		return true
	}
	return false
}

func verifyFailed(prNumber int, head, summary string) ReviewCheckResult {
	return ReviewCheckResult{
		PRNumber:       prNumber,
		ReviewState:    "VERIFY_FAILED",
		HeadRefOID:     head,
		Passed:         false,
		Summary:        summary,
		SeverityCounts: map[string]int{},
	}
}

// EvaluateReviewPayload evaluates PR reviews and review comments from GitHub API JSON payloads.
// It fails closed (VERIFY_FAILED) when the PR head SHA is unknown.
func EvaluateReviewPayload(prNumber int, reviews, comments []map[string]any, requireCopilotReview bool, meta ReviewMeta) ReviewCheckResult {
	head := strings.TrimSpace(meta.HeadRefOID)
	if head == "" {
		return verifyFailed(prNumber, "", fmt.Sprintf("PR #%d: head commit (headRefOid) is unavailable; cannot verify Copilot review freshness.", prNumber))
	}
	var copilotReviews []map[string]any
	for _, r := range reviews {
		if !isCopilotAuthor(extractAuthorLogin(r)) {
			continue
		}
		copilotReviews = append(copilotReviews, r)
	}
	currentHeadReviewed, pendingOnSameHead, stateFingerprint := VerifySameHeadReviewStateFreshness(head, meta.CopilotRequested, reviews, comments, meta.IssueComments)
	copilotPresent := len(copilotReviews) > 0
	latestState := "NONE"
	if copilotPresent {
		bestIdx := -1
		for i, r := range copilotReviews {
			commit := firstNonEmpty(idString(r["commit_oid"]), idString(r["commit_id"]))
			if commit == "" || !strings.EqualFold(commit, head) {
				continue
			}
			if bestIdx < 0 || isLaterCopilotReview(r, i, copilotReviews[bestIdx], bestIdx) {
				bestIdx = i
			}
		}
		if bestIdx < 0 {
			bestIdx = 0
			for i := 1; i < len(copilotReviews); i++ {
				if isLaterCopilotReview(copilotReviews[i], i, copilotReviews[bestIdx], bestIdx) {
					bestIdx = i
				}
			}
		}
		if st, ok := copilotReviews[bestIdx]["state"].(string); ok && st != "" {
			latestState = st
		} else {
			latestState = "COMMENTED"
		}
	}

	var findings []CopilotFinding
	inlineCount := 0
	validCommentIDs := map[string]bool{}
	for _, c := range comments {
		if isCopilotAuthor(extractAuthorLogin(c)) {
			findings = append(findings, ClassifyFinding(c, "inline_thread", ""))
			inlineCount++
			if id := idString(c["database_id"]); id != "" {
				validCommentIDs[id] = true
			}
		}
	}
	dispositioned, unverified := trustedDispositionsWithMeta(meta)
	bodyBlocking := 0
	usedAnchors := map[string]bool{}
	for _, r := range copilotReviews {
		rAuthor := extractAuthorLogin(r)
		rBody, _ := r["body"].(string)
		rID := idString(r["id"])
		if rID == "" {
			rID = "review"
		}
		disposed := false
		for _, cand := range []string{rID, idString(r["database_id"])} {
			if cand != "" && dispositioned[strings.ToLower(cand)] {
				disposed = true
			}
		}
		bodyFindings := parseStructuredBodyFindingsWithAnchors(rID, rAuthor, rBody, validCommentIDs, usedAnchors)
		if !disposed && len(bodyFindings) > 0 {
			for _, cand := range []string{rID, idString(r["database_id"])} {
				if cand != "" && unverified[strings.ToLower(cand)] {
					return verifyFailed(prNumber, head, fmt.Sprintf("PR #%d: cannot verify disposition marker author permission: %s", prNumber, meta.PermissionVerificationError))
				}
			}
		}
		for _, bf := range bodyFindings {
			if disposed {
				bf.IsResolved, bf.IsBlocking = true, false
			} else {
				bodyBlocking++
			}
			findings = append(findings, bf)
		}
	}

	unresolvedBlocking := 0
	unresolvedAdvisory := 0
	resolvedCount := 0
	inlineBlocking := 0
	sevCounts := make(map[string]int, len(SeverityOrdered))
	for _, s := range SeverityOrdered {
		sevCounts[s] = 0
	}
	for _, f := range findings {
		if f.IsBlocking {
			unresolvedBlocking++
			if f.Source != "review_body" {
				inlineBlocking++
			}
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

	engaged := requireCopilotReview || copilotPresent || meta.CopilotRequested || inlineCount > 0
	state := latestState
	var passed bool
	var summary string
	switch {
	case !engaged:
		state, passed = "NOT_APPLICABLE", true
		summary = fmt.Sprintf("PR #%d: Copilot review is not engaged (auto enforcement); gate not applicable.", prNumber)
	case pendingOnSameHead || !currentHeadReviewed:
		state = "WAITING_FOR_REVIEW"
		summary = fmt.Sprintf("PR #%d: waiting for a completed Copilot review of head %s (review requested: %v, pending on same head: %v).", prNumber, head, meta.CopilotRequested, pendingOnSameHead)
	case inlineBlocking > 0:
		state = "UNRESOLVED_THREADS"
		summary = fmt.Sprintf(
			"PR #%d: %d unresolved blocking Copilot finding(s) must be addressed before merge (%d advisory, %d resolved).",
			prNumber, unresolvedBlocking, unresolvedAdvisory, resolvedCount,
		)
	case bodyBlocking > 0:
		state = "UNDISPOSITIONED_BODY_FINDINGS"
		summary = fmt.Sprintf(
			"PR #%d: %d Copilot review-body finding(s) lack a trusted Copilot-Review-Body-Disposition marker.",
			prNumber, bodyBlocking,
		)
	default:
		passed = true
		summary = fmt.Sprintf(
			"PR #%d: Copilot review gate PASSED (0 unresolved blocking findings, %d advisory, %d resolved).",
			prNumber, unresolvedAdvisory, resolvedCount,
		)
	}

	return ReviewCheckResult{
		PRNumber:             prNumber,
		CopilotReviewPresent: copilotPresent,
		ReviewState:          state,
		HeadRefOID:           head,
		StateFingerprint:     stateFingerprint,
		CopilotReviewPending: pendingOnSameHead,
		CurrentHeadReviewed:  currentHeadReviewed,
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

// BuildGraphQLReviewThreadsQuery returns the cursor-paginated GraphQL query for PR review state.
func BuildGraphQLReviewThreadsQuery() string {
	return `query($owner: String!, $name: String!, $prNumber: Int!, $requestsCursor: String, $reviewsCursor: String, $threadsCursor: String, $commentsCursor: String) {
  repository(owner: $owner, name: $name) {
    pullRequest(number: $prNumber) {
      headRefOid
      reviewRequests(first: 100, after: $requestsCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          requestedReviewer {
            __typename
            ... on Bot { login }
            ... on User { login }
          }
        }
      }
      reviews(first: 100, after: $reviewsCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          databaseId
          state
          body
          submittedAt
          commit { oid }
          author { login }
        }
      }
      reviewThreads(first: 100, after: $threadsCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          isResolved
          isOutdated
          path
          line
          comments(first: 100) {
            pageInfo { hasNextPage endCursor }
            nodes {
              id
              databaseId
              body
              path
              line
              author { __typename login }
            }
          }
        }
      }
      comments(first: 100, after: $commentsCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          databaseId
          body
          authorAssociation
          author { __typename login }
        }
      }
    }
  }
}`
}

// BuildGraphQLThreadCommentsQuery returns the query that pages the comments of a single review thread.
func BuildGraphQLThreadCommentsQuery() string {
	return `query($threadId: ID!, $threadCommentsCursor: String) {
  node(id: $threadId) {
    ... on PullRequestReviewThread {
      comments(first: 100, after: $threadCommentsCursor) {
        pageInfo { hasNextPage endCursor }
        nodes {
          id
          databaseId
          body
          path
          line
          author { login }
        }
      }
    }
  }
}`
}

func asMap(v any) map[string]any {
	m, _ := v.(map[string]any)
	return m
}

func nodesOf(block any) []any {
	n, _ := asMap(block)["nodes"].([]any)
	return n
}

// ParseGraphQLReviewThreadsResponse normalizes a GitHub GraphQL pullRequest response into (reviews, comments).
func ParseGraphQLReviewThreadsResponse(payload map[string]any) ([]map[string]any, []map[string]any) {
	pr := asMap(asMap(asMap(payload["data"])["repository"])["pullRequest"])

	var reviews []map[string]any
	for _, rawR := range nodesOf(pr["reviews"]) {
		node := asMap(rawR)
		if node == nil {
			continue
		}
		login, _ := asMap(node["author"])["login"].(string)
		state, _ := node["state"].(string)
		if state == "" {
			state = "COMMENTED"
		}
		body, _ := node["body"].(string)
		oid, _ := asMap(node["commit"])["oid"].(string)
		submittedAt, _ := node["submittedAt"].(string)
		reviews = append(reviews, map[string]any{
			"id":           idString(node["id"]),
			"database_id":  idString(node["databaseId"]),
			"state":        state,
			"body":         body,
			"commit_oid":   oid,
			"submitted_at": submittedAt,
			"user":         map[string]any{"login": login},
		})
	}

	var comments []map[string]any
	for _, rawT := range nodesOf(pr["reviewThreads"]) {
		thread := asMap(rawT)
		if thread == nil {
			continue
		}
		threadID := idString(thread["id"])
		isResolved, _ := thread["isResolved"].(bool)
		tPath, _ := thread["path"].(string)
		tLine := toInt(thread["line"])
		for _, rawC := range nodesOf(thread["comments"]) {
			cNode := asMap(rawC)
			if cNode == nil {
				continue
			}
			cLogin, _ := asMap(cNode["author"])["login"].(string)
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
				"id":          idString(cNode["id"]),
				"database_id": idString(cNode["databaseId"]),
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

func ResolveSafeGhBinary(customGh, workspace string) (string, error) {
	for _, r := range customGh {
		if unicode.IsControl(r) {
			return "", errors.New("gh binary path contains a control character")
		}
	}
	cwd, err := os.Getwd()
	if err != nil {
		return "", fmt.Errorf("resolve current directory: %w", err)
	}
	cwd, err = filepath.EvalSymlinks(cwd)
	if err != nil {
		return "", fmt.Errorf("resolve current directory: %w", err)
	}
	ws, err := filepath.Abs(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	ws, err = filepath.EvalSymlinks(ws)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	inside := func(candidate, root string) bool {
		if runtime.GOOS == "windows" {
			candidate, root = strings.ToLower(candidate), strings.ToLower(root)
		}
		rel, err := filepath.Rel(root, candidate)
		return err == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	resolve := func(path string, requireExecutable bool) (string, error) {
		real, err := filepath.EvalSymlinks(path)
		if err != nil {
			return "", err
		}
		st, err := os.Stat(real)
		if err != nil {
			return "", err
		}
		if !st.Mode().IsRegular() || (requireExecutable && runtime.GOOS != "windows" && st.Mode().Perm()&0o111 == 0) {
			return "", errors.New("gh binary is not an executable regular file")
		}
		if inside(real, cwd) || inside(real, ws) {
			return "", errors.New("gh binary is inside the current directory or workspace")
		}
		return real, nil
	}
	if customGh != "" {
		if !filepath.IsAbs(customGh) {
			return "", errors.New("custom gh binary path must be absolute")
		}
		return resolve(customGh, false)
	}
	names := []string{"gh"}
	if runtime.GOOS == "windows" {
		names = []string{"gh.exe", "gh.cmd", "gh.bat", "gh"}
	}
	for _, dir := range filepath.SplitList(os.Getenv("PATH")) {
		if !filepath.IsAbs(dir) {
			continue
		}
		realDir, err := filepath.EvalSymlinks(dir)
		if err != nil || inside(realDir, cwd) || inside(realDir, ws) {
			continue
		}
		for _, name := range names {
			if real, err := resolve(filepath.Join(realDir, name), true); err == nil {
				return real, nil
			}
		}
	}
	return "", errors.New("no safe gh binary found on PATH")
}

type customGhBinaryKey struct{}

func WithCustomGhBinary(ctx context.Context, ghPath string) context.Context {
	return context.WithValue(ctx, customGhBinaryKey{}, ghPath)
}

func CustomGhBinaryFromContext(ctx context.Context) string {
	path, _ := ctx.Value(customGhBinaryKey{}).(string)
	return path
}

func ValidateRepoSlug(repo string) error {
	owner, name, ok := strings.Cut(repo, "/")
	if !ok || owner == "" || name == "" || owner == "." || owner == ".." || name == "." || name == ".." {
		return errors.New("repository must be an owner/name slug")
	}
	for _, r := range repo {
		if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '.' && r != '_' && r != '-' && r != '/' {
			return errors.New("repository slug contains an invalid character")
		}
	}
	if strings.Contains(name, "/") {
		return errors.New("repository must be an owner/name slug")
	}
	return nil
}

func ValidatePRNumberArg(prStr string) (int, error) {
	if prStr == "" {
		return 0, errors.New("PR number must be a positive integer")
	}
	for _, r := range prStr {
		if r < '0' || r > '9' {
			return 0, errors.New("PR number must contain only ASCII digits")
		}
	}
	n, err := strconv.Atoi(prStr)
	if err != nil || n < 1 {
		return 0, errors.New("PR number must be a positive integer")
	}
	return n, nil
}

// RunGhSubprocessFunc is an injectable seam for gh CLI execution in copilot review checks.
var RunGhSubprocessFunc = func(ctx context.Context, args []string, cwd string, timeout time.Duration) (int, string, string, error) {
	ctx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()
	binary := args[0]
	if custom := CustomGhBinaryFromContext(ctx); binary == "gh" || custom != "" {
		resolved, err := ResolveSafeGhBinary(custom, cwd)
		if err != nil {
			return 127, "", err.Error(), err
		}
		binary = resolved
	}
	cmd := exec.CommandContext(ctx, binary, args[1:]...)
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

// runGh refuses to start a subprocess once ctx is done, then runs it under ctx.
func runGh(ctx context.Context, args []string, cwd string, timeout time.Duration) (int, string, string, error) {
	if err := ctx.Err(); err != nil {
		return 127, "", err.Error(), err
	}
	return RunGhSubprocessFunc(ctx, args, cwd, timeout)
}

func decodeJSON(s string, v any) error {
	dec := json.NewDecoder(strings.NewReader(s))
	dec.UseNumber()
	return dec.Decode(v)
}

func ghErrorResult(prNumber int, state, summary string) ReviewCheckResult {
	return ReviewCheckResult{PRNumber: prNumber, ReviewState: state, Passed: false, Summary: summary, SeverityCounts: map[string]int{}}
}

// RunGhGraphQLReviewCheck queries GitHub PR reviews and reviewThreads via `gh api graphql`,
// following cursors to exhaustion. Any fetch or pagination failure fails closed (ERROR + error).
func RunGhGraphQLReviewCheck(prNumber int, repo, workspace string, requireCopilotReview bool) (ReviewCheckResult, error) {
	return RunGhGraphQLReviewCheckContext(context.Background(), prNumber, repo, workspace, requireCopilotReview)
}

// RunGhGraphQLReviewCheckContext is RunGhGraphQLReviewCheck bounded by ctx across every gh request.
func RunGhGraphQLReviewCheckContext(ctx context.Context, prNumber int, repo, workspace string, requireCopilotReview bool) (ReviewCheckResult, error) {
	var owner, name string
	if strings.Contains(repo, "/") {
		owner, name, _ = strings.Cut(repo, "/")
	} else {
		rc, out, _, err := runGh(ctx, []string{"gh", "repo", "view", "--json", "owner,name"}, workspace, 30*time.Second)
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
	fail := func(format string, a ...any) (ReviewCheckResult, error) {
		msg := fmt.Sprintf(format, a...)
		return ghErrorResult(prNumber, "ERROR", "GraphQL review check failed closed: "+msg), errors.New(msg)
	}
	runQuery := func(query string, vars [][2]string) (map[string]any, error) {
		args := []string{"gh", "api", "graphql", "-f", "query=" + query}
		for _, kv := range vars {
			flag := "-f" // raw string: cursors and IDs must never be type-coerced
			if kv[0] == "prNumber" {
				flag = "-F"
			}
			args = append(args, flag, kv[0]+"="+kv[1])
		}
		rc, out, stderr, err := runGh(ctx, args, workspace, 60*time.Second)
		if err != nil || rc != 0 {
			return nil, fmt.Errorf("gh api graphql failed: %s", strings.TrimSpace(stderr))
		}
		var payload map[string]any
		if err := decodeJSON(out, &payload); err != nil {
			return nil, fmt.Errorf("invalid GraphQL JSON: %v", err)
		}
		if errs, ok := payload["errors"]; ok && errs != nil {
			return nil, fmt.Errorf("GraphQL returned errors: %v", errs)
		}
		return payload, nil
	}

	type gqlSnapshot struct {
		head               string
		intraPassHeadDrift string
		copilotRequested   bool
		reviews            []map[string]any
		comments           []map[string]any
		issueComments      []map[string]any
		fingerprint        string
	}
	fetchSnapshot := func(passLabel string) (gqlSnapshot, error) {
		type connState struct {
			cursorVar string
			cursor    string
			done      bool
			nodes     []any
		}
		conns := map[string]*connState{
			"reviewRequests": {cursorVar: "requestsCursor"},
			"reviews":        {cursorVar: "reviewsCursor"},
			"reviewThreads":  {cursorVar: "threadsCursor"},
			"comments":       {cursorVar: "commentsCursor"},
		}
		order := []string{"reviewRequests", "reviews", "reviewThreads", "comments"}
		head := ""
		intraPassHeadDrift := ""
		finished := false
		for page := 0; page < maxReviewPages && !finished; page++ {
			vars := [][2]string{{"owner", owner}, {"name", name}, {"prNumber", strconv.Itoa(prNumber)}}
			for _, k := range order {
				if c := conns[k]; !c.done && c.cursor != "" {
					vars = append(vars, [2]string{c.cursorVar, c.cursor})
				}
			}
			payload, err := runQuery(BuildGraphQLReviewThreadsQuery(), vars)
			if err != nil {
				return gqlSnapshot{}, err
			}
			pr := asMap(asMap(asMap(payload["data"])["repository"])["pullRequest"])
			if pr == nil {
				return gqlSnapshot{}, fmt.Errorf("%s pullRequest missing from GraphQL response", passLabel)
			}
			if page == 0 {
				head, _ = pr["headRefOid"].(string)
			} else if h, _ := pr["headRefOid"].(string); h != head {
				intraPassHeadDrift = h
			}
			finished = true
			for _, k := range order {
				c := conns[k]
				if c.done {
					continue
				}
				block := asMap(pr[k])
				if block == nil {
					return gqlSnapshot{}, fmt.Errorf("%s %s connection missing from GraphQL response", passLabel, k)
				}
				rawNodes, hasNodes := block["nodes"]
				if !hasNodes {
					return gqlSnapshot{}, fmt.Errorf("%s %s nodes missing from GraphQL response", passLabel, k)
				}
				if _, ok := rawNodes.([]any); !ok {
					return gqlSnapshot{}, fmt.Errorf("%s %s nodes is not a list", passLabel, k)
				}
				c.nodes = append(c.nodes, nodesOf(block)...)
				pi := asMap(block["pageInfo"])
				if pi == nil {
					return gqlSnapshot{}, fmt.Errorf("%s %s pageInfo missing", passLabel, k)
				}
				next, hasNextBool := pi["hasNextPage"].(bool)
				if !hasNextBool {
					return gqlSnapshot{}, fmt.Errorf("%s %s pageInfo.hasNextPage missing or not a boolean", passLabel, k)
				}
				if next {
					end, _ := pi["endCursor"].(string)
					if end == "" || end == c.cursor {
						return gqlSnapshot{}, fmt.Errorf("%s %s pagination cannot advance (empty or repeated endCursor)", passLabel, k)
					}
					c.cursor = end
					finished = false
				} else {
					c.done = true
				}
			}
		}
		if !finished {
			return gqlSnapshot{}, fmt.Errorf("%s pagination exceeded %d pages", passLabel, maxReviewPages)
		}

		for _, rawT := range conns["reviewThreads"].nodes {
			thread := asMap(rawT)
			cBlock := asMap(thread["comments"])
			if cBlock == nil {
				return gqlSnapshot{}, fmt.Errorf("%s thread comments connection missing", passLabel)
			}
			rawThreadNodes, hasThreadNodes := cBlock["nodes"]
			if !hasThreadNodes {
				return gqlSnapshot{}, fmt.Errorf("%s thread comments nodes missing or invalid", passLabel)
			}
			if _, ok := rawThreadNodes.([]any); !ok {
				return gqlSnapshot{}, fmt.Errorf("%s thread comments nodes missing or invalid", passLabel)
			}
			pi := asMap(cBlock["pageInfo"])
			if pi == nil {
				return gqlSnapshot{}, fmt.Errorf("%s thread %v comments pageInfo missing", passLabel, thread["id"])
			}
			cursor := ""
			for {
				next, hasNextBool := pi["hasNextPage"].(bool)
				if !hasNextBool {
					return gqlSnapshot{}, fmt.Errorf("%s thread %v comments pageInfo.hasNextPage missing or invalid", passLabel, thread["id"])
				}
				if !next {
					break
				}
				end, _ := pi["endCursor"].(string)
				if end == "" || end == cursor {
					return gqlSnapshot{}, fmt.Errorf("%s thread %v comment pagination cannot advance", passLabel, thread["id"])
				}
				cursor = end
				payload, err := runQuery(BuildGraphQLThreadCommentsQuery(), [][2]string{{"threadId", idString(thread["id"])}, {"threadCommentsCursor", cursor}})
				if err != nil {
					return gqlSnapshot{}, err
				}
				more := asMap(asMap(asMap(payload["data"])["node"])["comments"])
				if more == nil {
					return gqlSnapshot{}, fmt.Errorf("%s thread %v comments page missing", passLabel, thread["id"])
				}
				rawMoreNodes, hasMoreNodes := more["nodes"]
				if !hasMoreNodes {
					return gqlSnapshot{}, fmt.Errorf("%s thread %v comments page nodes missing or invalid", passLabel, thread["id"])
				}
				if _, ok := rawMoreNodes.([]any); !ok {
					return gqlSnapshot{}, fmt.Errorf("%s thread %v comments page nodes missing or invalid", passLabel, thread["id"])
				}
				cBlock["nodes"] = append(nodesOf(cBlock), nodesOf(more)...)
				pi = asMap(more["pageInfo"])
				if pi == nil {
					return gqlSnapshot{}, fmt.Errorf("%s thread %v comments pageInfo missing", passLabel, thread["id"])
				}
			}
		}

		assembled := map[string]any{"data": map[string]any{"repository": map[string]any{"pullRequest": map[string]any{
			"reviews":       map[string]any{"nodes": conns["reviews"].nodes},
			"reviewThreads": map[string]any{"nodes": conns["reviewThreads"].nodes},
		}}}}
		reviews, comments := ParseGraphQLReviewThreadsResponse(assembled)

		copilotRequested := false
		for _, rawN := range conns["reviewRequests"].nodes {
			login, _ := asMap(asMap(rawN)["requestedReviewer"])["login"].(string)
			if isCopilotRequester(login) {
				copilotRequested = true
			}
		}
		var issueComments []map[string]any
		for _, rawN := range conns["comments"].nodes {
			n := asMap(rawN)
			if n == nil {
				continue
			}
			login, _ := asMap(n["author"])["login"].(string)
			authorType, _ := asMap(n["author"])["__typename"].(string)
			assoc, _ := n["authorAssociation"].(string)
			body, _ := n["body"].(string)
			issueComments = append(issueComments, map[string]any{
				"database_id":        idString(n["databaseId"]),
				"author":             login,
				"author_type":        authorType,
				"author_association": assoc,
				"body":               body,
			})
		}
		return gqlSnapshot{
			head:               head,
			intraPassHeadDrift: intraPassHeadDrift,
			copilotRequested:   copilotRequested,
			reviews:            reviews,
			comments:           comments,
			issueComments:      issueComments,
			fingerprint:        ComputeSameHeadStateFingerprint(head, copilotRequested, reviews, comments, issueComments),
		}, nil
	}

	snap1, err := fetchSnapshot("pass-1")
	if err != nil {
		return fail("%v", err)
	}
	if snap1.intraPassHeadDrift != "" {
		res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: head changed during review pagination (%s -> %s); re-run the gate against the new head.", prNumber, snap1.head, snap1.intraPassHeadDrift))
		res.HeadRefOID = snap1.intraPassHeadDrift
		return res, nil
	}
	verifyPostPaginationStateUnchanged := func(first gqlSnapshot) (*ReviewCheckResult, error) {
		second, err := fetchSnapshot("re-check")
		if err != nil {
			return nil, err
		}
		if second.intraPassHeadDrift != "" {
			res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: head changed during review pagination (%s -> %s); re-run the gate against the new head.", prNumber, second.head, second.intraPassHeadDrift))
			res.HeadRefOID = second.intraPassHeadDrift
			return &res, nil
		}
		if second.head != first.head {
			res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: head changed during review pagination (%s -> %s); re-run the gate against the new head.", prNumber, first.head, second.head))
			res.HeadRefOID = second.head
			return &res, nil
		}
		if second.copilotRequested && !first.copilotRequested {
			res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: a Copilot review was requested during review pagination; re-run the gate once it completes.", prNumber))
			res.HeadRefOID = first.head
			res.CopilotReviewPending = true
			return &res, nil
		}
		if second.fingerprint != first.fingerprint {
			res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: review state changed during pagination (%s -> %s); re-run the gate.", prNumber, first.fingerprint, second.fingerprint))
			res.HeadRefOID = first.head
			return &res, nil
		}
		return nil, nil
	}
	if driftRes, err := verifyPostPaginationStateUnchanged(snap1); err != nil {
		return ghErrorResult(prNumber, "ERROR", "GraphQL review check failed closed: "+err.Error()), fmt.Errorf("%w: %v", errPostPaginationVerifyFailed, err)
	} else if driftRes != nil {
		return *driftRes, nil
	}

	meta := ReviewMeta{
		HeadRefOID:       snap1.head,
		CopilotRequested: snap1.copilotRequested,
		IssueComments:    snap1.issueComments,
	}
	permissions, err := queryCollaboratorPermissions(ctx, owner, name, workspace, meta.IssueComments, snap1.reviews)
	meta.AuthorPermissions = permissions
	if err != nil {
		meta.PermissionVerificationFailed = true
		meta.PermissionVerificationError = err.Error()
	}
	return EvaluateReviewPayload(prNumber, snap1.reviews, snap1.comments, requireCopilotReview, meta), nil
}

// restPaginate fetches every page of a REST list endpoint (?per_page=100&page=N) or fails.
func restPaginate(ctx context.Context, endpoint, workspace string) ([]map[string]any, error) {
	var all []map[string]any
	for page := 1; page <= maxReviewPages; page++ {
		rc, out, stderr, err := runGh(ctx, []string{"gh", "api", fmt.Sprintf("%s?per_page=100&page=%d", endpoint, page)}, workspace, 60*time.Second)
		if err != nil || rc != 0 {
			return nil, fmt.Errorf("%s page %d: %s", endpoint, page, strings.TrimSpace(stderr))
		}
		var items []map[string]any
		if err := decodeJSON(out, &items); err != nil {
			return nil, fmt.Errorf("%s page %d: invalid JSON: %v", endpoint, page, err)
		}
		all = append(all, items...)
		if len(items) < 100 {
			return all, nil
		}
	}
	return nil, fmt.Errorf("%s: pagination exceeded %d pages", endpoint, maxReviewPages)
}

var errPostPaginationVerifyFailed = errors.New("GraphQL post-pagination re-verification failed")

// RunGhReviewCheck queries GitHub PR reviews and comments via `gh` CLI (GraphQL first, REST fallback).
func RunGhReviewCheck(prNumber int, repo, workspace string, requireCopilotReview bool) ReviewCheckResult {
	return RunGhReviewCheckContext(context.Background(), prNumber, repo, workspace, requireCopilotReview)
}

// RunGhReviewCheckContext is RunGhReviewCheck bounded by ctx: GraphQL pagination, REST fallback and gh subprocesses.
func RunGhReviewCheckContext(ctx context.Context, prNumber int, repo, workspace string, requireCopilotReview bool) ReviewCheckResult {
	gqlRes, gqlErr := RunGhGraphQLReviewCheckContext(ctx, prNumber, repo, workspace, requireCopilotReview)
	if gqlErr == nil {
		return gqlRes
	}
	if errors.Is(gqlErr, errPostPaginationVerifyFailed) {
		return verifyFailed(prNumber, gqlRes.HeadRefOID, gqlRes.Summary)
	}
	if ctx.Err() != nil {
		return verifyFailed(prNumber, "", fmt.Sprintf("review check aborted: %v (primary GraphQL error: %v)", ctx.Err(), gqlErr))
	}
	repoSlug := repo
	if repoSlug == "" {
		repoSlug = "{owner}/{repo}"
	}
	fail := func(format string, a ...any) ReviewCheckResult {
		return verifyFailed(prNumber, "", fmt.Sprintf("REST fallback failed closed: %s (primary GraphQL error: %v)", fmt.Sprintf(format, a...), gqlErr))
	}

	rc, out, stderr, err := runGh(ctx, []string{"gh", "api", fmt.Sprintf("repos/%s/pulls/%d", repoSlug, prNumber)}, workspace, 60*time.Second)
	if err != nil || rc != 0 {
		return fail("unable to fetch the PR resource: %s", strings.TrimSpace(stderr))
	}
	var prDoc map[string]any
	if err := decodeJSON(out, &prDoc); err != nil {
		return fail("invalid PR JSON: %v", err)
	}
	head, _ := asMap(prDoc["head"])["sha"].(string)
	if strings.TrimSpace(head) == "" {
		return fail("PR head.sha is missing")
	}
	meta := ReviewMeta{HeadRefOID: head}
	requested, _ := prDoc["requested_reviewers"].([]any)
	for _, rr := range requested {
		if login, _ := asMap(rr)["login"].(string); isCopilotRequester(login) {
			meta.CopilotRequested = true
		}
	}

	reviews, err := restPaginate(ctx, fmt.Sprintf("repos/%s/pulls/%d/reviews", repoSlug, prNumber), workspace)
	if err != nil {
		return fail("%v", err)
	}
	comments, err := restPaginate(ctx, fmt.Sprintf("repos/%s/pulls/%d/comments", repoSlug, prNumber), workspace)
	if err != nil {
		return fail("%v", err)
	}
	issueComments, err := restPaginate(ctx, fmt.Sprintf("repos/%s/issues/%d/comments", repoSlug, prNumber), workspace)
	if err != nil {
		return fail("%v", err)
	}
	for _, r := range reviews {
		r["database_id"] = idString(r["id"])
		r["commit_oid"] = idString(r["commit_id"])
	}
	meta.IssueComments = issueComments
	for _, ic := range meta.IssueComments {
		ic["author_type"] = asMap(ic["user"])["type"]
	}
	pass1Fingerprint := ComputeSameHeadStateFingerprint(head, meta.CopilotRequested, reviews, comments, meta.IssueComments)
	rc, out, stderr, err = runGh(ctx, []string{"gh", "api", fmt.Sprintf("repos/%s/pulls/%d", repoSlug, prNumber)}, workspace, 60*time.Second)
	if err != nil || rc != 0 {
		return fail("unable to re-fetch the PR resource: %s", strings.TrimSpace(stderr))
	}
	var latestDoc map[string]any
	if err := decodeJSON(out, &latestDoc); err != nil {
		return fail("invalid PR JSON on re-check: %v", err)
	}
	latestHead, _ := asMap(latestDoc["head"])["sha"].(string)
	if latestHead != head {
		res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: head changed during review pagination (%s -> %s); re-run the gate against the new head.", prNumber, head, latestHead))
		res.HeadRefOID = latestHead
		return res
	}
	latestRequested, _ := latestDoc["requested_reviewers"].([]any)
	latestCopilotRequested := false
	for _, rr := range latestRequested {
		if login, _ := asMap(rr)["login"].(string); isCopilotRequester(login) {
			latestCopilotRequested = true
			if !meta.CopilotRequested {
				res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: a Copilot review was requested during review pagination; re-run the gate once it completes.", prNumber))
				res.HeadRefOID = head
				res.CopilotReviewPending = true
				return res
			}
		}
	}
	reviews2, err := restPaginate(ctx, fmt.Sprintf("repos/%s/pulls/%d/reviews", repoSlug, prNumber), workspace)
	if err != nil {
		return fail("re-check %v", err)
	}
	comments2, err := restPaginate(ctx, fmt.Sprintf("repos/%s/pulls/%d/comments", repoSlug, prNumber), workspace)
	if err != nil {
		return fail("re-check %v", err)
	}
	issueComments2, err := restPaginate(ctx, fmt.Sprintf("repos/%s/issues/%d/comments", repoSlug, prNumber), workspace)
	if err != nil {
		return fail("re-check %v", err)
	}
	for _, r := range reviews2 {
		r["database_id"] = idString(r["id"])
		r["commit_oid"] = idString(r["commit_id"])
	}
	for _, ic := range issueComments2 {
		ic["author_type"] = asMap(ic["user"])["type"]
	}
	pass2Fingerprint := ComputeSameHeadStateFingerprint(latestHead, latestCopilotRequested, reviews2, comments2, issueComments2)
	if pass2Fingerprint != pass1Fingerprint {
		res := ghErrorResult(prNumber, "WAITING_FOR_REVIEW", fmt.Sprintf("PR #%d: review state changed during REST pagination (%s -> %s); re-run the gate.", prNumber, pass1Fingerprint, pass2Fingerprint))
		res.HeadRefOID = head
		return res
	}
	for _, c := range comments {
		if isCopilotAuthor(extractAuthorLogin(c)) {
			res := verifyFailed(prNumber, head, fmt.Sprintf("REST fallback cannot verify inline review thread resolution (GraphQL is required; primary GraphQL error: %v); Copilot inline review comments are present.", gqlErr))
			res.CopilotReviewPresent = true
			return res
		}
	}
	owner, name, _ := strings.Cut(repoSlug, "/")
	meta.AuthorPermissions, err = queryCollaboratorPermissions(ctx, owner, name, workspace, meta.IssueComments, reviews)
	if err != nil {
		meta.PermissionVerificationFailed = true
		meta.PermissionVerificationError = err.Error()
	}
	res := EvaluateReviewPayload(prNumber, reviews, comments, requireCopilotReview, meta)
	if res.ReviewState == "VERIFY_FAILED" {
		res.Summary += fmt.Sprintf(" (primary GraphQL error: %v)", gqlErr)
	}
	return res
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
		"head_ref_oid":           result.HeadRefOID,
		"state_fingerprint":      result.StateFingerprint,
		"copilot_review_pending": result.CopilotReviewPending,
		"current_head_reviewed":  result.CurrentHeadReviewed,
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
