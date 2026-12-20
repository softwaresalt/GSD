package deploy

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"reflect"
	"runtime"
	"slices"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	backlogitMinimumVersion  = "1.13.0"
	backlogitDefaultTag      = "v1.13.0"
	backlogitApprovalDirName = ".backlogit-approvals"
)

func compiledBacklogitDistribution() *RuntimeDistribution {
	return &RuntimeDistribution{
		Repo:                "softwaresalt/backlogit",
		BinaryName:          "backlogit",
		MinSupportedVersion: backlogitMinimumVersion,
		BaselineTag:         backlogitDefaultTag,
		ArchiveFormat:       "raw",
		AssetPatterns: map[string][]string{
			"darwin/amd64":  {"backlogit-darwin-amd64"},
			"darwin/arm64":  {"backlogit-darwin-arm64"},
			"linux/amd64":   {"backlogit-linux-amd64"},
			"linux/arm64":   {"backlogit-linux-arm64"},
			"windows/amd64": {"backlogit-windows-amd64.exe"},
			"windows/arm64": {"backlogit-windows-arm64.exe"},
		},
		BaselineSHA256: map[string]string{
			"backlogit-darwin-amd64":      "bdd5503fa5ed320f703938118b1d84a74cc0049aa44d8195bee942f631150bab",
			"backlogit-darwin-arm64":      "e2de482fe4e2bd88d50a41a397221ef1eee0edc84b9d4e8a0936b95baf31a5e8",
			"backlogit-linux-amd64":       "b79c9e5fa7eaf0ab1d74b4bef1fc902c21cbf4333cf45d0e043151388dc2f6c9",
			"backlogit-linux-arm64":       "48a36e172c3aaa907a870ce912fd846d0ac16bb0d157eaa5073667743a659878",
			"backlogit-windows-amd64.exe": "62804242796d3bd7965794218d30bacbb8906b6ed61783c24aa14aa814d969d0",
			"backlogit-windows-arm64.exe": "b340d59f0d188daa67d1370979154d36c7f5dbaf35a1b48cbdd3700a1f133209",
		},
	}
}

func validateBacklogitDistribution(dist RuntimeDistribution) error {
	if !reflect.DeepEqual(dist, *compiledBacklogitDistribution()) {
		return errors.New("frozen Backlogit distribution differs from the compiled trust catalog")
	}
	return nil
}

// Recognize the immediately preceding published release only for migration,
// never for acquisition or retention.
var backlogitLegacySHA = map[string]string{
	"backlogit-darwin-amd64":      "a29013b7cd22be4295ee844c1c857193d54d833faee8be34bde7b91619d39653",
	"backlogit-darwin-arm64":      "94935d8bb95187091916a68f57830055116616a5a556fa8ad0bd4d9d95938821",
	"backlogit-linux-amd64":       "5f44dcd6dd130e70c4ea8f617848ec5e67e7d27e337e8d29e19bf8c49da6188f",
	"backlogit-linux-arm64":       "805bc1524b4573e4d57b98de6bf9b1ac12e5d4f4cba19603a56e27d71b8ab384",
	"backlogit-windows-amd64.exe": "7564066ef3415f6bd85f66f8aa9ab123b6ad52d2fd08e627d92288cf5d58f462",
	"backlogit-windows-arm64.exe": "3a24ad7c030c7be472d1b903fa1ab4c04f6c7f74db65afd692e6c912d9e54699",
}

type backlogitApproval struct {
	Tag    string `json:"tag"`
	Asset  string `json:"asset"`
	SHA256 string `json:"sha256"`
}

func newBacklogitApproval(tag, asset, digest string) (backlogitApproval, error) {
	if !strings.HasPrefix(tag, "v") || !bundle.IsValidSemver(tag) ||
		bundle.CompareSemver(tag, backlogitMinimumVersion) <= 0 || bundle.CompareSemver(tag, backlogitDefaultTag) <= 0 ||
		!isValidSHA256Hex(digest) {
		return backlogitApproval{}, fmt.Errorf("approval for Backlogit requires a release tag above %s and a trusted 64-digit platform SHA-256", backlogitDefaultTag)
	}
	return backlogitApproval{Tag: tag, Asset: asset, SHA256: strings.ToLower(digest)}, nil
}

