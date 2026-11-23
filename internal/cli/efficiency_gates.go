package cli

import (
	"bytes"
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"gopkg.in/yaml.v3"
)

type efficiencyCLIOptions struct {
	Workspace string
	Input     string
	Mode      string
	JSON      bool
}

func parseEfficiencyArgs(args []string) (efficiencyCLIOptions, map[string]string, error) {
	opts := efficiencyCLIOptions{Workspace: "."}
	extra := map[string]string{}
	for index := 0; index < len(args); index++ {
		arg := args[index]
		switch arg {
		case "--json":
			opts.JSON = true
		case "--workspace", "--input", "--mode", "--plan", "--phase", "--shipment",
			"--session-id", "--phase-id", "--index-token", "--surface", "--context-file",
			"--trusted-base-ref", "--repo-id", "--probe-status", "--loaded", "--healthy",
			"--dynamic-search-hits", "--rebind-requested", "--claim-pct":
			index++
			if index >= len(args) {
				return opts, extra, fmt.Errorf("missing value for %s", arg)
			}
			switch arg {
			case "--workspace":
				opts.Workspace = args[index]
			case "--input":
				opts.Input = args[index]
			case "--mode":
				opts.Mode = args[index]
			default:
				extra[arg] = args[index]
			}
		case "--help", "-h":
			extra["help"] = "1"
		default:
			return opts, extra, fmt.Errorf("unrecognized argument %s", arg)
		}
	}
	return opts, extra, nil
}

func readEfficiencyJSON[T any](workspace, rel string) (T, error) {
	raw, err := readEfficiencyRaw(workspace, rel)
	var zero T
	if err != nil {
		return zero, err
	}
	return decodeEfficiencyJSON[T](raw)
}

func readEfficiencyRaw(workspace, rel string) ([]byte, error) {
	if strings.TrimSpace(rel) == "" {
		return nil, errors.New("input path is required")
	}
	raw, _, err := ops.ReadContainedReviewFile(workspace, rel, 1<<20)
	if err != nil {
		return nil, err
	}
	if !utf8.Valid(raw) {
		return nil, errors.New("input is not valid UTF-8")
	}
	return raw, nil
}

func decodeEfficiencyJSON[T any](raw []byte) (T, error) {
	var value T
	decoder := json.NewDecoder(bytes.NewReader(raw))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&value); err != nil {
		return value, err
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		if err == nil {
			return value, errors.New("trailing JSON value")
		}
		return value, err
	}
	return value, nil
}

func efficiencyJSONOrText(stdout, stderr io.Writer, emitJSON bool, payload any, err error) int {
	if err != nil {
		if emitJSON {
			body, _ := json.Marshal(map[string]any{"status": "blocked", "error": err.Error()})
			writeln(stdout, string(body))
		} else {
			writef(stderr, "%v\n", err)
		}
		return 1
	}
	if emitJSON {
		body, marshalErr := json.Marshal(payload)
		if marshalErr != nil {
			writef(stderr, "encode result: %v\n", marshalErr)
			return 2
		}
		writeln(stdout, string(body))
	} else {
		writef(stdout, "%v\n", payload)
	}
	return 0
}

func efficiencyUsage(stdout io.Writer, command, detail string) int {
	writef(stdout, "Usage: gsd gate %s %s\n", command, detail)
	return 0
}

