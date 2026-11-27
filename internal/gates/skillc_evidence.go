package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/ops"
	"gopkg.in/yaml.v3"
)

type SkillCEvidenceMode string

const (
	ModeTaskFinishCandidate SkillCEvidenceMode = "task_finish_candidate"
	ModeTaskPersisted       SkillCEvidenceMode = "task_persisted"
	ModePrePR               SkillCEvidenceMode = "pre_pr"
)

type CandidateTaskReceipt struct {
	SchemaVersion    string `json:"schema_version"`
	ShipmentID       string `json:"shipment_id"`
	TaskID           string `json:"task_id"`
	HeadSHA          string `json:"head_sha"`
	OwnedPathsDigest string `json:"owned_paths_digest"`
	DocsOnly         bool   `json:"docs_only,omitempty"`
	Passed           bool   `json:"passed"`
	Executed         bool   `json:"executed"`
}

type SkillCEvidenceOptions struct {
	Workspace        string
	Mode             SkillCEvidenceMode
	ShipmentID       string
	TaskID           string
	HeadSHA          string
	OwnedPaths       []string
	OwnedPathsDigest string
	Candidate        *CandidateTaskReceipt
	SkipRubberDuck   bool
	OperatorReason   string
}

type SkillCEvidenceResult struct {
	Passed bool     `json:"passed"`
	Errors []string `json:"errors,omitempty"`
}

var skillCHex40 = regexp.MustCompile(`^[0-9a-f]{40}$`)

func EvaluateSkillCEvidence(ctx context.Context, opts SkillCEvidenceOptions) SkillCEvidenceResult {
	result := SkillCEvidenceResult{Passed: true}
	add := func(err error) {
		if err != nil {
			result.Passed = false
			result.Errors = append(result.Errors, err.Error())
		}
	}
	if opts.Workspace == "" {
		opts.Workspace = "."
	}
	switch opts.Mode {
	case ModeTaskFinishCandidate:
		if opts.Candidate == nil {
			add(errors.New("candidate receipt is required"))
			break
		}
		if opts.Candidate.TaskID == "" || !opts.Candidate.Passed || (!opts.Candidate.DocsOnly && !opts.Candidate.Executed) {
			add(errors.New("candidate receipt is incomplete or failed"))
		}
		add(validateOwnedStatus(ctx, opts.Workspace, opts.OwnedPaths))
	case ModeTaskPersisted, ModePrePR:
		if opts.TaskID == "" {
			add(errors.New("task id is required"))
			break
		}
		path, err := ops.ResolveContainedPath(opts.Workspace, filepath.FromSlash(".gsd/runtime/receipts/tasks/"+opts.TaskID+".json"))
		if err != nil {
			add(err)
			break
		}
		raw, _, err := ops.ReadContainedReviewFile(opts.Workspace, filepath.FromSlash(".gsd/runtime/receipts/tasks/"+opts.TaskID+".json"), 1<<20)
		if err != nil {
			add(err)
			break
		}
		parsed := ops.ParseBoundedJSON(raw, path, ops.BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 32})
		if parsed.Quarantine != nil {
			add(fmt.Errorf("receipt quarantined: %s", parsed.Quarantine.Reason))
			break
		}
		data, _ := json.Marshal(parsed.Value)
		var candidate CandidateTaskReceipt
		if err := json.Unmarshal(data, &candidate); err != nil {
			add(err)
		} else if !candidate.Passed || (!candidate.DocsOnly && !candidate.Executed) {
			add(errors.New("persisted receipt did not pass"))
		}
	default:
		add(fmt.Errorf("unknown SkillC mode %q", opts.Mode))
	}
	return result
}

func validateOwnedStatus(ctx context.Context, workspace string, owned []string) error {
	if len(owned) == 0 {
		return errors.New("owned paths are empty")
	}
	args := append([]string{"git", "status", "--porcelain", "--"}, owned...)
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: args, Dir: workspace, Env: SanitizeSkillCGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return err
	}
	for _, line := range strings.Split(strings.TrimSpace(string(result.Stdout)), "\n") {
		if strings.TrimSpace(line) != "" {
			return fmt.Errorf("owned path is dirty: %s", line)
		}
	}
	return nil
}

