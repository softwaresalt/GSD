//go:build linux

package ops

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/softwaresalt/GSD/internal/procexec"
	"golang.org/x/sys/unix"
)

const subreaperEnvKey = "GSD_INTERNAL_VERIFY_SUBREAPER"

func init() {
	if os.Getenv(subreaperEnvKey) == "1" {
		os.Exit(runVerifySubreaperHelperMain())
	}
	platformSupervisedRunner = runLinuxSubreaperSupervisedFixedArgv
}

type linuxSubreaperRequest struct {
	Argv           []string `json:"argv"`
	Dir            string   `json:"dir"`
	HasExplicitEnv bool     `json:"has_explicit_env"`
	Env            []string `json:"env,omitempty"`
	MaxOutputBytes int64    `json:"max_output_bytes"`
}

type linuxSubreaperResponse struct {
	Stdout        []byte `json:"stdout,omitempty"`
	Stderr        []byte `json:"stderr,omitempty"`
	ExitCode      int    `json:"exit_code"`
	Overflow      bool   `json:"overflow,omitempty"`
	TimedOut      bool   `json:"timed_out,omitempty"`
	QuiescenceErr string `json:"quiescence_err,omitempty"`
	ExecErr       string `json:"exec_err,omitempty"`
}

func scrubSubreaperEnv(base []string) []string {
	out := make([]string, 0, len(base))
	prefix := subreaperEnvKey + "="
	for _, kv := range base {
		if strings.HasPrefix(kv, prefix) {
			continue
		}
		out = append(out, kv)
	}
	return out
}

func withSubreaperEnv(base []string) []string {
	out := scrubSubreaperEnv(base)
	return append(out, subreaperEnvKey+"=1")
}

type procStatInfo struct {
	PID  int
	PPID int
	PGID int
	SID  int
}

func readProcStat(pid int) (procStatInfo, bool) {
	raw, err := os.ReadFile(fmt.Sprintf("/proc/%d/stat", pid))
	if err != nil {
		return procStatInfo{}, false
	}
	s := string(raw)
	rp := strings.LastIndexByte(s, ')')
	if rp < 0 || rp+2 >= len(s) {
		return procStatInfo{}, false
	}
	fields := strings.Fields(s[rp+2:])
	// fields[0]=state, [1]=ppid, [2]=pgrp, [3]=session
	if len(fields) < 4 {
		return procStatInfo{}, false
	}
	ppid, err1 := strconv.Atoi(fields[1])
	pgid, err2 := strconv.Atoi(fields[2])
	sid, err3 := strconv.Atoi(fields[3])
	if err1 != nil || err2 != nil || err3 != nil {
		return procStatInfo{}, false
	}
	return procStatInfo{PID: pid, PPID: ppid, PGID: pgid, SID: sid}, true
}

func scanAllProcStats() []procStatInfo {
	entries, err := os.ReadDir("/proc")
	if err != nil {
		return nil
	}
	var out []procStatInfo
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		pid, err := strconv.Atoi(entry.Name())
		if err != nil || pid <= 0 {
			continue
		}
		if st, ok := readProcStat(pid); ok {
			out = append(out, st)
		}
	}
	return out
}