func runGateCadenceCheck(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "cadence-check", "--mode plan-simulation|red-receipt --phase pre_approval|pre_claim [--plan PATH | --input PATH] [--shipment ID] --workspace PATH [--json]")
	}
	if opts.Mode == "red-receipt" {
		proof, readErr := readEfficiencyJSON[gates.RedReceiptProof](opts.Workspace, opts.Input)
		if readErr != nil {
			writef(stderr, "%v\n", readErr)
			return 2
		}
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{"status": "pass"}, gates.ValidateExecutorRedReceipt(proof))
	}
	if opts.Mode != "plan-simulation" {
		writef(stderr, "mode must be plan-simulation or red-receipt\n")
		return 2
	}
	phase := gates.CadenceLifecyclePhase(extra["--phase"])
	switch phase {
	case gates.CadencePhasePreApproval:
	default:
		if phase != gates.CadencePhasePreClaim {
			writef(stderr, "phase must be pre_approval or pre_claim\n")
			return 2
		}
	}
	var plan gates.CadenceSimulationInput
	var digest string
	planPath := extra["--plan"]
	var planRaw []byte
	if planPath != "" {
		raw, _, readErr := ops.ReadContainedReviewFile(opts.Workspace, planPath, 1<<20)
		if readErr != nil {
			writef(stderr, "%v\n", readErr)
			return 2
		}
		planRaw = raw
		plan, digest, err = gates.ParsePlanUnitCadenceGraph(raw)
	} else if opts.Input != "" {
		plan, err = readEfficiencyJSON[gates.CadenceSimulationInput](opts.Workspace, opts.Input)
		if err == nil {
			plan.Phase = phase
			var simulated gates.CadenceSimulationResult
			simulated, err = gates.SimulatePlanCadenceCompatibility(plan)
			digest = simulated.PlanGraphDigestSHA256
		}
	} else {
		writef(stderr, "plan or input path is required\n")
		return 2
	}
	if err != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, err)
	}
	plan.Phase = phase
	result, simErr := gates.SimulatePlanCadenceCompatibility(plan)
	if simErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, simErr)
	}
	if phase == gates.CadencePhasePreApproval {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{
			"status": "pass", "phase": phase, "plan_graph_digest_sha256": digest, "result": result,
		}, nil)
	}
	shipmentID := extra["--shipment"]
	if planPath == "" || strings.TrimSpace(shipmentID) == "" {
		writef(stderr, "pre_claim requires --plan and --shipment\n")
		return 2
	}
	manifestPath, planID, planRevision, bindingErr := cadencePlanBinding(planRaw)
	if bindingErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, bindingErr)
	}
	manifestRaw, _, readErr := ops.ReadContainedReviewFile(opts.Workspace, manifestPath, 1<<20)
	if readErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("CADENCE_APPROVAL_DIGEST_MISSING: %w", readErr))
	}
	harvested, harvestErr := loadHarvestedCadenceTasks(opts.Workspace, shipmentID, plan.Tasks)
	if harvestErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, harvestErr)
	}
	reconciled, reconcileErr := gates.ReconcileHarvestedCadenceGraph(plan, digest, gates.CadenceApprovalAttestation{
		PlanID: planID, PlanRevision: planRevision, ManifestPath: manifestPath, ManifestRaw: manifestRaw,
	}, harvested)
	return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{
		"status": "pass", "phase": phase, "plan_graph_digest_sha256": digest, "result": reconciled,
	}, reconcileErr)
}

func cadencePlanBinding(raw []byte) (string, string, int, error) {
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return "", "", 0, errors.New("CADENCE_APPROVAL_DIGEST_MISSING: plan frontmatter is missing")
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return "", "", 0, errors.New("plan frontmatter is not closed")
	}
	var front struct {
		PlanID         string `yaml:"plan_id"`
		PlanRevision   int    `yaml:"plan_revision"`
		ReviewManifest string `yaml:"review_manifest"`
	}
	if err := yaml.Unmarshal([]byte(text[4:4+end]), &front); err != nil {
		return "", "", 0, err
	}
	if strings.TrimSpace(front.PlanID) == "" || front.PlanRevision < 1 || strings.TrimSpace(front.ReviewManifest) == "" {
		return "", "", 0, errors.New("CADENCE_APPROVAL_DIGEST_MISSING: plan binding is incomplete")
	}
	return filepath.ToSlash(front.ReviewManifest), front.PlanID, front.PlanRevision, nil
}

