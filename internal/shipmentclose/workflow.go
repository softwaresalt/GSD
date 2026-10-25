package shipmentclose

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/gates"
)

var sha40Re = regexp.MustCompile(`^[0-9a-f]{40}$`)

// ValidateTimeout validates that timeout is within [30, 3600] seconds.
func ValidateTimeout(timeout int) (int, error) {
	if timeout < 30 || timeout > 3600 {
		return 0, &PersistError{
			ExitCode: ExitInput,
			Message:  fmt.Sprintf("--timeout must be between 30 and 3600 seconds (got %d)", timeout),
		}
	}
	return timeout, nil
}

// ResolvedBinary describes the resolved backlogit executable and its SHA-256 digest.
type ResolvedBinary struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// ResolveBacklogitBinaryFunc is an injectable seam for locating the backlogit binary.
var ResolveBacklogitBinaryFunc = resolveBacklogitBinaryDefault

func resolveBacklogitBinaryDefault(workspaceRoot string) (ResolvedBinary, error) {
	exeName := os.Getenv("GSD_BACKLOGIT_BIN")
	if exeName == "" {
		exeName = "backlogit"
	}
	found, err := exec.LookPath(exeName)
	if err != nil {
		return ResolvedBinary{}, &PersistError{
			ExitCode: ExitInput,
			Message:  fmt.Sprintf("backlogit executable %q not found on PATH", exeName),
		}
	}
	abs, err := filepath.Abs(found)
	if err != nil {
		abs = found
	}
	raw, err := os.ReadFile(abs)
	if err != nil {
		return ResolvedBinary{}, &PersistError{
			ExitCode: ExitInput,
			Message:  fmt.Sprintf("cannot read backlogit binary %q: %v", abs, err),
		}
	}
	sum := sha256.Sum256(raw)
	return ResolvedBinary{
		Path:   abs,
		SHA256: hex.EncodeToString(sum[:]),
	}, nil
}

// CascadeCloseOutcome holds the structured outcome of any cascade-close mode.
type CascadeCloseOutcome struct {
	ExitCode             int      `json:"exit_code"`
	Message              string   `json:"message"`
	EvidencePath         *string  `json:"evidence_path"`
	JournalPath          *string  `json:"journal_path"`
	PhaseWritten         *string  `json:"phase_written"`
	ClassifierVerdict    *string  `json:"classifier_verdict"`
	EngineVerdict        *string  `json:"engine_verdict"`
	SelectedClosePath    *string  `json:"selected_close_path"`
	PostconditionVerdict *string  `json:"postcondition_verdict"`
	OutcomeSource        *string  `json:"outcome_source"`
	RecoveryAvailable    *bool    `json:"recovery_available"`
	DryRun               bool     `json:"dry_run"`
	Recovered            bool     `json:"recovered"`
	RecoveryMode         *string  `json:"recovery_mode"`
	Action               *string  `json:"action"`
	Notes                []string `json:"notes"`
	Failures             []string `json:"failures"`
}

func strPtr(s string) *string { return &s }
func boolPtr(b bool) *bool    { return &b }

func validateCascadeIdentifiers(shipmentID, featureID, sha string, requireSHA bool) error {
	if _, err := gates.ValidateClosureID(shipmentID, "shipment_id"); err != nil {
		return err
	}
	if _, err := gates.ValidateClosureID(featureID, "feature_id"); err != nil {
		return err
	}
	if requireSHA && !sha40Re.MatchString(sha) {
		return fmt.Errorf("--sha must be 40 lowercase hex characters (got %q)", sha)
	}
	return nil
}

