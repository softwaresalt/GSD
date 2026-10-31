//go:build !windows

package shipmentclose

import (
	"errors"
	"os"
	"syscall"
	"testing"
)

func TestClassifyProbeErrorOnlyESRCHProvesAbsence(t *testing.T) {
	cases := []struct {
		name string
		err  error
		want bool
	}{
		{"success", nil, true},
		{"EPERM", syscall.EPERM, true},
		{"wrapped EPERM", &os.SyscallError{Syscall: "kill", Err: syscall.EPERM}, true},
		{"EACCES is unknown", syscall.EACCES, true},
		{"ENOSYS from a seccomp filter is unknown", syscall.ENOSYS, true},
		{"unrecognized error is unknown", errors.New("boom"), true},
		{"ESRCH", syscall.ESRCH, false},
		{"os.ErrProcessDone", os.ErrProcessDone, false},
		{"wrapped os.ErrProcessDone", &os.SyscallError{Syscall: "kill", Err: os.ErrProcessDone}, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := classifyProbeError(tc.err); got != tc.want {
				t.Errorf("classifyProbeError(%v) = %v, want %v", tc.err, got, tc.want)
			}
		})
	}
}

func TestParseProcStatState(t *testing.T) {
	cases := []struct {
		name    string
		content string
		want    byte
		wantOK  bool
	}{
		{"sleeping", "1234 (sleep) S 1 1234 1234 0 -1 4194304", 'S', true},
		{"zombie", "1234 (worker) Z 1 1234 1234 0 -1 4194560", 'Z', true},
		{"dead", "1234 (worker) X 1 1234 1234 0 -1 4194560", 'X', true},
		{"comm with parentheses and spaces", "1234 (a) Z (b) R 1 1234 1234 0 -1", 'R', true},
		{"comm containing a closing parenthesis", "1234 (evil) Z) S 1 1234 1234 0 -1", 'S', true},
		{"trailing newline", "1234 (worker) Z 1 1234\n", 'Z', true},
		{"no state field", "1234 (worker) ", 0, false},
		{"no comm terminator", "1234 worker Z 1", 0, false},
		{"empty", "", 0, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			got, ok := parseProcStatState(tc.content)
			if got != tc.want || ok != tc.wantOK {
				t.Errorf("parseProcStatState(%q) = (%q, %v), want (%q, %v)", tc.content, got, ok, tc.want, tc.wantOK)
			}
		})
	}
}
