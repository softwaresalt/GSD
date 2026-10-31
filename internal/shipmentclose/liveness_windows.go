//go:build windows

package shipmentclose

import (
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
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

// isProcessAlivePlatform asks tasklist whether pid is present in the process table.
func isProcessAlivePlatform(pid int) bool {
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, system32Tool("tasklist"), "/FI", fmt.Sprintf("PID eq %d", pid), "/NH", "/FO", "CSV")
	var out bytes.Buffer
	cmd.Stdout = &out
	if err := cmd.Run(); err != nil {
		return false
	}
	return strings.Contains(out.String(), fmt.Sprintf("%q", strconv.Itoa(pid)))
}

// configureSubprocessGroup kills the whole process tree on cancellation via taskkill /T /F.
//
//nolint:unused // wired into executeShipSubprocessDefault by 223.002-T; remove this directive then.
func configureSubprocessGroup(cmd *exec.Cmd) {
	cmd.Cancel = func() error {
		if cmd.Process == nil {
			return nil
		}
		_ = exec.Command(system32Tool("taskkill"), "/T", "/F", "/PID", strconv.Itoa(cmd.Process.Pid)).Run()
		return cmd.Process.Kill()
	}
}