// RunClassifyOnly runs --classify-only (with optional --replace-pre-close) and writes the pre_close evidence record.
func RunClassifyOnly(workspaceRoot, shipmentID, featureID, mergeSHA string, resolved ResolvedBinary, replacePreClose bool) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(shipmentID, featureID, mergeSHA, true); err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}
	lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
	if locked && lock != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitLocked,
			Message:  fmt.Sprintf("pair lock is already held by PID %d", lock.OwnerPID),
			Failures: []string{fmt.Sprintf("pair lock is already held by PID %d", lock.OwnerPID)},
		}
	}
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}
	if info, err := os.Stat(evPath); err == nil && info.Mode().IsRegular() {
		raw, err := os.ReadFile(evPath)
		if err != nil {
			return CascadeCloseOutcome{
				ExitCode: ExitLocked,
				Message:  "existing evidence record cannot be read",
				Failures: []string{"existing evidence record cannot be read"},
			}
		}
		var existing map[string]any
		if json.Unmarshal(raw, &existing) != nil {
			return CascadeCloseOutcome{
				ExitCode: ExitLocked,
				Message:  "existing evidence record is malformed JSON",
				Failures: []string{"existing evidence record is malformed JSON"},
			}
		}
		if existing["phase"] == "invoking" {
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           "an invoking evidence record already exists for this pair",
				EvidencePath:      strPtr(evPath),
				RecoveryAvailable: boolPtr(true),
				Failures:          []string{"an invoking evidence record already exists for this pair"},
			}
		}
		if !replacePreClose {
			return CascadeCloseOutcome{
				ExitCode:     ExitInput,
				Message:      "evidence record already exists; pass --replace-pre-close to replace a pre_close record",
				EvidencePath: strPtr(evPath),
				Failures:     []string{"evidence record already exists; pass --replace-pre-close to replace a pre_close record"},
			}
		}
		if existing["phase"] != "pre_close" {
			return CascadeCloseOutcome{
				ExitCode:     ExitLocked,
				Message:      fmt.Sprintf("cannot replace existing evidence record in phase %v", existing["phase"]),
				EvidencePath: strPtr(evPath),
				Failures:     []string{fmt.Sprintf("cannot replace existing evidence record in phase %v", existing["phase"])},
			}
		}
	}

	preClass := gates.EvaluateShipmentCascadeEligibility(workspaceRoot, shipmentID, "")
	sim := gates.SimulateCascadeShipSemantics(workspaceRoot, shipmentID, "")
	delibPlan, _ := gates.PlanLinkedDeliberationDispositions(workspaceRoot, shipmentID, "Harvested", "")
	storageRoot := gates.ResolveBacklogStorageRoot(workspaceRoot, nil)
	preSnaps := gates.CaptureMemberSnapshots(storageRoot, preClass.ManifestItemIDs)

	classifierVerdict := "SAFE_CLOSE"
	selectedClosePath := "safe_close"
	exitCode := ExitSafeCloseSelected
	if preClass.EligibleForCascadeShip {
		classifierVerdict = "CASCADE"
		selectedClosePath = "cascade"
		exitCode = ExitOK
	}
	engineVerdict := "VERIFIED"

	snapMaps := make([]map[string]any, len(preSnaps))
	for i, s := range preSnaps {
		snapMaps[i] = s.ToMap()
	}

	record := map[string]any{
		"schema_version":      1,
		"run_id":              NewRunID(),
		"shipment_id":         shipmentID,
		"feature_id":          featureID,
		"merge_commit_sha":    mergeSHA,
		"phase":               "pre_close",
		"captured_at":         UTCNow(),
		"classifier_verdict":  classifierVerdict,
		"engine_verdict":      engineVerdict,
		"selected_close_path": selectedClosePath,
		"tool": map[string]any{
			"binary_path":   resolved.Path,
			"binary_sha256": resolved.SHA256,
		},
		"pre_close": map[string]any{
			"captured_at":        UTCNow(),
			"pre_classification": preClass.ToMap(),
			"engine_simulation":  sim.ToMap(),
			"deliberation_plan":  delibPlan.ToMap(),
			"observation_set":    snapMaps,
		},
	}

	writtenPath, err := WriteEvidenceRecord(workspaceRoot, shipmentID, featureID, record)
	if err != nil {
		return CascadeCloseOutcome{
			ExitCode: ExitInput,
			Message:  err.Error(),
			Failures: []string{err.Error()},
		}
	}
	return CascadeCloseOutcome{
		ExitCode:          exitCode,
		Message:           preClass.Summary,
		EvidencePath:      strPtr(writtenPath),
		PhaseWritten:      strPtr("pre_close"),
		ClassifierVerdict: strPtr(classifierVerdict),
		EngineVerdict:     strPtr(engineVerdict),
		SelectedClosePath: strPtr(selectedClosePath),
	}
}

