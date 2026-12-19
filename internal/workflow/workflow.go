package workflow

import (
	"context"
	"errors"
	"fmt"
	"io"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/softwaresalt/GSD/internal/preprci"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/shipmentclose"
	"github.com/softwaresalt/GSD/internal/testgraph"
)

const (
	workflowOutputTokens                 = 2400
	workflowDigestTokens                 = 120
	workflowReadLimit                    = 4 << 20
	workflowGitBatchArgvLimit            = 15 << 10
	workflowGitBatchOutputLimit          = 16 << 20
	defaultWorkflowPrePRTimeout          = 45 * time.Minute
	workflowHistoricalMetadataEntryLimit = 64 << 10
	workflowHistoricalMetadataByteLimit  = 16 << 20
	workflowReceiptMaxBytes              = 1 << 20
	workflowReceiptMaxDepth              = 32
)

var (
	workflowTaskPattern     = regexp.MustCompile(`^[A-Za-z0-9]+(?:\.[A-Za-z0-9]+)*-T$`)
	workflowShipmentPattern = regexp.MustCompile(
		`^[A-Za-z0-9][A-Za-z0-9._-]*-S$`,
	)
	workflowHex40                   = regexp.MustCompile(`^[0-9a-f]{40}$`)
	workflowHex64                   = regexp.MustCompile(`^[0-9a-f]{64}$`)
	workflowGoPackagePath           = regexp.MustCompile(`^(?:\./)?[A-Za-z0-9][A-Za-z0-9._~-]*(?:/[A-Za-z0-9][A-Za-z0-9._~-]*)*$`)
	runCloseBundleFunc              = shipmentclose.RunCloseBundle
	markWorkflowInBranchClosedFunc  = session.MarkInBranchClosed
	newWorkflowPrePRImpactProvider  = testgraph.NewEngramFirstImpactProvider
	resolveWorkflowLinuxGuest       = preprci.ResolveLinuxGuest
	fingerprintWorkflowLinuxGuest   = preprci.LinuxGuestFingerprint
	workflowExecutionFingerprint    = workflowPrePRExecutionFingerprint
	workflowPrePRFinalReuseRaceHook = func() {}
	workflowExecFixedArgv           = procexec.ExecFixedArgv
	workflowTemplateVariablePattern = regexp.MustCompile(`{{([A-Z0-9_]+)}}`)
	runWorkflowVerifyWorkspaceFunc  = func(ctx context.Context, args []string, stdout, stderr io.Writer) int {
		return runWorkflowVerifyWorkspaceContext(ctx, args, stdout, stderr)
	}
	workflowRunnerNames = []string{
		"go", "python", "python3", "pytest", "npx", "npm", "pnpm", "yarn", "bun",
		"cargo", "dotnet", "mvn", "mvnw", "gradle", "gradlew",
	}
)

// ValidCommitSHA reports whether value is a full lowercase commit SHA.
func ValidCommitSHA(value string) bool { return workflowHex40.MatchString(value) }

// ValidTaskID reports whether value is a workflow task identifier.
func ValidTaskID(value string) bool { return workflowTaskPattern.MatchString(value) }

func write(w io.Writer, args ...any)                 { _, _ = fmt.Fprint(w, args...) }
func writef(w io.Writer, format string, args ...any) { _, _ = fmt.Fprintf(w, format, args...) }
func writeln(w io.Writer, args ...any)               { _, _ = fmt.Fprintln(w, args...) }

type workflowOptions struct {
	workspace       string
	shipment        string
	task            string
	head            string
	sessionID       string
	baseline        string
	ownedCSV        string
	baseRef         string
	baseRefProvided bool
	sinceRef        string
	runner          string
	verdict         string
	operatorReason  string
	format          string
	json            bool
	skipRubber      bool
	runnerProvided  bool
	p0              int
	p1              int
	linuxCI         bool
	linuxCIFull     bool
	noLinuxCI       bool
	requireLinux    bool
	timeout         time.Duration
}

