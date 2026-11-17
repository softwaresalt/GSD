package gates

import (
	"context"
	"crypto/hmac"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/ops"
)

// FaultCategory enumerates the 6 canonical R19 execution fault categories.
type FaultCategory string

const (
	FaultBusinessLogicRed         FaultCategory = "business_logic_red"
	FaultHarnessDefect            FaultCategory = "harness_defect"
	FaultEnvPrelaunchFault        FaultCategory = "env_prelaunch_fault"
	FaultLockOrPermissionConflict FaultCategory = "lock_or_permission_conflict"
	FaultStateOwnershipViolation  FaultCategory = "state_ownership_violation"
	FaultPolicyOrCadenceBlock     FaultCategory = "policy_or_cadence_block"
)

const (
	// VerificationCounterStoreSchemaVersion is the schema version for persisted verification counters.
	VerificationCounterStoreSchemaVersion = "1.0.0"
	// DefaultVerificationCountersRelPath is the workspace-relative path for external counter authority state.
	DefaultVerificationCountersRelPath = ".gsd/runtime/verification-counters.json"
	// MaxConsecutiveIdenticalFaults bounds identical consecutive failures before failing closed.
	MaxConsecutiveIdenticalFaults = 3
)

var (
	ErrConsecutiveFaultCircuitBreaker = errors.New("CONSECUTIVE_FAULT_CIRCUIT_BREAKER")
	ErrFullSuiteAllowanceExhausted    = errors.New("FULL_SUITE_ALLOWANCE_EXHAUSTED")
	ErrVerificationTokenOutstanding   = errors.New("VERIFICATION_TOKEN_OUTSTANDING")
	ErrVerificationTokenReplayed      = errors.New("VERIFICATION_TOKEN_REPLAYED")
	ErrVerificationTokenInvalid       = errors.New("VERIFICATION_TOKEN_INVALID")
	ErrVerificationHeadMismatch       = errors.New("VERIFICATION_HEAD_MISMATCH")
	ErrVerificationScopeMismatch      = errors.New("VERIFICATION_SCOPE_MISMATCH")
	ErrInvalidRecoveryReason          = errors.New("INVALID_RECOVERY_REASON")
	ErrNoOutstandingVerificationToken = errors.New("NO_OUTSTANDING_VERIFICATION_TOKEN")
)

var ValidFaultCategories = map[FaultCategory]bool{
	FaultBusinessLogicRed:         true,
	FaultHarnessDefect:            true,
	FaultEnvPrelaunchFault:        true,
	FaultLockOrPermissionConflict: true,
	FaultStateOwnershipViolation:  true,
	FaultPolicyOrCadenceBlock:     true,
}

type FaultSignal struct {
	Category                  FaultCategory `json:"category,omitempty"`
	ReasonCode                string        `json:"reason_code,omitempty"`
	Message                   string        `json:"message,omitempty"`
	ExitCode                  int           `json:"exit_code,omitempty"`
	ErrorFingerprint          string        `json:"error_fingerprint,omitempty"`
	LineEndingPreflightFailed bool          `json:"line_ending_preflight_failed,omitempty"`
	DestructiveAction         bool          `json:"destructive_action,omitempty"`
	ScopeExpanding            bool          `json:"scope_expanding,omitempty"`
}

type FaultClassification struct {
	Category                FaultCategory `json:"category"`
	ReasonCode              string        `json:"reason_code"`
	ErrorFingerprint        string        `json:"error_fingerprint"`
	ConsumesFullSuiteBudget bool          `json:"consumes_full_suite_budget"`
	RequiresOperatorHalt    bool          `json:"requires_operator_halt"`
	Summary                 string        `json:"summary"`
}

type InterruptedRecoveryRecord struct {
	AttemptOrdinal     int    `json:"attempt_ordinal"`
	HeadSHA            string `json:"head_sha"`
	Scope              string `json:"scope"`
	RetiredTokenDigest string `json:"retired_token_digest"`
	OperatorReason     string `json:"operator_reason"`
	RecoveredAtUTC     string `json:"recovered_at_utc"`
}

