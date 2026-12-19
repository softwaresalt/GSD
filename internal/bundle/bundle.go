// Package bundle provides unified, zero-unpacking read access to GSD assets
// (templates, schemas, agents, skills, instructions, prompts, policies, scripts)
// from either a two-file distribution archive (gsd-assets.zip) or a source directory.
package bundle

import (
	"archive/zip"
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"math"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"runtime"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// DefaultBundleFilename is the canonical filename for the GSD content archive
// placed alongside the gsd executable in the two-file distribution.
const DefaultBundleFilename = "gsd-assets.zip"

// AltBundleFilename is an accepted alias for the GSD content archive.
const AltBundleFilename = "gsd.zip"

// RuntimeManifestFilename is the canonical filename for the workspace-local runtime manifest under .gsd/.
const RuntimeManifestFilename = "runtime-manifest.json"

// RuntimeManifestSchemaVersion is the schema version for .gsd/runtime-manifest.json.
const RuntimeManifestSchemaVersion = "1.0.0"

// ActivationIntentFilename is the durable activation journal written before binary/manifest swap under .gsd/.
const ActivationIntentFilename = "activation-intent.json"

// InstalledBundleRecord records a versioned bundle archive installed under .gsd/.
type InstalledBundleRecord struct {
	Version        string `json:"version"`
	Path           string `json:"path"`
	SHA256         string `json:"sha256"`
	InstalledAtUTC string `json:"installed_at_utc"`
}

// RuntimeManifest is the persisted schema for <workspace>/.gsd/runtime-manifest.json.
type RuntimeManifest struct {
	SchemaVersion          string                  `json:"schema_version"`
	LastOpID               string                  `json:"last_op_id,omitempty"`
	ActiveVersion          string                  `json:"active_version"`
	ReleaseTag             string                  `json:"release_tag"`
	ExecutablePath         string                  `json:"executable_path"`
	ExecutableSHA256       string                  `json:"executable_sha256"`
	BundlePath             string                  `json:"bundle_path"`
	BundleSHA256           string                  `json:"bundle_sha256"`
	InstalledBundles       []InstalledBundleRecord `json:"installed_bundles"`
	PreviousVersion        string                  `json:"previous_version,omitempty"`
	RollbackExecutablePath string                  `json:"rollback_executable_path,omitempty"`
	RollbackBundlePath     string                  `json:"rollback_bundle_path,omitempty"`
	UpdatedAtUTC           string                  `json:"updated_at_utc"`
}

var sha256HexRe = regexp.MustCompile(`^[0-9a-fA-F]{64}$`)

func isValidSHA256Hex(s string) bool {
	return sha256HexRe.MatchString(strings.TrimSpace(s))
}

// ValidateRuntimeManifest validates a RuntimeManifest structure and fields.
func ValidateRuntimeManifest(rm RuntimeManifest) error {
	if rm.SchemaVersion != RuntimeManifestSchemaVersion {
		return fmt.Errorf("%w: unsupported schema_version %q", ErrRuntimeManifestInvalid, rm.SchemaVersion)
	}
	if !IsValidSemver(rm.ActiveVersion) {
		return fmt.Errorf("%w: invalid active_version %q", ErrRuntimeManifestInvalid, rm.ActiveVersion)
	}
	if rm.ReleaseTag == "" || !IsValidSemver(rm.ReleaseTag) {
		return fmt.Errorf("%w: invalid release_tag %q", ErrRuntimeManifestInvalid, rm.ReleaseTag)
	}
	if NormalizeSemver(rm.ReleaseTag) != NormalizeSemver(rm.ActiveVersion) {
		return fmt.Errorf("%w: release_tag %q does not match active_version %q", ErrRuntimeManifestInvalid, rm.ReleaseTag, rm.ActiveVersion)
	}
	if !isCleanSingleFilename(rm.ExecutablePath) {
		return fmt.Errorf("%w: invalid executable_path %q", ErrRuntimeManifestInvalid, rm.ExecutablePath)
	}
	if !isCleanSingleFilename(rm.BundlePath) || !strings.HasSuffix(strings.ToLower(rm.BundlePath), ".zip") {
		return fmt.Errorf("%w: invalid bundle_path %q", ErrRuntimeManifestInvalid, rm.BundlePath)
	}
	if parsedVer, ok := ParseVersionedBundleFilename(rm.BundlePath); ok && parsedVer != NormalizeSemver(rm.ActiveVersion) {
		return fmt.Errorf("%w: bundle_path %q version does not match active_version %q", ErrRuntimeManifestInvalid, rm.BundlePath, rm.ActiveVersion)
	}
	if !isValidSHA256Hex(rm.ExecutableSHA256) {
		return fmt.Errorf("%w: invalid executable_sha256 %q", ErrRuntimeManifestInvalid, rm.ExecutableSHA256)
	}
	if !isValidSHA256Hex(rm.BundleSHA256) {
		return fmt.Errorf("%w: invalid bundle_sha256 %q", ErrRuntimeManifestInvalid, rm.BundleSHA256)
	}
	if rm.PreviousVersion != "" && !IsValidSemver(rm.PreviousVersion) {
		return fmt.Errorf("%w: invalid previous_version %q", ErrRuntimeManifestInvalid, rm.PreviousVersion)
	}
	if rm.RollbackExecutablePath != "" && !isCleanSingleFilename(rm.RollbackExecutablePath) {
		return fmt.Errorf("%w: invalid rollback_executable_path %q", ErrRuntimeManifestInvalid, rm.RollbackExecutablePath)
	}
	if rm.RollbackBundlePath != "" && !isCleanSingleFilename(rm.RollbackBundlePath) {
		return fmt.Errorf("%w: invalid rollback_bundle_path %q", ErrRuntimeManifestInvalid, rm.RollbackBundlePath)
	}
	for _, ib := range rm.InstalledBundles {
		if !IsValidSemver(ib.Version) || !isCleanSingleFilename(ib.Path) || !strings.HasSuffix(strings.ToLower(ib.Path), ".zip") || !isValidSHA256Hex(ib.SHA256) {
			return fmt.Errorf("%w: invalid installed_bundles entry %+v", ErrRuntimeManifestInvalid, ib)
		}
	}
	return nil
}

// ValidateInstallCompleteness verifies the mandatory inputs required before install activation.
func ValidateInstallCompleteness(b *Bundle) error {
	if err := ValidateCompleteness(b); err != nil {
		return err
	}
	requiredFiles := []string{
		"templates/scripts/.env.local.tmpl",
		"templates/scripts/start.ps1.tmpl",
		"templates/scripts/start.sh.tmpl",
		".github/agents/auto-mergeinstall.agent.md",
		".github/agents/auto-tune.agent.md",
		".github/skills/workspace-discovery/SKILL.md",
		".github/skills/install-harness/SKILL.md",
		".github/skills/tune-harness/SKILL.md",
		".github/skills/verify-harness/SKILL.md",
		".github/prompts/install-harness.prompt.md",
		".github/prompts/tune-harness.prompt.md",
	}
	for _, req := range requiredFiles {
		if !b.Exists(req) {
			return fmt.Errorf("bundle incomplete: missing required install input %s", req)
		}
	}
	return nil
}

// ValidateExecutableHeader verifies platform magic headers and a non-truncated executable size.
func ValidateExecutableHeader(path, goos string) error {
	info, err := os.Lstat(path)
	if err != nil {
		return err
	}
	if backlogroot.IsSymlinkOrReparsePoint(path) ||
		info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("refusing non-regular executable %s", path)
	}
	if info.Size() < 4096 {
		return fmt.Errorf("executable size %d < 4096 bytes", info.Size())
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	var raw [4]byte
	if _, err := io.ReadFull(f, raw[:]); err != nil {
		return err
	}
	isPE := raw[0] == 'M' && raw[1] == 'Z'
	isELF := raw[0] == 0x7f && raw[1] == 'E' && raw[2] == 'L' && raw[3] == 'F'
	isMachO := (raw[0] == 0xfe && raw[1] == 0xed && raw[2] == 0xfa && (raw[3] == 0xce || raw[3] == 0xcf)) ||
		((raw[0] == 0xce || raw[0] == 0xcf) && raw[1] == 0xfa && raw[2] == 0xed && raw[3] == 0xfe) ||
		(raw[0] == 0xca && raw[1] == 0xfe && raw[2] == 0xba && raw[3] == 0xbe) ||
		(raw[0] == 0xbe && raw[1] == 0xba && raw[2] == 0xfe && raw[3] == 0xca)
	switch strings.ToLower(strings.TrimSpace(goos)) {
	case "windows":
		if !isPE {
			return errors.New("missing Windows MZ header")
		}
	case "linux":
		if !isELF {
			return errors.New("missing Linux ELF header")
		}
	case "darwin":
		if !isMachO {
			return errors.New("missing macOS Mach-O header")
		}
	default:
		if !isPE && !isELF && !isMachO {
			return errors.New("unrecognized executable header")
		}
	}
	return nil
}

func fileSHA256Hex(p string) (string, error) {
	f, err := os.Open(p)
	if err != nil {
		return "", err
	}
	defer func() { _ = f.Close() }()
	h := sha256.New()
	if _, err := io.Copy(h, f); err != nil {
		return "", err
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

// ValidateRuntimeManifestPair verifies the active manifest's archive and executable provenance.
func ValidateRuntimeManifestPair(dir string, rm RuntimeManifest) error {
	if err := ValidateRuntimeManifest(rm); err != nil {
		return err
	}
	archivePath := filepath.Join(dir, rm.BundlePath)
	if err := rejectSymlinkOrNonRegularZipCandidate(archivePath); err != nil {
		return fmt.Errorf("%w: %v", ErrRuntimeManifestInvalid, err)
	}
	if !IsZipPath(archivePath) {
		return fmt.Errorf("%w: active bundle %s is missing or invalid", ErrRuntimeManifestInvalid, rm.BundlePath)
	}
	bundleSHA, err := fileSHA256Hex(archivePath)
	if err != nil {
		return fmt.Errorf("%w: hash active bundle: %v", ErrRuntimeManifestInvalid, err)
	}
	if !strings.EqualFold(bundleSHA, rm.BundleSHA256) {
		return fmt.Errorf("%w: active bundle SHA-256 mismatch", ErrRuntimeManifestInvalid)
	}
	executablePath := filepath.Join(dir, rm.ExecutablePath)
	executableInfo, err := os.Lstat(executablePath)
	if err != nil {
		return fmt.Errorf("%w: stat active executable: %v", ErrRuntimeManifestInvalid, err)
	}
	if backlogroot.IsSymlinkOrReparsePoint(executablePath) ||
		executableInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 ||
		!executableInfo.Mode().IsRegular() {
		return fmt.Errorf("%w: active executable %s is not a regular non-linked file", ErrRuntimeManifestInvalid, rm.ExecutablePath)
	}
	executableSHA, err := fileSHA256Hex(executablePath)
	if err != nil {
		return fmt.Errorf("%w: hash active executable: %v", ErrRuntimeManifestInvalid, err)
	}
	if !strings.EqualFold(executableSHA, rm.ExecutableSHA256) {
		return fmt.Errorf("%w: active executable SHA-256 mismatch", ErrRuntimeManifestInvalid)
	}
	if err := ValidateExecutableHeader(executablePath, runtime.GOOS); err != nil {
		return fmt.Errorf("%w: active executable header is invalid: %v", ErrRuntimeManifestInvalid, err)
	}
	return nil
}

var (
	// ErrRuntimeManifestInvalid reports a malformed, unsupported, or dangling runtime-manifest.json.
	ErrRuntimeManifestInvalid = errors.New("runtime-manifest.json is malformed, unsupported, or references a missing/corrupt bundle")
	// ErrBundleVersionMismatch reports that the available versioned bundle archive does not match the requested executable version.
	ErrBundleVersionMismatch = errors.New("installed bundle archive version does not match executable version")
	// ErrBundleAliasUnbound reports that an unversioned archive lacks trustworthy version provenance.
	ErrBundleAliasUnbound = errors.New("unversioned bundle alias lacks trustworthy runtime version binding")
	// ErrActivationRecoveryRequired reports an uncommitted activation-intent.json requiring recovery before bundle resolution.
	ErrActivationRecoveryRequired = errors.New("interrupted runtime activation detected; recovery required")
)

var semverRe = regexp.MustCompile(`^v?(\d+)\.(\d+)\.(\d+)(?:-([0-9A-Za-z.-]+))?(?:\+[0-9A-Za-z.-]+)?$`)

// IsValidSemver reports whether s is a valid semantic version string.
func IsValidSemver(s string) bool {
	return semverRe.MatchString(strings.TrimSpace(s))
}

// NormalizeSemver trims whitespace and any leading "v"/"V" from s.
func NormalizeSemver(s string) string {
	s = strings.TrimSpace(s)
	s = strings.TrimPrefix(s, "v")
	s = strings.TrimPrefix(s, "V")
	return s
}

// VersionedBundleFilename returns the canonical versioned release archive filename (gsd-assets-v<ver>.zip).
func VersionedBundleFilename(ver string) string {
	v := NormalizeSemver(ver)
	if v == "" {
		return DefaultBundleFilename
	}
	return "gsd-assets-v" + v + ".zip"
}

// ParseVersionedBundleFilename extracts <ver> from a gsd-assets-v<ver>.zip filename.
func ParseVersionedBundleFilename(name string) (string, bool) {
	base := filepath.Base(strings.TrimSpace(name))
	if !strings.HasPrefix(base, "gsd-assets-v") || !strings.HasSuffix(strings.ToLower(base), ".zip") {
		return "", false
	}
	ver := base[len("gsd-assets-v") : len(base)-len(".zip")]
	if !IsValidSemver(ver) {
		return "", false
	}
	return NormalizeSemver(ver), true
}

// CompareSemver compares two semver strings (major.minor.patch[-prerelease]), returning -1, 0, or +1.
func CompareSemver(a, b string) int {
	ma := semverRe.FindStringSubmatch(strings.TrimSpace(a))
	mb := semverRe.FindStringSubmatch(strings.TrimSpace(b))
	if ma == nil || mb == nil {
		na, nb := NormalizeSemver(a), NormalizeSemver(b)
		if na < nb {
			return -1
		}
		if na > nb {
			return 1
		}
		return 0
	}
	for i := 1; i <= 3; i++ {
		va, _ := strconv.Atoi(ma[i])
		vb, _ := strconv.Atoi(mb[i])
		if va < vb {
			return -1
		}
		if va > vb {
			return 1
		}
	}
	pa, pb := ma[4], mb[4]
	if pa == "" && pb == "" {
		return 0
	}
	if pa == "" && pb != "" {
		return 1
	}
	if pa != "" && pb == "" {
		return -1
	}
	partsA := strings.Split(pa, ".")
	partsB := strings.Split(pb, ".")
	for i := 0; i < len(partsA) && i < len(partsB); i++ {
		if partsA[i] == partsB[i] {
			continue
		}
		ia, errA := strconv.Atoi(partsA[i])
		ib, errB := strconv.Atoi(partsB[i])
		if errA == nil && errB == nil {
			if ia < ib {
				return -1
			}
			return 1
		}
		if errA == nil && errB != nil {
			return -1
		}
		if errA != nil && errB == nil {
			return 1
		}
		if partsA[i] < partsB[i] {
			return -1
		}
		return 1
	}
	if len(partsA) < len(partsB) {
		return -1
	}
	if len(partsA) > len(partsB) {
		return 1
	}
	return 0
}

// ListVersionedArchivesInDir returns all gsd-assets-v*.zip filenames in dir sorted in ascending semver order.
func ListVersionedArchivesInDir(dir string) ([]string, error) {
	entries, err := os.ReadDir(dir)
	if err != nil {
		if errors.Is(err, fs.ErrNotExist) {
			return nil, nil
		}
		return nil, err
	}
	type verEntry struct {
		name string
		ver  string
	}
	var found []verEntry
	for _, e := range entries {
		ver, ok := ParseVersionedBundleFilename(e.Name())
		if !ok {
			continue
		}
		cand := filepath.Join(dir, e.Name())
		if err := rejectSymlinkOrNonRegularZipCandidate(cand); err != nil {
			return nil, err
		}
		if IsZipPath(cand) {
			found = append(found, verEntry{name: e.Name(), ver: ver})
		}
	}
	sort.Slice(found, func(i, j int) bool {
		return CompareSemver(found[i].ver, found[j].ver) < 0
	})
	out := make([]string, len(found))
	for i, f := range found {
		out[i] = f.name
	}
	return out, nil
}

// ValidateCompleteness verifies that b contains the legacy low-level bundle contract.
func ValidateCompleteness(b *Bundle) error {
	if b == nil {
		return errors.New("bundle is nil")
	}
	if !b.Exists("templates/foundation/AGENTS.md.tmpl") && !b.Exists("templates/AGENTS.md.tmpl") {
		return errors.New("bundle incomplete: missing required file templates/foundation/AGENTS.md.tmpl")
	}
	requiredFiles := []string{
		"templates/harness-config.yaml.tmpl",
		"templates/packs/capability-pack-registry.yaml",
		"schemas/harness-config.schema.json",
		"schemas/harness-manifest.schema.json",
		"AGENTS.md",
		"README.md",
	}
	for _, req := range requiredFiles {
		if !b.Exists(req) {
			return fmt.Errorf("bundle incomplete: missing required file %s", req)
		}
	}
	if !b.Exists("templates/backlog/registries/backlogit.registry.yaml") && !b.Exists("templates/backlog/registries/backlogit.yaml") {
		return errors.New("bundle incomplete: missing backlogit registry template under templates/backlog/registries")
	}
	requiredPrefixes := []string{
		".github/agents",
		".github/skills",
		".github/instructions",
		".github/prompts",
		".github/policies",
		"scripts",
	}
	for _, pref := range requiredPrefixes {
		items, err := b.List(pref)
		if err != nil || len(items) == 0 {
			return fmt.Errorf("bundle incomplete: no entries under %s", pref)
		}
	}
	return nil
}

func isCleanSingleFilename(name string) bool {
	name = strings.TrimSpace(name)
	if name == "" || name == "." || name == ".." {
		return false
	}
	if strings.ContainsAny(name, `/\:`) {
		return false
	}
	return filepath.Base(name) == name
}

func checkUncommittedIntentInDir(dir string) error {
	intentPath := filepath.Join(dir, ActivationIntentFilename)
	iInfo, err := os.Lstat(intentPath)
	if err != nil {
		if backlogroot.IsSymlinkOrReparsePoint(intentPath) {
			return ErrActivationRecoveryRequired
		}
		return nil
	}
	if backlogroot.IsSymlinkOrReparsePoint(intentPath) || iInfo.Mode()&os.ModeSymlink != 0 || !iInfo.Mode().IsRegular() {
		return ErrActivationRecoveryRequired
	}
	rawIntent, rerr := os.ReadFile(intentPath)
	if rerr != nil {
		return ErrActivationRecoveryRequired
	}
	var intent struct {
		SchemaVersion      string `json:"schema_version"`
		OpID               string `json:"op_id"`
		TargetVersion      string `json:"target_version"`
		TargetBundlePath   string `json:"target_bundle_path"`
		TargetBundleSHA256 string `json:"target_bundle_sha256"`
		TargetExeSHA256    string `json:"target_exe_sha256"`
	}
	if jerr := json.Unmarshal(rawIntent, &intent); jerr != nil || intent.SchemaVersion != "1.0.0" || !IsValidSemver(intent.TargetVersion) {
		return ErrActivationRecoveryRequired
	}
	manifestPath := filepath.Join(dir, RuntimeManifestFilename)
	if mInfo, mStatErr := os.Lstat(manifestPath); mStatErr != nil || backlogroot.IsSymlinkOrReparsePoint(manifestPath) || mInfo.Mode()&os.ModeSymlink != 0 || !mInfo.Mode().IsRegular() {
		return ErrActivationRecoveryRequired
	}
	rawRM, merr := os.ReadFile(manifestPath)
	if merr != nil {
		return ErrActivationRecoveryRequired
	}
	var rm RuntimeManifest
	if jerr := json.Unmarshal(rawRM, &rm); jerr != nil || ValidateRuntimeManifest(rm) != nil || NormalizeSemver(rm.ActiveVersion) != NormalizeSemver(intent.TargetVersion) {
		return ErrActivationRecoveryRequired
	}
	if intent.OpID != "" && rm.LastOpID != intent.OpID {
		return ErrActivationRecoveryRequired
	}
	if intent.TargetBundleSHA256 != "" && !strings.EqualFold(rm.BundleSHA256, intent.TargetBundleSHA256) {
		return ErrActivationRecoveryRequired
	}
	if intent.TargetExeSHA256 != "" && !strings.EqualFold(rm.ExecutableSHA256, intent.TargetExeSHA256) {
		return ErrActivationRecoveryRequired
	}
	return nil
}

// ValidateDirectArchiveForVersion validates an explicit .zip archive path against wantVersion and its parent directory's activation/manifest state.
func ValidateDirectArchiveForVersion(zipPath, wantVersion string) (string, error) {
	if !IsZipPath(zipPath) {
		return "", fmt.Errorf("not a valid zip archive: %s", zipPath)
	}
	dir := filepath.Dir(zipPath)
	if err := checkUncommittedIntentInDir(dir); err != nil {
		return "", err
	}
	wantVer := NormalizeSemver(wantVersion)
	if parsedVer, ok := ParseVersionedBundleFilename(zipPath); ok && wantVer != "" && parsedVer != wantVer {
		return "", ErrBundleVersionMismatch
	}
	manifestPath := filepath.Join(dir, RuntimeManifestFilename)
	if mInfo, err := os.Lstat(manifestPath); err == nil {
		if mInfo.Mode()&os.ModeSymlink != 0 || !mInfo.Mode().IsRegular() {
			return "", ErrRuntimeManifestInvalid
		}
		rawRM, rerr := os.ReadFile(manifestPath)
		if rerr != nil {
			return "", ErrRuntimeManifestInvalid
		}
		var rm RuntimeManifest
		if jerr := json.Unmarshal(rawRM, &rm); jerr != nil || ValidateRuntimeManifest(rm) != nil {
			return "", ErrRuntimeManifestInvalid
		}
		base := filepath.Base(zipPath)
		if base == DefaultBundleFilename || base == AltBundleFilename {
			if filepath.Base(rm.BundlePath) != base {
				return "", fmt.Errorf("%w: explicit unversioned archive %s is not bound to the manifest path", ErrBundleVersionMismatch, zipPath)
			}
			if wantVer != "" && NormalizeSemver(rm.ActiveVersion) != wantVer {
				return "", ErrBundleVersionMismatch
			}
			rawAlias, rErr := os.ReadFile(zipPath)
			if rErr != nil {
				return "", ErrRuntimeManifestInvalid
			}
			sum := sha256.Sum256(rawAlias)
			aliasSHA := hex.EncodeToString(sum[:])
			if !strings.EqualFold(aliasSHA, rm.BundleSHA256) {
				return "", ErrRuntimeManifestInvalid
			}
			if err := ValidateRuntimeManifestPair(dir, rm); err != nil {
				return "", err
			}
		} else if _, versioned := ParseVersionedBundleFilename(zipPath); versioned {
			if wantVer != "" && (NormalizeSemver(rm.ActiveVersion) != wantVer || filepath.Base(rm.BundlePath) != base) {
				return "", fmt.Errorf("%w: manifest does not bind explicit archive %s", ErrBundleVersionMismatch, base)
			}
			if err := ValidateRuntimeManifestPair(dir, rm); err != nil {
				return "", err
			}
		} else {
			return "", fmt.Errorf("%w: explicit unversioned archive %s is not bound by runtime-manifest.json", ErrBundleVersionMismatch, zipPath)
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return "", ErrRuntimeManifestInvalid
	}
	if wantVer != "" {
		if _, ok := ParseVersionedBundleFilename(zipPath); !ok {
			manifestPath = filepath.Join(dir, RuntimeManifestFilename)
			if _, err := os.Lstat(manifestPath); errors.Is(err, fs.ErrNotExist) {
				if resolved, aliasErr := resolveLegacySelfRuntimeAliasForVersion(dir, zipPath, wantVer); aliasErr == nil {
					return resolved, nil
				} else if errors.Is(aliasErr, ErrBundleAliasUnbound) {
					return "", fmt.Errorf("%w: %w", ErrBundleVersionMismatch, aliasErr)
				} else {
					return "", aliasErr
				}
			}
		}
	}
	return zipPath, nil
}

func resolveLegacySelfRuntimeAliasForVersion(dir, aliasPath, wantVersion string) (string, error) {
	if filepath.Base(filepath.Clean(dir)) != ".bin" {
		return "", ErrBundleAliasUnbound
	}
	manifestDir := filepath.Join(filepath.Dir(dir), ".gsd")
	runtimeInfo, runtimeErr := os.Lstat(dir)
	manifestDirInfo, manifestDirErr := os.Lstat(manifestDir)
	if runtimeErr != nil || backlogroot.IsSymlinkOrReparsePoint(dir) ||
		runtimeInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !runtimeInfo.IsDir() {
		return "", ErrRuntimeManifestInvalid
	}
	if errors.Is(manifestDirErr, fs.ErrNotExist) {
		return "", ErrBundleAliasUnbound
	}
	if manifestDirErr != nil || backlogroot.IsSymlinkOrReparsePoint(manifestDir) ||
		manifestDirInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !manifestDirInfo.IsDir() {
		return "", ErrRuntimeManifestInvalid
	}
	manifestPath := filepath.Join(manifestDir, RuntimeManifestFilename)
	mInfo, err := os.Lstat(manifestPath)
	if errors.Is(err, fs.ErrNotExist) {
		return "", ErrBundleAliasUnbound
	}
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(manifestPath) ||
		mInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !mInfo.Mode().IsRegular() {
		return "", ErrRuntimeManifestInvalid
	}
	if err := checkUncommittedIntentInDir(manifestDir); err != nil {
		return "", err
	}
	rawRM, err := os.ReadFile(manifestPath)
	if err != nil {
		return "", ErrRuntimeManifestInvalid
	}
	var rm RuntimeManifest
	if err := json.Unmarshal(rawRM, &rm); err != nil {
		return "", ErrRuntimeManifestInvalid
	}
	if err := ValidateRuntimeManifest(rm); err != nil {
		return "", err
	}
	wantVer := NormalizeSemver(wantVersion)
	if wantVer != "" && NormalizeSemver(rm.ActiveVersion) != wantVer {
		return "", fmt.Errorf("%w: manifest version %s does not describe alias for %s", ErrBundleAliasUnbound, rm.ActiveVersion, wantVer)
	}
	if err := ValidateRuntimeManifestPair(dir, rm); err != nil {
		return "", fmt.Errorf("%w: %v", ErrBundleAliasUnbound, err)
	}
	runningPath, err := os.Executable()
	if err != nil {
		return "", fmt.Errorf("%w: resolve running executable: %v", ErrBundleAliasUnbound, err)
	}
	runningSHA, err := fileSHA256Hex(runningPath)
	if err != nil {
		return "", fmt.Errorf("%w: hash running executable: %v", ErrBundleAliasUnbound, err)
	}
	if !strings.EqualFold(runningSHA, rm.ExecutableSHA256) {
		return "", fmt.Errorf("%w: manifest executable does not match the running binary", ErrBundleAliasUnbound)
	}
	aliasSHA, err := fileSHA256Hex(aliasPath)
	if err != nil {
		return "", fmt.Errorf("%w: hash alias bundle: %v", ErrBundleAliasUnbound, err)
	}
	if !strings.EqualFold(aliasSHA, rm.BundleSHA256) {
		return "", fmt.Errorf("%w: alias bundle SHA-256 mismatch", ErrBundleAliasUnbound)
	}
	return aliasPath, nil
}

// ResolveWorkspaceArchiveForVersion resolves the version-compatible archive available
// to a workspace, preferring the workspace root, then .bin, then .gsd.
func ResolveWorkspaceArchiveForVersion(dir, wantVersion string) (string, error) {
	var aliasErr error
	for i, candidateDir := range []string{dir, filepath.Join(dir, ".bin"), filepath.Join(dir, ".gsd")} {
		if i == 0 && strings.TrimSpace(candidateDir) == "" {
			continue
		}
		info, statErr := os.Lstat(candidateDir)
		if errors.Is(statErr, fs.ErrNotExist) {
			continue
		}
		if statErr != nil {
			return "", fmt.Errorf("inspect workspace archive directory %s: %w", candidateDir, statErr)
		}
		if backlogroot.IsSymlinkOrReparsePoint(candidateDir) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.IsDir() {
			return "", fmt.Errorf("%w: refusing symlink, reparse point, or non-directory %s", safefs.ErrPathEscape, candidateDir)
		}
		archivePath, err := ResolveArchiveForVersion(candidateDir, wantVersion)
		if errors.Is(err, ErrBundleAliasUnbound) {
			// A legacy alias is not a version claim. Keep looking, but never
			// fall back past an archive that claims a different version.
			aliasErr = err
			continue
		}
		if err != nil || archivePath != "" {
			return archivePath, err
		}
	}
	return "", aliasErr
}

// ResolveArchiveForVersion resolves the version-compatible bundle archive in dir per the single canonical compatibility policy.
// Without a manifest, it checks version-named archives before unversioned aliases.
func ResolveArchiveForVersion(dir, wantVersion string) (string, error) {
	if strings.TrimSpace(dir) == "" {
		return "", nil
	}
	wantVer := NormalizeSemver(wantVersion)

	// 1. Check for uncommitted activation-intent.json.
	if err := checkUncommittedIntentInDir(dir); err != nil {
		return "", err
	}

	// 2. Check runtime-manifest.json when present.
	manifestPath := filepath.Join(dir, RuntimeManifestFilename)
	if mInfo, err := os.Lstat(manifestPath); err == nil {
		if backlogroot.IsSymlinkOrReparsePoint(manifestPath) || mInfo.Mode()&os.ModeSymlink != 0 || !mInfo.Mode().IsRegular() {
			return "", ErrRuntimeManifestInvalid
		}
		rawRM, rerr := os.ReadFile(manifestPath)
		if rerr != nil {
			return "", ErrRuntimeManifestInvalid
		}
		var rm RuntimeManifest
		if jerr := json.Unmarshal(rawRM, &rm); jerr != nil {
			return "", ErrRuntimeManifestInvalid
		}
		if err := ValidateRuntimeManifest(rm); err != nil {
			return "", err
		}
		activeVer := NormalizeSemver(rm.ActiveVersion)
		activeBundleAbs := filepath.Join(dir, rm.BundlePath)
		if err := rejectSymlinkOrNonRegularZipCandidate(activeBundleAbs); err != nil {
			return "", err
		}
		if !IsZipPath(activeBundleAbs) {
			return "", ErrRuntimeManifestInvalid
		}
		if wantVer == "" || wantVer == activeVer {
			if err := ValidateRuntimeManifestPair(dir, rm); err != nil {
				return "", err
			}
			return activeBundleAbs, nil
		}
		sideBySide := filepath.Join(dir, VersionedBundleFilename(wantVer))
		if err := rejectSymlinkOrNonRegularZipCandidate(sideBySide); err != nil {
			return "", err
		}
		if IsZipPath(sideBySide) {
			base := filepath.Base(sideBySide)
			for _, installed := range rm.InstalledBundles {
				if NormalizeSemver(installed.Version) != wantVer {
					continue
				}
				if installed.Path != base {
					return "", fmt.Errorf("%w: installed bundle record for %s names %s, not %s", ErrRuntimeManifestInvalid, wantVer, installed.Path, base)
				}
				digest, err := fileSHA256Hex(sideBySide)
				if err != nil {
					return "", fmt.Errorf("%w: hash installed bundle %s: %v", ErrRuntimeManifestInvalid, base, err)
				}
				if !strings.EqualFold(digest, installed.SHA256) {
					return "", fmt.Errorf("%w: installed bundle %s SHA-256 mismatch", ErrRuntimeManifestInvalid, base)
				}
				break
			}
			return sideBySide, nil
		}
		return "", ErrBundleVersionMismatch
	}

	// 3. runtime-manifest.json is absent: check version-named archives before unversioned aliases.
	versioned, verr := ListVersionedArchivesInDir(dir)
	if verr != nil {
		return "", verr
	}
	if wantVer != "" {
		exact := filepath.Join(dir, VersionedBundleFilename(wantVer))
		if err := rejectSymlinkOrNonRegularZipCandidate(exact); err != nil {
			return "", err
		}
		if IsZipPath(exact) {
			return exact, nil
		}
		if len(versioned) > 0 {
			return "", ErrBundleVersionMismatch
		}
	} else if len(versioned) == 1 {
		return filepath.Join(dir, versioned[0]), nil
	} else if len(versioned) > 1 {
		return "", ErrBundleVersionMismatch
	}

	for _, name := range []string{DefaultBundleFilename, AltBundleFilename} {
		cand := filepath.Join(dir, name)
		if err := rejectSymlinkOrNonRegularZipCandidate(cand); err != nil {
			return "", err
		}
		if IsZipPath(cand) {
			if wantVer == "" {
				return cand, nil
			}
			if resolved, selfErr := resolveLegacySelfRuntimeAliasForVersion(dir, cand, wantVer); selfErr == nil {
				return resolved, nil
			} else if !errors.Is(selfErr, ErrBundleAliasUnbound) {
				return "", selfErr
			}
			return "", fmt.Errorf("%w: %w: unbound alias %s cannot establish version %s", ErrBundleVersionMismatch, ErrBundleAliasUnbound, cand, wantVer)
		}
	}
	return "", nil
}

// BundledRoots lists the repository subdirectories and files packaged into gsd-assets.zip.
var BundledRoots = []string{
	"templates",
	"schemas",
	".github/agents",
	".github/skills",
	".github/instructions",
	".github/prompts",
	".github/policies",
	"scripts",
	"AGENTS.md",
	"README.md",
}

// Bundle provides read-only access to GSD templates, schemas, and harness assets
// backed either by an in-memory/on-disk .zip archive (without unpacking) or a directory.
type Bundle struct {
	sourcePath string
	isZip      bool
	zipEntries map[string]*zip.File
	closer     io.Closer
}

// DefaultMaxBundleFileBytes is the per-file size limit applied by Bundle.ReadFile.
const DefaultMaxBundleFileBytes int64 = 16 << 20

// ErrEntryTooLarge reports a bundle entry that exceeds the permitted size.
var ErrEntryTooLarge = errors.New("bundle entry exceeds size limit")

// OpenFile opens relPath for streaming and returns the reader with the entry's declared size.
// The caller must close the reader and enforce its own limits against the declared size
// before buffering.
func (b *Bundle) OpenFile(relPath string) (io.ReadCloser, int64, error) {
	norm := normalizeRel(relPath)
	if norm == "" {
		return nil, 0, fmt.Errorf("invalid bundle relative path %q", relPath)
	}
	if b.isZip {
		zf, ok := b.zipEntries[norm]
		if !ok {
			return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrNotExist}
		}
		if !zf.Mode().IsRegular() {
			return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}
		}
		if zf.UncompressedSize64 > math.MaxInt64 {
			return nil, 0, fmt.Errorf("%w: %s (declared size exceeds int64)", ErrEntryTooLarge, norm)
		}
		rc, err := zf.Open()
		if err != nil {
			return nil, 0, err
		}
		return rc, int64(zf.UncompressedSize64), nil
	}
	leafPath := filepath.Join(b.sourcePath, filepath.FromSlash(norm))
	if backlogroot.IsSymlinkOrReparsePoint(leafPath) {
		return nil, 0, fmt.Errorf("refusing symlink or reparse point bundle file %s", norm)
	}
	dirRoot, err := os.OpenRoot(b.sourcePath)
	if err != nil {
		return nil, 0, err
	}
	defer func() { _ = dirRoot.Close() }()
	linfo, lerr := dirRoot.Lstat(filepath.FromSlash(norm))
	if lerr != nil {
		return nil, 0, lerr
	}
	if linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !linfo.Mode().IsRegular() {
		return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}
	}
	f, err := dirRoot.Open(filepath.FromSlash(norm))
	if err != nil {
		return nil, 0, err
	}
	info, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, 0, err
	}
	if !info.Mode().IsRegular() || !os.SameFile(linfo, info) {
		_ = f.Close()
		return nil, 0, &os.PathError{Op: "open", Path: norm, Err: os.ErrInvalid}
	}
	return f, info.Size(), nil
}

