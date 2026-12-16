package gates

import (
	"bufio"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/review"
	"gopkg.in/yaml.v3"
)

// CadenceCompatSchemaVersion identifies the cadence compatibility contract.
const CadenceCompatSchemaVersion = "1.0.0"

// CadenceLifecyclePhase identifies the point at which cadence is evaluated.
type CadenceLifecyclePhase string

// Cadence lifecycle phases.
const (
	CadencePhasePreApproval CadenceLifecyclePhase = "pre_approval"
	CadencePhasePreClaim    CadenceLifecyclePhase = "pre_claim"
)

// CadenceMode controls when a task's complete verification gate is required.
type CadenceMode string

// Cadence execution modes.
const (
	CadencePerTaskFull  CadenceMode = "per_task_full"
	CadenceWaveDeferred CadenceMode = "wave_deferred"
	CadenceFinalOnly    CadenceMode = "final_only"
)

// OpenRedAssertion records a deliberately deferred RED-to-GREEN transition.
type OpenRedAssertion struct {
	AssertionID        string      `json:"assertion_id,omitempty"`
	IntroducedByTaskID string      `json:"introduced_by_task_id"`
	GreenMakerTaskID   string      `json:"green_maker_task_id"`
	Kind               string      `json:"kind,omitempty"`
	Mode               CadenceMode `json:"mode,omitempty"`
	Closed             bool        `json:"closed,omitempty"`
}

// TaskCadenceSpec describes one plan or harvested-task cadence node.
type TaskCadenceSpec struct {
	UnitID               string             `json:"unit_id,omitempty"`
	TaskID               string             `json:"task_id,omitempty"`
	ID                   string             `json:"id,omitempty"`
	ArtifactType         string             `json:"artifact_type,omitempty"`
	Title                string             `json:"title,omitempty"`
	Surface              string             `json:"surface,omitempty"`
	Wave                 string             `json:"wave,omitempty"`
	WaveIndex            string             `json:"wave_index,omitempty"`
	Mode                 CadenceMode        `json:"mode,omitempty"`
	Cadence              CadenceMode        `json:"cadence,omitempty"`
	CadenceMode          CadenceMode        `json:"cadence_mode,omitempty"`
	Ordinal              int                `json:"ordinal,omitempty"`
	DependsOn            []string           `json:"depends_on,omitempty"`
	Dependencies         []string           `json:"dependencies,omitempty"`
	IntroducedByTaskID   string             `json:"introduced_by_task_id,omitempty"`
	IntroducedBy         string             `json:"introduced_by,omitempty"`
	GreenMakerTaskID     string             `json:"green_maker_task_id,omitempty"`
	GreenMaker           string             `json:"green_maker,omitempty"`
	GreenMakers          []string           `json:"green_makers,omitempty"`
	OpenRed              []OpenRedAssertion `json:"open_red,omitempty"`
	OpenRedAssertions    []OpenRedAssertion `json:"open_red_assertions,omitempty"`
	FinalFullSuite       bool               `json:"final_full_suite,omitempty"`
	Verified             bool               `json:"verified,omitempty"`
	FullSuiteRequired    bool               `json:"full_suite_required,omitempty"`
	FullSuiteVerified    bool               `json:"full_suite_verified,omitempty"`
	CompletionOrderIndex int                `json:"completion_order_index,omitempty"`
}

// RedReceiptProof contains the native output used to prove a RED run.
type RedReceiptProof struct {
	RawStdout                  []byte   `json:"raw_stdout"`
	RawStderr                  []byte   `json:"raw_stderr,omitempty"`
	ExpectedRosterAssertionIDs []string `json:"expected_roster_assertion_ids"`
	ExitCode                   int      `json:"exit_code"`
	SyntheticOverride          bool     `json:"synthetic_override,omitempty"`
	SyntheticOverrideObserved  bool     `json:"synthetic_override_observed,omitempty"`
	RanTestsCount              int      `json:"ran_tests_count,omitempty"`
}

// CadenceSimulationInput is the plan graph supplied to cadence evaluation.
type CadenceSimulationInput struct {
	SchemaVersion         string                `json:"schema_version,omitempty"`
	PlanID                string                `json:"plan_id,omitempty"`
	PlanPath              string                `json:"plan_path,omitempty"`
	PlanRevision          int                   `json:"plan_revision,omitempty"`
	Phase                 CadenceLifecyclePhase `json:"phase,omitempty"`
	Tasks                 []TaskCadenceSpec     `json:"tasks,omitempty"`
	Units                 []TaskCadenceSpec     `json:"units,omitempty"`
	PlanGraphDigestSHA256 string                `json:"plan_graph_digest_sha256,omitempty"`
	FinalFullSuite        bool                  `json:"final_full_suite,omitempty"`
}

// CadenceApprovalAttestation binds a pre-claim harvest to reviewed plan evidence.
type CadenceApprovalAttestation struct {
	PlanID                 string `json:"plan_id"`
	PlanRevision           int    `json:"plan_revision"`
	ManifestRaw            []byte `json:"manifest_raw,omitempty"`
	ReviewManifestRaw      []byte `json:"review_manifest_raw,omitempty"`
	ManifestPath           string `json:"manifest_path,omitempty"`
	RecomputedDigest       string `json:"recomputed_digest,omitempty"`
	PlanGraphDigestSHA256  string `json:"plan_graph_digest_sha256,omitempty"`
	TrustedBaseEstablished bool   `json:"trusted_base_established,omitempty"`
	TrustedBaseOID         string `json:"trusted_base_oid,omitempty"`
	TrustedManifestPath    string `json:"trusted_manifest_path,omitempty"`
	TrustedManifestRaw     []byte `json:"trusted_manifest_raw,omitempty"`
}

// CadenceViolation describes one refused cadence relationship.
type CadenceViolation struct {
	Code               string `json:"code"`
	Message            string `json:"message"`
	UnitID             string `json:"unit_id,omitempty"`
	TaskID             string `json:"task_id,omitempty"`
	IntroducedByTaskID string `json:"introduced_by_task_id,omitempty"`
	GreenMakerTaskID   string `json:"green_maker_task_id,omitempty"`
}

// CadenceSimulationResult is the outcome of a cadence evaluation.
type CadenceSimulationResult struct {
	Valid                 bool                  `json:"valid"`
	Passed                bool                  `json:"passed,omitempty"`
	Phase                 CadenceLifecyclePhase `json:"phase,omitempty"`
	PlanGraphDigestSHA256 string                `json:"plan_graph_digest_sha256,omitempty"`
	TasksEvaluated        int                   `json:"tasks_evaluated,omitempty"`
	Violations            []CadenceViolation    `json:"violations,omitempty"`
	RanTestsCount         int                   `json:"ran_tests_count,omitempty"`
}

// ErrVacuousRedReceipt identifies a receipt with no real runner execution.
var ErrVacuousRedReceipt = errors.New("RED_RECEIPT_VACUOUS")

