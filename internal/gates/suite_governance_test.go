package gates

import (
	"context"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/binary"
	"encoding/json"
	"testing"
	"time"
)

func TestSuiteGovernance(t *testing.T) {
	const marker = "240.004-T:TestSuiteGovernance"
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
	if err != nil || hist["p"].TotalMs != 10000 || hist["p"].TopLevelCount != 1 || hist["p"].SampleCount != 1 || hist["p"].P50Ms != 100 {
		t.Fatalf("%s: histogram: %#v %v", marker, hist, err)
	}
	_, err = EvaluateSuiteGovernance(time.Now().UTC(), SuiteGovernanceRequest{
		Scope: "all", TimeoutSeconds: 600, MandatoryFullSuiteCIEnabled: true, CompositePassed: true,
		SkipFlags: []string{"TestSlow"}, Waiver: &SuiteWaiver{},
	}, TrustedSuiteGovernanceAuthority{})
	if !errorsIs(err, ErrNoTrustedSuiteBaseline) {
		t.Fatalf("%s: waiver without trust accepted: %v", marker, err)
	}
	plain, err := EvaluateSuiteGovernance(time.Now().UTC(), SuiteGovernanceRequest{
		Scope: "all", TimeoutSeconds: 600, MandatoryFullSuiteCIEnabled: true, CompositePassed: true,
	}, TrustedSuiteGovernanceAuthority{})
	if err != nil || !plain.Passed {
		t.Fatalf("%s: ordinary check failed: %#v %v", marker, plain, err)
	}

	rootPub, rootPriv, _ := ed25519.GenerateKey(rand.Reader)
	waiverPub, waiverPriv, _ := ed25519.GenerateKey(rand.Reader)
	baseHash := sha256.Sum256([]byte(`{"all":600}`))
	manifest := SignedOperatorTrustManifest{RepoID: "o/r", TrustedBaseOID: "abc", TrustedPubKey: waiverPub, BaselineTimeoutsSHA256: hexString(baseHash[:])}
	keyHash := sha256.Sum256(waiverPub)
	manifest.PubKeySHA256 = hexString(keyHash[:])
	payload := operatorTrustPayload(manifest.RepoID, manifest.TrustedBaseOID, manifest.PubKeySHA256, manifest.BaselineTimeoutsSHA256)
	manifest.Signature = ed25519.Sign(rootPriv, payload)
	raw, _ := json.Marshal(manifest)
	verified, err := VerifySignedOperatorTrustManifest(raw, SuiteGovernanceRootTrust{RootVerifyPubKey: rootPub}, "o/r")
	if err != nil || !verified.SignatureValid {
		t.Fatalf("%s: trust manifest: %#v %v", marker, verified, err)
	}
	now := time.Now().UTC().Truncate(time.Second)
	waiver := &SuiteWaiver{
		OperatorID: "operator", Scope: "all", ApprovedSkipFlags: []string{"TestSlow"},
		ApprovedBuildTags: []string{"integration"}, MaxTimeoutSeconds: 900,
		IssuedAtUTC: now.Add(-time.Second), ExpiresAtUTC: now.Add(time.Minute), Reason: "bounded experiment",
	}
	waiver.Authorization = CanonicalSuiteWaiverPayload(*waiver)
	waiver.Signature = ed25519.Sign(waiverPriv, waiver.Authorization)
	res, err := EvaluateSuiteGovernance(now, SuiteGovernanceRequest{
		Scope: "all", TimeoutSeconds: 900, MandatoryFullSuiteCIEnabled: true, CompositePassed: true,
		SkipFlags: []string{"TestSlow"}, BuildTags: []string{"integration"}, Waiver: waiver,
	}, TrustedSuiteGovernanceAuthority{
		TrustedBaseEstablished: true, TrustedPubKey: waiverPub, TrustedBaseCommitOID: "abc",
		TrustedBaseSource: "signed_operator_trust_manifest", ScopeBaselineTimeoutsSec: map[string]int{"all": 600},
	})
	if err != nil || !res.Passed || !res.WaiverApplied {
		t.Fatalf("%s: waiver policy: %#v %v", marker, res, err)
	}
}

func errorsIs(err, target error) bool {
	return err == target || (err != nil && target != nil && len(err.Error()) >= len(target.Error()) && err.Error()[:len(target.Error())] == target.Error())
}

func hexString(raw []byte) string {
	const digits = "0123456789abcdef"
	out := make([]byte, len(raw)*2)
	for i, b := range raw {
		out[i*2] = digits[b>>4]
		out[i*2+1] = digits[b&15]
	}
	return string(out)
}

func operatorTrustPayload(values ...string) []byte {
	out := []byte{}
	var lenbuf [8]byte
	for _, value := range values {
		binary.BigEndian.PutUint64(lenbuf[:], uint64(len(value)))
		out = append(out, lenbuf[:]...)
		out = append(out, value...)
	}
	return out
}
