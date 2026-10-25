package pypiprobe

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestClassifyHTTPStatusAndProbe(t *testing.T) {
	st, pub, code := ClassifyHTTPStatus(404)
	if st != "available" || !pub || code != 0 {
		t.Fatalf("unexpected 404 classification: %s, %v, %d", st, pub, code)
	}
	st, pub, code = ClassifyHTTPStatus(200)
	if st != "already_published" || pub || code != 0 {
		t.Fatalf("unexpected 200 classification: %s, %v, %d", st, pub, code)
	}

	origHTTP := HTTPGetFunc
	defer func() { HTTPGetFunc = origHTTP }()

	calls := 0
	HTTPGetFunc = func(url string, timeout time.Duration) (int, []byte, error) {
		calls++
		if calls == 1 {
			return 503, nil, nil
		}
		return 404, nil, nil
	}

	verdict := ProbePackageVersion("gsd", "1.6.0", 3, time.Second)
	if !verdict.ShouldPublish || verdict.ExitCode != 0 || verdict.Attempts != 2 {
		t.Fatalf("unexpected ProbePackageVersion verdict: %+v", verdict)
	}

	tmp := t.TempDir()
	outPath := filepath.Join(tmp, "github_output.txt")
	if err := WriteGitHubOutput(verdict, outPath); err != nil {
		t.Fatal(err)
	}
	raw, _ := os.ReadFile(outPath)
	if string(raw) != "should_publish=true\nversion=1.6.0\nstatus=available\n" {
		t.Fatalf("unexpected GITHUB_OUTPUT content: %q", string(raw))
	}
}