var (
	planUnitHeadingRE    = regexp.MustCompile(`(?m)^###[ \t]+(?:\x60)?U([0-9]+)(?:\x60)?[ \t]+\(([^)\n]+)\)[ \t]*:[ \t]*([^\r\n]*)[ \t]*$`)
	planUnitAnyRE        = regexp.MustCompile(`(?m)^#{1,6}[ \t]+(?:\x60)?U([0-9]+)(?:\x60)?[ \t]+\(([^)\n]+)\)[ \t]*:[ \t]*([^\r\n]*)[ \t]*$`)
	planUnitBoundaryRE   = regexp.MustCompile(`(?m)^(?:---[ \t]*$|#{1,3}[ \t]+)`)
	taskIDRE             = regexp.MustCompile(`(?i)\b[0-9]+(?:\.[0-9]+)?-(?:T|F|S|C|D)\b`)
	unitIDRE             = regexp.MustCompile(`(?i)\bU[0-9]+\b`)
	cadenceLinkRE        = regexp.MustCompile(`(?i)(?:IntroducedByTaskID|IntroducedBy)\s*:\s*([^,\s)` + "`" + `]+)\s*(?:->|→|to)\s*(?:GreenMakerTaskID|GreenMaker)\s*:\s*([^,\s)` + "`" + `]+)`)
	plainLinkRE          = regexp.MustCompile(`(?i)\b([0-9]+(?:\.[0-9]+)?-T|U[0-9]+)\b\s*(?:->|→)\s*([0-9]+(?:\.[0-9]+)?-T|U[0-9]+)\b`)
	manifestDigestRE     = regexp.MustCompile(`(?i)plan_graph_digest_sha256\s*:\s*([0-9a-f]{64})`)
	manifestTokenRE      = regexp.MustCompile(`(?i)plan_graph_digest_sha256\s*:`)
	runTextRE            = regexp.MustCompile(`^=== RUN\s+(.+?)\s*$`)
	failTextRE           = regexp.MustCompile(`^(?:\s*)--- FAIL:\s+(.+?)\s+\(`)
	hexDigestRE          = regexp.MustCompile(`^[0-9a-f]{64}$`)
	planDependsOnRE      = regexp.MustCompile(`(?i)^\s*(?:\*|-)?\s*(?:\*\*)?depends on(?:\*\*)?\s*:\s*(.*?)\s*$`)
	planDependencyPairRE = regexp.MustCompile("(?i)" + "`" + `?(U[0-9]+)` + "`" + `?\s+\(\s*` + "`" + `?[0-9]+(?:\.[0-9]+)?-T` + "`" + `?\s*\)`)
	planCadenceRE        = regexp.MustCompile(`(?i)^\s*(?:\*|-)?\s*(?:\*\*)?cadence(?:\*\*)?\s*:\s*` + "`" + `?([a-z_]+)` + "`" + `?`)
	planLinkageRE        = regexp.MustCompile(`(?i)^\s*(?:\*|-)?\s*(?:\*\*)?cadence linkage(?:\*\*)?\s*:`)
)

type digestCadenceTask struct {
	Ordinal     int             `json:"ordinal"`
	UnitID      string          `json:"unit_id"`
	TaskID      string          `json:"task_id"`
	Wave        string          `json:"wave"`
	Mode        CadenceMode     `json:"mode"`
	DependsOn   []string        `json:"depends_on"`
	OpenRed     []digestOpenRed `json:"open_red"`
	GreenMakers []string        `json:"green_makers"`
}

type digestOpenRed struct {
	IntroducedByTaskID string `json:"introduced_by_task_id"`
	GreenMakerTaskID   string `json:"green_maker_task_id"`
	Kind               string `json:"kind,omitempty"`
}

type cadenceDigestGraph struct {
	SchemaVersion string              `json:"schema_version"`
	Units         []digestCadenceTask `json:"units"`
}

// ParsePlanUnitCadenceGraph parses structured U<n> sections and returns a
// canonical digest over their execution relationships.
func ParsePlanUnitCadenceGraph(planMarkdown []byte) (CadenceSimulationInput, string, error) {
	if !utf8.Valid(planMarkdown) {
		return CadenceSimulationInput{}, "", cadenceViolationError("CADENCE_PLAN_INVALID", "plan is not UTF-8")
	}
	text := strings.ReplaceAll(strings.TrimPrefix(string(planMarkdown), "\ufeff"), "\r\n", "\n")
	text = strings.ReplaceAll(text, "\r", "\n")
	frontmatter := parsePlanFrontmatter(text)
	headingIndexes := planUnitAnyRE.FindAllStringSubmatchIndex(text, -1)
	if len(headingIndexes) == 0 {
		return CadenceSimulationInput{}, "", cadenceViolationError("CADENCE_EMPTY_PLAN_GRAPH", "plan has no structured U<n> units")
	}

	waves := parsePlanWaveAssignments(text)
	tasks := make([]TaskCadenceSpec, 0, len(headingIndexes))
	seenOrdinal := map[int]bool{}
	seenTask := map[string]bool{}
	for i, loc := range headingIndexes {
		headingEnd := loc[1]
		sectionEnd := len(text)
		if i+1 < len(headingIndexes) {
			sectionEnd = headingIndexes[i+1][0]
		}
		if boundary := planUnitBoundaryRE.FindIndex([]byte(text[headingEnd:sectionEnd])); len(boundary) == 2 {
			sectionEnd = headingEnd + boundary[0]
		}
		ordinal, err := strconv.Atoi(text[loc[2]:loc[3]])
		if err != nil {
			return CadenceSimulationInput{}, "", cadenceViolationError("CADENCE_PLAN_INVALID", "invalid unit ordinal")
		}
		if ordinal < 1 || seenOrdinal[ordinal] {
			return CadenceSimulationInput{}, "", cadenceViolationError("CADENCE_PLAN_INVALID", fmt.Sprintf("duplicate or invalid unit U%d", ordinal))
		}
		seenOrdinal[ordinal] = true
		taskID := strings.TrimSpace(text[loc[4]:loc[5]])
		taskID = strings.Trim(taskID, "` ")
		title := cadenceDisplayText(text[loc[6]:loc[7]])
		section := text[headingEnd:sectionEnd]
		if !taskIDRE.MatchString(taskID) || seenTask[taskID] {
			return CadenceSimulationInput{}, "", cadenceViolationError("CADENCE_PLAN_INVALID", fmt.Sprintf("invalid or duplicate task ID %q", taskID))
		}
		seenTask[taskID] = true
		deps := extractPlanDependencies(section)
		openRed := extractOpenRedAssertions(section)
		mode := extractCadenceMode(section, openRed)
		wave := extractExplicitWave(section)
		if wave == "" {
			wave = waves[ordinal]
		}
		tasks = append(tasks, TaskCadenceSpec{
			UnitID:       "U" + strconv.Itoa(ordinal),
			TaskID:       taskID,
			ArtifactType: "task",
			Title:        title,
			Surface:      extractPlanSurface(section),
			Ordinal:      ordinal,
			Wave:         wave,
			WaveIndex:    wave,
			Mode:         mode,
			CadenceMode:  mode,
			DependsOn:    uniqueSorted(deps),
			OpenRed:      openRed,
			GreenMakers:  greenMakersForUnit(taskID, openRed),
		})
	}
	sort.Slice(tasks, func(i, j int) bool { return tasks[i].Ordinal < tasks[j].Ordinal })
	for i, task := range tasks {
		if task.Ordinal != i+1 {
			return CadenceSimulationInput{}, "", cadenceViolationError("CADENCE_PLAN_INVALID", fmt.Sprintf("unit ordinals are not contiguous: got U%d at position %d", task.Ordinal, i+1))
		}
	}

	in := CadenceSimulationInput{
		SchemaVersion: CadenceCompatSchemaVersion,
		PlanID:        frontmatter["plan_id"],
		PlanPath:      frontmatter["plan_path"],
		Tasks:         tasks,
		Units:         tasks,
		Phase:         CadencePhasePreApproval,
	}
	if rev, err := strconv.Atoi(frontmatter["plan_revision"]); err == nil {
		in.PlanRevision = rev
	}
	digest, err := canonicalCadenceDigest(in.Tasks)
	if err != nil {
		return CadenceSimulationInput{}, "", err
	}
	in.PlanGraphDigestSHA256 = digest
	return in, digest, nil
}

