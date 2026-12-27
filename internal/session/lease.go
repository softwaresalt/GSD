package session

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"log/slog"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/checkpoint"
	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"gopkg.in/yaml.v3"
)

// LeaseSchemaVersion identifies the durable session lease format.
const LeaseSchemaVersion = "1.0.0"

const (
	sessionsRelPath = `.gsd/runtime/sessions`
	admissionLock   = `.admission.lease.lock`
	maxLeaseBytes   = 4 << 20
	admissionRetry  = 10 * time.Millisecond
)

// SessionRole identifies the workflow role that owns a lease.
type SessionRole string

// Session roles.
const (
	RoleShip  SessionRole = "ship"
	RoleStage SessionRole = "stage"
	// Compatibility enum names mirror the owning type.
	SessionRoleShip  = RoleShip
	SessionRoleStage = RoleStage
)

// LeaseStatus identifies whether a lease is currently held.
type LeaseStatus string

// Lease statuses.
const (
	StatusActive LeaseStatus = "active"
	StatusClosed LeaseStatus = "closed"
	// Compatibility enum names mirror the owning type.
	LeaseStatusActive = StatusActive
	LeaseStatusClosed = StatusClosed
)

// LeasePhase identifies the workflow phase protected by a lease.
type LeasePhase string

// Lease phases.
const (
	PhaseExecuting      LeasePhase = "executing"
	PhaseInBranchClosed LeasePhase = "in_branch_closed"
	// Compatibility enum names mirror the owning type.
	LeasePhaseExecuting      = PhaseExecuting
	LeasePhaseInBranchClosed = PhaseInBranchClosed
)

// ReasonCode is a machine-readable lease failure.
type ReasonCode string

// Error lets reason codes participate in errors.Is.
func (r ReasonCode) Error() string { return string(r) }

// Lease failure reason codes.
const (
	SessionInvalidInput           ReasonCode = "SESSION_INVALID_INPUT"
	SessionAlreadyActive          ReasonCode = "SESSION_ALREADY_ACTIVE"
	MultiShipmentSessionReuse     ReasonCode = "MULTI_SHIPMENT_SESSION_REUSE"
	OtherShipmentSessionActive    ReasonCode = "OTHER_SHIPMENT_SESSION_ACTIVE"
	SessionRecoveryRequired       ReasonCode = "SESSION_RECOVERY_REQUIRED"
	SessionAlreadyClosed          ReasonCode = "SESSION_ALREADY_CLOSED"
	SessionMismatch               ReasonCode = "SESSION_MISMATCH"
	SessionReleasePreMerge        ReasonCode = "SESSION_RELEASE_PRE_MERGE_FORBIDDEN"
	SessionWorkspaceRejected      ReasonCode = "SESSION_WORKSPACE_REJECTED"
	SessionPersistenceFailure     ReasonCode = "SESSION_PERSISTENCE_FAILURE"
	SessionCheckpointAttestFailed ReasonCode = "SESSION_CHECKPOINT_ATTESTATION_FAILED"
)

// LeaseError describes one classified session operation failure.
type LeaseError struct {
	Code    ReasonCode
	Message string
	Err     error
}

// Error returns the actionable error text.
func (e *LeaseError) Error() string {
	if e == nil {
		return "<nil>"
	}
	if e.Message == "" {
		if e.Err != nil {
			return fmt.Sprintf("%s: %v", e.Code, e.Err)
		}
		return string(e.Code)
	}
	if e.Err != nil {
		return fmt.Sprintf("%s: %s: %v", e.Code, e.Message, e.Err)
	}
	return fmt.Sprintf("%s: %s", e.Code, e.Message)
}

// Unwrap preserves the underlying error chain.
func (e *LeaseError) Unwrap() error {
	if e == nil {
		return nil
	}
	return e.Err
}

// Is matches another LeaseError or its reason code.
func (e *LeaseError) Is(target error) bool {
	if e == nil {
		return false
	}
	if code, ok := target.(ReasonCode); ok {
		return e.Code == code
	}
	other, ok := target.(*LeaseError)
	return ok && other != nil && e.Code == other.Code
}

// SessionUsage is the producer-backed usage snapshot for one session attempt.
type SessionUsage struct {
	InputTokens     int     `json:"input_tokens,omitempty"`
	CacheReadTokens int     `json:"cache_read_tokens,omitempty"`
	OutputTokens    int     `json:"output_tokens,omitempty"`
	Turns           int     `json:"turns,omitempty"`
	AICCost         float64 `json:"ai_cost,omitempty"`
	EvidenceClass   string  `json:"evidence_class"`
}

// Usage evidence classes.
const (
	EvidenceExact       = "exact"
	EvidenceApproximate = "approximate"
	EvidenceUnavailable = "unavailable"
)

// AttemptRecord records the immutable usage and identity of a prior attempt.
type AttemptRecord struct {
	Attempt          int          `json:"attempt"`
	SessionID        string       `json:"session_id"`
	PID              int          `json:"pid"`
	Host             string       `json:"host"`
	StartedAtUTC     string       `json:"started_at_utc,omitempty"`
	ArchivedAtUTC    string       `json:"archived_at_utc,omitempty"`
	ResumeCheckpoint string       `json:"resume_checkpoint,omitempty"`
	Usage            SessionUsage `json:"usage"`
}

// Lease is the durable workspace-scoped shipment session record.
type Lease struct {
	SchemaVersion        string          `json:"schema_version"`
	ShipmentID           string          `json:"shipment_id"`
	SessionID            string          `json:"session_id"`
	Role                 SessionRole     `json:"role"`
	PID                  int             `json:"pid"`
	Host                 string          `json:"host"`
	PRMode               string          `json:"pr_mode,omitempty"`
	Attempt              int             `json:"attempt"`
	Status               LeaseStatus     `json:"status"`
	Phase                LeasePhase      `json:"phase"`
	StartedAtUTC         string          `json:"started_at_utc"`
	UpdatedAtUTC         string          `json:"updated_at_utc"`
	InBranchClosedAtUTC  string          `json:"in_branch_closed_at_utc,omitempty"`
	ClosedAtUTC          string          `json:"closed_at_utc,omitempty"`
	BaseSHA              string          `json:"base_sha,omitempty"`
	AnchorSHA            string          `json:"anchor_sha,omitempty"`
	MergeSHA             string          `json:"merge_sha,omitempty"`
	BriefEmitted         bool            `json:"brief_emitted"`
	BriefTokens          int             `json:"brief_tokens,omitempty"`
	BriefSkippedOnResume bool            `json:"brief_skipped_on_resume,omitempty"`
	History              []AttemptRecord `json:"history"`
	Usage                SessionUsage    `json:"usage"`
}

// SessionLease is a compatibility name for Lease.
type SessionLease = Lease

// AcquireOptions configures a first shipment lease acquisition.
type AcquireOptions struct {
	ShipmentID           string
	SessionID            string
	Role                 SessionRole
	PID                  int
	Host                 string
	PRMode               string
	BaseSHA              string
	AnchorSHA            string
	Brief                BriefOptions
	AllowStageTransition bool
}

// ResumeOptions configures one checkpoint-attested takeover attempt.
type ResumeOptions struct {
	ShipmentID       string
	SessionID        string
	Role             SessionRole
	PID              int
	Host             string
	Checkpoint       string
	ConfirmOwnerDead bool
	PRMode           string
}

// VerifyOptions identifies the lease to verify.
type VerifyOptions struct {
	ShipmentID string
	SessionID  string
}