type ScopeCounterState struct {
	Scope                     string                      `json:"scope"`
	HeadSHA                   string                      `json:"head_sha"`
	AttemptOrdinal            int                         `json:"attempt_ordinal"`
	TotalAttempts             int                         `json:"total_attempts"`
	FullSuiteAttempts         int                         `json:"full_suite_attempts"`
	PrelaunchOrEnvFaultCount  int                         `json:"prelaunch_or_env_fault_count"`
	ConsecutiveSameFaultCount int                         `json:"consecutive_same_fault_count"`
	LastFaultKey              string                      `json:"last_fault_key,omitempty"`
	ActiveTokenDigest         string                      `json:"active_token_digest,omitempty"`
	ConsumedTokenDigests      []string                    `json:"consumed_token_digests,omitempty"`
	RecoveryAuditLog          []InterruptedRecoveryRecord `json:"recovery_audit_log,omitempty"`
}

type VerificationCounterStore struct {
	SchemaVersion string                       `json:"schema_version"`
	Scopes        map[string]ScopeCounterState `json:"scopes"`
}

type VerificationTicket struct {
	Scope          string `json:"scope"`
	HeadSHA        string `json:"head_sha"`
	AttemptOrdinal int    `json:"attempt_ordinal"`
	Token          string `json:"token"`
	TokenDigest    string `json:"token_digest"`
	IssuedAtUTC    string `json:"issued_at_utc"`
}

var (
	testHookBeforeCounterDirWalk          func(wsAbs, relParent string)
	testHookAfterIssuePersistBeforeReturn func(ticket VerificationTicket)
)

func ClassifyExecutionFault(sig FaultSignal) (FaultClassification, error) {
	reason := strings.TrimSpace(sig.ReasonCode)
	msg := strings.TrimSpace(sig.Message)
	upperReason := strings.ToUpper(reason)
	upperMsg := strings.ToUpper(msg)

	var cat FaultCategory
	switch {
	case sig.Category != "":
		if !ValidFaultCategories[sig.Category] {
			return FaultClassification{}, fmt.Errorf("unknown fault category %q", sig.Category)
		}
		cat = sig.Category
	case sig.DestructiveAction || sig.ScopeExpanding ||
		strings.Contains(upperReason, "OWNERSHIP") ||
		strings.Contains(upperReason, "FOREIGN_FILE_OVERLAP") ||
		strings.Contains(upperReason, "PATH_ESCAPE") ||
		strings.Contains(upperReason, "SCOPE_EXPANSION") ||
		strings.Contains(upperReason, "OUT_OF_SURFACE") ||
		strings.Contains(upperMsg, "PATH ESCAPES WORKSPACE") ||
		strings.Contains(upperMsg, "FOREIGN_FILE_OVERLAP"):
		cat = FaultStateOwnershipViolation
		if reason == "" {
			reason = "STATE_OWNERSHIP_VIOLATION"
		}
	case sig.LineEndingPreflightFailed ||
		strings.Contains(upperReason, "LINE_ENDING_PREFLIGHT") ||
		strings.Contains(upperReason, "PRELAUNCH") ||
		strings.Contains(upperReason, "ENV_") ||
		strings.Contains(upperReason, "TOOL_UNAVAILABLE") ||
		strings.Contains(upperMsg, "LINE_ENDING_PREFLIGHT") ||
		strings.Contains(upperMsg, "COMMAND NOT FOUND"):
		cat = FaultEnvPrelaunchFault
		if reason == "" {
			reason = "ENV_PRELAUNCH_FAULT"
		}
	case strings.Contains(upperReason, "LOCK") ||
		strings.Contains(upperReason, "SHARING_VIOLATION") ||
		strings.Contains(upperReason, "ACCESS_DENIED") ||
		strings.Contains(upperReason, "PERMISSION") ||
		strings.Contains(upperReason, "RECORDING_ACTIVE") ||
		strings.Contains(upperMsg, "SHARING VIOLATION") ||
		strings.Contains(upperMsg, "ACCESS IS DENIED"):
		cat = FaultLockOrPermissionConflict
		if reason == "" {
			reason = "LOCK_OR_PERMISSION_CONFLICT"
		}
	case strings.Contains(upperReason, "POLICY") ||
		strings.Contains(upperReason, "CADENCE") ||
		strings.Contains(upperReason, "CIRCUIT_BREAKER") ||
		strings.Contains(upperReason, "ALLOWANCE") ||
		strings.HasPrefix(upperReason, "P-0") ||
		strings.Contains(upperMsg, "CADENCE") ||
		strings.Contains(upperMsg, "P-0"):
		cat = FaultPolicyOrCadenceBlock
		if reason == "" {
			reason = "POLICY_OR_CADENCE_BLOCK"
		}
	case strings.Contains(upperReason, "HARNESS") ||
		strings.Contains(upperReason, "VACUOUS") ||
		strings.Contains(upperReason, "BUILD_FAILED") ||
		strings.Contains(upperReason, "SYNTAX") ||
		strings.Contains(upperReason, "COMPILE") ||
		strings.Contains(upperMsg, "NO TESTS TO RUN") ||
		strings.Contains(upperMsg, "VACUOUS"):
		cat = FaultHarnessDefect
		if reason == "" {
			reason = "HARNESS_DEFECT"
		}
	default:
		cat = FaultBusinessLogicRed
		if reason == "" {
			reason = "BUSINESS_LOGIC_RED"
		}
	}

	fp := strings.TrimSpace(sig.ErrorFingerprint)
	if fp == "" {
		h := sha256.Sum256([]byte(string(cat) + "|" + reason + "|" + msg))
		fp = hex.EncodeToString(h[:16])
	}

	consumes := cat == FaultBusinessLogicRed
	halt := sig.DestructiveAction || sig.ScopeExpanding || cat == FaultStateOwnershipViolation || cat == FaultPolicyOrCadenceBlock
	summary := msg
	if summary == "" {
		summary = fmt.Sprintf("%s (%s)", cat, reason)
	}

	return FaultClassification{
		Category:                cat,
		ReasonCode:              reason,
		ErrorFingerprint:        fp,
		ConsumesFullSuiteBudget: consumes,
		RequiresOperatorHalt:    halt,
		Summary:                 summary,
	}, nil
}