// ExtractManifestPlanGraphDigest returns the single digest attested by a
// reviewed manifest.
func ExtractManifestPlanGraphDigest(manifestRaw []byte) (string, error) {
	if len(bytes.TrimSpace(manifestRaw)) == 0 {
		return "", cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "review manifest is empty")
	}
	if !utf8.Valid(manifestRaw) {
		return "", cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "review manifest is not UTF-8")
	}
	latestSummaryRE := regexp.MustCompile(`(?ims)^##[ \t]+Latest Review Summary[ \t]*\r?\n`)
	heading := latestSummaryRE.FindIndex(manifestRaw)
	if len(heading) != 2 {
		return "", cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "review manifest has no ## Latest Review Summary")
	}
	summary := manifestRaw[heading[1]:]
	if next := regexp.MustCompile(`(?m)^#{1,6}[ \t]+`).FindIndex(summary); len(next) == 2 {
		summary = summary[:next[0]]
	}
	matches := manifestDigestRE.FindAllSubmatch(summary, -1)
	if len(matches) != 1 || len(manifestTokenRE.FindAll(summary, -1)) != 1 {
		return "", cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "review manifest must contain exactly one plan_graph_digest_sha256 token")
	}
	digest := strings.ToLower(string(matches[0][1]))
	if !hexDigestRE.MatchString(digest) {
		return "", cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "review manifest digest is not 64 lowercase hexadecimal bytes")
	}
	return digest, nil
}

// SimulatePlanCadenceCompatibility validates one structured cadence graph.
func SimulatePlanCadenceCompatibility(in CadenceSimulationInput) (CadenceSimulationResult, error) {
	tasks, err := normalizeSimulationTasks(in)
	if err != nil {
		return failedCadenceResult(in, err), err
	}
	in.Tasks = tasks
	if _, err := canonicalCadenceDigest(tasks); err != nil {
		return failedCadenceResult(in, err), err
	}
	violations := validateCadenceGraph(tasks, in.FinalFullSuite)
	if len(violations) > 0 {
		err := cadenceViolationsError(violations)
		return CadenceSimulationResult{
			Phase:                 in.Phase,
			PlanGraphDigestSHA256: in.PlanGraphDigestSHA256,
			TasksEvaluated:        len(tasks),
			Violations:            violations,
		}, err
	}
	digest, err := canonicalCadenceDigest(tasks)
	if err != nil {
		return failedCadenceResult(in, err), err
	}
	return CadenceSimulationResult{
		Valid:                 true,
		Passed:                true,
		Phase:                 in.Phase,
		PlanGraphDigestSHA256: digest,
		TasksEvaluated:        len(tasks),
	}, nil
}

// ReconcileHarvestedCadenceGraph verifies a reviewed plan digest and exact
// plan-to-harvest mapping.
func ReconcileHarvestedCadenceGraph(planGraph CadenceSimulationInput, recomputedPlanDigest string, attestation CadenceApprovalAttestation, harvestedTasks []TaskCadenceSpec) (CadenceSimulationResult, error) {
	planTasks, err := normalizeSimulationTasks(planGraph)
	if err != nil {
		return failedCadenceResult(planGraph, err), err
	}
	actualDigest, err := canonicalCadenceDigest(planTasks)
	if err != nil {
		return failedCadenceResult(planGraph, err), err
	}
	if recomputedPlanDigest == "" {
		recomputedPlanDigest = planGraph.PlanGraphDigestSHA256
	}
	if !hexDigestRE.MatchString(strings.ToLower(recomputedPlanDigest)) || !strings.EqualFold(actualDigest, recomputedPlanDigest) {
		err := cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", "recomputed plan digest does not match the parsed graph")
		return failedCadenceResult(planGraph, err), err
	}
	for _, attestedDigest := range []string{attestation.RecomputedDigest, attestation.PlanGraphDigestSHA256} {
		if attestedDigest != "" && !strings.EqualFold(attestedDigest, actualDigest) {
			err := cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISMATCH", "caller-supplied attestation digest differs from the recomputed plan graph")
			return failedCadenceResult(planGraph, err), err
		}
	}

	manifestRaw := attestation.ManifestRaw
	if len(bytes.TrimSpace(manifestRaw)) == 0 {
		manifestRaw = attestation.ReviewManifestRaw
	}
	manifest, quarantine := review.NormalizeReviewManifest(manifestRaw)
	if quarantine != nil {
		err := cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", fmt.Sprintf("review manifest cannot be normalized: %s", quarantine.Detail))
		return failedCadenceResult(planGraph, err), err
	}
	if err := review.ValidateCanonicalReviewManifest(manifest); err != nil {
		err = cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", fmt.Sprintf("review manifest is invalid: %v", err))
		return failedCadenceResult(planGraph, err), err
	}
	if manifest.Verdict != "PASS" || manifest.LatestAttempt == nil {
		err := cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "review manifest must carry a latest PASS attempt")
		return failedCadenceResult(planGraph, err), err
	}
	expectedPlanID := attestation.PlanID
	if expectedPlanID == "" {
		expectedPlanID = planGraph.PlanID
	}
	expectedRevision := attestation.PlanRevision
	if expectedRevision == 0 {
		expectedRevision = planGraph.PlanRevision
	}
	if manifest.PlanID != expectedPlanID || manifest.PlanRevision == nil || *manifest.PlanRevision != expectedRevision {
		err := cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", "review manifest plan binding does not match plan_id/plan_revision")
		return failedCadenceResult(planGraph, err), err
	}
	approvedDigest, err := ExtractManifestPlanGraphDigest(manifestRaw)
	if err != nil {
		return failedCadenceResult(planGraph, err), err
	}
	if !strings.EqualFold(approvedDigest, actualDigest) {
		err := cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISMATCH", "reviewed digest differs from the recomputed plan graph")
		return failedCadenceResult(planGraph, err), err
	}
	if attestation.TrustedBaseEstablished {
		if strings.TrimSpace(attestation.TrustedBaseOID) == "" || strings.TrimSpace(attestation.TrustedManifestPath) == "" || len(attestation.TrustedManifestRaw) == 0 {
			err := cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISSING", "trusted-base attestation is incomplete")
			return failedCadenceResult(planGraph, err), err
		}
		trustedDigest, trustErr := ExtractManifestPlanGraphDigest(attestation.TrustedManifestRaw)
		if trustErr != nil || !strings.EqualFold(trustedDigest, actualDigest) {
			err := cadenceViolationError("CADENCE_APPROVAL_DIGEST_MISMATCH", "trusted-base manifest digest differs from the recomputed plan graph")
			return failedCadenceResult(planGraph, err), err
		}
	}

	harvested, err := reconcileHarvestedTasks(planTasks, harvestedTasks)
	if err != nil {
		return failedCadenceResult(planGraph, err), err
	}
	planGraph.Tasks = planTasks
	planGraph.Phase = CadencePhasePreClaim
	result, err := SimulatePlanCadenceCompatibility(planGraph)
	if err != nil {
		return failedCadenceResult(planGraph, err), err
	}
	result.TasksEvaluated = len(harvested)
	return result, nil
}

