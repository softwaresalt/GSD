package gates

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const (
	offlineSuitePublicKeyHex      = "3e77d21f2eecfbda929e45c6f4dff3024f6aec6227a6476f0188eda8c6161439"
	offlineSuitePublicKeySHA256   = "73e249f518b55bfb9ce47a95f464e51532c52444ace83bc52bbda50e48a435aa"
	offlineSuiteBaselineSHA256    = "be74eac9a36b6f33b44ea3d115412d91af1224e2a71e114d4f7e2e7afcaa306e"
	offlineSuiteManifestSignature = "057b641d1c26379ec5db9f4099547ea63bfe1038e10d255fa768f201155f52ceb86e1a61e300d8e17e3fc9b5e8cbc26b8812c685b9db422f2058293051bc990c"
)

func TestSuiteGovernance(t *testing.T) {
	const marker = "240.004-T:TestSuiteGovernance"

	t.Run("preflight and histogram", func(t *testing.T) {
		order := []string{}
		stages := []PreflightStageSpec{
			{Name: "env_check", Run: func(context.Context) error { order = append(order, "env_check"); return nil }},
			{Name: "lf_encoding", Run: func(context.Context) error { order = append(order, "lf_encoding"); return nil }},
			{Name: "state_ownership", Run: func(context.Context) error { order = append(order, "state_ownership"); return nil }},
			{Name: "contract_check", Run: func(context.Context) error { order = append(order, "contract_check"); return nil }},
			{Name: "compile_or_test", Run: func(context.Context) error { order = append(order, "compile_or_test"); return nil }},
			{Name: "review", Run: func(context.Context) error { order = append(order, "review"); return nil }},
		}
		report, err := RunOrderedPreflightStages(context.Background(), stages)
		if err != nil || !report.Completed {
			t.Fatalf("%s: preflight: %#v %v", marker, report, err)
		}
		timings, err := ParseGoTestJSONTimings([]byte("{\"Action\":\"pass\",\"Package\":\"p\",\"Test\":\"TestParent\",\"Elapsed\":10}\n{\"Action\":\"pass\",\"Package\":\"p\",\"Test\":\"TestParent/leaf\",\"Elapsed\":0.1}\n"))
		if err != nil {
			t.Fatalf("%s: parse timing: %v", marker, err)
		}
		hist, err := ComputePackageTestHistograms(timings)
		if err != nil || hist["p"].TotalMs != 10000 || hist["p"].TopLevelCount != 1 ||
			hist["p"].SampleCount != 1 || hist["p"].P50Ms != 100 {
			t.Fatalf("%s: histogram: %#v %v", marker, hist, err)
		}
		abortedStages := append([]PreflightStageSpec(nil), stages...)
		abortedStages[0].Run = func(context.Context) error { return errors.New("environment rejected") }
		aborted, err := RunOrderedPreflightStages(context.Background(), abortedStages)
		if err == nil || !aborted.AbortedBeforeCompile || aborted.FailedStage != "env_check" {
			t.Fatalf("%s: incomplete preflight: %#v %v", marker, aborted, err)
		}
	})

	now := time.Date(2026, 11, 23, 0, 0, 0, 0, time.UTC)
	plain := SuiteGovernanceRequest{
		Scope: "all", TimeoutSeconds: 600, MandatoryFullSuiteCIEnabled: true, CompositePassed: true,
	}

	t.Run("composite status is affirmative", func(t *testing.T) {
		for _, request := range []SuiteGovernanceRequest{
			{Scope: "all", TimeoutSeconds: 600, MandatoryFullSuiteCIEnabled: true},
			{Scope: "all", TimeoutSeconds: 600, MandatoryFullSuiteCIEnabled: true, CompositePassed: false, CompositeSuitePassed: false},
		} {
			_, err := EvaluateSuiteGovernance(now, request, TrustedSuiteGovernanceAuthority{})
			if !errors.Is(err, ErrMaskedCompositeSuiteFailure) {
				t.Fatalf("%s: zero composite status accepted: %v", marker, err)
			}
		}
		alias := plain
		alias.CompositePassed = false
		alias.CompositeSuitePassed = true
		result, err := EvaluateSuiteGovernance(now, alias, TrustedSuiteGovernanceAuthority{})
		if err != nil || !result.Passed {
			t.Fatalf("%s: affirmative composite alias failed: %#v %v", marker, result, err)
		}
	})

	t.Run("ordinary trust and baseline guards", func(t *testing.T) {
		result, err := EvaluateSuiteGovernance(now, plain, TrustedSuiteGovernanceAuthority{})
		if err != nil || !result.Passed {
			t.Fatalf("%s: ordinary check failed: %#v %v", marker, result, err)
		}
		badBaseline := plain
		badBaseline.BaselineTimeoutSeconds = 601
		if _, err := EvaluateSuiteGovernance(now, badBaseline, TrustedSuiteGovernanceAuthority{}); !errors.Is(err, ErrBaselineTimeoutMismatch) {
			t.Fatalf("%s: inflated baseline accepted: %v", marker, err)
		}
		zeroTimeout := plain
		zeroTimeout.TimeoutSeconds = 0
		if _, err := EvaluateSuiteGovernance(now, zeroTimeout, TrustedSuiteGovernanceAuthority{}); !errors.Is(err, ErrInvalidSuiteTimeout) {
			t.Fatalf("%s: timeout zero accepted: %v", marker, err)
		}
	})

	t.Run("scope baseline below 600 is authoritative", func(t *testing.T) {
		authority := TrustedSuiteGovernanceAuthority{
			TrustedBaseEstablished: true,
			TrustedBaseCommitOID:   "1111111111111111111111111111111111111111",
			TrustedBaseSource:      "immutable_base_ref",
			ScopeBaselineTimeoutsSec: map[string]int{
				"review": 300,
			},
			DefaultBaselineTimeoutSec: 600,
		}
		request := plain
		request.Scope = "review"
		request.TimeoutSeconds = 300
		result, err := EvaluateSuiteGovernance(now, request, authority)
		if err != nil || !result.Passed || result.AuthoritativeBaselineTimeoutSec != 300 {
			t.Fatalf("%s: lower baseline pass=%#v err=%v", marker, result, err)
		}
		request.TimeoutSeconds = 301
		if result, err = EvaluateSuiteGovernance(now, request, authority); !errors.Is(err, ErrUnapprovedTimeoutIncrease) || result.Passed {
			t.Fatalf("%s: lower baseline overrun passed=%#v err=%v", marker, result, err)
		}
		request.Waiver = &SuiteWaiver{}
		if result, err = EvaluateSuiteGovernance(now, request, authority); !errors.Is(err, ErrNoTrustedSuiteBaseline) || result.Passed {
			t.Fatalf("%s: immutable baseline accepted as signed waiver authority=%#v err=%v", marker, result, err)
		}
	})

	waiver, authority := signedSuiteWaiverFixture(t, now)

	t.Run("offline signed manifest and waiver fixture", func(t *testing.T) {
		manifest := SignedOperatorTrustManifest{
			RepoID:                 "softwaresalt/GSD",
			TrustedBaseOID:         "1111111111111111111111111111111111111111",
			TrustedPubKey:          append([]byte(nil), DefaultSuiteGovernanceRootTrust.RootVerifyPubKey...),
			PubKeySHA256:           offlineSuitePublicKeySHA256,
			BaselineTimeoutsSHA256: offlineSuiteBaselineSHA256,
			Signature:              suiteHexBytes(t, offlineSuiteManifestSignature),
		}
		raw, err := json.Marshal(manifest)
		if err != nil {
			t.Fatal(err)
		}
		verified, err := VerifySignedOperatorTrustManifest(raw, DefaultSuiteGovernanceRootTrust, "softwaresalt/GSD")
		if err != nil || !verified.SignatureValid {
			t.Fatalf("%s: trust manifest: %#v %v", marker, verified, err)
		}
		trailing := append(append([]byte(nil), raw...), []byte("{}")...)
		if _, err := VerifySignedOperatorTrustManifest(trailing, DefaultSuiteGovernanceRootTrust, "softwaresalt/GSD"); err == nil {
			t.Fatalf("%s: trailing manifest JSON accepted", marker)
		}

		request := plain
		request.TimeoutSeconds = 900
		request.SkipFlags = []string{"TestSlow"}
		request.BuildTags = []string{"integration"}
		request.Waiver = &waiver
		restore := withSuiteWaiverKeyPin(authority.ExpectedWaiverPubKeySHA256)
		defer restore()
		result, err := EvaluateSuiteGovernance(now, request, authority)
		if err != nil || !result.Passed || !result.WaiverApplied {
			t.Fatalf("%s: waiver policy: %#v %v", marker, result, err)
		}
	})

	t.Run("forged CI and key rotation are refused", func(t *testing.T) {
		eventRoot := t.TempDir()
		eventPath := filepath.Join(eventRoot, "event.json")
		if err := os.WriteFile(eventPath, []byte(`{"pull_request":{"base":{"sha":"candidate-head"}}}`), 0o600); err != nil {
			t.Fatal(err)
		}
		t.Setenv("GITHUB_EVENT_PATH", eventPath)
		forged := plain
		forged.SkipFlags = []string{"TestSlow"}
		forged.Waiver = &waiver
		if _, err := EvaluateSuiteGovernance(now, forged, TrustedSuiteGovernanceAuthority{
			TrustedBaseSource: "github_event",
		}); !errors.Is(err, ErrNoTrustedSuiteBaseline) {
			t.Fatalf("%s: forged event established trust: %v", marker, err)
		}

		rotated := authority
		rotated.TrustedPubKey = ed25519.PublicKey(make([]byte, ed25519.PublicKeySize))
		rotated.TrustedPubKey[0] = 1
		rotated.ExpectedWaiverPubKeySHA256 = offlineSuitePublicKeySHA256
		forged.TimeoutSeconds = 900
		if _, err := EvaluateSuiteGovernance(now, forged, rotated); !errors.Is(err, ErrUntrustedKeyOrPolicyRotation) {
			t.Fatalf("%s: rotated key accepted: %v", marker, err)
		}
	})

	t.Run("candidate policy rotation is waiver-only", func(t *testing.T) {
		rotated := authority
		rotated.CandidateBranchModifiedKeyOrPolicy = true
		result, err := EvaluateSuiteGovernance(now, plain, rotated)
		if err != nil || !result.Passed || !result.CandidateConfigDeltaUnwaived {
			t.Fatalf("%s: unwaived policy rotation: %#v %v", marker, result, err)
		}
		request := plain
		request.TimeoutSeconds = 900
		request.Waiver = &waiver
		request.SkipFlags = []string{"TestSlow"}
		request.BuildTags = []string{"integration"}
		restore := withSuiteWaiverKeyPin(authority.ExpectedWaiverPubKeySHA256)
		defer restore()
		if _, err := EvaluateSuiteGovernance(now, request, rotated); !errors.Is(err, ErrUntrustedKeyOrPolicyRotation) {
			t.Fatalf("%s: waived policy rotation accepted: %v", marker, err)
		}
	})

	t.Run("waiver identity binding rejects replay", func(t *testing.T) {
		restore := withSuiteWaiverKeyPin(authority.ExpectedWaiverPubKeySHA256)
		defer restore()
		request := plain
		request.TimeoutSeconds = 900
		request.Waiver = &waiver
		for name, mutate := range map[string]func(*TrustedSuiteGovernanceAuthority){
			"cross repository": func(candidate *TrustedSuiteGovernanceAuthority) {
				candidate.RepositoryID = "example/other-repository"
			},
			"cross trusted base": func(candidate *TrustedSuiteGovernanceAuthority) {
				candidate.TrustedBaseCommitOID = "2222222222222222222222222222222222222222"
			},
			"cross trust manifest": func(candidate *TrustedSuiteGovernanceAuthority) {
				candidate.TrustManifestSHA256 = strings.Repeat("a", sha256.Size*2)
			},
		} {
			t.Run(name, func(t *testing.T) {
				candidate := authority
				mutate(&candidate)
				if _, err := EvaluateSuiteGovernance(now, request, candidate); !errors.Is(err, ErrWaiverAuthorizationMismatch) {
					t.Fatalf("%s: bound waiver replay accepted: %v", marker, err)
				}
			})
		}
	})
}

