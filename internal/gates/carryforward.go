package gates

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	pathpkg "path"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

// Carry-forward configuration constants (P-011, schemas/carry-forward 1.0.0).
const (
	CarryForwardConfigPath            = ".gsd/carry-forward.yaml"
	CarryForwardSchemaVersion         = "1.0.0"
	CarryForwardSourceHead            = "head"
	CarryForwardSourceBuiltinFallback = "builtin-fallback"
	carryForwardMaxBlobBytes          = 64 * 1024
	carryForwardMaxEntries            = 32
	carryForwardRoot                  = ".gsd/"
	carryForwardAmendmentDir          = ".gsd/checkpoints/amendments/"
	carryForwardGitTimeout            = 30 * time.Second

	// DefaultMaxCarryForwardDocBytes caps the size of a stash-referenced companion document.
	DefaultMaxCarryForwardDocBytes = 1 << 20
)

// CarryForwardConfig is the effective carry-forward set. Files are exact paths and Directories are
// prefixes with a trailing slash; both always include the built-ins.
type CarryForwardConfig struct {
	Files       []string
	Directories []string
	// Source is "head" when the committed config was valid, otherwise "builtin-fallback".
	Source  string
	HeadSHA string
	Warning string
}

// carryForwardDenied lists paths that must never be carried forward (compared case-insensitively).
var carryForwardDenied = map[string]bool{
	".gsd/backlog-registry.yaml":      true,
	".gsd/stage-worktree-marker.yaml": true,
}

// LoadCarryForwardConfig reads the COMMITTED HEAD copy of .gsd/carry-forward.yaml and returns the
// effective carry-forward set. backlogDirPrefix (for example ".backlogit/") and the checkpoint
// amendment store (".gsd/checkpoints/amendments/") are always carried, as is
// the config file's own path. Any failure narrows the set to those built-ins and sets Warning; it
// never widens it. Working-tree content is never read.
func LoadCarryForwardConfig(workspace, backlogDirPrefix string) CarryForwardConfig {
	cfg := CarryForwardConfig{
		Files:       []string{CarryForwardConfigPath, ".gitignore", ".gsd/config.yaml"},
		Directories: appendUnique(nil, normalizeDirPrefix(backlogDirPrefix), carryForwardAmendmentDir),
		Source:      CarryForwardSourceBuiltinFallback,
	}
	sha, err := carryForwardGit(workspace, 256, "rev-parse", "--verify", "--quiet", "HEAD^{commit}")
	if err != nil {
		cfg.Warning = fmt.Sprintf("carry-forward config unavailable: cannot resolve HEAD: %v", err)
		return cfg
	}
	cfg.HeadSHA = strings.TrimSpace(string(sha))

	files, dirs, err := readCommittedCarryForward(workspace, cfg.HeadSHA)
	if err != nil {
		cfg.Warning = fmt.Sprintf("carry-forward config ignored (built-ins only): %v", err)
		return cfg
	}
	cfg.Source = CarryForwardSourceHead
	cfg.Files = appendUnique(cfg.Files, files...)
	cfg.Directories = appendUnique(cfg.Directories, dirs...)
	return cfg
}

// ResolveDocsRoot returns docs.root from the working-copy .gsd/config.yaml when it is a clean
// relative slash path, otherwise the default "docs".
func ResolveDocsRoot(workspace string) string {
	const def = "docs"
	cfgPath := filepath.Join(workspace, ".gsd", "config.yaml")
	if info, err := os.Lstat(cfgPath); err != nil || !info.Mode().IsRegular() || info.Size() > carryForwardMaxBlobBytes {
		return def
	}
	raw, err := os.ReadFile(cfgPath)
	if err != nil {
		return def
	}
	var cfg struct {
		Docs struct {
			Root any `yaml:"root"`
		} `yaml:"docs"`
	}
	if err := yaml.Unmarshal(raw, &cfg); err != nil {
		return def
	}
	s, ok := cfg.Docs.Root.(string)
	if !ok || s == "" || strings.ContainsAny(s, "\\\x00:") || pathpkg.Clean(s) != s || strings.HasPrefix(s, "/") {
		return def
	}
	for _, comp := range strings.Split(s, "/") {
		if comp == "" || comp == "." || comp == ".." || strings.EqualFold(comp, ".git") {
			return def
		}
	}
	return s
}