func loadHarvestedCadenceTasks(workspace, shipmentID string, planTasks []gates.TaskCadenceSpec) ([]gates.TaskCadenceSpec, error) {
	planByTask := map[string]gates.TaskCadenceSpec{}
	for _, task := range planTasks {
		planByTask[task.TaskID] = task
	}
	shipmentRaw, err := readBacklogArtifact(workspace, shipmentID)
	if err != nil {
		return nil, err
	}
	var shipment struct {
		CustomFields struct {
			Items []string `yaml:"items"`
		} `yaml:"custom_fields"`
	}
	front, _, err := splitYAMLFrontmatter(shipmentRaw)
	if err != nil {
		return nil, err
	}
	if err := yaml.Unmarshal(front, &shipment); err != nil {
		return nil, err
	}
	tasks := []gates.TaskCadenceSpec{}
	for _, itemID := range shipment.CustomFields.Items {
		raw, readErr := readBacklogArtifact(workspace, itemID)
		if readErr != nil {
			return nil, readErr
		}
		frontmatter, body, splitErr := splitYAMLFrontmatter(raw)
		if splitErr != nil {
			return nil, splitErr
		}
		var item struct {
			ID           string   `yaml:"id"`
			ArtifactType string   `yaml:"artifact_type"`
			Dependencies []string `yaml:"dependencies"`
		}
		if err := yaml.Unmarshal(frontmatter, &item); err != nil {
			return nil, err
		}
		if item.ArtifactType != "task" {
			continue
		}
		unit := extractHarvestedUnit(body)
		ordinal := 0
		if strings.HasPrefix(unit, "U") {
			ordinal, _ = strconv.Atoi(strings.TrimPrefix(unit, "U"))
		}
		tasks = append(tasks, gates.TaskCadenceSpec{
			UnitID: unit, TaskID: item.ID, ID: item.ID, ArtifactType: "task", Ordinal: ordinal,
			DependsOn: item.Dependencies,
		})
		spec := &tasks[len(tasks)-1]
		if planned, ok := planByTask[item.ID]; ok {
			spec.Mode = planned.Mode
			spec.Wave = planned.Wave
			spec.OpenRed = append([]gates.OpenRedAssertion(nil), planned.OpenRed...)
			spec.GreenMakers = append([]string(nil), planned.GreenMakers...)
			if len(spec.DependsOn) == 0 {
				spec.DependsOn = append([]string(nil), planned.DependsOn...)
			}
		}
	}
	return tasks, nil
}

func readBacklogArtifact(workspace, itemID string) ([]byte, error) {
	for _, rel := range []string{path.Join(".backlogit/queue", itemID+".md"), path.Join(".backlogit/archive", itemID+".md"), path.Join(".backlog/queue", itemID+".md"), path.Join(".backlog/archive", itemID+".md")} {
		raw, _, err := ops.ReadContainedReviewFile(workspace, rel, 1<<20)
		if err == nil {
			return raw, nil
		}
	}
	return nil, fmt.Errorf("backlog artifact %s was not found", itemID)
}

func splitYAMLFrontmatter(raw []byte) ([]byte, []byte, error) {
	text := strings.ReplaceAll(strings.TrimPrefix(string(raw), "\ufeff"), "\r\n", "\n")
	if !strings.HasPrefix(text, "---\n") {
		return nil, nil, errors.New("artifact frontmatter is missing")
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return nil, nil, errors.New("artifact frontmatter is not closed")
	}
	start := 4
	closeAt := start + end
	bodyStart := closeAt + len("\n---")
	return []byte(text[start:closeAt]), []byte(strings.TrimPrefix(text[bodyStart:], "\n")), nil
}

func extractHarvestedUnit(body []byte) string {
	lower := strings.ToLower(string(body))
	for index := 0; index+1 < len(lower); index++ {
		if lower[index] != 'u' || index > 0 && isEfficiencyIdentifier(lower[index-1]) {
			continue
		}
		end := index + 1
		for end < len(lower) && lower[end] >= '0' && lower[end] <= '9' {
			end++
		}
		if end > index+1 && (end == len(lower) || !isEfficiencyIdentifier(lower[end])) {
			return strings.ToUpper(string(body[index:end]))
		}
	}
	return ""
}

func isEfficiencyIdentifier(value byte) bool {
	return value == '_' || value >= 'a' && value <= 'z' || value >= '0' && value <= '9'
}

type suiteGovernanceCLIInput struct {
	Request                   *gates.SuiteGovernanceRequest `json:"request"`
	NowUTC                    time.Time                     `json:"now_utc,omitempty"`
	ExpectedRepositoryID      string                        `json:"expected_repository_id,omitempty"`
	SuiteGovernancePubKeyHex  string                        `json:"suite_governance_pubkey_hex,omitempty"`
	SuiteGovernancePolicyJSON string                        `json:"suite_governance_baseline_timeouts_json,omitempty"`
}