// RecordUsageOptions identifies a lease and its incremental usage snapshot.
type RecordUsageOptions struct {
	ShipmentID string
	SessionID  string
	Usage      SessionUsage
}

// MarkInBranchClosedOptions transitions an active lease to the in-branch close phase.
type MarkInBranchClosedOptions struct {
	ShipmentID        string
	SessionID         string
	AnchorSHA         string
	BaseSHA           string
	AllowReanchor     bool
	PreviousAnchorSHA string
}

// ReleaseOptions releases an active lease, with usage replacement only when supplied.
type ReleaseOptions struct {
	ShipmentID      string
	SessionID       string
	MergeSHA        string
	AnchorSHA       string
	Usage           *SessionUsage
	EvidenceClass   string
	InputTokens     int
	CacheReadTokens int
	OutputTokens    int
	Turns           int
	AICCost         float64
}

// StatusOptions identifies one lease; an empty ShipmentID selects no particular lease.
type StatusOptions struct {
	ShipmentID string
}

// Request aliases keep callers centered on operation inputs while preserving the
// option names used by the CLI.
type AcquireRequest = AcquireOptions
type ResumeRequest = ResumeOptions
type VerifyRequest = VerifyOptions
type RecordUsageRequest = RecordUsageOptions
type MarkInBranchClosedRequest = MarkInBranchClosedOptions
type ReleaseRequest = ReleaseOptions

