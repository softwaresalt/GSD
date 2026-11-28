package cli

import (
	"context"
	"errors"
	"fmt"
	"io"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/reviewescape"
)

var (
	reviewPRPattern   = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	reviewRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
)

const ReviewUsage = `gsd review {harvest-pr,escape-prompt,graduate}
  gsd review harvest-pr <pr> --repo owner/repo [--input-json <path>] [--workspace <path>] [--format toon|json|text]
  gsd review escape-prompt [--since <ref>] [--files <csv>] [--changed <csv>] [--max-tokens 150] [--workspace <path>] [--format toon|json|text]
  gsd review graduate [--threshold 3] [--apply] [--workspace <path>] [--format toon|json|text]
`

func runReview(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || hasHelpFlag(args) {
		write(stdout, ReviewUsage)
		return 0
	}
	switch args[0] {
	case "harvest-pr":
		return runReviewHarvest(args[1:], stdout, stderr)
	case "escape-prompt":
		return runReviewEscapePrompt(args[1:], stdout, stderr)
	case "graduate":
		return runReviewGraduate(args[1:], stdout, stderr)
	default:
		writef(stderr, "unknown review subcommand %q\n", args[0])
		return 2
	}
}

func parseReviewOptions(args []string) (map[string]string, map[string]bool, error) {
	values := map[string]string{}
	flags := map[string]bool{}
	valueFlags := map[string]bool{
		"--repo": true, "--input-json": true, "--workspace": true, "--format": true,
		"--changed": true, "--files": true, "--since": true, "--max-tokens": true, "--threshold": true,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--format=") {
			values["--format"] = strings.TrimPrefix(arg, "--format=")
			continue
		}
		if valueFlags[arg] {
			if i+1 >= len(args) {
				return nil, nil, fmt.Errorf("missing value for %s", arg)
			}
			i++
			values[arg] = args[i]
			continue
		}
		if arg == "--apply" {
			flags[arg] = true
			continue
		}
		return nil, nil, fmt.Errorf("unknown review argument %s", arg)
	}
	return values, flags, nil
}

func reviewFormat(values map[string]string) string {
	format := strings.ToLower(values["--format"])
	if format == "" {
		return "text"
	}
	return format
}

func runReviewHarvest(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || !reviewPRPattern.MatchString(args[0]) {
		writeln(stderr, "review harvest-pr requires a valid numeric PR")
		return 2
	}
	pr, _ := strconv.Atoi(args[0])
	values, _, err := parseReviewOptions(args[1:])
	if err != nil || !reviewRepoPattern.MatchString(values["--repo"]) {
		writeln(stderr, errString(err, "--repo must be owner/repo"))
		return 2
	}
	workspace := values["--workspace"]
	if workspace == "" {
		workspace = "."
	}
	index, summary, err := reviewescape.HarvestPREscapes(context.Background(), reviewescape.HarvestOptions{
		Workspace: workspace, PRNumber: pr, Repo: values["--repo"], InputJSON: values["--input-json"],
	})
	if err != nil {
		writef(stderr, "harvest PR escapes: %v\n", err)
		return 1
	}
	return emitWorkflowValue(map[string]any{"index": index, "summary": summary, "llm_calls": 0}, reviewFormat(values), stdout, stderr)
}

func runReviewEscapePrompt(args []string, stdout, stderr io.Writer) int {
	values, _, err := parseReviewOptions(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace := values["--workspace"]
	if workspace == "" {
		workspace = "."
	}
	maxTokens := 150
	if values["--max-tokens"] != "" {
		maxTokens, err = strconv.Atoi(values["--max-tokens"])
		if err != nil || maxTokens < 1 || maxTokens > 150 {
			writeln(stderr, "--max-tokens must be 1..150")
			return 2
		}
	}
	index, err := reviewescape.ReadEscapeIndex(workspace)
	if err != nil {
		writef(stderr, "read escape index: %v\n", err)
		return 1
	}
	changed := append(splitWorkflowCSV(values["--changed"]), splitWorkflowCSV(values["--files"])...)
	if since := strings.TrimSpace(values["--since"]); since != "" {
		sinceFiles, sinceErr := reviewFilesSince(workspace, since)
		if sinceErr != nil {
			writef(stderr, "resolve --since files: %v\n", sinceErr)
			return 2
		}
		changed = append(changed, sinceFiles...)
	}
	changed = uniqueWorkflowStrings(changed)
	prompt, err := reviewescape.SelectEscapePrompt(index, changed, maxTokens)
	if err != nil {
		writef(stderr, "select escape prompt: %v\n", err)
		return 1
	}
	return emitWorkflowValue(prompt, reviewFormat(values), stdout, stderr)
}

func reviewFilesSince(workspace, ref string) ([]string, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || gates.IsOptionLike(ref) || strings.ContainsRune(ref, 0) {
		return nil, fmt.Errorf("invalid --since ref %q", ref)
	}
	spec := ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "diff", "--name-only", ref, "HEAD", "--"},
		Dir: workspace, Env: gates.SanitizedGitEnv(), WorkspaceRoot: workspace,
	}
	result, err := ops.ExecFixedArgv(context.Background(), spec)
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git diff: %s", strings.TrimSpace(string(result.Stderr)))
	}
	return strings.Fields(string(result.Stdout)), nil
}