func resolveBacklogitApproval(opts InstallOptions, selected []string) (backlogitApproval, error) {
	tag := strings.TrimSpace(opts.BacklogitReleaseTag)
	digest := strings.TrimSpace(opts.BacklogitSHA256)
	if tag == "" && digest == "" {
		return backlogitApproval{}, nil
	}
	if opts.SkipPackBinaries || !slices.Contains(selected, "backlogit") {
		return backlogitApproval{}, errors.New("release approval requires Backlogit provisioning to be selected and not skipped")
	}
	return newBacklogitApproval(tag, "", digest)
}

func backlogitApprovalPath(digest string) string {
	return filepath.Join(".bin", backlogitApprovalDirName, digest+".json")
}

func requireUntrackedBacklogitPath(ctx context.Context, workspace, rel string) error {
	tracked, err := gitTracksPackCandidate(ctx, workspace, rel)
	if err != nil {
		return err
	}
	if tracked {
		return fmt.Errorf("tracked-binary refused: %s", rel)
	}
	return nil
}

func readBacklogitApproval(ctx context.Context, workspace, asset, digest string) (backlogitApproval, error) {
	rel := backlogitApprovalPath(digest)
	file, found, err := safePackCandidate(workspace, rel)
	if err != nil || !found {
		return backlogitApproval{}, err
	}
	if err := requireUntrackedBacklogitPath(ctx, workspace, rel); err != nil {
		return backlogitApproval{}, err
	}
	f, err := os.Open(file)
	if err != nil {
		return backlogitApproval{}, err
	}
	defer func() { _ = f.Close() }()
	const maxApprovalSize = 1024
	raw, err := io.ReadAll(io.LimitReader(f, maxApprovalSize+1))
	if err != nil {
		return backlogitApproval{}, err
	}
	var approval backlogitApproval
	if len(raw) > maxApprovalSize || json.Unmarshal(raw, &approval) != nil {
		return backlogitApproval{}, errors.New("invalid workspace Backlogit approval")
	}
	validated, err := newBacklogitApproval(approval.Tag, asset, digest)
	if err != nil || approval != validated {
		return backlogitApproval{}, errors.New("workspace Backlogit approval does not match the installed platform asset and digest")
	}
	return approval, nil
}

func saveBacklogitApproval(ctx context.Context, workspace string, approval backlogitApproval) error {
	if err := ctx.Err(); err != nil {
		return err
	}
	prior, err := readBacklogitApproval(ctx, workspace, approval.Asset, approval.SHA256)
	if err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	if prior == approval {
		return nil
	}
	if prior.Tag != "" {
		return fmt.Errorf("asset digest is already approved for Backlogit %s", prior.Tag)
	}
	rel := backlogitApprovalPath(approval.SHA256)
	if err := requireUntrackedBacklogitPath(ctx, workspace, rel); err != nil {
		return err
	}
	if err := ctx.Err(); err != nil {
		return err
	}
	file := filepath.Join(workspace, rel)
	if err := os.MkdirAll(filepath.Dir(file), 0o755); err != nil {
		return err
	}
	raw, err := json.Marshal(approval)
	if err != nil {
		return err
	}
	return safefs.AtomicWriteFile(file, append(raw, '\n'), 0o600)
}

func verifyBacklogitVersion(ctx context.Context, workspace, file, tag string) error {
	if err := ValidateExecutableHeader(file, runtime.GOOS); err != nil {
		return fmt.Errorf("validate Backlogit executable: %w", err)
	}
	result, err := runPackVersionProbe(ctx, workspace, file, 10*time.Second, "version", "--no-update-check", "--format", "json")
	if err != nil {
		return fmt.Errorf("probe Backlogit version: %w", err)
	}
	if result.ExitCode != 0 {
		return fmt.Errorf("version probe for Backlogit exited %d: %s", result.ExitCode, strings.TrimSpace(string(result.Stderr)))
	}
	var identity struct {
		Version string `json:"version"`
		Current string `json:"current"`
	}
	if err := json.Unmarshal(result.Stdout, &identity); err != nil {
		return fmt.Errorf("decode Backlogit version: %w", err)
	}
	if identity.Version == "" {
		identity.Version = identity.Current
	}
	if bundle.NormalizeSemver(identity.Version) != bundle.NormalizeSemver(tag) {
		return fmt.Errorf("reported version for Backlogit is %q, want %s", identity.Version, tag)
	}
	return nil
}

