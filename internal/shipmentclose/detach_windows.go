//go:build windows

package shipmentclose

import (
	"os/exec"
	"syscall"
)

// detachedProcess is the DETACHED_PROCESS creation flag: the child gets no console and survives the caller's exit.
const detachedProcess = 0x00000008

// configureDetachedSupervisor starts the supervisor detached, in its own process group, with no console window.
func configureDetachedSupervisor(cmd *exec.Cmd) {
	cmd.SysProcAttr = &syscall.SysProcAttr{
		CreationFlags: syscall.CREATE_NEW_PROCESS_GROUP | detachedProcess,
		HideWindow:    true,
	}
}
