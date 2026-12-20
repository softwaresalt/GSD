package cli

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/softwaresalt/GSD/internal/safefs"
)

// KBDBConformanceReport captures Tier A (normative MCP 2024-11-05 standard handshake,
// EOF exit latency, and sequential/concurrent reconnect plateau) and Tier B
// (early-message pipelining robustness) results for a kbdb stdio server binary.
type KBDBConformanceReport struct {
	BinaryPath                      string        `json:"binary_path"`
	TierAInitialized                bool          `json:"tier_a_initialized"`
	TierAToolsListed                bool          `json:"tier_a_tools_listed"`
	TierAStatusCalled               bool          `json:"tier_a_status_called"`
	TierAEOFLatency                 time.Duration `json:"tier_a_eof_latency"`
	TierASequentialCyclesPassed     int           `json:"tier_a_sequential_cycles_passed"`
	TierAConcurrentSessionsPassed   int           `json:"tier_a_concurrent_sessions_passed"`
	TierAPeakConcurrentProcesses    int32         `json:"tier_a_peak_concurrent_processes"`
	TierAPostEOFActiveProcesses     int32         `json:"tier_a_post_eof_active_processes"`
	EarlyMessagePipeliningSupported bool          `json:"early_message_pipelining_supported"`
}

const kbdbStderrCaptureLimit = 4096

type kbdbImmediateInitializeEOFError struct {
	exitErr error
	stderr  string
}

func (e *kbdbImmediateInitializeEOFError) Error() string {
	return fmt.Sprintf("read initialize: %v exit=%v stderr=%q", io.EOF, e.exitErr, e.stderr)
}

func (e *kbdbImmediateInitializeEOFError) Unwrap() error {
	return io.EOF
}

type boundedStderrCapture struct {
	mu        sync.Mutex
	buf       []byte
	bytesSeen int
}

func (c *boundedStderrCapture) Write(p []byte) (int, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	c.bytesSeen += len(p)
	c.buf = append(c.buf, p...)
	if len(c.buf) > kbdbStderrCaptureLimit {
		overflow := len(c.buf) - kbdbStderrCaptureLimit
		copy(c.buf, c.buf[overflow:])
		c.buf = c.buf[:kbdbStderrCaptureLimit]
	}
	return len(p), nil
}

func (c *boundedStderrCapture) String() string {
	c.mu.Lock()
	defer c.mu.Unlock()
	return strings.TrimSpace(string(c.buf))
}

func (c *boundedStderrCapture) BytesSeen() int {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.bytesSeen
}

func resolveKBDBBinary(workspaceDir string) (string, error) {
	exeSuffix := ""
	if runtime.GOOS == "windows" {
		exeSuffix = ".exe"
	}
	candidates := []string{
		filepath.Join(workspaceDir, ".bin", "kbdb"+exeSuffix),
		filepath.Join(workspaceDir, ".kbdb", "bin", "kbdb"+exeSuffix),
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c, nil
		}
	}
	if p, err := exec.LookPath("kbdb" + exeSuffix); err == nil {
		return p, nil
	}
	if p, err := exec.LookPath("kbdb"); err == nil {
		return p, nil
	}
	return "", errors.New("KBDB_BINARY_UNAVAILABLE")
}

func runSingleKBDBSession(ctx context.Context, binPath string, args []string, workspaceDir string, pipelined bool, activeCounter *int32, peakCounter *int32) (time.Duration, error) {
	var lastErr error
	backoffs := []time.Duration{250 * time.Millisecond, 500 * time.Millisecond}
	for attempt := 0; attempt <= len(backoffs); attempt++ {
		dur, err := runSingleKBDBSessionAttempt(ctx, binPath, args, workspaceDir, pipelined, activeCounter, peakCounter)
		if err == nil {
			return dur, nil
		}
		var immediateEOF *kbdbImmediateInitializeEOFError
		if !errors.As(err, &immediateEOF) {
			return dur, err
		}
		lastErr = err
		if attempt == len(backoffs) {
			break
		}
		timer := time.NewTimer(backoffs[attempt])
		select {
		case <-timer.C:
		case <-ctx.Done():
			if !timer.Stop() {
				<-timer.C
			}
			return 0, ctx.Err()
		}
	}
	return 0, lastErr
}

