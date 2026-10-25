package verifyworkspace

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

const harnessArchitectTemplatePath = "templates/skills/harness-architect/SKILL.md.tmpl"

func TestHarnessArchitectTemplatePinnedLF(t *testing.T) {
	repo, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatalf("resolve repo root: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	cmd := exec.CommandContext(ctx, "git", "check-attr", "text", "eol", "--", harnessArchitectTemplatePath)
	cmd.Dir = repo
	cmd.Env = append(os.Environ(), "GIT_CONFIG_NOSYSTEM=1", "LC_ALL=C")
	out, err := cmd.Output()
	if err != nil {
		t.Fatalf("git check-attr failed: %v", err)
	}

	got := string(out)
	for _, want := range []string{
		harnessArchitectTemplatePath + ": text: set",
		harnessArchitectTemplatePath + ": eol: lf",
	} {
		if !strings.Contains(got, want) {
			t.Errorf("check-attr output missing %q; got:\n%s", want, got)
		}
	}
}