// ValidateExecutorRedReceipt accepts only correlated, native runner failure
// evidence for every declared roster assertion.
func ValidateExecutorRedReceipt(proof RedReceiptProof) error {
	if proof.SyntheticOverride || proof.SyntheticOverrideObserved {
		return cadenceViolationError("RED_RECEIPT_SYNTHETIC_OVERRIDE_FORBIDDEN", "synthetic receipt override is forbidden")
	}
	if proof.ExitCode == 0 {
		return cadenceViolationError("RED_RECEIPT_UNEXPECTED_ZERO_EXIT", "RED receipt process exited zero")
	}
	combined := append(append(append([]byte(nil), proof.RawStdout...), '\n'), proof.RawStderr...)
	if len(bytes.TrimSpace(combined)) == 0 {
		return cadenceViolationError("RED_RECEIPT_MISSING_RAW_OUTPUT", "raw stdout and stderr are empty")
	}
	if !utf8.Valid(combined) {
		return cadenceViolationError("RED_RECEIPT_MISSING_RAW_OUTPUT", "raw receipt output is not UTF-8")
	}
	expected := append([]string(nil), proof.ExpectedRosterAssertionIDs...)
	if len(expected) == 0 {
		return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", "expected RED roster is empty")
	}
	seenExpected := map[string]bool{}
	for _, id := range expected {
		id = strings.TrimSpace(id)
		if id == "" || !strings.Contains(id, ":") || seenExpected[id] {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("invalid or duplicate roster assertion %q", id))
		}
		seenExpected[id] = true
	}
	if err := ops.ValidateNonVacuousTestRun(proof.RawStdout, proof.RawStderr, 0); err != nil {
		return fmt.Errorf("%w: %v", ErrVacuousRedReceipt, err)
	}
	lower := strings.ToLower(string(combined))
	for _, fragment := range []string{"[build failed]", "build failed", "compile failed", "\"action\":\"build-output\"", "syntax error:", "undefined:"} {
		if strings.Contains(lower, fragment) {
			return cadenceViolationError("RED_RECEIPT_COMPILE_FAILED", "receipt contains compile/build failure output")
		}
	}

	jsonWindows, jsonRuns, err := parseJSONTestWindows(combined)
	if err != nil {
		return err
	}
	textWindows, textRuns, err := parseTextTestWindows(combined)
	if err != nil {
		return err
	}
	allWindows := make(map[string][]testRunWindow, len(jsonWindows)+len(textWindows))
	for key, windows := range jsonWindows {
		allWindows[key] = append(allWindows[key], windows...)
	}
	for name, windows := range textWindows {
		if _, exists := allWindows[name]; exists {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("duplicate runner observation for %q", testIdentityDisplay(name)))
		}
		allWindows[name] = windows
	}
	ranTests := len(jsonRuns) + len(textRuns)
	uniqueRuns := map[string]bool{}
	for name := range jsonRuns {
		if _, duplicate := textRuns[name]; duplicate {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("duplicate runner observation for %q", testIdentityDisplay(name)))
		}
		uniqueRuns[name] = true
	}
	for name := range textRuns {
		uniqueRuns[name] = true
	}
	ranTests = len(uniqueRuns)
	if ranTests == 0 {
		return fmt.Errorf("%w: no structured runner events were observed", ErrVacuousRedReceipt)
	}
	if ranTests < len(expected) {
		return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("ran test count %d is less than roster count %d", ranTests, len(expected)))
	}
	fullOutput := string(combined)
	expectedTests := map[string]bool{}
	for _, assertionID := range expected {
		parts := strings.SplitN(assertionID, ":", 2)
		if len(parts) != 2 {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("assertion %q has no test name", assertionID))
		}
		testName := parts[1]
		if expectedTests[testName] {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("roster test %q has multiple assertions", testName))
		}
		expectedTests[testName] = true
		identities := make([]string, 0, 1)
		matches := 0
		for identity, windows := range allWindows {
			_, identityTest := splitTestIdentity(identity)
			if identityTest != testName {
				continue
			}
			identities = append(identities, identity)
			for _, window := range windows {
				if window.Failed && strings.Contains(window.Output, assertionID) {
					matches++
				}
			}
		}
		if len(identities) > 1 {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("test %q has ambiguous package observations: %s", testName, strings.Join(sortedTestIdentityDisplays(identities), ", ")))
		}
		if matches > 1 {
			return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("assertion %q has duplicate correlated failure observations", assertionID))
		}
		if matches == 1 {
			continue
		}
		if strings.Contains(fullOutput, assertionID) {
			return cadenceViolationError("RED_RECEIPT_PREAMBLE_ATTRIBUTION", fmt.Sprintf("marker %q occurs outside the correlated %s failure window", assertionID, testName))
		}
		return cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("roster assertion %q has no correlated failing runner event", assertionID))
	}
	return nil
}

func parsePlanFrontmatter(text string) map[string]string {
	out := map[string]string{}
	if !strings.HasPrefix(text, "---\n") {
		return out
	}
	end := strings.Index(text[4:], "\n---")
	if end < 0 {
		return out
	}
	var doc map[string]any
	if yaml.Unmarshal([]byte(text[4:4+end]), &doc) != nil {
		return out
	}
	for key, value := range doc {
		switch typed := value.(type) {
		case string:
			out[key] = typed
		case int:
			out[key] = strconv.Itoa(typed)
		case int64:
			out[key] = strconv.FormatInt(typed, 10)
		}
	}
	return out
}

func parsePlanWaveAssignments(text string) map[int]string {
	assignments := map[int]string{}
	lines := strings.Split(text, "\n")
	currentWave := ""
	waveHeaderRE := regexp.MustCompile(`(?i)^\s*(?:\*+|\#*)?\s*(?:Wave|Phase)\s+([A-Za-z0-9_-]+)`)
	for _, line := range lines {
		if m := waveHeaderRE.FindStringSubmatch(line); len(m) == 2 {
			currentWave = m[1]
			continue
		}
		if currentWave == "" {
			continue
		}
		for _, unit := range unitIDRE.FindAllString(line, -1) {
			n, err := strconv.Atoi(strings.TrimPrefix(strings.ToUpper(unit), "U"))
			if err == nil {
				assignments[n] = currentWave
			}
		}
	}
	return assignments
}

func extractPlanDependencies(section string) []string {
	for _, line := range strings.Split(section, "\n") {
		match := planDependsOnRE.FindStringSubmatch(line)
		if len(match) != 2 {
			continue
		}
		value := strings.TrimSpace(match[1])
		if value == "" || strings.EqualFold(strings.Trim(value, "`* "), "none") {
			return nil
		}
		pairs := planDependencyPairRE.FindAllStringSubmatch(value, -1)
		if len(pairs) > 0 {
			units := make([]string, 0, len(pairs))
			for _, pair := range pairs {
				units = append(units, pair[1])
			}
			return units
		}
		if units := unitIDRE.FindAllString(value, -1); len(units) > 0 {
			return units
		}
		return taskIDRE.FindAllString(value, -1)
	}
	return nil
}