func ComputeOwnedPathsDigest(ctx context.Context, workspace, commitOrHEAD string, owned []string) (string, error) {
	if commitOrHEAD == "" {
		commitOrHEAD = "HEAD"
	}
	if len(owned) == 0 {
		return "", errors.New("owned paths are empty")
	}
	canonical := append([]string(nil), owned...)
	sort.Strings(canonical)
	projection := make([]map[string]string, 0, len(canonical))
	manifestEntry := map[string]any{}
	for _, rel := range canonical {
		raw, err := gitBlob(ctx, workspace, commitOrHEAD, rel)
		if err != nil {
			return "", err
		}
		if rel == filepath.ToSlash(".gsd/harness-manifest.yaml") {
			manifestEntry, err = scopedManifest(ctx, workspace, commitOrHEAD, raw, canonical)
			if err != nil {
				return "", err
			}
			encoded, _ := json.Marshal(manifestEntry)
			sum := sha256.Sum256(encoded)
			projection = append(projection, map[string]string{"path": rel, "sha256": hex.EncodeToString(sum[:])})
			continue
		}
		sum := sha256.Sum256(raw)
		projection = append(projection, map[string]string{"path": rel, "sha256": hex.EncodeToString(sum[:])})
	}
	data, _ := json.Marshal(projection)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func scopedManifest(ctx context.Context, workspace, commit string, raw []byte, owned []string) (map[string]any, error) {
	var root map[string]any
	if err := yaml.Unmarshal(raw, &root); err != nil {
		return nil, err
	}
	ownedSet := map[string]bool{}
	for _, rel := range owned {
		ownedSet[filepath.ToSlash(rel)] = true
	}
	artifacts := []any{}
	if source, ok := root["artifacts"].([]any); ok {
		for _, artifact := range source {
			m, ok := artifact.(map[string]any)
			if !ok {
				continue
			}
			path, _ := m["path"].(string)
			if ownedSet[path] {
				artifacts = append(artifacts, m)
			}
		}
	}
	variables := map[string]any{}
	wanted := map[string]bool{}
	for _, rel := range owned {
		if !strings.HasSuffix(rel, ".tmpl") {
			continue
		}
		blob, err := gitBlob(ctx, workspace, commit, filepath.ToSlash(rel))
		if err == nil {
			matches := regexp.MustCompile(`{{([A-Z0-9_]+)}}`).FindAllSubmatch(blob, -1)
			for _, match := range matches {
				wanted[string(match[1])] = true
			}
		}
	}
	if source, ok := root["variables_used"].(map[string]any); ok {
		for key, value := range source {
			if wanted[key] {
				variables[key] = value
			}
		}
	}
	return map[string]any{"schema_version": root["schema_version"], "artifacts": artifacts, "variables_used": variables}, nil
}

func gitBlob(ctx context.Context, workspace, commit, rel string) ([]byte, error) {
	if rel == "" || filepath.IsAbs(rel) || strings.Contains(rel, `\`) {
		return nil, fmt.Errorf("invalid owned path %q", rel)
	}
	result, err := ops.ExecFixedArgv(ctx, ops.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "show", commit + ":" + rel},
		Dir: workspace, Env: SanitizeSkillCGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return nil, err
	}
	if result.ExitCode != 0 {
		return nil, fmt.Errorf("git show %s:%s: %s", commit, rel, strings.TrimSpace(string(result.Stderr)))
	}
	return result.Stdout, nil
}

func SanitizeSkillCGitEnv() []string {
	out := []string{}
	for _, item := range os.Environ() {
		name, _, _ := strings.Cut(item, "=")
		upper := strings.ToUpper(name)
		if strings.HasPrefix(upper, "GIT_") || upper == "GSD_SESSION_ID" || upper == "GSD_SESSION_ATTEMPT" {
			continue
		}
		out = append(out, item)
	}
	return out
}

func schemacontractsWave4(s string) bool {
	return s == "1.5.0" || s == "1.6.0"
}

var _ = skillCHex40
