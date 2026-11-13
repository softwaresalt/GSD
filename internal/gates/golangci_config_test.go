package gates

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestGolangCILintConfig_V2SchemaAndReferencesExclusion(t *testing.T) {
	const marker = "231.006-T:TestGolangCILintConfig_V2SchemaAndReferencesExclusion"
	root, err := filepath.Abs(filepath.Join("..", ".."))
	if err != nil {
		t.Fatal(err)
	}
	if err := ValidateGolangCILintConfig(root); err != nil {
		t.Fatalf("%s: repository config: %v", marker, err)
	}

	valid := "version: \"2\"\nrun:\n  modules-download-mode: readonly\nlinters:\n  exclusions:\n    paths:\n      - \"^references/\"\n"
	for _, tc := range []struct {
		name    string
		content string
		missing bool
		valid   bool
	}{
		{name: "valid", content: valid, valid: true},
		{name: "missing", missing: true},
		{name: "crlf", content: strings.ReplaceAll(valid, "\n", "\r\n")},
		{name: "invalid yaml", content: "version: ["},
		{name: "unknown top level", content: valid + "unknown: true\n"},
		{name: "wrong version", content: strings.Replace(valid, "\"2\"", "\"1\"", 1)},
		{name: "wrong download mode", content: strings.Replace(valid, "readonly", "mod", 1)},
		{name: "missing exclusion", content: strings.Replace(valid, "^references/", "^other/", 1)},
	} {
		t.Run(tc.name, func(t *testing.T) {
			dir := t.TempDir()
			if !tc.missing {
				if err := os.WriteFile(filepath.Join(dir, ".golangci.yml"), []byte(tc.content), 0600); err != nil {
					t.Fatal(err)
				}
			}
			err := ValidateGolangCILintConfig(dir)
			if (err == nil) != tc.valid {
				t.Fatalf("%s: valid=%t, error=%v", marker, tc.valid, err)
			}
		})
	}
}