func parseWorkflowArgs(args []string, allowedBool map[string]bool) (workflowOptions, map[string]bool, error) {
	opts := workflowOptions{
		workspace: ".", baseRef: "main", runner: "go test ./...", format: "text",
		timeout: defaultWorkflowPrePRTimeout,
	}
	seen := map[string]bool{}
	values := map[string]string{}
	bools := map[string]bool{}
	valueFlags := map[string]bool{
		"--workspace": true, "-w": true, "--shipment": true, "--task": true, "--head": true,
		"--session-id": true, "--baseline": true, "--owned": true, "--base": true,
		"--since": true, "--runner": true, "--verdict": true, "--operator-reason": true,
		"--format": true, "--p0": true, "--p1": true, "--timeout": true,
	}
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if strings.HasPrefix(arg, "--timeout=") {
			if seen["--timeout"] {
				return opts, nil, errors.New("duplicate workflow argument: --timeout")
			}
			seen["--timeout"] = true
			value := strings.TrimPrefix(arg, "--timeout=")
			if value == "" {
				return opts, nil, errors.New("--timeout requires a non-empty duration")
			}
			values["--timeout"] = value
			continue
		}
		if strings.HasPrefix(arg, "--format=") {
			if seen["--format"] {
				return opts, nil, errors.New("duplicate workflow argument: --format")
			}
			seen["--format"] = true
			values["--format"] = strings.TrimPrefix(arg, "--format=")
			continue
		}
		if valueFlags[arg] {
			if seen[arg] {
				return opts, nil, fmt.Errorf("duplicate workflow argument: %s", arg)
			}
			seen[arg] = true
			if i+1 >= len(args) {
				return opts, nil, fmt.Errorf("missing value for %s", arg)
			}
			i++
			value := args[i]
			if valueFlags[value] || value == "--json" || allowedBool[value] || strings.HasPrefix(value, "--") {
				return opts, nil, fmt.Errorf("missing value for %s", arg)
			}
			key := arg
			if arg == "-w" {
				key = "--workspace"
			}
			values[key] = value
			continue
		}
		if arg == "--json" {
			if opts.json {
				return opts, nil, fmt.Errorf("duplicate workflow argument: --json")
			}
			opts.json = true
			opts.format = "json"
			continue
		}
		if allowedBool[arg] {
			if bools[arg] {
				return opts, nil, fmt.Errorf("duplicate workflow argument: %s", arg)
			}
			bools[arg] = true
			continue
		}
		return opts, nil, fmt.Errorf("unknown workflow argument: %s", arg)
	}
	opts.workspace = values["--workspace"]
	if opts.workspace == "" {
		opts.workspace = "."
	}
	opts.shipment = values["--shipment"]
	opts.task = values["--task"]
	opts.head = values["--head"]
	opts.sessionID = values["--session-id"]
	opts.baseline = values["--baseline"]
	opts.ownedCSV = values["--owned"]
	if values["--base"] != "" {
		opts.baseRef = values["--base"]
		opts.baseRefProvided = true
	}
	opts.sinceRef = values["--since"]
	if values["--runner"] != "" {
		opts.runner = values["--runner"]
		opts.runnerProvided = true
	}
	opts.verdict = values["--verdict"]
	opts.operatorReason = values["--operator-reason"]
	if values["--format"] != "" {
		opts.format = strings.ToLower(values["--format"])
	}
	if opts.json && values["--format"] != "" && opts.format != "json" {
		return opts, nil, errors.New("--json cannot be combined with a non-json --format")
	}
	switch opts.format {
	case "toon", "json", "text":
	default:
		return opts, nil, fmt.Errorf("--format must be toon, json, or text (got %q)", opts.format)
	}
	for flag, dest := range map[string]*int{"--p0": &opts.p0, "--p1": &opts.p1} {
		if raw := values[flag]; raw != "" {
			n, err := strconv.Atoi(raw)
			if err != nil || n < 0 {
				return opts, nil, fmt.Errorf("%s must be a non-negative integer", flag)
			}
			*dest = n
		}
	}
	if raw := values["--timeout"]; raw != "" {
		timeout, err := time.ParseDuration(raw)
		if err != nil {
			return opts, nil, fmt.Errorf("--timeout must be a valid duration: %w", err)
		}
		if timeout <= 0 {
			return opts, nil, errors.New("--timeout must be greater than zero")
		}
		opts.timeout = timeout
	}
	return opts, bools, nil
}
