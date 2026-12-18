package cli

import (
	"encoding/json"
	"io"
	"os"

	"github.com/softwaresalt/GSD/internal/deploy"
)

// InstallUsage is the `gsd install` (alias `gsd deploy`) usage text.
const InstallUsage = `gsd install — native workspace bootstrap, registration, config scaffolding, and verification

Usage:
  gsd install [--workspace <path>] [--preset starter|standard|full] [--packs all|a,b]
              [--register workspace|vscode|copilot-cli|claude|codex|none] [--home <path>]
              [--offline] [--skip-pack-binaries] [--release-url <url>]
              [--backlogit-release-tag <tag> --backlogit-sha256 <hex>]
              [--bootstrap] [--interactive] [--dry-run] [--force] [--json]
`

// UpdateUsage is the `gsd update` usage text.
const UpdateUsage = `gsd update — install or update the two-file (gsd + gsd-assets-v<version>.zip) package

Usage:
  gsd update [--workspace <path>] [--target-dir <dir>] [--source <dir-or-zip>]
             [--release-url <base-url>] [--version <ver>] [--sha256 <hex>]
             [--binary-sha256 <hex>] [--force]
             [--register workspace|vscode|copilot-cli|claude|codex|none]
             [--offline] [--dry-run] [--json]
`

func argsRequestJSON(args []string) bool {
	for _, arg := range args {
		if arg == "--json" {
			return true
		}
	}
	return false
}

func emitInstallCLIError(stdout io.Writer, emitJSON bool, opts deploy.InstallOptions, code int, message string) int {
	if emitJSON {
		payload := deploy.InstallReport{
			Workspace:     opts.Workspace,
			Preset:        opts.Preset,
			Register:      opts.Register,
			SelectedPacks: []string{},
			PackChecklist: []deploy.PackDetection{},
			Status:        "failed",
			ExitCode:      code,
			Phase:         "parse",
			Error:         message,
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(raw))
	}
	return code
}

func emitUpdateCLIError(stdout io.Writer, emitJSON bool, opts deploy.UpdateOptions, code int, message string) int {
	if emitJSON {
		payload := deploy.UpdateReport{
			TargetDir: opts.TargetDir,
			Source:    opts.SourceDir,
			Register:  opts.Register,
			Status:    "failed",
			ExitCode:  code,
			Phase:     "parse",
			Error:     message,
		}
		raw, _ := json.MarshalIndent(payload, "", "  ")
		writeln(stdout, string(raw))
	}
	return code
}

func runInstall(args []string, stdout, stderr io.Writer) int {
	emitJSON := argsRequestJSON(args)
	// Default registration to the workspace; other modes require an explicit flag.
	opts := deploy.InstallOptions{
		Workspace: ".",
		Preset:    "full",
		Register:  "workspace",
		EmitJSON:  emitJSON,
		Stdin:     os.Stdin,
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h", "help":
			write(stdout, InstallUsage)
			return 0
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --workspace value")
			}
			opts.Workspace = args[i]
		case "--preset":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --preset")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --preset value")
			}
			opts.Preset = args[i]
		case "--packs":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --packs")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --packs value")
			}
			opts.Packs = args[i]
		case "--register":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --register")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --register value")
			}
			opts.Register = args[i]
		case "--home", "--gsd-home":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --home")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --home value")
			}
			opts.HomePath = args[i]
		case "--offline":
			opts.Offline = true
		case "--skip-pack-binaries":
			opts.SkipPackBinaries = true
		case "--backlogit-release-tag", "--backlogit-sha256":
			flag := args[i]
			i++
			if i >= len(args) {
				message := "missing " + flag + " value"
				writeln(stderr, message)
				return emitInstallCLIError(stdout, emitJSON, opts, 2, message)
			}
			if flag == "--backlogit-release-tag" {
				opts.BacklogitReleaseTag = args[i]
			} else {
				opts.BacklogitSHA256 = args[i]
			}
		case "--release-url":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --release-url")
				return emitInstallCLIError(stdout, emitJSON, opts, 2, "missing --release-url value")
			}
			opts.ReleaseURL = args[i]
		case "--bootstrap":
			opts.Bootstrap = true
		case "--interactive":
			opts.Interactive = true
		case "--dry-run":
			opts.DryRun = true
		case "--force":
			opts.Force = true
		case "--json":
			opts.EmitJSON = true
		default:
			writef(stderr, "Unknown argument for install: %s\n", args[i])
			return emitInstallCLIError(stdout, emitJSON, opts, 2, "invalid install arguments")
		}
	}
	if opts.Interactive && opts.EmitJSON {
		writeln(stderr, "--interactive cannot be combined with --json")
		return emitInstallCLIError(stdout, true, opts, 2, "interactive install cannot emit JSON")
	}
	opts.RegisterFn = func(target, homePath string, regStdout, regStderr io.Writer) int {
		return registerEnvironment(target, homePath, opts.Workspace, opts.Force, regStdout, regStderr)
	}
	rep, code := deploy.RunInstall(opts, stdout, stderr)
	if opts.EmitJSON && rep != nil {
		b, _ := json.MarshalIndent(rep, "", "  ")
		writeln(stdout, string(b))
	}
	return code
}

func runUpdate(args []string, stdout, stderr io.Writer) int {
	emitJSON := argsRequestJSON(args)
	opts := deploy.UpdateOptions{
		EmitJSON: emitJSON,
	}
	for i := 0; i < len(args); i++ {
		switch args[i] {
		case "--help", "-h", "help":
			write(stdout, UpdateUsage)
			return 0
		case "--workspace", "-w":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --workspace")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --workspace value")
			}
			opts.Workspace = args[i]
		case "--target-dir", "-t":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --target-dir")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --target-dir value")
			}
			opts.TargetDir = args[i]
		case "--source", "-s":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --source")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --source value")
			}
			opts.SourceDir = args[i]
		case "--release-url":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --release-url")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --release-url value")
			}
			opts.ReleaseURL = args[i]
		case "--version":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --version")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --version value")
			}
			opts.Version = args[i]
		case "--sha256":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --sha256")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --sha256 value")
			}
			opts.SHA256 = args[i]
		case "--binary-sha256":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --binary-sha256")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --binary-sha256 value")
			}
			opts.BinarySHA256 = args[i]
		case "--force":
			opts.Force = true
		case "--register":
			i++
			if i >= len(args) {
				writeln(stderr, "Missing value for --register")
				return emitUpdateCLIError(stdout, emitJSON, opts, 2, "missing --register value")
			}
			opts.Register = args[i]
		case "--offline":
			opts.Offline = true
		case "--dry-run":
			opts.DryRun = true
		case "--json":
			opts.EmitJSON = true
		default:
			writef(stderr, "Unknown argument for update: %s\n", args[i])
			return emitUpdateCLIError(stdout, emitJSON, opts, 2, "invalid update arguments")
		}
	}
	opts.RegisterFn = func(target, homePath string, regStdout, regStderr io.Writer) int {
		return registerEnvironment(target, homePath, opts.Workspace, opts.Force, regStdout, regStderr)
	}
	rep, code := deploy.RunUpdate(opts, stdout, stderr)
	if opts.EmitJSON && rep != nil {
		b, _ := json.MarshalIndent(rep, "", "  ")
		writeln(stdout, string(b))
	}
	return code
}