func extractOpenRedAssertions(section string) []OpenRedAssertion {
	var out []OpenRedAssertion
	seen := map[string]bool{}
	add := func(left, right, kind string) {
		left = strings.Trim(strings.TrimSpace(left), "`),.;")
		right = strings.Trim(strings.TrimSpace(right), "`),.;")
		if left == "" || right == "" {
			return
		}
		key := strings.ToUpper(left) + "\x00" + strings.ToUpper(right)
		if seen[key] {
			return
		}
		seen[key] = true
		out = append(out, OpenRedAssertion{
			AssertionID:        left + "->" + right,
			IntroducedByTaskID: left,
			GreenMakerTaskID:   right,
			Kind:               kind,
			Mode:               CadenceWaveDeferred,
		})
	}
	for _, match := range cadenceLinkRE.FindAllStringSubmatch(section, -1) {
		kind := "open_red"
		if strings.Contains(strings.ToLower(match[0]), "wave_deferred") {
			kind = "wave_deferred"
		}
		add(match[1], match[2], kind)
	}
	for _, line := range strings.Split(section, "\n") {
		lower := strings.ToLower(line)
		if !planLinkageRE.MatchString(line) {
			continue
		}
		kind := "open_red"
		if strings.Contains(lower, "wave_deferred") {
			kind = "wave_deferred"
		}
		for _, match := range plainLinkRE.FindAllStringSubmatch(line, -1) {
			add(match[1], match[2], kind)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].AssertionID < out[j].AssertionID })
	return out
}

func extractCadenceMode(section string, openRed []OpenRedAssertion) CadenceMode {
	for _, line := range strings.Split(section, "\n") {
		match := planCadenceRE.FindStringSubmatch(line)
		if len(match) != 2 {
			continue
		}
		switch CadenceMode(strings.ToLower(strings.TrimSpace(match[1]))) {
		case CadencePerTaskFull:
			return CadencePerTaskFull
		case CadenceWaveDeferred:
			return CadenceWaveDeferred
		case CadenceFinalOnly:
			return CadenceFinalOnly
		}
	}
	if len(openRed) > 0 {
		return CadenceWaveDeferred
	}
	return CadencePerTaskFull
}

func extractExplicitWave(section string) string {
	re := regexp.MustCompile(`(?i)\*\s+\*\*Wave(?:/Phase)?\*\*\s*:\s*` + "`" + `?([A-Za-z0-9_.-]+)`)
	if match := re.FindStringSubmatch(section); len(match) == 2 {
		return match[1]
	}
	return ""
}

func extractPlanSurface(section string) string {
	re := regexp.MustCompile(`(?i)\bharness-surface\s*:\s*` + "`" + `?([A-Za-z0-9_.-]+)`)
	if match := re.FindStringSubmatch(section); len(match) == 2 {
		return "harness-surface:" + strings.ToLower(strings.TrimSpace(match[1]))
	}
	return ""
}

func cadenceDisplayText(value string) string {
	value = strings.Trim(strings.TrimSpace(value), "`* ")
	if match := regexp.MustCompile(`(?i)^U[0-9]+[ \t]*:[ \t]*(.*)$`).FindStringSubmatch(value); len(match) == 2 {
		value = match[1]
	}
	return strings.Join(strings.Fields(value), " ")
}

func cadenceSurfaceIdentity(value string) string {
	value = strings.ToLower(cadenceDisplayText(value))
	return strings.TrimSpace(strings.TrimPrefix(value, "harness-surface:"))
}

func greenMakersForUnit(taskID string, assertions []OpenRedAssertion) []string {
	var makers []string
	for _, assertion := range assertions {
		if strings.EqualFold(assertion.IntroducedByTaskID, taskID) || assertion.GreenMakerTaskID != "" {
			makers = append(makers, assertion.GreenMakerTaskID)
		}
	}
	return uniqueSorted(makers)
}

func normalizeSimulationTasks(in CadenceSimulationInput) ([]TaskCadenceSpec, error) {
	tasks := in.Tasks
	if len(tasks) == 0 {
		tasks = in.Units
	}
	if len(tasks) == 0 {
		return nil, cadenceViolationError("CADENCE_EMPTY_PLAN_GRAPH", "cadence graph has no tasks")
	}
	out := make([]TaskCadenceSpec, len(tasks))
	for i := range tasks {
		out[i] = normalizeCadenceTask(tasks[i], i+1)
	}
	sort.SliceStable(out, func(i, j int) bool {
		left, right := out[i].Ordinal, out[j].Ordinal
		if left == right {
			return out[i].TaskID < out[j].TaskID
		}
		return left < right
	})
	seenTask := map[string]bool{}
	seenOrdinal := map[int]bool{}
	for _, task := range out {
		if task.TaskID == "" || seenTask[task.TaskID] {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("invalid or duplicate task ID %q", task.TaskID))
		}
		seenTask[task.TaskID] = true
		if task.Ordinal > 0 && seenOrdinal[task.Ordinal] {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("duplicate unit ordinal %d", task.Ordinal))
		}
		seenOrdinal[task.Ordinal] = true
	}
	return out, nil
}

func normalizeCadenceTask(task TaskCadenceSpec, fallbackOrdinal int) TaskCadenceSpec {
	task.TaskID = strings.TrimSpace(task.TaskID)
	if task.TaskID == "" {
		task.TaskID = strings.TrimSpace(task.ID)
	}
	task.UnitID = strings.TrimSpace(task.UnitID)
	if task.Ordinal == 0 {
		if match := regexp.MustCompile(`(?i)^U([0-9]+)$`).FindStringSubmatch(task.UnitID); len(match) == 2 {
			task.Ordinal, _ = strconv.Atoi(match[1])
		} else {
			task.Ordinal = fallbackOrdinal
		}
	}
	if task.ArtifactType == "" && strings.HasSuffix(strings.ToUpper(task.TaskID), "-T") {
		task.ArtifactType = "task"
	}
	if task.Mode == "" {
		task.Mode = task.Cadence
	}
	if task.Mode == "" {
		task.Mode = task.CadenceMode
	}
	if task.CadenceMode == "" {
		task.CadenceMode = task.Mode
	}
	if task.Wave == "" {
		task.Wave = strings.TrimSpace(task.WaveIndex)
	}
	if task.WaveIndex == "" {
		task.WaveIndex = task.Wave
	}
	task.Title = cadenceDisplayText(task.Title)
	task.Surface = strings.TrimSpace(task.Surface)
	task.DependsOn = append(task.DependsOn, task.Dependencies...)
	task.DependsOn = uniqueSorted(task.DependsOn)
	task.OpenRed = append(task.OpenRed, task.OpenRedAssertions...)
	seenAssertions := map[string]bool{}
	assertions := task.OpenRed[:0]
	for _, assertion := range task.OpenRed {
		assertion.IntroducedByTaskID = cadenceFirstNonEmpty(assertion.IntroducedByTaskID, task.IntroducedByTaskID, task.IntroducedBy)
		assertion.GreenMakerTaskID = cadenceFirstNonEmpty(assertion.GreenMakerTaskID, task.GreenMakerTaskID, task.GreenMaker)
		assertion.AssertionID = cadenceFirstNonEmpty(assertion.AssertionID, assertion.IntroducedByTaskID+"->"+assertion.GreenMakerTaskID)
		key := strings.ToUpper(assertion.IntroducedByTaskID) + "\x00" + strings.ToUpper(assertion.GreenMakerTaskID)
		if !seenAssertions[key] {
			seenAssertions[key] = true
			assertions = append(assertions, assertion)
		}
	}
	task.OpenRed = assertions
	if len(task.GreenMakers) == 0 {
		if task.GreenMakerTaskID != "" {
			task.GreenMakers = []string{task.GreenMakerTaskID}
		} else if task.GreenMaker != "" {
			task.GreenMakers = []string{task.GreenMaker}
		}
	}
	task.GreenMakers = uniqueSorted(task.GreenMakers)
	return task
}

