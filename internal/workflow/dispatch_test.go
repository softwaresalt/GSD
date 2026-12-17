package workflow

import (
	"fmt"
	"io"
	"path/filepath"

	"github.com/softwaresalt/GSD/internal/gates"
)

func Run(args []string, stdout, stderr io.Writer) int {
	switch args[0] {
	case "workflow":
		switch args[1] {
		case "task-finish":
			return RunTaskFinish(args[2:], stdout, stderr)
		case "rubber-duck-receipt":
			return RunRubberDuckReceipt(args[2:], stdout, stderr)
		case "pre-pr":
			return RunPrePR(args[2:], stdout, stderr)
		}
	case "shipment":
		if args[1] == "close-bundle" {
			return RunCloseBundle(args[2:], stdout, stderr)
		}
	case "compact-context":
		return RunCompactContextCheck(args[1:], stdout, stderr)
	case "gate":
		if args[1] != "leaf-diff" || args[2] != "--workspace" {
			break
		}
		workspace, snapshotPath := args[3], filepath.ToSlash(args[5])
		switch args[4] {
		case "--capture":
			snapshot, err := gates.CaptureLeafDispatchSnapshot(workspace)
			if err == nil {
				snapshot.CapturePath = snapshotPath
				err = writeWorkflowJSON(workspace, snapshotPath, snapshot)
			}
			if err == nil {
				return 0
			}
			writeln(stderr, err)
			return 2
		case "--verify":
			snapshot, err := gates.LoadLeafDispatchSnapshot(workspace, snapshotPath)
			if err == nil {
				delta, err := gates.ComputeLeafDelta(workspace, snapshot)
				if err == nil {
					check := gates.VerifyLeafSurfaceBounds(delta, SplitCSV(args[7]), false)
					if check.Status == "passed" {
						return 0
					}
					writeln(stderr, check.Message)
					return 1
				}
				writeln(stderr, err)
				return 2
			}
			writeln(stderr, err)
			return 2
		}
	}
	panic(fmt.Sprintf("unhandled test invocation: %q", args))
}
