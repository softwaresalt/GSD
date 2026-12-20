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
	"os/user"
	"path"
	"path/filepath"
	"reflect"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/review"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/workflow"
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
			"--base", "--trusted-base-ref", "--repo-id", "--probe-status", "--loaded", "--healthy",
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
		case "--trusted-bootstrap":
			extra[arg] = "1"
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
	raw, _, err := safefs.ReadContainedReviewFile(workspace, rel, 1<<20)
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
		return efficiencyUsage(stdout, "cadence-check", "--mode plan-simulation --phase pre_approval --plan PATH --workspace PATH [--json]\n       gsd gate cadence-check --mode plan-simulation --phase pre_claim --plan PATH --shipment ID --trusted-base-ref REF --workspace PATH [--json]\n       gsd gate cadence-check --mode red-receipt --input PATH --workspace PATH [--json]")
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
		raw, _, readErr := safefs.ReadContainedReviewFile(opts.Workspace, planPath, 1<<20)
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
	trustedBaseRef := strings.TrimSpace(extra["--trusted-base-ref"])
	if trustedBaseRef == "" {
		writef(stderr, "pre_claim requires --trusted-base-ref\n")
		return 2
	}
	manifestPath, planID, planRevision, bindingErr := cadencePlanBinding(planRaw)
	if bindingErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, bindingErr)
	}
	trustedOID, trustedPlanRaw, trustedPlanPath, trustedManifestPath, trustedManifestRaw, trustedErr :=
		loadTrustedCadenceEvidence(opts.Workspace, trustedBaseRef, planPath)
	if trustedErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, trustedErr)
	}
	trustedPlanManifestPath, trustedPlanID, trustedPlanRevision, trustedBindingErr := cadencePlanBinding(trustedPlanRaw)
	if trustedBindingErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, trustedBindingErr)
	}
	normalizedPlanPath, planPathErr := efficiencyGitPath(planPath)
	if planPathErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, planPathErr)
	}
	normalizedManifestPath, manifestPathErr := efficiencyGitPath(manifestPath)
	if manifestPathErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, manifestPathErr)
	}
	if trustedPlanPath != normalizedPlanPath || trustedManifestPath != normalizedManifestPath ||
		trustedPlanID != planID || trustedPlanRevision != planRevision ||
		trustedPlanManifestPath != trustedManifestPath {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil,
			errors.New("CADENCE_HARVEST_PLAN_DRIFT: current plan binding differs from trusted base"))
	}
	_, trustedDigest, trustedPlanErr := gates.ParsePlanUnitCadenceGraph(trustedPlanRaw)
	if trustedPlanErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, trustedPlanErr)
	}
	if !strings.EqualFold(trustedDigest, digest) {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil,
			errors.New("CADENCE_APPROVAL_DIGEST_MISMATCH: current plan graph differs from trusted base"))
	}
	manifestRaw, _, readErr := safefs.ReadContainedReviewFile(opts.Workspace, manifestPath, 1<<20)
	if readErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("CADENCE_APPROVAL_DIGEST_MISSING: %w", readErr))
	}
	if err := compareTrustedCadenceManifest(manifestRaw, trustedManifestRaw); err != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, err)
	}
	harvested, harvestErr := loadHarvestedCadenceTasks(opts.Workspace, shipmentID)
	if harvestErr != nil {
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, harvestErr)
	}
	reconciled, reconcileErr := gates.ReconcileHarvestedCadenceGraph(plan, digest, gates.CadenceApprovalAttestation{
		PlanID: planID, PlanRevision: planRevision, ManifestPath: manifestPath, ManifestRaw: manifestRaw,
		TrustedBaseEstablished: true, TrustedBaseOID: trustedOID,
		TrustedManifestPath: trustedManifestPath, TrustedManifestRaw: trustedManifestRaw,
	}, harvested)
	return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{
		"status":                                "pass",
		"phase":                                 phase,
		"plan_graph_digest_sha256":              digest,
		"trusted_base_oid":                      trustedOID,
		"trusted_base_plan_graph_digest_sha256": trustedDigest,
		"result":                                reconciled,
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

func loadTrustedCadenceEvidence(workspace, ref, planPath string) (string, []byte, string, string, []byte, error) {
	ref = strings.TrimSpace(ref)
	if ref == "" || strings.HasPrefix(ref, "-") {
		return "", nil, "", "", nil, errors.New("trusted cadence base ref is invalid")
	}
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("resolve trusted cadence workspace: %w", err)
	}
	workspaceAbs, err = filepath.EvalSymlinks(workspaceAbs)
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("canonicalize trusted cadence workspace: %w", err)
	}
	top, err := suiteGovernanceGitOutput(workspaceAbs, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("trusted cadence base repository: %w", err)
	}
	topReal, err := filepath.EvalSymlinks(strings.TrimSpace(top))
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("canonicalize trusted cadence repository: %w", err)
	}
	workspaceInfo, workspaceErr := os.Stat(workspaceAbs)
	topInfo, topErr := os.Stat(topReal)
	if workspaceErr != nil || topErr != nil || !workspaceInfo.IsDir() || !os.SameFile(workspaceInfo, topInfo) {
		return "", nil, "", "", nil, errors.New("trusted cadence workspace must be the enclosing git root")
	}
	oid, err := suiteGovernanceGitOutput(workspaceAbs, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("resolve trusted cadence base: %w", err)
	}
	oid = strings.TrimSpace(oid)
	if !regexp.MustCompile(`^[0-9a-f]{40}([0-9a-f]{24})?$`).MatchString(strings.ToLower(oid)) {
		return "", nil, "", "", nil, errors.New("trusted cadence base did not resolve to a commit OID")
	}
	headOID, err := suiteGovernanceGitOutput(workspaceAbs, "rev-parse", "--verify", "HEAD^{commit}")
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("resolve cadence candidate HEAD: %w", err)
	}
	headOID = strings.TrimSpace(headOID)
	if strings.EqualFold(oid, headOID) {
		return "", nil, "", "", nil, errors.New("trusted cadence base resolves to candidate HEAD")
	}
	if err := verifyUntrustedBaseAnchor(workspaceAbs, oid); err != nil {
		return "", nil, "", "", nil, fmt.Errorf("trusted cadence base anchor: %w", err)
	}
	normalizedPlanPath, err := efficiencyGitPath(planPath)
	if err != nil {
		return "", nil, "", "", nil, err
	}
	planRawText, err := suiteGovernanceGitOutput(workspaceAbs, "show", oid+":"+normalizedPlanPath)
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("trusted cadence plan: %w", err)
	}
	planRaw := []byte(planRawText)
	manifestPath, _, _, err := cadencePlanBinding(planRaw)
	if err != nil {
		return "", nil, "", "", nil, err
	}
	manifestPath, err = efficiencyGitPath(manifestPath)
	if err != nil {
		return "", nil, "", "", nil, err
	}
	manifestText, err := suiteGovernanceGitOutput(workspaceAbs, "show", oid+":"+manifestPath)
	if err != nil {
		return "", nil, "", "", nil, fmt.Errorf("trusted cadence manifest: %w", err)
	}
	return oid, planRaw, normalizedPlanPath, manifestPath, []byte(manifestText), nil
}