// collectSessionDescendants returns:
//   - ownedPIDs: EVERY process in supervisor S's session or descended from rootPID/supervisorPID
//     with pid != supervisorPID && pid > 1 (even if a workload joined supervisorPGID).
//   - groupPGIDs: PGIDs in supervisor S's session strictly excluding supervisorPGID so
//     negative-PGID group signals never hit S itself.
func collectSessionDescendants(rootPID, supervisorPID, supervisorPGID int) (ownedPIDs []int, groupPGIDs []int) {
	supStat, ok := readProcStat(supervisorPID)
	supervisorSID := 0
	if ok {
		supervisorSID = supStat.SID
	}
	procs := scanAllProcStats()
	childrenOf := make(map[int][]int, len(procs))
	byPID := make(map[int]procStatInfo, len(procs))
	for _, p := range procs {
		byPID[p.PID] = p
		if p.PID != p.PPID {
			childrenOf[p.PPID] = append(childrenOf[p.PPID], p.PID)
		}
	}

	ownedSet := make(map[int]bool)
	var queue []int
	if rootPID > 1 && rootPID != supervisorPID {
		if rp, exists := byPID[rootPID]; exists && (rp.PPID == supervisorPID || (supervisorSID > 0 && rp.SID == supervisorSID)) {
			ownedSet[rootPID] = true
			queue = append(queue, rootPID)
		}
	}
	for _, child := range childrenOf[supervisorPID] {
		if child > 1 && child != supervisorPID && !ownedSet[child] {
			ownedSet[child] = true
			queue = append(queue, child)
		}
	}
	if supervisorSID > 0 {
		for _, p := range procs {
			if p.PID > 1 && p.PID != supervisorPID && p.SID == supervisorSID && !ownedSet[p.PID] {
				ownedSet[p.PID] = true
				queue = append(queue, p.PID)
			}
		}
	}
	for len(queue) > 0 {
		cur := queue[0]
		queue = queue[1:]
		for _, child := range childrenOf[cur] {
			if child > 1 && child != supervisorPID && !ownedSet[child] {
				ownedSet[child] = true
				queue = append(queue, child)
			}
		}
	}

	pgidSet := make(map[int]bool)
	for pid := range ownedSet {
		ownedPIDs = append(ownedPIDs, pid)
		if info, exists := byPID[pid]; exists {
			if supervisorSID > 0 && info.SID == supervisorSID && info.PGID != supervisorPGID && info.PGID > 1 {
				pgidSet[info.PGID] = true
			}
		}
	}
	for pgid := range pgidSet {
		groupPGIDs = append(groupPGIDs, pgid)
	}
	return ownedPIDs, groupPGIDs
}

func reapOwnedPIDs(pids []int) {
	for _, pid := range pids {
		if pid <= 1 {
			continue
		}
		var ws unix.WaitStatus
		for {
			wpid, err := unix.Wait4(pid, &ws, syscall.WNOHANG, nil)
			if wpid <= 0 || err != nil {
				break
			}
		}
	}
}

func terminateAndReapSubreaperOwnedTree(rootPID, supervisorPID, supervisorPGID int) error {
	// First pass: SIGTERM to non-supervisor PGIDs and every individual owned PID.
	ownedPIDs, groupPGIDs := collectSessionDescendants(rootPID, supervisorPID, supervisorPGID)
	reapOwnedPIDs(ownedPIDs)
	if len(ownedPIDs) == 0 {
		return nil
	}
	for _, pgid := range groupPGIDs {
		_ = unix.Kill(-pgid, syscall.SIGTERM)
	}
	for _, pid := range ownedPIDs {
		_ = unix.Kill(pid, syscall.SIGTERM)
	}

	deadline := time.Now().Add(400 * time.Millisecond)
	for time.Now().Before(deadline) {
		reapOwnedPIDs(ownedPIDs)
		remaining, _ := collectSessionDescendants(rootPID, supervisorPID, supervisorPGID)
		if len(remaining) == 0 {
			return nil
		}
		ownedPIDs = remaining
		time.Sleep(15 * time.Millisecond)
	}

	// Escalate to SIGKILL for stubborn or newly reparented descendants.
	killDeadline := time.Now().Add(2 * time.Second)
	for time.Now().Before(killDeadline) {
		ownedPIDs, groupPGIDs = collectSessionDescendants(rootPID, supervisorPID, supervisorPGID)
		if len(ownedPIDs) == 0 {
			return nil
		}
		for _, pgid := range groupPGIDs {
			_ = unix.Kill(-pgid, syscall.SIGKILL)
		}
		for _, pid := range ownedPIDs {
			_ = unix.Kill(pid, syscall.SIGKILL)
		}
		reapOwnedPIDs(ownedPIDs)
		remaining, _ := collectSessionDescendants(rootPID, supervisorPID, supervisorPGID)
		if len(remaining) == 0 {
			return nil
		}
		time.Sleep(15 * time.Millisecond)
	}

	remaining, _ := collectSessionDescendants(rootPID, supervisorPID, supervisorPGID)
	if len(remaining) > 0 {
		return fmt.Errorf("%w: %d verification descendants survived subreaper cleanup (%v)", ErrVerificationDescendantQuiescenceFailed, len(remaining), remaining)
	}
	return nil
}