// ExecuteShipSubprocessFunc is an injectable seam for executing backlogit shipment ship.
var ExecuteShipSubprocessFunc = executeShipSubprocessDefault

func executeShipSubprocessDefault(argv []string, cwd string, timeout time.Duration) (int, string, string, bool) {
	ctx, cancel := context.WithTimeout(context.Background(), timeout)
	defer cancel()
	cmd := exec.CommandContext(ctx, argv[0], argv[1:]...)
	cmd.Dir = cwd
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	err := cmd.Run()
	if errors.Is(ctx.Err(), context.DeadlineExceeded) {
		return 124, stdout.String(), stderr.String(), true
	}
	if err != nil {
		var exitErr *exec.ExitError
		if errors.As(err, &exitErr) {
			return exitErr.ExitCode(), stdout.String(), stderr.String(), false
		}
		return 127, stdout.String(), err.Error(), false
	}
	return 0, stdout.String(), stderr.String(), false
}

// RunCascadeCloseOptions configures a mutating or detached cascade-close run.
type RunCascadeCloseOptions struct {
	Workspace         string
	ShipmentID        string
	FeatureID         string
	MergeSHA          string
	Message           string
	Author            string
	Resolved          ResolvedBinary
	Timeout           int
	CallerWaitSeconds *int
	Detach            bool
}

