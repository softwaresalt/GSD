package cli

import (
	"fmt"
	"io"
	"os"
	"path/filepath"

	"github.com/softwaresalt/GSD/internal/workflow"
)

type lifecycleCheck struct {
	Name    string `json:"name"`
	Status  string `json:"status"`
	Message string `json:"message,omitempty"`
	Detail  any    `json:"detail,omitempty"`
}

type lifecycleReport struct {
	Command  string           `json:"command"`
	Status   string           `json:"status"`
	Shipment string           `json:"shipment_id,omitempty"`
	Checks   []lifecycleCheck `json:"checks"`
}

func (r *lifecycleReport) check(name string, detail any, err error) bool {
	if err != nil {
		r.Checks = append(r.Checks, lifecycleCheck{Name: name, Status: "fail", Message: err.Error(), Detail: detail})
		r.Status = "FAIL"
		return false
	}
	r.Checks = append(r.Checks, lifecycleCheck{Name: name, Status: "pass", Detail: detail})
	return true
}

func (r *lifecycleReport) skip(name, reason string) {
	r.Checks = append(r.Checks, lifecycleCheck{Name: name, Status: "skipped", Message: reason})
}

func (r lifecycleReport) emit(format OutputFormat, stdout, stderr io.Writer) int {
	if r.Status == "" {
		r.Status = "PASS"
	}
	if format == FormatText {
		writef(stdout, "%s: %s\n", r.Command, r.Status)
		for _, check := range r.Checks {
			writef(stdout, "  %s: %s", check.Name, check.Status)
			if check.Message != "" {
				writef(stdout, " (%s)", check.Message)
			}
			writeln(stdout)
		}
	} else if rc := workflow.EmitValue(r, outputFormatName(format), stdout, stderr); rc != 0 {
		return rc
	}
	if r.Status == "FAIL" {
		return 1
	}
	return 0
}

func lifecycleWorkspace(flags commandFlags) (string, error) {
	path, err := filepath.Abs(flags.workspace())
	if err != nil {
		return "", err
	}
	path, err = filepath.EvalSymlinks(path)
	if err != nil {
		return "", err
	}
	info, err := os.Stat(path)
	if err != nil {
		return "", err
	}
	if !info.IsDir() {
		return "", fmt.Errorf("workspace is not a directory: %s", path)
	}
	return path, nil
}
