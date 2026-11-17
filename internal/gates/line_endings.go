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

	"github.com/softwaresalt/GSD/internal/ops"
)

const (
	ManagedTextLF            = ops.ManagedTextLF
	ManagedTextCRLFException = ops.ManagedTextCRLFException
	ManagedTextUnmanaged     = ops.ManagedTextUnmanaged
	ManagedTextBinaryRaw     = ops.ManagedTextBinaryRaw
)

// ClassifyManagedTextPath classifies relPath and sample into a canonical ops.ManagedTextClass.
func ClassifyManagedTextPath(relPath string, sample []byte) ops.ManagedTextClass {
	return ops.ClassifyManagedTextForPath(relPath, sample)
}

type LineEndingFinding struct {
	Path                     string               `json:"path"`
	Class                    ops.ManagedTextClass `json:"class,omitempty"`
	Expected                 string               `json:"expected"`
	Actual                   string               `json:"actual"`
	FirstOffendingByteOffset int64                `json:"first_offending_byte_offset"`
}

type LineEndingPreflightReport struct {
	CRLFCount              int                 `json:"crlf_count"`
	LoneCRCount            int                 `json:"lone_cr_count"`
	LoneCRFiles            []string            `json:"lone_cr_files,omitempty"`
	MixedNewlineCount      int                 `json:"mixed_newline_count"`
	BOMCount               int                 `json:"bom_count"`
	MissingEOFNewlineCount int                 `json:"missing_eof_newline_count"`
	MissingEOFNewlineFiles []string            `json:"missing_eof_newline_files,omitempty"`
	ElapsedMS              int64               `json:"elapsed_ms"`
	ScannedCount           int                 `json:"scanned_count"`
	Files                  []LineEndingFinding `json:"files"`
}

