package gates

import (
	"context"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math"
	"sort"
	"strings"
	"time"
	"unicode/utf8"
)

// SuiteGovernanceSchemaVersion identifies the suite-governance contract.
const SuiteGovernanceSchemaVersion = "1.0.0"

// DefaultCanonicalSuiteTimeoutSec is the compiled ordinary suite timeout.
const DefaultCanonicalSuiteTimeoutSec = 600

// Suite-governance refusal errors.
var (
	ErrPreflightOrderInvalid        = errors.New("PREFLIGHT_ORDER_INVALID")
	ErrVacuousTimingStream          = errors.New("VACUOUS_TIMING_STREAM")
	ErrBaselineTimeoutMismatch      = errors.New("SUITE_WAIVER_INVALID: baseline_timeout_mismatch")
	ErrInvalidSuiteTimeout          = errors.New("SUITE_TIMEOUT_INVALID")
	ErrMandatoryFullSuiteDisabled   = errors.New("SUITE_MANDATORY_FULL_SUITE_DISABLED")
	ErrMaskedCompositeSuiteFailure  = errors.New("SUITE_COMPOSITE_MASKED_FAILURE")
	ErrNoTrustedSuiteBaseline       = errors.New("SUITE_WAIVER_NO_TRUSTED_BASELINE")
	ErrUntrustedKeyOrPolicyRotation = errors.New("SUITE_WAIVER_UNTRUSTED_KEY_ROTATION")
	ErrWaiverAuthorizationMismatch  = errors.New("SUITE_WAIVER_AUTHORIZATION_MISMATCH")
	ErrUnapprovedTestSkip           = errors.New("SUITE_WAIVER_INVALID: unapproved_test_skip")
	ErrUnapprovedBuildTagFilter     = errors.New("SUITE_WAIVER_INVALID: unapproved_build_tag_filter")
	ErrUnapprovedTimeoutIncrease    = errors.New("SUITE_WAIVER_INVALID: unapproved_timeout_increase")
)

var canonicalFastPreflightStages = []string{"env_check", "lf_encoding", "state_ownership", "contract_check"}

// PreflightStageSpec is one ordered fast-preflight, compile, or review stage.
type PreflightStageSpec struct {
	Name string
	Run  func(context.Context) error
	Func func(context.Context) error
}

// OrderedPreflightReport records the stages that completed before halt.
type OrderedPreflightReport struct {
	StagesExecuted       []string `json:"stages_executed,omitempty"`
	FailedStage          string   `json:"failed_stage,omitempty"`
	AbortedBeforeCompile bool     `json:"aborted_before_compile,omitempty"`
	Completed            bool     `json:"completed,omitempty"`
	CompileReached       bool     `json:"compile_reached,omitempty"`
}

// TestTimingSample is one terminal go-test JSON event for a named test.
type TestTimingSample struct {
	Package   string  `json:"package"`
	Test      string  `json:"test"`
	Action    string  `json:"action,omitempty"`
	Elapsed   float64 `json:"elapsed,omitempty"`
	ElapsedMs int64   `json:"elapsed_ms,omitempty"`
	Skipped   bool    `json:"skipped,omitempty"`
}

// TestDurationHistogram separates inclusive package totals from leaf-test
// percentile samples.
type TestDurationHistogram struct {
	Package       string `json:"package"`
	TotalMs       int64  `json:"total_ms"`
	TopLevelCount int    `json:"top_level_count"`
	P50Ms         int64  `json:"p50_ms"`
	P90Ms         int64  `json:"p90_ms"`
	P99Ms         int64  `json:"p99_ms"`
	MaxMs         int64  `json:"max_ms"`
	SampleCount   int    `json:"sample_count"`
	SkippedCount  int    `json:"skipped_count,omitempty"`
}

// SuiteGovernanceRootTrust is the compiled root-of-trust pin.
type SuiteGovernanceRootTrust struct {
	RootVerifyPubKey                ed25519.PublicKey `json:"root_verify_pub_key"`
	CanonicalWaiverPubKeySHA256     string            `json:"canonical_waiver_pubkey_sha256"`
	CanonicalBaselineTimeoutsSHA256 string            `json:"canonical_baseline_timeouts_sha256"`
}

