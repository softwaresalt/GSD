package cli

import (
	"context"
	"fmt"
	"io"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/softwaresalt/GSD/internal/ops"
	"github.com/softwaresalt/GSD/internal/version"
)

// MCPUsage is the `gsd mcp` usage text.
const MCPUsage = `gsd mcp — MCP stdio (JSON-RPC 2.0) server for projected operations

Usage:
  gsd mcp [--allow <tool>[,<tool>...]] [--idle-timeout <duration>] [--default-format <json|toon>]
  gsd mcp help

Serves exactly the operations registered with MCP projection (see
"gsd op allowlist"). --allow (or GSD_MCP_ALLOW) is validated at startup only:
a wildcard or any tool outside the projection is rejected with exit code 2.
--idle-timeout (or GSD_MCP_IDLE_TIMEOUT, default 0 disabled) must be in [100ms, 24h].
--default-format (or GSD_MCP_DEFAULT_FORMAT, default json) selects the startup-only
projection for tools/call text content; explicit flags take precedence over the environment.
`

func parseMCPIdleTimeout(raw string) (time.Duration, error) {
	raw = strings.TrimSpace(raw)
	if raw == "" || raw == "0" || raw == "0s" || raw == "0ms" {
		return 0, nil
	}
	d, err := time.ParseDuration(raw)
	if err != nil {
		return 0, fmt.Errorf("invalid --idle-timeout %q: %w", raw, err)
	}
	if d < 100*time.Millisecond || d > 24*time.Hour {
		return 0, fmt.Errorf("--idle-timeout %v out of allowed range [100ms, 24h]", d)
	}
	return d, nil
}

func runMCP(args []string, stdin io.Reader, stdout, stderr io.Writer, reg *ops.Registry) int {
	if len(args) > 0 && (args[0] == "help" || args[0] == "--help" || args[0] == "-h") {
		write(stdout, MCPUsage)
		return 0
	}
	defaultFormat, serverArgs, err := parseMCPDefaultFormat(args)
	if err != nil {
		writef(stderr, "gsd mcp: %v\n", err)
		write(stderr, MCPUsage)
		return 2
	}
	args = serverArgs
	allow, haveAllow := "", false
	idleRaw, haveIdle := "", false
	for i := 0; i < len(args); i++ {
		a := args[i]
		switch {
		case a == "help" || a == "--help" || a == "-h":
			write(stdout, MCPUsage)
			return 0
		case a == "--allow" || strings.HasPrefix(a, "--allow="):
			if haveAllow {
				write(stderr, "gsd mcp: duplicate --allow\n", MCPUsage)
				return 2
			}
			haveAllow = true
			if v, ok := strings.CutPrefix(a, "--allow="); ok {
				allow = v
			} else if i+1 < len(args) {
				i++
				allow = args[i]
			} else {
				write(stderr, "gsd mcp: --allow requires a value\n", MCPUsage)
				return 2
			}
		case a == "--idle-timeout" || strings.HasPrefix(a, "--idle-timeout="):
			if haveIdle {
				write(stderr, "gsd mcp: duplicate --idle-timeout\n", MCPUsage)
				return 2
			}
			haveIdle = true
			if v, ok := strings.CutPrefix(a, "--idle-timeout="); ok {
				idleRaw = v
			} else if i+1 < len(args) {
				i++
				idleRaw = args[i]
			} else {
				write(stderr, "gsd mcp: --idle-timeout requires a value\n", MCPUsage)
				return 2
			}
		default:
			writef(stderr, "gsd mcp: unknown argument %q\n", a)
			write(stderr, MCPUsage)
			return 2
		}
	}
	if !haveAllow {
		allow = os.Getenv("GSD_MCP_ALLOW")
	}
	if !haveIdle {
		idleRaw = os.Getenv("GSD_MCP_IDLE_TIMEOUT")
	}
	idleTimeout, err := parseMCPIdleTimeout(idleRaw)
	if err != nil {
		writef(stderr, "gsd mcp: %v\n", err)
		write(stderr, MCPUsage)
		return 2
	}
	stdout = wrapMCPOutput(stdout, defaultFormat)

	ws, _ := os.Getwd()
	exePath, _ := os.Executable()
	startedAt := time.Now().UTC().Format(time.RFC3339Nano)
	baseEv := ops.ProcessLifecycleEvent{
		SchemaVersion:      ops.LifecycleSchemaVersion,
		PID:                os.Getpid(),
		ParentPID:          os.Getppid(),
		Role:               "gsd_mcp",
		CanonicalWorkspace: ws,
		BinaryPath:         exePath,
		Version:            version.Version,
		TransportOwner:     "client_stdio",
		LaunchReason:       "mcp_serve",
		Attempt:            1,
		Event:              "start",
		ExitCode:           0,
		ShutdownOutcome:    "running",
		StartedAtUTC:       startedAt,
	}
	if ws != "" {
		if lerr := ops.RecordProcessLifecycleEvent(ws, baseEv); lerr != nil {
			writef(stderr, "[WARN] gsd mcp: lifecycle telemetry: %v\n", lerr)
		}
	}

	sigCtx, stopSig := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stopSig()
	serveCtx, cancelServe := context.WithCancel(sigCtx)
	defer cancelServe()

	var idleExpired atomic.Bool
	var opts ops.MCPServerOptions
	var stopTimer func()
	if idleTimeout > 0 {
		var mu sync.Mutex
		inFlight := false
		var gen uint64
		var timer *time.Timer
		armLocked := func(expectedGen uint64) {
			if timer != nil {
				timer.Stop()
			}
			timer = time.AfterFunc(idleTimeout, func() {
				mu.Lock()
				defer mu.Unlock()
				if !inFlight && gen == expectedGen {
					idleExpired.Store(true)
					cancelServe()
				}
			})
		}
		mu.Lock()
		armLocked(gen)
		mu.Unlock()
		stopTimer = func() {
			mu.Lock()
			defer mu.Unlock()
			gen++
			if timer != nil {
				timer.Stop()
			}
		}
		opts = ops.MCPServerOptions{
			OnFrameStart: func() {
				mu.Lock()
				gen++
				inFlight = true
				if timer != nil {
					timer.Stop()
				}
				mu.Unlock()
			},
			OnFrameComplete: func() {
				mu.Lock()
				gen++
				inFlight = false
				armLocked(gen)
				mu.Unlock()
			},
		}
	}
	if stopTimer != nil {
		defer stopTimer()
	}

	res := ops.ServeMCPWithOptions(serveCtx, reg, stdin, stdout, stderr, allow, opts)
	outcome := res.ShutdownOutcome
	exitCode := res.ExitCode
	if idleExpired.Load() {
		outcome = "idle_timeout"
		exitCode = 0
	}
	if ws != "" {
		exitEv := baseEv
		exitEv.Event = "exit"
		exitEv.ExitCode = exitCode
		exitEv.ShutdownOutcome = outcome
		exitEv.ExitedAtUTC = time.Now().UTC().Format(time.RFC3339Nano)
		if lerr := ops.RecordProcessLifecycleEvent(ws, exitEv); lerr != nil {
			writef(stderr, "[WARN] gsd mcp: lifecycle telemetry: %v\n", lerr)
		}
	}
	return exitCode
}
