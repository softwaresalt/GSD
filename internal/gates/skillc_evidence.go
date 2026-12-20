package gates

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path"
	"path/filepath"
	"regexp"
	"sort"
	"strings"

	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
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
var skillCHex64 = regexp.MustCompile(`^[0-9a-f]{64}$`)

const ownedPathTombstoneV1 = "GSD_OWNED_PATH_TOMBSTONE_V1"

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
		add(validateTaskReceipt(ctx, *opts.Candidate, opts))
		add(validateOwnedStatus(ctx, opts.Workspace, opts.OwnedPaths))
	case ModeTaskPersisted, ModePrePR:
		if opts.TaskID == "" {
			add(errors.New("task id is required"))
			break
		}
		path, err := safefs.ResolveContainedPath(opts.Workspace, filepath.FromSlash(".gsd/runtime/receipts/tasks/"+opts.TaskID+".json"))
		if err != nil {
			add(err)
			break
		}
		raw, _, err := safefs.ReadContainedReviewFile(opts.Workspace, filepath.FromSlash(".gsd/runtime/receipts/tasks/"+opts.TaskID+".json"), 1<<20)
		if err != nil {
			add(err)
			break
		}
		parsed := safefs.ParseBoundedJSON(raw, path, safefs.BoundedLimits{MaxBytes: 1 << 20, MaxDepth: 32})
		if parsed.Quarantine != nil {
			add(fmt.Errorf("receipt quarantined: %s", parsed.Quarantine.Reason))
			break
		}
		data, _ := json.Marshal(parsed.Value)
		var candidate CandidateTaskReceipt
		if err := json.Unmarshal(data, &candidate); err != nil {
			add(err)
		} else {
			add(validateTaskReceipt(ctx, candidate, opts))
		}
	default:
		add(fmt.Errorf("unknown SkillC mode %q", opts.Mode))
	}
	return result
}

func validateTaskReceipt(ctx context.Context, receipt CandidateTaskReceipt, opts SkillCEvidenceOptions) error {
	switch {
	case receipt.SchemaVersion != "1.0.0":
		return fmt.Errorf("receipt schema_version %q is unsupported", receipt.SchemaVersion)
	case receipt.ShipmentID == "":
		return errors.New("receipt shipment_id is missing")
	case receipt.TaskID == "":
		return errors.New("receipt task_id is missing")
	case !skillCHex40.MatchString(receipt.HeadSHA):
		return errors.New("receipt head_sha is not a lowercase 40-character commit")
	case !skillCHex64.MatchString(receipt.OwnedPathsDigest):
		return errors.New("receipt owned_paths_digest is not a lowercase 64-character digest")
	case !receipt.Passed:
		return errors.New("receipt did not pass")
	case !receipt.Executed:
		return errors.New("receipt lacks executed test evidence")
	}
	expected := []struct {
		name string
		want string
		got  string
	}{
		{"shipment_id", opts.ShipmentID, receipt.ShipmentID},
		{"task_id", opts.TaskID, receipt.TaskID},
		{"owned_paths_digest", opts.OwnedPathsDigest, receipt.OwnedPathsDigest},
	}
	for _, item := range expected {
		if item.want != "" && item.got != item.want {
			return fmt.Errorf("receipt %s %q does not match candidate %q", item.name, item.got, item.want)
		}
	}
	if opts.HeadSHA != "" {
		headsMatch := receipt.HeadSHA == opts.HeadSHA
		if !headsMatch && opts.Mode != ModeTaskFinishCandidate {
			ancestor, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
				Allowlist: []string{"git"}, Argv: []string{"git", "merge-base", "--is-ancestor", receipt.HeadSHA, opts.HeadSHA},
				Dir: opts.Workspace, Env: SanitizeSkillCGitEnv(), WorkspaceRoot: opts.Workspace,
			})
			headsMatch = err == nil && ancestor.ExitCode == 0
		}
		if !headsMatch {
			return fmt.Errorf("receipt head_sha %q does not match candidate ancestry %q", receipt.HeadSHA, opts.HeadSHA)
		}
	}
	return nil
}