// DefaultSuiteGovernanceRootTrust is the independently generated public
// root-of-trust pin. The corresponding private key is never present in this
// repository.
var DefaultSuiteGovernanceRootTrust = buildDefaultSuiteRootTrust()

func buildDefaultSuiteRootTrust() SuiteGovernanceRootTrust {
	pub := ed25519.PublicKey{
		0x3e, 0x77, 0xd2, 0x1f, 0x2e, 0xec, 0xfb, 0xda,
		0x92, 0x9e, 0x45, 0xc6, 0xf4, 0xdf, 0xf3, 0x02,
		0x4f, 0x6a, 0xec, 0x62, 0x27, 0xa6, 0x47, 0x6f,
		0x01, 0x88, 0xed, 0xa8, 0xc6, 0x16, 0x14, 0x39,
	}
	pubDigest := sha256.Sum256(pub)
	baselineDigest := sha256.Sum256([]byte(`{"default":600}`))
	return SuiteGovernanceRootTrust{
		RootVerifyPubKey:                pub,
		CanonicalWaiverPubKeySHA256:     hex.EncodeToString(pubDigest[:]),
		CanonicalBaselineTimeoutsSHA256: hex.EncodeToString(baselineDigest[:]),
	}
}

// SignedOperatorTrustManifest is the root-signed operator trust envelope.
type SignedOperatorTrustManifest struct {
	RepoID                 string `json:"repo_id"`
	TrustedBaseOID         string `json:"trusted_base_oid"`
	TrustedPubKey          []byte `json:"trusted_pub_key"`
	PubKeySHA256           string `json:"pubkey_sha256"`
	BaselineTimeoutsSHA256 string `json:"baseline_timeouts_sha256"`
	Signature              []byte `json:"signature"`
}

// VerifiedOperatorTrustManifest is returned only after the root signature and
// all embedded pin digests verify.
type VerifiedOperatorTrustManifest struct {
	RepoID                 string            `json:"repo_id"`
	TrustedBaseOID         string            `json:"trusted_base_oid"`
	TrustedPubKey          ed25519.PublicKey `json:"trusted_pub_key"`
	PubKeySHA256           string            `json:"pubkey_sha256"`
	BaselineTimeoutsSHA256 string            `json:"baseline_timeouts_sha256"`
	TrustManifestSHA256    string            `json:"trust_manifest_sha256"`
	SignatureValid         bool              `json:"signature_valid"`
}

// SuiteWaiver is an Ed25519-authorized exception for bounded skip/tag/timeout
// changes.
type SuiteWaiver struct {
	OperatorID           string    `json:"operator_id"`
	RepositoryID         string    `json:"repository_id"`
	TrustedBaseCommitOID string    `json:"trusted_base_commit_oid"`
	TrustManifestSHA256  string    `json:"trust_manifest_sha256"`
	Scope                string    `json:"scope"`
	ApprovedSkipFlags    []string  `json:"approved_skip_flags,omitempty"`
	ApprovedBuildTags    []string  `json:"approved_build_tags,omitempty"`
	MaxTimeoutSeconds    int       `json:"max_timeout_seconds"`
	IssuedAtUTC          time.Time `json:"issued_at_utc"`
	ExpiresAtUTC         time.Time `json:"expires_at_utc"`
	Reason               string    `json:"reason"`
	Signature            []byte    `json:"signature"`
	Authorization        []byte    `json:"authorization,omitempty"`
}

// SuiteGovernanceRequest is the candidate suite invocation to govern.
type SuiteGovernanceRequest struct {
	Scope                       string       `json:"scope"`
	TimeoutSeconds              int          `json:"timeout_seconds"`
	BaselineTimeoutSeconds      int          `json:"baseline_timeout_seconds,omitempty"`
	MandatoryFullSuiteCIEnabled bool         `json:"mandatory_full_suite_ci_enabled"`
	CompositeSuitePassed        bool         `json:"composite_suite_passed,omitempty"`
	CompositePassed             bool         `json:"composite_passed,omitempty"`
	PackageFailures             []string     `json:"package_failures,omitempty"`
	OmittedPackages             []string     `json:"omitted_packages,omitempty"`
	MaskedPackageFailures       bool         `json:"masked_package_failures,omitempty"`
	SkipFlags                   []string     `json:"skip_flags,omitempty"`
	BuildTags                   []string     `json:"build_tags,omitempty"`
	Waiver                      *SuiteWaiver `json:"waiver,omitempty"`
}

