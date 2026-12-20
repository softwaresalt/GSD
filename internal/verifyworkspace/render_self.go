package verifyworkspace

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"runtime"
	"slices"
	"strings"

	"gopkg.in/yaml.v3"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/bundle"
	"github.com/softwaresalt/GSD/internal/safefs"
)

const (
	selfManifest = ".gsd/harness-manifest.yaml"
	selfConfig   = ".gsd/config.yaml"
	selfProfile  = ".gsd/workspace-profile.yaml"
	selfRegistry = ".gsd/backlog-registry.yaml"
	selfArchive  = ".bin/" + bundle.DefaultBundleFilename
)

// RenderSelfOptions controls whether to write the render and include the asset archive.
type RenderSelfOptions struct {
	Check    bool
	NoBundle bool
}

// RenderSelfReport lists workspace-relative paths written or found out of sync.
type RenderSelfReport struct {
	Changes []string `json:"changes"`
}

type selfWrite struct {
	rel, dest string
	data      []byte
	mode      fs.FileMode
}

// RenderSelf materializes a source checkout's manifest inventory. It validates
// all inputs and prepares every output before any write, then publishes changed
// files atomically one at a time, with the manifest last.
func RenderSelf(ctx context.Context, workspace string, opts RenderSelfOptions) (RenderSelfReport, error) {
	report := RenderSelfReport{Changes: []string{}}
	root, err := filepath.Abs(workspace)
	if err != nil {
		return report, err
	}
	root, err = filepath.EvalSymlinks(root)
	if err != nil {
		return report, fmt.Errorf("resolve workspace: %w", err)
	}
	manifestPath, err := resolveContainedRel(root, selfManifest)
	if err != nil {
		return report, err
	}
	raw, err := os.ReadFile(manifestPath)
	if err != nil {
		return report, fmt.Errorf("read %s: %w", selfManifest, err)
	}
	var doc yaml.Node
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return report, fmt.Errorf("parse %s: %w", selfManifest, err)
	}
	if len(doc.Content) != 1 || doc.Content[0].Kind != yaml.MappingNode {
		return report, fmt.Errorf("%s must be a YAML mapping", selfManifest)
	}
	mapping := doc.Content[0]
	var manifest map[string]any
	if err := mapping.Decode(&manifest); err != nil {
		return report, fmt.Errorf("decode %s: %w", selfManifest, err)
	}
	artifacts := selfYAMLField(mapping, "artifacts")
	if artifacts == nil || artifacts.Kind != yaml.SequenceNode || len(artifacts.Content) == 0 {
		return report, fmt.Errorf("%s requires a nonempty artifacts list", selfManifest)
	}

	config, configBytes, err := readSelfYAML(root, selfConfig)
	if err != nil {
		return report, err
	}
	profile, profileBytes, err := readSelfYAML(root, selfProfile)
	if err != nil {
		return report, err
	}
	registry, _, err := readSelfYAML(root, selfRegistry)
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return report, err
	}
	for _, sub := range []string{"templates", "schemas"} {
		dir, err := resolveContainedRel(root, sub)
		if err != nil {
			return report, err
		}
		if info, err := os.Stat(dir); err != nil || !info.IsDir() {
			return report, fmt.Errorf("render-self requires a checkout with a %s directory", sub)
		}
	}
	source, err := bundle.Open(root)
	if err != nil {
		return report, fmt.Errorf("open checkout sources: %w", err)
	}
	scope := LoadToolScopeContext(source)
	models, authoritative := config["model_routing"].(map[string]any)
	backlogCfg, _ := config["backlog"].(map[string]any)
	backlogitOwnsStorage := backlogCfg["tool"] == "backlogit" || registry["tool_name"] == "backlogit"
	overrides, _ := config["overrides"].(map[string]any)
	vars := deriveTemplateVariablesContext(ctx, root, manifest, config, profile, registry, authoritative)
	recorded, _ := manifest["variables_used"].(map[string]any)
	if recorded["DATE"] == nil {
		delete(vars, "DATE") // A new checkout must not stamp the current date into tracked outputs.
	}

	writes := make([]selfWrite, 0)
	stage := func(rel, dest string, data []byte) error {
		mode := fs.FileMode(0o644)
		info, err := os.Stat(dest)
		if err == nil {
			if !info.Mode().IsRegular() {
				return fmt.Errorf("%s is not a regular file", rel)
			}
			mode = info.Mode().Perm()
			current, err := os.ReadFile(dest)
			if err != nil {
				return fmt.Errorf("read %s: %w", rel, err)
			}
			if bytes.Equal(current, data) {
				return nil
			}
		} else if !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("stat %s: %w", rel, err)
		}
		writes = append(writes, selfWrite{rel, dest, data, mode})
		return nil
	}
	replacements := make(map[string][]byte)
	seen := make(map[string]bool)
	manifestChanged := setSelfDigest(mapping, "config_hash", configBytes)
	manifestChanged = setSelfDigest(mapping, "profile_hash", profileBytes) || manifestChanged
	for _, item := range artifacts.Content {
		if err := ctx.Err(); err != nil {
			return report, err
		}
		if item.Kind != yaml.MappingNode {
			return report, fmt.Errorf("%s artifacts must be mappings", selfManifest)
		}
		var artifact map[string]any
		if err := item.Decode(&artifact); err != nil {
			return report, fmt.Errorf("decode artifact: %w", err)
		}
		rel, _ := artifact["path"].(string)
		if !fs.ValidPath(rel) || rel == "." || strings.Contains(rel, `\`) {
			return report, fmt.Errorf("invalid artifact path %q", rel)
		}
		dest, err := resolveContainedRel(root, rel)
		if err != nil {
			return report, fmt.Errorf("artifact %s: %w", rel, err)
		}
		key := dest
		if runtime.GOOS == "windows" {
			key = strings.ToLower(key)
		}
		if seen[key] {
			return report, fmt.Errorf("duplicate artifact destination: %s", rel)
		}
		seen[key] = true
		if mode := artifact["mode"]; mode != nil && mode != "custom" {
			return report, fmt.Errorf("unsupported artifact mode for %s: %v", rel, mode)
		}
		src, sourceRel, mode := resolveSourceTemplate(root, root, artifact, source)
		if mode == "" || mode == "workspace" {
			installed, err := os.ReadFile(dest)
			if err != nil {
				return report, fmt.Errorf("read workspace-owned artifact %s: %w", rel, err)
			}
			manifestChanged = setSelfDigest(item, "checksum", installed) || manifestChanged
			continue
		}
		actualRel, err := filepath.Rel(root, dest)
		if err != nil {
			return report, fmt.Errorf("resolve output %s: %w", rel, err)
		}
		if backlogitOwnsStorage && (backlogroot.IsStoragePath(rel) || backlogroot.IsStoragePath(filepath.ToSlash(actualRel))) {
			return report, fmt.Errorf("render-self cannot generate Backlogit-owned artifact %s", rel)
		}
		if protectedSelfOutput(rel) || protectedSelfOutput(filepath.ToSlash(actualRel)) {
			return report, fmt.Errorf("refusing to render over workspace input %s", rel)
		}
		if !strings.HasPrefix(sourceRel, "templates/") {
			return report, fmt.Errorf("artifact %s source must be under templates/: %q", rel, sourceRel)
		}
		if err := validateTemplateRel(strings.TrimPrefix(sourceRel, "templates/")); err != nil {
			return report, fmt.Errorf("artifact %s: %w", rel, err)
		}
		template, err := source.ReadFile(sourceRel)
		if err != nil {
			return report, fmt.Errorf("read source %s for %s: %w", sourceRel, rel, err)
		}
		output := normalizeSelfLF(template)
		if mode == "template" {
			out, err := RenderTemplateWithToolScopes(src, string(output), composeArtifactVariables(vars, models, rel, authoritative, overrides), scope)
			if err != nil {
				return report, err
			}
			output = normalizeSelfLF([]byte(out))
			if unresolved := placeholderTokenRe.FindAllString(string(output), -1); len(unresolved) > 0 {
				slices.Sort(unresolved)
				return report, fmt.Errorf("%s -> %s: unresolved placeholders %s", sourceRel, rel, strings.Join(slices.Compact(unresolved), ", "))
			}
		}
		if err := stage(rel, dest, output); err != nil {
			return report, err
		}
		replacements[rel] = output
		manifestChanged = setSelfDigest(item, "checksum", output) || manifestChanged
	}

	if !opts.NoBundle {
		dest, err := resolveContainedRel(root, selfArchive)
		if err != nil {
			return report, err
		}
		archive, _, err := bundle.BuildZipBytes(root, replacements)
		if err != nil {
			return report, fmt.Errorf("build %s: %w", selfArchive, err)
		}
		if err := stage(selfArchive, dest, archive); err != nil {
			return report, err
		}
	}
	if manifestChanged {
		var buf bytes.Buffer
		enc := yaml.NewEncoder(&buf)
		enc.SetIndent(2)
		if err := enc.Encode(&doc); err != nil {
			return report, fmt.Errorf("encode %s: %w", selfManifest, err)
		}
		if err := enc.Close(); err != nil {
			return report, fmt.Errorf("finish encoding %s: %w", selfManifest, err)
		}
		if err := stage(selfManifest, manifestPath, buf.Bytes()); err != nil {
			return report, err
		}
	}
	for _, w := range writes {
		if !opts.Check {
			if err := ctx.Err(); err != nil {
				return report, err
			}
			if err := os.MkdirAll(filepath.Dir(w.dest), 0o755); err != nil {
				return report, fmt.Errorf("create parent for %s: %w", w.rel, err)
			}
			if err := safefs.AtomicWriteFile(w.dest, w.data, w.mode); err != nil {
				return report, fmt.Errorf("write %s: %w", w.rel, err)
			}
		}
		report.Changes = append(report.Changes, w.rel)
	}
	return report, nil
}

func protectedSelfOutput(rel string) bool {
	rel = strings.ToLower(rel)
	switch rel {
	case selfManifest, selfConfig, selfProfile, selfRegistry:
		return true
	}
	switch top, _, _ := strings.Cut(rel, "/"); top {
	case ".git", ".bin", "templates", "schemas":
		return true
	}
	return false
}

func readSelfYAML(root, rel string) (map[string]any, []byte, error) {
	p, err := resolveContainedRel(root, rel)
	if err != nil {
		return nil, nil, err
	}
	raw, err := os.ReadFile(p)
	if err != nil {
		return nil, nil, fmt.Errorf("read %s: %w", rel, err)
	}
	var data map[string]any
	if err := yaml.Unmarshal(raw, &data); err != nil {
		return nil, nil, fmt.Errorf("parse %s: %w", rel, err)
	}
	return data, raw, nil
}

func normalizeSelfLF(raw []byte) []byte {
	return bytes.ReplaceAll(raw, []byte("\r\n"), []byte("\n"))
}

func selfYAMLField(mapping *yaml.Node, key string) *yaml.Node {
	for i := 0; i < len(mapping.Content); i += 2 {
		if mapping.Content[i].Value == key {
			return mapping.Content[i+1]
		}
	}
	return nil
}

func setSelfDigest(mapping *yaml.Node, key string, raw []byte) bool {
	value := sha256Bytes(normalizeSelfLF(raw))
	if field := selfYAMLField(mapping, key); field != nil {
		if field.Tag == "!!str" && field.Value == value {
			return false
		}
		field.SetString(value)
	} else {
		mapping.Content = append(mapping.Content, &yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: key},
			&yaml.Node{Kind: yaml.ScalarNode, Tag: "!!str", Value: value})
	}
	return true
}