var (
	sessionIDPattern = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._:-]{0,127}$`)
	sha40Pattern     = regexp.MustCompile(`^[0-9a-fA-F]{40}$`)

	testHookBeforeSessionAdmissionLock func()
	testHookAfterSessionPathCheck      func()
	testHookAfterCheckpointScan        func()
)

// Acquire creates or idempotently reclaims the active lease for a shipment.
func Acquire(ctx context.Context, workspaceRoot string, options AcquireOptions) (*Lease, error) {
	if options.Role == "" {
		options.Role = RoleShip
	}
	modeSupplied := options.PRMode != ""
	if options.PRMode == "" {
		options.PRMode = "combined"
	}
	return withSessionRoot(ctx, workspaceRoot, func(root *os.Root, canonical string) (*Lease, error) {
		if err := validateAcquireInput(options); err != nil {
			return nil, err
		}
		pid := options.PID
		if pid == 0 {
			pid = os.Getpid()
		}
		if err := validatePID(pid); err != nil {
			return nil, err
		}
		host := normalizeHost(options.Host)
		leases, err := readLeases(root)
		if err != nil {
			return nil, err
		}
		enforce, err := enforceSessions(canonical)
		if err != nil {
			return nil, leaseInput(SessionPersistenceFailure, "read session admission configuration", err)
		}
		if enforce {
			if err := rejectSessionReuse(options.ShipmentID, options.SessionID, leases); err != nil {
				return nil, err
			}
			if err := rejectOtherActive(options.ShipmentID, leases); err != nil {
				return nil, err
			}
		}
		existing, found := findLease(leases, options.ShipmentID)
		if found {
			requestedMode := ""
			if modeSupplied {
				requestedMode = options.PRMode
			}
			mode, _, err := ResolveLeasePRMode(canonical, existing, requestedMode)
			if err != nil {
				return nil, leaseInput(SessionInvalidInput, "invalid lease PR mode", err)
			}
			normalizeMode := existing.PRMode == ""
			if normalizeMode {
				existing.PRMode = mode
			}
			if existing.Role != options.Role {
				if options.AllowStageTransition && existing.Role == RoleStage && options.Role == RoleShip &&
					existing.SessionID == options.SessionID && existing.PID == pid && strings.EqualFold(existing.Host, host) {
					if existing.Status != StatusActive || existing.Phase != PhaseExecuting {
						return nil, leaseInput(SessionMismatch, "Stage lease must be active and executing for Ship takeover", nil)
					}
					base := options.BaseSHA
					if base == "" {
						base = existing.BaseSHA
					}
					existing.Role = RoleShip
					existing.PRMode = mode
					existing.Phase = PhaseExecuting
					if options.BaseSHA != "" {
						existing.BaseSHA = options.BaseSHA
					}
					if options.AnchorSHA != "" {
						existing.AnchorSHA = options.AnchorSHA
					}
					existing.MergeSHA = ""
					existing.InBranchClosedAtUTC = ""
					existing.BriefEmitted = false
					existing.BriefTokens = 0
					existing.UpdatedAtUTC = utcNow()
					if err := commitStageTakeover(root, existing, base); err != nil {
						return nil, err
					}
					if existing.Attempt == 1 {
						brief, err := emitBriefLocked(ctx, canonical, root, existing, options.Brief)
						if err != nil {
							slog.Warn("shipment brief unavailable after Stage takeover", "error", err)
						} else {
							existing.BriefEmitted = true
							existing.BriefTokens = brief.Tokens
							existing.UpdatedAtUTC = utcNow()
							if err := writeLease(root, existing); err != nil {
								slog.Warn("shipment brief state unavailable after Stage takeover", "error", err)
							}
						}
					}
					return existing, nil
				}
				return nil, leaseInput(SessionMismatch, "shipment lease role does not match the requested role", nil)
			}
			lease, err := reacquireExisting(ctx, root, canonical, existing, options.SessionID, pid, host, options.Brief)
			if err != nil {
				return nil, err
			}
			if normalizeMode {
				lease.UpdatedAtUTC = utcNow()
				if err := writeLease(root, lease); err != nil {
					return nil, err
				}
			}
			return lease, nil
		}
		now := utcNow()
		lease := &Lease{
			SchemaVersion: LeaseSchemaVersion,
			ShipmentID:    options.ShipmentID,
			SessionID:     options.SessionID,
			Role:          options.Role,
			PID:           pid,
			Host:          host,
			PRMode:        options.PRMode,
			Attempt:       1,
			Status:        StatusActive,
			Phase:         PhaseExecuting,
			StartedAtUTC:  now,
			UpdatedAtUTC:  now,
			BaseSHA:       options.BaseSHA,
			AnchorSHA:     options.AnchorSHA,
			History:       []AttemptRecord{},
			Usage:         SessionUsage{EvidenceClass: EvidenceUnavailable},
		}
		brief, err := emitBriefLocked(ctx, canonical, root, lease, options.Brief)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			slog.Warn("shipment brief unavailable during session acquire", "error", err)
		} else {
			lease.BriefEmitted = true
			lease.BriefTokens = brief.Tokens
		}
		if err := writeLease(root, lease); err != nil {
			return nil, err
		}
		return lease, nil
	})
}

// Resume attests a checkpoint, archives the prior attempt, and begins a new attempt.
func Resume(ctx context.Context, workspaceRoot string, options ResumeOptions) (*Lease, error) {
	if options.Role == "" {
		options.Role = RoleShip
	}
	return withSessionRoot(ctx, workspaceRoot, func(root *os.Root, canonical string) (*Lease, error) {
		if err := validateResumeInput(options); err != nil {
			return nil, err
		}
		pid := options.PID
		if pid == 0 {
			pid = os.Getpid()
		}
		if err := validatePID(pid); err != nil {
			return nil, err
		}
		leases, err := readLeases(root)
		if err != nil {
			return nil, err
		}
		lease, found := findLease(leases, options.ShipmentID)
		if !found {
			return nil, leaseInput(SessionRecoveryRequired, "shipment has no lease to resume", nil)
		}
		if lease.Status != StatusActive {
			return nil, leaseInput(SessionAlreadyClosed, "closed lease cannot be resumed", nil)
		}
		liveness := shipmentclose.CheckRecordedProcessLiveness(shipmentclose.ProcessIdentity{
			PID: lease.PID, Host: lease.Host,
		})
		if liveness.Alive && options.ConfirmOwnerDead {
			return nil, leaseInput(SessionAlreadyActive, "--confirm-owner-dead refused because the recorded owner is alive", nil)
		}
		if !liveness.Alive && !liveness.ProvablyDead && !options.ConfirmOwnerDead {
			return nil, leaseInput(SessionRecoveryRequired, "foreign-host owner liveness is unverified; confirmation required", nil)
		}
		if activeCascadeHolder(canonical, lease.ShipmentID) {
			return nil, leaseInput(SessionAlreadyActive, "an active cascade-close pair lock protects this shipment", nil)
		}
		sameLiveOwner := liveness.Alive && lease.PID == pid && strings.EqualFold(lease.Host, normalizeHost(options.Host))
		if (liveness.Alive && options.ConfirmOwnerDead) || (liveness.Alive && !sameLiveOwner) {
			return nil, leaseInput(SessionAlreadyActive, "recorded session owner is still alive", nil)
		}
		if lease.Role != options.Role {
			return nil, leaseInput(SessionMismatch, "resume role does not match the active lease", nil)
		}
		mode, _, err := ResolveLeasePRMode(canonical, lease, options.PRMode)
		if err != nil {
			return nil, leaseInput(SessionInvalidInput, "invalid resume PR mode", err)
		}
		if err := attestCheckpoint(canonical, options.Checkpoint, options.Role, options.ShipmentID, lease.SessionID, options.SessionID); err != nil {
			return nil, err
		}
		if err := rejectSessionReuse(options.ShipmentID, options.SessionID, leases); err != nil {
			return nil, err
		}
		now := utcNow()
		lease.History = append(lease.History, AttemptRecord{
			Attempt: lease.Attempt, SessionID: lease.SessionID, PID: lease.PID, Host: lease.Host,
			StartedAtUTC: lease.StartedAtUTC, ArchivedAtUTC: now, ResumeCheckpoint: options.Checkpoint,
			Usage: lease.Usage,
		})
		lease.Attempt++
		lease.SessionID = options.SessionID
		lease.Role = options.Role
		lease.PID = pid
		lease.Host = normalizeHost(options.Host)
		lease.StartedAtUTC = now
		lease.UpdatedAtUTC = now
		lease.BriefEmitted = false
		lease.BriefSkippedOnResume = true
		lease.Usage = SessionUsage{EvidenceClass: EvidenceUnavailable}
		lease.PRMode = mode
		if err := writeLease(root, lease); err != nil {
			return nil, err
		}
		return lease, nil
	})
}

// Verify reports the active lease and rejects stale, missing, or reused identities.
func Verify(ctx context.Context, workspaceRoot string, options VerifyOptions) (*Lease, error) {
	return withSessionRootRead(ctx, workspaceRoot, func(root *os.Root) (*Lease, error) {
		lease, err := verifiedLease(root, options.ShipmentID, options.SessionID)
		if err != nil {
			return nil, err
		}
		leases, err := readLeases(root)
		if err != nil {
			return nil, err
		}
		if err := rejectSessionReuse(options.ShipmentID, options.SessionID, leases); err != nil {
			return nil, err
		}
		return lease, nil
	})
}

// Status reads one session lease without requiring an active owner identity.
func Status(ctx context.Context, workspaceRoot, shipmentID string) (*Lease, error) {
	return withSessionRootRead(ctx, workspaceRoot, func(root *os.Root) (*Lease, error) {
		if _, err := gates.ValidateClosureID(shipmentID, "shipment_id"); err != nil {
			return nil, leaseInput(SessionInvalidInput, "invalid shipment identifier", err)
		}
		lease, err := readLease(root, shipmentID)
		if err != nil {
			return nil, err
		}
		return lease, nil
	})
}

// ListSessions returns every valid lease in shipment identifier order.
func ListSessions(ctx context.Context, workspaceRoot string) ([]Lease, error) {
	return withSessionRootRead(ctx, workspaceRoot, func(root *os.Root) ([]Lease, error) {
		return readLeases(root)
	})
}

// RecordUsage persists an incremental usage snapshot for the active attempt.
func RecordUsage(ctx context.Context, workspaceRoot string, options RecordUsageOptions) (*Lease, error) {
	return withSessionRoot(ctx, workspaceRoot, func(root *os.Root, _ string) (*Lease, error) {
		lease, err := verifiedLease(root, options.ShipmentID, options.SessionID)
		if err != nil {
			return nil, err
		}
		if err := validateUsage(options.Usage); err != nil {
			return nil, err
		}
		lease.Usage = options.Usage
		lease.UpdatedAtUTC = utcNow()
		if err := writeLease(root, lease); err != nil {
			return nil, err
		}
		return lease, nil
	})
}

// MarkInBranchClosed transitions an active lease into the merge-protected close phase.
func MarkInBranchClosed(ctx context.Context, workspaceRoot string, options MarkInBranchClosedOptions) (*Lease, error) {
	return withSessionRoot(ctx, workspaceRoot, func(root *os.Root, _ string) (*Lease, error) {
		lease, err := verifiedLease(root, options.ShipmentID, options.SessionID)
		if err != nil {
			return nil, err
		}
		if lease.Status != StatusActive {
			return nil, leaseInput(SessionMismatch, "lease is not active", nil)
		}
		if lease.PRMode != "combined" {
			return nil, leaseInput(SessionMismatch, "in_branch_closed is only valid for combined PR mode", nil)
		}
		anchor := options.AnchorSHA
		if anchor == "" {
			anchor = lease.AnchorSHA
		}
		if !sha40Pattern.MatchString(anchor) {
			return nil, leaseInput(SessionMismatch, "in_branch_closed requires a recorded or supplied 40-hex anchor", nil)
		}
		if lease.Phase == PhaseInBranchClosed {
			reanchoring := !strings.EqualFold(anchor, lease.AnchorSHA)
			if reanchoring && !options.AllowReanchor {
				return nil, leaseInput(SessionMismatch, "in_branch_closed anchor does not match the persisted anchor", nil)
			}
			if reanchoring && !strings.EqualFold(options.PreviousAnchorSHA, lease.AnchorSHA) {
				return nil, leaseInput(SessionMismatch, "in_branch_closed reanchor previous anchor does not match the persisted anchor", nil)
			}
			if options.BaseSHA != "" && lease.BaseSHA != "" && options.BaseSHA != lease.BaseSHA {
				return nil, leaseInput(SessionMismatch, "in_branch_closed base does not match the persisted base", nil)
			}
			if reanchoring {
				lease.AnchorSHA = anchor
				lease.UpdatedAtUTC = utcNow()
				if err := writeLease(root, lease); err != nil {
					return nil, err
				}
			}
			return lease, nil
		}
		if options.AnchorSHA != "" {
			if lease.AnchorSHA != "" {
				if !strings.EqualFold(options.AnchorSHA, lease.AnchorSHA) {
					return nil, leaseInput(SessionMismatch, "initial in_branch_closed anchor does not match the persisted anchor", nil)
				}
			} else {
				lease.AnchorSHA = options.AnchorSHA
			}
		}
		if options.BaseSHA != "" {
			lease.BaseSHA = options.BaseSHA
		}
		now := utcNow()
		lease.Phase = PhaseInBranchClosed
		lease.InBranchClosedAtUTC = now
		lease.UpdatedAtUTC = now
		if err := writeLease(root, lease); err != nil {
			return nil, err
		}
		return lease, nil
	})
}

// Release closes an active lease after any required merge ancestry proof.
func Release(ctx context.Context, workspaceRoot string, options ReleaseOptions) (*Lease, error) {
	return withSessionRoot(ctx, workspaceRoot, func(root *os.Root, canonical string) (*Lease, error) {
		lease, err := readLease(root, options.ShipmentID)
		if err != nil {
			var leaseErr *LeaseError
			if errors.As(err, &leaseErr) && leaseErr.Code == SessionPersistenceFailure {
				return nil, leaseInput(SessionMismatch, "active lease was not found", err)
			}
			return nil, err
		}
		if strings.TrimSpace(options.SessionID) == "" || lease.SessionID != options.SessionID {
			return nil, leaseInput(SessionMismatch, "lease is missing, closed, or owned by another session", nil)
		}
		if lease.PRMode == "" {
			mode, _, err := ResolveLeasePRMode(canonical, lease, "")
			if err != nil {
				return nil, leaseInput(SessionInvalidInput, "invalid release PR mode", err)
			}
			lease.PRMode = mode
		}
		if lease.Status == StatusClosed {
			anchor := ""
			anchorMatches := true
			if lease.PRMode == "combined" {
				anchor = lease.AnchorSHA
				anchorMatches = options.AnchorSHA == "" ||
					(sha40Pattern.MatchString(options.AnchorSHA) && strings.EqualFold(options.AnchorSHA, lease.AnchorSHA))
			}
			if !sha40Pattern.MatchString(options.MergeSHA) ||
				!strings.EqualFold(options.MergeSHA, lease.MergeSHA) ||
				!anchorMatches {
				return nil, leaseInput(SessionMismatch, "closed lease does not match the release identity and merge proof", nil)
			}
			if err := verifyMergeAncestry(ctx, canonical, options.MergeSHA, anchor); err != nil {
				return nil, leaseInput(SessionReleasePreMerge, "closed lease merge proof was not verified", err)
			}
			return lease, nil
		}
		if lease.Status != StatusActive {
			return nil, leaseInput(SessionMismatch, "lease is missing, closed, or owned by another session", nil)
		}
		combined := lease.PRMode == "combined"
		split := lease.PRMode == "split"
		if combined && lease.Phase != PhaseInBranchClosed {
			return nil, leaseInput(SessionReleasePreMerge, "combined release requires in_branch_closed phase", nil)
		}
		if lease.Phase == PhaseInBranchClosed {
			if !sha40Pattern.MatchString(options.MergeSHA) || !sha40Pattern.MatchString(lease.AnchorSHA) {
				return nil, leaseInput(SessionReleasePreMerge, "in-branch release requires --merge-sha and a recorded 40-hex anchor", nil)
			}
			if options.AnchorSHA != "" &&
				(!sha40Pattern.MatchString(options.AnchorSHA) || !strings.EqualFold(options.AnchorSHA, lease.AnchorSHA)) {
				return nil, leaseInput(SessionReleasePreMerge, "release anchor does not exactly match the persisted in-branch anchor", nil)
			}
			if err := verifyMergeAncestry(ctx, canonical, options.MergeSHA, lease.AnchorSHA); err != nil {
				return nil, leaseInput(SessionReleasePreMerge, "merge ancestry was not verified", err)
			}
			lease.MergeSHA = options.MergeSHA
		} else if split {
			if !sha40Pattern.MatchString(options.MergeSHA) {
				return nil, leaseInput(SessionReleasePreMerge, "split release requires --merge-sha as a 40-hex merge commit", nil)
			}
			if err := verifyMergeAncestry(ctx, canonical, options.MergeSHA, ""); err != nil {
				return nil, leaseInput(SessionReleasePreMerge, "split merge proof was not verified", err)
			}
			lease.MergeSHA = options.MergeSHA
		}
		usage, supplied, err := releaseUsage(options, lease.Usage)
		if err != nil {
			return nil, err
		}
		if supplied {
			lease.Usage = usage
		}
		now := utcNow()
		lease.Status = StatusClosed
		lease.ClosedAtUTC = now
		lease.UpdatedAtUTC = now
		if err := writeLease(root, lease); err != nil {
			return nil, err
		}
		return lease, nil
	})
}

func reacquireExisting(ctx context.Context, root *os.Root, canonical string, lease *Lease, sessionID string, pid int, host string, briefOptions BriefOptions) (*Lease, error) {
	if lease.Status == StatusClosed {
		return nil, leaseInput(SessionAlreadyClosed, "shipment lease is already closed", nil)
	}
	liveness := shipmentclose.CheckRecordedProcessLiveness(shipmentclose.ProcessIdentity{PID: lease.PID, Host: lease.Host})
	if liveness.ProvablyDead {
		return nil, leaseInput(SessionRecoveryRequired, "recorded owner is provably dead", nil)
	}
	exact := lease.SessionID == sessionID && lease.PID == pid && strings.EqualFold(lease.Host, host)
	if !exact {
		return nil, leaseInput(SessionAlreadyActive, "shipment already has an active owner", nil)
	}
	if lease.Attempt == 1 && !lease.BriefEmitted {
		brief, err := emitBriefLocked(ctx, canonical, root, lease, briefOptions)
		if err != nil {
			if ctx.Err() != nil {
				return nil, err
			}
			slog.Warn("shipment brief unavailable during session reacquire", "error", err)
			return lease, nil
		}
		lease.BriefEmitted = true
		lease.BriefTokens = brief.Tokens
		lease.UpdatedAtUTC = utcNow()
		if err := writeLease(root, lease); err != nil {
			return nil, err
		}
	}
	return lease, nil
}

func verifiedLease(root *os.Root, shipmentID, sessionID string) (*Lease, error) {
	if strings.TrimSpace(sessionID) == "" {
		return nil, leaseInput(SessionMismatch, "session_id is required", nil)
	}
	lease, err := readLease(root, shipmentID)
	if err != nil {
		var leaseErr *LeaseError
		if errors.As(err, &leaseErr) && leaseErr.Code == SessionPersistenceFailure {
			return nil, leaseInput(SessionMismatch, "active lease was not found", err)
		}
		return nil, err
	}
	if lease.Status != StatusActive || lease.SessionID != sessionID {
		return nil, leaseInput(SessionMismatch, "lease is missing, closed, or owned by another session", nil)
	}
	return lease, nil
}

func validateAcquireInput(options AcquireOptions) error {
	if err := validateIdentity(options.ShipmentID, options.SessionID, options.Role); err != nil {
		return err
	}
	if options.PRMode != "" && options.PRMode != "combined" && options.PRMode != "split" {
		return leaseInput(SessionInvalidInput, "pr_mode must be combined or split", nil)
	}
	return validateLocalHost(options.Host)
}

func validateResumeInput(options ResumeOptions) error {
	if err := validateIdentity(options.ShipmentID, options.SessionID, options.Role); err != nil {
		return err
	}
	if strings.TrimSpace(options.Checkpoint) == "" {
		return leaseInput(SessionInvalidInput, "checkpoint filename is required", nil)
	}
	return validateLocalHost(options.Host)
}

func validateIdentity(shipmentID, sessionID string, role SessionRole) error {
	if _, err := gates.ValidateClosureID(shipmentID, "shipment_id"); err != nil {
		return leaseInput(SessionInvalidInput, "invalid shipment identifier", err)
	}
	if !sessionIDPattern.MatchString(sessionID) || !utf8.ValidString(sessionID) {
		return leaseInput(SessionInvalidInput, "invalid session identifier", nil)
	}
	if role != RoleShip && role != RoleStage {
		return leaseInput(SessionInvalidInput, "role must be ship or stage", nil)
	}
	return nil
}

func validatePID(pid int) error {
	if pid <= 1 || !shipmentclose.IsProcessAlive(pid) {
		return leaseInput(SessionInvalidInput, "pid must be greater than one and alive on this host", nil)
	}
	return nil
}

func validateLocalHost(host string) error {
	if host == "" {
		return nil
	}
	if !strings.EqualFold(strings.TrimSpace(host), shipmentclose.CurrentHost()) {
		return leaseInput(SessionInvalidInput, "host must identify the local host", nil)
	}
	return nil
}

func validateUsage(usage SessionUsage) error {
	if usage.InputTokens < 0 || usage.CacheReadTokens < 0 || usage.OutputTokens < 0 || usage.Turns < 0 ||
		usage.AICCost < 0 || math.IsNaN(usage.AICCost) || math.IsInf(usage.AICCost, 0) {
		return leaseInput(SessionInvalidInput, "usage counters must be non-negative", nil)
	}
	switch usage.EvidenceClass {
	case EvidenceExact, EvidenceApproximate, EvidenceUnavailable:
		return nil
	default:
		return leaseInput(SessionInvalidInput, "unsupported usage evidence class", nil)
	}
}

func releaseUsage(options ReleaseOptions, prior SessionUsage) (SessionUsage, bool, error) {
	if options.Usage != nil {
		return *options.Usage, true, validateUsage(*options.Usage)
	}
	supplied := options.EvidenceClass != "" || options.InputTokens != 0 ||
		options.CacheReadTokens != 0 || options.OutputTokens != 0 || options.Turns != 0 || options.AICCost != 0
	if !supplied {
		return prior, false, nil
	}
	usage := SessionUsage{
		InputTokens: options.InputTokens, CacheReadTokens: options.CacheReadTokens,
		OutputTokens: options.OutputTokens, Turns: options.Turns, AICCost: options.AICCost,
		EvidenceClass: options.EvidenceClass,
	}
	if usage.EvidenceClass == "" {
		usage.EvidenceClass = EvidenceUnavailable
	}
	return usage, true, validateUsage(usage)
}

func rejectSessionReuse(shipmentID, sessionID string, leases []Lease) error {
	for i := range leases {
		if leases[i].ShipmentID == shipmentID {
			continue
		}
		if leases[i].SessionID == sessionID {
			return leaseInput(MultiShipmentSessionReuse, "session_id is used by another shipment", nil)
		}
		for _, attempt := range leases[i].History {
			if attempt.SessionID == sessionID {
				return leaseInput(MultiShipmentSessionReuse, "session_id is present in another shipment's history", nil)
			}
		}
	}
	return nil
}

func rejectOtherActive(shipmentID string, leases []Lease) error {
	for i := range leases {
		lease := &leases[i]
		if lease.ShipmentID == shipmentID || lease.Status != StatusActive {
			continue
		}
		liveness := shipmentclose.CheckRecordedProcessLiveness(shipmentclose.ProcessIdentity{PID: lease.PID, Host: lease.Host})
		if liveness.Alive || !liveness.ProvablyDead {
			return leaseInput(OtherShipmentSessionActive, "another shipment has an active or unverified owner", nil)
		}
	}
	return nil
}

func findLease(leases []Lease, shipmentID string) (*Lease, bool) {
	for i := range leases {
		if leases[i].ShipmentID == shipmentID {
			return &leases[i], true
		}
	}
	return nil, false
}

func withSessionRoot[T any](ctx context.Context, workspaceRoot string, operation func(*os.Root, string) (T, error)) (T, error) {
	var zero T
	canonical, err := resolveWorkspaceRoot(workspaceRoot)
	if err != nil {
		return zero, err
	}
	root, closeRoot, err := openSessionRoot(canonical)
	if err != nil {
		return zero, err
	}
	defer closeRoot()
	release, err := acquireSessionAdmissionLock(ctx, root)
	if err != nil {
		return zero, err
	}
	defer release()
	return operation(root, canonical)
}

func withSessionRootRead[T any](ctx context.Context, workspaceRoot string, operation func(*os.Root) (T, error)) (T, error) {
	var zero T
	canonical, err := resolveWorkspaceRoot(workspaceRoot)
	if err != nil {
		return zero, err
	}
	root, closeRoot, err := openSessionRoot(canonical)
	if err != nil {
		return zero, err
	}
	defer closeRoot()
	if err := ctx.Err(); err != nil {
		return zero, err
	}
	return operation(root)
}

func acquireSessionAdmissionLock(ctx context.Context, root *os.Root) (func(), error) {
	for {
		if testHookBeforeSessionAdmissionLock != nil {
			testHookBeforeSessionAdmissionLock()
		}
		release, err := safefs.AcquireOSLockFileInRoot(ctx, root, admissionLock)
		if err == nil {
			return release, nil
		}
		if !errors.Is(err, safefs.ErrRecordingActive) {
			return nil, leaseInput(SessionPersistenceFailure, "acquire session admission lock", err)
		}
		timer := time.NewTimer(admissionRetry)
		select {
		case <-ctx.Done():
			timer.Stop()
			return nil, leaseInput(SessionAlreadyActive, "session admission remained contended", ctx.Err())
		case <-timer.C:
		}
	}
}

func resolveWorkspaceRoot(raw string) (string, error) {
	if raw == "" || strings.ContainsRune(raw, 0) || strings.HasPrefix(raw, `\\`) ||
		strings.HasPrefix(raw, "//") || strings.HasPrefix(raw, `\`) {
		return "", leaseInput(SessionWorkspaceRejected, "workspace root uses an unsafe UNC/device/root-relative path", nil)
	}
	volume := filepath.VolumeName(raw)
	if volume != "" {
		rest := strings.TrimPrefix(raw, volume)
		if rest == "" || !filepath.IsAbs(raw) {
			return "", leaseInput(SessionWorkspaceRejected, "drive-relative workspace root is forbidden", nil)
		}
	}
	if !filepath.IsAbs(raw) {
		abs, err := filepath.Abs(raw)
		if err != nil {
			return "", leaseInput(SessionWorkspaceRejected, "resolve workspace root", err)
		}
		raw = abs
	}
	clean := filepath.Clean(raw)
	if err := rejectLinkedComponents(clean); err != nil {
		return "", err
	}
	canonical, err := filepath.EvalSymlinks(clean)
	if err != nil {
		return "", leaseInput(SessionWorkspaceRejected, "canonicalize workspace root", err)
	}
	gsdRaw := filepath.Join(clean, ".gsd")
	info, err := os.Lstat(gsdRaw)
	if err != nil || !info.IsDir() || backlogroot.IsSymlinkOrReparsePoint(gsdRaw) {
		return "", leaseInput(SessionWorkspaceRejected, ".gsd must be a real directory inside the workspace", err)
	}
	gsdCanonical, err := filepath.EvalSymlinks(gsdRaw)
	if err != nil {
		return "", leaseInput(SessionWorkspaceRejected, "canonicalize .gsd", err)
	}
	rel, err := filepath.Rel(canonical, gsdCanonical)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return "", leaseInput(SessionWorkspaceRejected, ".gsd resolves outside the workspace", err)
	}
	return canonical, nil
}

func rejectLinkedComponents(root string) error {
	volume := filepath.VolumeName(root)
	rest := strings.TrimPrefix(root, volume)
	current := volume + string(filepath.Separator)
	for _, component := range strings.FieldsFunc(rest, func(r rune) bool { return r == '/' || r == '\\' }) {
		current = filepath.Join(current, component)
		info, err := os.Lstat(current)
		if err != nil {
			return leaseInput(SessionWorkspaceRejected, "inspect workspace path component", err)
		}
		if backlogroot.IsSymlinkOrReparsePoint(current) || info.Mode()&os.ModeSymlink != 0 {
			return leaseInput(SessionWorkspaceRejected, "workspace root traverses a symlink or reparse point", nil)
		}
	}
	return nil
}

func ensureSessionDir(canonical, sessionDir string) error {
	components := []string{filepath.Join(canonical, ".gsd", "runtime"), sessionDir}
	for _, component := range components {
		if info, err := os.Lstat(component); err == nil {
			if backlogroot.IsSymlinkOrReparsePoint(component) || !info.IsDir() {
				return leaseInput(SessionWorkspaceRejected, "runtime session path is not a real directory", nil)
			}
		} else if errors.Is(err, fs.ErrNotExist) {
			if err := os.Mkdir(component, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
				return leaseInput(SessionPersistenceFailure, "create runtime session directory", err)
			}
		} else {
			return leaseInput(SessionPersistenceFailure, "inspect runtime session directory", err)
		}
	}
	return nil
}

func openSessionRoot(canonical string) (*os.Root, func(), error) {
	workspace, err := openPinnedAbsoluteDirectory(canonical)
	if err != nil {
		return nil, nil, err
	}
	gsd, err := openPinnedChildDirectory(workspace, ".gsd", false, nil)
	if err != nil {
		_ = workspace.Close()
		return nil, nil, err
	}
	runtimeRoot, err := openPinnedChildDirectory(gsd, "runtime", true, nil)
	if err != nil {
		_ = gsd.Close()
		_ = workspace.Close()
		return nil, nil, err
	}
	sessions, err := openPinnedChildDirectory(runtimeRoot, "sessions", true, testHookAfterSessionPathCheck)
	if err != nil {
		_ = runtimeRoot.Close()
		_ = gsd.Close()
		_ = workspace.Close()
		return nil, nil, err
	}
	closeRoot := func() {
		_ = sessions.Close()
		_ = runtimeRoot.Close()
		_ = gsd.Close()
		_ = workspace.Close()
	}
	return sessions, closeRoot, nil
}

func openRuntimeRoot(canonical string) (*os.Root, func(), error) {
	workspace, err := openPinnedAbsoluteDirectory(canonical)
	if err != nil {
		return nil, nil, err
	}
	gsd, err := openPinnedChildDirectory(workspace, ".gsd", false, nil)
	if err != nil {
		_ = workspace.Close()
		return nil, nil, err
	}
	runtimeRoot, err := openPinnedChildDirectory(gsd, "runtime", true, nil)
	if err != nil {
		_ = gsd.Close()
		_ = workspace.Close()
		return nil, nil, err
	}
	closeRoot := func() {
		_ = runtimeRoot.Close()
		_ = gsd.Close()
		_ = workspace.Close()
	}
	return runtimeRoot, closeRoot, nil
}

func openPinnedAbsoluteDirectory(path string) (*os.Root, error) {
	before, err := os.Lstat(path)
	if err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "inspect pinned workspace directory", err)
	}
	if !before.IsDir() || before.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, leaseInput(SessionWorkspaceRejected, "workspace directory is not a real directory", nil)
	}
	root, err := os.OpenRoot(path)
	if err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "open pinned workspace directory", err)
	}
	dot, openErr := root.Open(".")
	if openErr != nil {
		_ = root.Close()
		return nil, leaseInput(SessionPersistenceFailure, "inspect pinned workspace handle", openErr)
	}
	opened, statErr := dot.Stat()
	_ = dot.Close()
	after, pathErr := os.Lstat(path)
	if statErr != nil || pathErr != nil || !before.IsDir() || !opened.IsDir() || !after.IsDir() ||
		!os.SameFile(before, opened) || !os.SameFile(before, after) {
		_ = root.Close()
		return nil, leaseInput(SessionWorkspaceRejected, "workspace directory changed while it was being opened", nil)
	}
	return root, nil
}

func openPinnedChildDirectory(parent *os.Root, leaf string, create bool, afterPathCheck func()) (*os.Root, error) {
	before, err := parent.Lstat(leaf)
	if errors.Is(err, fs.ErrNotExist) && create {
		if err := parent.Mkdir(leaf, 0o700); err != nil && !errors.Is(err, fs.ErrExist) {
			return nil, leaseInput(SessionPersistenceFailure, "create runtime directory", err)
		}
		before, err = parent.Lstat(leaf)
	}
	if err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "inspect runtime directory", err)
	}
	if !before.IsDir() || before.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
		return nil, leaseInput(SessionWorkspaceRejected, "runtime path is not a real directory", nil)
	}
	if afterPathCheck != nil {
		afterPathCheck()
	}
	child, err := parent.OpenRoot(leaf)
	if err != nil {
		return nil, leaseInput(SessionWorkspaceRejected, "open pinned runtime directory", err)
	}
	dot, openErr := child.Open(".")
	if openErr != nil {
		_ = child.Close()
		return nil, leaseInput(SessionPersistenceFailure, "inspect pinned runtime handle", openErr)
	}
	opened, statErr := dot.Stat()
	_ = dot.Close()
	after, pathErr := parent.Lstat(leaf)
	if statErr != nil || pathErr != nil || !opened.IsDir() || !after.IsDir() ||
		!os.SameFile(before, opened) || !os.SameFile(before, after) {
		_ = child.Close()
		return nil, leaseInput(SessionWorkspaceRejected, "runtime directory changed while it was being opened", nil)
	}
	return child, nil
}

func enforceSessions(canonical string) (bool, error) {
	root, err := os.OpenRoot(canonical)
	if err != nil {
		return false, err
	}
	defer func() { _ = root.Close() }()
	info, err := root.Lstat(".gsd/config.yaml")
	if errors.Is(err, fs.ErrNotExist) {
		return true, nil
	}
	if err != nil {
		return false, err
	}
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return false, errors.New("session configuration is not a regular file")
	}
	raw, err := readRootFile(root, ".gsd/config.yaml", 1<<20)
	if err != nil {
		return false, err
	}
	if len(raw) > 1<<20 {
		return false, errors.New("session configuration exceeds size bound")
	}
	var config struct {
		Workflow struct {
			Enforce *bool `yaml:"enforce_session_per_shipment"`
		} `yaml:"workflow"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return false, err
	}
	if config.Workflow.Enforce == nil {
		return true, nil
	}
	return *config.Workflow.Enforce, nil
}