// ReadFileBounded reads relPath, failing with ErrEntryTooLarge when the declared or actual
// size exceeds maxBytes. The declared size is checked before any bytes are read or allocated.
func (b *Bundle) ReadFileBounded(relPath string, maxBytes int64) ([]byte, error) {
	if maxBytes < 0 {
		return nil, fmt.Errorf("invalid bundle maxBytes %d", maxBytes)
	}
	rc, declared, err := b.OpenFile(relPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = rc.Close() }()
	if declared > maxBytes {
		return nil, fmt.Errorf("%w: %s (%d > %d)", ErrEntryTooLarge, relPath, declared, maxBytes)
	}
	limit := int64(math.MaxInt64)
	if maxBytes < math.MaxInt64 {
		limit = maxBytes + 1
	}
	data, err := io.ReadAll(io.LimitReader(rc, limit))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > maxBytes {
		return nil, fmt.Errorf("%w: %s (> %d)", ErrEntryTooLarge, relPath, maxBytes)
	}
	return data, nil
}

func rejectSymlinkOrNonRegularZipCandidate(p string) error {
	if p == "" {
		return nil
	}
	linfo, err := os.Lstat(p)
	isLink := backlogroot.IsSymlinkOrReparsePoint(p)
	if errors.Is(err, fs.ErrNotExist) && !isLink {
		return nil
	}
	if isLink || err != nil || linfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !linfo.Mode().IsRegular() {
		return fmt.Errorf("%w: refusing symlink, reparse point, or non-regular zip bundle %s", safefs.ErrPathEscape, p)
	}
	return nil
}