// RunCascadeClose executes the mutating (attached or detached) cascade-close workflow.
func RunCascadeClose(opts RunCascadeCloseOptions) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(opts.ShipmentID, opts.FeatureID, opts.MergeSHA, true); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	if strings.TrimSpace(opts.Message) == "" || len(opts.Message) > 1024 {
		msg := "--message must be a non-empty string of at most 1024 characters"
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
	}
	if strings.TrimSpace(opts.Author) == "" || len(opts.Author) > 1024 {
		msg := "--author must be a non-empty string of at most 1024 characters"
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
	}
	timeout, err := ValidateTimeout(opts.Timeout)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	if !opts.Detach && opts.CallerWaitSeconds != nil {
		if *opts.CallerWaitSeconds < timeout+SupervisionMarginSeconds {
			msg := fmt.Sprintf("--caller-wait (%ds) is shorter than --timeout + %ds (%ds); use a longer wait or --detach with --poll", *opts.CallerWaitSeconds, SupervisionMarginSeconds, timeout+SupervisionMarginSeconds)
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: msg, Failures: []string{msg}}
		}
	}

	evPath, err := BuildEvidencePath(opts.Workspace, opts.ShipmentID, opts.FeatureID)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}

	if info, err := os.Stat(evPath); err == nil && info.Mode().IsRegular() {
		raw, err := os.ReadFile(evPath)
		if err != nil {
			return CascadeCloseOutcome{ExitCode: ExitLocked, Message: "existing evidence record cannot be read", EvidencePath: strPtr(evPath), Failures: []string{"existing evidence record cannot be read"}}
		}
		var existing map[string]any
		if json.Unmarshal(raw, &existing) != nil {
			return CascadeCloseOutcome{ExitCode: ExitLocked, Message: "existing evidence record is malformed", EvidencePath: strPtr(evPath), Failures: []string{"existing evidence record is malformed"}}
		}
		if existing["phase"] == "invoking" || existing["phase"] == "post_close" {
			recAvail := existing["phase"] == "invoking"
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           fmt.Sprintf("existing evidence record is in phase %v", existing["phase"]),
				EvidencePath:      strPtr(evPath),
				RecoveryAvailable: boolPtr(recAvail),
				Failures:          []string{fmt.Sprintf("existing evidence record is in phase %v", existing["phase"])},
			}
		}
	}

	runID := NewRunID()
	mode := "mutating"
	if opts.Detach {
		mode = "detach"
	}
	lock, err := AcquirePairLock(opts.Workspace, opts.ShipmentID, opts.FeatureID, runID, mode)
	if err != nil {
		var pErr *PersistError
		if errors.As(err, &pErr) && pErr.ExitCode == ExitLocked {
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           pErr.Message,
				EvidencePath:      strPtr(evPath),
				RecoveryAvailable: boolPtr(false),
				Failures:          []string{pErr.Message},
			}
		}
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	defer lock.Release()

	preClass := gates.EvaluateShipmentCascadeEligibility(opts.Workspace, opts.ShipmentID, "")
	sim := gates.SimulateCascadeShipSemantics(opts.Workspace, opts.ShipmentID, "")
	delibPlan, _ := gates.PlanLinkedDeliberationDispositions(opts.Workspace, opts.ShipmentID, "Harvested", "")
	storageRoot := gates.ResolveBacklogStorageRoot(opts.Workspace, nil)
	preSnaps := gates.CaptureMemberSnapshots(storageRoot, preClass.ManifestItemIDs)

	if !preClass.EligibleForCascadeShip {
		snapMaps := make([]map[string]any, len(preSnaps))
		for i, s := range preSnaps {
			snapMaps[i] = s.ToMap()
		}
		record := map[string]any{
			"schema_version":      1,
			"run_id":              runID,
			"shipment_id":         opts.ShipmentID,
			"feature_id":          opts.FeatureID,
			"merge_commit_sha":    opts.MergeSHA,
			"phase":               "pre_close",
			"captured_at":         UTCNow(),
			"classifier_verdict":  "SAFE_CLOSE",
			"engine_verdict":      "VERIFIED",
			"selected_close_path": "safe_close",
			"pre_close": map[string]any{
				"captured_at":        UTCNow(),
				"pre_classification": preClass.ToMap(),
				"engine_simulation":  sim.ToMap(),
				"deliberation_plan":  delibPlan.ToMap(),
				"observation_set":    snapMaps,
			},
		}
		written, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, record)
		if err != nil {
			return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
		}
		return CascadeCloseOutcome{
			ExitCode:          ExitSafeCloseSelected,
			Message:           preClass.Summary,
			EvidencePath:      strPtr(written),
			PhaseWritten:      strPtr("pre_close"),
			ClassifierVerdict: strPtr("SAFE_CLOSE"),
			EngineVerdict:     strPtr("VERIFIED"),
			SelectedClosePath: strPtr("safe_close"),
		}
	}

	// Revalidate before invoking
	reClass := gates.EvaluateShipmentCascadeEligibility(opts.Workspace, opts.ShipmentID, "")
	if !reClass.EligibleForCascadeShip || reClass.ReasonCode != preClass.ReasonCode {
		return CascadeCloseOutcome{
			ExitCode:          ExitRevalidationDrift,
			Message:           "HALT — cascade pre-invocation revalidation drift detected",
			EvidencePath:      strPtr(evPath),
			ClassifierVerdict: strPtr("CASCADE"),
			EngineVerdict:     strPtr("VERIFIED"),
			SelectedClosePath: strPtr("cascade"),
			Failures:          []string{"HALT — cascade pre-invocation revalidation drift detected"},
		}
	}

	shipArgv := []string{opts.Resolved.Path, "shipment", "ship", opts.ShipmentID, "--sha", opts.MergeSHA, "--message", opts.Message, "--author", opts.Author}
	journal, jDir, err := CreateJournal(opts.Workspace, opts.ShipmentID, opts.FeatureID, opts.MergeSHA, mode, timeout, opts.CallerWaitSeconds, shipArgv)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}

	snapMaps := make([]map[string]any, len(preSnaps))
	for i, s := range preSnaps {
		snapMaps[i] = s.ToMap()
	}
	invokingRecord := map[string]any{
		"schema_version":      1,
		"run_id":              journal.RunID,
		"shipment_id":         opts.ShipmentID,
		"feature_id":          opts.FeatureID,
		"merge_commit_sha":    opts.MergeSHA,
		"phase":               "invoking",
		"captured_at":         UTCNow(),
		"classifier_verdict":  "CASCADE",
		"engine_verdict":      "VERIFIED",
		"selected_close_path": "cascade",
		"pre_close": map[string]any{
			"captured_at":        UTCNow(),
			"pre_classification": preClass.ToMap(),
			"engine_simulation":  sim.ToMap(),
			"deliberation_plan":  delibPlan.ToMap(),
			"observation_set":    snapMaps,
		},
	}
	if _, err := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, invokingRecord); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), JournalPath: strPtr(jDir), Failures: []string{err.Error()}}
	}

	startedAt := UTCNow()
	journal.State = "spawned"
	journal.StartedAtUTC = startedAt
	_ = SaveJournal(jDir, journal)

	t0 := time.Now()
	rc, stdout, stderr, timedOut := ExecuteShipSubprocessFunc(shipArgv, opts.Workspace, time.Duration(timeout)*time.Second)
	durMs := float64(time.Since(t0).Microseconds()) / 1000.0
	finishedAt := UTCNow()

	_ = AtomicWriteBytes(filepath.Join(jDir, "stdout.raw"), []byte(stdout))
	_ = AtomicWriteBytes(filepath.Join(jDir, "stderr.raw"), []byte(stderr))

	bundle, err := gates.BuildCascadeEvidenceBundle(gates.BuildCascadeEvidenceOptions{
		Workspace:          opts.Workspace,
		ShipmentID:         opts.ShipmentID,
		VerificationMode:   "execute_cascade_ship",
		PreClassification:  preClass,
		EngineSimulation:   sim,
		DeliberationPlan:   delibPlan,
		PreMemberSnapshots: preSnaps,
		CommandExecuted:    shipArgv,
		CommandExitCode:    &rc,
		CommandTimedOut:    timedOut,
		CommandDurationMs:  durMs,
		CommandStderr:      stderr,
		StorageRoot:        storageRoot,
	})
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitPostWriteFailed, Message: err.Error(), JournalPath: strPtr(jDir), Failures: []string{err.Error()}}
	}

	var finalExit int
	var postVerdict string
	var jOutcome string
	if timedOut || rc != 0 {
		finalExit = ExitInvocationIndeterminate
		postVerdict = "fail"
		if timedOut {
			journal.State = "timed_out"
		} else {
			journal.State = "failed"
		}
		jOutcome = "invocation_failed"
	} else if !bundle.Passed {
		finalExit = ExitPostconditionFailed
		postVerdict = "fail"
		journal.State = "failed"
		jOutcome = "postcondition_failed"
	} else {
		finalExit = ExitOK
		postVerdict = "pass"
		journal.State = "complete"
		jOutcome = "completed"
	}

	postCloseRecord := map[string]any{
		"schema_version":      1,
		"run_id":              journal.RunID,
		"shipment_id":         opts.ShipmentID,
		"feature_id":          opts.FeatureID,
		"merge_commit_sha":    opts.MergeSHA,
		"phase":               "post_close",
		"captured_at":         invokingRecord["captured_at"],
		"classifier_verdict":  "CASCADE",
		"engine_verdict":      "VERIFIED",
		"selected_close_path": "cascade",
		"pre_close":           invokingRecord["pre_close"],
		"invocation": map[string]any{
			"started_at":  startedAt,
			"finished_at": finishedAt,
			"exit_code":   rc,
			"timed_out":   timedOut,
			"duration_ms": bundle.CommandDurationMs,
		},
		"post_close": map[string]any{
			"postcondition_verdict": postVerdict,
			"parse_error":           nil,
			"bundle":                bundle.ToMap(),
		},
	}

	writtenPath, writeErr := WriteEvidenceRecord(opts.Workspace, opts.ShipmentID, opts.FeatureID, postCloseRecord)
	if writeErr != nil {
		finalExit = ExitPostWriteFailed
		jOutcome = "post_write_failed"
		journal.State = "failed"
		journal.ExitCode = &finalExit
		journal.Outcome = jOutcome
		_ = SaveJournal(jDir, journal)
		return CascadeCloseOutcome{
			ExitCode:          ExitPostWriteFailed,
			Message:           writeErr.Error(),
			EvidencePath:      strPtr(evPath),
			JournalPath:       strPtr(jDir),
			PhaseWritten:      strPtr("invoking"),
			ClassifierVerdict: strPtr("CASCADE"),
			EngineVerdict:     strPtr("VERIFIED"),
			SelectedClosePath: strPtr("cascade"),
			Failures:          []string{writeErr.Error()},
		}
	}

	journal.FinishedAtUTC = finishedAt
	journal.ExitCode = &finalExit
	journal.TimedOut = timedOut
	journal.Outcome = jOutcome
	journal.ClassifierVerdict = "CASCADE"
	journal.EngineVerdict = "VERIFIED"
	journal.SelectedClosePath = "cascade"
	journal.PostconditionVerdict = postVerdict
	journal.EvidencePath = writtenPath
	_ = SaveJournal(jDir, journal)
	if finalExit == ExitOK {
		_ = os.Remove(filepath.Join(jDir, "stdout.raw"))
		_ = os.Remove(filepath.Join(jDir, "stderr.raw"))
	}

	var failures []string
	if finalExit != ExitOK {
		failures = append(failures, bundle.Summary)
	}
	return CascadeCloseOutcome{
		ExitCode:             finalExit,
		Message:              bundle.Summary,
		EvidencePath:         strPtr(writtenPath),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    strPtr("CASCADE"),
		EngineVerdict:        strPtr("VERIFIED"),
		SelectedClosePath:    strPtr("cascade"),
		PostconditionVerdict: strPtr(postVerdict),
		Failures:             failures,
	}
}