func readLeases(root *os.Root) ([]Lease, error) {
	entries, err := fs.ReadDir(root.FS(), ".")
	if err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "enumerate session leases", err)
	}
	leases := make([]Lease, 0, len(entries))
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		info, err := root.Lstat(entry.Name())
		if err != nil || info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() {
			return nil, leaseInput(SessionPersistenceFailure, "session lease is not a regular rooted file", err)
		}
		lease, err := readLeaseLeaf(root, entry.Name())
		if err != nil {
			return nil, err
		}
		leases = append(leases, *lease)
	}
	return leases, nil
}

func readLease(root *os.Root, shipmentID string) (*Lease, error) {
	if _, err := gates.ValidateClosureID(shipmentID, "shipment_id"); err != nil {
		return nil, leaseInput(SessionInvalidInput, "invalid shipment identifier", err)
	}
	return readLeaseLeaf(root, shipmentID+".json")
}

func readLeaseLeaf(root *os.Root, leaf string) (*Lease, error) {
	info, err := root.Lstat(leaf)
	if err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "read session lease", err)
	}
	if info.Mode()&os.ModeSymlink != 0 || !info.Mode().IsRegular() || info.Size() > maxLeaseBytes {
		return nil, leaseInput(SessionPersistenceFailure, "session lease file is unsafe or too large", nil)
	}
	raw, err := readRootFile(root, leaf, maxLeaseBytes)
	if err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "read session lease", err)
	}
	if len(raw) > maxLeaseBytes {
		return nil, leaseInput(SessionPersistenceFailure, "session lease exceeds size bound", nil)
	}
	var lease Lease
	decoder := json.NewDecoder(strings.NewReader(string(raw)))
	decoder.DisallowUnknownFields()
	if err := decoder.Decode(&lease); err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "decode session lease", err)
	}
	if err := decoder.Decode(&struct{}{}); err != io.EOF {
		return nil, leaseInput(SessionPersistenceFailure, "session lease has trailing JSON", err)
	}
	if err := validatePersistedLease(&lease); err != nil {
		return nil, leaseInput(SessionPersistenceFailure, "session lease schema is invalid", err)
	}
	expectedLeaf := lease.ShipmentID + ".json"
	if expectedLeaf != leaf {
		return nil, leaseInput(SessionPersistenceFailure, "session lease filename does not match its shipment", nil)
	}
	if lease.Usage.EvidenceClass == "" {
		lease.Usage.EvidenceClass = EvidenceUnavailable
	}
	return &lease, nil
}