func efficiencyGitPath(raw string) (string, error) {
	value := filepath.ToSlash(strings.TrimSpace(raw))
	clean := path.Clean(value)
	if value == "" || value == "." || clean != value || path.IsAbs(clean) ||
		clean == ".." || strings.HasPrefix(clean, "../") || filepath.IsAbs(raw) {
		return "", fmt.Errorf("invalid repository-relative path %q", raw)
	}
	return clean, nil
}

func compareTrustedCadenceManifest(candidateRaw, trustedRaw []byte) error {
	candidate, candidateQuarantine := review.NormalizeReviewManifest(candidateRaw)
	if candidateQuarantine != nil || review.ValidateCanonicalReviewManifest(candidate) != nil {
		return errors.New("CADENCE_APPROVAL_DIGEST_MISSING: current review manifest is invalid")
	}
	trusted, trustedQuarantine := review.NormalizeReviewManifest(trustedRaw)
	if trustedQuarantine != nil || review.ValidateCanonicalReviewManifest(trusted) != nil {
		return errors.New("CADENCE_APPROVAL_DIGEST_MISSING: trusted-base review manifest is invalid")
	}
	if !reflect.DeepEqual(candidate, trusted) {
		return errors.New("CADENCE_APPROVAL_DIGEST_MISMATCH: current review manifest differs from trusted base")
	}
	return nil
}

func loadHarvestedCadenceTasks(workspace, shipmentID string) ([]gates.TaskCadenceSpec, error) {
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
			ID           string    `yaml:"id"`
			ArtifactType string    `yaml:"artifact_type"`
			Title        string    `yaml:"title"`
			Dependencies []string  `yaml:"dependencies"`
			Labels       []string  `yaml:"labels"`
			CadenceMode  yaml.Node `yaml:"cadence_mode"`
			WaveIndex    yaml.Node `yaml:"wave_index"`
		}
		if err := yaml.Unmarshal(frontmatter, &item); err != nil {
			return nil, err
		}
		if item.ArtifactType != "task" {
			continue
		}
		unit, unitErr := extractHarvestedUnit(body)
		if unitErr != nil {
			return nil, unitErr
		}
		ordinal := 0
		if strings.HasPrefix(unit, "U") {
			ordinal, _ = strconv.Atoi(strings.TrimPrefix(unit, "U"))
		}
		tasks = append(tasks, gates.TaskCadenceSpec{
			UnitID: unit, TaskID: item.ID, ID: item.ID, ArtifactType: "task", Ordinal: ordinal,
			DependsOn: item.Dependencies,
			Surface:   extractHarvestedSurface(item.Labels),
		})
		spec := &tasks[len(tasks)-1]
		initialWave := harvestedYAMLScalar(item.WaveIndex)
		initialMode := gates.CadenceMode("")
		if rawMode := strings.ToLower(strings.TrimSpace(harvestedYAMLScalar(item.CadenceMode))); rawMode != "" {
			initialMode = gates.CadenceMode(rawMode)
			switch initialMode {
			case gates.CadencePerTaskFull, gates.CadenceWaveDeferred, gates.CadenceFinalOnly:
			default:
				return nil, fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has invalid cadence_mode %q", item.ID, rawMode)
			}
		}
		wave, mode, links, title, surface, extractErr := extractHarvestedCadence(
			body, item.ID, unit, initialWave, initialMode,
		)
		if extractErr != nil {
			return nil, extractErr
		}
		spec.Wave, spec.WaveIndex, spec.Mode, spec.CadenceMode, spec.OpenRed =
			wave, wave, mode, mode, links
		spec.Title = title
		if spec.Title == "" {
			spec.Title = item.Title
		}
		if surface != "" {
			spec.Surface = surface
		}
		for _, linkage := range spec.OpenRed {
			if linkage.GreenMakerTaskID != "" {
				spec.GreenMakers = append(spec.GreenMakers, linkage.GreenMakerTaskID)
			}
		}
		sort.Strings(spec.GreenMakers)
	}
	return tasks, nil
}

func readBacklogArtifact(workspace, itemID string) ([]byte, error) {
	if !regexp.MustCompile(`^[0-9]+(?:\.[0-9]+)*-(?:F|S|T|ST|DL)$`).MatchString(itemID) {
		return nil, fmt.Errorf("invalid backlog artifact ID %q", itemID)
	}
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog root: %w", err)
	}
	workspaceRoot, err := safefs.ResolveContainedPath(workspace, ".")
	if err != nil {
		return nil, fmt.Errorf("resolve workspace for backlog artifact: %w", err)
	}
	resolvedRoot, err := safefs.ResolveContainedPath(workspace, root)
	if err != nil {
		return nil, fmt.Errorf("resolve backlog artifact root: %w", err)
	}
	rootRel, err := filepath.Rel(workspaceRoot, resolvedRoot)
	if err != nil || rootRel == ".." || strings.HasPrefix(rootRel, ".."+string(filepath.Separator)) || filepath.IsAbs(rootRel) {
		return nil, errors.New("backlog root is outside the workspace")
	}
	relRoot := filepath.ToSlash(rootRel)
	candidates := []string{
		path.Join(relRoot, "queue", itemID+".md"),
		path.Join(relRoot, "archive", itemID+".md"),
	}
	found := ""
	for _, rel := range candidates {
		info, statErr := os.Lstat(filepath.Join(workspaceRoot, filepath.FromSlash(rel)))
		switch {
		case errors.Is(statErr, os.ErrNotExist):
			continue
		case statErr != nil:
			return nil, fmt.Errorf("stat backlog artifact %s: %w", itemID, statErr)
		case !info.Mode().IsRegular():
			return nil, fmt.Errorf("backlog artifact %s is not a regular file at %s", itemID, rel)
		case found != "":
			return nil, fmt.Errorf("backlog artifact %s is torn between queue and archive", itemID)
		default:
			found = rel
		}
	}
	if found == "" {
		return nil, fmt.Errorf("backlog artifact %s was not found", itemID)
	}
	raw, _, err := safefs.ReadContainedReviewFile(workspace, found, 1<<20)
	if err != nil {
		return nil, err
	}
	front, _, err := splitYAMLFrontmatter(raw)
	if err != nil {
		return nil, fmt.Errorf("backlog artifact %s: %w", itemID, err)
	}
	var identity struct {
		ID string `yaml:"id"`
	}
	if err := yaml.Unmarshal(front, &identity); err != nil {
		return nil, fmt.Errorf("backlog artifact %s frontmatter: %w", itemID, err)
	}
	if strings.TrimSpace(identity.ID) != itemID {
		return nil, fmt.Errorf("backlog artifact %s has torn frontmatter identity %q", itemID, identity.ID)
	}
	return raw, nil
}

