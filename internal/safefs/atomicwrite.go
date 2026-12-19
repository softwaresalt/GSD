package safefs

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strings"
	"sync/atomic"
	"syscall"
	"time"
	"unicode/utf8"
)

// ErrAtomicWriteParentSync reports that the rename took effect on disk but the
// parent directory could not be synced, so the write is not known to be durable.
var ErrAtomicWriteParentSync = errors.New("atomic write committed rename but parent directory sync failed")

// ErrAtomicWriteCommitted reports that a managed atomic write renamed the
// destination before a later verification or durability step failed.
var ErrAtomicWriteCommitted = errors.New("atomic write committed rename")

// ErrCASRollbackTerminal reports that a CAS publication could not be safely
// restored and must not be retried from a fresh, potentially foreign snapshot.
var ErrCASRollbackTerminal = errors.New("CAS rollback is terminal")

// ManagedTextClass classifies a workspace path/sample for newline and BOM handling.
type ManagedTextClass string

const (
	// ManagedTextLF is the default class for managed text normalized to LF without BOM.
	ManagedTextLF ManagedTextClass = "managed-lf"
	// ManagedTextCRLFException is for batch scripts (.bat, .cmd) normalized to CRLF without BOM.
	ManagedTextCRLFException ManagedTextClass = "managed-crlf-exception"
	// ManagedTextUnmanaged is for unmanaged files (.patch, .raw, .golden, archives, vendor/tool dirs) left untouched.
	ManagedTextUnmanaged ManagedTextClass = "unmanaged"
	// ManagedTextBinaryRaw is for binary files or invalid-UTF-8/NUL samples left untouched.
	ManagedTextBinaryRaw ManagedTextClass = "binary-raw"
)

func isUnmanagedSlashPath(relPath, lowerSlash string) bool {
	slashPrefixed := "/" + strings.TrimPrefix(lowerSlash, "./")
	for _, seg := range []string{
		"/.backlogit/archive/",
		"/.backlog/archive/",
		"/docs/archive/",
		"/archive/checkpoints/",
		"/archive/checkpoint-amendments/",
		"/.gsd/checkpoints/amendments/",
		"/archive/checkpoint-repairs/",
		"/.backlogit/checkpoints/",
		"/.backlog/checkpoints/",
		"/.backlogit/reconcile/",
		"/.backlog/reconcile/",
		"/internal/ops/testdata/checkpoints/",
		"/testdata/checkpoints/",
	} {
		if strings.Contains(slashPrefixed, seg) {
			return true
		}
	}
	if filepath.IsAbs(relPath) || strings.Contains(relPath, ":") {
		return false
	}
	clean := strings.TrimPrefix(lowerSlash, "./")
	if clean == ".gsd/gsd" || strings.HasPrefix(clean, ".gsd/gsd.") || strings.HasPrefix(clean, ".gsd/gsd/") {
		return true
	}
	for _, prefix := range []string{".git/", ".engram/", ".kbdb/", ".bin/", "vendor/", "node_modules/", "dist/", "build/", "checkpoints/"} {
		if strings.HasPrefix(clean, prefix) {
			return true
		}
	}
	return false
}

func trimTruncatedTrailingUTF8(sample []byte) []byte {
	if len(sample) != 8192 {
		return sample
	}
	// Trim up to 3 trailing bytes if they form an incomplete multi-byte UTF-8 sequence at the 8 KiB cut.
	n := len(sample)
	for back := 1; back <= 3 && back <= n; back++ {
		b := sample[n-back]
		if b < 0x80 {
			return sample
		}
		if b >= 0xC2 && b <= 0xF4 {
			if !utf8.FullRune(sample[n-back:]) {
				return sample[:n-back]
			}
			return sample
		}
	}
	return sample
}

