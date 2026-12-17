package cli

import (
	"encoding/json"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/docsonlycheck"
	"github.com/softwaresalt/GSD/internal/harnesssurfaces"
)

func runHarness(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || args[0] == "help" || args[0] == "--help" || args[0] == "-h" {
		writeln(stdout, "Usage: gsd harness {resolve,verdict,docs-only-check} ...")
		return 0
	}
	sub := args[0]
	rest := args[1:]
	switch sub {
	case "resolve":
		return runHarnessResolve(rest, stdout, stderr)
	case "verdict":
		return runHarnessVerdict(rest, stdout, stderr)
	case "docs-only-check":
		return runHarnessDocsOnlyCheck(rest, stdout, stderr)
	default:
		writef(stderr, "usage: gsd harness {resolve,verdict,docs-only-check}\ngsd harness: error: invalid choice: %q\n", sub)
		return 2
	}
}

func runHarnessResolve(args []string, stdout, stderr io.Writer) int {
	var workspace, shipment string
	hasJSON := false
	hasWorkspace := false
	hasShipment := false
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, "Usage: gsd harness resolve --workspace PATH --shipment ID --json")
			return 0
		}
		if strings.HasPrefix(arg, "--workspace=") {
			workspace = strings.TrimPrefix(arg, "--workspace=")
			hasWorkspace = true
		} else if arg == "--workspace" {
			i++
			if i >= len(args) {
				writeln(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json")
				return 2
			}
			workspace = args[i]
			hasWorkspace = true
		} else if strings.HasPrefix(arg, "--shipment=") {
			shipment = strings.TrimPrefix(arg, "--shipment=")
			hasShipment = true
		} else if arg == "--shipment" {
			i++
			if i >= len(args) {
				writeln(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json")
				return 2
			}
			shipment = args[i]
			hasShipment = true
		} else if arg == "--json" {
			hasJSON = true
		} else {
			writef(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json\nerror: unrecognized arguments: %s\n", arg)
			return 2
		}
	}
	if !hasWorkspace || workspace == "" || !hasShipment || !hasJSON {
		writeln(stderr, "usage: gsd harness resolve --workspace PATH --shipment ID --json")
		return 2
	}
	res, err := harnesssurfaces.ResolveShipment(workspace, shipment, nil)
	if err != nil {
		return 2
	}
	b, _ := json.Marshal(res.ToDocument())
	_, _ = stdout.Write(append(b, '\n'))
	return res.ExitCode
}

const harnessVerdictUsage = "usage: gsd harness verdict --shipment ID --status INT --stdout-file PATH --stderr-file PATH"

// runHarnessVerdict prints one line: "accepted <state> <reason_code> <exit_code>"
// (exit 0) or "resolver-not-observed <sub-code>" (exit 1; usage errors exit 2).
func runHarnessVerdict(args []string, stdout, stderr io.Writer) int {
	vals := map[string]string{}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, "Usage: gsd harness verdict --shipment ID --status INT --stdout-file PATH --stderr-file PATH")
			return 0
		}
		name, val, hasEq := strings.Cut(arg, "=")
		switch name {
		case "--shipment", "--status", "--stdout-file", "--stderr-file":
			if !hasEq {
				i++
				if i >= len(args) {
					writeln(stderr, harnessVerdictUsage)
					return 2
				}
				val = args[i]
			}
			if _, dup := vals[name]; dup {
				writef(stderr, "%s\nerror: duplicate argument: %s\n", harnessVerdictUsage, name)
				return 2
			}
			vals[name] = val
		default:
			writef(stderr, "%s\nerror: unrecognized arguments: %s\n", harnessVerdictUsage, arg)
			return 2
		}
	}
	status, err := strconv.Atoi(vals["--status"])
	if len(vals) != 4 || vals["--shipment"] == "" || err != nil {
		writeln(stderr, harnessVerdictUsage)
		return 2
	}
	outBytes, outErr := readBoundedPath(vals["--stdout-file"])
	errBytes, errErr := readBoundedPath(vals["--stderr-file"])
	var v harnesssurfaces.Verdict
	if outErr != nil || errErr != nil {
		v = harnesssurfaces.Verdict{NotObserved: &harnesssurfaces.NotObserved{SubCode: "capture-unreadable"}}
	} else {
		v = harnesssurfaces.AcceptResolution(vals["--shipment"], status, outBytes, errBytes)
	}
	writeln(stdout, harnesssurfaces.FormatVerdictLine(v))
	if v.Accepted != nil {
		return 0
	}
	return 1
}

