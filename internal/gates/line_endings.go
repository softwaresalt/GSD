package gates

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"
	"unicode/utf8"
)

type LineEndingFinding struct {
	Path                     string `json:"path"`
	Expected                 string `json:"expected"`
	Actual                   string `json:"actual"`
	FirstOffendingByteOffset int64  `json:"first_offending_byte_offset"`
}

type LineEndingPreflightReport struct {
	CRLFCount         int                 `json:"crlf_count"`
	MixedNewlineCount int                 `json:"mixed_newline_count"`
	BOMCount          int                 `json:"bom_count"`
	Files             []LineEndingFinding `json:"files"`
}

func EvaluateLineEndingPreflight(workspace string, paths []string) (LineEndingPreflightReport, error) {
	root, err := filepath.Abs(workspace)
	if err != nil {
		return LineEndingPreflightReport{}, fmt.Errorf("resolve workspace: %w", err)
	}
	for i, p := range paths {
		p = filepath.ToSlash(p)
		if p == "" || path.IsAbs(p) || filepath.IsAbs(paths[i]) || path.Clean(p) != p || p == ".." || strings.HasPrefix(p, "../") || strings.Contains(p, ":") {
			return LineEndingPreflightReport{}, fmt.Errorf("invalid workspace path %q", paths[i])
		}
	}
	baseline, err := LoadWorktreeBaseline(root)
	if err != nil {
		return LineEndingPreflightReport{}, fmt.Errorf("load worktree baseline: %w", err)
	}
	var owned []string
	if baseline != nil && baseline.ShipmentID != "" {
		shipmentPaths, err := ShipmentOwnedPaths(root, baseline.ShipmentID)
		if err != nil {
			return LineEndingPreflightReport{}, fmt.Errorf("load shipment ownership: %w", err)
		}
		owned = shipmentPaths
	}
	intersects := func(p string, list []string) bool {
		for _, candidate := range list {
			candidate = filepath.ToSlash(candidate)
			if candidate == "." || p == candidate || strings.HasPrefix(p, candidate+"/") || strings.HasPrefix(candidate, p+"/") {
				return true
			}
		}
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "ls-files", "-z", "--cached", "--others", "--exclude-standard")
	cmd.Dir = root
	raw, err := cmd.Output()
	if err != nil {
		return LineEndingPreflightReport{}, fmt.Errorf("list workspace files: %w", err)
	}
	dirtyPaths := make(map[string]bool)
	statusCmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	statusCmd.Dir = root
	if statusOut, serr := statusCmd.Output(); serr == nil {
		for _, rec := range strings.Split(string(statusOut), "\x00") {
			if len(rec) > 3 {
				dirtyPaths[rec[3:]] = true
			}
		}
	}
	cachedCRLF := make(map[string]bool)
	grepCmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "grep", "-Il", "-z", "--cached", "-e", "\r")
	grepCmd.Dir = root
	if grepOut, gerr := grepCmd.Output(); gerr == nil {
		for _, p := range strings.Split(string(grepOut), "\x00") {
			if p != "" {
				cachedCRLF[p] = true
			}
		}
	}
	unique := make(map[string]bool)
	var selected []string
	for _, p := range strings.Split(string(raw), "\x00") {
		if p == "" || unique[p] || (len(paths) != 0 && !intersects(p, paths)) {
			continue
		}
		unique[p] = true
		if baseline != nil {
			if _, foreign := baseline.ForeignPaths[p]; foreign && !intersects(p, owned) {
				continue
			}
		}
		selected = append(selected, p)
	}
	sort.Strings(selected)
	type result struct {
		finding          LineEndingFinding
		crlf, mixed, bom bool
		err              error
	}
	results := make([]result, len(selected))
	jobs := make(chan int)
	var workers sync.WaitGroup
	for n := 0; n < 8; n++ {
		workers.Add(1)
		go func() {
			defer workers.Done()
			for i := range jobs {
				p := selected[i]
				full := filepath.Join(root, filepath.FromSlash(p))
				if st, lerr := os.Lstat(full); lerr == nil && st.IsDir() && st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !isReparsePoint(st) && pathNoLinks(root, p+"/x") {
					// Gitlink/submodule directory entry from git ls-files.
					continue
				}
				if !pathNoLinks(root, p) {
					results[i].err = fmt.Errorf("unsafe workspace file %q", p)
					continue
				}
				data, err := os.ReadFile(full)
				if errors.Is(err, os.ErrNotExist) {
					continue
				}
				if err != nil {
					results[i].err = fmt.Errorf("read %q: %w", p, err)
					continue
				}
				ext := strings.ToLower(filepath.Ext(p))
				switch ext {
				case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".exe", ".dll", ".so", ".a", ".o", ".wasm", ".woff", ".woff2", ".ttf", ".bin", ".dat", ".db", ".sqlite", ".sqlite3", ".patch":
					continue
				}
				if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
					continue
				}
				r := &results[i]
				r.finding.Path = p
				r.finding.Expected = "LF, UTF-8 without BOM"
				r.finding.FirstOffendingByteOffset = -1
				if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
					r.bom = true
					r.finding.FirstOffendingByteOffset = 0
					r.finding.Actual = "UTF-8 BOM"
				}
				if ext == ".bat" || ext == ".cmd" {
					r.finding.Expected = "UTF-8 without BOM; CRLF permitted"
					continue
				}
				if !dirtyPaths[p] && !cachedCRLF[p] {
					// Clean tracked file whose committed Git index blob is pure LF
					// (smudged to CRLF on Windows checkout by core.autocrlf).
					continue
				}
				lf := false
				for j, b := range data {
					if b != '\n' {
						continue
					}
					if j > 0 && data[j-1] == '\r' {
						r.crlf = true
						if r.finding.FirstOffendingByteOffset < 0 {
							r.finding.FirstOffendingByteOffset = int64(j - 1)
						}
					} else {
						lf = true
					}
				}
				r.mixed = r.crlf && lf
				if r.crlf {
					actual := "CRLF"
					if r.mixed {
						actual = "mixed LF/CRLF"
					}
					if r.bom {
						r.finding.Actual += ", " + actual
					} else {
						r.finding.Actual = actual
					}
				}
			}
		}()
	}
	for i := range selected {
		jobs <- i
	}
	close(jobs)
	workers.Wait()
	if err := ctx.Err(); err != nil {
		return LineEndingPreflightReport{}, fmt.Errorf("line ending preflight: %w", err)
	}
	var report LineEndingPreflightReport
	for _, r := range results {
		if r.err != nil {
			return LineEndingPreflightReport{}, r.err
		}
		if r.crlf {
			report.CRLFCount++
		}
		if r.mixed {
			report.MixedNewlineCount++
		}
		if r.bom {
			report.BOMCount++
		}
		if r.crlf || r.bom {
			report.Files = append(report.Files, r.finding)
		}
	}
	return report, nil
}

