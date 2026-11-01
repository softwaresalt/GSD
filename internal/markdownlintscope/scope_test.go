package markdownlintscope

import (
	"os"
	"path/filepath"
	"regexp"
	"runtime"
	"strings"
	"testing"
)

func root(t *testing.T) string {
	t.Helper()
	_, file, _, ok := runtime.Caller(0)
	if !ok {
		t.Fatal("runtime.Caller failed")
	}
	return filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
}

func read(t *testing.T, rel string) string {
	t.Helper()
	b, err := os.ReadFile(filepath.Join(root(t), filepath.FromSlash(rel)))
	if err != nil {
		t.Fatalf("read %s: %v", rel, err)
	}
	return strings.ReplaceAll(string(b), "\r\n", "\n")
}

func match(t *testing.T, rel, pattern string) string {
	t.Helper()
	m := regexp.MustCompile(pattern).FindStringSubmatch(read(t, rel))
	if m == nil {
		t.Fatalf("%s: pattern %q not found", rel, pattern)
	}
	return m[1]
}

func TestSharedScopeEquivalence(t *testing.T) {
	sh := "scripts/markdownlint-changed.sh"
	ps := "scripts/markdownlint-changed.ps1"

	shVer := match(t, sh, `MARKDOWNLINT_VERSION="([^"]+)"`)
	psVer := match(t, ps, `\$MarkdownlintVersion = '([^']+)'`)
	if shVer != psVer {
		t.Fatalf("pinned version differs: sh=%s ps1=%s", shVer, psVer)
	}
	ci := read(t, ".github/workflows/ci.yml")
	if !strings.Contains(ci, "npm install -g markdownlint-cli@"+shVer+"\n") {
		t.Fatalf("CI does not install markdownlint-cli@%s", shVer)
	}

	shCfg := match(t, sh, `MARKDOWNLINT_CONFIG="([^"]+)"`)
	psCfg := match(t, ps, `\$MarkdownlintConfig = '([^']+)'`)
	if shCfg != ".markdownlint.json" || psCfg != shCfg {
		t.Fatalf("config path differs: sh=%s ps1=%s", shCfg, psCfg)
	}

	selector := "git diff --name-only -z --diff-filter=ACMR"
	for _, rel := range []string{sh, ps} {
		body := read(t, rel)
		if !strings.Contains(body, selector) || !strings.Contains(body, "git merge-base") || !strings.Contains(body, "'*.md'") {
			t.Fatalf("%s does not use the shared selector", rel)
		}
	}
}

func TestCarriersUseSharedScript(t *testing.T) {
	if !strings.Contains(read(t, ".githooks/pre-push.sh"), "scripts/markdownlint-changed.sh") {
		t.Fatal("pre-push.sh must call the shared script")
	}
	if !strings.Contains(read(t, ".githooks/pre-push.ps1"), "markdownlint-changed.ps1") {
		t.Fatal("pre-push.ps1 must call the shared script")
	}
	for _, rel := range []string{".githooks/pre-push.sh", ".githooks/pre-push.ps1"} {
		if strings.Contains(read(t, rel), "skipping Markdown lint gate") {
			t.Fatalf("%s still fails open on missing markdownlint", rel)
		}
	}

	ci := read(t, ".github/workflows/ci.yml")
	if !strings.Contains(ci, "bash scripts/markdownlint-changed.sh") {
		t.Fatal("CI must run the shared script")
	}
	job := ci[strings.Index(ci, "\n  markdownlint:"):]
	job = job[:strings.Index(job, "\n  topology-check:")]
	if !strings.Contains(job, "fetch-depth: 0") {
		t.Fatal("markdownlint CI job needs fetch-depth: 0 for merge-base")
	}
	if !regexp.MustCompile(`(?m)^on:\n(?:.*\n)*?  pull_request:`).MatchString(ci) {
		t.Fatal("CI must run on pull_request")
	}
	if !strings.Contains(ci, "needs: [changes, test, markdownlint, topology-check, copilot-review]") {
		t.Fatal("ci-gate must aggregate the markdownlint job")
	}
}

func TestMissingLinterMessage(t *testing.T) {
	for _, rel := range []string{"scripts/markdownlint-changed.sh", "scripts/markdownlint-changed.ps1"} {
		body := read(t, rel)
		if !strings.Contains(body, "npm install -g markdownlint-cli@") || !strings.Contains(body, "git push --no-verify") {
			t.Fatalf("%s missing-linter message lacks install command or escape hatch", rel)
		}
	}
}