func provisionBacklogit(ctx context.Context, workspace, binDir, stagingRoot string, opts InstallOptions, approval backlogitApproval) (ProvisionedBinaryReport, error) {
	dist := compiledBacklogitDistribution()
	if opts.planned != nil {
		frozen, ok := opts.planned.RuntimeDistribution["backlogit"]
		if !ok {
			return ProvisionedBinaryReport{}, errors.New("bootstrap plan is missing frozen Backlogit distribution")
		}
		if err := validateBacklogitDistribution(frozen); err != nil {
			return ProvisionedBinaryReport{}, err
		}
		dist = &frozen
	}
	baseline := synthesizePackRelease(opts, dist)
	asset, err := selectPackAsset(baseline, dist)
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	defaultSHA := dist.BaselineSHA256[asset.Name]
	if !isValidSHA256Hex(defaultSHA) {
		return ProvisionedBinaryReport{}, fmt.Errorf("%w: no compiled Backlogit SHA-256 for %s", ErrChecksumManifestMissing, asset.Name)
	}
	approval.Asset = asset.Name
	target := filepath.Join(binDir, platformPackExecutableName(dist.BinaryName))
	for _, name := range []string{filepath.Base(target), filepath.Base(target) + ".old"} {
		if err := requireUntrackedBacklogitPath(ctx, workspace, filepath.Join(".bin", name)); err != nil {
			return ProvisionedBinaryReport{}, err
		}
	}
	if _, err := os.Lstat(target); errors.Is(err, os.ErrNotExist) {
		backup := target + ".old"
		if _, err := os.Lstat(backup); err == nil {
			return ProvisionedBinaryReport{}, fmt.Errorf("orphaned Backlogit backup at %s; resolve it before provisioning", backup)
		} else if !errors.Is(err, os.ErrNotExist) {
			return ProvisionedBinaryReport{}, fmt.Errorf("inspect Backlogit backup: %w", err)
		}
	} else if err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("inspect Backlogit target: %w", err)
	}
	existing, present, err := findContainedPackBinaryContext(ctx, workspace, dist)
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	var current backlogitApproval
	if present {
		sum, err := sha256FileHex(existing)
		if err != nil {
			return ProvisionedBinaryReport{}, fmt.Errorf("hash installed Backlogit: %w", err)
		}
		if err := ctx.Err(); err != nil {
			return ProvisionedBinaryReport{}, err
		}
		switch sum {
		case defaultSHA:
			current = backlogitApproval{Tag: backlogitDefaultTag, Asset: asset.Name, SHA256: sum}
		case backlogitLegacySHA[asset.Name]:
			current = backlogitApproval{Tag: "v1.12.0", Asset: asset.Name, SHA256: sum}
		default:
			current, err = readBacklogitApproval(ctx, workspace, asset.Name, sum)
			if err != nil {
				return ProvisionedBinaryReport{}, fmt.Errorf("read workspace Backlogit approval: %w", err)
			}
			if current.Tag == "" {
				return ProvisionedBinaryReport{}, fmt.Errorf("unapproved Backlogit at %s (SHA-256 %s); remove or manage it explicitly with --skip-pack-binaries", existing, sum)
			}
		}
		if approval.Tag != "" && current != approval && bundle.CompareSemver(approval.Tag, current.Tag) <= 0 {
			return ProvisionedBinaryReport{}, fmt.Errorf("refusing to replace Backlogit %s with non-higher release %s", current.Tag, approval.Tag)
		}
	}

	if present && (current == approval || (approval.Tag == "" && bundle.CompareSemver(current.Tag, backlogitMinimumVersion) >= 0)) {
		if existing == target {
			if err := verifyBacklogitVersion(ctx, workspace, existing, current.Tag); err != nil {
				return ProvisionedBinaryReport{}, err
			}
			if err := ctx.Err(); err != nil {
				return ProvisionedBinaryReport{}, err
			}
			return ProvisionedBinaryReport{
				Pack: "backlogit", BinaryPath: target, Version: bundle.NormalizeSemver(current.Tag), Action: "retain-present",
			}, nil
		}
		return stageBacklogit(ctx, workspace, binDir, stagingRoot, opts, current, asset, existing, "adopt-retained", false)
	}
	if opts.Offline {
		return ProvisionedBinaryReport{}, fmt.Errorf("offline capability-pack acquisition refused for backlogit (minimum %s, installed %q)", backlogitMinimumVersion, current.Tag)
	}
	candidate := backlogitApproval{Tag: backlogitDefaultTag, Asset: asset.Name, SHA256: defaultSHA}
	if approval.Tag != "" {
		var release packRelease
		status, err := readPackJSON(ctx, packAPIBase(opts, dist.Repo)+"/tags/"+url.PathEscape(approval.Tag), opts, &release)
		if err != nil {
			return ProvisionedBinaryReport{}, fmt.Errorf("read approved Backlogit release %s: %w", approval.Tag, err)
		}
		if status != http.StatusOK || release.TagName != approval.Tag {
			return ProvisionedBinaryReport{}, fmt.Errorf("approved Backlogit release %s not verified (HTTP %d, tag %q)", approval.Tag, status, release.TagName)
		}
		asset, err = selectPackAsset(release, dist)
		if err != nil {
			return ProvisionedBinaryReport{}, err
		}
		digest, err := parsePackDigest(asset.Digest)
		if err != nil {
			return ProvisionedBinaryReport{}, err
		}
		if digest != "" && digest != approval.SHA256 {
			return ProvisionedBinaryReport{}, fmt.Errorf("%w: approved digest disagrees with Backlogit release %s", ErrChecksumMismatch, approval.Tag)
		}
		candidate = approval
	}
	action := "installed"
	if present {
		action = "upgraded"
	}
	return stageBacklogit(ctx, workspace, binDir, stagingRoot, opts, candidate, asset, "", action, approval.Tag != "")
}

