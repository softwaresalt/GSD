package cli

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/reviewescape"
	"github.com/softwaresalt/GSD/internal/testgraph"
	"gopkg.in/yaml.v3"
)

var (
	reviewPRPattern   = regexp.MustCompile(`^[1-9][0-9]{0,9}$`)
	reviewRepoPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9_.-]{0,99}/[A-Za-z0-9][A-Za-z0-9_.-]{0,99}$`)
)

const ReviewUsage = `gsd review {harvest-pr,escape-prompt,graduate,prepare-packet,validate-verdict,record-cycle,plan-fixes}
  gsd review harvest-pr <pr> --repo owner/repo [--input-json <path>] [--workspace <path>] [--format toon|json|text]
  gsd review escape-prompt [--since <ref>] [--files <csv>] [--changed <csv>] [--max-tokens 150] [--workspace <path>] [--format toon|json|text]
  gsd review graduate [--threshold 3] [--apply] [--workspace <path>] [--format toon|json|text]
  gsd review prepare-packet --base <ref> [--head <ref>|HEAD] [--last-reviewed-head <ref>] --review-pass <n> [--fix-cycles-completed <n>] [--phase <phase>] [--shipment <id> --subject <id>] [--workspace <path>] [--format toon|json|text]
  gsd review validate-verdict --input-json <path> --review-id <id> --subject <id> --candidate-head <40-hex> --persona <name> --review-pass <n> --fix-cycles-completed <n> --scope-mode <mode> --assigned-paths <csv> --allowed-paths <csv> [--deleted-paths <csv>] [--workspace <path>] [--format toon|json|text]
  gsd review record-cycle --shipment <id> --input-json <path> [--dark-mode] [--extension-grant-file <path>] [--workspace <path>] [--format toon|json|text]
  gsd review plan-fixes --input-json <path> [--max-workers 3] [--workspace <path>] [--format toon|json|text]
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
	case "prepare-packet":
		return runReviewPreparePacket(args[1:], stdout, stderr)
	case "validate-verdict":
		return runReviewValidateVerdict(args[1:], stdout, stderr)
	case "record-cycle":
		return runReviewRecordCycle(args[1:], stdout, stderr)
	case "plan-fixes":
		return runReviewPlanFixes(args[1:], stdout, stderr)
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
		"--base": true, "--head": true, "--last-reviewed-head": true, "--review-pass": true,
		"--fix-cycles-completed": true, "--phase": true, "--shipment": true, "--subject": true,
		"--review-id": true, "--candidate-head": true, "--assigned-paths": true,
		"--allowed-paths": true, "--deleted-paths": true, "--max-workers": true,
		"--persona": true, "--scope-mode": true, "--extension-grant-file": true,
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
		if arg == "--apply" || arg == "--dark-mode" {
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

func runReviewPreparePacket(args []string, stdout, stderr io.Writer) int {
	values, _, err := parseReviewOptions(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace := reviewWorkspace(values)
	reviewPass, err := reviewIntegerOption(values, "--review-pass", 1)
	if err != nil || reviewPass < 1 {
		writeln(stderr, "--review-pass must be a positive integer")
		return 2
	}
	fixCycles, err := reviewIntegerOption(values, "--fix-cycles-completed", 0)
	if err != nil || fixCycles < 0 {
		writeln(stderr, "--fix-cycles-completed must be zero or greater")
		return 2
	}
	if values["--base"] == "" {
		writeln(stderr, "review prepare-packet requires --base")
		return 2
	}
	if reviewPass >= 2 && values["--last-reviewed-head"] == "" {
		writeln(stderr, "review prepare-packet review pass 2+ requires --last-reviewed-head")
		return 2
	}
	var cycle2Attestations []ops.ReviewCycleAttestation
	if reviewPass >= 2 {
		if values["--shipment"] == "" || values["--subject"] == "" {
			writeln(stderr, "review prepare-packet review pass 2+ requires --shipment and --subject")
			return 2
		}
		proof, proofErr := reviewCycle1Proof(
			context.Background(),
			workspace,
			values["--shipment"],
			values["--subject"],
			values["--head"],
		)
		if proofErr != nil {
			writef(stderr, "load cycle-1 proof: %v\n", proofErr)
			return 1
		}
		lastReviewedOID, resolveErr := workflowResolveCommit(
			context.Background(),
			workspace,
			values["--last-reviewed-head"],
		)
		if resolveErr != nil {
			writef(stderr, "resolve cycle-1 head: %v\n", resolveErr)
			return 1
		}
		if lastReviewedOID != proof.Cycle1HeadOID {
			writef(
				stderr,
				"load cycle-1 proof: last reviewed head %s does not match receipt cycle-1 head %s\n",
				lastReviewedOID,
				proof.Cycle1HeadOID,
			)
			return 1
		}
		packagePaths, packageErr := reviewCommittedPackagePaths(
			context.Background(),
			workspace,
			proof.BaseOID,
			proof.Cycle1HeadOID,
		)
		if packageErr != nil {
			writef(stderr, "derive cycle-1 package paths: %v\n", packageErr)
			return 1
		}
		// The packet builder receives these through the caller-authenticated
		// path rather than re-reading mutable reviewer JSON.
		values["--cycle1-package-paths"] = strings.Join(packagePaths, ",")
		receipt, receiptErr := ops.ReadReviewCycleReceipt(
			context.Background(),
			workspace,
			values["--shipment"],
		)
		if receiptErr != nil {
			writef(stderr, "load cycle-2 dispatch receipt: %v\n", receiptErr)
			return 1
		}
		cycle2Attestations = append([]ops.ReviewCycleAttestation(nil), receipt.Attestations...)
	}
	docsOnlyTierB, err := reviewDocsOnlyTierB(
		workspace,
		values["--base"],
		reviewHeadRef(values),
	)
	if err != nil {
		writef(stderr, "derive docs-only Tier B authority: %v\n", err)
		return 1
	}
	packet, err := reviewPreparePacketCommand(
		context.Background(),
		workspace,
		testgraph.NewEngramFirstImpactProvider(),
		ops.ReviewPacketOptions{
			BaseRef:            values["--base"],
			HeadRef:            reviewHeadRef(values),
			LastReviewedHead:   values["--last-reviewed-head"],
			ReviewPass:         reviewPass,
			FixCyclesCompleted: fixCycles,
			Phase:              values["--phase"],
			Cycle1PackagePaths: splitWorkflowCSV(values["--cycle1-package-paths"]),
			DocsOnlyTierB:      &docsOnlyTierB,
			Cycle2Attestations: cycle2Attestations,
		},
	)
	if err != nil {
		writef(stderr, "prepare review packet: %v\n", err)
		return 1
	}
	return emitWorkflowValue(packet, reviewFormat(values), stdout, stderr)
}

func runReviewValidateVerdict(args []string, stdout, stderr io.Writer) int {
	values, _, err := parseReviewOptions(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace := reviewWorkspace(values)
	if values["--input-json"] == "" || values["--review-id"] == "" ||
		values["--subject"] == "" || values["--candidate-head"] == "" ||
		values["--persona"] == "" || values["--review-pass"] == "" ||
		values["--fix-cycles-completed"] == "" || values["--scope-mode"] == "" {
		writeln(stderr, "review validate-verdict requires --input-json, --review-id, --subject, --candidate-head, --persona, --review-pass, --fix-cycles-completed, and --scope-mode")
		return 2
	}
	raw, err := reviewReadInput(workspace, values["--input-json"])
	if err != nil {
		writef(stderr, "read review verdict: %v\n", err)
		return 1
	}
	reviewPass, err := strconv.Atoi(values["--review-pass"])
	if err != nil || reviewPass < 1 {
		writeln(stderr, "--review-pass must be a positive integer")
		return 2
	}
	fixCycles, err := strconv.Atoi(values["--fix-cycles-completed"])
	if err != nil || fixCycles < 0 {
		writeln(stderr, "--fix-cycles-completed must be zero or greater")
		return 2
	}
	verdicts, err := reviewValidateVerdictCommand(context.Background(), workspace, raw, ops.ReviewerExpectation{
		ReviewID:               values["--review-id"],
		SubjectID:              values["--subject"],
		CandidateHeadOrTreeOID: values["--candidate-head"],
		Persona:                values["--persona"],
		ReviewPass:             reviewPass,
		FixCyclesCompleted:     fixCycles,
		ScopeMode:              values["--scope-mode"],
		AssignedRequiredPaths:  splitWorkflowCSV(values["--assigned-paths"]),
		AllowedScopePaths:      splitWorkflowCSV(values["--allowed-paths"]),
		DeletedPaths:           splitWorkflowCSV(values["--deleted-paths"]),
	})
	if err != nil {
		writef(stderr, "validate review verdict: %v\n", err)
		return 1
	}
	return emitWorkflowValue(verdicts, reviewFormat(values), stdout, stderr)
}

func runReviewRecordCycle(args []string, stdout, stderr io.Writer) int {
	values, flags, err := parseReviewOptions(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace := reviewWorkspace(values)
	if values["--shipment"] == "" || values["--input-json"] == "" {
		writeln(stderr, "review record-cycle requires --shipment and --input-json")
		return 2
	}
	raw, err := reviewReadInput(workspace, values["--input-json"])
	if err != nil {
		writef(stderr, "read review cycle receipt: %v\n", err)
		return 1
	}
	var receipt ops.ReviewCycleReceipt
	if err := reviewDecodeStrictJSON(raw, &receipt); err != nil {
		writef(stderr, "decode review cycle receipt: %v\n", err)
		return 1
	}
	var budgetDecision *ops.ReviewCycleBudgetDecision
	if receipt.BudgetInput != nil {
		persisted, readErr := ops.ReadReviewCycleReceipt(
			context.Background(), workspace, values["--shipment"],
		)
		switch {
		case readErr == nil:
			if err := ops.InheritReviewCycleBudgetHistory(&receipt, persisted); err != nil {
				writef(stderr, "authenticate review cycle budget history: %v\n", err)
				return 1
			}
		case !errors.Is(readErr, os.ErrNotExist):
			writef(stderr, "read prior review cycle receipt: %v\n", readErr)
			return 1
		case len(receipt.BudgetDecisions) != 0:
			writeln(stderr, "initial budget decisions must be produced by the evaluator")
			return 1
		}
		budgetInput := *receipt.BudgetInput
		budgetInput.DarkMode = budgetInput.DarkMode || flags["--dark-mode"]
		if grantPath := values["--extension-grant-file"]; grantPath != "" {
			grant, err := readReviewExtensionGrant(workspace, values["--shipment"], grantPath)
			if err != nil {
				writef(stderr, "read review extension grant: %v\n", err)
				return 1
			}
			budgetInput.ExtensionGrant = grant
		}
		decision, err := ops.AppendReviewCycleBudgetDecision(&receipt, budgetInput)
		if err != nil {
			writef(stderr, "record review cycle budget: %v\n", err)
			return 1
		}
		budgetDecision = &decision
	} else if values["--extension-grant-file"] != "" {
		writeln(stderr, "--extension-grant-file requires budget_input")
		return 2
	}
	if budgetDecision != nil && budgetDecision.GrantApplied {
		if err := preflightReviewExtensionAudit(workspace); err != nil {
			writef(stderr, "preflight review extension audit: %v\n", err)
			return 1
		}
	}
	path, err := reviewRecordCycleCommand(context.Background(), workspace, values["--shipment"], receipt)
	if err != nil {
		writef(stderr, "record review cycle: %v\n", err)
		return 1
	}
	if budgetDecision != nil && budgetDecision.GrantApplied {
		if err := appendReviewExtensionAudit(workspace, *budgetDecision); err != nil {
			writef(stderr, "append review extension audit: %v\n", err)
			return 1
		}
	}
	return emitWorkflowValue(map[string]any{"receipt_path": path, "receipt": receipt}, reviewFormat(values), stdout, stderr)
}

func runReviewPlanFixes(args []string, stdout, stderr io.Writer) int {
	values, _, err := parseReviewOptions(args)
	if err != nil {
		writeln(stderr, err.Error())
		return 2
	}
	workspace := reviewWorkspace(values)
	if values["--input-json"] == "" {
		writeln(stderr, "review plan-fixes requires --input-json")
		return 2
	}
	maxWorkers, err := reviewIntegerOption(values, "--max-workers", 3)
	if err != nil || maxWorkers < 1 || maxWorkers > 3 {
		writeln(stderr, "--max-workers must be between 1 and 3")
		return 2
	}
	raw, err := reviewReadInput(workspace, values["--input-json"])
	if err != nil {
		writef(stderr, "read review fix input: %v\n", err)
		return 1
	}
	var input struct {
		ShipmentID  string                 `json:"shipment_id"`
		SubjectID   string                 `json:"subject_id"`
		HeadOID     string                 `json:"head_oid"`
		ReviewPass  int                    `json:"review_pass"`
		Findings    []ops.ReviewFixFinding `json:"findings"`
		ImpactEdges []ops.ImpactEdge       `json:"impact_edges,omitempty"`
	}
	if err := reviewDecodeStrictJSON(raw, &input); err != nil {
		writef(stderr, "decode review fix input: %v\n", err)
		return 1
	}
	blocking := false
	for index := range input.Findings {
		finding := &input.Findings[index]
		if finding.C1InScope != nil && *finding.C1InScope &&
			(finding.Severity == "P0" || finding.Severity == "P1") {
			blocking = true
		}
	}
	if blocking && (strings.TrimSpace(input.ShipmentID) == "" ||
		strings.TrimSpace(input.SubjectID) == "" ||
		strings.TrimSpace(input.HeadOID) == "" || input.ReviewPass < 1) {
		writeln(stderr, "review plan-fixes requires shipment_id, subject_id, head_oid, and review_pass for blocking findings")
		return 1
	}
	for index := range input.Findings {
		input.Findings[index].ShipmentID = input.ShipmentID
		input.Findings[index].SubjectID = input.SubjectID
		input.Findings[index].HeadOID = input.HeadOID
		input.Findings[index].ReviewPass = input.ReviewPass
	}
	plan, err := reviewPlanFixesCommand(input.Findings, input.ImpactEdges, maxWorkers, workspace)
	if err != nil {
		writef(stderr, "plan review fixes: %v\n", err)
		return 1
	}
	return emitWorkflowValue(plan, reviewFormat(values), stdout, stderr)
}

func reviewWorkspace(values map[string]string) string {
	workspace := values["--workspace"]
	if workspace == "" {
		return "."
	}
	return workspace
}

const maxReviewExtensionGrantBytes int64 = 64 << 10

func readReviewExtensionGrant(
	workspace, shipmentID, candidate string,
) (*ops.ReviewFixCycleExtensionGrant, error) {
	root, err := ops.ResolveContainedPath(workspace, ".")
	if err != nil {
		return nil, fmt.Errorf("resolve workspace root: %w", err)
	}
	expectedRel := filepath.Join(".gsd", "runtime", "receipts", "review", shipmentID+"-extension-grant.json")
	resolved, err := ops.ResolveContainedPath(root, candidate)
	if err != nil {
		return nil, fmt.Errorf("resolve grant path: %w", err)
	}
	rel, err := filepath.Rel(root, resolved)
	if err != nil || filepath.Clean(rel) != filepath.Clean(expectedRel) {
		return nil, fmt.Errorf("grant path is not canonical path %s", filepath.ToSlash(expectedRel))
	}
	rootHandle, err := os.OpenRoot(root)
	if err != nil {
		return nil, fmt.Errorf("open workspace root: %w", err)
	}
	defer func() { _ = rootHandle.Close() }()
	file, err := rootHandle.Open(filepath.FromSlash(filepath.ToSlash(expectedRel)))
	if err != nil {
		return nil, fmt.Errorf("open grant: %w", err)
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		return nil, fmt.Errorf("stat opened grant: %w", err)
	}
	pathInfo, err := os.Lstat(resolved)
	if err != nil {
		return nil, fmt.Errorf("stat grant path: %w", err)
	}
	if pathInfo.Mode()&os.ModeSymlink != 0 || !pathInfo.Mode().IsRegular() ||
		!os.SameFile(info, pathInfo) {
		return nil, errors.New("grant must be a regular non-symlink file")
	}
	if info.Size() > maxReviewExtensionGrantBytes {
		return nil, fmt.Errorf("grant exceeds %d bytes", maxReviewExtensionGrantBytes)
	}
	raw, err := io.ReadAll(io.LimitReader(file, maxReviewExtensionGrantBytes+1))
	if err != nil {
		return nil, fmt.Errorf("read grant: %w", err)
	}
	if int64(len(raw)) > maxReviewExtensionGrantBytes {
		return nil, fmt.Errorf("grant exceeds %d bytes", maxReviewExtensionGrantBytes)
	}
	var grant ops.ReviewFixCycleExtensionGrant
	if err := reviewDecodeStrictJSON(raw, &grant); err != nil {
		return nil, fmt.Errorf("decode grant: %w", err)
	}
	return &grant, nil
}

func appendReviewExtensionAudit(
	workspace string,
	decision ops.ReviewCycleBudgetDecision,
) error {
	auditPath, err := reviewExtensionAuditPath(workspace)
	if err != nil {
		return err
	}
	record := struct {
		RecordedAtUTC             string                        `json:"recorded_at_utc"`
		ReviewCycleBudgetDecision ops.ReviewCycleBudgetDecision `json:"decision"`
	}{
		RecordedAtUTC:             time.Now().UTC().Format(time.RFC3339Nano),
		ReviewCycleBudgetDecision: decision,
	}
	raw, err := json.Marshal(record)
	if err != nil {
		return fmt.Errorf("marshal extension audit: %w", err)
	}
	raw = append(raw, '\n')
	file, err := os.OpenFile(auditPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open extension audit: %w", err)
	}
	if _, err := file.Write(raw); err != nil {
		_ = file.Close()
		return fmt.Errorf("append extension audit: %w", err)
	}
	if err := file.Sync(); err != nil {
		_ = file.Close()
		return fmt.Errorf("sync extension audit: %w", err)
	}
	return file.Close()
}

func preflightReviewExtensionAudit(workspace string) error {
	auditPath, err := reviewExtensionAuditPath(workspace)
	if err != nil {
		return err
	}
	file, err := os.OpenFile(auditPath, os.O_WRONLY|os.O_CREATE|os.O_APPEND, 0o644)
	if err != nil {
		return fmt.Errorf("open extension audit: %w", err)
	}
	return file.Close()
}

func reviewExtensionAuditPath(workspace string) (string, error) {
	root, err := ops.ResolveContainedPath(workspace, ".")
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	auditDir, err := ops.ResolveContainedPath(root, filepath.Join(".gsd", "gates"))
	if err != nil {
		return "", fmt.Errorf("resolve audit directory: %w", err)
	}
	if err := os.MkdirAll(auditDir, 0o755); err != nil {
		return "", fmt.Errorf("create audit directory: %w", err)
	}
	auditDir, err = ops.ResolveContainedPath(root, auditDir)
	if err != nil {
		return "", fmt.Errorf("verify audit directory: %w", err)
	}
	auditPath, err := ops.ResolveContainedPath(root, filepath.Join(auditDir, "remediation-extension-audit.jsonl"))
	if err != nil {
		return "", fmt.Errorf("resolve audit file: %w", err)
	}
	if info, statErr := os.Lstat(auditPath); statErr == nil {
		if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return "", errors.New("extension audit path is not a regular file")
		}
	} else if !errors.Is(statErr, os.ErrNotExist) {
		return "", fmt.Errorf("stat extension audit: %w", statErr)
	}
	return auditPath, nil
}

func reviewHeadRef(values map[string]string) string {
	head := values["--head"]
	if head == "" {
		return "HEAD"
	}
	return head
}

func reviewIntegerOption(values map[string]string, name string, fallback int) (int, error) {
	raw := values[name]
	if raw == "" {
		return fallback, nil
	}

	return strconv.Atoi(raw)
}

func reviewReadInput(workspace, input string) ([]byte, error) {
	name := input
	if !filepath.IsAbs(name) {
		name = filepath.Join(workspace, name)
	}
	rooted, err := ops.ResolveContainedPath(workspace, filepath.Clean(name))
	if err != nil {
		return nil, err
	}
	return os.ReadFile(rooted)
}

func reviewPreparePacketCommand(
	ctx context.Context,
	workspace string,
	provider ops.ImpactProvider,
	opts ops.ReviewPacketOptions,
) (ops.ReviewPacketResult, error) {
	return ops.PrepareReviewPacket(ctx, workspace, provider, opts)
}

func reviewValidateVerdictCommand(
	ctx context.Context,
	workspace string,
	raw []byte,
	expected ops.ReviewerExpectation,
) ([]ops.ReviewerVerdict, error) {
	return ops.ValidateReviewerVerdict(ctx, workspace, raw, expected)
}

func reviewRecordCycleCommand(
	ctx context.Context,
	workspace, shipmentID string,
	receipt ops.ReviewCycleReceipt,
) (string, error) {
	return ops.WriteReviewCycleReceipt(ctx, workspace, shipmentID, receipt)
}

func reviewPlanFixesCommand(
	findings []ops.ReviewFixFinding,
	impactEdges []ops.ImpactEdge,
	maxWorkers int,
	workspaceRoots ...string,
) (ops.ReviewFixDAG, error) {
	return ops.PlanReviewFixes(findings, impactEdges, maxWorkers, workspaceRoots...)
}

func reviewCycle1Proof(
	ctx context.Context,
	workspace, shipmentID, subjectID, candidateHead string,
) (*ops.ReviewCycle1Proof, error) {
	receipt, err := ops.ReadReviewCycleReceipt(ctx, workspace, shipmentID)
	if err != nil {
		return nil, err
	}
	if receipt.SubjectID != subjectID {
		return nil, fmt.Errorf(
			"review cycle-1 proof: subject %q does not match shipment receipt subject %q",
			subjectID,
			receipt.SubjectID,
		)
	}
	candidateOID, err := workflowResolveCommit(ctx, workspace, reviewHeadRef(map[string]string{"--head": candidateHead}))
	if err != nil {
		return nil, fmt.Errorf("review cycle-1 proof: resolve candidate: %w", err)
	}
	baseContinuous, err := reviewGitAncestor(ctx, workspace, receipt.BaseOID, receipt.Cycle1HeadOID)
	if err != nil {
		return nil, fmt.Errorf("review cycle-1 proof: base continuity: %w", err)
	}
	if !baseContinuous {
		return nil, fmt.Errorf("review cycle-1 proof: base continuity: %s is not an ancestor of %s", receipt.BaseOID, receipt.Cycle1HeadOID)
	}
	cycle1IsAncestor, err := reviewGitAncestor(ctx, workspace, receipt.Cycle1HeadOID, candidateOID)
	if err != nil {
		return nil, err
	}
	if !cycle1IsAncestor {
		return nil, fmt.Errorf("%s is not an ancestor of %s", receipt.Cycle1HeadOID, candidateOID)
	}
	required := make(map[string]bool, len(receipt.RequiredPersonas))
	for _, persona := range receipt.RequiredPersonas {
		required[strings.ToLower(strings.TrimSpace(persona))] = true
	}
	if len(required) == 0 || len(receipt.Attestations) == 0 {
		return nil, errors.New("review cycle-1 proof: complete required-persona attestations are required")
	}
	completePass := make(map[string]bool, len(required))
	latestPassOne := make(map[string]int, len(required))
	validatedVerdict := ""
	for index, attestation := range receipt.Attestations {
		if attestation.ReviewPass != 1 {
			continue
		}
		persona := strings.ToLower(strings.TrimSpace(attestation.Persona))
		if !required[persona] {
			return nil, fmt.Errorf("review cycle-1 proof: attestation %d persona %q is outside the persisted roster", index, attestation.Persona)
		}
		if attestation.HeadOID != receipt.Cycle1HeadOID {
			return nil, fmt.Errorf(
				"review cycle-1 proof: attestation %d head does not match cycle-1 head",
				index,
			)
		}
		latestPassOne[persona] = index
		completePass[persona] = attestation.Verdict == "PASS"
		validatedVerdict = attestation.Verdict
	}
	for persona := range required {
		attestationIndex, ok := latestPassOne[persona]
		if !ok {
			return nil, fmt.Errorf("review cycle-1 proof: pass-1 attestation for %q is missing", persona)
		}
		if !completePass[persona] {
			return nil, fmt.Errorf("review cycle-1 proof: pass-1 attestation %d for %q is not PASS", attestationIndex, persona)
		}
	}
	return &ops.ReviewCycle1Proof{
		SubjectID:           receipt.SubjectID,
		BaseOID:             receipt.BaseOID,
		Cycle1HeadOID:       receipt.Cycle1HeadOID,
		CandidateHeadOID:    candidateOID,
		DistinctModelRoutes: receipt.DistinctModelRoutes,
		Verdict:             validatedVerdict,
		Cycle1IsAncestor:    cycle1IsAncestor,
	}, nil
}

func reviewDocsOnlyTierB(workspace, baseOID, headOID string) (bool, error) {
	ctx := context.Background()
	base, err := workflowResolveCommit(ctx, workspace, baseOID)
	if err != nil {
		return false, fmt.Errorf("resolve docs-only base: %w", err)
	}
	head, err := workflowResolveCommit(ctx, workspace, headOID)
	if err != nil {
		return false, fmt.Errorf("resolve docs-only head: %w", err)
	}
	mergeBase, err := reviewGitMergeBase(ctx, workspace, base, head)
	if err != nil {
		return false, fmt.Errorf("resolve docs-only merge base: %w", err)
	}
	roots, err := loadReviewProseRootsAtCommit(workspace, mergeBase)
	if err != nil {
		return false, err
	}
	changes, err := reviewCommittedChanges(ctx, workspace, mergeBase, head)
	if err != nil {
		return false, err
	}
	if len(changes) == 0 {
		return false, nil
	}
	for _, change := range changes {
		tier := ops.ClassifyReviewFindingTier(
			roots,
			ops.ReviewFindingInput{Path: change.Path},
		)
		if change.Mode != "100644" || !ops.IsReviewProsePath(change.Path) || tier != ops.ReviewTierSemantic {
			return false, nil
		}
		raw, regular, err := reviewCommittedBlob(ctx, workspace, head, change.Path)
		if err != nil {
			return false, err
		}
		if !regular || reviewHasMachineGateFrontmatter(raw) {
			return false, nil
		}
		baseRaw, baseRegular, err := reviewCommittedBlob(ctx, workspace, mergeBase, change.Path)
		if err != nil {
			return false, err
		}
		if baseRegular && reviewHasMachineGateFrontmatter(baseRaw) {
			return false, nil
		}
	}
	return true, nil
}

func reviewObjectKind(ctx context.Context, workspace, oid string) (string, error) {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "cat-file", "-t", oid},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 1 << 10,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return "", fmt.Errorf("inspect docs-only candidate OID: %w", err)
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("inspect docs-only candidate OID: %s", strings.TrimSpace(string(result.Stderr)))
	}
	return strings.TrimSpace(string(result.Stdout)), nil
}

func reviewCandidateDiffPaths(ctx context.Context, workspace, baseOID, candidateOID string) ([]string, error) {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"},
		Argv: []string{
			"git", "--no-optional-locks", "diff-tree", "-r", "--no-commit-id",
			"--name-only", "-z", "--no-renames", baseOID, candidateOID, "--",
		},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 4 << 20,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return nil, fmt.Errorf("read docs-only candidate diff: %w", err)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf(
			"read docs-only candidate diff: git diff-tree exited %d: %s",
			result.ExitCode,
			strings.TrimSpace(string(result.Stderr)),
		)
	}
	records := bytes.Split(result.Stdout, []byte{0})
	paths := make([]string, 0, len(records))
	for _, record := range records {
		if len(record) == 0 {
			continue
		}
		normalized, err := normalizeWorkflowOwnedPath(string(record))
		if err != nil {
			return nil, fmt.Errorf("read docs-only candidate diff: %w", err)
		}
		paths = append(paths, normalized)
	}
	paths = uniqueWorkflowStrings(paths)
	sort.Strings(paths)
	return paths, nil
}