// PollCascadeClose implements read-only polling of a supervised cascade-close run.
func PollCascadeClose(workspaceRoot, shipmentID, featureID string, waitSeconds int) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(shipmentID, featureID, "", false); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), Failures: []string{err.Error()}}
	}
	jDir := JournalDir(workspaceRoot, shipmentID, featureID)
	evPath, _ := BuildEvidencePath(workspaceRoot, shipmentID, featureID)

	deadline := time.Now().Add(time.Duration(waitSeconds) * time.Second)
	for {
		j, err := LoadJournal(jDir)
		if err != nil {
			if raw, rErr := os.ReadFile(evPath); rErr == nil {
				var rec map[string]any
				if json.Unmarshal(raw, &rec) == nil {
					if rec["phase"] == "post_close" {
						pc, _ := rec["post_close"].(map[string]any)
						verdict, _ := pc["postcondition_verdict"].(string)
						ec := ExitOK
						if verdict != "pass" {
							ec = ExitPostconditionFailed
						}
						return CascadeCloseOutcome{
							ExitCode:             ec,
							Message:              "derived from post_close evidence record",
							EvidencePath:         strPtr(evPath),
							JournalPath:          strPtr(jDir),
							PhaseWritten:         strPtr("post_close"),
							ClassifierVerdict:    strPtr("CASCADE"),
							EngineVerdict:        strPtr("VERIFIED"),
							SelectedClosePath:    strPtr("cascade"),
							PostconditionVerdict: strPtr(verdict),
							OutcomeSource:        strPtr("evidence_record"),
							RecoveryAvailable:    boolPtr(false),
						}
					}
					if rec["phase"] == "invoking" {
						lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
						if locked && lock != nil && IsProcessAlive(lock.OwnerPID) {
							if time.Now().Before(deadline) {
								time.Sleep(100 * time.Millisecond)
								continue
							}
							return CascadeCloseOutcome{
								ExitCode:          ExitStarted,
								Message:           "supervised run is still running",
								EvidencePath:      strPtr(evPath),
								JournalPath:       strPtr(jDir),
								PhaseWritten:      strPtr("invoking"),
								RecoveryAvailable: boolPtr(false),
							}
						}
						return CascadeCloseOutcome{
							ExitCode:          ExitLocked,
							Message:           "invoking record found with dead or absent lock owner; recovery available",
							EvidencePath:      strPtr(evPath),
							JournalPath:       strPtr(jDir),
							PhaseWritten:      strPtr("invoking"),
							RecoveryAvailable: boolPtr(true),
							Failures:          []string{"invoking record found with dead or absent lock owner; recovery available"},
						}
					}
				}
			}
			return CascadeCloseOutcome{
				ExitCode:          ExitLocked,
				Message:           "no readable journal or terminal evidence record found for pair",
				JournalPath:       strPtr(jDir),
				RecoveryAvailable: boolPtr(false),
				Failures:          []string{"no readable journal or terminal evidence record found for pair"},
			}
		}

		if TerminalJournalStates[j.State] && j.ExitCode != nil {
			var evPtr *string
			if j.EvidencePath != "" {
				evPtr = strPtr(j.EvidencePath)
			} else if evPath != "" {
				evPtr = strPtr(evPath)
			}
			return CascadeCloseOutcome{
				ExitCode:             *j.ExitCode,
				Message:              fmt.Sprintf("cascade close finished with outcome %s", j.Outcome),
				EvidencePath:         evPtr,
				JournalPath:          strPtr(jDir),
				PhaseWritten:         strPtr("post_close"),
				ClassifierVerdict:    strPtr(nonEmpty(j.ClassifierVerdict, "CASCADE")),
				EngineVerdict:        strPtr(nonEmpty(j.EngineVerdict, "VERIFIED")),
				SelectedClosePath:    strPtr(nonEmpty(j.SelectedClosePath, "cascade")),
				PostconditionVerdict: strPtr(nonEmpty(j.PostconditionVerdict, "pass")),
				OutcomeSource:        strPtr("journal_outcome"),
				RecoveryAvailable:    boolPtr(false),
			}
		}

		if IsProcessAlive(j.WrapperPID) {
			if time.Now().Before(deadline) {
				time.Sleep(100 * time.Millisecond)
				continue
			}
			return CascadeCloseOutcome{
				ExitCode:          ExitStarted,
				Message:           "supervised run is still in progress",
				EvidencePath:      strPtr(evPath),
				JournalPath:       strPtr(jDir),
				PhaseWritten:      strPtr("invoking"),
				ClassifierVerdict: strPtr("CASCADE"),
				EngineVerdict:     strPtr("VERIFIED"),
				SelectedClosePath: strPtr("cascade"),
				RecoveryAvailable: boolPtr(false),
			}
		}

		return CascadeCloseOutcome{
			ExitCode:          ExitLocked,
			Message:           "supervised wrapper process is no longer alive; recovery available",
			EvidencePath:      strPtr(evPath),
			JournalPath:       strPtr(jDir),
			PhaseWritten:      strPtr("invoking"),
			ClassifierVerdict: strPtr("CASCADE"),
			EngineVerdict:     strPtr("VERIFIED"),
			SelectedClosePath: strPtr("cascade"),
			RecoveryAvailable: boolPtr(true),
			Failures:          []string{"supervised wrapper process is no longer alive; recovery available"},
		}
	}
}