func normalizeDirPrefix(p string) string {
	p = strings.ReplaceAll(strings.TrimSpace(p), "\\", "/")
	if p != "" && !strings.HasSuffix(p, "/") {
		p += "/"
	}
	return p
}

func appendUnique(list []string, extra ...string) []string {
	seen := make(map[string]bool, len(list)+len(extra))
	for _, s := range list {
		seen[s] = true
	}
	for _, s := range extra {
		if !seen[s] {
			seen[s] = true
			list = append(list, s)
		}
	}
	return list
}

func readCommittedCarryForward(workspace, headSHA string) (files, dirs []string, err error) {
	out, err := carryForwardGit(workspace, 4096, "ls-tree", "-l", "-z", headSHA, "--", CarryForwardConfigPath)
	if err != nil {
		return nil, nil, fmt.Errorf("git ls-tree failed: %w", err)
	}
	entry := strings.TrimRight(string(out), "\x00")
	if entry == "" {
		return nil, nil, errors.New("file is not committed at HEAD")
	}
	if strings.Contains(entry, "\x00") {
		return nil, nil, errors.New("unexpected ls-tree output")
	}
	meta, path, ok := strings.Cut(entry, "\t")
	fields := strings.Fields(meta)
	if !ok || path != CarryForwardConfigPath || len(fields) != 4 {
		return nil, nil, errors.New("unexpected ls-tree output")
	}
	mode, objType, oid, sizeText := fields[0], fields[1], fields[2], fields[3]
	if objType != "blob" || (mode != "100644" && mode != "100755") {
		return nil, nil, fmt.Errorf("HEAD entry mode %s (%s) is not a regular file", mode, objType)
	}
	size, convErr := strconv.Atoi(sizeText)
	if convErr != nil || size < 0 {
		return nil, nil, errors.New("unreadable blob size")
	}
	if size > carryForwardMaxBlobBytes {
		return nil, nil, fmt.Errorf("blob is %d bytes; limit is %d", size, carryForwardMaxBlobBytes)
	}
	blob, err := carryForwardGit(workspace, carryForwardMaxBlobBytes+1, "cat-file", "blob", oid)
	if err != nil {
		return nil, nil, fmt.Errorf("git cat-file failed: %w", err)
	}
	if len(blob) > carryForwardMaxBlobBytes {
		return nil, nil, fmt.Errorf("blob exceeds %d bytes", carryForwardMaxBlobBytes)
	}
	return parseCarryForward(blob)
}

// parseCarryForward decodes and validates config bytes against the carry-forward 1.0.0 contract.
func parseCarryForward(data []byte) (files, dirs []string, err error) {
	var doc any
	dec := yaml.NewDecoder(bytes.NewReader(data))
	if err := dec.Decode(&doc); err != nil && !errors.Is(err, io.EOF) {
		return nil, nil, fmt.Errorf("invalid YAML: %w", err)
	}
	// Exactly one document: any further document or trailing invalid YAML fails closed.
	var extra any
	if err := dec.Decode(&extra); !errors.Is(err, io.EOF) {
		return nil, nil, errors.New("invalid YAML: exactly one document is allowed")
	}
	return validateCarryForward(doc)
}