func validatePersistedLease(lease *Lease) error {
	if lease == nil || lease.SchemaVersion != LeaseSchemaVersion || lease.Attempt < 1 || lease.History == nil {
		return errors.New("schema version, attempt, or history is invalid")
	}
	if _, err := gates.ValidateClosureID(lease.ShipmentID, "shipment_id"); err != nil {
		return err
	}
	if !sessionIDPattern.MatchString(lease.SessionID) || (lease.Role != RoleShip && lease.Role != RoleStage) {
		return errors.New("session identity is invalid")
	}
	if lease.PID <= 1 || strings.TrimSpace(lease.Host) == "" {
		return errors.New("owner identity is invalid")
	}
	if lease.Status != StatusActive && lease.Status != StatusClosed {
		return errors.New("lease status is invalid")
	}
	if lease.Phase != PhaseExecuting && lease.Phase != PhaseInBranchClosed {
		return errors.New("lease phase is invalid")
	}
	if lease.PRMode != "" && lease.PRMode != "combined" && lease.PRMode != "split" {
		return errors.New("pr mode is invalid")
	}
	if lease.BriefTokens < 0 || lease.BriefEmitted && lease.BriefTokens > maxBriefTokens {
		return errors.New("brief token projection is invalid")
	}
	if err := validateUsage(lease.Usage); err != nil {
		return err
	}
	if lease.Attempt != len(lease.History)+1 {
		return errors.New("attempt lineage is not contiguous")
	}
	for index, attempt := range lease.History {
		if attempt.Attempt != index+1 || !sessionIDPattern.MatchString(attempt.SessionID) ||
			attempt.PID <= 1 || strings.TrimSpace(attempt.Host) == "" {
			return errors.New("history identity is invalid")
		}
		if err := validateUsage(attempt.Usage); err != nil {
			return err
		}
	}
	return nil
}

