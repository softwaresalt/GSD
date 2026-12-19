package safefs

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestImportsStayBelowDomainPackages pins the dependency direction of the
// filesystem substrate: it may import only the standard library, x/sys, and the
// leaf backlogroot package. It must never reach back into ops, the CLI, gates,
// workflow, review, shipmentclose, checkpoint, or any other domain package.
func TestImportsStayBelowDomainPackages(t *testing.T) {
	const modulePrefix = "github.com/softwaresalt/GSD/"
	allowedInternal := map[string]bool{"internal/backlogroot": true}

	files, err := filepath.Glob("*.go")
	if err != nil || len(files) == 0 {
		t.Fatalf("glob package files: %v (%d files)", err, len(files))
	}
	fset := token.NewFileSet()
	for _, name := range files {
		f, err := parser.ParseFile(fset, name, nil, parser.ImportsOnly)
		if err != nil {
			t.Fatalf("parse %s: %v", name, err)
		}
		for _, imp := range f.Imports {
			path, err := strconv.Unquote(imp.Path.Value)
			if err != nil {
				t.Fatalf("%s: unquote import %s: %v", name, imp.Path.Value, err)
			}
			if !strings.HasPrefix(path, modulePrefix) {
				continue
			}
			if rel := strings.TrimPrefix(path, modulePrefix); !allowedInternal[rel] {
				t.Errorf("%s imports %s; safefs may only depend on %v", name, path, allowedInternal)
			}
		}
	}
}
