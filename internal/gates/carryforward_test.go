package gates

import (
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"runtime"
	"strings"
	"testing"
)

func cfRunGit(t *testing.T, dir string, stdin string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", append([]string{"-C", dir}, args...)...)
	if stdin != "" {
		cmd.Stdin = strings.NewReader(stdin)
	}
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %v failed: %v\n%s", args, err, out)
	}
	return strings.TrimSpace(string(out))
}

func cfInitRepo(t *testing.T) string {
	t.Helper()
	dir := t.TempDir()
	cfRunGit(t, dir, "", "init", "-q")
	cfRunGit(t, dir, "", "config", "user.email", "t@example.com")
	cfRunGit(t, dir, "", "config", "user.name", "t")
	cfRunGit(t, dir, "", "config", "commit.gpgsign", "false")
	cfRunGit(t, dir, "", "config", "core.autocrlf", "false")
	return dir
}

func cfWrite(t *testing.T, dir, rel, content string) {
	t.Helper()
	p := filepath.Join(dir, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatal(err)
	}
}

func cfCommit(t *testing.T, dir string) string {
	t.Helper()
	cfRunGit(t, dir, "", "add", "-A")
	cfRunGit(t, dir, "", "commit", "-q", "--allow-empty", "-m", "c")
	return cfRunGit(t, dir, "", "rev-parse", "HEAD")
}

func cfRepoWithConfig(t *testing.T, content string) (string, string) {
	t.Helper()
	dir := cfInitRepo(t)
	cfWrite(t, dir, "README.md", "x\n")
	cfWrite(t, dir, CarryForwardConfigPath, content)
	return dir, cfCommit(t, dir)
}

func assertBuiltinsOnly(t *testing.T, cfg CarryForwardConfig) {
	t.Helper()
	if cfg.Source != CarryForwardSourceBuiltinFallback {
		t.Errorf("source = %q, want builtin-fallback", cfg.Source)
	}
	if cfg.Warning == "" {
		t.Error("expected a warning")
	}
	if !reflect.DeepEqual(cfg.Files, []string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"}) {
		t.Errorf("files = %v, want built-in self path plus Part A files", cfg.Files)
	}
	if !reflect.DeepEqual(cfg.Directories, []string{".backlogit/", ".gsd/checkpoints/amendments/"}) {
		t.Errorf("directories = %v, want backlog prefix and the amendment store", cfg.Directories)
	}
}

func TestLoadCarryForwardConfigValid(t *testing.T) {
	dir, sha := cfRepoWithConfig(t, "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n  - .gsd/carry-forward.yaml\ndirectories:\n  - .gsd/notes/\n")
	cfg := LoadCarryForwardConfig(dir, ".backlogit")
	if cfg.Source != CarryForwardSourceHead || cfg.Warning != "" || cfg.HeadSHA != sha {
		t.Fatalf("unexpected result: %+v", cfg)
	}
	if want := []string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"}; !reflect.DeepEqual(cfg.Files, want) {
		t.Errorf("files = %v, want %v", cfg.Files, want)
	}
	if want := []string{".backlogit/", ".gsd/checkpoints/amendments/", ".gsd/notes/"}; !reflect.DeepEqual(cfg.Directories, want) {
		t.Errorf("directories = %v, want %v", cfg.Directories, want)
	}
}

func TestLoadCarryForwardConfigCRLFBlob(t *testing.T) {
	dir, _ := cfRepoWithConfig(t, "schema_version: 1.0.0\r\nfiles:\r\n  - .gsd/config.yaml\r\n")
	cfg := LoadCarryForwardConfig(dir, ".backlogit/")
	if cfg.Source != CarryForwardSourceHead || !reflect.DeepEqual(cfg.Files, []string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"}) {
		t.Fatalf("unexpected result: %+v", cfg)
	}
}

func TestLoadCarryForwardConfigIgnoresWorkingTreeContent(t *testing.T) {
	dir, _ := cfRepoWithConfig(t, "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n")
	cfWrite(t, dir, CarryForwardConfigPath, "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n  - .gsd/widened.yaml\n")
	cfg := LoadCarryForwardConfig(dir, ".backlogit/")
	if !reflect.DeepEqual(cfg.Files, []string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"}) {
		t.Fatalf("working-tree widening leaked into the effective set: %v", cfg.Files)
	}
}