// IsZipPath reports whether p points to a regular, non-symlink/non-reparse .zip file on disk.
func IsZipPath(p string) bool {
	if p == "" {
		return false
	}
	if !strings.HasSuffix(strings.ToLower(p), ".zip") {
		return false
	}
	info, err := os.Lstat(p)
	return err == nil && !backlogroot.IsSymlinkOrReparsePoint(p) && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && info.Mode().IsRegular()
}

// ResolveArchiveInDir resolves a version-compatible bundle archive in dir using the canonical policy.
func ResolveArchiveInDir(dir string) string {
	p, err := ResolveArchiveForVersion(dir, "")
	if err == nil && p != "" {
		return p
	}
	return ""
}

// Open opens a Bundle from sourcePath, which may be:
//  1. A path to a .zip archive (e.g. gsd-assets.zip or gsd-assets-v<version>.zip) — read directly without unpacking;
//  2. A directory containing templates/ and schemas/ (source/dev layout);
//  3. A directory (or workspace containing .gsd/) with a versioned or unversioned bundle archive.
func Open(sourcePath string) (*Bundle, error) {
	if sourcePath == "" {
		return nil, fmt.Errorf("empty bundle source path")
	}
	abs, err := filepath.Abs(sourcePath)
	if err != nil {
		abs = filepath.Clean(sourcePath)
	}
	if strings.HasSuffix(strings.ToLower(abs), ".zip") {
		if err := rejectSymlinkOrNonRegularZipCandidate(abs); err != nil {
			return nil, err
		}
	}
	info, err := os.Lstat(abs)
	if err != nil {
		return nil, err
	}
	if backlogroot.IsSymlinkOrReparsePoint(abs) || info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, fmt.Errorf("%w: refusing symlink or reparse point bundle source %s", safefs.ErrPathEscape, abs)
	}
	if info.Mode().IsRegular() && strings.HasSuffix(strings.ToLower(abs), ".zip") {
		return openZipBundle(abs)
	}
	if info.IsDir() {
		// Prefer a checked source/dev directory before workspace archive resolution.
		tmplDir := filepath.Join(abs, "templates")
		schemaDir := filepath.Join(abs, "schemas")
		tInfo, err1 := os.Lstat(tmplDir)
		sInfo, err2 := os.Lstat(schemaDir)
		if err1 == nil && (backlogroot.IsSymlinkOrReparsePoint(tmplDir) || tInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !tInfo.IsDir()) {
			return nil, fmt.Errorf("%w: refusing symlink, reparse point, or non-directory %s", safefs.ErrPathEscape, tmplDir)
		}
		if err2 == nil && (backlogroot.IsSymlinkOrReparsePoint(schemaDir) || sInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !sInfo.IsDir()) {
			return nil, fmt.Errorf("%w: refusing symlink, reparse point, or non-directory %s", safefs.ErrPathEscape, schemaDir)
		}
		if err1 == nil && tInfo.IsDir() && !backlogroot.IsSymlinkOrReparsePoint(tmplDir) && tInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 &&
			err2 == nil && sInfo.IsDir() && !backlogroot.IsSymlinkOrReparsePoint(schemaDir) && sInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 {
			return &Bundle{sourcePath: abs, isZip: false}, nil
		}
		if zipCand, rerr := ResolveWorkspaceArchiveForVersion(abs, ""); rerr != nil {
			return nil, rerr
		} else if zipCand != "" {
			return openZipBundle(zipCand)
		}
		return &Bundle{sourcePath: abs, isZip: false}, nil
	}
	return nil, fmt.Errorf("unsupported bundle source: %s", abs)
}

