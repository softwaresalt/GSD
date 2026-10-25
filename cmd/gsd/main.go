// Command gsd is the Go CLI entrypoint for the gsd framework.
package main

import (
	"io"
	"os"

	"github.com/softwaresalt/GSD/internal/cli"
)

func run(args []string, stdout, stderr io.Writer) int {
	return cli.Run(args, stdout, stderr)
}

func main() {
	os.Exit(run(os.Args[1:], os.Stdout, os.Stderr))
}