func validateCadenceGraph(tasks []TaskCadenceSpec, forceFinalFullSuite bool) []CadenceViolation {
	var violations []CadenceViolation
	byTask := map[string]TaskCadenceSpec{}
	byUnit := map[string]string{}
	for _, task := range tasks {
		byTask[canonicalNodeID(task.TaskID)] = task
		byUnit[strings.ToUpper(task.UnitID)] = task.TaskID
	}
	resolve := func(value string) string {
		value = strings.TrimSpace(value)
		if task, ok := byUnit[strings.ToUpper(value)]; ok {
			return task
		}
		return value
	}
	graph := map[string][]string{}
	for _, task := range tasks {
		node := canonicalNodeID(task.TaskID)
		mode := task.Mode
		if mode == "" {
			mode = CadencePerTaskFull
		}
		switch mode {
		case CadencePerTaskFull, CadenceWaveDeferred, CadenceFinalOnly:
		default:
			violations = append(violations, CadenceViolation{Code: "CADENCE_PROSE_EXCEPTION_UNEXECUTABLE", TaskID: task.TaskID, Message: fmt.Sprintf("unsupported cadence mode %q", mode)})
		}
		for _, dependency := range task.DependsOn {
			dependency = resolve(dependency)
			depNode := canonicalNodeID(dependency)
			if _, ok := byTask[depNode]; !ok {
				violations = append(violations, CadenceViolation{Code: "CADENCE_MISSING_HARVESTED_UNIT", TaskID: task.TaskID, Message: fmt.Sprintf("dependency %q is absent", dependency)})
				continue
			}
			graph[node] = append(graph[node], depNode)
		}
	}
	if cycle := findCadenceCycle(graph); cycle != "" {
		violations = append(violations, CadenceViolation{Code: "CADENCE_DEPENDENCY_CYCLE", Message: "dependency cycle: " + cycle})
	}

	hasDeferred := false
	for _, task := range tasks {
		if task.Mode == CadenceWaveDeferred || task.Mode == CadenceFinalOnly {
			hasDeferred = true
		}
		if task.Mode != CadencePerTaskFull && len(task.OpenRed) == 0 {
			violations = append(violations, CadenceViolation{Code: "CADENCE_PROSE_EXCEPTION_UNEXECUTABLE", TaskID: task.TaskID, UnitID: task.UnitID, Message: "non-default cadence requires an executable open_red linkage"})
		}
		for _, assertion := range task.OpenRed {
			from := resolve(assertion.IntroducedByTaskID)
			to := resolve(assertion.GreenMakerTaskID)
			if _, ok := byTask[canonicalNodeID(from)]; !ok {
				violations = append(violations, CadenceViolation{Code: "CADENCE_MISSING_HARVESTED_UNIT", TaskID: task.TaskID, IntroducedByTaskID: from, Message: "open_red introducer is absent"})
				continue
			}
			if _, ok := byTask[canonicalNodeID(to)]; !ok {
				violations = append(violations, CadenceViolation{Code: "CADENCE_MISSING_HARVESTED_UNIT", TaskID: task.TaskID, GreenMakerTaskID: to, Message: "open_red green maker is absent"})
				continue
			}
			if !reachable(graph, canonicalNodeID(to), canonicalNodeID(from)) {
				violations = append(violations, CadenceViolation{Code: "CADENCE_GREEN_MAKER_ORDER_INVALID", TaskID: task.TaskID, IntroducedByTaskID: from, GreenMakerTaskID: to, Message: "IntroducedBy must reach GreenMaker through the ordered dependency graph"})
			}
		}
	}
	if hasDeferred || forceFinalFullSuite {
		dependedOn := map[string]bool{}
		for _, dependencies := range graph {
			for _, dependency := range dependencies {
				dependedOn[canonicalNodeID(dependency)] = true
			}
		}
		terminalCount := 0
		for _, task := range tasks {
			if dependedOn[canonicalNodeID(task.TaskID)] {
				continue
			}
			terminalCount++
			mode := task.Mode
			if mode == "" {
				mode = CadencePerTaskFull
			}
			if mode != CadencePerTaskFull {
				violations = append(violations, CadenceViolation{
					Code:    "CADENCE_UNRESOLVED_AT_CLOSING_GATE",
					TaskID:  task.TaskID,
					UnitID:  task.UnitID,
					Message: "deferred cadence graph terminates in a non-resolved cadence gate",
				})
			}
		}
		if terminalCount == 0 {
			violations = append(violations, CadenceViolation{
				Code:    "CADENCE_UNRESOLVED_AT_CLOSING_GATE",
				Message: "deferred cadence graph has no terminal closing gate",
			})
		}
	}
	return violations
}