func TestLoadCarryForwardConfigIgnoresStagedContent(t *testing.T) {
	dir, _ := cfRepoWithConfig(t, "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n")
	cfWrite(t, dir, CarryForwardConfigPath, "schema_version: 1.0.0\nfiles:\n  - .gsd/widened.yaml\n")
	cfRunGit(t, dir, "", "add", CarryForwardConfigPath)
	cfg := LoadCarryForwardConfig(dir, ".backlogit/")
	if !reflect.DeepEqual(cfg.Files, []string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"}) {
		t.Fatalf("staged widening leaked into the effective set: %v", cfg.Files)
	}
}

func TestLoadCarryForwardConfigFailuresFallBackToBuiltins(t *testing.T) {
	many := "schema_version: 1.0.0\nfiles:\n"
	for i := 0; i < 33; i++ {
		many += "  - .gsd/f" + string(rune('a'+i/26)) + string(rune('a'+i%26)) + "\n"
	}
	cases := map[string]string{
		"invalid-yaml":            "schema_version: [1.0.0\nfiles: {",
		"non-mapping-root":        "- .gsd/config.yaml\n",
		"empty-file":              "",
		"missing-version":         "files:\n  - .gsd/config.yaml\n",
		"wrong-version":           "schema_version: 2.0.0\nfiles:\n  - .gsd/config.yaml\n",
		"numeric-version":         "schema_version: 1\nfiles:\n  - .gsd/config.yaml\n",
		"unknown-key":             "schema_version: 1.0.0\nglobs:\n  - .gsd/*\n",
		"duplicate-key":           "schema_version: 1.0.0\nfiles:\n  - .gsd/a\nfiles:\n  - .gsd/b\n",
		"non-string-entry":        "schema_version: 1.0.0\nfiles:\n  - 42\n",
		"files-not-list":          "schema_version: 1.0.0\nfiles: .gsd/config.yaml\n",
		"outside-allowlist":       "schema_version: 1.0.0\nfiles:\n  - src/main.go\n",
		"deny-registry":           "schema_version: 1.0.0\nfiles:\n  - .gsd/backlog-registry.yaml\n",
		"deny-registry-case":      "schema_version: 1.0.0\nfiles:\n  - .gsd/Backlog-Registry.YAML\n",
		"deny-marker":             "schema_version: 1.0.0\nfiles:\n  - .gsd/stage-worktree-marker.yaml\n",
		"deny-gates-dir":          "schema_version: 1.0.0\ndirectories:\n  - .gsd/gates/\n",
		"deny-gates-child":        "schema_version: 1.0.0\nfiles:\n  - .gsd/gates/e.json\n",
		"bare-gsd-dir":            "schema_version: 1.0.0\ndirectories:\n  - .gsd/\n",
		"dir-no-trailing-slash":   "schema_version: 1.0.0\ndirectories:\n  - .gsd/notes\n",
		"traversal-dotdot":        "schema_version: 1.0.0\nfiles:\n  - .gsd/../src/a.go\n",
		"traversal-dot":           "schema_version: 1.0.0\nfiles:\n  - .gsd/./config.yaml\n",
		"empty-segment":           "schema_version: 1.0.0\nfiles:\n  - .gsd//config.yaml\n",
		"absolute":                "schema_version: 1.0.0\nfiles:\n  - /.gsd/config.yaml\n",
		"drive":                   "schema_version: 1.0.0\nfiles:\n  - C:/.gsd/config.yaml\n",
		"colon":                   "schema_version: 1.0.0\nfiles:\n  - .gsd/a:b\n",
		"backslash":               "schema_version: 1.0.0\nfiles:\n  - '.gsd\\config.yaml'\n",
		"dot-git":                 "schema_version: 1.0.0\nfiles:\n  - .gsd/.git/config\n",
		"glob":                    "schema_version: 1.0.0\nfiles:\n  - .gsd/*.yaml\n",
		"duplicates":              "schema_version: 1.0.0\nfiles:\n  - .gsd/a.yaml\n  - .gsd/a.yaml\n",
		"too-many-entries":        many,
		"one-bad-entry-voids-all": "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n  - src/x.go\n",
	}
	for name, content := range cases {
		t.Run(name, func(t *testing.T) {
			dir, _ := cfRepoWithConfig(t, content)
			assertBuiltinsOnly(t, LoadCarryForwardConfig(dir, ".backlogit/"))
		})
	}
}

