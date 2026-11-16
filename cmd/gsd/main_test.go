package main

import (
	"bytes"
	"strings"
	"testing"

	"github.com/softwaresalt/GSD/internal/version"
)

func TestRunEntrypoint(t *testing.T) {
	t.Setenv("GSD_NO_UPDATE_CHECK", "1")
	t.Setenv("GSD_RELEASE_URL", "")
	var out, errBuf bytes.Buffer
	rc := run([]string{"version"}, &out, &errBuf)
	if rc != 0 || strings.TrimSpace(out.String()) != version.Version {
		t.Fatalf("expected version %q (rc=0), got rc=%d out=%q", version.Version, rc, out.String())
	}

	out.Reset()
	errBuf.Reset()
	rc = run([]string{"help"}, &out, &errBuf)
	if rc != 0 || !strings.Contains(out.String(), "gsd install") {
		t.Fatalf("expected help output with gsd install, got rc=%d out=%q", rc, out.String())
	}
}