func runReviewGraduate(args []string, stdout, stderr io.Writer) int {
	values, flags, err := parseReviewOptions(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace := values["--workspace"]
	if workspace == "" {
		workspace = "."
	}
	threshold := 3
	if values["--threshold"] != "" {
		threshold, err = strconv.Atoi(values["--threshold"])
		if err != nil || threshold < 1 {
			writeln(stderr, "--threshold must be positive")
			return 2
		}
	}
	index, err := reviewescape.ReadEscapeIndex(workspace)
	if err != nil {
		writef(stderr, "read escape index: %v\n", err)
		return 1
	}
	proposals := reviewescape.EvaluateGraduations(index, threshold)
	if flags["--apply"] {
		proposals, err = reviewescape.ApplyGraduations(context.Background(), workspace, threshold)
		if err != nil {
			writef(stderr, "apply graduations: %v\n", err)
			return 1
		}
	}
	return emitWorkflowValue(map[string]any{"applied": flags["--apply"], "proposals": proposals}, reviewFormat(values), stdout, stderr)
}

func errString(err error, fallback string) string {
	if err != nil {
		return err.Error()
	}
	return fallback
}

func runGateSkillCEvidence(args []string, stdout, stderr io.Writer) int {
	var shipment, task, workspace, reason, format string
	skip := false
	emitJSON := false
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipment = args[i]
		case "--task":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --task")
				return 2
			}
			task = args[i]
		case "--workspace":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return 2
			}
			workspace = args[i]
		case "--operator-reason":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --operator-reason")
				return 2
			}
			reason = args[i]
		case "--skip-rubber-duck-check":
			skip = true
		case "--json":
			emitJSON = true
			format = "json"
		case "--format":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --format")
				return 2
			}
			format = args[i]
		default:
			writef(stderr, "Unknown gate skillc-evidence argument: %s\n", args[i])
			return 2
		}
	}
	if shipment == "" {
		writeln(stderr, "gate skillc-evidence requires --shipment")
		return 2
	}
	if workspace == "" {
		workspace = "."
	}
	if format == "" {
		format = "text"
	}
	backlog, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		writef(stderr, "resolve backlog root: %v\n", err)
		return 1
	}
	rel, err := filepath.Rel(workspace, backlog)
	if err != nil {
		writef(stderr, "resolve backlog root: %v\n", err)
		return 1
	}
	manifest, err := docsonlycheck.ReadManifestIDs(workspace, filepath.ToSlash(rel), shipment)
	if err != nil {
		writef(stderr, "read shipment manifest: %v\n", err)
		return 1
	}
	taskMembers := map[string]bool{}
	taskIDs := make([]string, 0, len(manifest))
	for _, id := range manifest {
		if workflowTaskPattern.MatchString(id) {
			taskMembers[id] = true
			taskIDs = append(taskIDs, id)
		}
	}
	sort.Strings(taskIDs)
	if task != "" {
		if !taskMembers[task] {
			writeln(stderr, "--task must identify a task member of the shipment manifest")
			return 2
		}
		taskIDs = []string{task}
	}
	if len(taskIDs) == 0 {
		writeln(stderr, "shipment manifest contains no task members")
		return 1
	}
	if skip {
		if err := gates.ValidateOperatorReason(reason); err != nil {
			writeln(stderr, err.Error())
			return 2
		}
		if err := appendWorkflowJSONL(workspace, ".gsd/gates/rubber-duck-override-audit.jsonl", map[string]any{
			"shipment_id": shipment, "task_id": task, "operator_reason": reason,
			"created_at_utc": time.Now().UTC().Format(time.RFC3339Nano),
		}); err != nil {
			writef(stderr, "audit override: %v\n", err)
			return 1
		}
	}
	results := make([]gates.SkillCEvidenceResult, 0, len(taskIDs))
	for _, id := range taskIDs {
		mode := gates.ModeTaskPersisted
		if task == "" {
			mode = gates.ModePrePR
		}
		head, headErr := workflowResolveCommit(context.Background(), workspace, "HEAD")
		if headErr != nil {
			emitRC := emitWorkflowValue(map[string]any{"passed": false, "task_id": id, "errors": []string{headErr.Error()}}, format, stdout, stderr)
			if emitRC != 0 {
				return emitRC
			}
			return 1
		}
		owned, ownedErr := workflowTaskOwnedPaths(workspace, id, head)
		if ownedErr != nil {
			emitRC := emitWorkflowValue(map[string]any{"passed": false, "task_id": id, "errors": []string{ownedErr.Error()}}, format, stdout, stderr)
			if emitRC != 0 {
				return emitRC
			}
			return 1
		}
		digest, digestErr := computeOwnedPathsDigest(workspace, head, owned)
		if digestErr != nil {
			emitRC := emitWorkflowValue(map[string]any{"passed": false, "task_id": id, "errors": []string{digestErr.Error()}}, format, stdout, stderr)
			if emitRC != 0 {
				return emitRC
			}
			return 1
		}
		result := gates.EvaluateSkillCEvidence(context.Background(), gates.SkillCEvidenceOptions{
			Workspace: workspace, Mode: mode, ShipmentID: shipment, TaskID: id,
			HeadSHA: head, OwnedPaths: owned, OwnedPathsDigest: digest,
		})
		results = append(results, result)
		if !result.Passed {
			emitRC := emitWorkflowValue(map[string]any{"passed": false, "task_id": id, "errors": result.Errors}, format, stdout, stderr)
			if emitRC != 0 {
				return emitRC
			}
			return 1
		}
	}
	payload := map[string]any{"passed": true, "shipment_id": shipment, "task_ids": taskIDs, "results": results}
	if emitJSON {
		format = "json"
	}
	return emitWorkflowValue(payload, format, stdout, stderr)
}

var _ = errors.Is
