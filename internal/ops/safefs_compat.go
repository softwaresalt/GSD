package ops

// This file is the compatibility facade for the filesystem substrate that now lives in
// internal/safefs. Every declaration here delegates to, or aliases, the single safefs
// implementation: error values are the same values (errors.Is/As identities are
// unchanged), and types are aliases. New code should import safefs directly; this facade
// exists so existing ops.X callers keep compiling without a call-site sweep.

import (
	"context"
	"io"
	"io/fs"
	"os"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

// Types.
type BoundedLimits = safefs.BoundedLimits
type CASBackoffConfig = safefs.CASBackoffConfig
type CASWriteResult = safefs.CASWriteResult
type FilePreState = safefs.FilePreState
type ManagedTextClass = safefs.ManagedTextClass
type QuarantineReason = safefs.QuarantineReason
type QuarantineRecord = safefs.QuarantineRecord
type ReadResult = safefs.ReadResult
type SharedFileLock = safefs.SharedFileLock

// Constants.
const DefaultMaxBytes = safefs.DefaultMaxBytes
const ManagedTextBinaryRaw = safefs.ManagedTextBinaryRaw
const ManagedTextCRLFException = safefs.ManagedTextCRLFException
const ManagedTextLF = safefs.ManagedTextLF
const ManagedTextUnmanaged = safefs.ManagedTextUnmanaged
const MaxRetries = safefs.MaxRetries
const QuarantineEmpty = safefs.QuarantineEmpty
const QuarantineMalformed = safefs.QuarantineMalformed
const QuarantineOversized = safefs.QuarantineOversized
const QuarantineReadError = safefs.QuarantineReadError
const QuarantineTooDeep = safefs.QuarantineTooDeep
const QuarantineTruncated = safefs.QuarantineTruncated

// Sentinel errors (identical values to safefs).
var ErrAtomicWriteParentSync = safefs.ErrAtomicWriteParentSync
var ErrCASConflict = safefs.ErrCASConflict
var ErrCASContentionExhausted = safefs.ErrCASContentionExhausted
var ErrCASNoop = safefs.ErrCASNoop
var ErrLeafReplaced = safefs.ErrLeafReplaced
var ErrPathEscape = safefs.ErrPathEscape
var ErrReadContainedOversized = safefs.ErrReadContainedOversized
var ErrRecordingActive = safefs.ErrRecordingActive

// Functions.
func AcquireFileLock(lockAbs string) (func(), error) {
	return safefs.AcquireFileLock(lockAbs)
}

func AcquireOSLockFileInRoot(ctx context.Context, dirRoot *os.Root, lockLeaf string) (func(), error) {
	return safefs.AcquireOSLockFileInRoot(ctx, dirRoot, lockLeaf)
}

func AcquirePersistentRootedFileLock(dirRoot *os.Root, lockLeaf string) (func(), error) {
	return safefs.AcquirePersistentRootedFileLock(dirRoot, lockLeaf)
}

func AcquireRootedFileLock(dirRoot *os.Root, lockLeaf string) (func(), error) {
	return safefs.AcquireRootedFileLock(dirRoot, lockLeaf)
}

func AcquireSharedFileLock(path string) (*SharedFileLock, error) {
	return safefs.AcquireSharedFileLock(path)
}

func AtomicWriteFile(path string, data []byte, perm fs.FileMode) error {
	return safefs.AtomicWriteFile(path, data, perm)
}

func AtomicWriteManagedTextForRelPath(dstPath string, relPath string, data []byte, perm fs.FileMode) error {
	return safefs.AtomicWriteManagedTextForRelPath(dstPath, relPath, data, perm)
}

func AtomicWriteNormalizedText(path string, data []byte, perm fs.FileMode) error {
	return safefs.AtomicWriteNormalizedText(path, data, perm)
}

func AtomicWriteWithChecks(path string, perm fs.FileMode, fill func(io.Writer) error, beforeRename func() error, syncDir func(string) error) (err error) {
	return safefs.AtomicWriteWithChecks(path, perm, fill, beforeRename, syncDir)
}

func CASBatchWriteWithBackoff(ctx context.Context, root string, targets []string, cfg CASBackoffConfig, mutateBatch func(map[string]FilePreState) (map[string][]byte, error)) error {
	return safefs.CASBatchWriteWithBackoff(ctx, root, targets, cfg, mutateBatch)
}

func CASFilePerm(mode fs.FileMode) fs.FileMode {
	return safefs.CASFilePerm(mode)
}

func CASWriteWithBackoff(ctx context.Context, root string, relPath string, cfg CASBackoffConfig, mutate func(FilePreState) ([]byte, error)) (CASWriteResult, error) {
	return safefs.CASWriteWithBackoff(ctx, root, relPath, cfg, mutate)
}

func CaptureFilePreState(root string, relPath string) (FilePreState, error) {
	return safefs.CaptureFilePreState(root, relPath)
}

func ClassifyDriveRelativeCandidate(c string) bool {
	return safefs.ClassifyDriveRelativeCandidate(c)
}

func ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass {
	return safefs.ClassifyManagedTextForPath(relPath, sample)
}

func FindDescendantPIDs(parentPID int) []int {
	return safefs.FindDescendantPIDs(parentPID)
}

func InspectRegularSingleLinkFile(f *os.File) error {
	return safefs.InspectRegularSingleLinkFile(f)
}

func IsProcessAlive(pid int) bool {
	return safefs.IsProcessAlive(pid)
}

func NormalizeManagedTextBytes(relPath string, data []byte) []byte {
	return safefs.NormalizeManagedTextBytes(relPath, data)
}

func NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte {
	return safefs.NormalizeManagedTextBytesForPath(relPath, data)
}

func ParseBoundedJSON(data []byte, path string, limits BoundedLimits) (res ReadResult) {
	return safefs.ParseBoundedJSON(data, path, limits)
}

func ReadBoundedJSON(path string, limits BoundedLimits) ReadResult {
	return safefs.ReadBoundedJSON(path, limits)
}

func ReadBoundedJSONAndVerifyClosed(path string, limits BoundedLimits) (ReadResult, error) {
	return safefs.ReadBoundedJSONAndVerifyClosed(path, limits)
}

func ReadContainedReviewFile(workspaceRoot string, candidatePath string, maxBytes int64) ([]byte, os.FileInfo, error) {
	return safefs.ReadContainedReviewFile(workspaceRoot, candidatePath, maxBytes)
}

func RejectUnsafePathNames(rest string) error {
	return safefs.RejectUnsafePathNames(rest)
}

func RemoveFileVacatePath(path string) error {
	return safefs.RemoveFileVacatePath(path)
}

func RenameFileReplaceAtomic(src string, dst string) error {
	return safefs.RenameFileReplaceAtomic(src, dst)
}

func ResolveContainedPath(root string, candidate string) (string, error) {
	return safefs.ResolveContainedPath(root, candidate)
}

func ResolveContainedRelSegments(workspaceRoot string, candidatePath string) (string, []string, error) {
	return safefs.ResolveContainedRelSegments(workspaceRoot, candidatePath)
}

func RetryWindowsFileContention(ctx context.Context, action func() error) error {
	return safefs.RetryWindowsFileContention(ctx, action)
}

func SameFilePreState(a FilePreState, b FilePreState) bool {
	return safefs.SameFilePreState(a, b)
}

func SyncDirectoryDurable(dir string) error {
	return safefs.SyncDirectoryDurable(dir)
}

func TryRecoverStaleSharedFileLock(lockPath string) (bool, error) {
	return safefs.TryRecoverStaleSharedFileLock(lockPath)
}

func VerifyAndRemoveOwnedLockFile(lockPath string, expectedInfo fs.FileInfo, expectedToken string) error {
	return safefs.VerifyAndRemoveOwnedLockFile(lockPath, expectedInfo, expectedToken)
}

func WaitCASRetry(ctx context.Context, cfg CASBackoffConfig, retry int) error {
	return safefs.WaitCASRetry(ctx, cfg, retry)
}

func WindowsFileRetryDelays() []time.Duration {
	return safefs.WindowsFileRetryDelays()
}
