package art

import (
	"os"
	"path/filepath"
	"testing"

	"github.com/softwaresalt/GSD/internal/detectors"
)

func TestART01SectionMarkersDetector(t *testing.T) {
	tmp := t.TempDir()
	docsDir := filepath.Join(tmp, "docs")
	_ = os.MkdirAll(docsDir, 0o755)

	validMD := "# Doc\n<!-- BEGIN:intro -->\nHello world\n<!-- END:intro -->\n```markdown\n<!-- BEGIN:ignored_in_fence -->\n```\n"
	_ = os.WriteFile(filepath.Join(docsDir, "valid.md"), []byte(validMD), 0o644)

	brokenMD := "# Broken\n<!-- BEGIN:sec1 -->\n<!-- END:sec1 -->\n<!-- BEGIN:unclosed -->\nSome text\n<!-- END:orphan -->\n"
	_ = os.WriteFile(filepath.Join(docsDir, "broken.md"), []byte(brokenMD), 0o644)

	ctxValid := detectors.NewDetectorContext(tmp)
	ctxValid.TargetFiles = []string{"docs/valid.md"}
	if findings := Detect(ctxValid); len(findings) != 0 {
		t.Fatalf("expected 0 findings on valid.md, got %+v", findings)
	}

	ctxBroken := detectors.NewDetectorContext(tmp)
	ctxBroken.TargetFiles = []string{"docs/broken.md"}
	ctxBroken.DetectorMetadata = map[string]any{
		"required_sections": map[string][]string{
			"docs/broken.md": {"missing_req"},
		},
	}
	findings := Detect(ctxBroken)
	if len(findings) < 4 {
		t.Fatalf("expected at least 4 findings (empty sec1, mismatched/orphan END, unclosed BEGIN, missing_req), got %d: %+v", len(findings), findings)
	}
}