func runGateSuiteGovernance(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "suite-governance", "--input PATH --workspace PATH [--trusted-base-ref REF] [--json]")
	}
	raw, readErr := readEfficiencyRaw(opts.Workspace, opts.Input)
	if readErr != nil {
		writef(stderr, "%v\n", readErr)
		return 2
	}
	input, decodeErr := decodeEfficiencyJSON[suiteGovernanceCLIInput](raw)
	if decodeErr != nil || input.Request == nil {
		request, directErr := decodeEfficiencyJSON[gates.SuiteGovernanceRequest](raw)
		if directErr != nil {
			writef(stderr, "%v\n", decodeErr)
			return 2
		}
		input.Request = &request
	}
	authority := gates.TrustedSuiteGovernanceAuthority{TrustedBaseSource: "none"}
	if trust, trustErr := loadCompiledSuiteGovernanceTrust(input); trustErr == nil {
		authority = trust
	} else if trust, trustErr := loadSuiteGovernanceTrust(opts.Workspace, input.ExpectedRepositoryID); trustErr == nil {
		authority = trust
	} else if trustErr != nil && os.Getenv("GSD_HOME") != "" {
		writef(stderr, "suite trust manifest refused: %v\n", trustErr)
	}
	nowUTC := input.NowUTC
	if nowUTC.IsZero() {
		nowUTC = time.Now().UTC()
	}
	result, gateErr := gates.EvaluateSuiteGovernance(nowUTC, *input.Request, authority)
	return efficiencyJSONOrText(stdout, stderr, opts.JSON, result, gateErr)
}

func loadCompiledSuiteGovernanceTrust(input suiteGovernanceCLIInput) (gates.TrustedSuiteGovernanceAuthority, error) {
	pubHex := strings.TrimSpace(input.SuiteGovernancePubKeyHex)
	policyJSON := strings.TrimSpace(input.SuiteGovernancePolicyJSON)
	if pubHex == "" || policyJSON == "" {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("compiled root trust inputs are unavailable")
	}
	pub, err := hex.DecodeString(pubHex)
	if err != nil || len(pub) != ed25519.PublicKeySize {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("compiled root trust public key is invalid")
	}
	pubDigest := sha256.Sum256(pub)
	if !strings.EqualFold(hex.EncodeToString(pubDigest[:]), gates.DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256) {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("compiled root trust public-key pin mismatch")
	}
	policyDigest := sha256.Sum256([]byte(policyJSON))
	if !strings.EqualFold(hex.EncodeToString(policyDigest[:]), gates.DefaultSuiteGovernanceRootTrust.CanonicalBaselineTimeoutsSHA256) {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("compiled root trust baseline pin mismatch")
	}
	scopes, err := decodeEfficiencyJSON[map[string]int]([]byte(policyJSON))
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("compiled root trust baseline JSON: %w", err)
	}
	return gates.TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished: true, TrustedPubKey: ed25519.PublicKey(append([]byte(nil), pub...)),
		TrustedBaseCommitOID: "compiled-root-trust", TrustedBaseSource: "compiled_root_trust",
		ScopeBaselineTimeoutsSec: scopes, DefaultBaselineTimeoutSec: gates.DefaultCanonicalSuiteTimeoutSec,
		ExpectedWaiverPubKeySHA256: gates.DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256,
	}, nil
}