func canonicalCadenceDigest(tasks []TaskCadenceSpec) (string, error) {
	normalized := make([]TaskCadenceSpec, len(tasks))
	copy(normalized, tasks)
	sort.Slice(normalized, func(i, j int) bool {
		if normalized[i].Ordinal == normalized[j].Ordinal {
			return normalized[i].TaskID < normalized[j].TaskID
		}
		return normalized[i].Ordinal < normalized[j].Ordinal
	})
	doc := cadenceDigestGraph{SchemaVersion: CadenceCompatSchemaVersion, Units: make([]digestCadenceTask, 0, len(normalized))}
	for _, task := range normalized {
		task = normalizeCadenceTask(task, task.Ordinal)
		mode := task.Mode
		if mode == "" {
			mode = CadencePerTaskFull
		}
		entry := digestCadenceTask{
			Ordinal:   task.Ordinal,
			UnitID:    strings.ToUpper(task.UnitID),
			TaskID:    task.TaskID,
			Wave:      task.Wave,
			Mode:      mode,
			DependsOn: uniqueSorted(task.DependsOn),
		}
		for _, assertion := range task.OpenRed {
			entry.OpenRed = append(entry.OpenRed, digestOpenRed{
				IntroducedByTaskID: assertion.IntroducedByTaskID,
				GreenMakerTaskID:   assertion.GreenMakerTaskID,
				Kind:               assertion.Kind,
			})
		}
		sort.Slice(entry.OpenRed, func(i, j int) bool {
			left := entry.OpenRed[i].IntroducedByTaskID + "\x00" + entry.OpenRed[i].GreenMakerTaskID
			right := entry.OpenRed[j].IntroducedByTaskID + "\x00" + entry.OpenRed[j].GreenMakerTaskID
			return left < right
		})
		entry.GreenMakers = uniqueSorted(append(task.GreenMakers, greenMakersForUnit(task.TaskID, task.OpenRed)...))
		doc.Units = append(doc.Units, entry)
	}
	raw, err := json.Marshal(doc)
	if err != nil {
		return "", fmt.Errorf("CADENCE_PLAN_INVALID: encode canonical graph: %w", err)
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func reconcileHarvestedTasks(planTasks, harvested []TaskCadenceSpec) ([]TaskCadenceSpec, error) {
	byUnit := map[string]TaskCadenceSpec{}
	byTask := map[string]TaskCadenceSpec{}
	for _, task := range planTasks {
		byUnit[strings.ToUpper(task.UnitID)] = task
		byTask[canonicalNodeID(task.TaskID)] = task
	}
	var tasks []TaskCadenceSpec
	seen := map[string]bool{}
	for _, candidate := range harvested {
		normalized := normalizeCadenceTask(candidate, len(tasks)+1)
		artifactType := strings.ToLower(strings.TrimSpace(normalized.ArtifactType))
		if artifactType != "" {
			if artifactType != "task" {
				continue
			}
		} else if !strings.HasSuffix(strings.ToUpper(normalized.TaskID), "-T") {
			continue
		}
		if normalized.TaskID == "" {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", "harvested task identity is missing")
		}
		planTask, taskOK := byTask[canonicalNodeID(normalized.TaskID)]
		unitTask, unitOK := byUnit[strings.ToUpper(normalized.UnitID)]
		if unitOK && taskOK && !strings.EqualFold(planTask.TaskID, unitTask.TaskID) {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf(
				"harvested identity %s / %s is ambiguous across plan units",
				normalized.TaskID, normalized.UnitID,
			))
		}
		if !taskOK {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("harvested task %q is not present in plan graph", normalized.TaskID))
		}
		if seen[canonicalNodeID(planTask.TaskID)] {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("harvested task %q is duplicated", planTask.TaskID))
		}
		seen[canonicalNodeID(planTask.TaskID)] = true
		if normalized.UnitID != "" && !strings.EqualFold(normalized.UnitID, planTask.UnitID) {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s has unit %q, want %q", planTask.TaskID, normalized.UnitID, planTask.UnitID))
		}
		if normalized.Title != "" && planTask.Title != "" &&
			!strings.EqualFold(cadenceDisplayText(normalized.Title), cadenceDisplayText(planTask.Title)) {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s title changed from %q to %q", planTask.TaskID, planTask.Title, normalized.Title))
		}
		if normalized.Surface != "" && planTask.Surface != "" &&
			!strings.EqualFold(cadenceSurfaceIdentity(normalized.Surface), cadenceSurfaceIdentity(planTask.Surface)) {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s surface changed from %q to %q", planTask.TaskID, planTask.Surface, normalized.Surface))
		}
		if normalized.Mode == "" {
			normalized.Mode = planTask.Mode
		}
		if normalized.Wave == "" {
			normalized.Wave = planTask.Wave
		}
		if normalized.Mode != planTask.Mode {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s cadence changed from %s to %s", planTask.TaskID, planTask.Mode, normalized.Mode))
		}
		if normalized.Wave != planTask.Wave {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s wave changed from %q to %q", planTask.TaskID, planTask.Wave, normalized.Wave))
		}
		planDependencies := resolveDependencyIDs(planTask.DependsOn, byUnit)
		harvestDependencies := resolveDependencyIDs(normalized.DependsOn, byUnit)
		if len(harvestDependencies) > 0 || len(planDependencies) > 0 {
			if !equalStrings(planDependencies, harvestDependencies) {
				return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s dependencies changed from %v to %v", planTask.TaskID, planDependencies, harvestDependencies))
			}
		}
		planAssertions := assertionKeys(planTask.OpenRed, byUnit)
		harvestAssertions := assertionKeys(normalized.OpenRed, byUnit)
		if !equalStrings(planAssertions, harvestAssertions) {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf("task %s open_red linkages changed from %v to %v", planTask.TaskID, planAssertions, harvestAssertions))
		}
		planGreenMakers := resolveDependencyIDs(
			append(append([]string(nil), planTask.GreenMakers...), greenMakersForUnit(planTask.TaskID, planTask.OpenRed)...),
			byUnit,
		)
		harvestGreenMakers := resolveDependencyIDs(
			append(append([]string(nil), normalized.GreenMakers...), greenMakersForUnit(normalized.TaskID, normalized.OpenRed)...),
			byUnit,
		)
		if !equalStrings(planGreenMakers, harvestGreenMakers) {
			return nil, cadenceViolationError("CADENCE_HARVEST_PLAN_DRIFT", fmt.Sprintf(
				"task %s green_makers changed from %v to %v",
				planTask.TaskID, planGreenMakers, harvestGreenMakers,
			))
		}
		normalized.TaskID = planTask.TaskID
		normalized.UnitID = planTask.UnitID
		normalized.Ordinal = planTask.Ordinal
		normalized.CadenceMode = normalized.Mode
		normalized.WaveIndex = normalized.Wave
		tasks = append(tasks, normalized)
	}
	if len(tasks) != len(planTasks) {
		missing := make([]string, 0, len(planTasks)-len(tasks))
		for _, task := range planTasks {
			if !seen[canonicalNodeID(task.TaskID)] {
				missing = append(missing, task.TaskID)
			}
		}
		return nil, cadenceViolationError("CADENCE_MISSING_HARVESTED_UNIT", "missing harvested tasks: "+strings.Join(missing, ", "))
	}
	return tasks, nil
}

type testRunWindow struct {
	Output string
	Failed bool
}

type testJSONEvent struct {
	Action  string `json:"Action"`
	Test    string `json:"Test"`
	Output  string `json:"Output"`
	Package string `json:"Package"`
}

func parseJSONTestWindows(raw []byte) (map[string][]testRunWindow, map[string]bool, error) {
	windows := map[string][]testRunWindow{}
	runs := map[string]bool{}
	active := map[string]*strings.Builder{}
	scanner := bufio.NewScanner(bytes.NewReader(raw))
	scanner.Buffer(make([]byte, 4096), 8<<20)
	for scanner.Scan() {
		line := bytes.TrimSpace(scanner.Bytes())
		if len(line) == 0 || line[0] != '{' {
			continue
		}
		var event testJSONEvent
		if json.Unmarshal(line, &event) != nil || event.Test == "" {
			continue
		}
		pkg := strings.TrimSpace(event.Package)
		if pkg == "" {
			return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("runner event for %q has no package identity", event.Test))
		}
		identity := testIdentity(pkg, event.Test)
		switch event.Action {
		case "run", "pause", "cont":
			if event.Action == "run" {
				if runs[identity] {
					return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("duplicate run observation for %q", testIdentityDisplay(identity)))
				}
				runs[identity] = true
				builder := &strings.Builder{}
				active[identity] = builder
			}
		case "output":
			if builder := active[identity]; builder != nil {
				builder.WriteString(event.Output)
			}
		case "fail":
			builder := active[identity]
			if builder == nil {
				return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("failure without run observation for %q", testIdentityDisplay(identity)))
			}
			window := testRunWindow{Failed: true}
			window.Output = builder.String()
			delete(active, identity)
			windows[identity] = append(windows[identity], window)
		case "pass", "skip":
			delete(active, identity)
		}
	}
	return windows, runs, scanner.Err()
}

