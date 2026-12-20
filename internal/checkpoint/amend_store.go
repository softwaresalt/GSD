package checkpoint

import (
	"bytes"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/safefs"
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

// generationTargetFromDir derives the amendment target from the directory that
// holds a retained file, independent of the file's own name, so even a
// malformed retained filename marks the target's retained history as present.
func generationTargetFromDir(artifactPath string) (string, string, error) {
	for _, root := range backlogroot.CandidateNames {
		prefix := path.Join(amendmentDir, "generations", root) + "/"
		rel, ok := strings.CutPrefix(artifactPath, prefix)
		if !ok {
			continue
		}
		index := strings.LastIndexByte(rel, '/')
		if index < 1 {
			break
		}
		_, target, err := canonicalAmendmentTarget("archive/checkpoints/" + rel[:index])
		return target, rel[index+1:], err
	}
	return "", "", errors.New("retained amendment path is invalid")
}

func generationTargetFromPath(artifactPath string) (string, string, error) {
	target, name, err := generationTargetFromDir(artifactPath)
	if err != nil {
		return "", "", err
	}
	digest, ok := strings.CutSuffix(name, ".amendment.json")
	if !ok {
		return "", "", errors.New("retained amendment path is invalid")
	}
	if !validSHA256(digest) {
		return "", "", errors.New("retained amendment filename is not a canonical SHA-256")
	}
	return target, digest, nil
}

func resolveCheckpointStore(workspace string) (string, error) {
	root, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return "", err
	}
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), scanLimits.MaxBytes)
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
	configured := ""
	if config.Backlog.Tool == "backlogit" {
		configured = config.Backlog.Directory
	}
	established := configured
	var registry struct {
		Tool      string `yaml:"tool_name"`
		Directory string `yaml:"directory"`
	}
	raw, _, err = safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "backlog-registry.yaml"), scanLimits.MaxBytes)
	if err == nil {
		if err := yaml.Unmarshal(raw, &registry); err != nil {
			return "", fmt.Errorf("parse established checkpoint store registry: %w", err)
		}
		if registry.Tool == "backlogit" && registry.Directory != "" {
			if configured != "" && filepath.Clean(filepath.FromSlash(configured)) != filepath.Clean(filepath.FromSlash(registry.Directory)) {
				return "", fmt.Errorf("config backlog directory %q disagrees with registry backlog directory %q", configured, registry.Directory)
			}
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

// requireAmendmentHead verifies every retained generation file. Each must be
// named for a record in the verified history (the current head, the reached
// legacy record, or a chain predecessor) and must hold exactly that record's
// bytes, so a rolled-back or forked record cannot be mistaken for the head and
// a corrupt copy cannot hide behind a hash name.
func requireAmendmentHead(known map[string][]byte, retained []string, lookup amendmentLookup) error {
	for _, file := range retained {
		digest, named := strings.CutSuffix(path.Base(file), ".amendment.json")
		expected, ok := known[digest]
		if !named || !ok {
			return fmt.Errorf("retained amendment %s is not part of the current amendment history", path.Base(file))
		}
		data, exists, err := lookup(digest)
		if err != nil {
			return fmt.Errorf("read retained amendment %s: %w", path.Base(file), err)
		}
		if !exists || sha256Hex(data) != digest || !bytes.Equal(data, expected) {
			return fmt.Errorf("retained amendment %s is not byte-identical to the record it names", path.Base(file))
		}
	}
	return nil
}

// verifyAmendmentChain walks from current, treating a reached legacy record as
// the boundary of verifiable history. It returns the retained paths it read.
// retained lists every retained generation file for the target.
func verifyAmendmentChain(workspace, root, target string, current AmendmentRecord, currentBytes, legacy []byte, legacyExists bool, lookup amendmentLookup, retained []string) ([]string, error) {
	targetRel, _, err := canonicalAmendmentTarget(target)
	if err != nil {
		return nil, err
	}
	visited := map[string]bool{sha256Hex(currentBytes): true}
	known := map[string][]byte{sha256Hex(currentBytes): currentBytes}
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
		known[hash] = data
		predecessor, err := decodeAndValidateAmendment(workspace, target, data)
		if err != nil {
			return nil, fmt.Errorf("amendment predecessor %s is invalid: %w", hash, err)
		}
		if predecessor.TargetSHA256 != current.TargetSHA256 ||
			predecessor.TargetRecordType != current.TargetRecordType ||
			predecessor.SourceSchemaID != current.SourceSchemaID ||
			predecessor.TargetCompatibilityView != current.TargetCompatibilityView {
			return nil, fmt.Errorf("amendment predecessor %s is bound to a different target identity", hash)
		}
		if reachedLegacy {
			return guards, requireAmendmentHead(known, retained, lookup)
		}
		guards = append(guards, generationAmendmentPath(root, targetRel, hash))
		hash = predecessor.SupersedesAmendmentSHA256
	}
	if legacyExists {
		return nil, errors.New("current amendment does not reach the existing historical amendment")
	}
	return guards, requireAmendmentHead(known, retained, lookup)
}

// retainedAmendmentFiles returns every file Scan treats as retained history for
// a target: any non-directory entry with a .json extension, matched
// case-insensitively like collectScanArtifacts.
func retainedAmendmentFiles(workspace, root, targetRel string) ([]string, error) {
	dir := path.Join(amendmentDir, "generations", filepath.Base(root), targetRel)
	workspaceRoot, err := os.OpenRoot(workspace)
	if err != nil {
		return nil, err
	}
	defer func() { _ = workspaceRoot.Close() }()
	handle, err := workspaceRoot.Open(filepath.FromSlash(dir))
	if errors.Is(err, fs.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	defer func() { _ = handle.Close() }()
	entries, err := handle.ReadDir(-1)
	if err != nil {
		return nil, err
	}
	var files []string
	for _, entry := range entries {
		if !entry.IsDir() && strings.EqualFold(filepath.Ext(entry.Name()), ".json") {
			files = append(files, path.Join(dir, entry.Name()))
		}
	}
	return files, nil
}