// ClassifyManagedTextForPath classifies relPath and sample into a ManagedTextClass.
// ManagedTextUnmanaged is evaluated before binary/UTF-8/NUL inspection.
func ClassifyManagedTextForPath(relPath string, sample []byte) ManagedTextClass {
	ext := strings.ToLower(filepath.Ext(relPath))
	lowerSlash := strings.ToLower(filepath.ToSlash(relPath))
	if ext == ".patch" || ext == ".raw" || ext == ".golden" || isUnmanagedSlashPath(relPath, lowerSlash) {
		return ManagedTextUnmanaged
	}
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".tar",
		".exe", ".dll", ".so", ".dylib", ".a", ".o", ".wasm", ".woff", ".woff2", ".ttf", ".eot",
		".bin", ".dat", ".db", ".sqlite", ".sqlite3", ".pack", ".idx":
		return ManagedTextBinaryRaw
	}
	if len(sample) > 0 && bytes.IndexByte(sample, 0) >= 0 {
		return ManagedTextBinaryRaw
	}
	probe := trimTruncatedTrailingUTF8(sample)
	if len(probe) > 0 && !utf8.Valid(probe) {
		return ManagedTextBinaryRaw
	}
	if ext == ".bat" || ext == ".cmd" {
		return ManagedTextCRLFException
	}
	return ManagedTextLF
}

// NormalizeManagedTextBytesForPath normalizes full-document managed text bytes according to relPath's class.
func NormalizeManagedTextBytesForPath(relPath string, data []byte) []byte {
	class := ClassifyManagedTextForPath(relPath, data)
	if class == ManagedTextBinaryRaw || class == ManagedTextUnmanaged || bytes.IndexByte(data, 0) >= 0 || !utf8.Valid(data) {
		return bytes.Clone(data)
	}
	norm := bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if len(norm) == 0 {
		return []byte{}
	}
	norm = bytes.ReplaceAll(norm, []byte("\r\n"), []byte("\n"))
	norm = bytes.ReplaceAll(norm, []byte("\r"), []byte("\n"))
	norm = bytes.TrimRight(norm, "\n")
	if class == ManagedTextCRLFException {
		norm = bytes.ReplaceAll(norm, []byte("\n"), []byte("\r\n"))
		return append(norm, '\r', '\n')
	}
	return append(norm, '\n')
}

// AtomicWriteManagedText normalizes data via NormalizeManagedTextBytesForPath and writes it atomically.
func AtomicWriteManagedText(path string, data []byte, perm fs.FileMode) error {
	return AtomicWriteManagedTextForRelPath(path, path, data, perm)
}

// AtomicWriteManagedTextForRelPath classifies and normalizes data using relPath
// (workspace-relative when available so directory exclusions match consistently)
// and atomically writes the resulting bytes to dstPath.
func AtomicWriteManagedTextForRelPath(dstPath, relPath string, data []byte, perm fs.FileMode) error {
	return atomicWriteManagedTextChecked(dstPath, relPath, data, perm, nil)
}