func loadReviewProseRootsAtCommit(workspace, commitOID string) (ops.ReviewProseRootConfig, error) {
	root, err := efficiencyGitWorkspaceRoot(workspace)
	if err != nil {
		return ops.ReviewProseRootConfig{}, err
	}
	raw, exists, err := readReviewBaseConfig(root, commitOID)
	if err != nil {
		return ops.ReviewProseRootConfig{}, err
	}
	if !exists {
		return ops.ConservativeReviewProseRoots(root)
	}
	return parseImmutableReviewProseRoots(root, raw)
}

func reviewCandidateDocsOnlyTierB(
	ctx context.Context,
	workspace, baseOID, candidateOID string,
	changedFiles []string,
	roots ops.ReviewProseRootConfig,
) (bool, error) {
	if !workflowHex40.MatchString(baseOID) {
		return false, errors.New("docs-only Tier B base OID must be a full lowercase commit OID")
	}
	if !workflowHex40.MatchString(candidateOID) {
		return false, errors.New("docs-only Tier B candidate OID must be a full lowercase commit or tree OID")
	}
	if len(changedFiles) == 0 {
		return false, errors.New("docs-only Tier B authority requires changed files")
	}
	candidateKind, err := reviewObjectKind(ctx, workspace, candidateOID)
	if err != nil {
		return false, err
	}
	if candidateKind != "commit" && candidateKind != "tree" {
		return false, fmt.Errorf("docs-only Tier B candidate OID type is %q, want commit or tree", candidateKind)
	}
	baseKind, err := reviewObjectKind(ctx, workspace, baseOID)
	if err != nil {
		return false, err
	}
	if baseKind != "commit" {
		return false, fmt.Errorf("docs-only Tier B base OID type is %q, want commit", baseKind)
	}
	effectiveBaseOID := baseOID
	if candidateKind == "commit" {
		mergeBase, err := reviewGitMergeBase(ctx, workspace, baseOID, candidateOID)
		if err != nil {
			return false, fmt.Errorf("resolve docs-only candidate merge base: %w", err)
		}
		effectiveBaseOID = mergeBase
		roots, err = loadReviewProseRootsAtCommit(workspace, effectiveBaseOID)
		if err != nil {
			return false, err
		}
	}
	normalizedChanges := make([]string, 0, len(changedFiles))
	for _, name := range changedFiles {
		normalized, err := normalizeWorkflowOwnedPath(name)
		if err != nil {
			return false, err
		}
		normalizedChanges = append(normalizedChanges, normalized)
	}
	normalizedChanges = uniqueWorkflowStrings(normalizedChanges)
	sort.Strings(normalizedChanges)
	actualChanges, err := reviewCandidateDiffPaths(ctx, workspace, effectiveBaseOID, candidateOID)
	if err != nil {
		return false, err
	}
	if !equalStrings(actualChanges, normalizedChanges) {
		return false, errors.New("docs-only Tier B changed files do not match the bound candidate diff")
	}
	for _, normalized := range actualChanges {
		if !ops.IsReviewProsePath(normalized) ||
			ops.ClassifyReviewFindingTier(roots, ops.ReviewFindingInput{Path: normalized}) != ops.ReviewTierSemantic {
			return false, nil
		}
		baseRaw, baseExists, baseRegular, err := reviewCommittedBlobState(
			ctx, workspace, effectiveBaseOID, normalized,
		)
		if err != nil {
			return false, err
		}
		if baseExists && (!baseRegular || reviewHasMachineGateFrontmatter(baseRaw)) {
			return false, nil
		}
		raw, regular, err := reviewCommittedBlob(ctx, workspace, candidateOID, normalized)
		if err != nil {
			return false, err
		}
		if !regular || reviewHasMachineGateFrontmatter(raw) {
			return false, nil
		}
	}
	return true, nil
}