func EvaluateLineEndingPreflight(workspace string, paths []string) (LineEndingPreflightReport, error) {
	preflightStart := time.Now()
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
	cmd.Env = SanitizedGitEnv()
	raw, err := cmd.Output()
	if err != nil {
		return LineEndingPreflightReport{}, fmt.Errorf("list workspace files: %w", err)
	}
	dirtyPaths := make(map[string]bool)
	statusCmd := exec.CommandContext(ctx, "git", "--no-optional-locks", "status", "--porcelain=v1", "-z", "--untracked-files=all", "--no-renames")
	statusCmd.Dir = root
	statusCmd.Env = SanitizedGitEnv()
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
	grepCmd.Env = SanitizedGitEnv()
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
		finding                                  LineEndingFinding
		crlf, loneCR, mixed, bom, missingEOFNewl bool
		err                                      error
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
				data, skip, err := readPreflightCandidateFile(root, p)
				if skip {
					continue
				}
				if err != nil {
					results[i].err = err
					continue
				}
				class := ClassifyManagedTextPath(p, data)
				if class == ops.ManagedTextUnmanaged || class == ops.ManagedTextBinaryRaw || !utf8.Valid(data) {
					continue
				}
				r := &results[i]
				r.finding.Path = p
				r.finding.Class = class
				r.finding.Expected = "LF, UTF-8 without BOM"
				r.finding.FirstOffendingByteOffset = -1
				if bytes.HasPrefix(data, []byte{0xef, 0xbb, 0xbf}) {
					r.bom = true
					r.finding.FirstOffendingByteOffset = 0
					r.finding.Actual = "UTF-8 BOM"
				}
				if class == ops.ManagedTextCRLFException {
					r.finding.Expected = "UTF-8 without BOM; CRLF permitted"
					for j := 0; j < len(data); j++ {
						if data[j] == '\r' {
							if j+1 < len(data) && data[j+1] == '\n' {
								j++
								continue
							}
							r.loneCR = true
							if r.finding.FirstOffendingByteOffset < 0 {
								r.finding.FirstOffendingByteOffset = int64(j)
							}
						}
					}
					if len(data) > 0 && data[len(data)-1] != '\n' {
						r.missingEOFNewl = true
					}
					if r.loneCR {
						if r.bom {
							r.finding.Actual += ", lone CR"
						} else {
							r.finding.Actual = "lone CR"
						}
					}
					continue
				}
				if len(data) > 0 && data[len(data)-1] != '\n' {
					r.missingEOFNewl = true
				}
				if !dirtyPaths[p] && !cachedCRLF[p] {
					// Clean tracked file whose committed Git index blob is pure LF
					// (smudged to CRLF on Windows checkout by core.autocrlf).
					// Still scan for lone CR characters (for example via assume-unchanged
					// or clean/smudge filters); only checkout-generated CRLF is exempt.
					for j := 0; j < len(data); j++ {
						if data[j] == '\r' {
							if j+1 < len(data) && data[j+1] == '\n' {
								j++
								continue
							}
							r.loneCR = true
							if r.finding.FirstOffendingByteOffset < 0 {
								r.finding.FirstOffendingByteOffset = int64(j)
							}
						}
					}
					if r.loneCR {
						if r.bom {
							r.finding.Actual += ", lone CR"
						} else {
							r.finding.Actual = "lone CR"
						}
					}
					continue
				}
				lf := false
				for j := 0; j < len(data); j++ {
					switch data[j] {
					case '\r':
						if j+1 < len(data) && data[j+1] == '\n' {
							r.crlf = true
							if r.finding.FirstOffendingByteOffset < 0 {
								r.finding.FirstOffendingByteOffset = int64(j)
							}
							j++
						} else {
							r.loneCR = true
							if r.finding.FirstOffendingByteOffset < 0 {
								r.finding.FirstOffendingByteOffset = int64(j)
							}
						}
					case '\n':
						lf = true
					}
				}
				r.mixed = r.crlf && lf
				var parts []string
				if r.bom {
					parts = append(parts, "UTF-8 BOM")
				}
				if r.crlf {
					if r.mixed {
						parts = append(parts, "mixed LF/CRLF")
					} else {
						parts = append(parts, "CRLF")
					}
				}
				if r.loneCR {
					parts = append(parts, "lone CR")
				}
				if len(parts) > 0 {
					r.finding.Actual = strings.Join(parts, ", ")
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
	report := LineEndingPreflightReport{
		ScannedCount: len(selected),
	}
	for _, r := range results {
		if r.err != nil {
			return LineEndingPreflightReport{}, r.err
		}
		if r.crlf {
			report.CRLFCount++
		}
		if r.loneCR {
			report.LoneCRCount++
			report.LoneCRFiles = append(report.LoneCRFiles, r.finding.Path)
		}
		if r.mixed {
			report.MixedNewlineCount++
		}
		if r.bom {
			report.BOMCount++
		}
		if r.missingEOFNewl {
			report.MissingEOFNewlineCount++
			report.MissingEOFNewlineFiles = append(report.MissingEOFNewlineFiles, r.finding.Path)
		}
		if r.crlf || r.loneCR || r.bom {
			report.Files = append(report.Files, r.finding)
		}
	}
	report.ElapsedMS = time.Since(preflightStart).Milliseconds()
	return report, nil
}

var (
	testHookBeforePreflightLeafLstat func(relPath string)
	testHookAfterPreflightLstat      func(relPath string)
)

const maxPreflightFileBytes int64 = 256 << 20

func ancestorDirsNoLinks(wsRoot *os.Root, root, relPath string) (ok bool, missingAncestor bool) {
	parts := strings.Split(filepath.ToSlash(relPath), "/")
	if len(parts) <= 1 {
		return true, false
	}
	for i := 0; i < len(parts)-1; i++ {
		part := parts[i]
		if part == "" || part == "." || part == ".." {
			return false, false
		}
		curRel := strings.Join(parts[:i+1], "/")
		st, err := wsRoot.Lstat(curRel)
		if err != nil {
			if errors.Is(err, os.ErrNotExist) {
				return true, true
			}
			return false, false
		}
		if !st.IsDir() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(st) {
			return false, false
		}
		fullCur := filepath.Join(root, filepath.FromSlash(curRel))
		if linfo, lerr := os.Lstat(fullCur); lerr != nil || !linfo.IsDir() || linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(linfo) {
			return false, false
		}
	}
	return true, false
}

func containedSubmoduleDirNoLinks(wsRoot *os.Root, root, relPath string) bool {
	parts := strings.Split(filepath.ToSlash(relPath), "/")
	for i := 0; i < len(parts); i++ {
		part := parts[i]
		if part == "" || part == "." || part == ".." {
			return false
		}
		curRel := strings.Join(parts[:i+1], "/")
		st, err := wsRoot.Lstat(curRel)
		if err != nil || !st.IsDir() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(st) {
			return false
		}
		fullCur := filepath.Join(root, filepath.FromSlash(curRel))
		if linfo, lerr := os.Lstat(fullCur); lerr != nil || !linfo.IsDir() || linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(linfo) {
			return false
		}
	}
	return true
}

func readPreflightCandidateFile(root, relPath string) ([]byte, bool, error) {
	wsRoot, err := os.OpenRoot(root)
	if err != nil {
		return nil, false, fmt.Errorf("open workspace root %q: %w", root, err)
	}
	defer func() { _ = wsRoot.Close() }()

	ok, missingAncestor := ancestorDirsNoLinks(wsRoot, root, relPath)
	if !ok {
		return nil, false, fmt.Errorf("unsafe workspace file %q", relPath)
	}
	if missingAncestor {
		return nil, true, nil
	}

	if testHookBeforePreflightLeafLstat != nil {
		testHookBeforePreflightLeafLstat(relPath)
	}
	st, lerr := wsRoot.Lstat(relPath)
	if errors.Is(lerr, os.ErrNotExist) {
		return nil, true, nil
	}
	if lerr != nil {
		return nil, false, fmt.Errorf("unsafe workspace file %q: %w", relPath, lerr)
	}
	if st.IsDir() && st.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && !isReparsePoint(st) && containedSubmoduleDirNoLinks(wsRoot, root, relPath) {
		// Initialized gitlink/submodule directory entry from git ls-files.
		return nil, true, nil
	}
	if !pathNoLinks(root, relPath) || !st.Mode().IsRegular() || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(st) {
		return nil, false, fmt.Errorf("unsafe workspace file %q", relPath)
	}

	if testHookAfterPreflightLstat != nil {
		testHookAfterPreflightLstat(relPath)
	}
	data, fStat, err := ops.ReadContainedReviewFile(root, relPath, maxPreflightFileBytes)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return nil, true, nil
		}
		return nil, false, fmt.Errorf("unsafe workspace file %q: %w", relPath, err)
	}
	if !fStat.Mode().IsRegular() || fStat.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(fStat) || !os.SameFile(st, fStat) {
		return nil, false, fmt.Errorf("unsafe workspace file %q: file identity changed during open", relPath)
	}
	postSt, perr := wsRoot.Lstat(relPath)
	if perr != nil || !postSt.Mode().IsRegular() || postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(postSt) || !os.SameFile(fStat, postSt) {
		return nil, false, fmt.Errorf("unsafe workspace file %q: file identity changed during read", relPath)
	}
	return data, false, nil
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
