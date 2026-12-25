package docsonlycheck

import "testing"

func TestFrontmatterFingerprintsTreatArtifactSchemaOneAsAbsent(t *testing.T) {
	protected := func(stamp string) string {
		t.Helper()
		_, digest, err := FrontmatterFingerprints("task.md", []byte("---\nid: 001.001-T\ntitle: Docs task\n"+stamp+"---\nBody\n"))
		if err != nil {
			t.Fatal(err)
		}
		return digest
	}
	unstamped := protected("")
	if got := protected("artifact_schema: 1\n"); got != unstamped {
		t.Fatal("adding artifact_schema: 1 changed the protected frontmatter")
	}
	for _, stamp := range []string{"artifact_schema: 2\n", "artifact_schema: \"1\"\n"} {
		if protected(stamp) == unstamped {
			t.Fatalf("%q must remain a protected change", stamp)
		}
	}
}