func reviewCommittedBlob(ctx context.Context, workspace, candidateOID, rel string) ([]byte, bool, error) {
	raw, _, regular, err := reviewCommittedBlobState(ctx, workspace, candidateOID, rel)
	return raw, regular, err
}

func reviewCommittedBlobState(
	ctx context.Context,
	workspace, candidateOID, rel string,
) ([]byte, bool, bool, error) {
	entry, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "ls-tree", "-z", candidateOID, "--", rel},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 4 << 10,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return nil, false, false, fmt.Errorf("inspect candidate docs-only blob %s: %w", rel, err)
	}
	if entry.ExitCode != 0 {
		return nil, false, false, fmt.Errorf("inspect candidate docs-only blob %s: %s", rel, strings.TrimSpace(string(entry.Stderr)))
	}
	record := bytes.TrimSuffix(entry.Stdout, []byte{0})
	metadata, listedPath, ok := bytes.Cut(record, []byte{'\t'})
	if !ok || bytes.IndexByte(record, 0) >= 0 || string(listedPath) != rel {
		return nil, false, false, nil
	}
	fields := bytes.Fields(metadata)
	if len(fields) != 3 || !workflowHex40.MatchString(string(fields[2])) {
		return nil, false, false, fmt.Errorf("inspect candidate docs-only blob %s: malformed ls-tree record", rel)
	}
	if string(fields[0]) != "100644" || string(fields[1]) != "blob" {
		return nil, true, false, nil
	}
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "cat-file", "blob", string(fields[2])},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 4 << 20,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return nil, true, false, fmt.Errorf("read candidate docs-only blob %s: %w", rel, err)
	}
	if result.ExitCode != 0 {
		return nil, true, false, fmt.Errorf("read candidate docs-only blob %s: %s", rel, strings.TrimSpace(string(result.Stderr)))
	}
	return result.Stdout, true, true, nil
}

