package ops

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"
)

const (
	mcpProtocolVersion = "2024-11-05"
	mcpMaxFrameBytes   = 1 << 20
)

// JSON-RPC 2.0 error codes used by the MCP transport.
const (
	rpcParseError     = -32700
	rpcInvalidRequest = -32600
	rpcMethodNotFound = -32601
	rpcInvalidParams  = -32602
)

type rpcRequest struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Method  string          `json:"method"`
	Params  json.RawMessage `json:"params"`
}

type rpcError struct {
	Code    int    `json:"code"`
	Message string `json:"message"`
}

type rpcResponse struct {
	JSONRPC string          `json:"jsonrpc"`
	ID      json.RawMessage `json:"id"`
	Result  any             `json:"result,omitempty"`
	Error   *rpcError       `json:"error,omitempty"`
}

// checkAllowOverride enforces the fail-closed startup rule: an explicit tool
// authority override may never be a wildcard or name an unprojected tool. The
// registry's MCP projection is always the authoritative tool set.
func checkAllowOverride(reg *Registry, override string) error {
	if strings.TrimSpace(override) == "" {
		return nil
	}
	projected := map[string]bool{}
	for _, n := range reg.ProjectionAllowlist() {
		projected[n] = true
	}
	tokens := strings.Split(override, ",")
	for _, tok := range tokens {
		if strings.Contains(tok, "*") {
			return errors.New("wildcard tool authority rejected")
		}
	}
	for _, tok := range tokens {
		tok = strings.TrimSpace(tok)
		if tok != "" && !projected[tok] {
			return fmt.Errorf("unprojected tool authority rejected: %s", tok)
		}
	}
	return nil
}

// MCPServerOptions configures optional frame-boundary hooks and shutdown outcome reporting for ServeMCPWithOptions.
type MCPServerOptions struct {
	OnFrameStart    func()
	OnFrameComplete func()
}

// ServeMCPResult reports the process exit code and the terminal shutdown outcome of an MCP stdio session.
type ServeMCPResult struct {
	ExitCode        int
	ShutdownOutcome string
}

type scanResult struct {
	line []byte
	err  error
	eof  bool
}