func runSingleKBDBSessionAttempt(ctx context.Context, binPath string, args []string, workspaceDir string, pipelined bool, activeCounter *int32, peakCounter *int32) (time.Duration, error) {
	cmd := exec.CommandContext(ctx, binPath, args...)
	cmd.Dir = workspaceDir
	cmd.WaitDelay = 500 * time.Millisecond

	stderrR, stderrW, err := os.Pipe()
	if err != nil {
		return 0, fmt.Errorf("stderr pipe: %w", err)
	}
	cmd.Stderr = stderrW
	stderrEOF := make(chan struct{})
	stderrCapture := &boundedStderrCapture{}
	go func() {
		_, _ = io.Copy(stderrCapture, stderrR)
		_ = stderrR.Close()
		close(stderrEOF)
	}()
	stderrText := func(wait bool) string {
		if wait {
			select {
			case <-stderrEOF:
			case <-time.After(250 * time.Millisecond):
			}
		}
		return stderrCapture.String()
	}

	stdin, err := cmd.StdinPipe()
	if err != nil {
		_ = stderrW.Close()
		_ = stderrR.Close()
		return 0, fmt.Errorf("stdin pipe: %w", err)
	}
	stdoutR, stdoutW, err := os.Pipe()
	if err != nil {
		_ = stderrW.Close()
		_ = stderrR.Close()
		return 0, fmt.Errorf("stdout pipe: %w", err)
	}
	cmd.Stdout = stdoutW
	if err := cmd.Start(); err != nil {
		_ = stdoutW.Close()
		_ = stdoutR.Close()
		_ = stderrW.Close()
		_ = stderrR.Close()
		return 0, fmt.Errorf("start %s: %w", binPath, err)
	}
	_ = stdoutW.Close()
	_ = stderrW.Close()
	childPID := 0
	if cmd.Process != nil {
		childPID = cmd.Process.Pid
	}
	if activeCounter != nil {
		cur := atomic.AddInt32(activeCounter, 1)
		if peakCounter != nil {
			for {
				prev := atomic.LoadInt32(peakCounter)
				if cur <= prev || atomic.CompareAndSwapInt32(peakCounter, prev, cur) {
					break
				}
			}
		}
	}
	var trackedDescendantsMu sync.Mutex
	trackedDescendants := map[int]bool{}
	var waitDone atomic.Bool
	sampleDescendants := func() {
		if childPID <= 0 || waitDone.Load() {
			return
		}
		pids := safefs.FindDescendantPIDs(childPID)
		orphanPIDPath := os.Getenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_PID")
		if raw, err := os.ReadFile(orphanPIDPath); err == nil {
			if pid, err := strconv.Atoi(strings.TrimSpace(string(raw))); err == nil &&
				pid > 1 && pid != os.Getpid() && safefs.IsProcessAlive(pid) {
				pids = append(pids, pid)
			}
		}
		trackedDescendantsMu.Lock()
		for _, pid := range pids {
			if pid > 1 && pid != os.Getpid() {
				trackedDescendants[pid] = true
			}
		}
		trackedDescendantsMu.Unlock()
		if len(pids) > 0 {
			if seenPath := os.Getenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_SEEN"); seenPath != "" {
				_ = os.WriteFile(seenPath, []byte("seen"), 0o600)
			}
		}
	}

	// waitErr is published by closing waitDoneCh and must only be read after
	// observing that close.
	var waitErr error
	waitDoneCh := make(chan struct{})
	go func() {
		waitErr = cmd.Wait()
		waitDone.Store(true)
		close(waitDoneCh)
	}()
	descendantSamplingDone := make(chan struct{})
	go func() {
		defer close(descendantSamplingDone)
		ticker := time.NewTicker(5 * time.Millisecond)
		defer ticker.Stop()
		for {
			sampleDescendants()
			select {
			case <-waitDoneCh:
				return
			case <-ticker.C:
			}
		}
	}()
	var reapOnce sync.Once
	var reapErr error
	reapClean := false
	reap := func(killFirst bool, timeout time.Duration) error {
		reapOnce.Do(func() {
			sampleDescendants()
			if killFirst && cmd.Process != nil {
				select {
				case <-waitDoneCh:
				default:
					_ = cmd.Process.Kill()
				}
			}
			select {
			case <-waitDoneCh:
				reapErr = waitErr
			case <-time.After(timeout):
				if cmd.Process != nil {
					_ = cmd.Process.Kill()
				}
				<-waitDoneCh
				reapErr = waitErr
				if reapErr == nil {
					reapErr = errors.New("process did not exit within timeout")
				}
			}
			// Verify no orphaned descendant continues holding the session's stderr pipe open after exit.
			<-descendantSamplingDone
			orphanHeld := false
			select {
			case <-stderrEOF:
			case <-time.After(2 * time.Second):
				orphanHeld = true
				_ = stderrR.Close()
			}
			// Poll already-sampled descendants for up to 250ms after parent exit before classifying orphans.
			// Never re-sample childPID after cmd.Wait() closes its OS handle (avoids PID recycling).
			trackedDescendantsMu.Lock()
			snapshot := make(map[int]bool, len(trackedDescendants))
			for pid, seen := range trackedDescendants {
				snapshot[pid] = seen
			}
			trackedDescendantsMu.Unlock()
			liveOrphans := waitForMockProcessTreeExit(snapshot, 250*time.Millisecond)
			for _, pid := range liveOrphans {
				if pid <= 1 || pid == os.Getpid() {
					continue
				}
				if p, perr := os.FindProcess(pid); perr == nil && p != nil {
					_ = p.Kill()
				}
			}
			if len(liveOrphans) > 0 {
				orphanHeld = true
				_ = waitForMockProcessTreeExit(snapshot, 500*time.Millisecond)
			}
			reapClean = !orphanHeld && !errors.Is(reapErr, exec.ErrWaitDelay)
			if activeCounter != nil {
				if reapClean {
					atomic.AddInt32(activeCounter, -1)
				}
			}
			if (orphanHeld || errors.Is(reapErr, exec.ErrWaitDelay)) && reapErr == nil {
				reapErr = fmt.Errorf("orphaned descendant process remained alive after server exit (pids=%v)", liveOrphans)
			}
		})
		return reapErr
	}
	defer func() {
		_ = stdin.Close()
		_ = reap(true, kbdbSessionEOFTimeout())
	}()

	reader := bufio.NewReader(stdoutR)
	defer func() {
		_ = stdoutR.Close()
	}()
	readLine := func(timeout time.Duration) (string, int, error) {
		type res struct {
			line    string
			rawSize int
			err     error
		}
		ch := make(chan res, 1)
		go func() {
			s, rerr := reader.ReadString('\n')
			ch <- res{line: strings.TrimSpace(s), rawSize: len(s), err: rerr}
		}()
		select {
		case r := <-ch:
			return r.line, r.rawSize, r.err
		case <-time.After(timeout):
			return "", 0, errors.New("timeout waiting for MCP response line")
		case <-ctx.Done():
			return "", 0, ctx.Err()
		}
	}

	verifyRPCResponse := func(raw string, expectedID int, requireTools, requireStatus bool) error {
		var env struct {
			JSONRPC string          `json:"jsonrpc"`
			ID      int             `json:"id"`
			Result  json.RawMessage `json:"result"`
			Error   any             `json:"error"`
		}
		if err := json.Unmarshal([]byte(raw), &env); err != nil {
			return fmt.Errorf("invalid JSON-RPC envelope: %w", err)
		}
		if env.JSONRPC != "2.0" || env.ID != expectedID || env.Error != nil || len(env.Result) == 0 {
			return fmt.Errorf("unexpected JSON-RPC response (id=%d err=%v): %s", env.ID, env.Error, raw)
		}
		if requireTools {
			var res struct {
				Tools []map[string]any `json:"tools"`
			}
			if err := json.Unmarshal(env.Result, &res); err != nil || len(res.Tools) == 0 {
				return fmt.Errorf("missing tools list in response: %s", raw)
			}
		}
		if requireStatus {
			var res struct {
				IsError bool             `json:"isError"`
				Content []map[string]any `json:"content"`
			}
			if err := json.Unmarshal(env.Result, &res); err != nil || res.IsError || len(res.Content) == 0 {
				return fmt.Errorf("get_status returned tool error or empty content: %s", raw)
			}
		}
		return nil
	}

	initReq := `{"jsonrpc":"2.0","id":1,"method":"initialize","params":{"protocolVersion":"2024-11-05","capabilities":{},"clientInfo":{"name":"gsd-conformance","version":"1.0.0"}}}` + "\n"
	initNotif := `{"jsonrpc":"2.0","method":"notifications/initialized","params":{}}` + "\n"
	listReq := `{"jsonrpc":"2.0","id":2,"method":"tools/list","params":{}}` + "\n"
	statusReq := `{"jsonrpc":"2.0","id":3,"method":"tools/call","params":{"name":"get_status","arguments":{}}}` + "\n"

	if !pipelined {
		if _, err := io.WriteString(stdin, initReq); err != nil {
			return 0, fmt.Errorf("write initialize: %w", err)
		}
		line1, line1Bytes, err := readLine(kbdbSessionReadTimeout())
		if err != nil {
			if line1 == "" && errors.Is(err, io.EOF) {
				exitedBeforeReap := false
				select {
				case <-waitDoneCh:
					exitedBeforeReap = true
				case <-time.After(500 * time.Millisecond):
				}
				_ = stdin.Close()
				cleanupErr := reap(!exitedBeforeReap, kbdbSessionEOFTimeout())
				stderr := stderrText(true)
				exitErr := waitErr
				if exitedBeforeReap && line1Bytes == 0 && stderrCapture.BytesSeen() == 0 &&
					reapClean && (exitErr == nil || errors.As(exitErr, new(*exec.ExitError))) {
					return 0, &kbdbImmediateInitializeEOFError{
						exitErr: exitErr,
						stderr:  stderr,
					}
				}
				return 0, fmt.Errorf(
					"read initialize: %w exit=%v stderr=%q cleanup=%v",
					err, exitErr, stderr, cleanupErr,
				)
			}
			return 0, fmt.Errorf("read initialize: %w stderr=%q", err, stderrText(true))
		}
		if err := verifyRPCResponse(line1, 1, false, false); err != nil {
			return 0, fmt.Errorf("initialize verification: %w", err)
		}
		if _, err := io.WriteString(stdin, initNotif+listReq+statusReq); err != nil {
			return 0, fmt.Errorf("write post-init requests: %w", err)
		}
		line2, _, err := readLine(kbdbSessionReadTimeout())
		if err != nil {
			return 0, fmt.Errorf("read tools/list: %w stderr=%q", err, stderrText(true))
		}
		if err := verifyRPCResponse(line2, 2, true, false); err != nil {
			return 0, fmt.Errorf("tools/list verification: %w", err)
		}
		line3, _, err := readLine(kbdbSessionReadTimeout())
		if err != nil {
			return 0, fmt.Errorf("read get_status: %w stderr=%q", err, stderrText(true))
		}
		if err := verifyRPCResponse(line3, 3, false, true); err != nil {
			return 0, fmt.Errorf("get_status verification: %w", err)
		}
	} else {
		if _, err := io.WriteString(stdin, initReq+initNotif+listReq); err != nil {
			return 0, fmt.Errorf("write pipelined requests: %w", err)
		}
		line1, line1Bytes, err := readLine(kbdbSessionReadTimeout())
		if err != nil {
			if line1 == "" && errors.Is(err, io.EOF) {
				exitedBeforeReap := false
				select {
				case <-waitDoneCh:
					exitedBeforeReap = true
				case <-time.After(500 * time.Millisecond):
				}
				_ = stdin.Close()
				cleanupErr := reap(!exitedBeforeReap, kbdbSessionEOFTimeout())
				stderr := stderrText(true)
				exitErr := waitErr
				if exitedBeforeReap && line1Bytes == 0 && stderrCapture.BytesSeen() == 0 &&
					reapClean && (exitErr == nil || errors.As(exitErr, new(*exec.ExitError))) {
					return 0, &kbdbImmediateInitializeEOFError{
						exitErr: exitErr,
						stderr:  stderr,
					}
				}
				return 0, fmt.Errorf(
					"pipelined initialize read: %w exit=%v stderr=%q cleanup=%v",
					err, exitErr, stderr, cleanupErr,
				)
			}
			return 0, fmt.Errorf("pipelined initialize read: %w stderr=%q", err, stderrText(true))
		}
		if err := verifyRPCResponse(line1, 1, false, false); err != nil {
			return 0, fmt.Errorf("pipelined initialize verification: %w", err)
		}
		line2, _, err := readLine(kbdbSessionReadTimeout())
		if err != nil {
			return 0, fmt.Errorf("pipelined tools/list read: %w stderr=%q", err, stderrText(true))
		}
		if err := verifyRPCResponse(line2, 2, true, false); err != nil {
			return 0, fmt.Errorf("pipelined tools/list verification: %w", err)
		}
	}

	sampleDescendants()
	eofStart := time.Now()
	_ = stdin.Close()
	werr := reap(false, kbdbSessionEOFTimeout())
	eofDur := time.Since(eofStart)
	if werr != nil {
		return eofDur, fmt.Errorf("process exited non-zero or timed out after EOF: %w stderr=%q", werr, stderrText(false))
	}
	if eofDur > kbdbSessionEOFTimeout() {
		return eofDur, fmt.Errorf("EOF exit latency %v exceeded %v threshold", eofDur, kbdbSessionEOFTimeout())
	}
	return eofDur, nil
}

