//go:build !windows

package shipmentclose

import (
	"os/exec"
	"syscall"
)

// configureDetachedSupervisor makes the supervisor lead its own process group, so signals sent to the foreground
// caller's group cannot reach it.
func configureDetachedSupervisor(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
}
