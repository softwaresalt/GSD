package checkpoint

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
	"gopkg.in/yaml.v3"
)

const (
	amendmentDir       = ".gsd/checkpoints/amendments"
	legacyAmendmentDir = "archive/checkpoint-amendments"
)

func rootAmendmentDir(root string) string {
	return path.Join(amendmentDir, filepath.Base(root))
}

func amendmentStorePath(root, targetRel string) string {
	return path.Join(rootAmendmentDir(root), targetRel+".amendment.json")
}

func legacyAmendmentPath(targetRel string) string {
	return path.Join(legacyAmendmentDir, targetRel+".amendment.json")
}

func generationAmendmentPath(root, targetRel, hash string) string {
	return path.Join(amendmentDir, "generations", filepath.Base(root), targetRel, hash+".amendment.json")
}

func generationTargetFromPath(artifactPath string) (string, string, error) {
	for _, root := range backlogroot.CandidateNames {
		prefix := path.Join(amendmentDir, "generations", root) + "/"
		rel, ok := strings.CutPrefix(artifactPath, prefix)
		if !ok || !strings.HasSuffix(rel, ".amendment.json") {
			continue
		}
		rel = strings.TrimSuffix(rel, ".amendment.json")
		index := strings.LastIndexByte(rel, '/')
		if index < 1 {
			break
		}
		digest := rel[index+1:]
		if !validSHA256(digest) {
			return "", "", errors.New("retained amendment filename is not a canonical SHA-256")
		}
		_, target, err := canonicalAmendmentTarget("archive/checkpoints/" + rel[:index])
		return target, digest, err
	}
	return "", "", errors.New("retained amendment path is invalid")
}

func resolveCheckpointStore(workspace string) (string, error) {
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return "", err
	}
	raw, _, err := ops.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), scanLimits.MaxBytes)
	if err != nil && !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read established checkpoint store config: %w", err)
	}
	var config struct {
		Backlog struct {
			Tool      string `yaml:"tool"`
			Directory string `yaml:"directory"`
		} `yaml:"backlog"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return "", fmt.Errorf("parse established checkpoint store config: %w", err)
	}
	established := ""
	if config.Backlog.Tool == "backlogit" {
		established = config.Backlog.Directory
	}
	var registry struct {
		Tool      string `yaml:"tool_name"`
		Directory string `yaml:"directory"`
	}
	raw, _, err = ops.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "backlog-registry.yaml"), scanLimits.MaxBytes)
	if err == nil {
		if err := yaml.Unmarshal(raw, &registry); err != nil {
			return "", fmt.Errorf("parse established checkpoint store registry: %w", err)
		}
		if registry.Tool == "backlogit" && registry.Directory != "" {
			established = registry.Directory
		}
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("read established checkpoint store registry: %w", err)
	}
	if established != "" && filepath.Clean(filepath.FromSlash(established)) != filepath.Base(root) {
		return "", fmt.Errorf("resolved backlog root %q differs from the established root %q", filepath.Base(root), established)
	}
	return root, nil
}

func workspaceAmendmentPath(root, internal string) string {
	if strings.HasPrefix(internal, legacyAmendmentDir+"/") {
		return path.Join(filepath.Base(root), internal)
	}
	return internal
}

type amendmentLookup func(hash string) ([]byte, bool, error)

func amendmentGenerationLookup(workspace, root, targetRel string) amendmentLookup {
	return func(hash string) ([]byte, bool, error) {
		return readOptionalAmendment(workspace, generationAmendmentPath(root, targetRel, hash))
	}
}

// verifyAmendmentChain walks from current, treating a reached legacy record as
// the boundary of verifiable history. It returns the retained paths it read.
func verifyAmendmentChain(workspace, root, target string, current AmendmentRecord, currentBytes, legacy []byte, legacyExists bool, lookup amendmentLookup) ([]string, error) {
	targetRel, _, err := canonicalAmendmentTarget(target)
	if err != nil {
		return nil, err
	}
	visited := map[string]bool{sha256Hex(currentBytes): true}
	var guards []string
	legacyHash := ""
	if legacyExists {
		legacyHash = sha256Hex(legacy)
	}
	reachedLegacy := false
	for hash := current.SupersedesAmendmentSHA256; hash != ""; {
		if !validSHA256(hash) {
			return nil, errors.New("amendment supersession hash is not canonical")
		}
		if visited[hash] {
			return nil, errors.New("amendment supersession chain contains a cycle")
		}
		visited[hash] = true
		var data []byte
		var exists bool
		if legacyExists && hash == legacyHash {
			data, exists = legacy, true
			reachedLegacy = true
		} else {
			data, exists, err = lookup(hash)
			if err != nil {
				return nil, fmt.Errorf("read retained amendment %s: %w", hash, err)
			}
		}
		if !exists {
			return nil, fmt.Errorf("amendment predecessor %s is missing", hash)
		}
		if sha256Hex(data) != hash {
			return nil, fmt.Errorf("amendment predecessor %s changed", hash)
		}
		predecessor, err := decodeAndValidateAmendment(workspace, target, data)
		if err != nil {
			return nil, fmt.Errorf("amendment predecessor %s is invalid: %w", hash, err)
		}
		if reachedLegacy {
			return guards, nil
		}
		guards = append(guards, generationAmendmentPath(root, targetRel, hash))
		hash = predecessor.SupersedesAmendmentSHA256
	}
	if legacyExists {
		return nil, errors.New("current amendment does not reach the existing historical amendment")
	}
	return guards, nil
}

func retainAmendment(ctx context.Context, workspace, root, targetRel string, data []byte) error {
	rel := generationAmendmentPath(root, targetRel, sha256Hex(data))
	if err := inspectOutputPath(workspace, rel, true); err != nil {
		return err
	}
	_, err := ops.CASWriteWithBackoff(ctx, workspace, rel, ops.CASBackoffConfig{MaxReadBytes: scanLimits.MaxBytes}, func(pre ops.FilePreState) ([]byte, error) {
		if pre.Exists {
			if sha256Hex(pre.RawBytes) != sha256Hex(data) {
				return nil, errors.New("immutable retained amendment conflicts with existing bytes")
			}
			return nil, ops.ErrCASNoop
		}
		return data, nil
	})
	return err
}