var (
	harvestedCadenceLinkRE   = regexp.MustCompile(`(?i)\b([0-9]+(?:\.[0-9]+)?-T|U[0-9]+)\b\s*(?:->|→)\s*([0-9]+(?:\.[0-9]+)?-T|U[0-9]+)\b`)
	harvestedCadenceFieldRE  = regexp.MustCompile(`(?i)^\s*(?:[-*]\s*)?(?:\*\*)?(cadence(?:[\s_-]*mode)?|wave(?:[\s_-]*(?:index|phase))?)(?:\*\*)?\s*[:=]\s*(.*?)\s*$`)
	harvestedUnitHeadingRE   = regexp.MustCompile(`(?i)^\s*#{1,6}\s+(?:\x60)?(U[0-9]+)\b`)
	harvestedUnitDeclaredRE  = regexp.MustCompile(`(?i)\b(?:plan[\s_-]*unit|unit(?:[\s_-]*marker)?)\s*(?:[:=]\s*)?(?:\x60)?(U[0-9]+)\b`)
	harvestedTitleRE         = regexp.MustCompile(`(?i)^\s*(?:[-*]\s*)?(?:\*\*)?(?:task[\s_-]*)?title(?:\*\*)?\s*[:=]\s*(.*?)\s*$`)
	harvestedSurfaceFieldRE  = regexp.MustCompile(`(?i)^\s*(?:[-*]\s*)?(?:\*\*)?surface(?:[\s_-]*label)?(?:\*\*)?\s*[:=]\s*(.*?)\s*$`)
	harvestedSurfaceInlineRE = regexp.MustCompile(`(?i)\bharness-surface\s*:\s*([A-Za-z0-9_.-]+)`)
)

func extractHarvestedCadence(body []byte, taskID, unitID, initialWave string, initialMode gates.CadenceMode) (string, gates.CadenceMode, []gates.OpenRedAssertion, string, string, error) {
	wave := strings.TrimSpace(initialWave)
	mode := initialMode
	links := []gates.OpenRedAssertion{}
	title := ""
	surface := ""
	for _, line := range strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		lower := strings.ToLower(trimmed)
		if match := harvestedCadenceFieldRE.FindStringSubmatch(trimmed); len(match) == 3 {
			name := strings.ToLower(strings.NewReplacer("_", "", "-", "", " ", "").Replace(match[1]))
			value := harvestedMarkerValue(match[2])
			switch {
			case strings.HasPrefix(name, "cadence"):
				parsed := gates.CadenceMode(strings.ToLower(value))
				switch parsed {
				case gates.CadencePerTaskFull, gates.CadenceWaveDeferred, gates.CadenceFinalOnly:
				default:
					return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has invalid cadence marker %q", taskID, value)
				}
				if mode != "" && mode != parsed {
					return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has conflicting cadence markers", taskID)
				}
				mode = parsed
			case strings.HasPrefix(name, "wave"):
				if value == "" {
					return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has empty wave marker", taskID)
				}
				if wave != "" && !strings.EqualFold(wave, value) {
					return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has conflicting wave markers", taskID)
				}
				wave = value
			}
		}
		if match := harvestedTitleRE.FindStringSubmatch(trimmed); len(match) == 2 {
			parsed := harvestedMarkerValue(match[1])
			if parsed != "" {
				if title != "" && !strings.EqualFold(title, parsed) {
					return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has conflicting title markers", taskID)
				}
				title = parsed
			}
		}
		if match := harvestedSurfaceFieldRE.FindStringSubmatch(trimmed); len(match) == 2 {
			parsed := harvestedSurfaceIdentity(match[1])
			if parsed != "" {
				if surface != "" && !strings.EqualFold(surface, parsed) {
					return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has conflicting surface markers", taskID)
				}
				surface = parsed
			}
		} else if match := harvestedSurfaceInlineRE.FindStringSubmatch(trimmed); len(match) == 2 {
			parsed := "harness-surface:" + strings.ToLower(match[1])
			if surface != "" && !strings.EqualFold(surface, parsed) {
				return "", "", nil, "", "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: task %s has conflicting surface markers", taskID)
			}
			surface = parsed
		}
		if !strings.Contains(lower, "open_red") && !strings.Contains(lower, "wave_deferred") {
			continue
		}
		for _, match := range harvestedCadenceLinkRE.FindAllStringSubmatch(line, -1) {
			introduced := strings.TrimSpace(match[1])
			greenMaker := strings.TrimSpace(match[2])
			if !strings.EqualFold(introduced, taskID) && !strings.EqualFold(introduced, unitID) {
				continue
			}
			links = append(links, gates.OpenRedAssertion{
				IntroducedByTaskID: introduced,
				GreenMakerTaskID:   greenMaker,
				Mode:               gates.CadenceWaveDeferred,
				Kind:               "open_red",
			})
		}
	}
	sort.Slice(links, func(i, j int) bool {
		return links[i].IntroducedByTaskID+"\x00"+links[i].GreenMakerTaskID <
			links[j].IntroducedByTaskID+"\x00"+links[j].GreenMakerTaskID
	})
	return wave, mode, links, title, surface, nil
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

func extractHarvestedUnit(body []byte) (string, error) {
	seen := map[string]bool{}
	for _, line := range strings.Split(strings.ReplaceAll(string(body), "\r\n", "\n"), "\n") {
		for _, pattern := range []*regexp.Regexp{harvestedUnitHeadingRE, harvestedUnitDeclaredRE} {
			for _, match := range pattern.FindAllStringSubmatch(line, -1) {
				if len(match) == 2 {
					seen[strings.ToUpper(match[1])] = true
				}
			}
		}
	}
	if len(seen) > 1 {
		units := make([]string, 0, len(seen))
		for unit := range seen {
			units = append(units, unit)
		}
		sort.Strings(units)
		return "", fmt.Errorf("CADENCE_HARVEST_PLAN_DRIFT: ambiguous harvested unit markers: %s", strings.Join(units, ", "))
	}
	for unit := range seen {
		return unit, nil
	}
	return "", nil
}

func harvestedYAMLScalar(node yaml.Node) string {
	if node.Kind == yaml.ScalarNode {
		return strings.TrimSpace(node.Value)
	}
	return ""
}

func harvestedMarkerValue(value string) string {
	return strings.Trim(strings.TrimSpace(value), "`*'\" ")
}

func harvestedSurfaceIdentity(value string) string {
	value = strings.TrimSpace(harvestedMarkerValue(value))
	value = strings.TrimSpace(strings.TrimPrefix(strings.ToLower(value), "harness-surface:"))
	if value == "" {
		return ""
	}
	return "harness-surface:" + value
}

