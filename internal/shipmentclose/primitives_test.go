package shipmentclose

import (
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

const helperSleepEnv = "GSD_SHIPMENTCLOSE_HELPER_SLEEP"

// TestIsProcessAliveHelperProcess is the child body for TestIsProcessAliveLiveChildAndDeadProcess; it is a no-op otherwise.
func TestIsProcessAliveHelperProcess(t *testing.T) {
	if os.Getenv(helperSleepEnv) != "1" {
		return
	}
	time.Sleep(60 * time.Second)
}

// TestIsProcessAliveLiveChildAndDeadProcess guards the platform liveness probe against a real child process.
func TestIsProcessAliveLiveChildAndDeadProcess(t *testing.T) {
	cmd := exec.Command(os.Args[0], "-test.run=^TestIsProcessAliveHelperProcess$")
	cmd.Env = append(os.Environ(), helperSleepEnv+"=1")
	if err := cmd.Start(); err != nil {
		t.Fatalf("start child: %v", err)
	}
	pid := cmd.Process.Pid
	killed := false
	defer func() {
		if !killed {
			_ = cmd.Process.Kill()
			_ = cmd.Wait()
		}
	}()

	if !IsProcessAlive(pid) {
		t.Fatalf("IsProcessAlive(%d) = false for a running child", pid)
	}
	if err := cmd.Process.Kill(); err != nil {
		t.Fatalf("kill child: %v", err)
	}
	_ = cmd.Wait()
	killed = true
	if IsProcessAlive(pid) {
		t.Fatalf("IsProcessAlive(%d) = true after the child was killed and reaped", pid)
	}
}

func TestEvaluateQuiescenceCrossHostOwnerNotDead(t *testing.T) {
	liveness := LivenessReport{PID: 4242, Host: "remote-host", Alive: false, ProvablyDead: false, Reason: "recorded host differs"}
	got := EvaluateQuiescence(t.TempDir(), "S-1", nil, liveness, 0)
	if got.ProcessDead || got.Quiescent {
		t.Fatalf("unverified cross-host owner must not be dead or quiescent: ProcessDead=%v Quiescent=%v reasons=%s",
			got.ProcessDead, got.Quiescent, strings.Join(got.Reasons, " | "))
	}
}

func TestEvaluateRecoveryAvailabilityParity(t *testing.T) {
	yes, no := true, false
	lock := &PairLock{OwnerPID: 4242, Host: "h"}
	cases := []struct {
		name         string
		phase        string
		lockObserved bool
		lock         *PairLock
		owner        LivenessReport
		wrapperAlive *bool
		wantAvail    bool
		wantReason   string
	}{
		{"post_close phase", "post_close", false, nil, LivenessReport{}, nil, false, "phase_not_invoking"},
		{"empty phase", "", false, nil, LivenessReport{}, nil, false, "phase_not_invoking"},
		{"wrapper alive wins over torn lock", "invoking", true, nil, LivenessReport{}, &yes, false, "wrapper_alive"},
		{"torn lock", "invoking", true, nil, LivenessReport{}, nil, true, "lock_torn_or_unreadable"},
		{"lock owner alive", "invoking", true, lock, LivenessReport{PID: 4242, Alive: true}, nil, false, "lock_owner_alive"},
		{"lock owner dead", "invoking", true, lock, LivenessReport{PID: 4242, ProvablyDead: true}, nil, true, "orphaned_invoking"},
		{"no lock wrapper unknown", "invoking", false, nil, LivenessReport{}, nil, true, "orphaned_invoking"},
		{"no lock wrapper dead", "invoking", false, nil, LivenessReport{}, &no, true, "orphaned_invoking"},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			avail, reason := EvaluateRecoveryAvailability(tc.phase, tc.lockObserved, tc.lock, tc.owner, tc.wrapperAlive)
			if avail != tc.wantAvail || reason != tc.wantReason {
				t.Errorf("got (%v, %q), want (%v, %q)", avail, reason, tc.wantAvail, tc.wantReason)
			}
		})
	}
}

func TestDeriveCloseExitCodeParity(t *testing.T) {
	zero, one := 0, 1
	cases := []struct {
		name        string
		timedOut    bool
		childExit   *int
		verdict     string
		postWrite   bool
		neverStart  bool
		wantExit    int
		wantOutcome string
	}{
		{"never started", false, nil, "", false, true, ExitInput, OutcomeNeverStarted},
		{"never started beats post-write failure", false, nil, "pass", true, true, ExitInput, OutcomeNeverStarted},
		{"post-write failed", false, &zero, "pass", true, false, ExitPostWriteFailed, OutcomePostWriteFailed},
		{"post-write failed beats timeout", true, &one, "fail", true, false, ExitPostWriteFailed, OutcomePostWriteFailed},
		{"timed out", true, nil, "pass", false, false, ExitInvocationIndeterminate, OutcomeInvocationFailed},
		{"child non-zero", false, &one, "pass", false, false, ExitInvocationIndeterminate, OutcomeInvocationFailed},
		{"child zero postcondition pass", false, &zero, "pass", false, false, ExitOK, OutcomeCompleted},
		{"child unknown postcondition pass", false, nil, "pass", false, false, ExitOK, OutcomeCompleted},
		{"postcondition fail", false, &zero, "fail", false, false, ExitPostconditionFailed, OutcomePostconditionFailed},
		{"postcondition empty", false, &zero, "", false, false, ExitPostconditionFailed, OutcomePostconditionFailed},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			exit, outcome := DeriveCloseExitCode("post_close", tc.timedOut, tc.childExit, tc.verdict, tc.postWrite, tc.neverStart)
			if exit != tc.wantExit || outcome != tc.wantOutcome {
				t.Errorf("got (%d, %q), want (%d, %q)", exit, outcome, tc.wantExit, tc.wantOutcome)
			}
		})
	}
}
