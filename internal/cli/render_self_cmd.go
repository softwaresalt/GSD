package cli

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"io"

	"github.com/softwaresalt/GSD/internal/verifyworkspace"
)

func runRenderSelf(args []string, stdout, stderr io.Writer) int {
	flags := flag.NewFlagSet("render-self", flag.ContinueOnError)
	flags.SetOutput(stderr)
	workspace := flags.String("workspace", ".", "source checkout to render")
	check := flags.Bool("check", false, "report drift without writing")
	emitJSON := flags.Bool("json", false, "emit a JSON report")
	noBundle := flags.Bool("no-bundle", false, "skip the asset archive")
	if err := flags.Parse(args); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if flags.NArg() != 0 || *workspace == "" {
		writeln(stderr, "Usage: gsd render-self [--workspace <dir>] [--check] [--json] [--no-bundle]")
		return 2
	}

	report, err := verifyworkspace.RenderSelf(context.Background(), *workspace,
		verifyworkspace.RenderSelfOptions{Check: *check, NoBundle: *noBundle})
	status, exit := "PASS", 0
	if err != nil {
		status, exit = "ERROR", 2
	} else if *check && len(report.Changes) > 0 {
		status, exit = "DRIFT", 1
	}
	if *emitJSON {
		out := struct {
			verifyworkspace.RenderSelfReport
			Status string `json:"status"`
			Error  string `json:"error,omitempty"`
		}{RenderSelfReport: report, Status: status}
		if err != nil {
			out.Error = err.Error()
		}
		if err := json.NewEncoder(stdout).Encode(out); err != nil {
			writeln(stderr, err)
			return 2
		}
	} else {
		writef(stdout, "render-self: %s (%d changed paths)\n", status, len(report.Changes))
		for _, path := range report.Changes {
			writeln(stdout, path)
		}
		if err != nil {
			writeln(stderr, err)
		}
	}
	return exit
}