// TrustedSuiteGovernanceAuthority is caller-bound policy material. It is
// authoritative only when established through a verified source.
type TrustedSuiteGovernanceAuthority struct {
	TrustedBaseEstablished             bool              `json:"trusted_base_established"`
	TrustedPubKey                      ed25519.PublicKey `json:"trusted_pub_key,omitempty"`
	RepositoryID                       string            `json:"repository_id,omitempty"`
	TrustedBaseCommitOID               string            `json:"trusted_base_commit_oid,omitempty"`
	TrustManifestSHA256                string            `json:"trust_manifest_sha256,omitempty"`
	TrustedBaseSource                  string            `json:"trusted_base_source,omitempty"`
	ScopeBaselineTimeoutsSec           map[string]int    `json:"scope_baseline_timeouts_sec,omitempty"`
	DefaultBaselineTimeoutSec          int               `json:"default_baseline_timeout_sec,omitempty"`
	CandidateBranchModifiedKeyOrPolicy bool              `json:"candidate_branch_modified_key_or_policy,omitempty"`
	ExpectedWaiverPubKeySHA256         string            `json:"expected_waiver_pubkey_sha256,omitempty"`
}

// SuiteGovernanceResult exposes auditable policy and waiver decisions.
type SuiteGovernanceResult struct {
	Passed                          bool   `json:"passed"`
	Valid                           bool   `json:"valid,omitempty"`
	WaiverApplied                   bool   `json:"waiver_applied,omitempty"`
	TrustedBaseEstablished          bool   `json:"trusted_base_established,omitempty"`
	AuthoritativeBaselineTimeoutSec int    `json:"authoritative_baseline_timeout_sec"`
	TrustedBaseCommitOID            string `json:"trusted_base_commit_oid,omitempty"`
	TrustedBaseSource               string `json:"trusted_base_source,omitempty"`
	CandidateConfigDeltaUnwaived    bool   `json:"candidate_config_delta_unwaived,omitempty"`
	TrustedPubKeySHA256             string `json:"trusted_pubkey_sha256,omitempty"`
	Reason                          string `json:"reason,omitempty"`
}

// ParallelismExperimentSpec bounds a governed suite-parallelism experiment.
type ParallelismExperimentSpec struct {
	CurrentParallelism  int `json:"current_parallelism"`
	ProposedParallelism int `json:"proposed_parallelism"`
	BaselineSamples     int `json:"baseline_samples"`
	CandidateSamples    int `json:"candidate_samples"`
	TimeoutSeconds      int `json:"timeout_seconds,omitempty"`
	GatesBypassed       int `json:"gates_bypassed,omitempty"`
	Bypasses            int `json:"bypasses,omitempty"`
}

// RunOrderedPreflightStages validates and executes the complete fast-preflight
// scheduler before any compile/test or review work.
func RunOrderedPreflightStages(ctx context.Context, stages []PreflightStageSpec) (OrderedPreflightReport, error) {
	report := OrderedPreflightReport{}
	if ctx == nil {
		return report, errors.New("preflight: nil context")
	}
	if len(stages) < len(canonicalFastPreflightStages) {
		return report, fmt.Errorf("%w: all four fast stages are required", ErrPreflightOrderInvalid)
	}
	positions := map[string]int{}
	seen := map[string]bool{}
	for index, stage := range stages {
		name := strings.TrimSpace(stage.Name)
		if name == "" || seen[name] {
			return report, fmt.Errorf("%w: empty or duplicate stage %q", ErrPreflightOrderInvalid, name)
		}
		seen[name] = true
		positions[name] = index
	}
	lastFast := -1
	for _, name := range canonicalFastPreflightStages {
		position, ok := positions[name]
		if !ok {
			return report, fmt.Errorf("%w: missing %s", ErrPreflightOrderInvalid, name)
		}
		if position <= lastFast {
			return report, fmt.Errorf("%w: %s is out of order", ErrPreflightOrderInvalid, name)
		}
		lastFast = position
	}
	for _, name := range []string{"compile_or_test", "review"} {
		if position, ok := positions[name]; ok && position <= lastFast {
			return report, fmt.Errorf("%w: %s precedes a required fast stage", ErrPreflightOrderInvalid, name)
		}
	}
	if positions["contract_check"] != 3 {
		return report, fmt.Errorf("%w: canonical fast stages must occupy the leading four positions", ErrPreflightOrderInvalid)
	}
	for _, stage := range stages {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		name := strings.TrimSpace(stage.Name)
		run := stage.Run
		if run == nil {
			run = stage.Func
		}
		if run == nil {
			err := fmt.Errorf("%w: stage %s has no executable", ErrPreflightOrderInvalid, name)
			if isFastStage(name) && len(report.StagesExecuted) < len(canonicalFastPreflightStages) {
				report.AbortedBeforeCompile = true
			}
			report.FailedStage = name
			return report, err
		}
		report.StagesExecuted = append(report.StagesExecuted, name)
		if name == "compile_or_test" {
			report.CompileReached = true
		}
		if err := run(ctx); err != nil {
			report.FailedStage = name
			report.AbortedBeforeCompile = isFastStage(name) && !report.CompileReached
			return report, fmt.Errorf("preflight stage %s: %w", name, err)
		}
	}
	report.Completed = true
	return report, nil
}