func runVerifySubreaperHelperMain() int {
	// First action: consume and unset GSD_INTERNAL_VERIFY_SUBREAPER.
	_ = os.Unsetenv(subreaperEnvKey)
	runtime.LockOSThread()

	specFile := os.NewFile(3, "spec")
	statusFile := os.NewFile(4, "status")
	if specFile != nil {
		unix.CloseOnExec(int(specFile.Fd()))
	}
	if statusFile != nil {
		unix.CloseOnExec(int(statusFile.Fd()))
	}
	writeResp := func(resp linuxSubreaperResponse) {
		if statusFile == nil {
			return
		}
		if b, err := json.Marshal(resp); err == nil {
			_, _ = statusFile.Write(b)
		}
		_ = statusFile.Close()
	}

	if err := unix.Prctl(unix.PR_SET_CHILD_SUBREAPER, 1, 0, 0, 0); err != nil {
		writeResp(linuxSubreaperResponse{
			ExitCode:      1,
			QuiescenceErr: fmt.Sprintf("%s: prctl PR_SET_CHILD_SUBREAPER: %v", ErrVerificationDescendantQuiescenceFailed.Error(), err),
		})
		return 1
	}
	if _, err := os.ReadFile("/proc/self/stat"); err != nil {
		writeResp(linuxSubreaperResponse{
			ExitCode:      1,
			QuiescenceErr: fmt.Sprintf("%s: /proc/self/stat unreadable: %v", ErrVerificationDescendantQuiescenceFailed.Error(), err),
		})
		return 1
	}

	rawSpec, err := io.ReadAll(specFile)
	_ = specFile.Close()
	if err != nil {
		writeResp(linuxSubreaperResponse{
			ExitCode: 1,
			ExecErr:  fmt.Sprintf("read subreaper spec: %v", err),
		})
		return 1
	}
	var req linuxSubreaperRequest
	if err := json.Unmarshal(rawSpec, &req); err != nil || len(req.Argv) == 0 {
		writeResp(linuxSubreaperResponse{
			ExitCode: 1,
			ExecErr:  fmt.Sprintf("decode subreaper spec: %v", err),
		})
		return 1
	}

	supervisorPID := os.Getpid()
	supervisorPGID, pgidErr := syscall.Getpgid(0)
	if pgidErr != nil || supervisorPGID <= 0 {
		writeResp(linuxSubreaperResponse{
			ExitCode:      1,
			QuiescenceErr: fmt.Sprintf("%s: getpgid(0): %v", ErrVerificationDescendantQuiescenceFailed.Error(), pgidErr),
		})
		return 1
	}

	var childEnv []string
	if req.HasExplicitEnv {
		childEnv = scrubSubreaperEnv(req.Env)
	} else {
		childEnv = scrubSubreaperEnv(os.Environ())
	}

	limit := req.MaxOutputBytes
	if limit <= 0 {
		limit = procexec.DefaultMaxExecOutputBytes
	}
	pCtx, pCancel := context.WithCancel(context.Background())
	defer pCancel()

	sigCh := make(chan os.Signal, 4)
	signal.Notify(sigCh, syscall.SIGTERM, syscall.SIGINT, syscall.SIGHUP)
	defer signal.Stop(sigCh)

	lifelineEOF := make(chan struct{})
	go func() {
		_, _ = io.Copy(io.Discard, os.Stdin)
		close(lifelineEOF)
	}()

	var disconnected atomic.Bool
	go func() {
		select {
		case <-lifelineEOF:
			disconnected.Store(true)
			pCancel()
		case <-sigCh:
			disconnected.Store(true)
			pCancel()
		case <-pCtx.Done():
		}
	}()

	var overflow atomic.Bool
	pOut := &syncBoundedBuffer{limit: limit, overflow: &overflow, cancel: pCancel}
	pErr := &syncBoundedBuffer{limit: limit, overflow: &overflow, cancel: pCancel}

	pCmd := exec.CommandContext(pCtx, req.Argv[0], req.Argv[1:]...)
	pCmd.WaitDelay = 5 * time.Second
	pCmd.Dir = req.Dir
	pCmd.Env = childEnv
	pCmd.Stdin = nil
	pCmd.Stdout = pOut
	pCmd.Stderr = pErr
	pCmd.SysProcAttr = &syscall.SysProcAttr{
		Setpgid: true,
	}
	pCmd.Cancel = func() error {
		if pCmd.Process != nil {
			_ = unix.Kill(-pCmd.Process.Pid, syscall.SIGKILL)
		}
		return terminateAndReapSubreaperOwnedTree(0, supervisorPID, supervisorPGID)
	}

	if err := pCmd.Start(); err != nil {
		writeResp(linuxSubreaperResponse{
			ExitCode: 1,
			ExecErr:  fmt.Sprintf("verifyrunner start child: %v", err),
		})
		return 1
	}
	rootPID := pCmd.Process.Pid
	waitErr := pCmd.Wait()

	quiesceErr := terminateAndReapSubreaperOwnedTree(rootPID, supervisorPID, supervisorPGID)

	resp := linuxSubreaperResponse{
		Stdout:   pOut.Bytes(),
		Stderr:   pErr.Bytes(),
		Overflow: overflow.Load(),
		TimedOut: disconnected.Load(),
	}
	if quiesceErr != nil {
		resp.QuiescenceErr = quiesceErr.Error()
		resp.ExitCode = 1
	} else if waitErr != nil {
		var ee *exec.ExitError
		if errors.As(waitErr, &ee) {
			resp.ExitCode = ee.ExitCode()
		} else {
			resp.ExitCode = 1
			if errors.Is(waitErr, exec.ErrWaitDelay) {
				resp.QuiescenceErr = fmt.Sprintf("%s: %v", ErrVerificationDescendantQuiescenceFailed.Error(), waitErr)
			} else {
				resp.ExecErr = waitErr.Error()
			}
		}
	}
	writeResp(resp)
	return 0
}