func extractHarvestedSurface(labels []string) string {
	for _, label := range labels {
		if strings.HasPrefix(strings.ToLower(strings.TrimSpace(label)), "harness-surface:") {
			return harvestedSurfaceIdentity(label)
		}
	}
	return ""
}

type suiteGovernanceCLIInput struct {
	Request                   *gates.SuiteGovernanceRequest `json:"request"`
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
		return efficiencyUsage(stdout, "suite-governance", "--input PATH --workspace PATH [--repo-id OWNER/REPO] [--base REF|--trusted-base-ref REF] [--json]")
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
	requiresSignedWaiver := input.Request.Waiver != nil ||
		len(input.Request.SkipFlags) > 0 || len(input.Request.BuildTags) > 0 ||
		input.Request.TimeoutSeconds > gates.DefaultCanonicalSuiteTimeoutSec
	trustedBaseRef := strings.TrimSpace(extra["--trusted-base-ref"])
	if trustedBaseRef == "" {
		trustedBaseRef = strings.TrimSpace(extra["--base"])
	}
	trust, trustErr := loadSuiteGovernanceTrust(
		opts.Workspace, extra["--repo-id"], trustedBaseRef,
		input.SuiteGovernancePubKeyHex, input.SuiteGovernancePolicyJSON,
	)
	if trustErr == nil {
		authority = trust
	} else if trustErr != nil && requiresSignedWaiver && os.Getenv("GSD_HOME") != "" {
		writef(stderr, "suite trust manifest refused: %v\n", trustErr)
	}
	if authority.TrustedBaseSource == "none" {
		immutable, immutableErr := loadImmutableSuiteGovernanceTrust(opts.Workspace, trustedBaseRef)
		switch {
		case immutableErr == nil:
			authority = immutable
		case trustedBaseRef != "":
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, immutableErr)
		}
	}
	if authority.TrustedBaseSource == "none" {
		if compiled, compiledErr := loadCompiledSuiteGovernanceTrust(input); compiledErr == nil {
			authority = compiled
		}
	}
	result, gateErr := gates.EvaluateSuiteGovernance(time.Now().UTC(), *input.Request, authority)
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
	if scopes["default"] <= 0 {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("compiled root trust default baseline is missing")
	}
	for scope, timeout := range scopes {
		if strings.TrimSpace(scope) == "" || timeout <= 0 {
			return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("compiled root trust baseline %q is invalid", scope)
		}
	}
	return gates.TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished: true, TrustedPubKey: ed25519.PublicKey(append([]byte(nil), pub...)),
		TrustedBaseCommitOID: "compiled-root-trust", TrustedBaseSource: "compiled_root_trust",
		ScopeBaselineTimeoutsSec: scopes, DefaultBaselineTimeoutSec: scopes["default"],
		ExpectedWaiverPubKeySHA256: gates.DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256,
	}, nil
}

func loadSuiteGovernanceTrust(workspace, expectedRepoID, trustedBaseRef, candidatePubKeyHex, candidatePolicyJSON string) (gates.TrustedSuiteGovernanceAuthority, error) {
	_ = candidatePubKeyHex
	_ = candidatePolicyJSON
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
	inside := func(root, candidate string) (bool, error) {
		rel, relErr := filepath.Rel(root, candidate)
		if relErr != nil {
			return false, fmt.Errorf("compare %q with %q: %w", root, candidate, relErr)
		}
		return rel == "." || rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator)), nil
	}
	manifestInWorkspace, err := inside(workspaceReal, manifestReal)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	if manifestInWorkspace {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trust manifest is inside the workspace")
	}
	gitRoot, gitErr := suiteGovernanceGitOutput(workspaceReal, "rev-parse", "--show-toplevel")
	if gitErr != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("trusted base requires a confined git repository: %w", gitErr)
	}
	rootReal, evalErr := filepath.EvalSymlinks(strings.TrimSpace(gitRoot))
	if evalErr != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("resolve enclosing git repository: %w", evalErr)
	}
	manifestInRepository, err := inside(rootReal, manifestReal)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	if manifestInRepository {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trust manifest is inside the enclosing git repository")
	}
	info, err := os.Lstat(manifestReal)
	if err != nil || !info.Mode().IsRegular() {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trust manifest is not a regular file")
	}
	if err := validateSuiteTrustManifestFile(info); err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	raw, err := os.ReadFile(manifestReal)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	verified, err := gates.VerifySignedOperatorTrustManifest(raw, gates.DefaultSuiteGovernanceRootTrust, expectedRepoID)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	if err := verifyUntrustedBaseAnchor(workspaceReal, verified.TrustedBaseOID); err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("signed suite trust base anchor: %w", err)
	}
	if trustedBaseRef != "" {
		oid, resolveErr := suiteGovernanceGitOutput(workspaceReal, "rev-parse", "--verify", "--end-of-options", trustedBaseRef+"^{commit}")
		if resolveErr != nil {
			return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("resolve suite trusted base ref: %w", resolveErr)
		}
		if strings.TrimSpace(oid) != verified.TrustedBaseOID {
			return gates.TrustedSuiteGovernanceAuthority{}, errors.New("suite trust: trusted base ref differs from signed manifest")
		}
	}
	candidateModified := false
	trustedConfigRaw, trustedErr := suiteGovernanceGitOutput(workspaceReal, "show", verified.TrustedBaseOID+":.gsd/config.yaml")
	currentConfig, currentErr := os.ReadFile(filepath.Join(workspaceReal, ".gsd", "config.yaml"))
	if trustedErr != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("trusted base config is unavailable: %w", trustedErr)
	}
	if currentErr != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("candidate config is unavailable: %w", currentErr)
	}
	var trustedConfigValues struct {
		Overrides struct {
			PublicKeyHex string `yaml:"suite_governance_pubkey_hex"`
			BaselineJSON string `yaml:"suite_governance_baseline_timeouts_json"`
		} `yaml:"overrides"`
	}
	if err := yaml.Unmarshal([]byte(trustedConfigRaw), &trustedConfigValues); err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("trusted base config YAML: %w", err)
	}
	policyJSON := strings.TrimSpace(trustedConfigValues.Overrides.BaselineJSON)
	if policyJSON == "" {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("signed suite trust baseline policy is unavailable")
	}
	policyDigest := sha256.Sum256([]byte(policyJSON))
	if !strings.EqualFold(hex.EncodeToString(policyDigest[:]), verified.BaselineTimeoutsSHA256) {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("suite trust baseline policy digest mismatch")
	}
	scopes, err := decodeEfficiencyJSON[map[string]int]([]byte(policyJSON))
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("signed suite trust baseline JSON: %w", err)
	}
	for scope, timeout := range scopes {
		if strings.TrimSpace(scope) == "" || timeout <= 0 {
			return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("signed suite trust baseline %q is invalid", scope)
		}
	}
	defaultBaseline := scopes["default"]
	if defaultBaseline < 0 {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("signed suite trust default baseline is invalid")
	}
	pubKeyHex := strings.TrimSpace(trustedConfigValues.Overrides.PublicKeyHex)
	if pubKeyHex != "" {
		pub, decodeErr := hex.DecodeString(pubKeyHex)
		if decodeErr != nil || len(pub) != ed25519.PublicKeySize {
			return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trusted base suite public key is invalid")
		}
		if !bytes.Equal(pub, verified.TrustedPubKey) {
			return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trusted base suite public key differs from signed manifest")
		}
	}
	candidateModified = !bytes.Equal([]byte(trustedConfigRaw), currentConfig)
	return gates.TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished: true, TrustedPubKey: verified.TrustedPubKey,
		RepositoryID: verified.RepoID, TrustManifestSHA256: verified.TrustManifestSHA256,
		TrustedBaseCommitOID: verified.TrustedBaseOID, TrustedBaseSource: "signed_operator_trust_manifest",
		ScopeBaselineTimeoutsSec:           scopes,
		DefaultBaselineTimeoutSec:          defaultBaseline,
		ExpectedWaiverPubKeySHA256:         verified.PubKeySHA256,
		CandidateBranchModifiedKeyOrPolicy: candidateModified,
	}, nil
}