func reviewHasMachineGateFrontmatter(raw []byte) bool {
	lines := strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n")
	if len(lines) == 0 || strings.TrimSpace(lines[0]) != "---" {
		return false
	}
	closing := -1
	for index, line := range lines[1:] {
		if strings.TrimSpace(line) == "---" {
			closing = index + 1
			break
		}
	}
	if closing < 0 {
		return true
	}
	var frontmatter map[string]any
	document := strings.Join(lines[1:closing], "\n")
	if err := yaml.Unmarshal([]byte(document), &frontmatter); err != nil || frontmatter == nil {
		return true
	}
	keys := map[string]bool{
		"artifact_type": true, "id": true, "shipment_id": true, "feature_id": true,
		"closure_status": true, "compaction_status": true, "compaction": true,
		"conditions": true, "verdict": true, "p0_open": true, "p1_open": true,
		"schema_version": true, "status": true, "archived_status": true,
		"dependencies": true, "items": true, "attempts": true,
		"last_code_affecting_head": true, "observed_revision": true,
		"close_path": true, "close_evidence": true,
		"closure_mode": true, "merge_commit_sha": true, "merge_commit": true,
	}
	for key := range frontmatter {
		if keys[strings.ToLower(key)] {
			return true
		}
	}
	return false
}

func reviewGitMergeBase(ctx context.Context, workspace, leftOID, rightOID string) (string, error) {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"},
		Argv: []string{
			"git", "--no-optional-locks", "merge-base", leftOID, rightOID,
		},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 64 << 10,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("git merge-base exited %d", result.ExitCode)
	}
	oid := strings.TrimSpace(string(result.Stdout))
	if !workflowHex40.MatchString(oid) {
		return "", errors.New("git merge-base did not return one full OID")
	}
	return oid, nil
}