func loadSuiteGovernanceTrust(workspace, expectedRepoID string) (gates.TrustedSuiteGovernanceAuthority, error) {
	home := os.Getenv("GSD_HOME")
	if home == "" || expectedRepoID == "" {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("signed operator trust manifest is unavailable")
	}
	manifestPath := filepath.Join(home, "trust", "suite-governance-trust.json")
	manifestReal, err := filepath.EvalSymlinks(manifestPath)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	workspaceReal, err := filepath.EvalSymlinks(workspace)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	inside := func(root, candidate string) bool {
		rel, relErr := filepath.Rel(root, candidate)
		return relErr == nil && rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
	}
	if inside(workspaceReal, manifestReal) {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trust manifest is inside the workspace")
	}
	gitRoot, gitErr := suiteGovernanceGitOutput(workspaceReal, "rev-parse", "--show-toplevel")
	if gitErr == nil {
		if rootReal, evalErr := filepath.EvalSymlinks(strings.TrimSpace(gitRoot)); evalErr == nil && inside(rootReal, manifestReal) {
			return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trust manifest is inside the enclosing git repository")
		}
	}
	info, err := os.Lstat(manifestReal)
	if err != nil || !info.Mode().IsRegular() || info.Mode()&0o077 != 0 {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trust manifest permissions are not private 0600")
	}
	raw, err := os.ReadFile(manifestReal)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	verified, err := gates.VerifySignedOperatorTrustManifest(raw, gates.DefaultSuiteGovernanceRootTrust, expectedRepoID)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	candidateModified := false
	trustedConfig, trustedErr := suiteGovernanceGitOutput(workspaceReal, "show", verified.TrustedBaseOID+":.gsd/config.yaml")
	currentConfig, currentErr := os.ReadFile(filepath.Join(workspaceReal, ".gsd", "config.yaml"))
	if trustedErr == nil && currentErr == nil {
		candidateModified = !bytes.Equal([]byte(trustedConfig), currentConfig)
	}
	return gates.TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished: true, TrustedPubKey: verified.TrustedPubKey,
		TrustedBaseCommitOID: verified.TrustedBaseOID, TrustedBaseSource: "signed_operator_trust_manifest",
		DefaultBaselineTimeoutSec:          gates.DefaultCanonicalSuiteTimeoutSec,
		ExpectedWaiverPubKeySHA256:         verified.PubKeySHA256,
		CandidateBranchModifiedKeyOrPolicy: candidateModified,
	}, nil
}

func suiteGovernanceGitEnv(resolvedWS string) []string {
	drop := map[string]bool{"GIT_REPLACE_REF_BASE": true, "GIT_NO_REPLACE_OBJECTS": true, "GIT_NAMESPACE": true,
		"GIT_ALTERNATE_OBJECT_DIRECTORIES": true, "GIT_OBJECT_DIRECTORY": true, "GIT_INDEX_FILE": true,
		"GIT_DIR": true, "GIT_WORK_TREE": true}
	out := []string{}
	for _, entry := range gates.SanitizedGitEnv() {
		name := entry
		if index := strings.IndexByte(entry, '='); index >= 0 {
			name = entry[:index]
		}
		upper := strings.ToUpper(name)
		if drop[upper] || strings.HasPrefix(upper, "GIT_CONFIG_") {
			continue
		}
		out = append(out, entry)
	}
	return append(out, "GIT_NO_REPLACE_OBJECTS=1", "GIT_CEILING_DIRECTORIES="+filepath.Dir(resolvedWS))
}

func suiteGovernanceGitOutput(root string, args ...string) (string, error) {
	argv := append([]string{"--no-replace-objects", "--no-optional-locks"}, args...)
	cmd := exec.Command("git", argv...)
	cmd.Dir = root
	cmd.Env = suiteGovernanceGitEnv(root)
	raw, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git %s: %w: %s", strings.Join(args, " "), err, strings.TrimSpace(string(raw)))
	}
	return string(raw), nil
}

type provenanceCLIInput struct {
	Summary  gates.MilestoneSummary `json:"summary"`
	Receipts []gates.CompactReceipt `json:"receipts"`
}

func runGateProvenanceCheck(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "provenance-check", "--input PATH --workspace PATH [--json]")
	}
	raw, readErr := readEfficiencyRaw(opts.Workspace, opts.Input)
	if readErr != nil {
		writef(stderr, "%v\n", readErr)
		return 2
	}
	input, decodeErr := decodeEfficiencyJSON[provenanceCLIInput](raw)
	if decodeErr != nil {
		writef(stderr, "%v\n", decodeErr)
		return 2
	}
	report, gateErr := gates.ValidateMilestoneProvenance(context.Background(), opts.Workspace, input.Summary, input.Receipts)
	return efficiencyJSONOrText(stdout, stderr, opts.JSON, report, gateErr)
}

