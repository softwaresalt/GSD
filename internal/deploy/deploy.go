// Package deploy implements the native `gsd install` (alias `gsd deploy`) and `gsd update`
// workflows directly in the Go binary, reading from `gsd-assets.zip` in memory without shell scripts.
package deploy

import (
	"bufio"
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"net"
	"net/http"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/verifyworkspace"
	"github.com/softwaresalt/GSD/internal/version"
	"gopkg.in/yaml.v3"
)

const (
	packRegistryRelPath = "templates/packs/capability-pack-registry.yaml"
	releaseDownloadBase = "https://github.com/softwaresalt/GSD/releases/latest/download"
)

// Exit codes matching the documented deploy/install contract.
const (
	ExitOK        = 0
	ExitPreflight = 1
	ExitBootstrap = 2
	ExitRegister  = 3
	ExitScaffold  = 4
	ExitVerify    = 5
)

// RuntimeManifestSchemaVersion is the schema version for .gsd/runtime-manifest.json.
const RuntimeManifestSchemaVersion = "1.0.0"

var (
	// ErrSameSourceAndDestination is returned when copyFile is called with identical source and destination paths.
	ErrSameSourceAndDestination = errors.New("source and destination paths refer to the same file")
	// ErrPrebuiltBundleRequired is returned when an unpacked template tree is provided instead of a pre-built release archive.
	ErrPrebuiltBundleRequired = errors.New("pre-built gsd-assets-v<version>.zip archive required; unpacked source trees are refused")
	// ErrChecksumManifestMissing is returned when SHA256SUMS is missing or lacks an entry for a required release artifact.
	ErrChecksumManifestMissing = errors.New("SHA256SUMS manifest is missing or incomplete")
	// ErrChecksumMismatch is returned when a staged artifact digest does not match SHA256SUMS or explicit checksum flags.
	ErrChecksumMismatch = errors.New("artifact SHA-256 digest mismatch")
	// ErrChecksumRequired is returned when an offline update source provides neither SHA256SUMS nor --sha256 + --binary-sha256.
	ErrChecksumRequired = errors.New("offline update requires SHA256SUMS or explicit --sha256 and --binary-sha256")
	// ErrInvalidExecutableImage is returned when the staged executable fails platform header or minimum-size validation.
	ErrInvalidExecutableImage = errors.New("staged executable image is invalid or truncated")
	// ErrDowngradeRefused is returned when the target version is older than the active version and --force is not set.
	ErrDowngradeRefused = errors.New("refusing to downgrade installed runtime without --force")
)

// ValidateExecutableHeader verifies platform magic headers (PE/ELF/Mach-O) and non-truncated size.
func ValidateExecutableHeader(path, goos string) error {
	if err := bundle.ValidateExecutableHeader(path, goos); err != nil {
		return fmt.Errorf("%w: %w", ErrInvalidExecutableImage, err)
	}
	return nil
}

// ParseSHA256Sums parses a SHA256SUMS manifest into a map of basename -> lowercase 64-hex digest.
func ParseSHA256Sums(raw []byte) map[string]string {
	out := make(map[string]string)
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		line = strings.TrimSpace(line)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		fields := strings.Fields(line)
		if len(fields) < 2 {
			continue
		}
		digest := strings.ToLower(strings.TrimSpace(fields[0]))
		if !isValidSHA256Hex(digest) {
			continue
		}
		name := strings.TrimSpace(fields[len(fields)-1])
		name = strings.TrimPrefix(name, "*")
		name = strings.TrimPrefix(name, "./")
		base := filepath.Base(name)
		if base != "" && base != "." {
			out[base] = digest
		}
	}
	return out
}

func buildImmutableTagAssetBaseURL(baseURL, tag string) string {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		b = releaseDownloadBase
	}
	if strings.HasSuffix(b, "/releases/latest/download") {
		return strings.TrimSuffix(b, "/releases/latest/download") + "/releases/download/" + tag
	}
	if strings.HasSuffix(b, "/releases/latest") {
		return strings.TrimSuffix(b, "/releases/latest") + "/releases/download/" + tag
	}
	if idx := strings.Index(b, "/releases/download/"); idx >= 0 {
		return b[:idx] + "/releases/download/" + tag
	}
	return b + "/releases/download/" + tag
}

var maxDownloadFileBytes int64 = 256 << 20

const maxDownloadRedirects = 10

func isLoopbackHost(host string) bool {
	h := strings.TrimSuffix(strings.TrimSpace(host), ".")
	if strings.EqualFold(h, "localhost") {
		return true
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsLoopback()
	}
	return false
}

func isForbiddenIPLiteral(host string) bool {
	h := strings.TrimSpace(host)
	if strings.Contains(h, "%") {
		base, _, _ := strings.Cut(h, "%")
		if ip := net.ParseIP(base); ip != nil {
			// Any zoned IP literal (e.g. fe80::1%eth0) is link-local/interface-scoped and forbidden.
			return true
		}
	}
	if ip := net.ParseIP(h); ip != nil {
		return ip.IsUnspecified() || ip.IsLinkLocalUnicast() || ip.IsLinkLocalMulticast() || (ip.IsPrivate() && !ip.IsLoopback())
	}
	return false
}

func validateReleaseEndpointURL(rawURL string) (*url.URL, error) {
	trimmed := strings.TrimSpace(rawURL)
	if trimmed == "" || strings.ContainsAny(trimmed, "?#") {
		return nil, fmt.Errorf("invalid release URL %q", rawURL)
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" || u.User != nil || u.RawQuery != "" || u.ForceQuery || u.Fragment != "" {
		return nil, fmt.Errorf("invalid release URL %q", rawURL)
	}
	host := u.Hostname()
	if host == "" || isForbiddenIPLiteral(host) {
		return nil, fmt.Errorf("invalid release URL host %q", rawURL)
	}
	if strings.EqualFold(u.Scheme, "https") {
		return u, nil
	}
	if strings.EqualFold(u.Scheme, "http") && isLoopbackHost(host) {
		return u, nil
	}
	return nil, fmt.Errorf("unsafe release URL scheme/host %q", rawURL)
}

func validateDownloadRedirectURL(target *url.URL, via []*http.Request) error {
	if len(via) >= maxDownloadRedirects {
		return fmt.Errorf("stopped after %d redirects", maxDownloadRedirects)
	}
	if target == nil || target.Scheme == "" || target.Host == "" || target.User != nil || target.Fragment != "" || strings.Contains(target.String(), "#") {
		return errors.New("unsafe download redirect URL")
	}
	host := target.Hostname()
	if host == "" || isForbiddenIPLiteral(host) {
		return fmt.Errorf("unsafe download redirect host %q", host)
	}
	if !strings.EqualFold(target.Scheme, "https") && !(strings.EqualFold(target.Scheme, "http") && isLoopbackHost(host)) {
		return fmt.Errorf("unsafe download redirect scheme/host %q", target.Redacted())
	}
	if len(via) > 0 {
		first := via[0].URL
		prev := via[len(via)-1].URL
		if (first != nil && strings.EqualFold(first.Scheme, "https") && !strings.EqualFold(target.Scheme, "https")) ||
			(prev != nil && strings.EqualFold(prev.Scheme, "https") && !strings.EqualFold(target.Scheme, "https")) {
			return errors.New("refusing HTTPS-to-HTTP redirect downgrade")
		}
		if first != nil && !isLoopbackHost(first.Hostname()) && isLoopbackHost(host) {
			return errors.New("refusing redirect from non-loopback origin to loopback target")
		}
	}
	return nil
}

// ResolveReleaseTag resolves the concrete release tag (v<ver>) from baseURL once.
func ResolveReleaseTag(ctx context.Context, baseURL string) (string, string, error) {
	b := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if b == "" {
		b = releaseDownloadBase
	}
	if _, err := validateReleaseEndpointURL(b); err != nil {
		return "", "", err
	}
	if idx := strings.Index(b, "/releases/download/"); idx >= 0 {
		tail := strings.Trim(b[idx+len("/releases/download/"):], "/")
		seg := strings.Split(tail, "/")[0]
		ver := bundle.NormalizeSemver(seg)
		if bundle.IsValidSemver(ver) {
			tag := "v" + ver
			return tag, b[:idx] + "/releases/download/" + tag, nil
		}
	}

	probeBase := b
	if strings.HasSuffix(probeBase, "/releases/latest/download") {
		probeBase = strings.TrimSuffix(probeBase, "/download")
	} else if !strings.HasSuffix(probeBase, "/releases/latest") {
		probeBase = probeBase + "/releases/latest"
	}

	noRedirectClient := &http.Client{
		Timeout: 30 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, probeBase, nil)
	if err != nil {
		return "", "", err
	}
	req.Header.Set("Accept", "application/json")
	resp, err := noRedirectClient.Do(req)
	if err != nil {
		return "", "", err
	}
	defer func() { _ = resp.Body.Close() }()

	var rawCandidate string
	if loc := strings.TrimSpace(resp.Header.Get("Location")); loc != "" {
		if strings.ContainsAny(loc, "?#") {
			return "", "", fmt.Errorf("unsafe release redirect Location %q", loc)
		}
		locURL, pErr := url.Parse(loc)
		if pErr != nil {
			return "", "", fmt.Errorf("invalid release redirect Location %q: %w", loc, pErr)
		}
		resolvedLoc := req.URL.ResolveReference(locURL)
		if rErr := validateDownloadRedirectURL(resolvedLoc, []*http.Request{req}); rErr != nil {
			return "", "", fmt.Errorf("unsafe release redirect Location %q: %w", loc, rErr)
		}
		parts := strings.Split(strings.TrimRight(resolvedLoc.Path, "/"), "/")
		rawCandidate = parts[len(parts)-1]
	}
	if rawCandidate == "" && resp.StatusCode == http.StatusOK {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
		var parsed struct {
			TagName string `json:"tag_name"`
			Version string `json:"version"`
		}
		if json.Unmarshal(body, &parsed) == nil {
			if parsed.TagName != "" {
				rawCandidate = parsed.TagName
			} else if parsed.Version != "" {
				rawCandidate = parsed.Version
			}
		}
		if rawCandidate == "" {
			rawCandidate = strings.TrimSpace(string(body))
		}
	}
	ver := bundle.NormalizeSemver(rawCandidate)
	if !bundle.IsValidSemver(ver) {
		return "", "", fmt.Errorf("failed to resolve immutable release tag from %s (got %q, HTTP %d)", probeBase, rawCandidate, resp.StatusCode)
	}
	tag := "v" + ver
	return tag, buildImmutableTagAssetBaseURL(b, tag), nil
}

// InstalledBundleRecord records a versioned bundle archive installed under .gsd/.
type InstalledBundleRecord = bundle.InstalledBundleRecord

// RuntimeManifest is the persisted schema for <workspace>/.gsd/runtime-manifest.json.
type RuntimeManifest = bundle.RuntimeManifest

var sha256HexRe = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