// PowerShellWriteManagedTextScript returns the self-contained PowerShell script
// implementing R11/R12 managed-text classification, normalization, and atomic write parity.
func PowerShellWriteManagedTextScript() string {
	return `$ErrorActionPreference = 'Stop'
$dstPath = $env:GSD_MANAGED_WRITE_DST_PATH
$relPath = $env:GSD_MANAGED_WRITE_REL_PATH
if ([string]::IsNullOrWhiteSpace($dstPath)) { throw 'missing GSD_MANAGED_WRITE_DST_PATH' }
if ([string]::IsNullOrEmpty($relPath)) { $relPath = $dstPath }

$ms = New-Object System.IO.MemoryStream
try {
  $inStream = [Console]::OpenStandardInput()
  $inStream.CopyTo($ms)
  [byte[]]$inBytes = $ms.ToArray()
} finally {
  $ms.Dispose()
}

function Assert-SafeManagedDst([string]$path, [bool]$forRetryCheck) {
  $existingItem = Get-Item -LiteralPath $path -Force -ErrorAction SilentlyContinue
  if ($null -ne $existingItem) {
    if (($existingItem.Attributes -band ([System.IO.FileAttributes]::ReparsePoint -bor [System.IO.FileAttributes]::Directory)) -ne 0) {
      throw "refusing symlink, reparse point, or directory destination: $path"
    }
    if ($forRetryCheck -and (($existingItem.Attributes -band [System.IO.FileAttributes]::ReadOnly) -ne 0)) {
      throw "refusing read-only destination: $path"
    }
  }
  try {
    $attrs = [System.IO.File]::GetAttributes($path)
    if (($attrs -band ([System.IO.FileAttributes]::ReparsePoint -bor [System.IO.FileAttributes]::Directory)) -ne 0) {
      throw "refusing symlink, reparse point, or directory destination: $path"
    }
    if ($forRetryCheck -and (($attrs -band [System.IO.FileAttributes]::ReadOnly) -ne 0)) {
      throw "refusing read-only destination: $path"
    }
  } catch [System.IO.FileNotFoundException] {
    if ($forRetryCheck) { return $false }
  } catch [System.IO.DirectoryNotFoundException] {
    if ($forRetryCheck) { return $false }
  }
  return $true
}

$null = Assert-SafeManagedDst $dstPath $false

$ext = [System.IO.Path]::GetExtension($relPath).ToLowerInvariant()
$lowerSlash = $relPath.Replace('\', '/').ToLowerInvariant()
$slashClean = $lowerSlash
if ($slashClean.StartsWith('./')) { $slashClean = $slashClean.Substring(2) }
$slashPrefixed = '/' + $slashClean

$unmanaged = ($ext -eq '.patch' -or $ext -eq '.raw' -or $ext -eq '.golden')
if (-not $unmanaged) {
  foreach ($seg in @(
    '/.backlogit/archive/', '/.backlog/archive/', '/docs/archive/',
    '/archive/checkpoints/', '/archive/checkpoint-amendments/', '/archive/checkpoint-repairs/',
    '/.gsd/checkpoints/amendments/',
    '/.backlogit/checkpoints/', '/.backlog/checkpoints/',
    '/.backlogit/reconcile/', '/.backlog/reconcile/',
    '/internal/ops/testdata/checkpoints/', '/testdata/checkpoints/'
  )) {
    if ($slashPrefixed.Contains($seg)) { $unmanaged = $true; break }
  }
}
if (-not $unmanaged -and -not [System.IO.Path]::IsPathRooted($relPath) -and -not $relPath.Contains(':')) {
  if ($slashClean -eq '.gsd/gsd' -or $slashClean.StartsWith('.gsd/gsd.') -or $slashClean.StartsWith('.gsd/gsd/')) {
    $unmanaged = $true
  } else {
    foreach ($pfx in @('.git/', '.engram/', '.kbdb/', '.bin/', 'vendor/', 'node_modules/', 'dist/', 'build/', 'checkpoints/')) {
      if ($slashClean.StartsWith($pfx)) { $unmanaged = $true; break }
    }
  }
}

$binaryExts = @('.png','.jpg','.jpeg','.gif','.webp','.ico','.pdf','.zip','.gz','.tar','.exe','.dll','.so','.dylib','.a','.o','.wasm','.woff','.woff2','.ttf','.eot','.bin','.dat','.db','.sqlite','.sqlite3','.pack','.idx')
$isBinary = $binaryExts -contains $ext
if (-not $unmanaged -and -not $isBinary -and $inBytes.Length -gt 0) {
  if ([Array]::IndexOf($inBytes, [byte]0) -ge 0) {
    $isBinary = $true
  } else {
    $strictUtf8 = New-Object System.Text.UTF8Encoding($false, $true)
    try {
      $null = $strictUtf8.GetString($inBytes)
    } catch {
      $isBinary = $true
    }
  }
}

[byte[]]$outBytes = $inBytes
if (-not $unmanaged -and -not $isBinary) {
  $start = 0
  if ($inBytes.Length -ge 3 -and $inBytes[0] -eq 0xEF -and $inBytes[1] -eq 0xBB -and $inBytes[2] -eq 0xBF) {
    $start = 3
  }
  if ($start -eq $inBytes.Length) {
    $outBytes = New-Object byte[] 0
  } else {
    $utf8NoBom = New-Object System.Text.UTF8Encoding($false, $false)
    $text = $utf8NoBom.GetString($inBytes, $start, $inBytes.Length - $start)
    $nlChars = [char[]]@([char]10)
    $text = $text.Replace("` + "`r`n" + `", "` + "`n" + `").Replace("` + "`r" + `", "` + "`n" + `").TrimEnd($nlChars)
    if ($ext -eq '.bat' -or $ext -eq '.cmd') {
      $text = $text.Replace("` + "`n" + `", "` + "`r`n" + `") + "` + "`r`n" + `"
    } else {
      $text = $text + "` + "`n" + `"
    }
    $outBytes = $utf8NoBom.GetBytes($text)
  }
}

$dir = [System.IO.Path]::GetDirectoryName($dstPath)
if ([string]::IsNullOrEmpty($dir)) { $dir = '.' }
$leaf = [System.IO.Path]::GetFileName($dstPath)
$tmpName = '.' + $leaf + '.tmp.' + [System.Guid]::NewGuid().ToString('N')
$tmpPath = [System.IO.Path]::Combine($dir, $tmpName)
$moved = $false
try {
  $fs = [System.IO.File]::Open($tmpPath, [System.IO.FileMode]::CreateNew, [System.IO.FileAccess]::Write, [System.IO.FileShare]::None)
  try {
    if ($outBytes.Length -gt 0) {
      $fs.Write($outBytes, 0, $outBytes.Length)
    }
    $fs.Flush($true)
  } finally {
    $fs.Dispose()
  }
  $backoffsMs = @(5, 10, 20, 40, 80, 150, 250, 400, 600)
  for ($attempt = 0; $attempt -le $backoffsMs.Length; $attempt++) {
    $null = Assert-SafeManagedDst $dstPath $false
    try {
      Move-Item -LiteralPath $tmpPath -Destination $dstPath -Force -ErrorAction Stop
      $moved = $true
      break
    } catch {
      $ex = $_.Exception
      $isTransient = ($ex -is [System.UnauthorizedAccessException]) -or ($ex -is [System.IO.IOException])
      if (-not $isTransient -or $attempt -ge $backoffsMs.Length) { throw }
      if (-not (Assert-SafeManagedDst $dstPath $true)) { throw }
      Start-Sleep -Milliseconds $backoffsMs[$attempt]
    }
  }
} finally {
  if (-not $moved -and (Test-Path -LiteralPath $tmpPath)) {
    Remove-Item -LiteralPath $tmpPath -Force -ErrorAction SilentlyContinue
  }
}`
}

