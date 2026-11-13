package gates

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// ValidateGolangCILintConfig validates the workspace's golangci-lint configuration.
func ValidateGolangCILintConfig(workspaceRoot string) error {
	raw, err := os.ReadFile(filepath.Join(workspaceRoot, ".golangci.yml"))
	if err != nil {
		return fmt.Errorf("read golangci-lint config: %w", err)
	}
	if bytes.Contains(raw, []byte("\r\n")) {
		return errors.New("golangci-lint config contains CRLF")
	}
	decoder := yaml.NewDecoder(bytes.NewReader(raw))
	var document yaml.Node
	if err := decoder.Decode(&document); err != nil {
		return fmt.Errorf("parse golangci-lint config: %w", err)
	}
	var extra yaml.Node
	if err := decoder.Decode(&extra); !errors.Is(err, io.EOF) {
		if err != nil {
			return fmt.Errorf("parse golangci-lint config: %w", err)
		}
		return errors.New("golangci-lint config has multiple YAML documents")
	}
	if len(document.Content) != 1 || document.Content[0].Kind != yaml.MappingNode {
		return errors.New("golangci-lint config must be a mapping")
	}
	var fields map[string]yaml.Node
	if err := document.Decode(&fields); err != nil {
		return fmt.Errorf("decode golangci-lint config: %w", err)
	}
	allowed := map[string]bool{
		"version": true, "run": true, "linters": true, "issues": true,
		"formatters": true, "output": true, "severity": true,
	}
	for key := range fields {
		if !allowed[key] {
			return fmt.Errorf("unsupported golangci-lint top-level key %q", key)
		}
	}
	version, ok := fields["version"]
	if !ok || version.Tag != "!!str" || version.Value != "2" {
		return errors.New("golangci-lint version must be \"2\"")
	}
	var config struct {
		Run struct {
			ModulesDownloadMode string `yaml:"modules-download-mode"`
		} `yaml:"run"`
		Linters struct {
			Exclusions struct {
				Paths []string `yaml:"paths"`
			} `yaml:"exclusions"`
		} `yaml:"linters"`
	}
	if err := document.Decode(&config); err != nil {
		return fmt.Errorf("decode golangci-lint settings: %w", err)
	}
	if config.Run.ModulesDownloadMode != "readonly" {
		return errors.New("golangci-lint modules-download-mode must be readonly")
	}
	for _, path := range config.Linters.Exclusions.Paths {
		if path == "^references/" {
			return nil
		}
	}
	return errors.New("golangci-lint references exclusion is missing")
}