func isFastStage(name string) bool {
	for _, candidate := range canonicalFastPreflightStages {
		if name == candidate {
			return true
		}
	}
	return false
}

// ParseGoTestJSONTimings parses only terminal named-test runner events from
// canonical LF-delimited go test JSON.
func ParseGoTestJSONTimings(rawJSONL []byte) ([]TestTimingSample, error) {
	if len(rawJSONL) == 0 || !utf8.Valid(rawJSONL) {
		return nil, fmt.Errorf("%w: empty or invalid UTF-8 input", ErrVacuousTimingStream)
	}
	if strings.ContainsRune(string(rawJSONL), '\r') {
		return nil, errors.New("go test JSON timing stream contains CR bytes")
	}
	lines := strings.Split(string(rawJSONL), "\n")
	samples := []TestTimingSample{}
	for lineNumber, line := range lines {
		if strings.TrimSpace(line) == "" {
			continue
		}
		if !strings.HasPrefix(strings.TrimSpace(line), "{") {
			return nil, fmt.Errorf("go test JSON line %d is not an object", lineNumber+1)
		}
		var event struct {
			Action  string  `json:"Action"`
			Package string  `json:"Package"`
			Test    string  `json:"Test"`
			Elapsed float64 `json:"Elapsed"`
		}
		decoder := json.NewDecoder(strings.NewReader(line))
		decoder.UseNumber()
		if err := decoder.Decode(&event); err != nil {
			return nil, fmt.Errorf("go test JSON line %d: %w", lineNumber+1, err)
		}
		if event.Test == "" {
			continue
		}
		switch event.Action {
		case "pass", "fail", "skip":
		default:
			continue
		}
		if event.Elapsed < 0 || math.IsNaN(event.Elapsed) || math.IsInf(event.Elapsed, 0) {
			return nil, fmt.Errorf("go test JSON line %d: invalid elapsed duration", lineNumber+1)
		}
		rounded := int64(math.Round(event.Elapsed * 1000))
		samples = append(samples, TestTimingSample{
			Package: event.Package, Test: event.Test, Action: event.Action,
			Elapsed: event.Elapsed, ElapsedMs: rounded, Skipped: event.Action == "skip",
		})
	}
	if len(samples) == 0 {
		return nil, fmt.Errorf("%w: no terminal named tests", ErrVacuousTimingStream)
	}
	return samples, nil
}

// ComputePackageTestHistograms groups timing samples by package and emits an
// inclusive top-level total plus leaf-only percentile samples.
func ComputePackageTestHistograms(samples []TestTimingSample) (map[string]TestDurationHistogram, error) {
	if len(samples) == 0 {
		return nil, ErrVacuousTimingStream
	}
	grouped := map[string][]TestTimingSample{}
	for _, sample := range samples {
		grouped[sample.Package] = append(grouped[sample.Package], sample)
	}
	result := make(map[string]TestDurationHistogram, len(grouped))
	for packageName, group := range grouped {
		histogram, err := ComputeTestDurationHistogram(group)
		if err != nil {
			return nil, fmt.Errorf("%s: %w", packageName, err)
		}
		histogram.Package = packageName
		result[packageName] = histogram
	}
	return result, nil
}