// WriteManagedTextViaPowerShell invokes pwshBin with PowerShellWriteManagedTextScript
// streaming data over stdin and passing paths via environment variables.
func WriteManagedTextViaPowerShell(ctx context.Context, pwshBin, dstPath, relPath string, data []byte) error {
	if strings.TrimSpace(pwshBin) == "" {
		return errors.New("powershell binary path is required")
	}
	resolvedBin, err := exec.LookPath(pwshBin)
	if err != nil {
		return fmt.Errorf("resolve powershell binary %q: %w", pwshBin, err)
	}
	if strings.TrimSpace(dstPath) == "" {
		return errors.New("destination path is required")
	}
	absDst, err := filepath.Abs(dstPath)
	if err != nil {
		return fmt.Errorf("resolve destination path: %w", err)
	}
	cmd := exec.CommandContext(ctx, resolvedBin, "-NoProfile", "-NonInteractive", "-Command", PowerShellWriteManagedTextScript())
	cmd.Stdin = bytes.NewReader(data)
	filteredEnv := make([]string, 0, len(os.Environ())+2)
	for _, entry := range os.Environ() {
		key, _, _ := strings.Cut(entry, "=")
		if strings.EqualFold(key, "GSD_MANAGED_WRITE_DST_PATH") || strings.EqualFold(key, "GSD_MANAGED_WRITE_REL_PATH") {
			continue
		}
		filteredEnv = append(filteredEnv, entry)
	}
	cmd.Env = append(filteredEnv,
		"GSD_MANAGED_WRITE_DST_PATH="+absDst,
		"GSD_MANAGED_WRITE_REL_PATH="+relPath,
	)
	if out, err := cmd.CombinedOutput(); err != nil {
		return fmt.Errorf("powershell managed write failed: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return nil
}

func atomicWriteManagedTextChecked(dstPath, relPath string, data []byte, perm fs.FileMode, beforeRename func() error) error {
	normalized := NormalizeManagedTextBytesForPath(relPath, data)
	return atomicWriteFuncChecked(dstPath, perm, func(w io.Writer) error {
		_, err := w.Write(normalized)
		return err
	}, beforeRename)
}

func NormalizeManagedTextBytes(relPath string, data []byte) []byte {
	// Amendment records are content-addressed, so their bytes are never rewritten.
	if strings.Contains("/"+strings.TrimPrefix(strings.ToLower(filepath.ToSlash(relPath)), "./"), "/.gsd/checkpoints/amendments/") {
		return data
	}
	ext := strings.ToLower(filepath.Ext(relPath))
	switch ext {
	case ".png", ".jpg", ".jpeg", ".gif", ".webp", ".ico", ".pdf", ".zip", ".gz", ".exe", ".dll", ".so", ".a", ".o", ".wasm", ".woff", ".woff2", ".ttf", ".bin", ".dat", ".db", ".sqlite", ".sqlite3", ".patch":
		return data
	}
	if !utf8.Valid(data) || bytes.IndexByte(data, 0) >= 0 {
		return data
	}
	data = bytes.TrimPrefix(data, []byte{0xef, 0xbb, 0xbf})
	if ext == ".bat" || ext == ".cmd" {
		return data
	}
	return bytes.ReplaceAll(data, []byte("\r\n"), []byte("\n"))
}

func AtomicWriteNormalizedText(path string, data []byte, perm fs.FileMode) error {
	return atomicWriteNormalizedChecked(path, data, perm, nil)
}

func atomicWriteNormalizedChecked(path string, data []byte, perm fs.FileMode, beforeRename func() error) error {
	data = NormalizeManagedTextBytes(path, data)
	return atomicWriteFuncChecked(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	}, beforeRename)
}

// syncParentDir is the directory-durability seam; tests replace it.
var syncParentDir = syncDirectory

type atomicRenameFunc = func(src, dst string) error

// renameFile is the rename seam; tests replace it.
var renameFile atomicRenameFunc = os.Rename

var destinationLstat = os.Lstat
var vacateRenameFile = os.Rename
var rollbackRenameFile = os.Rename

var renameWithRetry = renameWithWindowsRetry
var concreteWindowsErrnoEnabled = runtime.GOOS == "windows"

var windowsRenameBackoffs = []time.Duration{
	5 * time.Millisecond,
	10 * time.Millisecond,
	20 * time.Millisecond,
	40 * time.Millisecond,
	80 * time.Millisecond,
	150 * time.Millisecond,
	250 * time.Millisecond,
	400 * time.Millisecond,
	600 * time.Millisecond,
}

var atomicDisplacementSequence atomic.Uint64

// WindowsFileRetryDelays returns the retry schedule for Windows file contention.
func WindowsFileRetryDelays() []time.Duration {
	return append([]time.Duration(nil), windowsRenameBackoffs...)
}

func isConcreteWindowsTransientError(err error) bool {
	var errno syscall.Errno
	return concreteWindowsErrnoEnabled && errors.As(err, &errno) &&
		(errno == syscall.Errno(5) || errno == syscall.Errno(32) || errno == syscall.Errno(33))
}

// RetryWindowsFileContention retries a file operation on concrete Windows sharing and access errors.
func RetryWindowsFileContention(ctx context.Context, action func() error) error {
	if ctx == nil || action == nil {
		return errors.New("file retry requires a context and action")
	}
	for attempt := 0; ; attempt++ {
		if err := ctx.Err(); err != nil {
			return err
		}
		err := action()
		if err == nil || attempt >= len(windowsRenameBackoffs) || !isConcreteWindowsTransientError(err) {
			return err
		}
		timer := time.NewTimer(windowsRenameBackoffs[attempt])
		select {
		case <-ctx.Done():
			timer.Stop()
			return ctx.Err()
		case <-timer.C:
		}
	}
}

func isTransientRenameError(err error) bool {
	if errors.Is(err, fs.ErrPermission) {
		return true
	}
	var errno syscall.Errno
	return errors.As(err, &errno) && (errno == syscall.Errno(5) || errno == syscall.Errno(32) || errno == syscall.Errno(33))
}

func validateRegularFileInfo(path string, info fs.FileInfo) error {
	if info == nil || info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 || !info.Mode().IsRegular() {
		return fmt.Errorf("refusing %s: not a regular file", path)
	}
	return nil
}

func lstatDestinationWithWindowsRetry(path string) (fs.FileInfo, error) {
	for attempt := 0; ; attempt++ {
		info, err := destinationLstat(path)
		if err == nil || errors.Is(err, fs.ErrNotExist) || attempt >= len(windowsRenameBackoffs) || !isConcreteWindowsTransientError(err) {
			return info, err
		}
		time.Sleep(windowsRenameBackoffs[attempt])
	}
}

func siblingDisplacementPath(path, marker string) (string, error) {
	clean := filepath.Clean(path)
	base := filepath.Base(clean)
	if strings.TrimSpace(path) == "" || clean == "." || clean == ".." ||
		base == "." || base == ".." || base == string(filepath.Separator) ||
		strings.ContainsAny(base, `/\:`) {
		return "", fmt.Errorf("unsafe displacement path %q", path)
	}
	seq := atomicDisplacementSequence.Add(1)
	name := fmt.Sprintf(".%s.%s-%d-%d-%d.tmp", base, marker, os.Getpid(), time.Now().UnixNano(), seq)
	return filepath.Join(filepath.Dir(clean), name), nil
}

func rollbackDisplacedFile(displaced, dst string) error {
	var err error
	for attempt := 0; ; attempt++ {
		err = rollbackRenameFile(displaced, dst)
		if err == nil || attempt >= len(windowsRenameBackoffs) || !isConcreteWindowsTransientError(err) {
			return err
		}
		time.Sleep(windowsRenameBackoffs[attempt])
	}
}

func renameWithWindowsRetry(src, dst string, beforeRename func() error) error {
	for attempt := 0; ; attempt++ {
		if beforeRename != nil {
			if err := beforeRename(); err != nil {
				return fmt.Errorf("atomic write: pre-rename check: %w", err)
			}
		}
		err := renameFile(src, dst)
		if err == nil {
			return nil
		}
		if !isConcreteWindowsTransientError(err) {
			return fmt.Errorf("atomic write: rename: %w", err)
		}

		dstInfo, statErr := lstatDestinationWithWindowsRetry(dst)
		if statErr == nil {
			if validateErr := validateRegularFileInfo(dst, dstInfo); validateErr != nil {
				return fmt.Errorf("atomic write: destination validation: %w: %w", validateErr, err)
			}
			if dstInfo.Mode().Perm()&0o200 == 0 {
				return fmt.Errorf("atomic write: rename: %w", err)
			}
			displaced, pathErr := siblingDisplacementPath(dst, "gsd-old")
			if pathErr != nil {
				return fmt.Errorf("atomic write: stage destination: %w", pathErr)
			}
			if beforeRename != nil {
				if checkErr := beforeRename(); checkErr != nil {
					return fmt.Errorf("atomic write: pre-stage check: %w", checkErr)
				}
			}
			if stageErr := os.Rename(dst, displaced); stageErr == nil {
				var renameErr error
				for installAttempt := 0; ; installAttempt++ {
					renameErr = renameFile(src, dst)
					if renameErr == nil {
						_ = os.Remove(displaced)
						return nil
					}
					if installAttempt >= len(windowsRenameBackoffs) || !isConcreteWindowsTransientError(renameErr) {
						break
					}
					time.Sleep(windowsRenameBackoffs[installAttempt])
				}
				restoreErr := rollbackDisplacedFile(displaced, dst)
				if restoreErr != nil {
					return fmt.Errorf("atomic write: install staged file: %w", errors.Join(renameErr, fmt.Errorf("restore displaced destination %s -> %s: %w", displaced, dst, restoreErr)))
				}
				return fmt.Errorf("atomic write: rename after stage-aside: %w", renameErr)
			} else if !isConcreteWindowsTransientError(stageErr) {
				return fmt.Errorf("atomic write: stage destination aside: %w", stageErr)
			}
		} else if !errors.Is(statErr, fs.ErrNotExist) {
			return fmt.Errorf("atomic write: stat destination after rename failure: %w", statErr)
		}

		if attempt < len(windowsRenameBackoffs) {
			time.Sleep(windowsRenameBackoffs[attempt])
			continue
		}
		return fmt.Errorf("atomic write: rename: %w", err)
	}
}

// RenameFileReplaceAtomic renames src over dst while tolerating bounded
// Windows sharing/contention errors for regular files.
func RenameFileReplaceAtomic(src, dst string) error {
	srcInfo, err := os.Lstat(src)
	if err != nil {
		return fmt.Errorf("atomic replace: stat source: %w", err)
	}
	if err := validateRegularFileInfo(src, srcInfo); err != nil {
		return fmt.Errorf("atomic replace: source validation: %w", err)
	}
	dstInfo, err := lstatDestinationWithWindowsRetry(dst)
	if err == nil {
		if err := validateRegularFileInfo(dst, dstInfo); err != nil {
			return fmt.Errorf("atomic replace: destination validation: %w", err)
		}
		if os.SameFile(srcInfo, dstInfo) {
			return nil
		}
	} else if !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("atomic replace: stat destination: %w", err)
	}
	return renameWithWindowsRetry(src, dst, nil)
}