func ensureContainedCounterParentDirs(wsAbs, relParent string) error {
	if testHookBeforeCounterDirWalk != nil {
		testHookBeforeCounterDirWalk(wsAbs, relParent)
	}
	wsRoot, err := os.OpenRoot(wsAbs)
	if err != nil {
		return fmt.Errorf("%w: open workspace root: %v", ops.ErrPathEscape, err)
	}
	defer func() { _ = wsRoot.Close() }()

	if relParent == "" || relParent == "." {
		return nil
	}
	curRoot := wsRoot
	defer func() {
		if curRoot != nil && curRoot != wsRoot {
			_ = curRoot.Close()
		}
	}()

	for _, seg := range strings.Split(filepath.ToSlash(relParent), "/") {
		if seg == "" || seg == "." || seg == ".." {
			return fmt.Errorf("%w: invalid parent segment %q", ops.ErrPathEscape, seg)
		}
		if mkErr := curRoot.Mkdir(seg, 0o755); mkErr != nil && !errors.Is(mkErr, fs.ErrExist) {
			return fmt.Errorf("%w: mkdir %s: %v", ops.ErrPathEscape, seg, mkErr)
		}
		preSt, lerr := curRoot.Lstat(seg)
		if lerr != nil {
			return fmt.Errorf("%w: lstat %s: %v", ops.ErrPathEscape, seg, lerr)
		}
		if !preSt.IsDir() || preSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(preSt) {
			return fmt.Errorf("%w: ancestor %s is not a regular directory", ops.ErrPathEscape, seg)
		}
		nextRoot, oerr := curRoot.OpenRoot(seg)
		if oerr != nil {
			return fmt.Errorf("%w: open root %s: %v", ops.ErrPathEscape, seg, oerr)
		}
		dotStat, dotErr := nextRoot.Stat(".")
		postSt, postErr := curRoot.Lstat(seg)
		if dotErr != nil || postErr != nil ||
			!dotStat.IsDir() || !postSt.IsDir() || postSt.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 || isReparsePoint(postSt) ||
			!os.SameFile(preSt, dotStat) || !os.SameFile(dotStat, postSt) {
			_ = nextRoot.Close()
			return fmt.Errorf("%w: ancestor directory identity mismatch on %s", ops.ErrPathEscape, seg)
		}
		if curRoot != wsRoot {
			_ = curRoot.Close()
		}
		curRoot = nextRoot
	}
	return nil
}

