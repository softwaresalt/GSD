package ops

import (
	"context"
	"os"
	"os/exec"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
)

func TestGitReadMCP_RegisterAndActivateDefaultRegistry(t *testing.T) {
	const marker = "246.005-T:TestGitReadMCP_RegisterAndActivateDefaultRegistry"
	reg := NewRegistry()
	for attempt := 0; attempt < 2; attempt++ {
		if err := RegisterGitReadOperations(reg); err != nil {
			t.Fatalf("%s: registration %d: %v", marker, attempt+1, err)
		}
	}
	wantAllowlist := []string{"git_diff", "git_show_blob"}
	if got := reg.ProjectionAllowlist(); !reflect.DeepEqual(got, wantAllowlist) {
		t.Fatalf("%s: projection allowlist = %v, want %v", marker, got, wantAllowlist)
	}
	for _, canonical := range wantAllowlist {
		spec, ok := reg.LookupCanonical(canonical)
		if !ok || !spec.MCP {
			t.Fatalf("%s: %s was not MCP-projected: %+v, %v", marker, canonical, spec, ok)
		}
	}
	diff, ok := reg.LookupCanonical("git_diff")
	if !ok {
		t.Fatal(marker + ": git_diff missing")
	}
	assertGitReadParam(t, marker, diff.Params, "base_rev", ParamString, true)
	assertGitReadParam(t, marker, diff.Params, "head_rev", ParamString, true)
	assertGitReadParam(t, marker, diff.Params, "paths", ParamString, false)
	assertGitReadParam(t, marker, diff.Params, "max_bytes", ParamInt, false)
	show, ok := reg.LookupCanonical("git_show_blob")
	if !ok {
		t.Fatal(marker + ": git_show_blob missing")
	}
	assertGitReadParam(t, marker, show.Params, "rev", ParamString, true)
	assertGitReadParam(t, marker, show.Params, "path", ParamString, true)
	assertGitReadParam(t, marker, show.Params, "max_bytes", ParamInt, false)
	for _, canonical := range wantAllowlist {
		if _, ok := DefaultRegistry().LookupCanonical(canonical); !ok {
			t.Fatalf("%s: %s missing from DefaultRegistry", marker, canonical)
		}
	}
	for attempt := 0; attempt < 2; attempt++ {
		if err := ActivateDefaultRegistry(); err != nil {
			t.Fatalf("%s: default activation %d: %v", marker, attempt+1, err)
		}
	}
}

func TestGitReadMCP_REDMarkersAreDistinct(t *testing.T) {
	seen := map[string]bool{}
	for _, marker := range []string{gitDiffREDMarker, gitShowBlobREDMarker} {
		if marker == "" || seen[marker] {
			t.Fatalf("246.005-T: empty or duplicate RED marker %q", marker)
		}
		seen[marker] = true
	}
}