// ServeMCPWithOptions serves the MCP tool surface with optional frame-boundary hooks and returns a structured result.
// When ctx.Done() fires between frames and in implements io.Closer, ServeMCPWithOptions closes in and waits up to
// 100ms for the reader goroutine to exit. For non-closable io.Reader implementations, the caller owns unblocking Read.
func ServeMCPWithOptions(ctx context.Context, reg *Registry, in io.Reader, out, errOut io.Writer, allowOverride string, opts MCPServerOptions) ServeMCPResult {
	if err := checkAllowOverride(reg, allowOverride); err != nil {
		_, _ = fmt.Fprintln(errOut, err)
		return ServeMCPResult{ExitCode: 2, ShutdownOutcome: "startup_rejected"}
	}
	if ctx.Err() != nil {
		if closer, ok := in.(io.Closer); ok {
			_ = closer.Close()
		}
		return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_idle"}
	}
	enc := func(resp rpcResponse) bool {
		resp.JSONRPC = "2.0"
		if resp.ID == nil {
			resp.ID = json.RawMessage("null")
		}
		b, err := json.Marshal(resp)
		if err != nil {
			return false
		}
		payload := append(b, '\n')
		writeDone := make(chan error, 1)
		go func() {
			_, werr := out.Write(payload)
			writeDone <- werr
		}()
		select {
		case werr := <-writeDone:
			return werr == nil
		case <-ctx.Done():
			// Give an in-flight completed handler's response a bounded flush window
			// before closing out to unblock a genuinely stalled write.
			select {
			case werr := <-writeDone:
				return werr == nil
			case <-time.After(50 * time.Millisecond):
			}
			if closer, ok := out.(io.Closer); ok {
				_ = closer.Close()
			}
			select {
			case werr := <-writeDone:
				_ = werr
			case <-time.After(100 * time.Millisecond):
			}
			return false
		}
	}

	frames := make(chan scanResult, 1)
	scannerDone := make(chan struct{})
	stopScan := make(chan struct{})
	go func() {
		defer close(scannerDone)
		sc := bufio.NewScanner(in)
		sc.Buffer(make([]byte, 0, 64*1024), mcpMaxFrameBytes)
		for sc.Scan() {
			b := append([]byte(nil), bytes.TrimSpace(sc.Bytes())...)
			select {
			case frames <- scanResult{line: b}:
			case <-stopScan:
				return
			}
		}
		if err := sc.Err(); err != nil {
			select {
			case frames <- scanResult{err: err}:
			case <-stopScan:
			}
			return
		}
		select {
		case frames <- scanResult{eof: true}:
		case <-stopScan:
		}
	}()

	closed := false
	closeAndAwaitReader := func() {
		if closed {
			return
		}
		closed = true
		close(stopScan)
		if closer, ok := in.(io.Closer); ok {
			_ = closer.Close()
		}
		select {
		case <-scannerDone:
		case <-time.After(100 * time.Millisecond):
		}
	}
	defer closeAndAwaitReader()

	for {
		select {
		case <-ctx.Done():
			closeAndAwaitReader()
			return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_idle"}
		case fr := <-frames:
			if fr.err != nil {
				if ctx.Err() != nil {
					closeAndAwaitReader()
					return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_idle"}
				}
				enc(rpcResponse{Error: &rpcError{Code: rpcParseError, Message: "Parse error"}})
				_, _ = fmt.Fprintf(errOut, "gsd mcp: %v\n", fr.err)
				closeAndAwaitReader()
				return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "parse_error"}
			}
			if fr.eof {
				if ctx.Err() != nil {
					closeAndAwaitReader()
					return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_idle"}
				}
				closeAndAwaitReader()
				return ServeMCPResult{ExitCode: 0, ShutdownOutcome: "eof"}
			}
			if ctx.Err() != nil {
				closeAndAwaitReader()
				return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_idle"}
			}
			if len(fr.line) == 0 {
				continue
			}
			if opts.OnFrameStart != nil {
				opts.OnFrameStart()
			}
			resp, reply := handleFrame(ctx, reg, fr.line)
			writeOK := true
			if reply {
				writeOK = enc(resp)
			}
			if opts.OnFrameComplete != nil {
				opts.OnFrameComplete()
			}
			if reply && !writeOK {
				if ctx.Err() != nil {
					closeAndAwaitReader()
					return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_in_flight"}
				}
				_, _ = fmt.Fprintln(errOut, "gsd mcp: failed to write response")
				closeAndAwaitReader()
				return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "write_error"}
			}
			if ctx.Err() != nil {
				closeAndAwaitReader()
				return ServeMCPResult{ExitCode: 1, ShutdownOutcome: "context_canceled_in_flight"}
			}
		}
	}
}

// ServeMCP serves the MCP tool surface of reg as line-delimited JSON-RPC 2.0
// over in/out until in is exhausted, returning the process exit code. Only
// operations registered with MCP: true are listed or callable.
func ServeMCP(ctx context.Context, reg *Registry, in io.Reader, out, errOut io.Writer, allowOverride string) int {
	return ServeMCPWithOptions(ctx, reg, in, out, errOut, allowOverride, MCPServerOptions{}).ExitCode
}

func rpcFail(id json.RawMessage, code int, format string, a ...any) (rpcResponse, bool) {
	return rpcResponse{ID: id, Error: &rpcError{Code: code, Message: fmt.Sprintf(format, a...)}}, true
}

func validID(id json.RawMessage) bool {
	if len(id) == 0 {
		return true
	}
	switch id[0] {
	case '"', 'n', '-', '0', '1', '2', '3', '4', '5', '6', '7', '8', '9':
		return true
	}
	return false
}

