package workflow

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/outputshape"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/toon"
)

type workflowTaskReceipt struct {
	SchemaVersion        string `json:"schema_version"`
	ShipmentID           string `json:"shipment_id"`
	TaskID               string `json:"task_id"`
	HeadSHA              string `json:"head_sha"`
	CodeTreeOID          string `json:"code_tree_oid,omitempty"`
	OwnedPathsDigest     string `json:"owned_paths_digest"`
	DocsOnly             bool   `json:"docs_only"`
	Passed               bool   `json:"passed"`
	Executed             bool   `json:"executed"`
	CreatedAtUTC         string `json:"created_at_utc"`
	Runner               string `json:"canonical_runner,omitempty"`
	ExecutionFingerprint string `json:"execution_fingerprint,omitempty"`
	ShaperTokensSaved    int    `json:"shaper_tokens_saved,omitempty"`
	ToonTokensSaved      int    `json:"toon_tokens_saved,omitempty"`
}

type workflowRubberDuckReceipt struct {
	SchemaVersion    string `json:"schema_version"`
	ShipmentID       string `json:"shipment_id"`
	TaskID           string `json:"task_id"`
	HeadSHA          string `json:"head_sha"`
	CodeTreeOID      string `json:"code_tree_oid,omitempty"`
	OwnedPathsDigest string `json:"owned_paths_digest"`
	Verdict          string `json:"verdict"`
	P0               int    `json:"p0"`
	P1               int    `json:"p1"`
	CreatedAtUTC     string `json:"created_at_utc"`
}

type workflowPrePRReceipt struct {
	SchemaVersion         string                          `json:"schema_version"`
	ShipmentID            string                          `json:"shipment_id"`
	HeadSHA               string                          `json:"head_sha"`
	CandidateTree         string                          `json:"candidate_tree_sha"`
	CodeTreeOID           string                          `json:"code_tree_oid,omitempty"`
	CodeTreeDigest        string                          `json:"code_tree_digest,omitempty"`
	MergeBaseSHA          string                          `json:"merge_base_sha,omitempty"`
	CanonicalRunner       string                          `json:"canonical_runner"`
	LinuxCIMode           string                          `json:"linux_ci_mode,omitempty"`
	LinuxCIStatus         string                          `json:"linux_ci_status,omitempty"`
	LinuxBackend          string                          `json:"linux_backend,omitempty"`
	SkippedRubber         bool                            `json:"skipped_rubber_duck_check,omitempty"`
	OSArchToolFingerprint string                          `json:"os_arch_tool_fingerprint,omitempty"`
	TaskIDs               []string                        `json:"task_ids"`
	Passed                bool                            `json:"passed"`
	CreatedAtUTC          string                          `json:"created_at_utc"`
	ShaperTokensSaved     int                             `json:"shaper_tokens_saved,omitempty"`
	ToonTokensSaved       int                             `json:"toon_tokens_saved,omitempty"`
	ZeroEdgeRecoveries    []workflowZeroEdgeFlakeRecovery `json:"zero_edge_flake_recoveries,omitempty"`
	DeferredStashID       string                          `json:"deferred_flake_stash_id,omitempty"`
	DeferredStashLineSHA  string                          `json:"deferred_flake_stash_line_sha256,omitempty"`
	DeferredStashFeature  string                          `json:"deferred_flake_stash_feature_id,omitempty"`
	ResidualRiskCitation  string                          `json:"residual_risk_citation,omitempty"`
	HostGoTestFlags       []string                        `json:"host_go_test_flags,omitempty"`
}

type workflowPrePRReuseIdentity struct {
	ShipmentID            string
	CandidateHeadSHA      string
	CandidateTreeSHA      string
	CodeTreeOID           string
	CodeTreeDigest        string
	MergeBaseSHA          string
	CanonicalRunner       string
	LinuxCIMode           string
	LinuxCIStatus         string
	SkippedRubber         bool
	OSArchToolFingerprint string
}

func workflowTaskReceipts(workspace string) ([]*os.Root, error) {
	paths := []string{
		filepath.Join(workspace, ".gsd", "runtime", "task-digests"),
		filepath.Join(workspace, ".gsd", "runtime", "receipts"),
	}
	roots := make([]*os.Root, 0, len(paths))
	for _, p := range paths {
		if err := os.MkdirAll(p, 0o700); err != nil {
			for _, r := range roots {
				_ = r.Close()
			}
			return nil, err
		}
		root, err := os.OpenRoot(p)
		if err != nil {
			for _, r := range roots {
				_ = r.Close()
			}
			return nil, err
		}
		roots = append(roots, root)
	}
	return roots, nil
}