// RunKBDBDirectStdioConformance executes Tier A (3x sequential + 2x concurrent standard
// MCP 2024-11-05 sessions) and Tier B (early-message pipelining probe) against kbdbBinPath.
func RunKBDBDirectStdioConformance(ctx context.Context, kbdbBinPath string, serverArgs []string, workspaceDir string) (KBDBConformanceReport, error) {
	report := KBDBConformanceReport{BinaryPath: kbdbBinPath}
	if len(serverArgs) == 0 {
		serverArgs = []string{"serve", "--read-only"}
	}
	var active int32
	var lastEOF time.Duration
	for i := 0; i < 3; i++ {
		dur, err := runSingleKBDBSession(ctx, kbdbBinPath, serverArgs, workspaceDir, false, &active, nil)
		if err != nil {
			return report, fmt.Errorf("Tier A sequential cycle %d: %w", i+1, err)
		}
		lastEOF = dur
		report.TierASequentialCyclesPassed++
	}
	report.TierAInitialized = true
	report.TierAToolsListed = true
	report.TierAStatusCalled = true
	report.TierAEOFLatency = lastEOF

	// Tier A 2x concurrent client sessions.
	var wg sync.WaitGroup
	var peak int32
	concErrs := make(chan error, 2)
	for i := 0; i < 2; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := runSingleKBDBSession(ctx, kbdbBinPath, serverArgs, workspaceDir, false, &active, &peak); err != nil {
				concErrs <- err
			}
		}()
	}
	wg.Wait()
	close(concErrs)
	for err := range concErrs {
		return report, fmt.Errorf("Tier A concurrent session: %w", err)
	}
	report.TierAConcurrentSessionsPassed = 2
	report.TierAPeakConcurrentProcesses = peak
	report.TierAPostEOFActiveProcesses = atomic.LoadInt32(&active)
	if report.TierAPostEOFActiveProcesses != 0 {
		return report, fmt.Errorf("Tier A post-EOF active process count = %d, want 0", report.TierAPostEOFActiveProcesses)
	}

	// Tier B diagnostic: early-message pipelining before initialize response.
	if _, err := runSingleKBDBSession(ctx, kbdbBinPath, serverArgs, workspaceDir, true, nil, nil); err == nil {
		report.EarlyMessagePipeliningSupported = true
	}
	return report, nil
}