func runLinuxSubreaperSupervisedFixedArgv(runCtx context.Context, spec VerificationSpec, resolvedDir string, argv []string) (supervisedExecResult, error) {
	subExe, err := os.Executable()
	if err != nil {
		return supervisedExecResult{}, fmt.Errorf("%w: resolve self executable for subreaper: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}

	lifelineR, lifelineW, err := os.Pipe()
	if err != nil {
		return supervisedExecResult{}, fmt.Errorf("%w: lifeline pipe: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}
	specR, specW, err := os.Pipe()
	if err != nil {
		_ = lifelineR.Close()
		_ = lifelineW.Close()
		return supervisedExecResult{}, fmt.Errorf("%w: spec pipe: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}
	statusR, statusW, err := os.Pipe()
	if err != nil {
		_ = lifelineR.Close()
		_ = lifelineW.Close()
		_ = specR.Close()
		_ = specW.Close()
		return supervisedExecResult{}, fmt.Errorf("%w: status pipe: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}

	req := linuxSubreaperRequest{
		Argv:           argv,
		Dir:            resolvedDir,
		HasExplicitEnv: spec.Env != nil,
		Env:            spec.Env,
		MaxOutputBytes: spec.MaxOutputBytes,
	}
	reqBytes, err := json.Marshal(req)
	if err != nil {
		_ = lifelineR.Close()
		_ = lifelineW.Close()
		_ = specR.Close()
		_ = specW.Close()
		_ = statusR.Close()
		_ = statusW.Close()
		return supervisedExecResult{}, err
	}

	subCmd := exec.Command(subExe)
	subCmd.Env = withSubreaperEnv(os.Environ())
	subCmd.Dir = resolvedDir
	subCmd.Stdin = lifelineR
	subCmd.ExtraFiles = []*os.File{specR, statusW}
	// Dedicated new POSIX session (Setsid: true without Setpgid and without Pdeathsig).
	subCmd.SysProcAttr = &syscall.SysProcAttr{
		Setsid: true,
	}

	if err := subCmd.Start(); err != nil {
		_ = lifelineR.Close()
		_ = lifelineW.Close()
		_ = specR.Close()
		_ = specW.Close()
		_ = statusR.Close()
		_ = statusW.Close()
		return supervisedExecResult{}, fmt.Errorf("%w: start subreaper helper: %v", ErrVerificationDescendantQuiescenceFailed, err)
	}
	_ = lifelineR.Close()
	_ = specR.Close()
	_ = statusW.Close()

	_, writeErr := specW.Write(reqBytes)
	_ = specW.Close()
	if writeErr != nil {
		_ = lifelineW.Close()
		_ = subCmd.Wait()
		_ = statusR.Close()
		return supervisedExecResult{}, fmt.Errorf("%w: send subreaper spec: %v", ErrVerificationDescendantQuiescenceFailed, writeErr)
	}

	var closeLifelineOnce sync.Once
	closeLifeline := func() {
		closeLifelineOnce.Do(func() {
			_ = lifelineW.Close()
		})
	}
	ctxWatcherDone := make(chan struct{})
	var watcherWG sync.WaitGroup
	watcherWG.Add(1)
	go func() {
		defer watcherWG.Done()
		select {
		case <-runCtx.Done():
			closeLifeline()
		case <-ctxWatcherDone:
		}
	}()

	statusBytes, readErr := io.ReadAll(io.LimitReader(statusR, 256<<20))
	_ = statusR.Close()
	close(ctxWatcherDone)
	watcherWG.Wait()
	closeLifeline()
	waitErr := subCmd.Wait()

	var resp linuxSubreaperResponse
	if len(statusBytes) > 0 {
		if uerr := json.Unmarshal(statusBytes, &resp); uerr != nil {
			return supervisedExecResult{}, fmt.Errorf("%w: invalid subreaper response: %v", ErrVerificationDescendantQuiescenceFailed, uerr)
		}
	} else if readErr != nil || waitErr != nil {
		return supervisedExecResult{}, fmt.Errorf("%w: subreaper helper failed (read=%v wait=%v)", ErrVerificationDescendantQuiescenceFailed, readErr, waitErr)
	}

	res := supervisedExecResult{
		Stdout:   resp.Stdout,
		Stderr:   resp.Stderr,
		ExitCode: resp.ExitCode,
	}
	if resp.QuiescenceErr != "" {
		return res, fmt.Errorf("%w: %s", ErrVerificationDescendantQuiescenceFailed, resp.QuiescenceErr)
	}
	if resp.Overflow {
		limit := spec.MaxOutputBytes
		if limit <= 0 {
			limit = procexec.DefaultMaxExecOutputBytes
		}
		return res, fmt.Errorf("%w: limit %d bytes", procexec.ErrExecOutputTooLarge, limit)
	}
	if runCtx.Err() != nil {
		return res, runCtx.Err()
	}
	if resp.ExecErr != "" {
		return res, fmt.Errorf("verifyrunner: %s", resp.ExecErr)
	}
	if waitErr != nil {
		return res, fmt.Errorf("%w: subreaper wait: %v", ErrVerificationDescendantQuiescenceFailed, waitErr)
	}
	return res, nil
}

// Unused helper guard for filepath import if needed.
var _ = filepath.Clean