func writeLease(root *os.Root, lease *Lease) error {
	raw, err := json.MarshalIndent(lease, "", "  ")
	if err != nil {
		return leaseInput(SessionPersistenceFailure, "encode session lease", err)
	}
	raw = append(raw, '\n')
	leaf := lease.ShipmentID + ".json"
	if err := writeRootedFile(root, leaf, raw, 0o600); err != nil {
		return leaseInput(SessionPersistenceFailure, "replace session lease", err)
	}
	return nil
}

func readRootFile(root *os.Root, leaf string, limit int64) ([]byte, error) {
	info, err := root.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return nil, errors.New("rooted file is not a regular single-link file")
	}
	file, err := root.Open(leaf)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	if err := safefs.InspectRegularSingleLinkFile(file); err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("rooted file changed between inspection and open")
	}
	after, err := root.Lstat(leaf)
	if err != nil || !os.SameFile(info, after) {
		return nil, errors.New("rooted file changed while it was being opened")
	}
	return io.ReadAll(io.LimitReader(file, limit+1))
}

func attestCheckpoint(workspace, checkpointName string, role SessionRole, shipmentID, priorSessionID, newSessionID string) error {
	backlogRoot, err := backlogroot.Resolve(workspace, nil)
	if err != nil {
		return leaseInput(SessionCheckpointAttestFailed, "resolve checkpoint store", err)
	}
	candidate := filepath.ToSlash(filepath.Clean(checkpointName))
	if strings.Contains(candidate, "..") || filepath.IsAbs(checkpointName) {
		return leaseInput(SessionCheckpointAttestFailed, "checkpoint filename is unsafe", nil)
	}
	if !strings.HasPrefix(candidate, "checkpoints/") && !strings.HasPrefix(candidate, "archive/checkpoints/") {
		candidate = "checkpoints/" + candidate
	}
	root, err := openPinnedAbsoluteDirectory(backlogRoot)
	if err != nil {
		return leaseInput(SessionCheckpointAttestFailed, "open pinned checkpoint store", err)
	}
	defer func() { _ = root.Close() }()
	raw, err := readPinnedRelativeFile(root, candidate, 1<<20)
	if err != nil {
		return leaseInput(SessionCheckpointAttestFailed, "pin attested checkpoint", err)
	}
	pinned := checkpoint.ClassifyBytes(raw, checkpoint.OriginHistorical)
	if pinned.Blocking || pinned.Class != checkpoint.ClassValid {
		return leaseInput(SessionCheckpointAttestFailed, "pinned checkpoint is not scan-valid V1", nil)
	}
	report, err := checkpoint.Scan(workspace)
	if err != nil {
		return leaseInput(SessionCheckpointAttestFailed, "checkpoint scan failed", err)
	}
	if testHookAfterCheckpointScan != nil {
		testHookAfterCheckpointScan()
	}
	if report.Blocking.Count != 0 {
		return leaseInput(SessionCheckpointAttestFailed, "checkpoint scan contains blocking records", nil)
	}
	found := false
	for _, valid := range report.Valid.Files {
		if valid == candidate {
			found = true
			break
		}
	}
	if !found {
		return leaseInput(SessionCheckpointAttestFailed, "checkpoint is not scan-validated V1", nil)
	}
	var record checkpoint.CheckpointRecord
	if err := json.Unmarshal(raw, &record); err != nil {
		return leaseInput(SessionCheckpointAttestFailed, "decode attested checkpoint", err)
	}
	contextShipment, _ := record.Context["shipment_id"].(string)
	if record.SchemaVersion != 1 || record.Agent != string(role) ||
		contextShipment != shipmentID || record.SessionID != priorSessionID || record.SessionID == newSessionID {
		return leaseInput(SessionCheckpointAttestFailed, "checkpoint role, shipment, or session identity does not match", nil)
	}
	return nil
}