// waitForMockProcessTreeExit polls trackedDescendants until every PID exits or pollBudget elapses.
func waitForMockProcessTreeExit(trackedDescendants map[int]bool, pollBudget time.Duration) []int {
	if len(trackedDescendants) == 0 {
		return nil
	}
	deadline := time.Now().Add(pollBudget)
	for {
		var alive []int
		for pid := range trackedDescendants {
			if safefs.IsProcessAlive(pid) {
				alive = append(alive, pid)
			}
		}
		if len(alive) == 0 || time.Now().After(deadline) {
			return alive
		}
		time.Sleep(25 * time.Millisecond)
	}
}

func TestWaitForMockProcessTreeExitDrainsDescendants(t *testing.T) {
	if os.Getenv("GSD_TEST_DRAIN_CHILD") == "1" {
		time.Sleep(80 * time.Millisecond)
		os.Exit(0)
	}
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	cmd := exec.Command(exe, "-test.run=^TestWaitForMockProcessTreeExitDrainsDescendants$")
	cmd.Env = append(os.Environ(), "GSD_TEST_DRAIN_CHILD=1")
	if err := cmd.Start(); err != nil {
		t.Fatal(err)
	}
	pid := cmd.Process.Pid
	done := make(chan struct{})
	var waitErr error
	go func() {
		waitErr = cmd.Wait()
		close(done)
	}()
	t.Cleanup(func() {
		select {
		case <-done:
			return
		default:
		}
		for _, dpid := range safefs.FindDescendantPIDs(pid) {
			if dpid <= 1 || dpid == os.Getpid() {
				continue
			}
			if descendant, err := os.FindProcess(dpid); err == nil {
				_ = descendant.Kill()
			}
		}
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		select {
		case <-done:
		case <-time.After(2 * time.Second):
		}
	})

	if !safefs.IsProcessAlive(pid) {
		t.Fatalf("expected child pid %d to be alive initially", pid)
	}
	_ = safefs.FindDescendantPIDs(os.Getpid())
	// Wait until the short-lived child exits within the bounded drain budget.
	if alive := waitForMockProcessTreeExit(map[int]bool{pid: true}, 5*time.Second); len(alive) != 0 {
		t.Fatalf("expected waitForMockProcessTreeExit to drain short-lived child, still alive: %v", alive)
	}
	<-done
	if waitErr != nil {
		t.Fatalf("short-lived child wait failed: %v", waitErr)
	}

	// Verify runSingleKBDBSession drains normal mock sessions cleanly with 0 active processes.
	t.Setenv("GSD_TEST_MOCK_KBDB_STDIO", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	var active int32
	if _, err := runSingleKBDBSession(ctx, exe, []string{"-test.run=^TestMCPStdioConformanceRunnerWithMockServer$"}, t.TempDir(), false, &active, nil); err != nil {
		t.Fatalf("runSingleKBDBSession failed: %v", err)
	}
	if active != 0 {
		t.Fatalf("post-EOF active process count = %d, want 0", active)
	}
}

func TestMCPStdioConformanceRunnerWithMockServer(t *testing.T) {
	if os.Getenv("GSD_TEST_MOCK_KBDB_ORPHAN_CHILD") == "1" {
		time.Sleep(2 * time.Second)
		os.Exit(0)
	}
	if os.Getenv("GSD_TEST_MOCK_KBDB_STDIO") == "1" {
		if os.Getenv("GSD_TEST_SPAWN_ORPHAN") == "1" {
			selfExe, err := os.Executable()
			if err == nil {
				orphan := exec.Command(selfExe, "-test.run=^TestMCPStdioConformanceRunnerWithMockServer$")
				orphan.Env = append(os.Environ(), "GSD_TEST_MOCK_KBDB_ORPHAN_CHILD=1")
				// Redirect/close all stdio handles so the descendant does not retain stderr;
				// OS process-tree tracking must still detect the leaked descendant.
				orphan.Stdin = nil
				orphan.Stdout = nil
				orphan.Stderr = nil
				_ = orphan.Start()
			}
		}
		sc := bufio.NewScanner(os.Stdin)
		for sc.Scan() {
			line := strings.TrimSpace(sc.Text())
			if line == "" {
				continue
			}
			var req struct {
				ID     json.RawMessage `json:"id"`
				Method string          `json:"method"`
			}
			if err := json.Unmarshal([]byte(line), &req); err != nil {
				continue
			}
			switch req.Method {
			case "initialize":
				fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"kbdb","version":"0.3.1"}}}`+"\n", string(req.ID))
			case "tools/list":
				fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"get_status"}]}}`+"\n", string(req.ID))
			case "tools/call":
				fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"ok"}]}}`+"\n", string(req.ID))
			}
		}
		os.Exit(0)
	}

	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_MOCK_KBDB_STDIO", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	rep, err := RunKBDBDirectStdioConformance(ctx, exe, []string{"-test.run=^TestMCPStdioConformanceRunnerWithMockServer$"}, t.TempDir())
	if err != nil {
		t.Fatalf("mock conformance runner failed: %v", err)
	}
	if !rep.TierAInitialized || !rep.TierAToolsListed || !rep.TierAStatusCalled || rep.TierASequentialCyclesPassed != 3 || rep.TierAConcurrentSessionsPassed != 2 || rep.TierAPostEOFActiveProcesses != 0 {
		t.Fatalf("unexpected mock conformance report: %+v", rep)
	}
	if !rep.EarlyMessagePipeliningSupported {
		t.Fatalf("expected mock server to support early-message pipelining: %+v", rep)
	}

	// Verify that a mock server leaving an orphaned descendant behind fails the conformance gate.
	t.Setenv("GSD_TEST_SPAWN_ORPHAN", "1")
	if _, err := RunKBDBDirectStdioConformance(ctx, exe, []string{"-test.run=^TestMCPStdioConformanceRunnerWithMockServer$"}, t.TempDir()); err == nil {
		t.Fatal("expected conformance runner to fail when mock server leaves an orphaned descendant behind")
	}
}

func TestKBDBStderrEOFMockServer(t *testing.T) {
	if os.Getenv("GSD_TEST_KBDB_STDERR_EOF") != "1" {
		t.Skip("mock subprocess helper")
	}
	if _, err := bufio.NewReader(os.Stdin).ReadString('\n'); err != nil {
		os.Exit(2)
	}
	_, _ = fmt.Fprintln(os.Stderr, "mock kbdb startup failure: diagnostic detail")
	os.Exit(0)
}

func TestKBDBReportsStderrOnInitializeEOF(t *testing.T) {
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_STDERR_EOF", "1")
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBStderrEOFMockServer$"},
		t.TempDir(),
		false,
		nil,
		nil,
	)
	if err == nil {
		t.Fatal("expected initialize EOF error")
	}
	if !strings.Contains(err.Error(), `stderr="mock kbdb startup failure: diagnostic detail"`) {
		t.Fatalf("initialize error did not include child stderr: %v", err)
	}
}

func TestKBDBInitializeEOFRetryMockServer(t *testing.T) {
	if os.Getenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_CHILD") == "1" {
		time.Sleep(5 * time.Second)
		os.Exit(0)
	}
	mode := os.Getenv("GSD_TEST_KBDB_INIT_EOF_MODE")
	if mode == "" {
		t.Skip("mock subprocess helper")
	}
	counterPath := os.Getenv("GSD_TEST_KBDB_INIT_EOF_COUNTER")
	if counterPath == "" {
		os.Exit(90)
	}
	mode = strings.TrimSpace(mode)
	switch mode {
	case "transient", "persistent", "stderr", "active", "orphan":
	default:
		os.Exit(92)
	}
	reader := bufio.NewReader(os.Stdin)
	initLine, err := reader.ReadString('\n')
	if err != nil {
		os.Exit(93)
	}
	attempt := 1
	if raw, err := os.ReadFile(counterPath); err == nil {
		previous, parseErr := strconv.Atoi(strings.TrimSpace(string(raw)))
		if parseErr == nil {
			attempt = previous + 1
		}
	}
	if err := os.WriteFile(counterPath, []byte(strconv.Itoa(attempt)), 0o600); err != nil {
		os.Exit(91)
	}
	switch mode {
	case "transient":
		if attempt == 1 {
			os.Exit(0)
		}
	case "persistent":
		os.Exit(0)
	case "stderr":
		_, _ = fmt.Fprintln(os.Stderr, "mock initialize stderr")
		os.Exit(0)
	case "active":
		_ = os.Stdout.Close()
		_, _ = io.ReadAll(os.Stdin)
		os.Exit(0)
	case "orphan":
		exe, err := os.Executable()
		if err != nil {
			os.Exit(95)
		}
		child := exec.Command(exe, "-test.run=^TestKBDBInitializeEOFRetryMockServer$")
		child.Env = append(
			os.Environ(),
			"GSD_TEST_KBDB_INIT_EOF_ORPHAN_CHILD=1",
		)
		child.Stdin = nil
		child.Stdout = nil
		child.Stderr = nil
		if err := child.Start(); err != nil {
			os.Exit(96)
		}
		if pidPath := os.Getenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_PID"); pidPath != "" {
			if err := os.WriteFile(pidPath, []byte(strconv.Itoa(child.Process.Pid)), 0o600); err != nil {
				_ = child.Process.Kill()
				os.Exit(97)
			}
		}
		seenPath := os.Getenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_SEEN")
		deadline := time.Now().Add(2 * time.Second)
		for seenPath != "" {
			if _, err := os.Stat(seenPath); err == nil {
				break
			}
			if time.Now().After(deadline) {
				_ = child.Process.Kill()
				os.Exit(98)
			}
			time.Sleep(5 * time.Millisecond)
		}
		os.Exit(0)
	}

	var initReq struct {
		ID json.RawMessage `json:"id"`
	}
	if err := json.Unmarshal([]byte(initLine), &initReq); err != nil {
		os.Exit(94)
	}
	fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"protocolVersion":"2024-11-05","capabilities":{"tools":{}},"serverInfo":{"name":"kbdb","version":"mock"}}}`+"\n", string(initReq.ID))

	sc := bufio.NewScanner(reader)
	for sc.Scan() {
		var req struct {
			ID     json.RawMessage `json:"id"`
			Method string          `json:"method"`
		}
		if err := json.Unmarshal(sc.Bytes(), &req); err != nil {
			continue
		}
		switch req.Method {
		case "tools/list":
			fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"tools":[{"name":"get_status"}]}}`+"\n", string(req.ID))
		case "tools/call":
			fmt.Printf(`{"jsonrpc":"2.0","id":%s,"result":{"content":[{"type":"text","text":"ok"}]}}`+"\n", string(req.ID))
		}
	}
	os.Exit(0)
}

func TestKBDBRetriesTransientZeroByteInitializeEOF(t *testing.T) {
	counterPath := filepath.Join(t.TempDir(), "attempts")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_MODE", "transient")
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_COUNTER", counterPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBInitializeEOFRetryMockServer$"},
		t.TempDir(),
		false,
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("transient initialize EOF did not recover: %v", err)
	}
	assertKBDBInitializeEOFAttempts(t, counterPath, 2)
}

func TestKBDBRetriesTransientPipelinedZeroByteInitializeEOF(t *testing.T) {
	counterPath := filepath.Join(t.TempDir(), "attempts")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_MODE", "transient")
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_COUNTER", counterPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBInitializeEOFRetryMockServer$"},
		t.TempDir(),
		true,
		nil,
		nil,
	)
	if err != nil {
		t.Fatalf("transient pipelined initialize EOF did not recover: %v", err)
	}
	assertKBDBInitializeEOFAttempts(t, counterPath, 2)
}

func TestKBDBExhaustsZeroByteInitializeEOFRetries(t *testing.T) {
	counterPath := filepath.Join(t.TempDir(), "attempts")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_MODE", "persistent")
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_COUNTER", counterPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBInitializeEOFRetryMockServer$"},
		t.TempDir(),
		false,
		nil,
		nil,
	)
	if err == nil {
		t.Fatal("expected persistent initialize EOF to fail")
	}
	if !errors.Is(err, io.EOF) {
		t.Fatalf("initialize retry exhaustion did not preserve EOF: %v", err)
	}
	for _, diagnostic := range []string{"exit=", "stderr="} {
		if !strings.Contains(err.Error(), diagnostic) {
			t.Fatalf("initialize error missing %q diagnostic: %v", diagnostic, err)
		}
	}
	assertKBDBInitializeEOFAttempts(t, counterPath, 3)
}

func TestKBDBDoesNotRetryInitializeEOFWithStderr(t *testing.T) {
	counterPath := filepath.Join(t.TempDir(), "attempts")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_MODE", "stderr")
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_COUNTER", counterPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBInitializeEOFRetryMockServer$"},
		t.TempDir(),
		false,
		nil,
		nil,
	)
	if err == nil {
		t.Fatal("expected initialize EOF with stderr to fail")
	}
	if !strings.Contains(err.Error(), `stderr="mock initialize stderr"`) {
		t.Fatalf("initialize error did not include child stderr: %v", err)
	}
	assertKBDBInitializeEOFAttempts(t, counterPath, 1)
}

func TestKBDBDoesNotRetryInitializeEOFForActiveProcess(t *testing.T) {
	counterPath := filepath.Join(t.TempDir(), "attempts")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_MODE", "active")
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_COUNTER", counterPath)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	var active int32

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBInitializeEOFRetryMockServer$"},
		t.TempDir(),
		false,
		&active,
		nil,
	)
	if err == nil {
		t.Fatal("expected active-process initialize EOF to fail")
	}
	if !strings.Contains(err.Error(), "cleanup=") {
		t.Fatalf("active-process initialize error missing cleanup diagnostic: %v", err)
	}
	assertKBDBInitializeEOFAttempts(t, counterPath, 1)
	if active != 0 {
		t.Fatalf("post-EOF active process count = %d, want 0", active)
	}
}

func TestKBDBDoesNotRetryInitializeEOFWithLiveDescendant(t *testing.T) {
	tempDir := t.TempDir()
	counterPath := filepath.Join(tempDir, "attempts")
	pidPath := filepath.Join(tempDir, "orphan.pid")
	seenPath := filepath.Join(tempDir, "orphan.seen")
	exe, err := os.Executable()
	if err != nil {
		t.Fatal(err)
	}
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_MODE", "orphan")
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_COUNTER", counterPath)
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_PID", pidPath)
	t.Setenv("GSD_TEST_KBDB_INIT_EOF_ORPHAN_SEEN", seenPath)
	t.Cleanup(func() {
		raw, err := os.ReadFile(pidPath)
		if err != nil {
			return
		}
		pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
		if err != nil {
			return
		}
		if process, err := os.FindProcess(pid); err == nil {
			_ = process.Kill()
		}
	})
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	_, err = runSingleKBDBSession(
		ctx,
		exe,
		[]string{"-test.run=^TestKBDBInitializeEOFRetryMockServer$"},
		tempDir,
		false,
		nil,
		nil,
	)
	if err == nil {
		t.Fatal("expected initialize EOF with live descendant to fail")
	}
	assertKBDBInitializeEOFAttempts(t, counterPath, 1)
	raw, err := os.ReadFile(pidPath)
	if err != nil {
		t.Fatal(err)
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if alive := waitForMockProcessTreeExit(map[int]bool{pid: true}, time.Second); len(alive) != 0 {
		t.Fatalf("initialize EOF retry left descendant alive: %v", alive)
	}
}

func assertKBDBInitializeEOFAttempts(t *testing.T, counterPath string, want int) {
	t.Helper()
	raw, err := os.ReadFile(counterPath)
	if err != nil {
		t.Fatal(err)
	}
	got, err := strconv.Atoi(strings.TrimSpace(string(raw)))
	if err != nil {
		t.Fatal(err)
	}
	if got != want {
		t.Fatalf("initialize attempts = %d, want %d", got, want)
	}
}

func TestKBDBConformanceTimeoutsAllowMultiDatabaseLoad(t *testing.T) {
	if got := kbdbSessionReadTimeout(); got < 90*time.Second {
		t.Fatalf("231.008-T:TestKBDBConformanceTimeoutsAllowMultiDatabaseLoad: kbdbSessionReadTimeout() = %v, want >= 90s", got)
	}
	if got := kbdbSessionEOFTimeout(); got < 10*time.Second {
		t.Fatalf("231.008-T:TestKBDBConformanceTimeoutsAllowMultiDatabaseLoad: kbdbSessionEOFTimeout() = %v, want >= 10s", got)
	}
	if got := kbdbConformanceSuiteTimeout(); got < 300*time.Second {
		t.Fatalf("231.008-T:TestKBDBConformanceTimeoutsAllowMultiDatabaseLoad: kbdbConformanceSuiteTimeout() = %v, want >= 300s", got)
	}
}

func TestKBDBDirectMCPStdioConformance(t *testing.T) {
	wsRoot, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	spikeDoc := filepath.Join(wsRoot, "docs", "decisions", "2026-11-01-kbdb-direct-mcp-conformance-rca-spike.md")
	rawSpike, err := os.ReadFile(spikeDoc)
	if err != nil {
		t.Fatalf("missing Stage spike artifact %s: %v", spikeDoc, err)
	}
	if !strings.Contains(string(rawSpike), "verdict: DIRECT_NATIVE_READY") {
		t.Fatalf("spike artifact %s does not record verdict: DIRECT_NATIVE_READY", spikeDoc)
	}

	// Keep the Stage artifact check unconditional while requiring explicit opt-in
	// for the workspace binary probe that depends on a live kbdb runtime.
	if os.Getenv("GSD_REQUIRE_REAL_KBDB") != "1" {
		t.Skip("live workspace kbdb.exe conformance probe requires GSD_REQUIRE_REAL_KBDB=1 (covered by TestMCPStdioConformanceRunnerWithMockServer in default go test ./...)")
	}

	kbdbBin, err := resolveKBDBBinary(wsRoot)
	if err != nil {
		t.Fatalf("KBDB_BINARY_UNAVAILABLE: real kbdb binary required when GSD_REQUIRE_REAL_KBDB=1: %v", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), kbdbConformanceSuiteTimeout())
	defer cancel()
	rep, err := RunKBDBDirectStdioConformance(ctx, kbdbBin, []string{"serve", "--read-only"}, wsRoot)
	if err != nil {
		t.Fatalf("real kbdb direct stdio conformance failed: %v", err)
	}
	if rep.TierASequentialCyclesPassed != 3 || rep.TierAConcurrentSessionsPassed != 2 || rep.TierAPostEOFActiveProcesses != 0 {
		t.Fatalf("unexpected real kbdb conformance report: %+v", rep)
	}
}