func handleFrame(ctx context.Context, reg *Registry, line []byte) (rpcResponse, bool) {
	if line[0] == '[' {
		return rpcFail(nil, rpcInvalidRequest, "Invalid Request: batches are not supported")
	}
	var req rpcRequest
	if err := json.Unmarshal(line, &req); err != nil {
		var syn *json.SyntaxError
		if errors.As(err, &syn) || errors.Is(err, io.ErrUnexpectedEOF) {
			return rpcFail(nil, rpcParseError, "Parse error")
		}
		return rpcFail(nil, rpcInvalidRequest, "Invalid Request")
	}
	if !validID(req.ID) {
		// The id cannot be determined as valid: reply with a null id.
		return rpcFail(nil, rpcInvalidRequest, "Invalid Request")
	}
	if req.JSONRPC != "2.0" || req.Method == "" {
		return rpcFail(req.ID, rpcInvalidRequest, "Invalid Request")
	}
	if req.ID == nil {
		// Notifications never receive a response.
		return rpcResponse{}, false
	}
	switch req.Method {
	case "initialize":
		return rpcResponse{ID: req.ID, Result: map[string]any{
			"protocolVersion": mcpProtocolVersion,
			"capabilities":    map[string]any{"tools": map[string]any{}},
			"serverInfo":      map[string]any{"name": "gsd", "version": "1.0.0"},
		}}, true
	case "ping":
		// MCP utilities/ping: an empty result proves liveness.
		return rpcResponse{ID: req.ID, Result: map[string]any{}}, true
	case "tools/list":
		return rpcResponse{ID: req.ID, Result: map[string]any{"tools": listTools(reg)}}, true
	case "tools/call":
		return callTool(ctx, reg, req)
	}
	return rpcFail(req.ID, rpcMethodNotFound, "Method not found: %s", req.Method)
}

func listTools(reg *Registry) []map[string]any {
	tools := []map[string]any{}
	for _, s := range reg.List() {
		if !s.MCP {
			continue
		}
		props := map[string]any{}
		required := []string{}
		for _, p := range s.Params {
			props[p.Name] = map[string]any{"type": string(p.Type), "description": p.Description}
			if p.Required {
				required = append(required, p.Name)
			}
		}
		sort.Strings(required)
		tools = append(tools, map[string]any{
			"name":        s.CanonicalName(),
			"description": s.Description,
			"inputSchema": map[string]any{"type": "object", "properties": props, "required": required},
		})
	}
	return tools
}

func callTool(ctx context.Context, reg *Registry, req rpcRequest) (rpcResponse, bool) {
	var p struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if len(req.Params) == 0 || json.Unmarshal(req.Params, &p) != nil || p.Name == "" {
		return rpcFail(req.ID, rpcInvalidParams, "Invalid params: tools/call requires a tool name")
	}
	spec, ok := reg.LookupCanonical(p.Name)
	if !ok || !spec.MCP {
		return rpcFail(req.ID, rpcMethodNotFound, "NOT CALLABLE: %s", p.Name)
	}
	var args map[string]any
	if raw := bytes.TrimSpace(p.Arguments); len(raw) > 0 && !bytes.Equal(raw, []byte("null")) {
		dec := json.NewDecoder(bytes.NewReader(raw))
		dec.UseNumber()
		if err := dec.Decode(&args); err != nil {
			return rpcFail(req.ID, rpcInvalidParams, "Invalid params: arguments must be an object")
		}
	}
	res, err := reg.InvokeCanonical(ctx, p.Name, args)
	if err != nil {
		var pe *ParamError
		if errors.As(err, &pe) {
			return rpcFail(req.ID, rpcInvalidParams, "Invalid params: %s", pe.Message)
		}
		res = OperationResult{Outcome: "ERROR", Code: "HANDLER_ERROR", Message: err.Error()}
	}
	text, merr := json.Marshal(res)
	if merr != nil {
		return rpcFail(req.ID, rpcInvalidParams, "Invalid params: result is not serializable")
	}
	return rpcResponse{ID: req.ID, Result: map[string]any{
		"content":           []map[string]any{{"type": "text", "text": string(text)}},
		"structuredContent": res,
		"isError":           !res.OK,
	}}, true
}