type suiteGovernanceOverrideConfig struct {
	PublicKeyHex string `yaml:"suite_governance_pubkey_hex"`
	BaselineJSON string `yaml:"suite_governance_baseline_timeouts_json"`
}

func loadImmutableSuiteGovernanceTrust(workspace, trustedBaseRef string) (gates.TrustedSuiteGovernanceAuthority, error) {
	workspaceReal, err := efficiencyGitWorkspaceRoot(workspace)
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	ref := strings.TrimSpace(trustedBaseRef)
	if ref == "" {
		ref = "refs/remotes/origin/main"
	}
	oid, err := suiteGovernanceGitOutput(workspaceReal, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("resolve suite trusted base ref: %w", err)
	}
	oid = strings.TrimSpace(oid)
	if err := verifyUntrustedBaseAnchor(workspaceReal, oid); err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("suite trusted base anchor: %w", err)
	}
	trustedConfigRaw, err := suiteGovernanceGitOutput(workspaceReal, "show", oid+":.gsd/config.yaml")
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("trusted base config is unavailable: %w", err)
	}
	overrides, err := parseSuiteGovernanceOverrides([]byte(trustedConfigRaw))
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, err
	}
	policyJSON := strings.TrimSpace(overrides.BaselineJSON)
	if policyJSON == "" {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trusted base suite baseline policy is unavailable")
	}
	scopes, err := decodeEfficiencyJSON[map[string]int]([]byte(policyJSON))
	if err != nil {
		return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("trusted base suite baseline JSON: %w", err)
	}
	if len(scopes) == 0 {
		return gates.TrustedSuiteGovernanceAuthority{}, errors.New("trusted base suite baseline policy is empty")
	}
	for scope, timeout := range scopes {
		if strings.TrimSpace(scope) == "" || timeout <= 0 {
			return gates.TrustedSuiteGovernanceAuthority{}, fmt.Errorf("trusted base suite baseline %q is invalid", scope)
		}
	}
	currentConfig, currentErr := os.ReadFile(filepath.Join(workspaceReal, ".gsd", "config.yaml"))
	return gates.TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished:             true,
		TrustedBaseCommitOID:               oid,
		TrustedBaseSource:                  "immutable_base_ref",
		ScopeBaselineTimeoutsSec:           scopes,
		DefaultBaselineTimeoutSec:          scopes["default"],
		CandidateBranchModifiedKeyOrPolicy: currentErr != nil || !bytes.Equal([]byte(trustedConfigRaw), currentConfig),
	}, nil
}

func efficiencyGitWorkspaceRoot(workspace string) (string, error) {
	workspaceAbs, err := filepath.Abs(workspace)
	if err != nil {
		return "", fmt.Errorf("resolve workspace: %w", err)
	}
	workspaceReal, err := filepath.EvalSymlinks(workspaceAbs)
	if err != nil {
		return "", fmt.Errorf("canonicalize workspace: %w", err)
	}
	top, err := suiteGovernanceGitOutput(workspaceReal, "rev-parse", "--show-toplevel")
	if err != nil {
		return "", fmt.Errorf("confined git repository: %w", err)
	}
	topReal, err := filepath.EvalSymlinks(strings.TrimSpace(top))
	if err != nil {
		return "", fmt.Errorf("canonicalize git repository: %w", err)
	}
	workspaceInfo, workspaceErr := os.Stat(workspaceReal)
	topInfo, topErr := os.Stat(topReal)
	if workspaceErr != nil || topErr != nil || !workspaceInfo.IsDir() ||
		!os.SameFile(workspaceInfo, topInfo) {
		return "", errors.New("workspace must be the enclosing git root")
	}
	return workspaceReal, nil
}

func verifyUntrustedBaseAnchor(workspace, oid string) error {
	oid = strings.TrimSpace(oid)
	if !regexp.MustCompile(`^[0-9a-fA-F]{40}([0-9a-fA-F]{24})?$`).MatchString(oid) {
		return errors.New("trusted base did not resolve to a commit OID")
	}
	const mainRef = "refs/remotes/origin/main"
	mainOID, err := suiteGovernanceGitOutput(workspace, "rev-parse", "--verify", "--end-of-options", mainRef+"^{commit}")
	if err != nil {
		return fmt.Errorf("resolve %s: %w", mainRef, err)
	}
	mainOID = strings.TrimSpace(mainOID)
	if _, err := suiteGovernanceGitOutput(
		workspace, "merge-base", "--is-ancestor", oid, mainOID,
	); err != nil {
		return fmt.Errorf("trusted base OID %s is not an ancestor of %s: %w", oid, mainRef, err)
	}
	headOID, err := suiteGovernanceGitOutput(
		workspace, "rev-parse", "--verify", "--end-of-options", "HEAD^{commit}",
	)
	if err != nil {
		return fmt.Errorf("resolve candidate HEAD: %w", err)
	}
	headOID = strings.TrimSpace(headOID)
	if _, err := suiteGovernanceGitOutput(
		workspace, "merge-base", "--is-ancestor", oid, headOID,
	); err != nil {
		return fmt.Errorf("trusted base OID %s is not an ancestor of candidate HEAD %s: %w", oid, headOID, err)
	}
	trustedConfig, err := suiteGovernanceGitOutput(workspace, "show", oid+":.gsd/config.yaml")
	if err != nil {
		return fmt.Errorf("trusted base .gsd/config.yaml is unavailable: %w", err)
	}
	mainConfig, err := suiteGovernanceGitOutput(workspace, "show", mainOID+":.gsd/config.yaml")
	if err != nil {
		return fmt.Errorf("origin/main .gsd/config.yaml is unavailable: %w", err)
	}
	trustedAnchor, err := parseSuiteGovernanceAnchorConfig([]byte(trustedConfig))
	if err != nil {
		return err
	}
	mainAnchor, err := parseSuiteGovernanceAnchorConfig([]byte(mainConfig))
	if err != nil {
		return err
	}
	if trustedAnchor.Overrides != mainAnchor.Overrides ||
		trustedAnchor.Docs.Root != mainAnchor.Docs.Root ||
		trustedAnchor.Docs.Subdirectories.Closure != mainAnchor.Docs.Subdirectories.Closure ||
		trustedAnchor.Backlog.Directory != mainAnchor.Backlog.Directory {
		return errors.New("trusted base config rotation differs from refs/remotes/origin/main")
	}
	return nil
}