func runGateCapabilityReuse(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "capability-reuse", "--mode probe-or-reuse|evaluate-search|verify-trace --session-id ID --phase ID --index-token TOKEN --surface ID --workspace PATH [--json]")
	}
	req := ops.CapabilityProbeRequest{
		WorkspaceRoot: opts.Workspace, SessionID: extra["--session-id"], PhaseID: extra["--phase-id"],
		IndexFreshnessToken: extra["--index-token"], ToolSurface: extra["--surface"],
	}
	if req.PhaseID == "" {
		req.PhaseID = extra["--phase"]
	}
	cache := ops.NewPhaseCapabilityCache(opts.Workspace)
	switch opts.Mode {
	case "probe-or-reuse":
		status := extra["--probe-status"]
		if status == "" {
			status = "ok"
		}
		loaded := parseEfficiencyBool(extra["--loaded"], true)
		healthy := parseEfficiencyBool(extra["--healthy"], true)
		projection, reused, probeErr := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(context.Context) (ops.SurfaceHealthSnapshot, error) {
			return ops.SurfaceHealthSnapshot{Status: status, Healthy: healthy, LoadedInSession: loaded}, nil
		})
		payload := map[string]any{"status": "pass", "reused": reused, "projection": projection}
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, payload, probeErr)
	case "evaluate-search":
		input := ops.DynamicToolSearchRequest{CapabilityProbeRequest: req}
		if opts.Input != "" {
			decoded, readErr := readEfficiencyJSON[ops.DynamicToolSearchRequest](opts.Workspace, opts.Input)
			if readErr != nil {
				writef(stderr, "%v\n", readErr)
				return 2
			}
			input = decoded
			input.WorkspaceRoot = opts.Workspace
		} else {
			input.LoadedInSession = parseEfficiencyBool(extra["--loaded"], false)
			input.DynamicSearchHits, _ = strconv.Atoi(extra["--dynamic-search-hits"])
			input.ToolAvailable = parseEfficiencyBool(extra["--healthy"], false)
			input.RebindRequested = parseEfficiencyBool(extra["--rebind-requested"], false)
		}
		verdict, verdictErr := cache.EvaluateAndRecordDynamicToolSearch(context.Background(), input)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{"status": "pass", "verdict": verdict}, verdictErr)
	case "verify-trace":
		trace, traceErr := cache.ReadCapabilityTrace(context.Background())
		if opts.Input != "" {
			trace, traceErr = readEfficiencyJSON[[]ops.CapabilityProbeEvent](opts.Workspace, opts.Input)
		}
		if traceErr != nil {
			writef(stderr, "%v\n", traceErr)
			return 2
		}
		report, verifyErr := ops.VerifyPhaseCapabilityTrace(trace)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, report, verifyErr)
	default:
		writef(stderr, "mode must be probe-or-reuse, evaluate-search, or verify-trace\n")
		return 2
	}
}

type progressCLIInput struct {
	NowUTC       time.Time                  `json:"now_utc,omitempty"`
	Input        *gates.ProgressReportInput `json:"input,omitempty"`
	ClaimedPct   *float64                   `json:"claimed_pct,omitempty"`
	ProseSummary string                     `json:"prose_summary,omitempty"`
}

func runGateProgressReport(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "progress-report", "--input PATH --workspace PATH [--claim-pct PCT] [--json]")
	}
	raw, readErr := readEfficiencyRaw(opts.Workspace, opts.Input)
	if readErr != nil {
		writef(stderr, "%v\n", readErr)
		return 2
	}
	input, decodeErr := decodeEfficiencyJSON[progressCLIInput](raw)
	if decodeErr != nil || input.Input == nil {
		direct, directErr := decodeEfficiencyJSON[gates.ProgressReportInput](raw)
		if directErr != nil {
			writef(stderr, "%v\n", decodeErr)
			return 2
		}
		input.Input = &direct
	}
	nowUTC := input.NowUTC
	if nowUTC.IsZero() {
		nowUTC = time.Now().UTC()
	}
	report, gateErr := gates.BuildProgressReport(nowUTC, *input.Input)
	if gateErr == nil {
		claimed := input.ClaimedPct
		if raw := extra["--claim-pct"]; raw != "" {
			value, parseErr := strconv.ParseFloat(raw, 64)
			if parseErr != nil {
				writef(stderr, "invalid --claim-pct: %v\n", parseErr)
				return 2
			}
			claimed = &value
		}
		gateErr = gates.ValidateFeatureCompletionClaim(report, claimed, input.ProseSummary)
	}
	return efficiencyJSONOrText(stdout, stderr, opts.JSON, report, gateErr)
}