func signedSuiteWaiverFixture(t *testing.T, now time.Time) (SuiteWaiver, TrustedSuiteGovernanceAuthority) {
	t.Helper()
	pub, private, err := ed25519.GenerateKey(rand.Reader)
	if err != nil {
		t.Fatal(err)
	}
	keyDigest := sha256.Sum256(pub)
	manifestDigest := sha256.Sum256([]byte("signed suite trust manifest fixture"))
	authority := TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished: true,
		TrustedPubKey:          pub,
		RepositoryID:           "softwaresalt/GSD",
		TrustedBaseCommitOID:   "1111111111111111111111111111111111111111",
		TrustManifestSHA256:    hex.EncodeToString(manifestDigest[:]),
		TrustedBaseSource:      "signed_operator_trust_manifest",
		ScopeBaselineTimeoutsSec: map[string]int{
			"all": 600,
		},
		DefaultBaselineTimeoutSec:  600,
		ExpectedWaiverPubKeySHA256: hex.EncodeToString(keyDigest[:]),
	}
	waiver := SuiteWaiver{
		OperatorID:           "suite-governance-offline-fixture",
		RepositoryID:         authority.RepositoryID,
		TrustedBaseCommitOID: authority.TrustedBaseCommitOID,
		TrustManifestSHA256:  authority.TrustManifestSHA256,
		Scope:                "all",
		ApprovedSkipFlags:    []string{"TestSlow"},
		ApprovedBuildTags:    []string{"integration"},
		MaxTimeoutSeconds:    900,
		IssuedAtUTC:          now.Add(-time.Minute),
		ExpiresAtUTC:         now.Add(time.Hour),
		Reason:               "review-cycle offline fixture",
	}
	waiver.Authorization = CanonicalSuiteWaiverPayload(waiver)
	waiver.Signature = ed25519.Sign(private, waiver.Authorization)
	return waiver, authority
}