func decodeCounterStore(pre ops.FilePreState) (VerificationCounterStore, error) {
	store := VerificationCounterStore{
		SchemaVersion: VerificationCounterStoreSchemaVersion,
		Scopes:        make(map[string]ScopeCounterState),
	}
	if !pre.Exists || len(pre.RawBytes) == 0 {
		return store, nil
	}
	if err := json.Unmarshal(pre.RawBytes, &store); err != nil {
		return store, fmt.Errorf("corrupt verification counter store: %w", err)
	}
	if store.SchemaVersion == "" {
		store.SchemaVersion = VerificationCounterStoreSchemaVersion
	}
	if store.Scopes == nil {
		store.Scopes = make(map[string]ScopeCounterState)
	}
	return store, nil
}

func tokenDigestHex(rawToken string) string {
	sum := sha256.Sum256([]byte(rawToken))
	return hex.EncodeToString(sum[:])
}

func containsDigest(list []string, digest string) bool {
	for _, existing := range list {
		if hmac.Equal([]byte(existing), []byte(digest)) {
			return true
		}
	}
	return false
}

// RecoverInterruptedAttempt retires a lost unconsumed ActiveTokenDigest into ConsumedTokenDigests
// while preserving AttemptOrdinal and FullSuiteAttempts monotonically and recording an audit entry.
func (s *VerificationCounterStore) RecoverInterruptedAttempt(headSHA, scope, operatorReason string) error {
	if s == nil {
		return errors.New("nil VerificationCounterStore")
	}
	trimmedReason := strings.TrimSpace(operatorReason)
	if trimmedReason == "" {
		return ErrInvalidRecoveryReason
	}
	trimmedScope := strings.TrimSpace(scope)
	trimmedHead := strings.TrimSpace(headSHA)
	if trimmedScope == "" {
		return ErrVerificationScopeMismatch
	}
	if trimmedHead == "" {
		return ErrVerificationHeadMismatch
	}
	if s.Scopes == nil {
		return ErrVerificationScopeMismatch
	}
	state, ok := s.Scopes[trimmedScope]
	if !ok {
		return ErrVerificationScopeMismatch
	}
	if !strings.EqualFold(state.HeadSHA, trimmedHead) {
		return fmt.Errorf("%w: expected %s, got %s", ErrVerificationHeadMismatch, state.HeadSHA, trimmedHead)
	}
	if strings.TrimSpace(state.ActiveTokenDigest) == "" {
		return ErrNoOutstandingVerificationToken
	}
	retired := state.ActiveTokenDigest
	if !containsDigest(state.ConsumedTokenDigests, retired) {
		state.ConsumedTokenDigests = append(state.ConsumedTokenDigests, retired)
	}
	state.ActiveTokenDigest = ""
	state.RecoveryAuditLog = append(state.RecoveryAuditLog, InterruptedRecoveryRecord{
		AttemptOrdinal:     state.AttemptOrdinal,
		HeadSHA:            state.HeadSHA,
		Scope:              state.Scope,
		RetiredTokenDigest: retired,
		OperatorReason:     trimmedReason,
		RecoveredAtUTC:     time.Now().UTC().Format(time.RFC3339),
	})
	s.Scopes[trimmedScope] = state
	return nil
}