func readPinnedRelativeFile(root *os.Root, relative string, limit int64) ([]byte, error) {
	relative = filepath.ToSlash(filepath.Clean(filepath.FromSlash(relative)))
	if relative == "." || filepath.IsAbs(relative) || strings.HasPrefix(relative, "../") {
		return nil, errors.New("relative file path is unsafe")
	}
	parts := strings.Split(relative, "/")
	current := root
	roots := make([]*os.Root, 0, len(parts)-1)
	defer func() {
		for index := len(roots) - 1; index >= 0; index-- {
			_ = roots[index].Close()
		}
	}()
	for _, part := range parts[:len(parts)-1] {
		next, err := openPinnedChildDirectory(current, part, false, nil)
		if err != nil {
			return nil, err
		}
		roots = append(roots, next)
		current = next
	}
	leaf := parts[len(parts)-1]
	info, err := current.Lstat(leaf)
	if err != nil {
		return nil, err
	}
	if info.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || !info.Mode().IsRegular() {
		return nil, errors.New("checkpoint file is not a regular single-link file")
	}
	file, err := current.Open(leaf)
	if err != nil {
		return nil, err
	}
	defer func() { _ = file.Close() }()
	if err := safefs.InspectRegularSingleLinkFile(file); err != nil {
		return nil, err
	}
	opened, err := file.Stat()
	if err != nil || !os.SameFile(info, opened) {
		return nil, errors.New("checkpoint changed between inspection and open")
	}
	after, err := current.Lstat(leaf)
	if err != nil || !os.SameFile(info, after) {
		return nil, errors.New("checkpoint changed while it was being opened")
	}
	raw, err := io.ReadAll(io.LimitReader(file, limit+1))
	if err != nil {
		return nil, err
	}
	if int64(len(raw)) > limit {
		return nil, errors.New("checkpoint exceeds size bound")
	}
	return raw, nil
}

