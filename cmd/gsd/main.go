// Command gsd is the Go CLI entrypoint for the gsd framework.
package main

import (
	"os"

	"github.com/softwaresalt/GSD/internal/cli"
)

func main() {
	os.Exit(cli.Run(os.Args[1:], os.Stdout, os.Stderr))
}
