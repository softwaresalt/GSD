//go:build windows

package shipmentclose

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"syscall"
	"time"
)

// system32Tool prefers the System32 binary so a PATH-planted lookalike is not executed.
func system32Tool(name string) string {
	if sr := os.Getenv("SystemRoot"); sr != "" {
		p := filepath.Join(sr, "System32", name+".exe")
		if info, err := os.Stat(p); err == nil && !info.IsDir() {
			return p
		}
	}
	return name
}

func resolveTasklistTool() (string, error) {
	tool := system32Tool("tasklist")
	if filepath.IsAbs(tool) {
		return tool, nil
	}
	return exec.LookPath(tool)
}

// isProcessAlivePlatform checks a process handle first and falls back to tasklist on unknown errors.
// An unavailable tasklist or failed fallback is unknown liveness and reports alive (fail closed).
func isProcessAlivePlatform(pid int) bool {
	tasklist, err := resolveTasklistTool()
	if err != nil {
		return true
	}
	if pid <= 0 {
		return false
	}
	const processQueryLimitedInformation = 0x1000
	const stillActive = 259
	handle, err := syscall.OpenProcess(processQueryLimitedInformation, false, uint32(pid))
	if err == nil {
		var code uint32
		err = syscall.GetExitCodeProcess(handle, &code)
		// The handle is no longer needed regardless of the query outcome.
		_ = syscall.CloseHandle(handle)
		if err == nil {
			return code == stillActive
		}
	} else if errors.Is(err, syscall.Errno(87)) { // ERROR_INVALID_PARAMETER: no such PID
		return false
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, tasklist, "/FI", fmt.Sprintf("PID eq %d", pid), "/NH", "/FO", "CSV")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return true
	}
	return strings.Contains(out.String(), fmt.Sprintf("%q", strconv.Itoa(pid)))
}

// killSubprocessTree best-effort kills pid and its descendants via taskkill /T /F, bounded so it cannot hang.
func killSubprocessTree(pid int) {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_ = exec.CommandContext(ctx, system32Tool("taskkill"), "/T", "/F", "/PID", strconv.Itoa(pid)).Run()
}

// cleanupSubprocessGroupAfterExit is intentionally a no-op on Windows: the ship child has already exited, so its PID
// no longer anchors a process tree and taskkill /T on it could hit a recycled PID. Descendants that outlive a
// child that exited on its own therefore cannot be cleaned up here; the Job Object limitation is tracked in stash
// 9CAC4404. The timeout path still kills the whole tree via configureSubprocessGroup.
func cleanupSubprocessGroupAfterExit(_ int) {}

// configureSubprocessGroup kills the whole process tree on cancellation via taskkill /T /F.
func configureSubprocessGroup(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		killSubprocessTree(cmd.Process.Pid)
		return cmd.Process.Kill()
	}
}