func withSuiteWaiverKeyPin(digest string) func() {
	previous := DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256
	DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256 = digest
	return func() {
		DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256 = previous
	}
}

func suiteHexBytes(t *testing.T, value string) []byte {
	t.Helper()
	raw, err := hex.DecodeString(value)
	if err != nil {
		t.Fatal(err)
	}
	return raw
}

func TestSuiteGovernanceRootTrustPin(t *testing.T) {
	if got := hex.EncodeToString(DefaultSuiteGovernanceRootTrust.RootVerifyPubKey); got != offlineSuitePublicKeyHex {
		t.Fatalf("root public key = %s, want %s", got, offlineSuitePublicKeyHex)
	}
	sum := sha256.Sum256(DefaultSuiteGovernanceRootTrust.RootVerifyPubKey)
	if got := hex.EncodeToString(sum[:]); got != offlineSuitePublicKeySHA256 {
		t.Fatalf("root public-key SHA-256 = %s, want %s", got, offlineSuitePublicKeySHA256)
	}
	if DefaultSuiteGovernanceRootTrust.CanonicalWaiverPubKeySHA256 != offlineSuitePublicKeySHA256 ||
		DefaultSuiteGovernanceRootTrust.CanonicalBaselineTimeoutsSHA256 != offlineSuiteBaselineSHA256 {
		t.Fatalf("root trust digest pin drifted: %#v", DefaultSuiteGovernanceRootTrust)
	}
}
