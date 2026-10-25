package main

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/pypiprobe"
)

func TestRunPyPIProbeEntrypoint(t *testing.T) {
	origHTTP := pypiprobe.HTTPGetFunc
	defer func() { pypiprobe.HTTPGetFunc = origHTTP }()
	pypiprobe.HTTPGetFunc = func(_ string, _ time.Duration) (int, []byte, error) {
		return 404, nil, nil
	}

	tmp := t.TempDir()
	pyproj := filepath.Join(tmp, "pyproject.toml")
	_ = os.WriteFile(pyproj, []byte("[project]\nname = \"gsd\"\nversion = \"1.6.0\"\n"), 0o644)
	ghOut := filepath.Join(tmp, "gh_out.txt")

	var out, errBuf bytes.Buffer
	rc := run([]string{"--pyproject", pyproj, "--github-output", ghOut, "--json"}, &out, &errBuf)
	if rc != 0 || !strings.Contains(out.String(), `"should_publish": true`) {
		t.Fatalf("expected rc=0 and should_publish=true, got rc=%d out=%s err=%s", rc, out.String(), errBuf.String())
	}

	// Missing pyproject without --version should return 2
	out.Reset()
	errBuf.Reset()
	rcBad := run([]string{"--pyproject", filepath.Join(tmp, "missing.toml")}, &out, &errBuf)
	if rcBad != 2 {
		t.Fatalf("expected rc=2 on missing pyproject, got %d", rcBad)
	}
}