func openZipBundle(zipPath string) (*Bundle, error) {
	clean := filepath.Clean(zipPath)
	if err := rejectSymlinkOrNonRegularZipCandidate(clean); err != nil {
		return nil, err
	}
	preInfo, err := os.Lstat(clean)
	if err != nil {
		return nil, fmt.Errorf("failed to stat zip bundle %s: %w", clean, err)
	}
	f, err := os.Open(clean)
	if err != nil {
		return nil, fmt.Errorf("failed to open zip bundle %s: %w", clean, err)
	}
	if err := safefs.InspectRegularSingleLinkFile(f); err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("failed to verify zip bundle %s: %w", clean, err)
	}
	fdInfo, err := f.Stat()
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("failed to stat open zip bundle %s: %w", clean, err)
	}
	postInfo, err := os.Lstat(clean)
	if err != nil || backlogroot.IsSymlinkOrReparsePoint(clean) ||
		postInfo.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !postInfo.Mode().IsRegular() ||
		!os.SameFile(preInfo, fdInfo) || !os.SameFile(fdInfo, postInfo) {
		_ = f.Close()
		return nil, fmt.Errorf("zip bundle %s changed or is unsafe during open", clean)
	}
	zr, err := zip.NewReader(f, fdInfo.Size())
	if err != nil {
		_ = f.Close()
		return nil, fmt.Errorf("failed to open zip bundle %s: %w", clean, err)
	}
	entries := make(map[string]*zip.File, len(zr.File))
	for _, zf := range zr.File {
		norm := normalizeRel(zf.Name)
		if norm == "" || zf.FileInfo().IsDir() {
			continue
		}
		entries[norm] = zf
	}
	return &Bundle{
		sourcePath: clean,
		isZip:      true,
		zipEntries: entries,
		closer:     f,
	}, nil
}