func TestGitReadMCP_GitDiff(t *testing.T) {
	const marker = gitDiffREDMarker
	root, reg, baseOID, headOID := newGitReadRepo(t)
	t.Chdir(root)
	poison := t.TempDir()
	t.Setenv("GIT_DIR", filepath.Join(poison, "poison.git"))
	t.Setenv("GIT_WORK_TREE", poison)

	res := invokeGitReadRoster(t, reg, "git_diff", map[string]any{
		"base_rev": baseOID,
		"head_rev": headOID,
		"paths":    "one.txt,dir/two.txt",
	}, marker)
	assertGitReadSuccess(t, marker, res)
	assertCanonicalOID(t, marker, "base_oid", res.Data["base_oid"], baseOID)
	assertCanonicalOID(t, marker, "head_oid", res.Data["head_oid"], headOID)
	diff, _ := res.Data["diff"].(string)
	if !strings.Contains(diff, "one.txt") || !strings.Contains(diff, "dir/two.txt") {
		t.Fatalf("%s: selected paths absent from diff %q", marker, diff)
	}
	if strings.Contains(diff, "ignored.txt") || strings.Contains(diff, "\r") {
		t.Fatalf("%s: diff leaked an unselected path or CR byte: %q", marker, diff)
	}
	if truncated, ok := res.Data["truncated"].(bool); !ok || truncated {
		t.Fatalf("%s: full diff truncation = %v", marker, res.Data["truncated"])
	}

	truncatedRes := invokeGitReadOK(t, reg, "git_diff", map[string]any{
		"base_rev":  baseOID,
		"head_rev":  headOID,
		"paths":     "one.txt",
		"max_bytes": 8,
	})
	if got, ok := truncatedRes.Data["truncated"].(bool); !ok || !got {
		t.Fatalf("%s: small-cap result did not mark truncation: %+v", marker, truncatedRes)
	}
	if got := len([]byte(truncatedRes.Data["diff"].(string))); got > 8 {
		t.Fatalf("%s: truncated diff is %d bytes, exceeds requested 8", marker, got)
	}

	oversized := strings.Repeat("x", (1<<20)+64)
	writeGitReadFile(t, root, "large.txt", oversized)
	gitReadGit(t, root, "add", "large.txt")
	gitReadGit(t, root, "commit", "-q", "-m", "large")
	largeHead := gitReadGit(t, root, "rev-parse", "HEAD")
	capped := invokeGitReadOK(t, reg, "git_diff", map[string]any{
		"base_rev":  headOID,
		"head_rev":  largeHead,
		"paths":     "large.txt",
		"max_bytes": 8 << 20,
	})
	if got, ok := capped.Data["truncated"].(bool); !ok || !got {
		t.Fatalf("%s: hard-cap result did not mark truncation: %+v", marker, capped)
	}
	if got := len([]byte(capped.Data["diff"].(string))); got > 1<<20 {
		t.Fatalf("%s: hard-capped diff is %d bytes, exceeds 1 MiB", marker, got)
	}

	binaryRes := invokeGitReadOK(t, reg, "git_diff", map[string]any{
		"base_rev": baseOID,
		"head_rev": headOID,
		"paths":    "binary.bin",
	})
	assertGitReadRefusal(t, marker, binaryRes, "BINARY_OUTPUT")

	for _, badRef := range []string{"--patch", "HEAD:one.txt", "HEAD@{1}", "HEAD..main", "bad\nref"} {
		invalid := invokeGitReadOK(t, reg, "git_diff", map[string]any{
			"base_rev": badRef,
			"head_rev": headOID,
		})
		assertGitReadRefusal(t, marker, invalid, "REF_REJECTED")
	}
	unresolved := invokeGitReadOK(t, reg, "git_diff", map[string]any{
		"base_rev": "missing-git-read-ref",
		"head_rev": headOID,
	})
	assertGitReadRefusal(t, marker, unresolved, "REF_RESOLUTION_FAILED")

	for _, badPath := range []string{
		"../one.txt", "/one.txt", `dir\one.txt`, "C:one.txt", ".git/config",
		"dir//two.txt", "dir/./two.txt", "CON.txt", "trail./one.txt",
		"bad\x00path",
	} {
		invalid := invokeGitReadOK(t, reg, "git_diff", map[string]any{
			"base_rev": baseOID,
			"head_rev": headOID,
			"paths":    badPath,
		})
		assertGitReadRefusal(t, marker, invalid, "PATH_REJECTED")
	}
}

