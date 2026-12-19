package procexec

import (
	"go/parser"
	"go/token"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
)

// TestImportsStayBelowDomainPackages pins the dependency direction of the
// process executor: it may import only the standard library, x/sys, and the
// filesystem substrate. It must never depend on ops or any other domain package.
func TestImportsStayBelowDomainPackages(t *testing.T) {
	const modulePrefix = "github.com/softwaresalt/GSD/"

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
			if strings.HasPrefix(path, modulePrefix) && path != modulePrefix+"internal/safefs" {
				t.Errorf("%s imports %s; procexec may depend only on internal/safefs within the module", name, path)
			}
			if strings.Contains(strings.SplitN(path, "/", 2)[0], ".") &&
				!strings.HasPrefix(path, "golang.org/x/sys/") &&
				!strings.HasPrefix(path, modulePrefix) {
				t.Errorf("%s imports %s; procexec may depend only on the standard library and golang.org/x/sys externally", name, path)
			}
		}
	}
}