var zeroTestsPattern = regexp.MustCompile(`(?i)\b(?:0\s+(?:tests?\s+(?:executed|run|passed)|(?:passed|executed)\b)|ran\s+0\s+tests?\b)`)
var positiveTestsPattern = regexp.MustCompile(`(?i)\b(?:[1-9]\d*\s+(?:tests?\s+)?(?:passed|passing|executed|run)|ran\s+[1-9]\d*\s+tests?)\b`)

func ValidateNonVacuousTestRun(stdout, stderr []byte, exitCode int) error {
	if exitCode != 0 {
		return nil
	}
	vacuous, executed := false, false
	for _, line := range strings.Split(string(stdout)+"\n"+string(stderr), "\n") {
		s := strings.TrimSpace(line)
		lower := strings.ToLower(s)
		if strings.Contains(lower, "[no tests to run]") || strings.Contains(lower, "testing: warning: no tests to run") || zeroTestsPattern.MatchString(s) || (strings.HasPrefix(s, "?") && strings.Contains(lower, "[no test files]")) {
			vacuous = true
		}
		if strings.HasPrefix(s, "ok ") || strings.HasPrefix(s, "ok\t") {
			if !strings.Contains(lower, "[no tests to run]") {
				executed = true
			}
		}
		if strings.HasPrefix(s, "=== RUN ") || strings.HasPrefix(s, "--- PASS:") || positiveTestsPattern.MatchString(s) {
			executed = true
		}
		if strings.HasPrefix(s, "{") {
			var event struct {
				Action string
				Test   string
				Output string
			}
			if json.Unmarshal([]byte(s), &event) == nil {
				if event.Test != "" && event.Action == "run" {
					executed = true
				}
				output := strings.ToLower(event.Output)
				if positiveTestsPattern.MatchString(event.Output) {
					executed = true
				}
				if strings.Contains(output, "[no tests to run]") || strings.Contains(output, "testing: warning: no tests to run") || strings.Contains(output, "[no test files]") || zeroTestsPattern.MatchString(output) {
					vacuous = true
				}
			}
		}
	}
	if vacuous && !executed {
		return errors.New("VACUOUS_TEST_RUN_REFUSED: no tests executed")
	}
	return nil
}