// Close closes the underlying zip reader if backed by a zip archive.
func (b *Bundle) Close() error {
	if b != nil && b.closer != nil {
		return b.closer.Close()
	}
	return nil
}

// SourcePath returns the resolved path to the zip file or directory backing this Bundle.
func (b *Bundle) SourcePath() string { return b.sourcePath }

// IsZip returns true when this Bundle reads directly from a .zip file without unpacking.
func (b *Bundle) IsZip() bool { return b.isZip }

func normalizeRel(relPath string) string {
	s := strings.ReplaceAll(strings.TrimSpace(relPath), "\\", "/")
	if strings.Contains(s, ":") || strings.HasPrefix(s, "//") {
		return ""
	}
	s = strings.TrimPrefix(s, "./")
	s = strings.TrimPrefix(s, "/")
	if s == "" || s == "." {
		return ""
	}
	cleaned := path.Clean(s)
	if cleaned == "." || cleaned == ".." || strings.HasPrefix(cleaned, "../") {
		return ""
	}
	return cleaned
}

// Exists reports whether relPath exists as a regular file in the bundle.
func (b *Bundle) Exists(relPath string) bool {
	norm := normalizeRel(relPath)
	if norm == "" {
		return false
	}
	if b.isZip {
		zf, ok := b.zipEntries[norm]
		return ok && zf.Mode().IsRegular()
	}
	full := filepath.Join(b.sourcePath, filepath.FromSlash(norm))
	if backlogroot.IsSymlinkOrReparsePoint(full) {
		return false
	}
	info, err := os.Lstat(full)
	return err == nil && info.Mode()&(os.ModeSymlink|os.ModeIrregular) == 0 && info.Mode().IsRegular()
}