func validateCarryForward(doc any) (files, dirs []string, err error) {
	root, ok := doc.(map[string]any)
	if !ok {
		return nil, nil, errors.New("root must be a mapping")
	}
	version, ok := root["schema_version"].(string)
	if !ok || version != CarryForwardSchemaVersion {
		return nil, nil, fmt.Errorf("schema_version must be the string %q", CarryForwardSchemaVersion)
	}
	for key := range root {
		if key != "schema_version" && key != "files" && key != "directories" {
			return nil, nil, fmt.Errorf("unknown key %q", key)
		}
	}
	if files, err = validateCarryForwardList(root, "files", false); err != nil {
		return nil, nil, err
	}
	if dirs, err = validateCarryForwardList(root, "directories", true); err != nil {
		return nil, nil, err
	}
	return files, dirs, nil
}

func validateCarryForwardList(root map[string]any, key string, isDir bool) ([]string, error) {
	raw, present := root[key]
	if !present {
		return nil, nil
	}
	items, ok := raw.([]any)
	if !ok {
		return nil, fmt.Errorf("%s must be a list", key)
	}
	if len(items) > carryForwardMaxEntries {
		return nil, fmt.Errorf("%s has %d entries; limit is %d", key, len(items), carryForwardMaxEntries)
	}
	seen := make(map[string]bool, len(items))
	out := make([]string, 0, len(items))
	for i, item := range items {
		s, ok := item.(string)
		if !ok {
			return nil, fmt.Errorf("%s[%d] must be a string", key, i)
		}
		if err := validateCarryForwardPath(s, isDir); err != nil {
			return nil, fmt.Errorf("%s[%d] %q: %w", key, i, s, err)
		}
		if seen[s] {
			return nil, fmt.Errorf("%s[%d] %q is a duplicate", key, i, s)
		}
		seen[s] = true
		out = append(out, s)
	}
	return out, nil
}

// validateCarryForwardPath applies the same rules as the schema patterns: confined to .gsd/, only
// [A-Za-z0-9._-] segments, no empty, dot or .git segments, and not on the trust-bearing denylist.
func validateCarryForwardPath(p string, isDir bool) error {
	if !strings.HasPrefix(p, carryForwardRoot) {
		return errors.New("must be under .gsd/")
	}
	rest := p[len(carryForwardRoot):]
	if isDir {
		if !strings.HasSuffix(rest, "/") {
			return errors.New("directory entries must end with /")
		}
		rest = strings.TrimSuffix(rest, "/")
	}
	if rest == "" {
		return errors.New("must name a path below .gsd/")
	}
	for _, seg := range strings.Split(rest, "/") {
		switch {
		case seg == "":
			return errors.New("empty path segment")
		case seg == "." || seg == "..":
			return errors.New("dot segments are not allowed")
		case strings.EqualFold(seg, ".git"):
			return errors.New(".git segments are not allowed")
		}
		for _, r := range seg {
			if (r < 'a' || r > 'z') && (r < 'A' || r > 'Z') && (r < '0' || r > '9') && r != '.' && r != '_' && r != '-' {
				return fmt.Errorf("character %q is not allowed", r)
			}
		}
	}
	lower := strings.ToLower(p)
	if carryForwardDenied[lower] || lower == ".gsd/gates" || strings.HasPrefix(lower, ".gsd/gates/") {
		return errors.New("path is on the carry-forward denylist")
	}
	return nil
}

// carryForwardGit runs a fixed-argv git command (no shell) and returns stdout capped at limit bytes.
func carryForwardGit(workspace string, limit int, args ...string) ([]byte, error) {
	ctx, cancel := context.WithTimeout(context.Background(), carryForwardGitTimeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, "git", append([]string{"-C", workspace}, args...)...)
	stdout, err := cmd.StdoutPipe()
	if err != nil {
		return nil, err
	}
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	if err := cmd.Start(); err != nil {
		return nil, err
	}
	data, readErr := io.ReadAll(io.LimitReader(stdout, int64(limit)+1))
	if len(data) > limit {
		_ = cmd.Process.Kill()
		_ = cmd.Wait()
		return data[:limit+1], nil
	}
	if waitErr := cmd.Wait(); waitErr != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = waitErr.Error()
		}
		return nil, errors.New(msg)
	}
	return data, readErr
}