func writeRootedFile(root *os.Root, leaf string, raw []byte, perm fs.FileMode) error {
	if _, err := root.Lstat(leaf); err == nil {
		existing, openErr := root.Open(leaf)
		if openErr != nil {
			return openErr
		}
		inspectErr := safefs.InspectRegularSingleLinkFile(existing)
		_ = existing.Close()
		if inspectErr != nil {
			return inspectErr
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return err
	}
	var token [16]byte
	if _, err := rand.Read(token[:]); err != nil {
		return err
	}
	tmp := "." + leaf + "." + hex.EncodeToString(token[:]) + ".tmp"
	file, err := root.OpenFile(tmp, os.O_WRONLY|os.O_CREATE|os.O_EXCL, perm)
	if err != nil {
		return err
	}
	committed := false
	defer func() {
		_ = file.Close()
		if !committed {
			_ = root.Remove(tmp)
		}
	}()
	if err := safefs.InspectRegularSingleLinkFile(file); err != nil {
		return err
	}
	tempInfo, err := file.Stat()
	if err != nil {
		return err
	}
	if _, err := file.Write(raw); err != nil {
		return err
	}
	if err := file.Sync(); err != nil {
		return err
	}
	if err := file.Close(); err != nil {
		return err
	}
	if err := rootedRename(root, tmp, leaf); err != nil {
		return err
	}
	committed = true
	current, err := root.Open(leaf)
	if err != nil {
		return err
	}
	currentInfo, statErr := current.Stat()
	inspectErr := safefs.InspectRegularSingleLinkFile(current)
	_ = current.Close()
	if statErr != nil || inspectErr != nil || !os.SameFile(tempInfo, currentInfo) {
		return errors.New("rooted atomic replacement identity changed")
	}
	return nil
}

func activeCascadeHolder(workspace, shipmentID string) bool {
	dir := filepath.Join(workspace, ".gsd", "gates", "cascade-close")
	entries, err := os.ReadDir(dir)
	if errors.Is(err, fs.ErrNotExist) {
		return false
	}
	if err != nil {
		return true
	}
	prefix := shipmentID + "-"
	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".lock") || !strings.HasPrefix(entry.Name(), prefix) {
			continue
		}
		path := filepath.Join(dir, entry.Name())
		if backlogroot.IsSymlinkOrReparsePoint(path) {
			return true
		}
		raw, err := os.ReadFile(path)
		if err != nil {
			return true
		}
		var lock struct {
			OwnerPID int    `json:"owner_pid"`
			Host     string `json:"host"`
		}
		if json.Unmarshal(raw, &lock) != nil {
			return true
		}
		report := shipmentclose.CheckRecordedProcessLiveness(shipmentclose.ProcessIdentity{PID: lock.OwnerPID, Host: lock.Host})
		if report.Alive || !report.ProvablyDead {
			return true
		}
	}
	return false
}

func verifyMergeAncestry(ctx context.Context, workspace, mergeSHA, anchorSHA string) error {
	runGit := func(args ...string) (procexec.ExecResult, error) {
		return procexec.ExecFixedArgv(ctx, procexec.ExecSpec{
			Allowlist:      []string{"git"},
			Argv:           append([]string{"git"}, args...),
			Dir:            workspace,
			Env:            gates.SanitizedGitEnv(),
			WorkspaceRoot:  workspace,
			MaxOutputBytes: 64 << 10,
		})
	}
	commit, err := runGit("rev-parse", "--verify", mergeSHA+"^{commit}")
	if err != nil || commit.ExitCode != 0 || !strings.EqualFold(strings.TrimSpace(string(commit.Stdout)), mergeSHA) {
		return errors.New("merge sha does not resolve to the exact commit")
	}
	parents, err := runGit("rev-list", "--parents", "-n", "1", mergeSHA)
	if err != nil || parents.ExitCode != 0 || len(strings.Fields(string(parents.Stdout))) != 3 {
		return errors.New("release target is not a two-parent merge commit")
	}
	branch, err := runGit("symbolic-ref", "--quiet", "refs/remotes/origin/HEAD")
	target := ""
	if err == nil && branch.ExitCode == 0 {
		target = strings.TrimSpace(string(branch.Stdout))
	} else {
		for _, candidate := range []string{"refs/remotes/origin/main", "refs/remotes/origin/master", "refs/heads/main", "refs/heads/master"} {
			ref, refErr := runGit("rev-parse", "--verify", "--quiet", candidate+"^{commit}")
			if refErr == nil && ref.ExitCode == 0 {
				target = candidate
				break
			}
		}
	}
	if target == "" {
		return errors.New("default branch reference is unavailable")
	}
	reachable, err := runGit("merge-base", "--is-ancestor", mergeSHA, target)
	if err != nil || reachable.ExitCode != 0 {
		return errors.New("merge commit is not reachable from the default branch")
	}
	if anchorSHA != "" {
		anchored, err := runGit("merge-base", "--is-ancestor", anchorSHA, mergeSHA)
		if err != nil || anchored.ExitCode != 0 {
			return errors.New("recorded anchor is not an ancestor of the merge commit")
		}
	}
	return nil
}

func normalizeHost(value string) string {
	if strings.TrimSpace(value) != "" {
		return strings.ToLower(strings.TrimSpace(value))
	}
	return shipmentclose.CurrentHost()
}

func leaseInput(code ReasonCode, message string, err error) error {
	return &LeaseError{Code: code, Message: message, Err: err}
}

func utcNow() string {
	return time.Now().UTC().Format(time.RFC3339)
}