func isCleanSingleName(name string) bool {
	original := name
	name = strings.TrimSpace(name)
	if original != name || name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\:`) {
		return false
	}
	return filepath.Base(name) == name
}

func isValidSHA256Hex(s string) bool {
	return sha256HexRe.MatchString(strings.TrimSpace(s))
}

// ValidateRuntimeManifest validates a RuntimeManifest structure and fields.
func ValidateRuntimeManifest(rm RuntimeManifest) error {
	return bundle.ValidateRuntimeManifest(rm)
}

// ReadRuntimeManifest reads and validates <gsdDir>/runtime-manifest.json.
func ReadRuntimeManifest(gsdDir string) (*RuntimeManifest, error) {
	p := filepath.Join(gsdDir, bundle.RuntimeManifestFilename)
	info, err := os.Lstat(p)
	if err != nil {
		return nil, err
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: runtime-manifest.json is not a regular file", bundle.ErrRuntimeManifestInvalid)
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, err
	}
	var rm RuntimeManifest
	if err := json.Unmarshal(raw, &rm); err != nil {
		return nil, fmt.Errorf("%w: %w", bundle.ErrRuntimeManifestInvalid, err)
	}
	if err := ValidateRuntimeManifest(rm); err != nil {
		return nil, err
	}
	if err := bundle.ValidateRuntimeManifestPair(gsdDir, rm); err != nil {
		return nil, err
	}
	return &rm, nil
}

func readRuntimeManifestBinding(manifestDir, pairDir string) (*RuntimeManifest, error) {
	path := filepath.Join(manifestDir, bundle.RuntimeManifestFilename)
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(path) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: runtime-manifest.json is not a regular file", bundle.ErrRuntimeManifestInvalid)
	}
	raw, err := os.ReadFile(path)
	if err != nil {
		return nil, err
	}
	var rm RuntimeManifest
	if err := json.Unmarshal(raw, &rm); err != nil {
		return nil, fmt.Errorf("%w: %w", bundle.ErrRuntimeManifestInvalid, err)
	}
	if err := ValidateRuntimeManifest(rm); err != nil {
		return nil, err
	}
	if err := bundle.ValidateRuntimeManifestPair(pairDir, rm); err != nil {
		return nil, err
	}
	return &rm, nil
}

// WriteRuntimeManifestAtomic atomically writes <gsdDir>/runtime-manifest.json after validation.
func WriteRuntimeManifestAtomic(gsdDir string, rm RuntimeManifest) error {
	if err := ValidateRuntimeManifest(rm); err != nil {
		return err
	}
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		return err
	}
	raw, err := json.MarshalIndent(rm, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	if err := ops.AtomicWriteFile(filepath.Join(gsdDir, bundle.RuntimeManifestFilename), raw, 0o644); err != nil {
		return err
	}
	return ops.SyncDirectoryDurable(gsdDir)
}

var runtimeIgnoreRules = []string{
	"# gsd-runtime-ignore",
	".bin/",
	"/.env",
	"/.env.*",
	"!/.env.example",
	".gsd/backups/",
	".gsd/gsd",
	".gsd/gsd.exe",
	".gsd/*.exe",
	".gsd/*.old",
	".gsd/*.bak",
	".gsd/*.zip",
	".gsd/SHA256SUMS",
	".gsd/runtime-manifest.json",
	".gsd/activation-intent.json",
	".gsd/staging/",
	".gsd/runtime/",
	".gsd/gates/",
}

func verifyEffectiveRuntimeIgnorePathsContext(ctx context.Context, wsAbs string, probePaths []string) (bool, error) {
	if err := ctx.Err(); err != nil {
		return false, err
	}
	repo, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "rev-parse", "--is-inside-work-tree"},
		Dir:            wsAbs,
		Env:            ChildGitEnv(),
		WorkspaceRoot:  wsAbs,
		MaxOutputBytes: 1 << 20,
	})
	if err != nil {
		return false, err
	}
	if repo.ExitCode != 0 {
		stderr := strings.ToLower(string(repo.Stderr))
		if strings.Contains(stderr, "not a git repository") {
			return true, nil
		}
		return false, fmt.Errorf("git rev-parse could not verify workspace repository (exit %d): %s", repo.ExitCode, strings.TrimSpace(string(repo.Stderr)))
	}
	if strings.TrimSpace(string(repo.Stdout)) != "true" {
		return true, nil
	}
	for _, rel := range probePaths {
		result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
			Allowlist:      []string{"git"},
			Argv:           []string{"git", "check-ignore", "-q", "--", filepath.ToSlash(rel)},
			Dir:            wsAbs,
			Env:            ChildGitEnv(),
			WorkspaceRoot:  wsAbs,
			MaxOutputBytes: 1 << 20,
		})
		if err != nil {
			return false, err
		}
		switch result.ExitCode {
		case 0:
		case 1:
			return false, nil
		default:
			return false, fmt.Errorf("git check-ignore could not verify %s (exit %d): %s", rel, result.ExitCode, strings.TrimSpace(string(result.Stderr)))
		}
	}
	return true, nil
}

func defaultRuntimeIgnoreProbePaths() []string {
	return []string{
		".bin/gsd", ".bin/gsd.exe",
		".bin/" + bundle.DefaultBundleFilename,
		".bin/" + bundle.VersionedBundleFilename(version.Version),
		".bin/" + bundle.RuntimeManifestFilename,
		".bin/" + bundle.ActivationIntentFilename,
		".bin/SHA256SUMS",
		".bin/staging/probe",
		".bin/runtime/probe",
		".gsd/gsd", ".gsd/gsd.exe",
		".gsd/" + bundle.DefaultBundleFilename,
		".gsd/" + bundle.VersionedBundleFilename(version.Version),
		".gsd/" + bundle.RuntimeManifestFilename,
		".env", ".env.local",
		".gsd/backups/probe", ".gsd/runtime/probe", ".gsd/runtime-manifest.json",
		".gsd/gates/shipment-branch/probe.branch",
	}
}

func planRuntimeIgnoreProbePaths(wsAbs string, plan *BootstrapPlan) []string {
	if plan == nil {
		return defaultRuntimeIgnoreProbePaths()
	}
	paths := make([]string, 0, 20)
	seen := make(map[string]bool)
	add := func(path ...string) {
		for _, item := range path {
			if !seen[item] {
				seen[item] = true
				paths = append(paths, item)
			}
		}
	}
	for _, action := range plan.Actions {
		switch {
		case action.Name == "bootstrap-runtime" || action.Name == "activate-runtime":
			if isGSDSourceWorkspace(wsAbs) {
				add(".gsd/gsd", ".gsd/gsd.exe",
					".gsd/"+bundle.DefaultBundleFilename,
					".gsd/"+bundle.VersionedBundleFilename(version.Version),
					".gsd/SHA256SUMS", ".gsd/"+bundle.RuntimeManifestFilename,
					".gsd/"+bundle.ActivationIntentFilename, ".gsd/staging/probe")
			} else {
				add(".bin/gsd", ".bin/gsd.exe", ".bin/"+bundle.DefaultBundleFilename,
					".bin/"+bundle.VersionedBundleFilename(version.Version),
					".bin/SHA256SUMS", ".bin/"+bundle.RuntimeManifestFilename,
					".bin/"+bundle.ActivationIntentFilename, ".bin/staging/probe",
					".bin/runtime/probe")
			}
		case strings.HasPrefix(action.Name, "provision-pack:"):
			pack := strings.TrimPrefix(action.Name, "provision-pack:")
			switch pack {
			case "backlogit":
				add(".bin/backlogit", ".bin/backlogit.exe")
			case "agent-engram":
				add(".bin/engram", ".bin/engram.exe")
			case "kbdb":
				add(".bin/kbdb", ".bin/kbdb.exe")
			}
		case action.Name == "scaffold-runtime-surfaces":
			add(".env", ".env.local")
		case action.Name == "scaffold-config":
			add(".gsd/backups/probe", ".gsd/gates/shipment-branch/probe.branch")
		}
		if plan.Force && (action.Name == "scaffold-runtime-surfaces" ||
			strings.HasPrefix(action.Name, "register:")) {
			add(".gsd/backups/probe")
		}
	}
	return paths
}

func planRuntimeIgnoreRules(wsAbs string, plan *BootstrapPlan) []string {
	if plan == nil {
		return append([]string(nil), runtimeIgnoreRules...)
	}
	rules := []string{"# gsd-runtime-ignore"}
	seen := map[string]bool{rules[0]: true}
	add := func(rule ...string) {
		for _, item := range rule {
			if !seen[item] {
				seen[item] = true
				rules = append(rules, item)
			}
		}
	}
	for _, action := range plan.Actions {
		switch {
		case action.Name == "bootstrap-runtime" || action.Name == "activate-runtime":
			if isGSDSourceWorkspace(wsAbs) {
				add(".gsd/gsd", ".gsd/gsd.exe", ".gsd/*.exe", ".gsd/*.old",
					".gsd/*.bak", ".gsd/*.zip", ".gsd/SHA256SUMS",
					".gsd/runtime-manifest.json", ".gsd/activation-intent.json",
					".gsd/staging/")
			} else {
				add(".bin/")
			}
		case strings.HasPrefix(action.Name, "provision-pack:"):
			add(".bin/")
		case action.Name == "scaffold-runtime-surfaces":
			add("/.env", "/.env.*", "!/.env.example")
		case action.Name == "scaffold-config":
			add(".gsd/backups/", ".gsd/gates/")
		}
		if plan.Force && (action.Name == "scaffold-runtime-surfaces" ||
			strings.HasPrefix(action.Name, "register:")) {
			add(".gsd/backups/")
		}
	}
	return rules
}

func ensureWorkspaceRuntimeIgnoreRulesForPlan(ctx context.Context, wsAbs, excludeMode string, plan *BootstrapPlan) (string, error) {
	if err := ctx.Err(); err != nil {
		return "", err
	}
	if info, err := os.Lstat(wsAbs); err != nil || backlogroot.IsSymlinkOrReparsePoint(wsAbs) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
		return "", fmt.Errorf("workspace root %s is not a safe directory", wsAbs)
	}
	target := filepath.Join(wsAbs, ".gitignore")
	if excludeMode == "info-exclude" {
		target = filepath.Join(wsAbs, ".git", "info", "exclude")
	}
	targetMode := os.FileMode(0o644)
	targetExisted := false
	if info, err := os.Lstat(target); err == nil {
		if backlogroot.IsSymlinkOrReparsePoint(target) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
			return "", fmt.Errorf("refusing symlink or non-regular ignore file: %s", target)
		}
		targetMode = info.Mode().Perm() & targetMode
		targetExisted = true
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
		return "", err
	}
	var existing string
	if raw, err := os.ReadFile(target); err == nil {
		existing = strings.ReplaceAll(string(raw), "\r\n", "\n")
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", err
	}
	var missing []string
	lines := strings.Split(existing, "\n")
	lineSet := make(map[string]bool, len(lines))
	for _, l := range lines {
		lineSet[strings.TrimSpace(l)] = true
	}
	for _, rule := range planRuntimeIgnoreRules(wsAbs, plan) {
		if !lineSet[rule] {
			missing = append(missing, rule)
		}
	}
	prependRules := func(rules []string) error {
		if len(rules) == 0 {
			return nil
		}
		var b strings.Builder
		for _, rule := range rules {
			b.WriteString(rule)
			b.WriteByte('\n')
		}
		if existing != "" {
			b.WriteByte('\n')
			b.WriteString(existing)
		}
		existing = b.String()
		if err := ops.AtomicWriteFile(target, []byte(existing), targetMode); err != nil {
			return err
		}
		return nil
	}
	original := existing
	if err := prependRules(missing); err != nil {
		return "", err
	}
	rollback := func() error {
		if targetExisted {
			return ops.AtomicWriteFile(target, []byte(original), targetMode)
		}
		return ops.RemoveFileVacatePath(target)
	}
	effective, err := verifyEffectiveRuntimeIgnorePathsContext(ctx, wsAbs, planRuntimeIgnoreProbePaths(wsAbs, plan))
	if err != nil {
		return "", errors.Join(err, rollback())
	}
	if !effective {
		return "", errors.Join(errors.New("runtime ignore rules are not effective; refusing to override operator negations"), rollback())
	}
	return target, nil
}

// EnsureWorkspaceRuntimeIgnoreRulesContext idempotently writes the # gsd-runtime-ignore block to .gitignore or .git/info/exclude.
func EnsureWorkspaceRuntimeIgnoreRulesContext(ctx context.Context, wsAbs, excludeMode string) (string, error) {
	return ensureWorkspaceRuntimeIgnoreRulesForPlan(ctx, wsAbs, excludeMode, nil)
}

func EnsureWorkspaceRuntimeIgnoreRules(wsAbs, excludeMode string) (string, error) {
	return EnsureWorkspaceRuntimeIgnoreRulesContext(context.Background(), wsAbs, excludeMode)
}

func sha256FileHex(p string) (string, error) {
	raw, err := os.ReadFile(p)
	if err != nil {
		return "", err
	}
	sum := sha256.Sum256(raw)
	return hex.EncodeToString(sum[:]), nil
}

func inspectRegularFile(path string) (os.FileInfo, error) {
	info, err := os.Lstat(path)
	if err != nil {
		return nil, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(path) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%w: %s is not a regular non-linked file", ops.ErrPathEscape, path)
	}
	return info, nil
}

func explicitRuntimePairDigests(zipPath, exePath, wantVer string) (string, string, error) {
	dir := filepath.Dir(zipPath)
	rm, manifestErr := ReadRuntimeManifest(dir)
	if manifestErr == nil && rm != nil &&
		bundle.NormalizeSemver(rm.ActiveVersion) == bundle.NormalizeSemver(wantVer) &&
		filepath.Clean(filepath.Join(dir, rm.BundlePath)) == filepath.Clean(zipPath) &&
		filepath.Clean(filepath.Join(dir, rm.ExecutablePath)) == filepath.Clean(exePath) {
		return rm.BundleSHA256, rm.ExecutableSHA256, nil
	}
	if manifestErr != nil && !errors.Is(manifestErr, fs.ErrNotExist) {
		return "", "", fmt.Errorf("%w: runtime manifest pair rejected: %v", ErrChecksumRequired, manifestErr)
	}
	raw, err := os.ReadFile(filepath.Join(dir, "SHA256SUMS"))
	if err != nil {
		return "", "", fmt.Errorf("%w: explicit archive/executable pair requires runtime-manifest.json or SHA256SUMS: %v", ErrChecksumRequired, err)
	}
	sums := ParseSHA256Sums(raw)
	wantZip := sums[filepath.Base(zipPath)]
	if wantZip == "" {
		wantZip = sums[bundle.VersionedBundleFilename(wantVer)]
	}
	wantExe := sums[filepath.Base(exePath)]
	if wantExe == "" {
		wantExe = sums[platformReleaseAssetName()]
	}
	if wantZip == "" || wantExe == "" {
		return "", "", ErrChecksumManifestMissing
	}
	return wantZip, wantExe, nil
}

func publisherRuntimePairDigests(ctx context.Context, ver, releaseURL string, allowNetwork bool) (string, string, error) {
	if !allowNetwork {
		return "", "", fmt.Errorf("offline install cannot authenticate an implicitly discovered runtime: %w", ErrChecksumRequired)
	}
	base := strings.TrimSpace(releaseURL)
	if base == "" {
		base = releaseDownloadBase
	}
	if _, err := validateReleaseEndpointURL(base); err != nil {
		return "", "", err
	}
	sumsURL := buildImmutableTagAssetBaseURL(base, "v"+ver) + "/SHA256SUMS"
	raw, err := downloadReleaseBytes(ctx, sumsURL)
	if err != nil {
		return "", "", fmt.Errorf("%w: read release checksums: %w", ErrChecksumManifestMissing, err)
	}
	sums := ParseSHA256Sums(raw)
	wantZip := sums[bundle.VersionedBundleFilename(ver)]
	wantExe := sums[platformReleaseAssetName()]
	if wantZip == "" || wantExe == "" {
		return "", "", ErrChecksumManifestMissing
	}
	return wantZip, wantExe, nil
}

func findSiblingRuntimeExecutable(dir string) (string, error) {
	for _, name := range []string{platformReleaseAssetName(), platformExecutableName()} {
		path := filepath.Join(dir, name)
		if _, err := inspectRegularFile(path); err == nil {
			return path, nil
		} else if !errors.Is(err, fs.ErrNotExist) {
			return "", err
		}
	}
	return "", nil
}

func provisionWorkspaceRuntimeFromZip(ctx context.Context, source *BootstrapSourceProvenance, kind SourceKind, staged *StagedArtifacts, releaseURL string, allowNetwork bool) error {
	if _, err := inspectRegularFile(source.Path); err != nil {
		return err
	}
	if err := copyFile(source.Path, staged.StagedZipPath, 0o644); err != nil {
		return err
	}
	zipSHA, err := sha256FileHex(staged.StagedZipPath)
	if err != nil {
		return err
	}
	if zipSHA != source.Digest {
		return fmt.Errorf("%w: staged bundle differs from frozen bootstrap source", ErrChecksumMismatch)
	}

	var executable, wantZip, wantExe string
	srcDir := filepath.Dir(source.Path)
	switch kind {
	case sourceExplicitArchive:
		executable, err = findSiblingRuntimeExecutable(srcDir)
		if err != nil {
			return err
		}
		if executable != "" {
			wantZip, wantExe, err = explicitRuntimePairDigests(source.Path, executable, staged.TargetVersion)
		} else {
			executable, wantZip, wantExe, err = explicitRunningExecutableBinding(srcDir, source.Path, staged.TargetVersion)
		}
	case sourceWorkspaceArchive, sourceExecutableArchive:
		// Adjacent checksums and runtime manifests describe local state, not publisher provenance.
		wantZip, wantExe, err = publisherRuntimePairDigests(ctx, staged.TargetVersion, releaseURL, allowNetwork)
	default:
		return errors.New("archive activation requires a recognized bootstrap source kind")
	}
	if err != nil {
		return err
	}
	if !strings.EqualFold(zipSHA, wantZip) {
		return fmt.Errorf("%w: staged bundle", ErrChecksumMismatch)
	}
	if kind != sourceExplicitArchive {
		executable, err = findSiblingRuntimeExecutable(srcDir)
		if err != nil {
			return err
		}
		if executable == "" {
			executable, err = os.Executable()
			if err != nil {
				return err
			}
		}
	}
	exeSHA, err := stageRuntimeExecutable(executable, staged.StagedExePath)
	if err != nil {
		return err
	}
	if !strings.EqualFold(exeSHA, wantExe) {
		return fmt.Errorf("%w: staged executable", ErrChecksumMismatch)
	}
	staged.TargetBundleSHA256, staged.TargetExeSHA256 = wantZip, wantExe
	return nil
}

func explicitRunningExecutableBinding(srcDir, zipPath, ver string) (string, string, string, error) {
	rm, err := readRuntimeManifestBinding(srcDir, srcDir)
	if errors.Is(err, fs.ErrNotExist) && filepath.Base(srcDir) == ".bin" {
		rm, err = readRuntimeManifestBinding(filepath.Join(filepath.Dir(srcDir), ".gsd"), srcDir)
	}
	if err != nil {
		return "", "", "", fmt.Errorf("%w: cannot bind running executable to explicit archive: %v", bundle.ErrBundleAliasUnbound, err)
	}
	if bundle.NormalizeSemver(rm.ActiveVersion) != ver || filepath.Join(srcDir, rm.BundlePath) != zipPath {
		return "", "", "", bundle.ErrBundleAliasUnbound
	}
	self, err := os.Executable()
	return self, rm.BundleSHA256, rm.ExecutableSHA256, err
}

func stageRuntimeExecutable(executable, stagedExe string) (string, error) {
	if _, err := inspectRegularFile(executable); err != nil {
		return "", err
	}
	if err := copyFile(executable, stagedExe, 0o755); err != nil {
		return "", err
	}
	if err := ValidateExecutableHeader(stagedExe, runtime.GOOS); err != nil {
		return "", err
	}
	return sha256FileHex(stagedExe)
}

// InstallOptions configures `gsd install` / `gsd deploy`.
type InstallOptions struct {
	Workspace           string
	Preset              string
	Packs               string
	Register            string
	HomePath            string
	Bootstrap           bool
	Interactive         bool
	DryRun              bool
	Force               bool
	Offline             bool
	SkipPackBinaries    bool
	ReleaseURL          string
	PackReleaseBaseURL  string
	PackAuthToken       string
	BacklogitReleaseTag string
	BacklogitSHA256     string
	EmitJSON            bool
	RegisterFn          func(registerTarget, homePath string, stdout, stderr io.Writer) int
	Stdin               io.Reader
	planned             *BootstrapPlan
}

func renderInstallConfig(existing []byte, preset string, selectedPacks []string) ([]byte, error) {
	targetSchema := "1.3.0"
	if slices.Contains(selectedPacks, "testdrive") {
		targetSchema = "1.6.0"
	}
	doc := yaml.Node{Kind: yaml.DocumentNode}
	mapping := &yaml.Node{Kind: yaml.MappingNode, Tag: "!!map"}
	doc.Content = []*yaml.Node{mapping}
	if len(bytes.TrimSpace(existing)) != 0 {
		doc = yaml.Node{}
		if err := yaml.Unmarshal(existing, &doc); err != nil {
			return nil, fmt.Errorf("parse existing .gsd/config.yaml: %w", err)
		}
		if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
			return nil, errors.New("existing .gsd/config.yaml root is not a mapping")
		}
		mapping = doc.Content[0]
	}
	find := func(key string) (index int, value *yaml.Node) {
		for i := 0; i+1 < len(mapping.Content); i += 2 {
			if mapping.Content[i].Value == key {
				return i, mapping.Content[i+1]
			}
		}
		return -1, nil
	}
	setScalar := func(key, value string, style yaml.Style) {
		index, existingValue := find(key)
		node := &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value, Style: style}
		if index >= 0 {
			node.HeadComment = existingValue.HeadComment
			node.LineComment = existingValue.LineComment
			node.FootComment = existingValue.FootComment
			mapping.Content[index+1] = node
			return
		}
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			node,
		)
	}
	index, schemaNode := find("schema_version")
	if index < 0 || schemaNode == nil || !bundle.IsValidSemver(schemaNode.Value) ||
		bundle.CompareSemver(schemaNode.Value, targetSchema) < 0 {
		setScalar("schema_version", targetSchema, yaml.DoubleQuotedStyle)
	}
	setScalar("preset", preset, 0)
	packs := &yaml.Node{Kind: yaml.SequenceNode, Tag: "!!seq"}
	if len(selectedPacks) == 0 {
		packs.Style = yaml.FlowStyle
	}
	for _, pack := range selectedPacks {
		packs.Content = append(packs.Content, &yaml.Node{
			Kind: yaml.ScalarNode, Tag: "!!str", Value: pack,
		})
	}
	if index, old := find("capability_packs"); index >= 0 {
		packs.HeadComment = old.HeadComment
		packs.LineComment = old.LineComment
		packs.FootComment = old.FootComment
		mapping.Content[index+1] = packs
	} else {
		mapping.Content = append(mapping.Content,
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: "capability_packs"},
			packs,
		)
	}
	return yaml.Marshal(&doc)
}

func writeBootstrapConfig(wsAbs, gsdDir, configPath string, opts InstallOptions, selectedPacks []string, rendered []byte) (written, backedUp bool, err error) {
	for _, guard := range []string{gsdDir, configPath} {
		if info, lErr := os.Lstat(guard); lErr == nil {
			if backlogroot.IsSymlinkOrReparsePoint(guard) ||
				info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
				return false, false, fmt.Errorf("%w: refusing to write symlink or reparse point %s", ops.ErrPathEscape, guard)
			}
		} else if !errors.Is(lErr, fs.ErrNotExist) {
			return false, false, lErr
		}
	}
	if err := os.MkdirAll(gsdDir, 0o755); err != nil {
		return false, false, err
	}
	mode := os.FileMode(0o644)
	if info, statErr := os.Lstat(configPath); statErr == nil {
		if info.IsDir() || !info.Mode().IsRegular() {
			return false, false, fmt.Errorf("%w: config target %s is not a regular file", ops.ErrPathEscape, configPath)
		}
		existing, readErr := os.ReadFile(configPath)
		if readErr != nil {
			return false, false, readErr
		}
		mode = info.Mode().Perm() & mode
		if opts.Force {
			rendered, err = renderInstallConfig(existing, opts.Preset, selectedPacks)
			if err != nil {
				return false, false, err
			}
		}
		if err := backupScaffoldTarget(wsAbs, ".gsd/config.yaml", configPath); err != nil {
			return false, false, fmt.Errorf("create config backup: %w", err)
		}
		backedUp = true
		if !opts.Force {
			return false, true, nil
		}
	} else if !errors.Is(statErr, fs.ErrNotExist) {
		return false, false, statErr
	}
	if err := ops.AtomicWriteFile(configPath, rendered, mode); err != nil {
		return false, backedUp, err
	}
	return true, backedUp, nil
}

// AcquisitionPolicy freezes whether the install may use network and provision selected pack binaries.
type AcquisitionPolicy struct {
	AllowNetwork   bool
	ProvisionPacks bool
}

// UniversalBootstrapFiles lists the environment-agnostic .github/ bootstrap surface.
var UniversalBootstrapFiles = []string{
	".github/agents/auto-mergeinstall.agent.md",
	".github/agents/auto-tune.agent.md",
	".github/skills/workspace-discovery/SKILL.md",
	".github/skills/install-harness/SKILL.md",
	".github/skills/tune-harness/SKILL.md",
	".github/skills/verify-harness/SKILL.md",
	".github/prompts/install-harness.prompt.md",
	".github/prompts/tune-harness.prompt.md",
}

func installAcquisitionPolicy(opts InstallOptions) (AcquisitionPolicy, error) {
	if opts.planned != nil {
		return opts.planned.AcquisitionPolicy, nil
	}
	return AcquisitionPolicy{
		AllowNetwork:   !opts.Offline,
		ProvisionPacks: !opts.SkipPackBinaries,
	}, nil
}

// PackDetection holds per-pack presence and version detection results.
type PackDetection struct {
	Pack              string `json:"pack"`
	Status            string `json:"status"`
	Version           string `json:"version,omitempty"`
	RecommendedAction string `json:"recommended_action"`
	Selected          string `json:"selected"`
}

// InstallReport holds the structured result of `gsd install`.
type InstallReport struct {
	Workspace           string                    `json:"workspace"`
	Preset              string                    `json:"preset"`
	Register            string                    `json:"register"`
	GSDHome             string                    `json:"gsd_home"`
	SelectedPacks       []string                  `json:"selected_packs"`
	PackChecklist       []PackDetection           `json:"pack_checklist"`
	ProvisionedBinaries []ProvisionedBinaryReport `json:"provisioned_binaries,omitempty"`
	PlannedActions      []PlannedBootstrapAction  `json:"planned_actions,omitempty"`
	ConfigPath          string                    `json:"config_path"`
	DryRun              bool                      `json:"dry_run"`
	Status              string                    `json:"status"`
	ExitCode            int                       `json:"exit_code,omitempty"`
	Phase               string                    `json:"phase,omitempty"`
	Error               string                    `json:"error,omitempty"`
}

// UpdateOptions configures `gsd update`.
type UpdateOptions struct {
	Workspace    string
	TargetDir    string
	SourceDir    string
	ReleaseURL   string
	Version      string
	SHA256       string
	BinarySHA256 string
	Force        bool
	Register     string
	DryRun       bool
	EmitJSON     bool
	Offline      bool
	RegisterFn   func(registerTarget, homePath string, stdout, stderr io.Writer) int
}

// UpdateReport holds the structured result of `gsd update`.
type UpdateReport struct {
	TargetDir                       string `json:"target_dir"`
	BinaryPath                      string `json:"binary_path"`
	BundlePath                      string `json:"bundle_path"`
	PreviousVersion                 string `json:"previous_version,omitempty"`
	InstalledVersion                string `json:"installed_version,omitempty"`
	RunningBinaryReplacedWhileInUse bool   `json:"running_binary_replaced_while_in_use"`
	RestartRequired                 bool   `json:"restart_required"`
	RestartNotice                   string `json:"restart_notice,omitempty"`
	Source                          string `json:"source"`
	Register                        string `json:"register"`
	DryRun                          bool   `json:"dry_run"`
	Status                          string `json:"status"`
	ExitCode                        int    `json:"exit_code,omitempty"`
	Phase                           string `json:"phase,omitempty"`
	Error                           string `json:"error,omitempty"`
}

var envLineRe = regexp.MustCompile(`^\s*([A-Za-z_][A-Za-z0-9_]*)\s*=\s*(.*?)\s*$`)

// LoadEnvLocal loads unset KEY=VALUE pairs from <workspace>/.env.local if present.
func LoadEnvLocal(workspace string) error {
	return LoadEnvLocalContext(context.Background(), workspace)
}

func LoadEnvLocalContext(ctx context.Context, workspace string) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	wsAbs, err := filepath.Abs(workspace)
	if err != nil {
		return err
	}
	wsInfo, err := os.Lstat(wsAbs)
	if err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(wsAbs) || wsInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !wsInfo.IsDir() {
		return fmt.Errorf("%w: workspace %s is not a safe directory", ops.ErrPathEscape, wsAbs)
	}
	p, err := ops.ResolveContainedPath(wsAbs, ".env.local")
	if err != nil {
		return err
	}
	info, err := os.Lstat(p)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(p) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("%w: .env.local is not a regular non-linked file", ops.ErrPathEscape)
	}
	tracked, trackedErr := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist:      []string{"git"},
		Argv:           []string{"git", "ls-files", "--error-unmatch", "--", ".env.local"},
		Dir:            wsAbs,
		Env:            ChildGitEnv(),
		WorkspaceRoot:  wsAbs,
		MaxOutputBytes: 1 << 20,
	})
	if trackedErr != nil {
		return fmt.Errorf("verify .env.local is untracked: %w", trackedErr)
	}
	switch tracked.ExitCode {
	case 0:
		return fmt.Errorf("tracked .env.local refused")
	case 1:
	default:
		stderr := strings.ToLower(string(tracked.Stderr))
		if !strings.Contains(stderr, "not a git repository") {
			return fmt.Errorf("git ls-files could not verify .env.local is untracked (exit %d): %s", tracked.ExitCode, strings.TrimSpace(string(tracked.Stderr)))
		}
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.ReplaceAll(string(raw), "\r\n", "\n"), "\n") {
		m := envLineRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[1]
		if deniedEnvLocalKey(name) {
			return fmt.Errorf("refusing process override from .env.local: %s", name)
		}
		val := strings.TrimSpace(m[2])
		if len(val) >= 2 && ((val[0] == '"' && val[len(val)-1] == '"') || (val[0] == '\'' && val[len(val)-1] == '\'')) {
			val = val[1 : len(val)-1]
		}
		if _, exists := os.LookupEnv(name); !exists {
			if err := os.Setenv(name, val); err != nil {
				return fmt.Errorf("set environment from .env.local key %s: %w", name, err)
			}
		}
	}
	return nil
}

func deniedEnvLocalKey(name string) bool {
	upper := strings.ToUpper(strings.TrimSpace(name))
	if upper == "" {
		return true
	}
	for _, exact := range []string{
		"PATH", "PATHEXT", "HTTP_PROXY", "HTTPS_PROXY", "ALL_PROXY", "NO_PROXY",
		"SSL_CERT_FILE", "SSL_CERT_DIR", "GODEBUG", "HOME", "USERPROFILE",
		"COPILOT_HOME", "CLAUDE_CONFIG_DIR", "CODEX_HOME", "GITHUB_TOKEN", "GH_TOKEN",
	} {
		if upper == exact {
			return true
		}
	}
	for _, prefix := range []string{"GSD_", "LD_", "DYLD_", "GIT_"} {
		if strings.HasPrefix(upper, prefix) {
			return true
		}
	}
	return false
}

func withWorkspaceRegistrationEnv(wsDir string, fn func() int) int {
	type savedEnv struct {
		key     string
		existed bool
		val     string
	}
	var saved []savedEnv
	for _, ed := range []struct{ key, val string }{
		{key: "COPILOT_HOME", val: filepath.Join(wsDir, ".copilot")},
		{key: "CLAUDE_CONFIG_DIR", val: filepath.Join(wsDir, ".claude")},
		{key: "CODEX_HOME", val: filepath.Join(wsDir, ".codex")},
	} {
		cur, ok := os.LookupEnv(ed.key)
		saved = append(saved, savedEnv{key: ed.key, existed: ok, val: cur})
		_ = os.Setenv(ed.key, ed.val)
	}
	defer func() {
		for _, s := range saved {
			if s.existed {
				_ = os.Setenv(s.key, s.val)
			} else {
				_ = os.Unsetenv(s.key)
			}
		}
	}()
	return fn()
}

// ResolveInstallHomeE resolves the active gsd_home (zip file or directory) and propagates
// runtime compatibility or recovery errors instead of silently falling back to another directory.
func ResolveInstallHomeE(explicitHome, workspace string) (string, error) {
	home, _, err := resolveInstallHomeSource(explicitHome, workspace)
	return home, err
}

func resolveInstallHomeSource(explicitHome, workspace string) (string, SourceKind, error) {
	resolveExplicit := func(candidate string) (string, error) {
		candidate = strings.TrimSpace(candidate)
		if candidate == "" {
			return "", errors.New("empty explicit gsd home")
		}
		if bundle.IsZipPath(candidate) {
			return bundle.ValidateDirectArchiveForVersion(candidate, version.Version)
		}
		abs, err := filepath.Abs(candidate)
		if err != nil {
			return "", err
		}
		info, err := os.Lstat(abs)
		if err != nil {
			return "", err
		}
		if backlogroot.IsSymlinkOrReparsePoint(abs) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: explicit gsd home %s is not a safe directory", ops.ErrPathEscape, abs)
		}
		sourceBundle, sourceErr := bundle.Open(abs)
		if sourceErr == nil {
			if !sourceBundle.IsZip() {
				completeErr := bundle.ValidateCompleteness(sourceBundle)
				_ = sourceBundle.Close()
				if completeErr == nil {
					return abs, nil
				}
			} else {
				_ = sourceBundle.Close()
			}
		}
		if archive, resolveErr := bundle.ResolveWorkspaceArchiveForVersion(abs, version.Version); resolveErr != nil {
			return "", resolveErr
		} else if archive != "" {
			return archive, nil
		}
		b, err := bundle.Open(abs)
		if err != nil {
			return "", err
		}
		defer func() { _ = b.Close() }()
		if b.IsZip() {
			return b.SourcePath(), nil
		}
		if err := bundle.ValidateCompleteness(b); err != nil {
			return "", err
		}
		return b.SourcePath(), nil
	}
	explicit := strings.TrimSpace(explicitHome)
	if explicit == "" {
		explicit = strings.TrimSpace(os.Getenv("GSD_HOME"))
	}
	if explicit != "" {
		home, err := resolveExplicit(explicit)
		switch {
		case err != nil:
			return "", sourceMissing, err
		case bundle.IsZipPath(home):
			return home, sourceExplicitArchive, nil
		default:
			return home, sourceExplicitUnpacked, nil
		}
	}
	if strings.TrimSpace(workspace) != "" {
		if z, zErr := bundle.ResolveWorkspaceArchiveForVersion(workspace, version.Version); zErr != nil {
			return "", sourceMissing, zErr
		} else if z != "" {
			return z, sourceWorkspaceArchive, nil
		}
	}
	exe, err := os.Executable()
	if err == nil {
		exeDir := filepath.Dir(exe)
		for _, candidateDir := range []string{exeDir, filepath.Join(exeDir, "data")} {
			archive, resolveErr := bundle.ResolveArchiveForVersion(candidateDir, version.Version)
			if resolveErr != nil {
				return "", sourceMissing, resolveErr
			}
			if archive != "" {
				return archive, sourceExecutableArchive, nil
			}
		}
	}
	return "", sourceMissing, nil
}

// ResolveInstallHome resolves the active gsd_home (zip file or directory).
func ResolveInstallHome(explicitHome, workspace string) string {
	h, err := ResolveInstallHomeE(explicitHome, workspace)
	if err != nil {
		return ""
	}
	return h
}

type registryEntry struct {
	ID                  string               `yaml:"id" json:"id"`
	Title               string               `yaml:"title" json:"title"`
	Purpose             string               `yaml:"purpose" json:"purpose"`
	PrimitiveImpact     []int                `yaml:"primitive_impact" json:"primitive_impact"`
	EligibilitySignals  []string             `yaml:"eligibility_signals" json:"eligibility_signals"`
	OverlayInstruction  string               `yaml:"overlay_instruction" json:"overlay_instruction"`
	MCPRequirements     []string             `yaml:"mcp_requirements" json:"mcp_requirements"`
	DefaultInPreset     []string             `yaml:"default_in_preset" json:"default_in_preset"`
	RetrievalEnforced   bool                 `yaml:"retrieval_enforced,omitempty" json:"retrieval_enforced,omitempty"`
	RuntimeDistribution *RuntimeDistribution `yaml:"runtime_distribution,omitempty" json:"runtime_distribution,omitempty"`
}

type registryDoc struct {
	Packs []registryEntry `yaml:"packs"`
}

func loadPackRegistry(homePath string) ([]registryEntry, error) {
	if homePath == "" {
		return compiledPackRegistry(), nil
	}
	b, err := bundle.Open(homePath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = b.Close() }()
	raw, err := b.ReadFile(packRegistryRelPath)
	if err != nil {
		return nil, err
	}
	var doc registryDoc
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, err
	}
	return doc.Packs, nil
}

func isFoldedCorePack(packID string) bool {
	return verifyworkspace.IsFoldedCorePack(packID)
}

// RegistryPacks returns all pack IDs defined in capability-pack-registry.yaml inside homePath.
func RegistryPacks(homePath string) []string {
	entries, err := loadPackRegistry(homePath)
	if err != nil {
		return nil
	}
	out := make([]string, 0, len(entries))
	for _, e := range entries {
		if e.ID != "" {
			out = append(out, e.ID)
		}
	}
	return out
}

// PresetDefaultPacks returns the pack IDs whose default_in_preset includes preset.
func PresetDefaultPacks(homePath, preset string) []string {
	entries, err := loadPackRegistry(homePath)
	if err != nil {
		return nil
	}
	var out []string
	for _, e := range entries {
		for _, p := range e.DefaultInPreset {
			if p == preset {
				out = append(out, e.ID)
				break
			}
		}
	}
	return out
}

func isRetiredPack(packID string) bool {
	return packID == "agent-intercom"
}

func inspectPack(workspace, packName string) PackDetection {
	return detectPackMode(workspace, packName, false)
}

func skippedBacklogitDetection() PackDetection {
	return PackDetection{Pack: "backlogit", Status: "skipped", RecommendedAction: "skip-pack-binaries", Selected: "n/a"}
}

func detectPack(workspace, packName string) PackDetection {
	return detectPackMode(workspace, packName, true)
}

func detectPackMode(workspace, packName string, execute bool) PackDetection {
	if packName == "testdrive" {
		return detectContainedTestdriveMode(workspace, execute)
	}
	registryName := packName
	if packName == "engram" {
		registryName = "agent-engram"
	}
	if registryName == "backlogit" {
		execute = false // Backlogit runs only after provisioning authenticates its bytes.
	}
	if entries, err := loadPackRegistry(""); err == nil {
		for _, entry := range entries {
			if entry.ID != registryName || entry.RuntimeDistribution == nil {
				continue
			}
			local, found, localErr := inspectContainedPackBinary(workspace, entry.RuntimeDistribution)
			if execute {
				local, found, localErr = findContainedPackBinary(workspace, entry.RuntimeDistribution)
			}
			if localErr != nil {
				return PackDetection{
					Pack: packName, Status: "undetectable",
					RecommendedAction: localErr.Error(), Selected: "n/a",
				}
			} else if found {
				if !execute {
					return PackDetection{
						Pack: packName, Status: "present",
						RecommendedAction: "verify-on-execution", Selected: "n/a",
					}
				}
				if err := ValidateExecutableHeader(local, runtime.GOOS); err != nil {
					return PackDetection{
						Pack: packName, Status: "undetectable",
						RecommendedAction: err.Error(), Selected: "n/a",
					}
				}
				version, versionErr := probePackBinaryVersion(context.Background(), workspace, local)
				if versionErr != nil {
					return PackDetection{
						Pack: packName, Status: "undetectable",
						RecommendedAction: "unsupported-undetectable", Selected: "n/a",
					}
				}
				action := "retain-present"
				if bundle.CompareSemver(version, entry.RuntimeDistribution.MinSupportedVersion) < 0 {
					action = "upgrade-required"
				}
				return PackDetection{
					Pack: packName, Status: "present", Version: version,
					RecommendedAction: action, Selected: "n/a",
				}
			}
		}
	}
	return PackDetection{
		Pack: packName, Status: "absent",
		RecommendedAction: "needs-install (deferred)", Selected: "n/a",
	}
}

func detectContainedTestdrive(workspace string) PackDetection {
	return detectContainedTestdriveMode(workspace, true)
}

func detectContainedTestdriveMode(workspace string, execute bool) PackDetection {
	absent := func(reason string) PackDetection {
		return PackDetection{Pack: "testdrive", Status: "absent", RecommendedAction: reason, Selected: "n/a"}
	}
	executable, found, err := inspectContainedPackBinary(workspace, &RuntimeDistribution{BinaryName: "testdrive"})
	if err != nil {
		return PackDetection{
			Pack: "testdrive", Status: "undetectable",
			RecommendedAction: err.Error(), Selected: "n/a",
		}
	}
	if !found {
		return absent("needs-install (deferred)")
	}
	if !execute {
		return PackDetection{
			Pack: "testdrive", Status: "present",
			RecommendedAction: "verify-on-execution", Selected: "n/a",
		}
	}
	if err := ValidateExecutableHeader(executable, runtime.GOOS); err != nil {
		return PackDetection{
			Pack: "testdrive", Status: "undetectable",
			RecommendedAction: err.Error(), Selected: "n/a",
		}
	}
	version, err := probePackBinaryVersion(context.Background(), workspace, executable)
	if err != nil {
		return PackDetection{Pack: "testdrive", Status: "undetectable", RecommendedAction: "unsupported-undetectable", Selected: "n/a"}
	}
	return PackDetection{Pack: "testdrive", Status: "present", Version: version, RecommendedAction: "retain-present", Selected: "n/a"}
}

func ChildGitEnv() []string {
	allow := map[string]bool{
		"PATH": true, "PATHEXT": true, "SYSTEMROOT": true, "WINDIR": true,
		"COMSPEC": true, "TEMP": true, "TMP": true, "HOME": true,
		"USERPROFILE": true, "LANG": true, "LC_ALL": true, "OS": true,
	}
	return allowlistedEnvironment(allow)
}
func validatePreset(preset string) bool {
	switch preset {
	case "starter", "standard", "full":
		return true
	default:
		return false
	}
}

func validateRegister(reg string) bool {
	switch reg {
	case "workspace", "vscode", "copilot-cli", "claude", "codex", "none":
		return true
	default:
		return false
	}
}

func isGSDSourceWorkspace(workspace string) bool {
	for _, rel := range []string{
		"templates/harness-config.yaml.tmpl",
		"schemas/harness-config.schema.json",
		"internal/deploy/deploy.go",
	} {
		info, err := os.Lstat(filepath.Join(workspace, filepath.FromSlash(rel)))
		if err != nil || !info.Mode().IsRegular() || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || backlogroot.IsSymlinkOrReparsePoint(filepath.Join(workspace, filepath.FromSlash(rel))) {
			return false
		}
	}
	return true
}

func provisionInstallRuntime(ctx context.Context, runtimeDir string, source *BootstrapSourceProvenance, kind SourceKind, policy AcquisitionPolicy, opts InstallOptions) error {
	if source == nil {
		return errors.New("runtime activation requires frozen bootstrap source provenance")
	}
	ver := bundle.NormalizeSemver(version.Version)
	if !bundle.IsValidSemver(ver) {
		return fmt.Errorf("%w: invalid running GSD version %q", bundle.ErrBundleVersionMismatch, ver)
	}
	release, err := AcquireRuntimeActivationLock(runtimeDir)
	if err != nil {
		return err
	}
	defer release()
	if err := recoverInterruptedActivationWithPreserve(runtimeDir, filepath.Dir(source.Path)); err != nil {
		return err
	}
	stagingRoot, err := ensureSafeStagingRoot(runtimeDir)
	if err != nil {
		return err
	}
	stageDir, err := os.MkdirTemp(stagingRoot, "install-")
	if err != nil {
		return err
	}
	defer func() { _ = os.RemoveAll(stageDir) }()
	staged := StagedArtifacts{
		OpID:          filepath.Base(stageDir),
		TargetVersion: ver,
		StagedZipPath: filepath.Join(stageDir, bundle.VersionedBundleFilename(ver)),
		StagedExePath: filepath.Join(stageDir, platformExecutableName()),
		Force:         opts.Force,
	}
	if kind == sourceExplicitUnpacked {
		built, err := bundle.BuildZip(source.Path, staged.StagedZipPath)
		if err != nil {
			return err
		}
		staged.TargetBundleSHA256 = built.SHA256
		self, err := os.Executable()
		if err != nil {
			return err
		}
		staged.TargetExeSHA256, err = stageRuntimeExecutable(self, staged.StagedExePath)
		if err != nil {
			return err
		}
	} else if err := provisionWorkspaceRuntimeFromZip(ctx, source, kind, &staged, opts.ReleaseURL, policy.AllowNetwork); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	staged.PriorManifest, _ = ReadRuntimeManifest(runtimeDir) // Activation revalidates the authoritative prior manifest under lock.
	_, _, err = activateStagedRuntimeLocked(runtimeDir, staged, nil)
	return err
}

// runInstallExecution applies the frozen six-phase install plan natively in Go without shell scripts.
// It copies the plan's source provenance before any execution callbacks run.
func runInstallExecution(ctx context.Context, opts InstallOptions, stdout, stderr io.Writer, observer InstallObserver) (report *InstallReport, exitCode int) {
	if ctx == nil {
		ctx = context.Background()
	}
	actions := bootstrapActionExecutor{ctx: ctx, plan: opts.planned, observer: observer}
	var resolvedHome string
	var sourceKind SourceKind
	var source *BootstrapSourceProvenance
	if opts.planned != nil {
		resolvedHome = opts.planned.GSDHome
		sourceKind = opts.planned.SourceKind
		if opts.planned.GSDHomeProvenance != nil {
			// Keep the verified source stable across execution callbacks.
			frozen := *opts.planned.GSDHomeProvenance
			source = &frozen
		}
	}
	if opts.Preset == "" {
		opts.Preset = "full"
	}
	if opts.Register == "" {
		opts.Register = "copilot-cli"
	}
	if opts.Workspace == "" {
		opts.Workspace = "."
	}
	if err := ctx.Err(); err != nil {
		workspace, _ := filepath.Abs(opts.Workspace)
		return &InstallReport{
			Workspace: workspace, Preset: opts.Preset, Register: opts.Register,
			SelectedPacks: []string{}, PackChecklist: []PackDetection{},
			Status: "failed", ExitCode: ExitPreflight, Phase: "preflight", Error: err.Error(),
		}, ExitPreflight
	}
	wsAbs, err := filepath.Abs(opts.Workspace)
	if err != nil {
		wsAbs = opts.Workspace
	}
	failurePhase, failureMessage := "preflight", ""
	defer func() {
		if exitCode != ExitOK && report == nil {
			report = &InstallReport{
				Workspace:     wsAbs,
				Preset:        opts.Preset,
				Register:      opts.Register,
				SelectedPacks: []string{},
				PackChecklist: []PackDetection{},
				Status:        "failed",
				ExitCode:      exitCode,
				Phase:         failurePhase,
				Error:         failureMessage,
			}
		}
	}()

	if !validatePreset(opts.Preset) {
		failureMessage = fmt.Sprintf("invalid --preset: %s", opts.Preset)
		_, _ = fmt.Fprintf(stderr, "  [FAIL] invalid --preset: %s (expected starter|standard|full)\n", opts.Preset)
		return nil, ExitPreflight
	}
	if !validateRegister(opts.Register) {
		failureMessage = fmt.Sprintf("invalid --register: %s", opts.Register)
		_, _ = fmt.Fprintf(stderr, "  [FAIL] invalid --register: %s (expected workspace|vscode|copilot-cli|claude|codex|none)\n", opts.Register)
		return nil, ExitPreflight
	}

	if !opts.DryRun {
		if err := LoadEnvLocalContext(ctx, wsAbs); err != nil {
			failureMessage = err.Error()
			_, _ = fmt.Fprintf(stderr, "  [FAIL] failed to load .env.local: %v\n", err)
			return nil, ExitPreflight
		}
	}
	policy, err := installAcquisitionPolicy(opts)
	if err != nil {
		failureMessage = err.Error()
		_, _ = fmt.Fprintf(stderr, "  [FAIL] failed to resolve acquisition policy: %v\n", err)
		return nil, ExitPreflight
	}

	logf := func(format string, a ...any) {
		if !opts.EmitJSON {
			_, _ = fmt.Fprintf(stdout, format, a...)
		}
	}
	warnf := func(format string, a ...any) {
		_, _ = fmt.Fprintf(stderr, "  [WARN] "+format+"\n", a...)
	}
	failf := func(format string, a ...any) {
		failureMessage = fmt.Sprintf(format, a...)
		_, _ = fmt.Fprintf(stderr, "  [FAIL] "+format+"\n", a...)
	}

	logf("gsd install -- workspace: %s\n", wsAbs)
	if opts.DryRun {
		logf("DRY RUN -- no mutations will be performed.\n")
	}

	// Phase 1: preflight
	logf("== preflight ==\n")
	var hardMissing []string
	if _, err := exec.LookPath("git"); err == nil {
		logf("  [OK]   git present\n")
	} else {
		failf("git missing (required)")
		hardMissing = append(hardMissing, "git")
	}
	if _, err := exec.LookPath("gh"); err == nil {
		logf("  [OK]   gh present\n")
	} else {
		warnf("gh not found (optional; needed for PR automation)")
	}

	var cliTool string
	switch opts.Register {
	case "copilot-cli":
		cliTool = "copilot"
	case "claude":
		cliTool = "claude"
	case "codex":
		cliTool = "codex"
	}
	if cliTool != "" {
		if _, err := exec.LookPath(cliTool); err == nil {
			logf("  [OK]   %s present\n", cliTool)
		} else {
			warnf("%s not found (needed to register the %s environment)", cliTool, opts.Register)
		}
	}

	var detections []PackDetection
	if opts.planned != nil {
		detections = append([]PackDetection(nil), opts.planned.PackChecklist...)
	} else {
		for _, mcp := range []string{"backlogit", "engram", "kbdb", "testdrive"} {
			if err := ctx.Err(); err != nil {
				failureMessage = err.Error()
				return nil, ExitPreflight
			}
			if mcp == "backlogit" && opts.SkipPackBinaries {
				detections = append(detections, skippedBacklogitDetection())
				continue
			}
			d := detectPack(wsAbs, mcp)
			if opts.DryRun {
				d = inspectPack(wsAbs, mcp)
			}
			detections = append(detections, d)
		}
	}
	for _, detection := range detections {
		switch detection.Status {
		case "present":
			logf("  [OK]   %s MCP prereq present (version: %s)\n", detection.Pack, detection.Version)
		case "undetectable":
			warnf("%s present but version undetectable (optional pack MCP prereq)", detection.Pack)
		case "skipped":
			logf("  [..]   %s left unmanaged (--skip-pack-binaries)\n", detection.Pack)
		default:
			logf("  [..]   %s not found (optional pack MCP prereq)\n", detection.Pack)
		}
	}
	if len(hardMissing) > 0 {
		failf("Missing hard prerequisites: %s", strings.Join(hardMissing, ", "))
		return nil, ExitPreflight
	}
	logf("  [OK]   preflight passed\n")
	failurePhase = "bootstrap"
	ignoreErr := actions.run("write-runtime-ignore", func(actionCtx context.Context) error {
		if opts.DryRun {
			return nil
		}
		_, err := ensureWorkspaceRuntimeIgnoreRulesForPlan(actionCtx, wsAbs, "", opts.planned)
		return err
	})
	if ignoreErr != nil {
		if errors.Is(ignoreErr, context.Canceled) || errors.Is(ignoreErr, context.DeadlineExceeded) {
			failureMessage = ignoreErr.Error()
			return nil, ExitPreflight
		}
		failf("failed to pre-write runtime ignore rules in %s: %v", wsAbs, ignoreErr)
		return nil, ExitBootstrap
	}

	// Phase 1b: checklist
	logf("== checklist (pre-merge-install; report only) ==\n")
	logf("\n  Pre-merge-install checklist (REPORT ONLY -- no install/upgrade is executed):\n")
	logf("  %-16s %-14s %-36s %-24s %-10s\n", "PACK", "DETECTED", "VERSION", "RECOMMENDED-ACTION", "SELECTED")
	var reader *bufio.Reader
	if opts.Interactive && opts.Stdin != nil && opts.planned == nil {
		reader = bufio.NewReader(opts.Stdin)
	}
	for i := range detections {
		d := &detections[i]
		ver := d.Version
		if ver == "" {
			ver = "-"
		}
		if reader != nil {
			defAns := "n"
			if d.Status == "present" {
				defAns = "y"
			}
			logf("  Include %s in install plan? [%s] ", d.Pack, defAns)
			line, _ := reader.ReadString('\n')
			ans := strings.ToLower(strings.TrimSpace(line))
			if ans == "" {
				ans = defAns
			}
			if ans == "y" || ans == "yes" {
				d.Selected = "included"
			} else {
				d.Selected = "excluded"
			}
		}
		logf("  %-16s %-14s %-36s %-24s %-10s\n", d.Pack, d.Status, ver, d.RecommendedAction, d.Selected)
	}
	logf("\n")

	// Phase 2: bootstrap
	logf("== bootstrap ==\n")
	gsdDir := filepath.Join(wsAbs, ".gsd")
	runtimeDir := filepath.Join(wsAbs, ".bin")
	if isGSDSourceWorkspace(wsAbs) {
		runtimeDir = gsdDir
	}
	failurePhase = "bootstrap"
	if opts.planned == nil {
		var resolveErr error
		resolvedHome, sourceKind, resolveErr = resolveInstallHomeSource(opts.HomePath, wsAbs)
		if resolveErr != nil {
			failf("failed to resolve gsd_home: %v", resolveErr)
			return nil, ExitBootstrap
		}
		source, resolveErr = captureBootstrapSourceProvenance(resolvedHome)
		if resolveErr != nil {
			failf("failed to inspect gsd_home: %v", resolveErr)
			return nil, ExitBootstrap
		}
	}
	runtimeAction := "activate-runtime"
	if opts.planned != nil && resolvedHome == "" {
		runtimeAction = "bootstrap-runtime"
	}
	runtimeErr := actions.run(runtimeAction, func(actionCtx context.Context) error {
		if resolvedHome == "" {
			if opts.DryRun {
				resolvedHome = filepath.Join(runtimeDir, bundle.VersionedBundleFilename(version.Version))
				logf("  [..]   [dry-run] would download and activate gsd v%s in %s\n", version.Version, runtimeDir)
				return nil
			}
			if !policy.AllowNetwork {
				return errors.New("offline install cannot acquire missing gsd runtime")
			}
			updateOut := stdout
			if opts.EmitJSON {
				// Reserve stdout for the final install JSON report.
				updateOut = io.Discard
			}
			uRep, uCode := RunUpdateContext(actionCtx, UpdateOptions{
				Workspace:  wsAbs,
				TargetDir:  runtimeDir,
				Version:    version.Version,
				ReleaseURL: opts.ReleaseURL,
				Offline:    opts.Offline,
				Force:      opts.Force,
				Register:   "none",
			}, updateOut, stderr)
			if uCode != 0 || uRep == nil || uRep.Status != "ok" {
				return fmt.Errorf("single-binary bootstrap failed to populate %s", runtimeDir)
			}
			resolvedHome = uRep.BundlePath
			logf("  [OK]   bootstrapped gsd runtime to %s\n", runtimeDir)
			return nil
		}
		if opts.DryRun {
			logf("  [..]   [dry-run] would activate gsd_home %s in %s\n", resolvedHome, runtimeDir)
			return nil
		}
		if err := actionCtx.Err(); err != nil {
			return err
		}
		if err := provisionInstallRuntime(actionCtx, runtimeDir, source, sourceKind, policy, opts); err != nil {
			return fmt.Errorf("provision workspace runtime in %s: %w", runtimeDir, err)
		}
		if err := actionCtx.Err(); err != nil {
			return err
		}
		logf("  [OK]   activated gsd_home %s in %s\n", resolvedHome, runtimeDir)
		return nil
	})
	if runtimeErr != nil {
		if errors.Is(runtimeErr, context.Canceled) || errors.Is(runtimeErr, context.DeadlineExceeded) {
			failureMessage = runtimeErr.Error()
			return nil, ExitPreflight
		}
		failf("%v", runtimeErr)
		return nil, ExitBootstrap
	}

	// Phase 3: register
	failurePhase = "register"
	logf("== register ==\n")
	registerAction := "register:" + opts.Register
	registerErr := actions.run(registerAction, func(actionCtx context.Context) error {
		if err := actionCtx.Err(); err != nil {
			return err
		}
		if opts.Register == "none" {
			logf("  [..]   register skipped (--register none)\n")
			return nil
		}
		if opts.DryRun {
			logf("  [..]   [dry-run] would register %s environment from %s\n", opts.Register, resolvedHome)
			return nil
		}
		if opts.RegisterFn != nil {
			regOut := stdout
			if opts.EmitJSON {
				regOut = io.Discard
			}
			rc := withWorkspaceRegistrationEnv(wsAbs, func() int {
				return opts.RegisterFn(opts.Register, resolvedHome, regOut, stderr)
			})
			if rc != 0 {
				return fmt.Errorf("register failed for %s", opts.Register)
			}
			if err := actionCtx.Err(); err != nil {
				return err
			}
			logf("  [OK]   registered %s environment\n", opts.Register)
		}
		return nil
	})
	if registerErr != nil {
		if errors.Is(registerErr, context.Canceled) || errors.Is(registerErr, context.DeadlineExceeded) {
			failureMessage = registerErr.Error()
			return nil, ExitPreflight
		}
		failf("%v", registerErr)
		return nil, ExitRegister
	}

	// Phase 4: scaffold
	logf("== scaffold ==\n")
	failurePhase = "scaffold"
	var selectedPacks []string
	packsTrimmed := strings.TrimSpace(opts.Packs)
	plannedSelection := opts.planned != nil
	if plannedSelection {
		selectedPacks = append([]string(nil), opts.planned.SelectedPacks...)
	}
	switch {
	case plannedSelection:
		for _, raw := range strings.Split(packsTrimmed, ",") {
			pack := strings.TrimSpace(raw)
			switch {
			case pack == "graphtor-docs":
				warnf("LEGACY_PACK_ALIAS: graphtor-docs is now kbdb; selecting kbdb")
			case isRetiredPack(pack):
				warnf("RETIRED_PACK: %s ignored", pack)
			case isFoldedCorePack(pack):
				warnf("FOLDED_CORE_PACK: %s is now part of the core harness (ignored as capability pack)", pack)
			}
		}
		logf("  [OK]   executing frozen selection of %d packs\n", len(selectedPacks))
	case packsTrimmed == "":
		selectedPacks = PresetDefaultPacks(resolvedHome, opts.Preset)
		if opts.Preset == "starter" || opts.Preset == "standard" {
			logf("  [..]   %s preset with no explicit packs: no capability packs by default.\n", opts.Preset)
		} else if len(selectedPacks) == 0 {
			warnf("Could not enumerate preset defaults from the registry; writing config with no packs.")
		} else {
			logf("  [OK]   enumerated %d default packs for preset '%s'\n", len(selectedPacks), opts.Preset)
		}
	case packsTrimmed == "all":
		for _, p := range RegistryPacks(resolvedHome) {
			if !isRetiredPack(p) && !isFoldedCorePack(p) {
				selectedPacks = append(selectedPacks, p)
			}
		}
		if len(selectedPacks) == 0 {
			warnf("Could not enumerate packs from the registry; writing config with no packs.")
		} else {
			logf("  [OK]   enumerated %d packs from registry\n", len(selectedPacks))
		}
	default:
		regPacks := RegistryPacks(resolvedHome)
		regSet := make(map[string]bool, len(regPacks))
		for _, rp := range regPacks {
			regSet[rp] = true
		}
		if len(regPacks) == 0 {
			warnf("registry unavailable; cannot validate --packs entries against it.")
		}
		for _, rawP := range strings.Split(packsTrimmed, ",") {
			p := strings.TrimSpace(rawP)
			if p == "" {
				continue
			}
			if isRetiredPack(p) {
				warnf("RETIRED_PACK: %s ignored", p)
				continue
			}
			if isFoldedCorePack(p) {
				warnf("FOLDED_CORE_PACK: %s is now part of the core harness (ignored as capability pack)", p)
				continue
			}
			if p == "graphtor-docs" {
				warnf("LEGACY_PACK_ALIAS: graphtor-docs is now kbdb; selecting kbdb")
				p = "kbdb"
				if slices.Contains(selectedPacks, p) {
					continue
				}
			}
			if len(regSet) > 0 && !regSet[p] {
				failf("Unknown pack '%s' (not in registry).", p)
				return nil, ExitScaffold
			}
			selectedPacks = append(selectedPacks, p)
		}
	}

	var provisionedBinaries []ProvisionedBinaryReport
	failurePhase = "scaffold"
	for _, selectedPack := range selectedPacks {
		selectedPack := selectedPack
		actionErr := actions.run("provision-pack:"+selectedPack, func(actionCtx context.Context) error {
			if opts.DryRun {
				return nil
			}
			packReports, provisionErr := ProvisionSelectedPackBinaries(actionCtx, wsAbs, opts, []string{selectedPack})
			if provisionErr != nil {
				return provisionErr
			}
			provisionedBinaries = append(provisionedBinaries, packReports...)
			return nil
		})
		if actionErr != nil {
			if errors.Is(actionErr, context.Canceled) || errors.Is(actionErr, context.DeadlineExceeded) {
				failureMessage = actionErr.Error()
				return nil, ExitPreflight
			}
			failf("capability-pack binary provisioning failed: %v", actionErr)
			return nil, ExitBootstrap
		}
	}

	configPath := filepath.Join(gsdDir, "config.yaml")

	configBody, err := renderInstallConfig(nil, opts.Preset, selectedPacks)
	if err != nil {
		failf("failed to render %s: %v", configPath, err)
		return nil, ExitScaffold
	}

	configErr := actions.run("scaffold-config", func(actionCtx context.Context) error {
		if err := actionCtx.Err(); err != nil {
			return err
		}
		if opts.DryRun {
			logf("  [..]   [dry-run] would write %s with preset '%s' and %d packs.\n", configPath, opts.Preset, len(selectedPacks))
			return nil
		}
		written, backedUp, err := writeBootstrapConfig(wsAbs, gsdDir, configPath, opts, selectedPacks, configBody)
		if err != nil {
			return err
		}
		if backedUp {
			logf("  [OK]   backed up existing config\n")
		}
		if !written {
			warnf("config.yaml exists; not overwriting without --force (backup written). Re-run with --force to replace.")
		} else {
			logf("  [OK]   wrote %s\n", configPath)
		}
		return nil
	})
	if configErr != nil {
		if errors.Is(configErr, context.Canceled) || errors.Is(configErr, context.DeadlineExceeded) {
			failureMessage = configErr.Error()
			return nil, ExitPreflight
		}
		failf("failed to scaffold %s: %v", configPath, configErr)
		return nil, ExitScaffold
	}

	scaffoldErr := actions.run("scaffold-runtime-surfaces", func(actionCtx context.Context) error {
		if opts.DryRun {
			return nil
		}
		if _, err := os.Stat(filepath.Join(wsAbs, ".env.local")); err == nil {
			logf("  [..]   .env.local present; left untouched (never clobbered).\n")
		}
		return ScaffoldWorkspaceSurfaces(actionCtx, wsAbs, resolvedHome, opts, selectedPacks)
	})
	if scaffoldErr != nil {
		if errors.Is(scaffoldErr, context.Canceled) || errors.Is(scaffoldErr, context.DeadlineExceeded) {
			failureMessage = scaffoldErr.Error()
			return nil, ExitPreflight
		}
		failf("failed to scaffold runnable workspace surfaces: %v", scaffoldErr)
		return nil, ExitScaffold
	}

	// Phase 5: compose (handoff)
	logf("== compose (handoff) ==\n")
	failurePhase = "compose"
	logf("  [..]   Template composition is an AI-agent reasoning task.\n\n")
	logf("  Next step -- run the harness installer agent:\n")
	logf("    /install-harness preset=%s\n\n", opts.Preset)
	logf("  [..]   The auto-mergeinstall agent will discover the workspace profile, compose templates directly from gsd-assets.zip, resolve variables, and run verification.\n")

	// Phase 6: verify
	logf("== verify ==\n")
	failurePhase = "verify"
	manifestPath := filepath.Join(wsAbs, ".gsd", "harness-manifest.yaml")
	verifyErr := actions.run("verify-workspace", func(actionCtx context.Context) error {
		if err := actionCtx.Err(); err != nil {
			return err
		}
		if _, err := os.Stat(manifestPath); err != nil {
			if !errors.Is(err, fs.ErrNotExist) {
				return err
			}
			logf("  [..]   no harness manifest yet (composition not run); skipping deterministic verify.\n")
			return nil
		}
		if opts.DryRun {
			logf("  [..]   [dry-run] would run: gsd verify-workspace --workspace %s\n", wsAbs)
			return nil
		}
		rep, err := verifyworkspace.VerifyWorkspaceMap(wsAbs, resolvedHome, "")
		if err != nil {
			return err
		}
		if err := actionCtx.Err(); err != nil {
			return err
		}
		blockers, _ := rep["blockers"].([]map[string]any)
		strictBlockers, _ := rep["strict_schema_blockers"].([]map[string]any)
		if len(blockers) > 0 || len(strictBlockers) > 0 {
			return fmt.Errorf("verify-workspace reported %d blockers and %d strict schema blockers", len(blockers), len(strictBlockers))
		}
		logf("  [OK]   verify-workspace completed (0 blockers)\n")
		return nil
	})
	if verifyErr != nil {
		if errors.Is(verifyErr, context.Canceled) || errors.Is(verifyErr, context.DeadlineExceeded) {
			failureMessage = verifyErr.Error()
			return nil, ExitPreflight
		}
		failf("verify failed: %v", verifyErr)
		return nil, ExitVerify
	}

	logf("\n  [OK]   gsd install completed. Run '/install-harness preset=%s' to compose the harness.\n", opts.Preset)

	if selectedPacks == nil {
		selectedPacks = []string{}
	}
	report = &InstallReport{
		Workspace:           wsAbs,
		Preset:              opts.Preset,
		Register:            opts.Register,
		GSDHome:             resolvedHome,
		SelectedPacks:       selectedPacks,
		PackChecklist:       detections,
		ProvisionedBinaries: provisionedBinaries,
		PlannedActions: func() []PlannedBootstrapAction {
			if opts.planned == nil {
				return nil
			}
			return append([]PlannedBootstrapAction(nil), opts.planned.Actions...)
		}(),
		ConfigPath: configPath,
		DryRun:     opts.DryRun,
		Status:     "ok",
	}
	return report, ExitOK
}

func platformReleaseAssetName() string {
	switch runtime.GOOS {
	case "windows":
		return "gsd-windows-amd64.exe"
	case "darwin":
		return "gsd-darwin-arm64"
	default:
		return "gsd-linux-amd64"
	}
}

func platformExecutableName() string {
	if runtime.GOOS == "windows" {
		return "gsd.exe"
	}
	return "gsd"
}

func copyFile(src, dst string, mode os.FileMode) error {
	srcAbs, err := filepath.Abs(src)
	if err != nil {
		return err
	}
	dstAbs, err := filepath.Abs(dst)
	if err != nil {
		return err
	}
	if strings.EqualFold(srcAbs, dstAbs) {
		return ErrSameSourceAndDestination
	}
	raw, err := os.ReadFile(srcAbs)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dstAbs), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dstAbs, raw, mode)
}

func downloadFile(ctx context.Context, rawURL, dst string, mode os.FileMode) error {
	raw, err := downloadReleaseBytes(ctx, rawURL)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	return os.WriteFile(dst, raw, mode)
}

func downloadReleaseBytes(ctx context.Context, rawURL string) ([]byte, error) {
	if _, err := validateReleaseEndpointURL(rawURL); err != nil {
		return nil, err
	}
	ctx, cancel := context.WithTimeout(ctx, 60*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, rawURL, nil)
	if err != nil {
		return nil, err
	}
	client := &http.Client{
		Timeout: 60 * time.Second,
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			return validateDownloadRedirectURL(req.URL, via)
		},
	}
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	if resp.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("HTTP %d from %s", resp.StatusCode, rawURL)
	}
	raw, err := io.ReadAll(io.LimitReader(resp.Body, maxDownloadFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > maxDownloadFileBytes {
		return nil, fmt.Errorf("download %s exceeds maximum allowed size (%d bytes)", rawURL, maxDownloadFileBytes)
	}
	return raw, nil
}

func rejectUnsafeTargetAndAncestors(targetAbs, wsAbs string) error {
	for _, guard := range []string{wsAbs, filepath.Dir(targetAbs), targetAbs} {
		if strings.TrimSpace(guard) == "" {
			continue
		}
		if info, lErr := os.Lstat(guard); lErr == nil {
			if backlogroot.IsSymlinkOrReparsePoint(guard) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
				return fmt.Errorf("%w: %s is a symlink, reparse point, or non-directory", ops.ErrPathEscape, guard)
			}
		}
	}
	if strings.TrimSpace(wsAbs) != "" {
		wsReal, err1 := filepath.EvalSymlinks(wsAbs)
		parentReal, err2 := filepath.EvalSymlinks(filepath.Dir(targetAbs))
		if err1 == nil && err2 == nil {
			rel, rErr := filepath.Rel(wsReal, parentReal)
			if rErr != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
				return fmt.Errorf("%w: target directory %s escapes workspace %s", ops.ErrPathEscape, targetAbs, wsAbs)
			}
		}
	}
	return nil
}

// RunUpdate installs or updates the two-file (`gsd` + `gsd-assets-v<ver>.zip`) package in TargetDir.
func RunUpdate(opts UpdateOptions, stdout, stderr io.Writer) (report *UpdateReport, exitCode int) {
	return RunUpdateContext(context.Background(), opts, stdout, stderr)
}

func RunUpdateContext(ctx context.Context, opts UpdateOptions, stdout, stderr io.Writer) (report *UpdateReport, exitCode int) {
	if ctx == nil {
		ctx = context.Background()
	}
	if err := ctx.Err(); err != nil {
		return nil, ExitPreflight
	}
	ws := strings.TrimSpace(opts.Workspace)
	var wsAbs string
	if ws != "" {
		var wErr error
		wsAbs, wErr = filepath.Abs(ws)
		if wErr != nil {
			wsAbs = ws
		}
	}
	targetDir := strings.TrimSpace(opts.TargetDir)
	if targetDir == "" {
		baseWs := wsAbs
		if baseWs == "" {
			baseWs, _ = filepath.Abs(".")
		}
		targetDir = filepath.Join(baseWs, ".bin")
	}
	targetAbs, err := filepath.Abs(targetDir)
	if err != nil {
		targetAbs = targetDir
	}
	if opts.Register == "" {
		if wsAbs != "" {
			opts.Register = "workspace"
		} else {
			opts.Register = "none"
		}
	}
	if !validateRegister(opts.Register) {
		_, _ = fmt.Fprintf(stderr, "Invalid --register: %s\n", opts.Register)
		return &UpdateReport{
			TargetDir:  targetAbs,
			BinaryPath: filepath.Join(targetAbs, platformExecutableName()),
			BundlePath: filepath.Join(targetAbs, bundle.DefaultBundleFilename),
			Register:   opts.Register,
			Status:     "failed",
			ExitCode:   2,
			Phase:      "update",
			Error:      fmt.Sprintf("invalid --register: %s", opts.Register),
		}, 2
	}

	targetExe := filepath.Join(targetAbs, platformExecutableName())
	targetZip := filepath.Join(targetAbs, bundle.DefaultBundleFilename)
	baseURL := strings.TrimSpace(opts.ReleaseURL)
	if baseURL == "" {
		baseURL = releaseDownloadBase
	}

	srcDesc := strings.TrimSpace(opts.SourceDir)
	if srcDesc == "" {
		srcDesc = baseURL
	}
	policy := AcquisitionPolicy{AllowNetwork: !opts.Offline}
	defer func() {
		if exitCode != 0 && report == nil {
			report = &UpdateReport{
				TargetDir:  targetAbs,
				BinaryPath: targetExe,
				BundlePath: targetZip,
				Source:     srcDesc,
				Register:   opts.Register,
				Status:     "failed",
				ExitCode:   exitCode,
				Phase:      "update",
				Error:      "update failed",
			}
		}
	}()

	if opts.DryRun {
		if !opts.EmitJSON {
			_, _ = fmt.Fprintf(stdout, "[dry-run] would update %s and %s in %s\n", targetExe, targetZip, targetAbs)
		}
		return &UpdateReport{
			TargetDir:  targetAbs,
			BinaryPath: targetExe,
			BundlePath: targetZip,
			Source:     srcDesc,
			Register:   opts.Register,
			DryRun:     true,
			Status:     "dry-run",
		}, 0
	}

	if !policy.AllowNetwork && strings.TrimSpace(opts.SourceDir) == "" {
		_, _ = fmt.Fprintf(stderr, "Error: offline update requires a local --source\n")
		return nil, ExitBootstrap
	}
	if wsAbs != "" {
		if _, err := EnsureWorkspaceRuntimeIgnoreRulesContext(ctx, wsAbs, ""); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error writing workspace runtime ignore rules: %v\n", err)
			return nil, 1
		}
	}
	if err := rejectUnsafeTargetAndAncestors(targetAbs, wsAbs); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return nil, 1
	}
	if err := os.MkdirAll(targetAbs, 0o755); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error creating %s: %v\n", targetAbs, err)
		return nil, 1
	}

	// Acquire the exclusive activation lock BEFORE staging so concurrent updates cannot delete or clobber staged files.
	lockRelease, lockErr := AcquireRuntimeActivationLock(targetAbs)
	if lockErr != nil {
		_, _ = fmt.Fprintf(stderr, "Error acquiring activation lock on %s: %v\n", targetAbs, lockErr)
		return nil, 1
	}
	defer lockRelease()

	// Recover any prior interrupted activation immediately under the lock before staging or network acquisition.
	if recErr := RecoverInterruptedActivation(targetAbs); recErr != nil {
		_, _ = fmt.Fprintf(stderr, "Error recovering interrupted activation in %s: %v\n", targetAbs, recErr)
		return nil, 1
	}
	SweepStaleExecutableBackups(targetAbs)

	stagingRoot, stageRootErr := ensureSafeStagingRoot(targetAbs)
	if stageRootErr != nil {
		_, _ = fmt.Fprintf(stderr, "Error validating staging root in %s: %v\n", targetAbs, stageRootErr)
		return nil, 1
	}
	stageDir := filepath.Join(stagingRoot, fmt.Sprintf("update-%d", time.Now().UnixNano()))
	if err := os.MkdirAll(stageDir, 0o755); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error creating staging dir %s: %v\n", stageDir, err)
		return nil, 1
	}
	defer func() { _ = os.RemoveAll(stageDir) }()

	var (
		resolvedVer string
		stagedZip   string
		stagedExe   string
		wantZipSHA  string
		wantExeSHA  string
	)

	if strings.TrimSpace(opts.Version) != "" && !bundle.IsValidSemver(opts.Version) {
		_, _ = fmt.Fprintf(stderr, "Error: invalid --version %q\n", opts.Version)
		return nil, 2
	}
	requestedVer := bundle.NormalizeSemver(opts.Version)

	if strings.TrimSpace(opts.SourceDir) != "" {
		srcAbs, err := filepath.Abs(opts.SourceDir)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error resolving --source %s: %v\n", opts.SourceDir, err)
			return nil, 1
		}
		var srcZipPath, srcDirPath string
		if bundle.IsZipPath(srcAbs) {
			srcZipPath = srcAbs
			srcDirPath = filepath.Dir(srcAbs)
			if parsedVer, ok := bundle.ParseVersionedBundleFilename(srcZipPath); ok && requestedVer != "" && parsedVer != requestedVer {
				_, _ = fmt.Fprintf(stderr, "Error: %v (requested=%s archive=%s)\n", bundle.ErrBundleVersionMismatch, requestedVer, parsedVer)
				return nil, 1
			}
		} else {
			info, sErr := os.Stat(srcAbs)
			if sErr != nil || !info.IsDir() {
				_, _ = fmt.Fprintf(stderr, "Error: --source %s is not a pre-built zip or directory: %v\n", srcAbs, ErrPrebuiltBundleRequired)
				return nil, 1
			}
			srcDirPath = srcAbs
			if requestedVer != "" {
				cand := filepath.Join(srcDirPath, bundle.VersionedBundleFilename(requestedVer))
				if bundle.IsZipPath(cand) {
					srcZipPath = cand
				} else if verList, _ := bundle.ListVersionedArchivesInDir(srcDirPath); len(verList) > 0 {
					_, _ = fmt.Fprintf(stderr, "Error: %v (requested=%s in %s)\n", bundle.ErrBundleVersionMismatch, requestedVer, srcDirPath)
					return nil, 1
				} else if bundle.IsZipPath(filepath.Join(srcDirPath, bundle.DefaultBundleFilename)) {
					srcZipPath = filepath.Join(srcDirPath, bundle.DefaultBundleFilename)
				}
			} else {
				if verList, _ := bundle.ListVersionedArchivesInDir(srcDirPath); len(verList) > 0 {
					srcZipPath = filepath.Join(srcDirPath, verList[len(verList)-1])
				} else if bundle.IsZipPath(filepath.Join(srcDirPath, bundle.DefaultBundleFilename)) {
					srcZipPath = filepath.Join(srcDirPath, bundle.DefaultBundleFilename)
				}
			}
			if srcZipPath == "" {
				_, _ = fmt.Fprintf(stderr, "Error: %v (source=%s)\n", ErrPrebuiltBundleRequired, srcAbs)
				return nil, 1
			}
		}

		if v, ok := bundle.ParseVersionedBundleFilename(srcZipPath); ok {
			resolvedVer = v
		} else if requestedVer != "" {
			resolvedVer = requestedVer
		} else if srcRM, rErr := ReadRuntimeManifest(srcDirPath); rErr == nil && srcRM != nil && bundle.IsValidSemver(srcRM.ActiveVersion) {
			resolvedVer = bundle.NormalizeSemver(srcRM.ActiveVersion)
		} else {
			_, _ = fmt.Fprintf(stderr, "Error: %v (unversioned archive %s requires --version or runtime-manifest.json)\n", ErrPrebuiltBundleRequired, srcZipPath)
			return nil, 1
		}
		if requestedVer != "" && resolvedVer != requestedVer {
			_, _ = fmt.Fprintf(stderr, "Error: %v (requested=%s resolved=%s)\n", bundle.ErrBundleVersionMismatch, requestedVer, resolvedVer)
			return nil, 1
		}

		var srcExePath string
		for _, candName := range []string{platformReleaseAssetName(), platformExecutableName()} {
			cand := filepath.Join(srcDirPath, candName)
			if info, sErr := os.Stat(cand); sErr == nil && info.Mode().IsRegular() {
				srcExePath = cand
				break
			}
		}
		if srcExePath == "" {
			_, _ = fmt.Fprintf(stderr, "Error: %v (missing pre-built executable in %s)\n", ErrPrebuiltBundleRequired, srcDirPath)
			return nil, 1
		}

		// Mandatory checksum enforcement for offline local source.
		if strings.TrimSpace(opts.SHA256) != "" && strings.TrimSpace(opts.BinarySHA256) != "" {
			if !isValidSHA256Hex(opts.SHA256) || !isValidSHA256Hex(opts.BinarySHA256) {
				_, _ = fmt.Fprintf(stderr, "Error: %v (invalid hex in --sha256 or --binary-sha256)\n", ErrChecksumMismatch)
				return nil, 1
			}
			wantZipSHA = strings.ToLower(strings.TrimSpace(opts.SHA256))
			wantExeSHA = strings.ToLower(strings.TrimSpace(opts.BinarySHA256))
		} else if sumsRaw, rErr := os.ReadFile(filepath.Join(srcDirPath, "SHA256SUMS")); rErr == nil {
			sums := ParseSHA256Sums(sumsRaw)
			wantZipSHA = sums[filepath.Base(srcZipPath)]
			if wantZipSHA == "" {
				wantZipSHA = sums[bundle.VersionedBundleFilename(resolvedVer)]
			}
			wantExeSHA = sums[filepath.Base(srcExePath)]
			if wantExeSHA == "" {
				wantExeSHA = sums[platformReleaseAssetName()]
			}
			if wantZipSHA == "" || wantExeSHA == "" {
				_, _ = fmt.Fprintf(stderr, "Error: %v in %s/SHA256SUMS\n", ErrChecksumManifestMissing, srcDirPath)
				return nil, 1
			}
		} else if srcRM, mErr := ReadRuntimeManifest(srcDirPath); mErr == nil && srcRM != nil && bundle.NormalizeSemver(srcRM.ActiveVersion) == resolvedVer {
			wantZipSHA = strings.ToLower(srcRM.BundleSHA256)
			wantExeSHA = strings.ToLower(srcRM.ExecutableSHA256)
		} else {
			_, _ = fmt.Fprintf(stderr, "Error: %v\n", ErrChecksumRequired)
			return nil, 1
		}

		stagedZip = filepath.Join(stageDir, bundle.VersionedBundleFilename(resolvedVer))
		stagedExe = filepath.Join(stageDir, platformExecutableName())
		if err := copyFile(srcZipPath, stagedZip, 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error staging bundle %s: %v\n", srcZipPath, err)
			return nil, 1
		}
		if err := copyFile(srcExePath, stagedExe, 0o755); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error staging binary %s: %v\n", srcExePath, err)
			return nil, 1
		}
		srcDesc = srcZipPath
	} else {
		downloadCtx, cancel := context.WithTimeout(ctx, 60*time.Second)
		defer cancel()
		var tag, assetBaseURL string
		if strings.TrimSpace(opts.Version) != "" {
			if _, vErr := validateReleaseEndpointURL(baseURL); vErr != nil {
				_, _ = fmt.Fprintf(stderr, "Error: invalid release URL %q: %v\n", baseURL, vErr)
				return nil, 2
			}
			normVer := bundle.NormalizeSemver(opts.Version)
			if !bundle.IsValidSemver(normVer) {
				_, _ = fmt.Fprintf(stderr, "Error: invalid --version %q\n", opts.Version)
				return nil, 2
			}
			resolvedVer = normVer
			tag = "v" + resolvedVer
			assetBaseURL = buildImmutableTagAssetBaseURL(baseURL, tag)
		} else {
			var rErr error
			tag, assetBaseURL, rErr = ResolveReleaseTag(downloadCtx, baseURL)
			if rErr != nil {
				_, _ = fmt.Fprintf(stderr, "Error resolving release tag from %s: %v\n", baseURL, rErr)
				return nil, 1
			}
			resolvedVer = bundle.NormalizeSemver(tag)
		}

		sumsURL := assetBaseURL + "/SHA256SUMS"
		stagedSums := filepath.Join(stageDir, "SHA256SUMS")
		if err := downloadFile(downloadCtx, sumsURL, stagedSums, 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error downloading %s: %v (%v)\n", sumsURL, ErrChecksumManifestMissing, err)
			return nil, 1
		}
		sumsRaw, err := os.ReadFile(stagedSums)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error reading staged SHA256SUMS: %v\n", err)
			return nil, 1
		}
		sums := ParseSHA256Sums(sumsRaw)
		verZipName := bundle.VersionedBundleFilename(resolvedVer)
		binAssetName := platformReleaseAssetName()
		wantZipSHA = sums[verZipName]
		wantExeSHA = sums[binAssetName]
		if wantZipSHA == "" || wantExeSHA == "" {
			_, _ = fmt.Fprintf(stderr, "Error: %v (missing %s or %s in %s)\n", ErrChecksumManifestMissing, verZipName, binAssetName, sumsURL)
			return nil, 1
		}
		if strings.TrimSpace(opts.SHA256) != "" {
			wantZipSHA = strings.ToLower(strings.TrimSpace(opts.SHA256))
		}
		if strings.TrimSpace(opts.BinarySHA256) != "" {
			wantExeSHA = strings.ToLower(strings.TrimSpace(opts.BinarySHA256))
		}

		stagedZip = filepath.Join(stageDir, verZipName)
		stagedExe = filepath.Join(stageDir, platformExecutableName())
		zipURL := assetBaseURL + "/" + verZipName
		binURL := assetBaseURL + "/" + binAssetName
		if err := downloadFile(downloadCtx, zipURL, stagedZip, 0o644); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error downloading %s: %v\n", zipURL, err)
			return nil, 1
		}
		reusedSelf := false
		if selfPath, selfErr := os.Executable(); selfErr == nil {
			if selfSHA, hashErr := sha256FileHex(selfPath); hashErr == nil && strings.EqualFold(selfSHA, wantExeSHA) &&
				ValidateExecutableHeader(selfPath, runtime.GOOS) == nil {
				if err := copyFile(selfPath, stagedExe, 0o755); err == nil {
					reusedSelf = true
				}
			}
		}
		if !reusedSelf {
			if err := downloadFile(downloadCtx, binURL, stagedExe, 0o755); err != nil {
				_, _ = fmt.Fprintf(stderr, "Error downloading %s: %v\n", binURL, err)
				return nil, 1
			}
		}
		srcDesc = zipURL
	}

	// Verify downgrade protection before activation.
	prevRM, _ := ReadRuntimeManifest(targetAbs)
	if prevRM != nil && bundle.CompareSemver(resolvedVer, prevRM.ActiveVersion) < 0 && !opts.Force {
		_, _ = fmt.Fprintf(stderr, "Error: %v (active=%s target=%s)\n", ErrDowngradeRefused, prevRM.ActiveVersion, resolvedVer)
		return nil, 1
	}

	// Verify staged SHA-256 digests.
	gotZipSHA, err := sha256FileHex(stagedZip)
	if err != nil || !strings.EqualFold(gotZipSHA, wantZipSHA) {
		_, _ = fmt.Fprintf(stderr, "Error: %v for bundle (got %s, want %s)\n", ErrChecksumMismatch, gotZipSHA, wantZipSHA)
		return nil, 1
	}
	gotExeSHA, err := sha256FileHex(stagedExe)
	if err != nil || !strings.EqualFold(gotExeSHA, wantExeSHA) {
		_, _ = fmt.Fprintf(stderr, "Error: %v for executable (got %s, want %s)\n", ErrChecksumMismatch, gotExeSHA, wantExeSHA)
		return nil, 1
	}

	// Verify executable magic header and bundle completeness.
	if err := ValidateExecutableHeader(stagedExe, runtime.GOOS); err != nil {
		_, _ = fmt.Fprintf(stderr, "Error: %v\n", err)
		return nil, 1
	}
	bCheck, err := bundle.Open(stagedZip)
	if err != nil {
		_, _ = fmt.Fprintf(stderr, "Error opening staged bundle: %v\n", err)
		return nil, 1
	}
	compErr := bundle.ValidateInstallCompleteness(bCheck)
	_ = bCheck.Close()
	if compErr != nil {
		_, _ = fmt.Fprintf(stderr, "Error validating staged bundle completeness: %v\n", compErr)
		return nil, 1
	}

	// Activate staged runtime artifacts into targetAbs via transactional 5-boundary commit (under already-held lock).
	opID := filepath.Base(stageDir)
	rm, replacedInUse, actErr := activateStagedRuntimeLocked(targetAbs, StagedArtifacts{
		OpID:               opID,
		TargetVersion:      resolvedVer,
		StagedZipPath:      stagedZip,
		StagedExePath:      stagedExe,
		TargetBundleSHA256: gotZipSHA,
		TargetExeSHA256:    gotExeSHA,
		PriorManifest:      prevRM,
		Force:              opts.Force,
	}, nil)
	if actErr != nil || rm == nil {
		_, _ = fmt.Fprintf(stderr, "Error activating staged runtime in %s: %v\n", targetAbs, actErr)
		return nil, 1
	}
	verZipDst := filepath.Join(targetAbs, rm.BundlePath)

	wsForReg := strings.TrimSpace(opts.Workspace)
	if wsForReg == "" {
		if base := strings.ToLower(filepath.Base(targetAbs)); base == ".gsd" || base == ".bin" {
			wsForReg = filepath.Dir(targetAbs)
		} else {
			wsForReg = targetAbs
		}
	} else if absWs, err := filepath.Abs(wsForReg); err == nil {
		wsForReg = absWs
	}
	gsdDir := filepath.Join(wsForReg, ".gsd")
	if _, err := os.Lstat(gsdDir); err == nil {
		if _, err := PinCheckpointSchemas(wsForReg, verZipDst); err != nil {
			_, _ = fmt.Fprintf(stderr, "Error pinning checkpoint schemas in %s: %v\n", wsForReg, err)
			return nil, 1
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		_, _ = fmt.Fprintf(stderr, "Error inspecting checkpoint schema pin directory in %s: %v\n", wsForReg, err)
		return nil, 1
	}

	var restartNotice string
	if replacedInUse {
		prevTag := rm.PreviousVersion
		if prevTag == "" {
			prevTag = "prior"
		}
		restartNotice = fmt.Sprintf("Updated on-disk runtime from v%s to v%s; existing long-lived gsd mcp stdio sessions continue running v%s in memory until the MCP client session is restarted.", prevTag, rm.ActiveVersion, prevTag)
	}

	if !opts.EmitJSON {
		_, _ = fmt.Fprintf(stdout, "Installed two-file GSD package in %s:\n  Executable: %s\n  Assets Zip: %s\n", targetAbs, targetExe, verZipDst)
		if restartNotice != "" {
			_, _ = fmt.Fprintf(stdout, "  Notice: %s\n", restartNotice)
		}
	}

	if opts.Register != "none" && opts.RegisterFn != nil {
		regOut := stdout
		if opts.EmitJSON {
			regOut = io.Discard
		}
		rc := withWorkspaceRegistrationEnv(wsForReg, func() int {
			return opts.RegisterFn(opts.Register, verZipDst, regOut, stderr)
		})
		if rc != 0 {
			_, _ = fmt.Fprintf(stderr, "Error registering %s environment\n", opts.Register)
			return nil, 1
		}
	}

	return &UpdateReport{
		TargetDir:                       targetAbs,
		BinaryPath:                      targetExe,
		BundlePath:                      verZipDst,
		PreviousVersion:                 rm.PreviousVersion,
		InstalledVersion:                rm.ActiveVersion,
		RunningBinaryReplacedWhileInUse: replacedInUse,
		RestartRequired:                 replacedInUse,
		RestartNotice:                   restartNotice,
		Source:                          srcDesc,
		Register:                        opts.Register,
		DryRun:                          false,
		Status:                          "ok",
	}, 0
}