func resolveCounterStorePaths(workspace string) (wsAbs, relSlash, relParent string, err error) {
	wsAbs, err = ops.ResolveContainedPath(workspace, ".")
	if err != nil {
		return "", "", "", err
	}
	counterPath, err := ops.ResolveContainedPath(wsAbs, DefaultVerificationCountersRelPath)
	if err != nil {
		return "", "", "", err
	}
	relFromWS, err := filepath.Rel(wsAbs, counterPath)
	if err != nil || relFromWS == "." || relFromWS == ".." || strings.HasPrefix(relFromWS, ".."+string(filepath.Separator)) {
		return "", "", "", fmt.Errorf("%w: %q", ops.ErrPathEscape, DefaultVerificationCountersRelPath)
	}
	return wsAbs, filepath.ToSlash(relFromWS), filepath.ToSlash(filepath.Dir(relFromWS)), nil
}

func IssueVerificationToken(ctx context.Context, workspace, scope, headSHA string, fullSuiteAllowance int) (VerificationTicket, error) {
	var ticket VerificationTicket
	trimmedScope := strings.TrimSpace(scope)
	trimmedHead := strings.TrimSpace(headSHA)
	if trimmedScope == "" {
		return ticket, ErrVerificationScopeMismatch
	}
	if len(trimmedHead) != 40 && len(trimmedHead) != 64 {
		return ticket, ErrVerificationHeadMismatch
	}
	if _, err := hex.DecodeString(trimmedHead); err != nil {
		return ticket, ErrVerificationHeadMismatch
	}
	if fullSuiteAllowance <= 0 {
		return ticket, ErrFullSuiteAllowanceExhausted
	}
	wsAbs, relSlash, relParent, err := resolveCounterStorePaths(workspace)
	if err != nil {
		return ticket, err
	}
	if err := ensureContainedCounterParentDirs(wsAbs, relParent); err != nil {
		return ticket, err
	}
	var rawBuf [32]byte
	if _, err := rand.Read(rawBuf[:]); err != nil {
		return ticket, fmt.Errorf("generate verification token: %w", err)
	}
	rawToken := hex.EncodeToString(rawBuf[:])
	digest := tokenDigestHex(rawToken)
	nowUTC := time.Now().UTC().Format(time.RFC3339)

	_, err = ops.CASWriteWithBackoff(ctx, wsAbs, relSlash, ops.CASBackoffConfig{}, func(pre ops.FilePreState) ([]byte, error) {
		store, derr := decodeCounterStore(pre)
		if derr != nil {
			return nil, derr
		}
		state := store.Scopes[trimmedScope]
		if state.Scope == "" {
			state.Scope = trimmedScope
		}
		if state.ConsecutiveSameFaultCount >= MaxConsecutiveIdenticalFaults {
			return nil, ErrConsecutiveFaultCircuitBreaker
		}
		if state.FullSuiteAttempts >= fullSuiteAllowance {
			return nil, ErrFullSuiteAllowanceExhausted
		}
		if strings.TrimSpace(state.ActiveTokenDigest) != "" {
			return nil, ErrVerificationTokenOutstanding
		}
		state.AttemptOrdinal++
		state.HeadSHA = trimmedHead
		state.ActiveTokenDigest = digest
		store.Scopes[trimmedScope] = state

		ticket = VerificationTicket{
			Scope:          trimmedScope,
			HeadSHA:        trimmedHead,
			AttemptOrdinal: state.AttemptOrdinal,
			Token:          rawToken,
			TokenDigest:    digest,
			IssuedAtUTC:    nowUTC,
		}
		out, merr := json.MarshalIndent(store, "", "  ")
		if merr != nil {
			return nil, merr
		}
		return append(out, '\n'), nil
	})
	if err != nil {
		return VerificationTicket{}, err
	}
	if testHookAfterIssuePersistBeforeReturn != nil {
		testHookAfterIssuePersistBeforeReturn(ticket)
	}
	return ticket, nil
}