type suiteGovernanceAnchorConfig struct {
	Overrides suiteGovernanceOverrideConfig `yaml:"overrides"`
	Docs      struct {
		Root           string `yaml:"root"`
		Subdirectories struct {
			Closure string `yaml:"closure"`
		} `yaml:"subdirectories"`
	} `yaml:"docs"`
	Backlog struct {
		Directory string `yaml:"directory"`
	} `yaml:"backlog"`
}

func parseSuiteGovernanceAnchorConfig(raw []byte) (suiteGovernanceAnchorConfig, error) {
	var config suiteGovernanceAnchorConfig
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return suiteGovernanceAnchorConfig{}, fmt.Errorf("trusted base config YAML: %w", err)
	}
	config.Overrides.PublicKeyHex = strings.TrimSpace(config.Overrides.PublicKeyHex)
	config.Overrides.BaselineJSON = strings.TrimSpace(config.Overrides.BaselineJSON)
	config.Docs.Root = strings.TrimSpace(config.Docs.Root)
	config.Docs.Subdirectories.Closure = strings.TrimSpace(config.Docs.Subdirectories.Closure)
	config.Backlog.Directory = strings.TrimSpace(config.Backlog.Directory)
	return config, nil
}

func parseSuiteGovernanceOverrides(raw []byte) (suiteGovernanceOverrideConfig, error) {
	config, err := parseSuiteGovernanceAnchorConfig(raw)
	if err != nil {
		return suiteGovernanceOverrideConfig{}, err
	}
	return config.Overrides, nil
}

func loadImmutableReviewProseRoots(workspace, baseRef string, bootstrap ...bool) (review.ReviewProseRootConfig, error) {
	trustedBootstrap := len(bootstrap) > 0 && bootstrap[0]
	workspaceReal, err := efficiencyGitWorkspaceRoot(workspace)
	if err != nil {
		if !trustedBootstrap {
			return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted roots require a confined git workspace or --trusted-bootstrap: %w", err)
		}
		if top, gitErr := suiteGovernanceGitOutput(workspace, "rev-parse", "--show-toplevel"); gitErr == nil && strings.TrimSpace(top) != "" {
			return review.ReviewProseRootConfig{}, err
		}
		roots, fallbackErr := review.ConservativeReviewProseRoots(workspace)
		if fallbackErr != nil {
			return review.ReviewProseRootConfig{}, fallbackErr
		}
		return roots, nil
	}

	ref := strings.TrimSpace(baseRef)
	const mainRef = "refs/remotes/origin/main"
	mainOID, mainErr := suiteGovernanceGitOutput(
		workspaceReal, "rev-parse", "--verify", "--end-of-options", mainRef+"^{commit}",
	)
	if mainErr != nil {
		if !trustedBootstrap {
			return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted base requires %s or an explicit authenticated --base with --trusted-bootstrap: %w", mainRef, mainErr)
		}
		if ref == "" {
			return review.ConservativeReviewProseRoots(workspaceReal)
		}
		oid, resolveErr := resolveReviewBootstrapBase(workspaceReal, ref)
		if resolveErr != nil {
			return review.ReviewProseRootConfig{}, resolveErr
		}
		raw, exists, configErr := readReviewBaseConfig(workspaceReal, oid)
		if configErr != nil {
			return review.ReviewProseRootConfig{}, configErr
		}
		if !exists {
			return review.ConservativeReviewProseRoots(workspaceReal)
		}
		return parseImmutableReviewProseRoots(workspaceReal, raw)
	}

	if ref == "" {
		ref = mainRef
	}
	oid, err := suiteGovernanceGitOutput(workspaceReal, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}")
	if err != nil {
		return review.ReviewProseRootConfig{}, fmt.Errorf("resolve review trusted base: %w", err)
	}
	oid = strings.TrimSpace(oid)
	_, mainConfigExists, configErr := readReviewBaseConfig(workspaceReal, strings.TrimSpace(mainOID))
	if configErr != nil {
		return review.ReviewProseRootConfig{}, configErr
	}
	if !mainConfigExists {
		if !trustedBootstrap {
			return review.ReviewProseRootConfig{}, errors.New("review trusted base .gsd/config.yaml is unavailable; pass --trusted-bootstrap for an explicit first-harness bootstrap")
		}
		return review.ConservativeReviewProseRoots(workspaceReal)
	}
	if err := verifyUntrustedBaseAnchor(workspaceReal, oid); err != nil {
		return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted base anchor: %w", err)
	}
	raw, exists, err := readReviewBaseConfig(workspaceReal, oid)
	if err != nil {
		return review.ReviewProseRootConfig{}, err
	}
	if !exists {
		return review.ReviewProseRootConfig{}, errors.New("review trusted base config is unavailable")
	}
	return parseImmutableReviewProseRoots(workspaceReal, raw)
}

func resolveReviewBootstrapBase(workspace, ref string) (string, error) {
	commitOID, commitErr := suiteGovernanceGitOutput(
		workspace, "rev-parse", "--verify", "--end-of-options", ref+"^{commit}",
	)
	if commitErr == nil {
		return strings.TrimSpace(commitOID), nil
	}
	treeOID, treeErr := suiteGovernanceGitOutput(
		workspace, "rev-parse", "--verify", "--end-of-options", ref+"^{tree}",
	)
	if treeErr == nil {
		return strings.TrimSpace(treeOID), nil
	}
	return "", fmt.Errorf("resolve authenticated review bootstrap base %q: commit: %v; tree: %w", ref, commitErr, treeErr)
}

func readReviewBaseConfig(workspace, oid string) ([]byte, bool, error) {
	spec := strings.TrimSpace(oid) + ":.gsd/config.yaml"
	if _, err := suiteGovernanceGitOutput(workspace, "cat-file", "-e", spec); err != nil {
		return nil, false, nil
	}
	raw, err := suiteGovernanceGitOutput(workspace, "show", spec)
	if err != nil {
		return nil, false, fmt.Errorf("read review trusted base config %s: %w", spec, err)
	}
	return []byte(raw), true, nil
}