func writeWorkflowTaskArtifacts(workspace, taskID string, digest any, receipt workflowTaskReceipt) error {
	roots, err := workflowTaskReceipts(workspace)
	if err != nil {
		return err
	}
	for _, root := range roots {
		defer func(r *os.Root) { _ = r.Close() }(root)
	}
	encoded, _, err := toon.EncodeAdaptive(digest)
	if err != nil {
		return err
	}
	if outputshape.EstimateTokens(string(encoded)) > workflowDigestTokens {
		m := map[string]any{
			"schema_version": "1.0.0", "shipment_id": receipt.ShipmentID, "task_id": receipt.TaskID,
			"head_sha": receipt.HeadSHA, "owned_paths_digest": receipt.OwnedPathsDigest,
			"passed": receipt.Passed, "docs_only": receipt.DocsOnly,
		}
		encoded, _, err = toon.EncodeAdaptive(m)
		if err != nil {
			return err
		}
	}
	if outputshape.EstimateTokens(string(encoded)) > workflowDigestTokens {
		return fmt.Errorf("task digest exceeds %d-token budget", workflowDigestTokens)
	}
	if _, err := toon.DecodeAdaptive(encoded); err != nil {
		return fmt.Errorf("verify task digest: %w", err)
	}
	digestPath := filepath.Join(workspace, ".gsd", "runtime", "task-digests", taskID+".toon")
	if err := safefs.AtomicWriteFile(digestPath, append(encoded, '\n'), 0o600); err != nil {
		return err
	}
	return writeWorkflowJSON(workspace, filepath.Join(".gsd", "runtime", "receipts", "tasks", taskID+".json"), receipt)
}

func writeWorkflowJSON(workspace, rel string, value any) error {
	raw, err := json.MarshalIndent(value, "", "  ")
	if err != nil {
		return err
	}
	raw = append(raw, '\n')
	resolved, err := safefs.ResolveContainedPath(workspace, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
		return err
	}
	return safefs.AtomicWriteFile(resolved, raw, 0o600)
}

func readWorkflowJSON(workspace, rel string, value any) error {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, rel, workflowReadLimit)
	if err != nil {
		return err
	}
	if !utf8.Valid(raw) {
		return errors.New("receipt is not valid UTF-8")
	}
	return json.Unmarshal(raw, value)
}

func readWorkflowBoundedReceiptJSON(workspace, rel string, value any) error {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, rel, workflowReceiptMaxBytes)
	if err != nil {
		return err
	}
	parsed := safefs.ParseBoundedJSON(
		raw,
		rel,
		safefs.BoundedLimits{
			MaxBytes: workflowReceiptMaxBytes,
			MaxDepth: workflowReceiptMaxDepth,
		},
	)
	if parsed.Quarantine != nil {
		return fmt.Errorf(
			"receipt JSON quarantined (%s): %s",
			parsed.Quarantine.Reason,
			parsed.Quarantine.Detail,
		)
	}
	canonical, err := json.Marshal(parsed.Value)
	if err != nil {
		return fmt.Errorf("encode validated receipt JSON: %w", err)
	}
	if err := json.Unmarshal(canonical, value); err != nil {
		return fmt.Errorf("decode validated receipt JSON: %w", err)
	}
	return nil
}

func AppendJSONL(workspace, rel string, value any) error {
	raw, err := json.Marshal(value)
	if err != nil {
		return err
	}
	resolved, err := safefs.ResolveContainedPath(workspace, rel)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Dir(resolved), 0o700); err != nil {
		return err
	}
	root, err := os.OpenRoot(filepath.Dir(resolved))
	if err != nil {
		return err
	}
	defer func() { _ = root.Close() }()
	file, err := root.OpenFile(filepath.Base(resolved), os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o600)
	if err != nil {
		return err
	}
	if err := safefs.InspectRegularSingleLinkFile(file); err != nil {
		_ = file.Close()
		return err
	}
	_, writeErr := file.Write(append(raw, '\n'))
	syncErr := file.Sync()
	closeErr := file.Close()
	if writeErr != nil {
		return writeErr
	}
	if syncErr != nil {
		return syncErr
	}
	return closeErr
}