// RecoverOptions holds options for RecoverCascadeClose.
type RecoverOptions struct {
	DryRun               bool
	ConfirmOwnerDead     bool
	ConfirmEngineStopped bool
}

// RecoverCascadeClose performs evidence-only recovery of an orphaned invoking record.
func RecoverCascadeClose(workspaceRoot, shipmentID, featureID string, opts RecoverOptions) CascadeCloseOutcome {
	if err := validateCascadeIdentifiers(shipmentID, featureID, "", false); err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), DryRun: opts.DryRun, Failures: []string{err.Error()}}
	}
	evPath, err := BuildEvidencePath(workspaceRoot, shipmentID, featureID)
	if err != nil {
		return CascadeCloseOutcome{ExitCode: ExitInput, Message: err.Error(), DryRun: opts.DryRun, Failures: []string{err.Error()}}
	}
	jDir := JournalDir(workspaceRoot, shipmentID, featureID)

	raw, err := os.ReadFile(evPath)
	if err != nil {
		msg := "no invoking evidence record found to recover"
		return CascadeCloseOutcome{
			ExitCode:    ExitRecoveryRefused,
			Message:     msg,
			JournalPath: strPtr(jDir),
			DryRun:      opts.DryRun,
			Recovered:   false,
			Failures:    []string{msg},
		}
	}
	var rec map[string]any
	if json.Unmarshal(raw, &rec) != nil || rec["phase"] != "invoking" {
		msg := "existing evidence record is not in phase 'invoking'"
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      msg,
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{msg},
		}
	}

	lock, locked, _ := ObservePairLock(workspaceRoot, shipmentID, featureID)
	if locked && lock != nil {
		liveness := CheckRecordedProcessLiveness(ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host})
		if liveness.Alive {
			msg := fmt.Sprintf("lock owner PID %d is still alive; refusing recovery", lock.OwnerPID)
			return CascadeCloseOutcome{
				ExitCode:     ExitRecoveryRefused,
				Message:      msg,
				EvidencePath: strPtr(evPath),
				JournalPath:  strPtr(jDir),
				DryRun:       opts.DryRun,
				Recovered:    false,
				Failures:     []string{msg},
			}
		}
		if !liveness.ProvablyDead && !opts.ConfirmOwnerDead {
			msg := fmt.Sprintf("lock owner (%s) cannot be proven dead without --confirm-owner-dead", liveness.Reason)
			return CascadeCloseOutcome{
				ExitCode:     ExitRecoveryRefused,
				Message:      msg,
				EvidencePath: strPtr(evPath),
				JournalPath:  strPtr(jDir),
				DryRun:       opts.DryRun,
				Recovered:    false,
				Failures:     []string{msg},
			}
		}
	}

	_, jErr := LoadJournal(jDir)
	if jErr != nil && !opts.ConfirmEngineStopped {
		msg := "journal is missing or unreadable; pass --confirm-engine-stopped to assert no backlogit shipment ship is running"
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      msg,
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       opts.DryRun,
			Recovered:    false,
			Failures:     []string{msg},
		}
	}

	storageRoot := gates.ResolveBacklogStorageRoot(workspaceRoot, nil)
	obs := ObserveShipmentState(storageRoot, shipmentID, nil)
	postVerdict := "fail"
	finalExit := ExitPostconditionFailed
	if obs.ShipmentLocation == "archive" && ((obs.ShipmentArchivedStatus != nil && *obs.ShipmentArchivedStatus == "shipped") || obs.ShipmentStatus == "shipped") {
		postVerdict = "pass"
		finalExit = ExitOK
	}

	if opts.DryRun {
		return CascadeCloseOutcome{
			ExitCode:             finalExit,
			Message:              fmt.Sprintf("dry-run recovery assessed: postcondition_verdict=%s", postVerdict),
			EvidencePath:         strPtr(evPath),
			JournalPath:          strPtr(jDir),
			PhaseWritten:         strPtr("invoking"),
			ClassifierVerdict:    strPtr("CASCADE"),
			EngineVerdict:        strPtr("VERIFIED"),
			SelectedClosePath:    strPtr("cascade"),
			PostconditionVerdict: strPtr(postVerdict),
			DryRun:               true,
			Recovered:            false,
			RecoveryMode:         strPtr("reconstruct_post_close"),
			Action:               strPtr("reconstruct"),
			Notes:                []string{"dry-run completed without writing"},
		}
	}

	if locked {
		_, _ = TombstonePairLock(workspaceRoot, shipmentID, featureID)
	}

	rec["phase"] = "post_close"
	rec["invocation"] = map[string]any{
		"started_at":  nil,
		"finished_at": UTCNow(),
		"exit_code":   0,
		"timed_out":   false,
	}
	rec["post_close"] = map[string]any{
		"postcondition_verdict": postVerdict,
		"parse_error":           nil,
	}
	rec["recovery"] = map[string]any{
		"mode":         "reconstruct_post_close",
		"recovered_at": UTCNow(),
		"facts": map[string]any{
			"exit_code": "unknown",
		},
	}

	written, wErr := WriteEvidenceRecord(workspaceRoot, shipmentID, featureID, rec)
	if wErr != nil {
		return CascadeCloseOutcome{
			ExitCode:     ExitRecoveryRefused,
			Message:      wErr.Error(),
			EvidencePath: strPtr(evPath),
			JournalPath:  strPtr(jDir),
			DryRun:       false,
			Recovered:    false,
			Failures:     []string{wErr.Error()},
		}
	}

	return CascadeCloseOutcome{
		ExitCode:             finalExit,
		Message:              fmt.Sprintf("recovered post_close evidence record (verdict=%s)", postVerdict),
		EvidencePath:         strPtr(written),
		JournalPath:          strPtr(jDir),
		PhaseWritten:         strPtr("post_close"),
		ClassifierVerdict:    strPtr("CASCADE"),
		EngineVerdict:        strPtr("VERIFIED"),
		SelectedClosePath:    strPtr("cascade"),
		PostconditionVerdict: strPtr(postVerdict),
		DryRun:               false,
		Recovered:            true,
		RecoveryMode:         strPtr("reconstruct_post_close"),
		Action:               strPtr("reconstruct"),
		Notes:                []string{"recovered orphaned invoking record"},
	}
}

func nonEmpty(s, fallback string) string {
	if s != "" {
		return s
	}
	return fallback
}