func parseImmutableReviewProseRoots(workspace string, raw []byte) (review.ReviewProseRootConfig, error) {
	var config struct {
		Docs struct {
			Root           string `yaml:"root"`
			Subdirectories struct {
				Closure string `yaml:"closure"`
			} `yaml:"subdirectories"`
		} `yaml:"docs"`
		Backlog struct {
			Directory string `yaml:"directory"`
		} `yaml:"backlog"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted base config YAML: %w", err)
	}
	if config.Docs.Root == "" {
		config.Docs.Root = "docs"
	}
	if config.Docs.Subdirectories.Closure == "" {
		config.Docs.Subdirectories.Closure = "closure"
	}
	docsRoot, err := efficiencyGitPath(config.Docs.Root)
	if err != nil {
		return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted base docs.root: %w", err)
	}
	closureSubdir, err := efficiencyGitPath(config.Docs.Subdirectories.Closure)
	if err != nil {
		return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted base docs.subdirectories.closure: %w", err)
	}
	closureRoot := path.Join(docsRoot, closureSubdir)
	roots := review.ReviewProseRootConfig{
		WorkspaceRoot:       workspace,
		DocsRoot:            docsRoot,
		DocsClosureSubdir:   closureSubdir,
		ClosureSubdir:       closureSubdir,
		DocsClosureRoot:     closureRoot,
		ClosureRoot:         closureRoot,
		ClosureEvidenceRoot: path.Join(closureRoot, "evidence"),
	}
	if config.Backlog.Directory != "" {
		backlogRoot, err := efficiencyGitPath(config.Backlog.Directory)
		if err != nil {
			return review.ReviewProseRootConfig{}, fmt.Errorf("review trusted base backlog.directory: %w", err)
		}
		roots.BacklogDirectory = backlogRoot
		roots.BacklogRoots = []string{backlogRoot}
	} else {
		roots.BacklogRoots = []string{".backlog", ".backlogit"}
		roots.LegacyBacklogRoots = []string{".backlogit"}
	}
	return roots, nil
}

func validateSuiteTrustManifestFile(info os.FileInfo) error {
	if info == nil || !info.Mode().IsRegular() {
		return errors.New("trust manifest is not a regular file")
	}
	if runtime.GOOS == "windows" {
		return nil
	}
	if info.Mode().Perm() != 0o600 {
		return errors.New("trust manifest permissions are not private 0600")
	}
	current, err := user.Current()
	if err != nil {
		return fmt.Errorf("resolve current owner for trust manifest: %w", err)
	}
	uid, err := strconv.ParseUint(current.Uid, 10, 64)
	if err != nil {
		return fmt.Errorf("parse current owner for trust manifest: %w", err)
	}
	value := reflect.ValueOf(info.Sys())
	for value.IsValid() && value.Kind() == reflect.Pointer {
		value = value.Elem()
	}
	if !value.IsValid() || value.Kind() != reflect.Struct {
		return errors.New("trust manifest ownership is unavailable")
	}
	ownerField := value.FieldByName("Uid")
	if !ownerField.IsValid() ||
		ownerField.Kind() < reflect.Uint || ownerField.Kind() > reflect.Uint64 ||
		ownerField.Uint() != uid {
		return errors.New("trust manifest ownership is unavailable or does not match the current user")
	}
	return nil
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
		return efficiencyUsage(stdout, "capability-reuse", "--mode probe-or-reuse|evaluate-search|verify-trace --session-id ID --phase ID --index-token TOKEN --surface ID [--probe-status pass|healthy] --workspace PATH [--json]\nCold probes execute the named workspace-local .bin executable with a bounded --help invocation; health flags cannot manufacture a probe")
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
		for _, flag := range []string{"--loaded", "--healthy"} {
			if _, supplied := extra[flag]; supplied {
				writef(stderr, "%s is not accepted by probe-or-reuse; live probe state cannot be caller-manufactured\n", flag)
				return 2
			}
		}
		if opts.Input != "" {
			writef(stderr, "probe-or-reuse cannot replace a durable probe with --input\n")
			return 2
		}
		projection, reused, probeErr := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(ctx context.Context) (ops.SurfaceHealthSnapshot, error) {
			return ops.ProbeWorkspaceLocalCapability(ctx, opts.Workspace, req.ToolSurface, extra["--probe-status"])
		})
		payload := map[string]any{"status": "pass", "reused": reused, "projection": projection}
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, payload, probeErr)
	case "evaluate-search":
		for _, flag := range []string{"--loaded", "--healthy"} {
			if _, supplied := extra[flag]; supplied {
				writef(stderr, "%s is not accepted; availability must come from an authenticated durable probe\n", flag)
				return 2
			}
		}
		input := ops.DynamicToolSearchRequest{CapabilityProbeRequest: req}
		if opts.Input != "" {
			decoded, readErr := readEfficiencyJSON[ops.DynamicToolSearchRequest](opts.Workspace, opts.Input)
			if readErr != nil {
				writef(stderr, "%v\n", readErr)
				return 2
			}
			input = decoded
			input.WorkspaceRoot = opts.Workspace
			if input.LoadedInSession || input.ToolAvailable {
				writef(stderr, "evaluate-search input cannot self-declare loaded or healthy capability state\n")
				return 2
			}
		} else {
			input.DynamicSearchHits, _ = strconv.Atoi(extra["--dynamic-search-hits"])
			input.RebindRequested = parseEfficiencyBool(extra["--rebind-requested"], false)
		}
		input.CapabilityProbeRequest = req
		projection, reused, probeErr := cache.ProbeOrReuseCapabilitySurface(context.Background(), req, func(ctx context.Context) (ops.SurfaceHealthSnapshot, error) {
			return ops.ProbeWorkspaceLocalCapability(ctx, opts.Workspace, req.ToolSurface, extra["--probe-status"])
		})
		if probeErr != nil {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, probeErr)
		}
		input.LoadedInSession = projection.Health.LoadedInSession
		input.ToolAvailable = projection.Health.Healthy
		verdict, verdictErr := cache.EvaluateAndRecordDynamicToolSearch(context.Background(), input)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{"status": "pass", "reused": reused, "verdict": verdict}, verdictErr)
	case "verify-trace":
		trace, traceErr := cache.ReadCapabilityTrace(context.Background())
		if traceErr != nil {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("durable capability trace: %w", traceErr))
		}
		if len(trace) == 0 || !capabilityTraceBindsRequest(trace, req) {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, errors.New("durable capability trace is missing a successful probe for the requested candidate, session, phase, surface, and freshness token"))
		}
		if opts.Input != "" {
			expected, readErr := readEfficiencyJSON[[]ops.CapabilityProbeEvent](opts.Workspace, opts.Input)
			if readErr != nil {
				return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, readErr)
			}
			if !reflect.DeepEqual(expected, trace) {
				return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, errors.New("proposed capability trace does not match the durable run trace"))
			}
		}
		report, verifyErr := ops.VerifyPhaseCapabilityTrace(trace)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, report, verifyErr)
	default:
		writef(stderr, "mode must be probe-or-reuse, evaluate-search, or verify-trace\n")
		return 2
	}
}

func capabilityTraceBindsRequest(trace []ops.CapabilityProbeEvent, req ops.CapabilityProbeRequest) bool {
	for _, event := range trace {
		if event.LiveProbe && !event.Reused &&
			event.SessionID == req.SessionID &&
			event.PhaseID == req.PhaseID &&
			event.ToolSurface == req.ToolSurface &&
			event.IndexFreshnessToken == req.IndexFreshnessToken &&
			strings.TrimSpace(event.ProbeMarker) != "" {
			return true
		}
	}
	return false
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
	SubjectID              string                               `json:"subject_id"`
	CandidateHeadOrTreeOID string                               `json:"candidate_head_or_tree_oid"`
	Cycle                  int                                  `json:"cycle"`
	ExpectedReviewID       string                               `json:"expected_review_id"`
	PriorCompletedAttempts []review.PriorCompletedReviewAttempt `json:"prior_completed_attempts,omitempty"`
	ChangedFiles           []string                             `json:"changed_files,omitempty"`
	NeighborFiles          []string                             `json:"neighbor_files,omitempty"`
	AssignedRequiredPaths  []string                             `json:"assigned_required_paths,omitempty"`
	DeletedPaths           []string                             `json:"deleted_paths,omitempty"`
	AllowedScopePaths      []string                             `json:"allowed_scope_paths,omitempty"`
	ModelRoutes            []review.ReviewModelRoute            `json:"model_routes,omitempty"`
	DeclaredDegradation    bool                                 `json:"declared_degradation,omitempty"`
	Cycle1Proof            *review.ReviewCycle1Proof            `json:"cycle1_proof,omitempty"`
	DocsOnlyTierB          bool                                 `json:"docs_only_tier_b,omitempty"`
}

func runGateReviewGovernance(args []string, stdout, stderr io.Writer) int {
	opts, extra, err := parseEfficiencyArgs(args)
	if err != nil {
		writef(stderr, "%v\n", err)
		return 2
	}
	if extra["help"] != "" {
		return efficiencyUsage(stdout, "review-governance", "--mode tier-precedence|coverage-matrix|ack-preflight|findings-yield --context-file PATH --input PATH --workspace PATH [--base REF] [--trusted-bootstrap] [--json]")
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
	proseRoots, rootsErr := loadImmutableReviewProseRoots(
		opts.Workspace, extra["--base"], extra["--trusted-bootstrap"] != "",
	)
	if rootsErr != nil {
		writef(stderr, "%v\n", rootsErr)
		return 2
	}
	switch opts.Mode {
	case "tier-precedence":
		input, err := readEfficiencyJSON[review.TieredReviewEvaluationInput](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		if input.SubjectID != "" && input.SubjectID != authority.SubjectID {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("review subject mismatch"))
		}
		if !reflect.DeepEqual(input.ProseRoots, review.ReviewProseRootConfig{}) {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, errors.New("review prose roots must come from workspace configuration, not reviewer input"))
		}
		input.ProseRoots = proseRoots
		input.SubjectID = authority.SubjectID
		input.Cycle = authority.Cycle
		input.PriorCompletedAttempts = authority.PriorCompletedAttempts
		decision, gateErr := review.EvaluateTieredReviewPrecedence(input)
		code := efficiencyJSONOrText(stdout, stderr, opts.JSON, decision, gateErr)
		if code == 0 && decision.Outcome == "BLOCKED" {
			return 1
		}
		return code
	case "coverage-matrix":
		input, err := readEfficiencyJSON[review.ReviewCoverageRequest](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		input.Cycle = authority.Cycle
		input.ChangedSincePriorCycle = authority.ChangedFiles
		input.NeighborFiles = authority.NeighborFiles
		input.CallerAuthorityModelRoutes = append([]review.ReviewModelRoute(nil), authority.ModelRoutes...)
		input.CallerAuthorityDegradation = authority.DeclaredDegradation
		input.CallerAuthorityCycle1Proof = authority.Cycle1Proof
		input.CallerAuthorityDocsOnlyTierB = authority.DocsOnlyTierB
		input.CallerAuthoritySubjectID = authority.SubjectID
		input.CallerAuthorityCandidateHead = authority.CandidateHeadOrTreeOID
		input.ProseRoots = proseRoots
		if input.CallerAuthorityDocsOnlyTierB {
			baseRef := strings.TrimSpace(extra["--base"])
			if baseRef == "" {
				baseRef = "refs/remotes/origin/main"
			}
			baseOID, baseErr := workflow.ResolveCommit(context.Background(), opts.Workspace, baseRef)
			if baseErr != nil {
				return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("resolve docs-only Tier B base: %w", baseErr))
			}
			verified, verifyErr := reviewCandidateDocsOnlyTierB(
				context.Background(),
				opts.Workspace,
				baseOID,
				authority.CandidateHeadOrTreeOID,
				authority.ChangedFiles,
				proseRoots,
			)
			if verifyErr != nil {
				return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, fmt.Errorf("verify docs-only Tier B authority: %w", verifyErr))
			}
			if !verified {
				return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, errors.New("docs-only Tier B authority does not match the bound committed candidate"))
			}
		}
		if len(input.ChangedFiles) == 0 {
			input.ChangedFiles = append(append([]string(nil), authority.ChangedFiles...), authority.NeighborFiles...)
		}
		plan, gateErr := review.BuildReviewCoverageMatrix(input)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, plan, gateErr)
	case "ack-preflight":
		payload, err := readEfficiencyJSON[review.ReviewerPayload](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		if payload.ReviewID != "" && payload.ReviewID != authority.ExpectedReviewID ||
			payload.SubjectID != "" && payload.SubjectID != authority.SubjectID ||
			payload.CandidateHeadOrTreeOID != "" && payload.CandidateHeadOrTreeOID != authority.CandidateHeadOrTreeOID {
			return efficiencyJSONOrText(stdout, stderr, opts.JSON, nil, errors.New("review payload identity mismatch"))
		}
		gateErr := review.ValidateReviewerPayloadPreflight(context.Background(), opts.Workspace, review.ReviewerExpectation{
			ReviewID: authority.ExpectedReviewID, SubjectID: authority.SubjectID, CandidateHeadOrTreeOID: authority.CandidateHeadOrTreeOID,
			AssignedRequiredPaths: authority.AssignedRequiredPaths, DeletedPaths: authority.DeletedPaths, AllowedScopePaths: authority.AllowedScopePaths,
		}, payload)
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, map[string]any{"status": "pass"}, gateErr)
	case "findings-yield":
		outcomes, err := readEfficiencyJSON[[]review.ClassifiedFindingOutcome](opts.Workspace, opts.Input)
		if err != nil {
			writef(stderr, "%v\n", err)
			return 2
		}
		return efficiencyJSONOrText(stdout, stderr, opts.JSON, review.ComputeFindingsYield(outcomes), nil)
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
