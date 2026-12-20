package checkpoint

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"strings"

	"github.com/softwaresalt/GSD/internal/backlogroot"
	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/procexec"
	"github.com/softwaresalt/GSD/internal/safefs"
)

// Bounds applied to the parsed create payload, each independently.
const (
	MaxSerializedBytes = 64 * 1024
	MaxNestingDepth    = 16
	MaxStringLen       = 16 * 1024
	MaxCollectionLen   = 1024
)

// Outcome tokens and refusal codes of the create operation.
const (
	OutcomeRecorded = "CHECKPOINT_RECORDED"
	OutcomeRefused  = "CHECKPOINT_REFUSED"

	CodeInputAmbiguous  = "INPUT_AMBIGUOUS"
	CodeInputMissing    = "INPUT_MISSING"
	CodePathRejected    = "PATH_REJECTED"
	CodeNotRegular      = "NOT_REGULAR_FILE"
	CodeBoundSize       = "BOUND_SIZE"
	CodeBoundDepth      = "BOUND_DEPTH"
	CodeBoundString     = "BOUND_STRING"
	CodeBoundCollection = "BOUND_COLLECTION"
	CodeDelegateFailed  = "DELEGATE_FAILED"
)

// The delegated official create call (`backlogit`) is the only process this
// operation may start; defaultRunner resolves it and allowlists the resolved path.

// Runner executes the delegated official backlogit create call with a FIXED
// argument vector. It is replaceable only so tests can observe the call.
type Runner func(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error)

func defaultRunner(ctx context.Context, workspace string, argv []string) (procexec.ExecResult, error) {
	if len(argv) == 0 {
		return procexec.ExecResult{}, errors.New("empty argv")
	}
	// Resolve the executable BEFORE the exec guard so a PATH/PATHEXT resolution to a
	// batch shim (backlogit.cmd/.bat, which would start cmd.exe) is judged by the
	// guard on its real name and refused.
	exe, err := exec.LookPath(argv[0])
	if err != nil {
		return procexec.ExecResult{}, fmt.Errorf("%s is not on PATH", argv[0])
	}
	resolved := append([]string{exe}, argv[1:]...)
	return procexec.ExecFixedArgv(ctx, procexec.ExecSpec{Allowlist: []string{exe}, Argv: resolved, Dir: workspace})
}

var activeRunner Runner = defaultRunner

// SetRunner replaces the delegate runner and returns a restore function.
func SetRunner(r Runner) (restore func()) {
	prev := activeRunner
	activeRunner = r
	return func() { activeRunner = prev }
}

// CreateRequest carries the two mutually exclusive input options.
type CreateRequest struct {
	StateDumpFile string
	StateDumpJSON string
	HaveFile      bool
	HaveJSON      bool
}

func refuse(code, format string, a ...any) ops.OperationResult {
	return ops.OperationResult{Outcome: OutcomeRefused, OK: false, Code: code, Message: fmt.Sprintf(format, a...)}
}

// Create validates STRICTLY PRE-WRITE and only then performs the official
// backlogit create call. On every failure nothing is written and the delegated
// call is never reached. The origin is the internal constant OriginHarness.
//
// checkpoint-producer: id=adapter-impl via=raw
func Create(ctx context.Context, workspace string, req CreateRequest) ops.OperationResult {
	if req.HaveFile && req.HaveJSON {
		return refuse(CodeInputAmbiguous, "supply exactly one of --state-dump-file and --state-dump-json, not both")
	}
	if !req.HaveFile && !req.HaveJSON {
		return refuse(CodeInputMissing, "supply exactly one of --state-dump-file or --state-dump-json")
	}
	var data []byte
	if req.HaveFile {
		b, res := readContainedFile(workspace, req.StateDumpFile)
		if res != nil {
			return *res
		}
		data = b
	} else {
		data = []byte(req.StateDumpJSON)
	}
	if len(data) > MaxSerializedBytes {
		return refuse(CodeBoundSize, "payload is %d bytes; maximum serialized size is %d", len(data), MaxSerializedBytes)
	}
	parsed := safefs.ParseBoundedJSON(data, "", safefs.BoundedLimits{MaxBytes: MaxSerializedBytes, MaxDepth: MaxNestingDepth})
	if q := parsed.Quarantine; q != nil {
		switch q.Reason {
		case safefs.QuarantineOversized:
			return refuse(CodeBoundSize, "payload exceeds the maximum serialized size of %d bytes", MaxSerializedBytes)
		case safefs.QuarantineTooDeep:
			return refuse(CodeBoundDepth, "payload nesting exceeds the maximum depth of %d", MaxNestingDepth)
		}
		return refuse(string(TokenRecordMalformed), "payload is not a parseable JSON document (%s)", q.Reason)
	}
	if code, detail := checkBounds(parsed.Value); code != "" {
		return refuse(code, "%s", detail)
	}
	if key, dup := firstDuplicateKey(data); dup {
		return refuse(string(TokenRecordMalformed), "duplicate key %q", key)
	}
	if out := ValidateCheckpointPayload(parsed.Value, OriginHarness); out.Blocking {
		return refuse(string(out.Token), "%s", out.Reason)
	}
	var compact bytes.Buffer
	if err := json.Compact(&compact, data); err != nil {
		return refuse(string(TokenRecordMalformed), "payload could not be normalized")
	}
	argv := []string{"backlogit", "checkpoint", "create", "--state-dump", compact.String()}
	res, err := activeRunner(ctx, workspace, argv)
	if err != nil {
		return refuse(CodeDelegateFailed, "the official create operation could not be executed: %v", err)
	}
	if res.ExitCode != 0 {
		return refuse(CodeDelegateFailed, "the official create operation exited %d", res.ExitCode)
	}
	return ops.OperationResult{
		Outcome: OutcomeRecorded, OK: true,
		Message: "resume_hint validated at author time; record created through the official create operation",
		Data:    map[string]any{"delegate_output": strings.TrimSpace(string(res.Stdout))},
	}
}