func stageBacklogit(ctx context.Context, workspace, binDir, stagingRoot string, opts InstallOptions, candidate backlogitApproval, asset packReleaseAsset, adopt, action string, persistApproval bool) (ProvisionedBinaryReport, error) {
	if err := ctx.Err(); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	stageDir, err := os.MkdirTemp(stagingRoot, "backlogit-")
	if err != nil {
		return ProvisionedBinaryReport{}, err
	}
	defer func() { _ = os.RemoveAll(stageDir) }()
	stage := filepath.Join(stageDir, candidate.Asset)
	if adopt != "" {
		err = copyFile(adopt, stage, 0o755)
	} else {
		_, err = downloadPackAsset(ctx, opts, asset.BrowserDownloadURL, stage)
	}
	if err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("stage Backlogit %s: %w", candidate.Tag, err)
	}
	got, err := sha256FileHex(stage)
	if err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("hash staged Backlogit: %w", err)
	}
	if err := ctx.Err(); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if got != candidate.SHA256 {
		return ProvisionedBinaryReport{}, fmt.Errorf("%w: Backlogit %s %s (got %s, want %s)", ErrChecksumMismatch, candidate.Tag, candidate.Asset, got, candidate.SHA256)
	}
	if err := os.Chmod(stage, 0o755); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if err := verifyBacklogitVersion(ctx, workspace, stage, candidate.Tag); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if err := ctx.Err(); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	if persistApproval {
		// Record the operator's authorization before the new executable can
		// appear at the managed path.
		if err := saveBacklogitApproval(ctx, workspace, candidate); err != nil {
			return ProvisionedBinaryReport{}, fmt.Errorf("persist Backlogit approval: %w", err)
		}
	}
	if err := ctx.Err(); err != nil {
		return ProvisionedBinaryReport{}, err
	}
	replaced, err := ActivateSidecarBinaryLocked(binDir, "backlogit", stage)
	if err != nil {
		return ProvisionedBinaryReport{}, fmt.Errorf("activate Backlogit %s: %w", candidate.Tag, err)
	}
	return ProvisionedBinaryReport{
		Pack: "backlogit", BinaryPath: filepath.Join(binDir, platformPackExecutableName("backlogit")),
		Version: bundle.NormalizeSemver(candidate.Tag), Action: action,
		Source: "softwaresalt/backlogit@" + candidate.Tag, RestartRequired: replaced,
	}, nil
}