func reviewGitAncestor(ctx context.Context, workspace, ancestorOID, descendantOID string) (bool, error) {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "--no-optional-locks", "merge-base", "--is-ancestor", ancestorOID, descendantOID},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 64 << 10,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return false, fmt.Errorf("verify ancestry: %w", err)
	}
	if result.ExitCode != 0 {
		return false, nil
	}
	return true, nil
}

func reviewCommittedPackagePaths(
	ctx context.Context,
	workspace, baseOID, headOID string,
) ([]string, error) {
	changes, err := reviewCommittedChanges(ctx, workspace, baseOID, headOID)
	if err != nil {
		return nil, err
	}
	packages := map[string]bool{}
	for _, change := range changes {
		switch strings.ToLower(path.Ext(change.Path)) {
		case ".go", ".py", ".ts", ".tsx", ".js", ".rs":
			packages[path.Dir(change.Path)] = true
		}
	}
	out := make([]string, 0, len(packages))
	for packagePath := range packages {
		out = append(out, packagePath)
	}
	sort.Strings(out)
	return out, nil
}

func reviewCommittedChanges(
	ctx context.Context,
	workspace, baseOID, headOID string,
) ([]ops.ReviewPathChange, error) {
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"},
		Argv: []string{
			"git", "--no-optional-locks", "diff", "--no-ext-diff",
			"--no-textconv", "--no-color", "--no-renames", "--raw", "-z",
			baseOID + ".." + headOID, "--",
		},
		Dir:            workspace,
		Env:            gates.SanitizedGitEnv(),
		MaxOutputBytes: 4 << 20,
		WorkspaceRoot:  workspace,
	})
	if err != nil {
		return nil, fmt.Errorf("read committed review changes: %w", err)
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf(
			"read committed review changes: git diff exited %d: %s",
			result.ExitCode,
			strings.TrimSpace(string(result.Stderr)),
		)
	}
	records := bytes.Split(result.Stdout, []byte{0})
	changes := make([]ops.ReviewPathChange, 0, len(records)/2)
	for index := 0; index+1 < len(records); index += 2 {
		metadata := bytes.Fields(records[index])
		repoPath := string(records[index+1])
		if len(metadata) != 5 || !utf8.ValidString(repoPath) {
			return nil, errors.New("read committed review changes: malformed Git raw record")
		}
		name := path.Clean(repoPath)
		if name == "." || name != repoPath || path.IsAbs(name) || strings.HasPrefix(name, "../") ||
			strings.HasPrefix(name, "-") || strings.Contains(name, "\\") || strings.ContainsRune(name, 0) {
			return nil, fmt.Errorf("read committed review changes: unsafe path %q", repoPath)
		}
		changes = append(changes, ops.ReviewPathChange{
			Path:   name,
			Status: string(metadata[4][:1]),
			Mode:   string(metadata[1]),
		})
	}
	sort.Slice(changes, func(i, j int) bool { return changes[i].Path < changes[j].Path })
	return changes, nil
}

func reviewDecodeStrictJSON(raw []byte, target any) error {
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(target); err != nil {
		return err
	}
	var extra any
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err == nil {
			return errors.New("multiple JSON values are not allowed")
		}
		return err
	}
	return nil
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