func TestGitReadMCP_GitShowBlob(t *testing.T) {
	const marker = gitShowBlobREDMarker
	root, reg, _, headOID := newGitReadRepo(t)
	t.Chdir(root)
	poison := t.TempDir()
	t.Setenv("GIT_DIR", filepath.Join(poison, "poison.git"))
	t.Setenv("GIT_WORK_TREE", poison)

	res := invokeGitReadRoster(t, reg, "git_show_blob", map[string]any{
		"rev":  headOID,
		"path": "dir/two.txt",
	}, marker)
	assertGitReadSuccess(t, marker, res)
	assertCanonicalOID(t, marker, "oid", res.Data["oid"], headOID)
	if got := res.Data["path"]; got != "dir/two.txt" {
		t.Fatalf("%s: path = %v", marker, got)
	}
	if got := res.Data["content"]; got != "alpha\nbeta\n" {
		t.Fatalf("%s: normalized content = %q", marker, got)
	}
	if truncated, ok := res.Data["truncated"].(bool); !ok || truncated {
		t.Fatalf("%s: full blob truncation = %v", marker, res.Data["truncated"])
	}

	truncatedRes := invokeGitReadOK(t, reg, "git_show_blob", map[string]any{
		"rev": headOID, "path": "dir/two.txt", "max_bytes": 5,
	})
	if got, ok := truncatedRes.Data["truncated"].(bool); !ok || !got {
		t.Fatalf("%s: small-cap result did not mark truncation: %+v", marker, truncatedRes)
	}
	if got := truncatedRes.Data["content"].(string); got != "alpha" {
		t.Fatalf("%s: truncated content = %q, want %q", marker, got, "alpha")
	}

	large := strings.Repeat("b", (256<<10)+32)
	writeGitReadFile(t, root, "large-blob.txt", large)
	gitReadGit(t, root, "add", "large-blob.txt")
	gitReadGit(t, root, "commit", "-q", "-m", "large blob")
	largeOID := gitReadGit(t, root, "rev-parse", "HEAD")
	capped := invokeGitReadOK(t, reg, "git_show_blob", map[string]any{
		"rev": largeOID, "path": "large-blob.txt", "max_bytes": 1 << 20,
	})
	if got, ok := capped.Data["truncated"].(bool); !ok || !got {
		t.Fatalf("%s: hard-cap result did not mark truncation: %+v", marker, capped)
	}
	if got := len([]byte(capped.Data["content"].(string))); got > 256<<10 {
		t.Fatalf("%s: hard-capped blob is %d bytes, exceeds 256 KiB", marker, got)
	}

	binary := invokeGitReadOK(t, reg, "git_show_blob", map[string]any{
		"rev": headOID, "path": "binary.bin",
	})
	assertGitReadRefusal(t, marker, binary, "BINARY_OUTPUT")

	for _, badRef := range []string{"-p", "HEAD:path", "HEAD@{1}", "HEAD..main", "bad\x00ref"} {
		invalid := invokeGitReadOK(t, reg, "git_show_blob", map[string]any{
			"rev": badRef, "path": "one.txt",
		})
		assertGitReadRefusal(t, marker, invalid, "REF_REJECTED")
	}
	unresolved := invokeGitReadOK(t, reg, "git_show_blob", map[string]any{
		"rev": "missing-git-read-ref", "path": "one.txt",
	})
	assertGitReadRefusal(t, marker, unresolved, "REF_RESOLUTION_FAILED")

	for _, badPath := range []string{
		"../one.txt", "/one.txt", `dir\two.txt`, "D:one.txt", ".git/config",
		"dir//two.txt", "dir/./two.txt", "NUL.txt", "tail /one.txt",
		"bad\x00path",
	} {
		invalid := invokeGitReadOK(t, reg, "git_show_blob", map[string]any{
			"rev": headOID, "path": badPath,
		})
		assertGitReadRefusal(t, marker, invalid, "PATH_REJECTED")
	}
}