// RemoveFileVacatePath removes a regular file, vacating its pathname first on
// Windows so a subsequent create cannot observe a DELETE_PENDING ghost.
func RemoveFileVacatePath(path string) error {
	info, err := lstatDestinationWithWindowsRetry(path)
	if errors.Is(err, fs.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("vacate path: stat: %w", err)
	}
	if err := validateRegularFileInfo(path, info); err != nil {
		return fmt.Errorf("vacate path: validation: %w", err)
	}
	if !concreteWindowsErrnoEnabled {
		if err := os.Remove(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return fmt.Errorf("vacate path: remove: %w", err)
		}
		return nil
	}
	displaced, err := siblingDisplacementPath(path, "gsd-del")
	if err != nil {
		return fmt.Errorf("vacate path: name temporary path: %w", err)
	}
	for attempt := 0; ; attempt++ {
		err = vacateRenameFile(path, displaced)
		if err == nil {
			break
		}
		if errors.Is(err, fs.ErrNotExist) {
			return nil
		}
		if info.Mode().Perm()&0o200 == 0 {
			return fmt.Errorf("vacate path: stage aside: %w", err)
		}
		if attempt >= len(windowsRenameBackoffs) || !isConcreteWindowsTransientError(err) {
			return fmt.Errorf("vacate path: stage aside: %w", err)
		}
		time.Sleep(windowsRenameBackoffs[attempt])
	}
	if err := os.Remove(displaced); err != nil && !errors.Is(err, fs.ErrNotExist) {
		return fmt.Errorf("vacate path: remove staged file %s: %w", displaced, err)
	}
	return nil
}