// ComputeTestDurationHistogram computes one package histogram.
func ComputeTestDurationHistogram(samples []TestTimingSample) (TestDurationHistogram, error) {
	result := TestDurationHistogram{}
	normalized := make(map[string]TestTimingSample)
	actions := []string{}
	for _, sample := range samples {
		if strings.TrimSpace(sample.Test) == "" {
			continue
		}
		millis := sample.ElapsedMs
		if millis == 0 && sample.Elapsed != 0 {
			millis = int64(math.Round(sample.Elapsed * 1000))
		}
		if millis < 0 || math.IsNaN(sample.Elapsed) || math.IsInf(sample.Elapsed, 0) {
			return result, fmt.Errorf("invalid elapsed duration for %s", sample.Test)
		}
		sample.ElapsedMs = millis
		key := sample.Package + "\x00" + sample.Test
		if _, ok := normalized[key]; !ok {
			actions = append(actions, key)
		}
		normalized[key] = sample
	}
	if len(normalized) == 0 {
		return result, ErrVacuousTimingStream
	}
	tests := make([]string, 0, len(normalized))
	byName := map[string]TestTimingSample{}
	for _, key := range actions {
		sample := normalized[key]
		tests = append(tests, sample.Test)
		byName[sample.Test] = sample
	}
	hasChild := map[string]bool{}
	for _, name := range tests {
		for _, parent := range tests {
			if parent != name && strings.HasPrefix(name, parent+"/") {
				hasChild[parent] = true
			}
		}
	}
	leafValues := make([]int64, 0, len(tests))
	executed := 0
	for _, name := range tests {
		sample := byName[name]
		if sample.Skipped || strings.EqualFold(sample.Action, "skip") {
			result.SkippedCount++
			continue
		}
		executed++
		if !strings.Contains(name, "/") {
			result.TotalMs += sample.ElapsedMs
			result.TopLevelCount++
		}
		if !hasChild[name] {
			leafValues = append(leafValues, sample.ElapsedMs)
		}
	}
	if executed == 0 || result.TopLevelCount == 0 && len(leafValues) == 0 {
		return result, ErrVacuousTimingStream
	}
	if len(leafValues) == 0 {
		return result, ErrVacuousTimingStream
	}
	sort.Slice(leafValues, func(i, j int) bool { return leafValues[i] < leafValues[j] })
	result.SampleCount = len(leafValues)
	result.P50Ms = percentileInt64(leafValues, 50)
	result.P90Ms = percentileInt64(leafValues, 90)
	result.P99Ms = percentileInt64(leafValues, 99)
	result.MaxMs = leafValues[len(leafValues)-1]
	return result, nil
}

func percentileInt64(values []int64, percentile int) int64 {
	if len(values) == 0 {
		return 0
	}
	index := int(math.Ceil(float64(percentile)*float64(len(values))/100.0)) - 1
	if index < 0 {
		index = 0
	}
	if index >= len(values) {
		index = len(values) - 1
	}
	return values[index]
}