func newGitReadRepo(t *testing.T) (string, *Registry, string, string) {
	t.Helper()
	root := t.TempDir()
	gitReadGit(t, root, "init", "-q")
	gitReadGit(t, root, "config", "user.email", "git-read@example.invalid")
	gitReadGit(t, root, "config", "user.name", "Git Read MCP")
	gitReadGit(t, root, "config", "core.autocrlf", "false")
	writeGitReadFile(t, root, "one.txt", "base\r\n")
	writeGitReadFile(t, root, "dir/two.txt", "before\r\n")
	writeGitReadFile(t, root, "binary.bin", string([]byte{'a', 0, 'b'}))
	gitReadGit(t, root, "add", ".")
	gitReadGit(t, root, "commit", "-q", "-m", "base")
	baseOID := gitReadGit(t, root, "rev-parse", "HEAD")
	writeGitReadFile(t, root, "one.txt", "changed\r\n")
	writeGitReadFile(t, root, "dir/two.txt", "alpha\r\nbeta\r\n")
	writeGitReadFile(t, root, "ignored.txt", "ignored\r\n")
	writeGitReadFile(t, root, "binary.bin", string([]byte{'c', 0, 'd'}))
	gitReadGit(t, root, "add", ".")
	gitReadGit(t, root, "commit", "-q", "-m", "head")
	headOID := gitReadGit(t, root, "rev-parse", "HEAD")
	reg := NewRegistry()
	if err := RegisterGitReadOperations(reg); err != nil {
		t.Fatal(err)
	}
	return root, reg, baseOID, headOID
}

func gitReadGit(t *testing.T, root string, args ...string) string {
	t.Helper()
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	env := make([]string, 0, len(os.Environ())+1)
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		switch strings.ToUpper(name) {
		case "GIT_DIR", "GIT_WORK_TREE":
			continue
		}
		env = append(env, item)
	}
	cmd.Env = append(env, "GIT_TERMINAL_PROMPT=0")
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("git %s: %v\n%s", strings.Join(args, " "), err, out)
	}
	return strings.TrimSpace(string(out))
}

func writeGitReadFile(t *testing.T, root, rel, content string) {
	t.Helper()
	name := filepath.Join(root, filepath.FromSlash(rel))
	if err := os.MkdirAll(filepath.Dir(name), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(name, []byte(content), 0o600); err != nil {
		t.Fatal(err)
	}
}

func invokeGitReadRoster(t *testing.T, reg *Registry, canonical string, params map[string]any, marker string) OperationResult {
	t.Helper()
	res, err := reg.InvokeCanonical(context.Background(), canonical, params)
	if err != nil {
		if strings.Contains(err.Error(), marker) {
			t.Fatalf("%s: production RED stub reached: %v", marker, err)
		}
		t.Fatalf("%s: wrong failure before implementation: %v", marker, err)
	}
	return res
}

func invokeGitReadOK(t *testing.T, reg *Registry, canonical string, params map[string]any) OperationResult {
	t.Helper()
	res, err := reg.InvokeCanonical(context.Background(), canonical, params)
	if err != nil {
		t.Fatalf("%s: %v", t.Name(), err)
	}
	return res
}

func assertGitReadParam(t *testing.T, marker string, params []ParamSpec, name string, typ ParamType, required bool) {
	t.Helper()
	for _, param := range params {
		if param.Name == name {
			if param.Type != typ || param.Required != required {
				t.Fatalf("%s: parameter %s = %+v, want type %s required %v", marker, name, param, typ, required)
			}
			return
		}
	}
	t.Fatalf("%s: parameter %s missing", marker, name)
}

func assertGitReadSuccess(t *testing.T, marker string, res OperationResult) {
	t.Helper()
	if !res.OK || res.Outcome != "GIT_READ_OK" {
		t.Fatalf("%s: result = %+v, want GIT_READ_OK success", marker, res)
	}
}

func assertGitReadRefusal(t *testing.T, marker string, res OperationResult, code string) {
	t.Helper()
	if res.OK || res.Outcome != "GIT_READ_REFUSED" || res.Code != code {
		t.Fatalf("%s: result = %+v, want GIT_READ_REFUSED/%s", marker, res, code)
	}
}

func assertCanonicalOID(t *testing.T, marker, key string, raw any, want string) {
	t.Helper()
	got, ok := raw.(string)
	if !ok || got != want || len(got) != 40 {
		t.Fatalf("%s: %s = %v, want canonical OID %s", marker, key, raw, want)
	}
}