// ReadFile reads the raw bytes of relPath, bounded by DefaultMaxBundleFileBytes.
func (b *Bundle) ReadFile(relPath string) ([]byte, error) {
	return b.ReadFileBounded(relPath, DefaultMaxBundleFileBytes)
}

// List returns all regular file paths (in forward-slash relative form) under prefix, sorted.
func (b *Bundle) List(prefix string) ([]string, error) {
	normPrefix := normalizeRel(prefix)
	if b.isZip {
		var out []string
		for k := range b.zipEntries {
			if normPrefix == "" || k == normPrefix || strings.HasPrefix(k, normPrefix+"/") {
				out = append(out, k)
			}
		}
		sort.Strings(out)
		return out, nil
	}
	startDir := b.sourcePath
	if normPrefix != "" {
		startDir = filepath.Join(b.sourcePath, filepath.FromSlash(normPrefix))
	}
	info, err := os.Stat(startDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	if info.Mode().IsRegular() {
		return []string{normPrefix}, nil
	}
	var out []string
	err = filepath.WalkDir(startDir, func(p string, d fs.DirEntry, wErr error) error {
		if wErr != nil || d.IsDir() {
			return nil
		}
		rel, rErr := filepath.Rel(b.sourcePath, p)
		if rErr != nil {
			return nil
		}
		out = append(out, filepath.ToSlash(rel))
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Strings(out)
	return out, nil
}

// readBundledFile reads one bundled file, refusing anything above
// DefaultMaxBundleFileBytes so BuildZip never produces an archive its own
// Bundle.ReadFile would reject.
func readBundledFile(fullPath, rel string) ([]byte, error) {
	f, err := os.Open(fullPath)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	data, err := io.ReadAll(io.LimitReader(f, DefaultMaxBundleFileBytes+1))
	if err != nil {
		return nil, err
	}
	if int64(len(data)) > DefaultMaxBundleFileBytes {
		return nil, fmt.Errorf("%w: %s (> %d)", ErrEntryTooLarge, rel, DefaultMaxBundleFileBytes)
	}
	return data, nil
}

// lstatBundledRoot returns the Lstat info of rootEntry under srcAbs, or nil when
// it does not exist. Every ancestor directory below srcAbs is Lstat-ed too, so
// a symlinked parent such as .github cannot redirect the bundled root outside
// the source tree. srcAbs itself may legitimately be reached through a link.
func lstatBundledRoot(srcAbs, rootEntry string) (fs.FileInfo, error) {
	comps := strings.Split(rootEntry, "/")
	cur := srcAbs
	var info fs.FileInfo
	for i, comp := range comps {
		cur = filepath.Join(cur, comp)
		var err error
		if info, err = os.Lstat(cur); err != nil {
			if errors.Is(err, fs.ErrNotExist) {
				return nil, nil
			}
			return nil, fmt.Errorf("bundle: stat bundled root %s: %w", rootEntry, err)
		}
		if i == len(comps)-1 {
			break
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, fmt.Errorf("bundle: refusing symlink ancestor %s of bundled root %s", strings.Join(comps[:i+1], "/"), rootEntry)
		}
		if !info.IsDir() {
			return nil, nil
		}
	}
	return info, nil
}

// BuildResult summarizes a completed BuildZip operation.
type BuildResult struct {
	OutputPath string `json:"output_path"`
	FileCount  int    `json:"file_count"`
	TotalBytes int64  `json:"total_bytes"`
	SHA256     string `json:"sha256"`
}

// BuildZip packages GSD's templates, schemas, agents, skills, instructions, prompts,
// policies, and scripts from sourceRoot into a deterministic zip archive at outputZipPath.
func BuildZip(sourceRoot, outputZipPath string) (BuildResult, error) {
	outAbs, err := filepath.Abs(outputZipPath)
	if err != nil {
		return BuildResult{}, err
	}
	zipBytes, result, err := BuildZipBytes(sourceRoot, nil)
	if err != nil {
		return BuildResult{}, err
	}
	if err := os.MkdirAll(filepath.Dir(outAbs), 0o755); err != nil {
		return BuildResult{}, err
	}
	if err := os.WriteFile(outAbs, zipBytes, 0o644); err != nil {
		return BuildResult{}, err
	}
	result.OutputPath = outAbs
	return result, nil
}

// BuildZipBytes packages the source tree without writing it to disk. Replacements
// supply pending generated files at slash-separated bundle paths.
func BuildZipBytes(sourceRoot string, replacements map[string][]byte) ([]byte, BuildResult, error) {
	srcAbs, err := filepath.Abs(sourceRoot)
	if err != nil {
		return nil, BuildResult{}, err
	}
	var relFiles []string
	seen := make(map[string]bool)
	for _, rootEntry := range BundledRoots {
		full := filepath.Join(srcAbs, filepath.FromSlash(rootEntry))
		info, sErr := lstatBundledRoot(srcAbs, rootEntry)
		if sErr != nil {
			return nil, BuildResult{}, sErr
		}
		if info == nil {
			continue
		}
		if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return nil, BuildResult{}, fmt.Errorf("bundle: refusing symlink bundled root %s", rootEntry)
		}
		if info.Mode().IsRegular() {
			rel := normalizeRel(rootEntry)
			if rel != "" && !seen[rel] {
				seen[rel] = true
				relFiles = append(relFiles, rel)
			}
			continue
		}
		if info.IsDir() {
			walkErr := filepath.WalkDir(full, func(p string, d fs.DirEntry, wErr error) error {
				if wErr != nil {
					return wErr
				}
				if d.IsDir() {
					return nil
				}
				rel, rErr := filepath.Rel(srcAbs, p)
				if rErr != nil {
					return rErr
				}
				if !d.Type().IsRegular() {
					return fmt.Errorf("bundle: refusing non-regular file %s (%s)", filepath.ToSlash(rel), d.Type())
				}
				relSlash := normalizeRel(filepath.ToSlash(rel))
				if relSlash != "" && !seen[relSlash] {
					seen[relSlash] = true
					relFiles = append(relFiles, relSlash)
				}
				return nil
			})
			if walkErr != nil {
				return nil, BuildResult{}, walkErr
			}
			continue
		}
		return nil, BuildResult{}, fmt.Errorf("bundle: refusing non-regular bundled root %s (%s)", rootEntry, info.Mode().Type())
	}
	for rel := range replacements {
		if !fs.ValidPath(rel) || strings.Contains(rel, `\`) {
			return nil, BuildResult{}, fmt.Errorf("bundle: invalid replacement path %q", rel)
		}
		if seen[rel] {
			continue
		}
		for _, root := range BundledRoots {
			if rel == root || strings.HasPrefix(rel, root+"/") {
				relFiles = append(relFiles, rel)
				break
			}
		}
	}
	sort.Strings(relFiles)

	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	fixedTime := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	var totalBytes int64

	for _, rel := range relFiles {
		raw, replaced := replacements[rel]
		if !replaced {
			fullPath := filepath.Join(srcAbs, filepath.FromSlash(rel))
			var readErr error
			raw, readErr = readBundledFile(fullPath, rel)
			if readErr != nil {
				return nil, BuildResult{}, readErr
			}
		} else if int64(len(raw)) > DefaultMaxBundleFileBytes {
			return nil, BuildResult{}, fmt.Errorf("%w: %s (> %d)", ErrEntryTooLarge, rel, DefaultMaxBundleFileBytes)
		}
		// Unlike the other bundled inputs, README.md is not pinned to LF in Git.
		if rel == "README.md" {
			raw = bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
		}
		hdr := &zip.FileHeader{
			Name:     rel,
			Method:   zip.Deflate,
			Modified: fixedTime,
		}
		w, cErr := zw.CreateHeader(hdr)
		if cErr != nil {
			return nil, BuildResult{}, cErr
		}
		if _, wErr := w.Write(raw); wErr != nil {
			return nil, BuildResult{}, wErr
		}
		totalBytes += int64(len(raw))
	}
	if err := zw.Close(); err != nil {
		return nil, BuildResult{}, err
	}

	zipBytes := buf.Bytes()
	sum := sha256.Sum256(zipBytes)
	return zipBytes, BuildResult{
		FileCount:  len(relFiles),
		TotalBytes: totalBytes,
		SHA256:     hex.EncodeToString(sum[:]),
	}, nil
}