// syncDirectory fsyncs dir so a rename or unlink inside it survives a crash. It
// is a no-op on Windows, and tolerates filesystems that do not support
// directory fsync; real I/O errors are returned.
func syncDirectory(dir string) error {
	if runtime.GOOS == "windows" {
		return nil
	}
	d, err := os.Open(dir)
	if err != nil {
		return err
	}
	serr := d.Sync()
	if cerr := d.Close(); serr == nil {
		serr = cerr
	}
	if errors.Is(serr, syscall.EINVAL) || errors.Is(serr, syscall.ENOTSUP) || errors.Is(serr, syscall.EBADF) {
		return nil
	}
	return serr
}

// syncDirDurable runs syncParentDir and types any failure as
// ErrAtomicWriteParentSync (without double wrapping).
func syncDirDurable(dir string) error {
	err := syncParentDir(dir)
	if err == nil || errors.Is(err, ErrAtomicWriteParentSync) {
		return err
	}
	return fmt.Errorf("sync dir %s: %w: %w", dir, ErrAtomicWriteParentSync, err)
}

// SyncDirectoryDurable fsyncs dir so a directory entry created or appended to
// inside it survives a crash. Failures are typed ErrAtomicWriteParentSync. It is
// the exported form of the package's directory-durability primitive.
func SyncDirectoryDurable(dir string) error {
	return syncDirDurable(dir)
}