type ReviewAuthorityContext struct {
	SubjectID              string                            `json:"subject_id"`
	CandidateHeadOrTreeOID string                            `json:"candidate_head_or_tree_oid"`
	Cycle                  int                               `json:"cycle"`
	ExpectedReviewID       string                            `json:"expected_review_id"`
	PriorCompletedAttempts []ops.PriorCompletedReviewAttempt `json:"prior_completed_attempts,omitempty"`
	ChangedFiles           []string                          `json:"changed_files,omitempty"`
	NeighborFiles          []string                          `json:"neighbor_files,omitempty"`
	AssignedRequiredPaths  []string                          `json:"assigned_required_paths,omitempty"`
	AllowedScopePaths      []string                          `json:"allowed_scope_paths,omitempty"`
}

func runGateReviewGovernance(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "review-governance", "--mode tier-precedence|coverage-matrix|ack-preflight|findings-yield --context-file PATH --input PATH --workspace PATH [--json]")
	}
	contextPath := extra["--context-file"]
	if contextPath == "" {
		writef(stderr, "review-governance requires --context-file\n")
		return 2
	}
	authority, readErr := readEfficiencyJSON[ReviewAuthorityContext](opts.Workspace, contextPath)
	if readErr != nil {
		writef(stderr, "%v\n", readErr)
		return 2
	}
	if authority.Cycle < 1 || authority.SubjectID == "" || authority.CandidateHeadOrTreeOID == "" || authority.ExpectedReviewID == "" {
		writef(stderr, "review context is incomplete\n")
		return 2
	}
	switch opts.Mode {
	case "tier-precedence":
		input, err := readEfficiencyJSON[ops.TieredReviewEvaluationInput](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		if input.SubjectID != "" && input.SubjectID != authority.SubjectID {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("review subject mismatch"))
		}
		input.SubjectID = authority.SubjectID
		input.Cycle = authority.Cycle
		input.PriorCompletedAttempts = authority.PriorCompletedAttempts
		decision, gateErr := ops.EvaluateTieredReviewPrecedence(input)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, decision, gateErr)
	case "coverage-matrix":
		input, err := readEfficiencyJSON[ops.ReviewCoverageRequest](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		input.Cycle = authority.Cycle
		input.ChangedSincePriorCycle = authority.ChangedFiles
		input.NeighborFiles = authority.NeighborFiles
		if len(input.ChangedFiles) == 0 {
			input.ChangedFiles = append(append([]string(nil), authority.ChangedFiles...), authority.NeighborFiles...)
		}
		plan, gateErr := ops.BuildReviewCoverageMatrix(input)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, plan, gateErr)
	case "ack-preflight":
		payload, err := readEfficiencyJSON[ops.ReviewerPayload](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		if payload.ReviewID != "" && payload.ReviewID != authority.ExpectedReviewID ||
			payload.SubjectID != "" && payload.SubjectID != authority.SubjectID ||
			payload.CandidateHeadOrTreeOID != "" && payload.CandidateHeadOrTreeOID != authority.CandidateHeadOrTreeOID {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, errors.New("review payload identity mismatch"))
		}
		gateErr := ops.ValidateReviewerPayloadPreflight(context.Background(), opts.Workspace, ops.ReviewerExpectation{
			ReviewID: authority.ExpectedReviewID, SubjectID: authority.SubjectID, CandidateHeadOrTreeOID: authority.CandidateHeadOrTreeOID,
			AssignedRequiredPaths: authority.AssignedRequiredPaths, AllowedScopePaths: authority.AllowedScopePaths,
		}, payload)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{"status": "pass"}, gateErr)
	case "findings-yield":
		outcomes, err := readEfficiencyJSON[[]ops.ClassifiedFindingOutcome](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, ops.ComputeFindingsYield(outcomes), nil)
	default:
		writef(stderr, "mode must be tier-precedence, coverage-matrix, ack-preflight, or findings-yield\n")
		return 2
	}
}

func parseEfficiencyBool(raw string, defaultValue bool) bool {
	if raw == "" {
		return defaultValue
	}
	value, err := strconv.ParseBool(raw)
	if err != nil {
		return defaultValue
	}
	return value
}
