// Command pypi-probe probes PyPI for package version existence before publishing.
package main

import (
	"flag"
	"fmt"
	"os"
	"time"

	"github.com/softwaresalt/GSD/internal/pypiprobe"
)

func main() {
	pkg := flag.String("package", "gsd", "PyPI package name")
	ver := flag.String("version", "", "Package version (if empty, read from --pyproject)")
	pyproject := flag.String("pyproject", "pyproject.toml", "Path to pyproject.toml")
	githubOutput := flag.String("github-output", os.Getenv("GITHUB_OUTPUT"), "Path to GITHUB_OUTPUT file")
	emitJSON := flag.Bool("json", false, "Emit JSON verdict")
	retries := flag.Int("retries", pypiprobe.DefaultMaxRetries, "Max retries")
	timeoutSec := flag.Int("timeout", pypiprobe.DefaultTimeoutSeconds, "HTTP timeout in seconds")
	flag.Parse()

	pkgName := *pkg
	verStr := *ver
	if verStr == "" {
		extractedName, extractedVer, err := pypiprobe.ExtractPyprojectMetadata(*pyproject)
		if err != nil {
			fmt.Fprintf(os.Stderr, "Error reading pyproject metadata: %v\n", err)
			os.Exit(2)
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
		fmt.Print(verdict.FormatJSON())
	} else {
		fmt.Println(verdict.Message)
	}
	os.Exit(verdict.ExitCode)
}