func RecordVerificationOutcome(ctx context.Context, workspace string, ticket VerificationTicket, sig *FaultSignal) (ScopeCounterState, error) {
	var finalState ScopeCounterState
	if strings.TrimSpace(ticket.Token) == "" {
		return finalState, ErrVerificationTokenInvalid
	}
	computedDigest := tokenDigestHex(ticket.Token)
	if strings.TrimSpace(ticket.TokenDigest) != "" && !hmac.Equal([]byte(strings.ToLower(strings.TrimSpace(ticket.TokenDigest))), []byte(computedDigest)) {
		return finalState, ErrVerificationTokenInvalid
	}
	wsAbs, relSlash, relParent, err := resolveCounterStorePaths(workspace)
	if err != nil {
		return finalState, err
	}
	if err := ensureContainedCounterParentDirs(wsAbs, relParent); err != nil {
		return finalState, err
	}

	_, err = ops.CASWriteWithBackoff(ctx, wsAbs, relSlash, ops.CASBackoffConfig{}, func(pre ops.FilePreState) ([]byte, error) {
		store, derr := decodeCounterStore(pre)
		if derr != nil {
			return nil, derr
		}
		state, ok := store.Scopes[strings.TrimSpace(ticket.Scope)]
		if !ok {
			return nil, ErrVerificationScopeMismatch
		}
		if !strings.EqualFold(state.HeadSHA, strings.TrimSpace(ticket.HeadSHA)) {
			return nil, ErrVerificationHeadMismatch
		}
		if containsDigest(state.ConsumedTokenDigests, computedDigest) {
			return nil, ErrVerificationTokenReplayed
		}
		if state.ActiveTokenDigest == "" || !hmac.Equal([]byte(state.ActiveTokenDigest), []byte(computedDigest)) {
			return nil, ErrVerificationTokenInvalid
		}
		state.ActiveTokenDigest = ""
		state.ConsumedTokenDigests = append(state.ConsumedTokenDigests, computedDigest)
		state.TotalAttempts++

		if sig == nil {
			state.FullSuiteAttempts++
			state.ConsecutiveSameFaultCount = 0
			state.LastFaultKey = ""
		} else {
			cls, cerr := ClassifyExecutionFault(*sig)
			if cerr != nil {
				return nil, cerr
			}
			if cls.ConsumesFullSuiteBudget {
				state.FullSuiteAttempts++
			} else if cls.Category == FaultEnvPrelaunchFault || sig.LineEndingPreflightFailed {
				state.PrelaunchOrEnvFaultCount++
			}
			faultKey := string(cls.Category) + "|" + cls.ReasonCode + "|" + cls.ErrorFingerprint
			if state.LastFaultKey == faultKey {
				state.ConsecutiveSameFaultCount++
			} else {
				state.LastFaultKey = faultKey
				state.ConsecutiveSameFaultCount = 1
			}
		}

		store.Scopes[state.Scope] = state
		finalState = state
		out, merr := json.MarshalIndent(store, "", "  ")
		if merr != nil {
			return nil, merr
		}
		return append(out, '\n'), nil
	})
	return finalState, err
}

func RecoverInterruptedVerificationAttempt(ctx context.Context, workspace, scope, headSHA, operatorReason string) (ScopeCounterState, error) {
	var finalState ScopeCounterState
	wsAbs, relSlash, relParent, err := resolveCounterStorePaths(workspace)
	if err != nil {
		return finalState, err
	}
	if err := ensureContainedCounterParentDirs(wsAbs, relParent); err != nil {
		return finalState, err
	}
	_, err = ops.CASWriteWithBackoff(ctx, wsAbs, relSlash, ops.CASBackoffConfig{}, func(pre ops.FilePreState) ([]byte, error) {
		store, derr := decodeCounterStore(pre)
		if derr != nil {
			return nil, derr
		}
		if err := store.RecoverInterruptedAttempt(headSHA, scope, operatorReason); err != nil {
			return nil, err
		}
		finalState = store.Scopes[strings.TrimSpace(scope)]
		out, merr := json.MarshalIndent(store, "", "  ")
		if merr != nil {
			return nil, merr
		}
		return append(out, '\n'), nil
	})
	return finalState, err
}