// AtomicWriteFile atomically replaces path with data. A reader of path observes
// either the complete previous content or the complete new content, never a
// prefix. See AtomicWriteFunc for the mechanism.
func AtomicWriteFile(path string, data []byte, perm fs.FileMode) error {
	return AtomicWriteFunc(path, perm, func(w io.Writer) error {
		_, err := w.Write(data)
		return err
	})
}

// AtomicWriteFunc streams content produced by fill into a temporary file that
// is created in the DESTINATION directory (so the final rename stays within one
// filesystem), fsyncs it, closes it, and renames it over path. If fill returns
// an error, or any later step fails, the temporary file is removed and the
// destination is left exactly as it was. The writer handed to fill is the
// temporary *os.File.
//
// A symlink or other non-regular destination is refused. After the rename the
// parent directory is synced; a failure there returns an error wrapping
// ErrAtomicWriteParentSync, and the new content IS already in place.
//
// This is the only sanctioned way for safe operations to mutate a file.
func AtomicWriteFunc(path string, perm fs.FileMode, fill func(w io.Writer) error) (err error) {
	return atomicWriteFuncChecked(path, perm, fill, nil)
}

func atomicWriteFuncChecked(path string, perm fs.FileMode, fill func(w io.Writer) error, beforeRename func() error) (err error) {
	return AtomicWriteWithChecks(path, perm, fill, beforeRename, syncParentDir)
}