func readBoundedPath(path string) ([]byte, error) {
	// Check the target type before opening: opening a FIFO blocks until a writer connects.
	pre, err := os.Stat(path)
	if err != nil {
		return nil, err
	}
	if !pre.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	f, err := os.Open(path)
	if err != nil {
		return nil, err
	}
	defer func() { _ = f.Close() }()
	info, err := f.Stat()
	if err != nil {
		return nil, err
	}
	if !info.Mode().IsRegular() {
		return nil, fmt.Errorf("%s is not a regular file", path)
	}
	return harnesssurfaces.ReadBoundedFile(f)
}

func runHarnessDocsOnlyCheck(args []string, stdout, stderr io.Writer) int {
	var phase, docsRoot, backlogRoot, taskID, featureID, shipmentID, baselineFile string
	var owned []string
	emitJSON := false

	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--help" || arg == "-h" {
			writeln(stdout, "Usage: gsd harness docs-only-check --phase {baseline,completion} --owned PATH --docs-root PATH --backlog-root PATH ...")
			return 0
		}
		switch arg {
		case "--phase":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --phase")
				return 2
			}
			phase = args[i]
		case "--owned":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --owned")
				return 2
			}
			owned = append(owned, args[i])
		case "--docs-root":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --docs-root")
				return 2
			}
			docsRoot = args[i]
		case "--backlog-root":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --backlog-root")
				return 2
			}
			backlogRoot = args[i]
		case "--task":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --task")
				return 2
			}
			taskID = args[i]
		case "--feature":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --feature")
				return 2
			}
			featureID = args[i]
		case "--shipment":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --shipment")
				return 2
			}
			shipmentID = args[i]
		case "--baseline":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --baseline")
				return 2
			}
			baselineFile = args[i]
		case "--json":
			emitJSON = true
		default:
			writef(stderr, "unrecognized arguments: %s\n", arg)
			return 2
		}
	}
	if (phase != "baseline" && phase != "completion") || len(owned) == 0 || docsRoot == "" || backlogRoot == "" {
		writeln(stderr, "usage: gsd harness docs-only-check --phase {baseline,completion} --owned PATH --docs-root PATH --backlog-root PATH")
		return 2
	}
	if phase == "completion" && (taskID == "" || featureID == "" || shipmentID == "" || baselineFile == "") {
		writeln(stderr, "--phase completion requires --task, --feature, --shipment, --baseline")
		return 2
	}

	cwd, _ := os.Getwd()
	var res docsonlycheck.CheckResult
	repoRoot, err := docsonlycheck.ResolveRepoRoot(cwd)
	if err != nil {
		res = docsonlycheck.ErrorResult(phase, err.Error())
	} else if phase == "baseline" {
		res = docsonlycheck.BaselinePhase(repoRoot, owned, docsRoot, backlogRoot)
	} else {
		bp := baselineFile
		if !filepath.IsAbs(bp) {
			bp = filepath.Join(repoRoot, bp)
		}
		info, sErr := os.Stat(bp)
		if sErr != nil {
			res = docsonlycheck.ErrorResult(phase, "INVALID_INPUT: baseline record unreadable")
		} else if info.Size() > 4*1024*1024 {
			res = docsonlycheck.ErrorResult(phase, "INVALID_INPUT: baseline record is larger than 4 MiB")
		} else {
			raw, rErr := os.ReadFile(bp)
			var record map[string]any
			if rErr != nil || json.Unmarshal(raw, &record) != nil {
				res = docsonlycheck.ErrorResult(phase, "INVALID_INPUT: baseline record unreadable")
			} else {
				manifest, mErr := docsonlycheck.ReadManifestIDs(repoRoot, backlogRoot, shipmentID)
				if mErr != nil {
					res = docsonlycheck.ErrorResult(phase, mErr.Error())
				} else {
					res = docsonlycheck.CompletionPhase(repoRoot, owned, docsRoot, backlogRoot, record, taskID, featureID, shipmentID, manifest)
				}
			}
		}
	}

	if emitJSON {
		b, _ := json.MarshalIndent(res.Record, "", "  ")
		writeln(stdout, string(b))
	} else {
		writef(stdout, "docs-only-check %s: %s\n", phase, res.Status())
		for _, e := range res.Errors {
			writef(stdout, "  error: %s\n", e)
		}
		for _, v := range res.Violations {
			writef(stdout, "  %s: %s: %s\n", v.Rule, v.Path, v.Message)
		}
	}
	return res.ExitCode()
}