func parseTextTestWindows(raw []byte) (map[string][]testRunWindow, map[string]bool, error) {
	windows := map[string][]testRunWindow{}
	runs := map[string]bool{}
	pendingRuns := map[string]bool{}
	pendingWindows := map[string][]testRunWindow{}
	active := map[string]*strings.Builder{}
	packageSummaryRE := regexp.MustCompile(`^(?:ok|FAIL|\?)\s+(\S+)(?:\s+.*)?$`)
	terminalRE := regexp.MustCompile(`^--- (?:PASS|SKIP):\s+(.+?)\s+\(`)
	flush := func(pkg string) {
		for name := range pendingRuns {
			runs[testIdentity(pkg, name)] = true
		}
		for name, observations := range pendingWindows {
			windows[testIdentity(pkg, name)] = append(windows[testIdentity(pkg, name)], observations...)
		}
		pendingRuns = map[string]bool{}
		pendingWindows = map[string][]testRunWindow{}
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		trimmed := strings.TrimSpace(line)
		if match := runTextRE.FindStringSubmatch(trimmed); len(match) == 2 {
			name := strings.TrimSpace(match[1])
			if pendingRuns[name] {
				return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("duplicate text run observation for %q", name))
			}
			pendingRuns[name] = true
			active[name] = &strings.Builder{}
			continue
		}
		for _, builder := range active {
			builder.WriteString(line)
			builder.WriteByte('\n')
		}
		if match := failTextRE.FindStringSubmatch(line); len(match) == 2 {
			name := strings.TrimSpace(match[1])
			builder := active[name]
			if builder == nil {
				return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", fmt.Sprintf("text failure without run observation for %q", name))
			}
			window := testRunWindow{Failed: true}
			window.Output = builder.String()
			delete(active, name)
			pendingWindows[name] = append(pendingWindows[name], window)
			continue
		}
		if match := terminalRE.FindStringSubmatch(line); len(match) == 2 {
			delete(active, strings.TrimSpace(match[1]))
			continue
		}
		if match := packageSummaryRE.FindStringSubmatch(trimmed); len(match) == 2 {
			if len(active) != 0 {
				return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", "package summary arrived with unterminated test observations")
			}
			flush(strings.TrimSpace(match[1]))
		}
	}
	if len(pendingRuns) != 0 || len(pendingWindows) != 0 || len(active) != 0 {
		return windows, runs, cadenceViolationError("RED_RECEIPT_UNCORRELATED_ROSTER", "text runner observations are missing a package summary")
	}
	return windows, runs, nil
}

func testIdentity(pkg, test string) string {
	return strings.TrimSpace(pkg) + "\x00" + strings.TrimSpace(test)
}

func splitTestIdentity(identity string) (string, string) {
	pkg, test, ok := strings.Cut(identity, "\x00")
	if !ok {
		return "", identity
	}
	return pkg, test
}

func testIdentityDisplay(identity string) string {
	pkg, test := splitTestIdentity(identity)
	if pkg == "" {
		return test
	}
	return pkg + ":" + test
}

func sortedTestIdentityDisplays(values []string) []string {
	displays := make([]string, 0, len(values))
	for _, value := range values {
		displays = append(displays, testIdentityDisplay(value))
	}
	sort.Strings(displays)
	return displays
}

func reachable(graph map[string][]string, from, target string) bool {
	seen := map[string]bool{}
	var visit func(string) bool
	visit = func(node string) bool {
		node = canonicalNodeID(node)
		if node == canonicalNodeID(target) {
			return true
		}
		if seen[node] {
			return false
		}
		seen[node] = true
		for _, next := range graph[node] {
			if visit(next) {
				return true
			}
		}
		return false
	}
	return visit(from)
}

func findCadenceCycle(graph map[string][]string) string {
	state := map[string]int{}
	stack := []string{}
	var path []string
	var visit func(string) bool
	visit = func(node string) bool {
		state[node] = 1
		stack = append(stack, node)
		for _, next := range graph[node] {
			switch state[next] {
			case 0:
				if visit(next) {
					return true
				}
			case 1:
				start := 0
				for start < len(stack) && stack[start] != next {
					start++
				}
				path = append(append([]string(nil), stack[start:]...), next)
				return true
			}
		}
		stack = stack[:len(stack)-1]
		state[node] = 2
		return false
	}
	keys := make([]string, 0, len(graph))
	for key := range graph {
		keys = append(keys, key)
	}
	sort.Strings(keys)
	for _, key := range keys {
		if state[key] == 0 && visit(key) {
			return strings.Join(path, " -> ")
		}
	}
	return ""
}

func canonicalNodeID(value string) string {
	return strings.ToUpper(strings.TrimSpace(value))
}

func uniqueSorted(values []string) []string {
	seen := map[string]bool{}
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		key := strings.ToUpper(value)
		if value == "" || seen[key] {
			continue
		}
		seen[key] = true
		out = append(out, value)
	}
	sort.Strings(out)
	return out
}

func cadenceFirstNonEmpty(values ...string) string {
	for _, value := range values {
		if strings.TrimSpace(value) != "" {
			return strings.TrimSpace(value)
		}
	}
	return ""
}

func firstNonBlankCadenceID(values ...string) string {
	return cadenceFirstNonEmpty(values...)
}

func resolveDependencyIDs(values []string, byUnit map[string]TaskCadenceSpec) []string {
	out := make([]string, 0, len(values))
	for _, value := range values {
		value = strings.TrimSpace(value)
		if task, ok := byUnit[strings.ToUpper(value)]; ok {
			value = task.TaskID
		}
		out = append(out, value)
	}
	return uniqueSorted(out)
}

func assertionKeys(assertions []OpenRedAssertion, byUnit map[string]TaskCadenceSpec) []string {
	out := make([]string, 0, len(assertions))
	for _, assertion := range assertions {
		introduced := strings.TrimSpace(assertion.IntroducedByTaskID)
		greenMaker := strings.TrimSpace(assertion.GreenMakerTaskID)
		if task, ok := byUnit[strings.ToUpper(introduced)]; ok {
			introduced = task.TaskID
		}
		if task, ok := byUnit[strings.ToUpper(greenMaker)]; ok {
			greenMaker = task.TaskID
		}
		out = append(out, strings.ToUpper(introduced)+"->"+strings.ToUpper(greenMaker))
	}
	return uniqueSorted(out)
}

func equalStrings(left, right []string) bool {
	left = uniqueSorted(left)
	right = uniqueSorted(right)
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if !strings.EqualFold(left[i], right[i]) {
			return false
		}
	}
	return true
}

func failedCadenceResult(in CadenceSimulationInput, err error) CadenceSimulationResult {
	return CadenceSimulationResult{
		Phase:                 in.Phase,
		PlanGraphDigestSHA256: in.PlanGraphDigestSHA256,
		TasksEvaluated:        len(in.Tasks),
		Violations: []CadenceViolation{{
			Code:    cadenceErrorCode(err),
			Message: err.Error(),
		}},
	}
}

func cadenceViolationError(code, message string) error {
	return fmt.Errorf("%s: %s", code, message)
}

func cadenceViolationsError(violations []CadenceViolation) error {
	parts := make([]string, 0, len(violations))
	for _, violation := range violations {
		parts = append(parts, violation.Code+": "+violation.Message)
	}
	return errors.New(strings.Join(parts, "; "))
}

func cadenceErrorCode(err error) string {
	if err == nil {
		return ""
	}
	value := err.Error()
	if idx := strings.IndexByte(value, ':'); idx > 0 {
		return strings.TrimSpace(value[:idx])
	}
	return "CADENCE_INVALID"
}