// VerifySignedOperatorTrustManifest verifies the root signature over the
// length-prefixed canonical trust tuple.
func VerifySignedOperatorTrustManifest(manifestRaw []byte, rootTrust SuiteGovernanceRootTrust, expectedRepoID string) (VerifiedOperatorTrustManifest, error) {
	if len(rootTrust.RootVerifyPubKey) != ed25519.PublicKeySize {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: root verification key is missing")
	}
	if strings.TrimSpace(expectedRepoID) == "" {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: expected repository ID is required")
	}
	var manifest SignedOperatorTrustManifest
	decoder := json.NewDecoder(strings.NewReader(string(manifestRaw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&manifest); err != nil {
		return VerifiedOperatorTrustManifest{}, fmt.Errorf("suite trust: manifest JSON: %w", err)
	}
	var trailing any
	if err := decoder.Decode(&trailing); err != io.EOF {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: manifest JSON has trailing data")
	}
	if strings.TrimSpace(manifest.RepoID) == "" || manifest.RepoID != expectedRepoID {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: repository binding mismatch")
	}
	if strings.TrimSpace(manifest.TrustedBaseOID) == "" {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: trusted base OID is missing")
	}
	trustedBaseOID := strings.ToLower(strings.TrimSpace(manifest.TrustedBaseOID))
	decodedBaseOID, err := hex.DecodeString(trustedBaseOID)
	if err != nil || (len(decodedBaseOID) != 20 && len(decodedBaseOID) != 32) {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: trusted base OID is not a commit object ID")
	}
	manifest.TrustedBaseOID = trustedBaseOID
	if !validSuiteDigest(manifest.PubKeySHA256) || !validSuiteDigest(manifest.BaselineTimeoutsSHA256) {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: manifest pin digest is malformed")
	}
	if len(manifest.TrustedPubKey) != ed25519.PublicKeySize || len(manifest.Signature) != ed25519.SignatureSize {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: malformed public key or signature")
	}
	keyDigest := sha256.Sum256(manifest.TrustedPubKey)
	encodedKeyDigest := hex.EncodeToString(keyDigest[:])
	if !strings.EqualFold(encodedKeyDigest, manifest.PubKeySHA256) {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: public-key digest mismatch")
	}
	if rootTrust.CanonicalWaiverPubKeySHA256 != "" && !strings.EqualFold(rootTrust.CanonicalWaiverPubKeySHA256, manifest.PubKeySHA256) {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: waiver key differs from compiled pin")
	}
	if rootTrust.CanonicalBaselineTimeoutsSHA256 != "" && !strings.EqualFold(rootTrust.CanonicalBaselineTimeoutsSHA256, manifest.BaselineTimeoutsSHA256) {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: baseline policy digest differs from compiled pin")
	}
	message := CanonicalOperatorTrustSigningPayload(manifest.RepoID, manifest.TrustedBaseOID, manifest.PubKeySHA256, manifest.BaselineTimeoutsSHA256)
	if !ed25519.Verify(rootTrust.RootVerifyPubKey, message, manifest.Signature) {
		return VerifiedOperatorTrustManifest{}, errors.New("suite trust: Ed25519 root signature verification failed")
	}
	manifestDigest := sha256.Sum256(manifestRaw)
	return VerifiedOperatorTrustManifest{
		RepoID: manifest.RepoID, TrustedBaseOID: manifest.TrustedBaseOID,
		TrustedPubKey: ed25519.PublicKey(append([]byte(nil), manifest.TrustedPubKey...)),
		PubKeySHA256:  manifest.PubKeySHA256, BaselineTimeoutsSHA256: manifest.BaselineTimeoutsSHA256,
		TrustManifestSHA256: hex.EncodeToString(manifestDigest[:]),
		SignatureValid:      true,
	}, nil
}

// CanonicalOperatorTrustSigningPayload encodes the root-signed trust tuple.
func CanonicalOperatorTrustSigningPayload(repoID, trustedBaseOID, pubKeySHA256, baselineTimeoutsSHA256 string) []byte {
	return lengthPrefixSuiteStrings(repoID, trustedBaseOID, pubKeySHA256, baselineTimeoutsSHA256)
}

// EvaluateSuiteGovernance applies all non-waivable invariants before
// authenticating bounded skips, tags, or timeout increases.
func EvaluateSuiteGovernance(nowUTC time.Time, req SuiteGovernanceRequest, auth TrustedSuiteGovernanceAuthority) (SuiteGovernanceResult, error) {
	result := SuiteGovernanceResult{
		TrustedBaseEstablished:       auth.TrustedBaseEstablished,
		TrustedBaseCommitOID:         auth.TrustedBaseCommitOID,
		TrustedBaseSource:            auth.TrustedBaseSource,
		CandidateConfigDeltaUnwaived: false,
	}
	authoritative := DefaultCanonicalSuiteTimeoutSec
	trustedAuthority := auth.TrustedBaseEstablished &&
		(auth.TrustedBaseSource == "compiled_root_trust" ||
			auth.TrustedBaseSource == "signed_operator_trust_manifest" ||
			auth.TrustedBaseSource == "immutable_base_ref") &&
		strings.TrimSpace(auth.TrustedBaseCommitOID) != ""
	if trustedAuthority {
		if scopeTimeout, present := auth.ScopeBaselineTimeoutsSec[req.Scope]; present {
			if scopeTimeout <= 0 {
				return result, ErrInvalidSuiteTimeout
			}
			authoritative = scopeTimeout
		} else if auth.DefaultBaselineTimeoutSec < 0 {
			return result, ErrInvalidSuiteTimeout
		} else if auth.DefaultBaselineTimeoutSec > 0 {
			authoritative = auth.DefaultBaselineTimeoutSec
		}
	}
	result.AuthoritativeBaselineTimeoutSec = authoritative
	result.TrustedBaseEstablished = trustedAuthority
	if req.TimeoutSeconds <= 0 || req.BaselineTimeoutSeconds < 0 || authoritative <= 0 {
		return result, ErrInvalidSuiteTimeout
	}
	if req.BaselineTimeoutSeconds != 0 && req.BaselineTimeoutSeconds != authoritative {
		return result, ErrBaselineTimeoutMismatch
	}
	if !req.MandatoryFullSuiteCIEnabled {
		return result, ErrMandatoryFullSuiteDisabled
	}
	if req.MaskedPackageFailures || len(req.PackageFailures) > 0 || len(req.OmittedPackages) > 0 {
		return result, ErrMaskedCompositeSuiteFailure
	}
	if !req.CompositePassed && !req.CompositeSuitePassed {
		return result, ErrMaskedCompositeSuiteFailure
	}
	needsWaiver := req.Waiver != nil || len(req.SkipFlags) > 0 || len(req.BuildTags) > 0 || req.TimeoutSeconds > authoritative
	if !needsWaiver {
		result.Passed = true
		result.Valid = true
		result.CandidateConfigDeltaUnwaived = auth.CandidateBranchModifiedKeyOrPolicy
		result.Reason = "ordinary_suite_check"
		return result, nil
	}
	if !trustedAuthority {
		return result, ErrNoTrustedSuiteBaseline
	}
	if req.TimeoutSeconds > authoritative && req.Waiver == nil {
		return result, ErrUnapprovedTimeoutIncrease
	}
	if auth.TrustedBaseSource != "signed_operator_trust_manifest" ||
		strings.TrimSpace(auth.RepositoryID) == "" ||
		!validSuiteDigest(auth.TrustManifestSHA256) {
		return result, ErrNoTrustedSuiteBaseline
	}
	if auth.CandidateBranchModifiedKeyOrPolicy {
		return result, ErrUntrustedKeyOrPolicyRotation
	}
	if len(req.SkipFlags) > 0 && req.Waiver == nil {
		return result, ErrUnapprovedTestSkip
	}
	if len(req.BuildTags) > 0 && req.Waiver == nil {
		return result, ErrUnapprovedBuildTagFilter
	}
	if len(auth.TrustedPubKey) != ed25519.PublicKeySize {
		return result, ErrNoTrustedSuiteBaseline
	}
	keyDigest := sha256.Sum256(auth.TrustedPubKey)
	result.TrustedPubKeySHA256 = hex.EncodeToString(keyDigest[:])
	if !strings.EqualFold(result.TrustedPubKeySHA256, DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256) {
		return result, ErrUntrustedKeyOrPolicyRotation
	}
	if strings.TrimSpace(auth.ExpectedWaiverPubKeySHA256) == "" ||
		!strings.EqualFold(auth.ExpectedWaiverPubKeySHA256, result.TrustedPubKeySHA256) {
		return result, ErrUntrustedKeyOrPolicyRotation
	}
	waiver := req.Waiver
	if waiver == nil {
		return result, ErrWaiverAuthorizationMismatch
	}
	if strings.TrimSpace(waiver.OperatorID) == "" || strings.TrimSpace(waiver.Reason) == "" ||
		strings.TrimSpace(waiver.RepositoryID) == "" || strings.TrimSpace(waiver.TrustedBaseCommitOID) == "" ||
		!validSuiteDigest(waiver.TrustManifestSHA256) {
		return result, ErrWaiverAuthorizationMismatch
	}
	if waiver.RepositoryID != auth.RepositoryID ||
		waiver.TrustedBaseCommitOID != auth.TrustedBaseCommitOID ||
		!strings.EqualFold(waiver.TrustManifestSHA256, auth.TrustManifestSHA256) {
		return result, ErrWaiverAuthorizationMismatch
	}
	if waiver.IssuedAtUTC.IsZero() || waiver.ExpiresAtUTC.IsZero() || nowUTC.Before(waiver.IssuedAtUTC) || !nowUTC.Before(waiver.ExpiresAtUTC) {
		return result, ErrWaiverAuthorizationMismatch
	}
	payload := CanonicalSuiteWaiverPayload(*waiver)
	authorization := payload
	if len(waiver.Authorization) > 0 {
		authorization = waiver.Authorization
		if !stringBytesEqual(authorization, payload) {
			return result, ErrWaiverAuthorizationMismatch
		}
	}
	if len(waiver.Signature) != ed25519.SignatureSize || !ed25519.Verify(auth.TrustedPubKey, authorization, waiver.Signature) {
		return result, ErrWaiverAuthorizationMismatch
	}
	if waiver.Scope != req.Scope || !suiteStringSubset(req.SkipFlags, waiver.ApprovedSkipFlags) ||
		!suiteStringSubset(req.BuildTags, waiver.ApprovedBuildTags) || req.TimeoutSeconds > waiver.MaxTimeoutSeconds {
		return result, ErrWaiverAuthorizationMismatch
	}
	result.Passed = true
	result.Valid = true
	result.WaiverApplied = true
	result.Reason = "waiver_applied"
	return result, nil
}

// CanonicalSuiteWaiverPayload encodes the operator-authorized waiver tuple.
func CanonicalSuiteWaiverPayload(waiver SuiteWaiver) []byte {
	skips := strings.Join(sortedSuiteStrings(waiver.ApprovedSkipFlags), ",")
	tags := strings.Join(sortedSuiteStrings(waiver.ApprovedBuildTags), ",")
	return lengthPrefixSuiteStrings(
		waiver.OperatorID,
		waiver.RepositoryID,
		waiver.TrustedBaseCommitOID,
		waiver.TrustManifestSHA256,
		waiver.Scope,
		skips,
		tags,
		fmt.Sprintf("%d", waiver.MaxTimeoutSeconds),
		waiver.IssuedAtUTC.UTC().Format(time.RFC3339Nano),
		waiver.ExpiresAtUTC.UTC().Format(time.RFC3339Nano),
		waiver.Reason,
	)
}

func validSuiteDigest(raw string) bool {
	decoded, err := hex.DecodeString(strings.TrimSpace(raw))
	return err == nil && len(decoded) == sha256.Size
}

// ValidateSuiteGovernancePolicy is the policy-shaped wrapper around
// EvaluateSuiteGovernance.
func ValidateSuiteGovernancePolicy(nowUTC time.Time, req SuiteGovernanceRequest, auth TrustedSuiteGovernanceAuthority) (SuiteGovernanceResult, error) {
	return EvaluateSuiteGovernance(nowUTC, req, auth)
}

// ValidateParallelismExperiment rejects unbounded or quality-gate-bypassing
// parallelism experiments.
func ValidateParallelismExperiment(spec ParallelismExperimentSpec) error {
	if spec.GatesBypassed != 0 || spec.Bypasses != 0 {
		return errors.New("parallelism experiment must not bypass gates")
	}
	if spec.CurrentParallelism <= 0 || spec.ProposedParallelism <= 0 {
		return errors.New("parallelism values must be positive")
	}
	if spec.BaselineSamples <= 0 || spec.CandidateSamples <= 0 {
		return errors.New("parallelism experiment requires baseline and candidate samples")
	}
	if spec.TimeoutSeconds < 0 {
		return ErrInvalidSuiteTimeout
	}
	return nil
}

func lengthPrefixSuiteStrings(values ...string) []byte {
	out := []byte{}
	var size [8]byte
	for _, value := range values {
		binary.BigEndian.PutUint64(size[:], uint64(len(value)))
		out = append(out, size[:]...)
		out = append(out, value...)
	}
	return out
}

func suiteStringSubset(actual, approved []string) bool {
	allowed := map[string]bool{}
	for _, value := range approved {
		allowed[value] = true
	}
	for _, value := range actual {
		if !allowed[value] {
			return false
		}
	}
	return true
}

func sortedSuiteStrings(values []string) []string {
	out := append([]string(nil), values...)
	sort.Strings(out)
	return out
}

func stringBytesEqual(left, right []byte) bool {
	if len(left) != len(right) {
		return false
	}
	for i := range left {
		if left[i] != right[i] {
			return false
		}
	}
	return true
}