// AtomicWriteWithChecks writes as AtomicWriteFunc does, with a pre-publication
// check and a directory sync callback for transactions that sync other entries.
func AtomicWriteWithChecks(path string, perm fs.FileMode, fill func(io.Writer) error, beforeRename func() error, syncDir func(string) error) (err error) {
	dir := filepath.Dir(path)
	if info, lerr := lstatDestinationWithWindowsRetry(path); lerr == nil {
		if info.Mode()&os.ModeSymlink != 0 || info.Mode()&os.ModeIrregular != 0 || !info.Mode().IsRegular() {
			return fmt.Errorf("atomic write: refusing %s: destination is a symlink or not a regular file", filepath.Base(path))
		}
	} else if !errors.Is(lerr, fs.ErrNotExist) {
		return fmt.Errorf("atomic write: stat destination: %w", lerr)
	}
	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("atomic write: create temp in %s: %w", dir, err)
	}
	tmpName := tmp.Name()
	closed, done := false, false
	defer func() {
		if !done { // error return or panic inside fill
			if !closed {
				_ = tmp.Close()
			}
			_ = os.Remove(tmpName)
		}
	}()

	if err = fill(tmp); err != nil {
		return fmt.Errorf("atomic write: fill: %w", err)
	}
	if err = tmp.Chmod(perm); err != nil {
		return fmt.Errorf("atomic write: chmod: %w", err)
	}
	if err = tmp.Sync(); err != nil {
		return fmt.Errorf("atomic write: fsync: %w", err)
	}
	closed = true
	if err = tmp.Close(); err != nil {
		return fmt.Errorf("atomic write: close: %w", err)
	}
	if err = renameWithRetry(tmpName, path, beforeRename); err != nil {
		return err
	}
	done = true
	if err = syncDir(dir); err != nil {
		if errors.Is(err, ErrAtomicWriteParentSync) {
			return err
		}
		return fmt.Errorf("atomic write: sync parent dir: %w: %w", ErrAtomicWriteParentSync, err)
	}
	return nil
}