// checkBounds walks the parsed value for the string and collection bounds.
func checkBounds(v any) (code, detail string) {
	switch t := v.(type) {
	case string:
		if len(t) > MaxStringLen {
			return CodeBoundString, fmt.Sprintf("a string is %d bytes; maximum string length is %d", len(t), MaxStringLen)
		}
	case []any:
		if len(t) > MaxCollectionLen {
			return CodeBoundCollection, fmt.Sprintf("an array has %d elements; maximum collection length is %d", len(t), MaxCollectionLen)
		}
		for _, e := range t {
			if c, d := checkBounds(e); c != "" {
				return c, d
			}
		}
	case map[string]any:
		if len(t) > MaxCollectionLen {
			return CodeBoundCollection, fmt.Sprintf("an object has %d keys; maximum collection length is %d", len(t), MaxCollectionLen)
		}
		for k, e := range t {
			if len(k) > MaxStringLen {
				return CodeBoundString, fmt.Sprintf("a key is %d bytes; maximum string length is %d", len(k), MaxStringLen)
			}
			if c, d := checkBounds(e); c != "" {
				return c, d
			}
		}
	}
	return "", ""
}

// readContainedFile canonicalizes path, requires it to be workspace-contained
// and a regular file with no symlink, junction or reparse-point component, and
// reads it under the serialized-size bound.
func readContainedFile(workspace, path string) ([]byte, *ops.OperationResult) {
	reject := func(code, format string, a ...any) ([]byte, *ops.OperationResult) {
		r := refuse(code, format, a...)
		return nil, &r
	}
	if strings.TrimSpace(path) == "" {
		return reject(CodePathRejected, "the file path is empty")
	}
	if _, err := safefs.ResolveContainedPath(workspace, path); err != nil {
		return reject(CodePathRejected, "the file path is not workspace-contained")
	}
	absWS, err := filepath.Abs(workspace)
	if err != nil {
		return reject(CodePathRejected, "the workspace could not be resolved")
	}
	lex := path
	if !filepath.IsAbs(lex) {
		lex = filepath.Join(absWS, lex)
	}
	rel, err := filepath.Rel(absWS, filepath.Clean(lex))
	if err != nil || rel == "." || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return reject(CodePathRejected, "the file path is not lexically inside the workspace")
	}
	cur := absWS
	for _, comp := range strings.Split(rel, string(filepath.Separator)) {
		cur = filepath.Join(cur, comp)
		st, lerr := os.Lstat(cur)
		if lerr != nil {
			return reject(CodePathRejected, "the file path could not be inspected")
		}
		if backlogroot.IsSymlinkOrReparsePoint(cur) || st.Mode()&(os.ModeSymlink|os.ModeIrregular) != 0 {
			return reject(CodePathRejected, "a symlink, junction, or reparse-point component was rejected")
		}
	}
	st, err := os.Lstat(cur)
	if err != nil || !st.Mode().IsRegular() {
		return reject(CodeNotRegular, "the path is not a regular file")
	}
	if st.Size() > MaxSerializedBytes {
		return reject(CodeBoundSize, "file is %d bytes; maximum serialized size is %d", st.Size(), MaxSerializedBytes)
	}
	f, err := os.Open(cur)
	if err != nil {
		return reject(CodePathRejected, "the file could not be opened")
	}
	defer func() { _ = f.Close() }()
	// Close the check-then-open window: the opened handle must be the very file the
	// component walk inspected, and must still be a regular file.
	if fst, serr := f.Stat(); serr != nil || !fst.Mode().IsRegular() || !os.SameFile(st, fst) {
		return reject(CodePathRejected, "the file changed between inspection and open")
	}
	data, err := io.ReadAll(io.LimitReader(f, MaxSerializedBytes+1))
	if err != nil && !errors.Is(err, io.EOF) {
		return reject(CodePathRejected, "the file could not be read")
	}
	return data, nil
}

// CreateSpec is the registered `checkpoint create` operation. It is CLI-only
// (MCP:false): agents reach it through `gsd checkpoint create`.
func CreateSpec() ops.OperationSpec {
	return ops.OperationSpec{
		Namespace:   "checkpoint",
		Name:        "create",
		Description: "Validate a checkpoint payload (resume_hint) strictly pre-write, then perform the official backlogit create call.",
		Params: []ops.ParamSpec{
			{Name: "state_dump_file", Type: ops.ParamString, Description: "Workspace-contained regular file holding the checkpoint JSON (mutually exclusive with state_dump_json)."},
			{Name: "state_dump_json", Type: ops.ParamString, Description: "Checkpoint JSON document (mutually exclusive with state_dump_file)."},
		},
		MCP: false,
		Handler: func(ctx context.Context, params map[string]any) (ops.OperationResult, error) {
			ws, err := os.Getwd()
			if err != nil {
				return refuse(CodePathRejected, "working directory could not be determined"), nil
			}
			var req CreateRequest
			if v, ok := params["state_dump_file"].(string); ok {
				req.StateDumpFile, req.HaveFile = v, true
			}
			if v, ok := params["state_dump_json"].(string); ok {
				req.StateDumpJSON, req.HaveJSON = v, true
			}
			return Create(ctx, ws, req), nil
		},
	}
}