func TestLoadCarryForwardConfigMissingAndUntracked(t *testing.T) {
	dir := cfInitRepo(t)
	cfWrite(t, dir, "README.md", "x\n")
	cfCommit(t, dir)
	assertBuiltinsOnly(t, LoadCarryForwardConfig(dir, ".backlogit/"))

	// Untracked-only (valid content, not in HEAD) must not widen anything.
	cfWrite(t, dir, CarryForwardConfigPath, "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n")
	assertBuiltinsOnly(t, LoadCarryForwardConfig(dir, ".backlogit/"))

	// Staged-only (added to the index, not committed) must not widen anything either.
	cfRunGit(t, dir, "", "add", CarryForwardConfigPath)
	assertBuiltinsOnly(t, LoadCarryForwardConfig(dir, ".backlogit/"))
}

func TestLoadCarryForwardConfigNoHEAD(t *testing.T) {
	dir := cfInitRepo(t)
	assertBuiltinsOnly(t, LoadCarryForwardConfig(dir, ".backlogit/"))
}

func TestLoadCarryForwardConfigNotARepository(t *testing.T) {
	assertBuiltinsOnly(t, LoadCarryForwardConfig(t.TempDir(), ".backlogit/"))
}

func TestLoadCarryForwardConfigRejectsSymlinkAndSubmoduleBlobs(t *testing.T) {
	valid := "schema_version: 1.0.0\nfiles:\n  - .gsd/config.yaml\n"
	for name, mode := range map[string]string{"symlink": "120000", "executable-ok-control": "100755", "submodule": "160000"} {
		t.Run(name, func(t *testing.T) {
			dir := cfInitRepo(t)
			cfWrite(t, dir, "README.md", "x\n")
			oid := cfRunGit(t, dir, valid, "hash-object", "-w", "--stdin")
			if mode == "160000" {
				oid = strings.Repeat("a", 40)
			}
			cfRunGit(t, dir, "", "update-index", "--add", "--cacheinfo", mode+","+oid+","+CarryForwardConfigPath)
			cfRunGit(t, dir, "", "commit", "-q", "-m", "c")
			cfg := LoadCarryForwardConfig(dir, ".backlogit/")
			if mode == "100755" {
				if cfg.Source != CarryForwardSourceHead {
					t.Fatalf("executable regular blob should load: %+v", cfg)
				}
				return
			}
			assertBuiltinsOnly(t, cfg)
		})
	}
}

func TestLoadCarryForwardConfigRejectsOversizeBlob(t *testing.T) {
	content := "schema_version: 1.0.0\n# " + strings.Repeat("x", 64*1024) + "\n"
	dir, _ := cfRepoWithConfig(t, content)
	assertBuiltinsOnly(t, LoadCarryForwardConfig(dir, ".backlogit/"))
}

func TestCarryForwardSchemaValidatorParity(t *testing.T) {
	_, file, _, _ := runtime.Caller(0)
	root := filepath.Clean(filepath.Join(filepath.Dir(file), "..", ".."))
	raw, err := os.ReadFile(filepath.Join(root, "tests", "fixtures", "carry_forward_cases.json"))
	if err != nil {
		t.Fatal(err)
	}
	var cases []struct {
		Name  string         `json:"name"`
		Valid bool           `json:"valid"`
		Doc   map[string]any `json:"doc"`
	}
	if err := json.Unmarshal(raw, &cases); err != nil {
		t.Fatal(err)
	}
	for _, c := range cases {
		doc, err := json.Marshal(c.Doc)
		if err != nil {
			t.Fatal(err)
		}
		_, _, perr := parseCarryForward(doc)
		if (perr == nil) != c.Valid {
			t.Errorf("%s: validator valid=%v, fixture says %v (err: %v)", c.Name, perr == nil, c.Valid, perr)
		}
	}
}

func TestParseCarryForwardRejectsMultiDocumentAndTrailingInvalid(t *testing.T) {
	valid := "schema_version: \"1.0.0\"\nfiles:\n  - .gsd/config.yaml\n"
	if _, _, err := parseCarryForward([]byte(valid)); err != nil {
		t.Fatalf("valid single document rejected: %v", err)
	}
	for name, data := range map[string]string{
		"second document":  valid + "---\nother: 1\n",
		"trailing invalid": valid + "---\n: : [\n",
	} {
		if _, _, err := parseCarryForward([]byte(data)); err == nil {
			t.Errorf("%s: expected rejection", name)
		}
	}
}