func validateOwnedStatus(ctx context.Context, workspace string, owned []string) error {
	if len(owned) == 0 {
		return errors.New("owned paths are empty")
	}
	args := append([]string{"git", "status", "--porcelain", "--"}, owned...)
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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
	normalized := make(map[string]bool, len(owned))
	canonical := make([]string, 0, len(owned))
	for _, rel := range owned {
		if err := validateSkillCOwnedPath(rel); err != nil {
			return "", err
		}
		if !normalized[rel] {
			normalized[rel] = true
			canonical = append(canonical, rel)
		}
	}
	commit, err := resolveSkillCCommit(ctx, workspace, commitOrHEAD)
	if err != nil {
		return "", err
	}
	sort.Strings(canonical)
	projection := make([]map[string]string, 0, len(canonical))
	for _, rel := range canonical {
		objectID, exists, err := gitOwnedObjectID(ctx, workspace, commit, rel)
		if err != nil {
			return "", err
		}
		if !exists {
			projection = append(projection, map[string]string{"path": rel, "tombstone": ownedPathTombstoneV1})
			continue
		}
		if rel == filepath.ToSlash(".gsd/harness-manifest.yaml") {
			raw, err := gitBlob(ctx, workspace, commit, rel)
			if err != nil {
				return "", err
			}
			manifestEntry, err := scopedManifest(ctx, workspace, commit, raw, canonical)
			if err != nil {
				return "", err
			}
			encoded, _ := json.Marshal(manifestEntry)
			sum := sha256.Sum256(encoded)
			projection = append(projection, map[string]string{"path": rel, "sha256": hex.EncodeToString(sum[:])})
			continue
		}
		projection = append(projection, map[string]string{"path": rel, "object_id": objectID})
	}
	data, _ := json.Marshal(projection)
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:]), nil
}

func resolveSkillCCommit(ctx context.Context, workspace, commitOrHEAD string) (string, error) {
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"git"}, Argv: []string{"git", "rev-parse", "--verify", "--end-of-options", commitOrHEAD + "^{commit}"},
		Dir: workspace, Env: SanitizeSkillCGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return "", err
	}
	if result.ExitCode != 0 {
		return "", fmt.Errorf("resolve commit %q: %s", commitOrHEAD, strings.TrimSpace(string(result.Stderr)))
	}
	commit := strings.TrimSpace(string(result.Stdout))
	if !skillCHex40.MatchString(commit) {
		return "", fmt.Errorf("resolved commit is not 40-character lowercase hex: %q", commit)
	}
	return commit, nil
}

func validateSkillCOwnedPath(rel string) error {
	if rel == "" || path.IsAbs(rel) || filepath.IsAbs(rel) || strings.Contains(rel, `\`) ||
		rel != path.Clean(rel) || rel == "." || rel == ".." || strings.HasPrefix(rel, "../") || strings.Contains(rel, ":") {
		return fmt.Errorf("invalid owned path %q", rel)
	}
	return nil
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
	if err := validateSkillCOwnedPath(rel); err != nil {
		return nil, err
	}
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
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

func gitOwnedObjectID(ctx context.Context, workspace, commit, rel string) (string, bool, error) {
	result, err := procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
		Allowlist: []string{"git"},
		Argv:      []string{"git", "rev-parse", "--verify", "--end-of-options", commit + ":" + rel},
		Dir:       workspace, Env: SanitizeSkillCGitEnv(), WorkspaceRoot: workspace,
	})
	if err != nil {
		return "", false, err
	}
	if result.ExitCode != 0 {
		return "", false, nil
	}
	objectID := strings.TrimSpace(string(result.Stdout))
	if !skillCHex40.MatchString(objectID) && !skillCHex64.MatchString(objectID) {
		return "", false, fmt.Errorf("resolved %s object id is invalid: %q", rel, objectID)
	}
	return objectID, true, nil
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
