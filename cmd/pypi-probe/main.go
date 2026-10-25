// Command pypi-probe probes PyPI for package version existence before publishing.
package main

import (
	"flag"
	"fmt"
	"io"
	"os"
	"time"

	"github.com/softwaresalt/GSD/internal/pypiprobe"
)

func run(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("pypi-probe", flag.ContinueOnError)
	fs.SetOutput(stderr)
	pkg := fs.String("package", "gsd", "PyPI package name")
	ver := fs.String("version", "", "Package version (if empty, read from --pyproject)")
	pyproject := fs.String("pyproject", "pyproject.toml", "Path to pyproject.toml")
	githubOutput := fs.String("github-output", os.Getenv("GITHUB_OUTPUT"), "Path to GITHUB_OUTPUT file")
	emitJSON := fs.Bool("json", false, "Emit JSON verdict")
	retries := fs.Int("retries", pypiprobe.DefaultMaxRetries, "Max retries")
	timeoutSec := fs.Int("timeout", pypiprobe.DefaultTimeoutSeconds, "HTTP timeout in seconds")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	pkgName := *pkg
	verStr := *ver
	if verStr == "" {
		extractedName, extractedVer, err := pypiprobe.ExtractPyprojectMetadata(*pyproject)
		if err != nil {
			_, _ = fmt.Fprintf(stderr, "Error reading pyproject metadata: %v\n", err)
			return 2
		}
		if pkgName == "" {
			pkgName = extractedName
		}
		verStr = extractedVer
	}

	verdict := pypiprobe.ProbePackageVersion(pkgName, verStr, *retries, time.Duration(*timeoutSec)*time.Second)
	if *githubOutput != "" {
		_ = pypiprobe.WriteGitHubOutput(verdict, *githubOutput)
	}
	if *emitJSON {
		_, _ = fmt.Fprint(stdout, verdict.FormatJSON())
	} else {
		_, _ = fmt.Fprintln(stdout, verdict.Message)
	}
	return verdict.ExitCode
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
