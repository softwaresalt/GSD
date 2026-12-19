// Package backlogexec resolves the workspace-owned Backlogit executable.
package backlogexec

import (
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"runtime"
	"strings"

	"github.com/softwaresalt/GSD/internal/safefs"
	"gopkg.in/yaml.v3"
)

// ResolvedBinary describes the resolved executable and its SHA-256 digest.
type ResolvedBinary struct {
	Path   string `json:"path"`
	SHA256 string `json:"sha256"`
}

// ResolveConfiguredWorkspaceBacklogit requires explicit workspace Backlogit
// configuration, then resolves and pins the workspace-owned executable.
func ResolveConfiguredWorkspaceBacklogit(workspace string) (ResolvedBinary, error) {
	_, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "backlog-registry.yaml"), 1<<20)
	if err == nil {
		return ResolveWorkspaceBacklogit(workspace)
	}
	if !os.IsNotExist(err) {
		return ResolvedBinary{}, fmt.Errorf("read close backlog registry: %w", err)
	}
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "config.yaml"), 1<<20)
	if err != nil {
		if os.IsNotExist(err) {
			return ResolvedBinary{}, errors.New("native close requires an explicit workspace Backlogit registry or config")
		}
		return ResolvedBinary{}, fmt.Errorf("read close backlog configuration: %w", err)
	}
	var config struct {
		Backlog struct {
			Tool string `yaml:"tool"`
		} `yaml:"backlog"`
	}
	if err := yaml.Unmarshal(raw, &config); err != nil {
		return ResolvedBinary{}, fmt.Errorf("parse close backlog configuration: %w", err)
	}
	if config.Backlog.Tool != "backlogit" {
		return ResolvedBinary{}, errors.New("native close requires the workspace Backlogit adapter")
	}
	return ResolveWorkspaceBacklogit(workspace)
}

// ResolveWorkspaceBacklogit finds the configured backlogit binary without a
// PATH fallback and pins its digest for the delegated operation.
func ResolveWorkspaceBacklogit(workspace string) (ResolvedBinary, error) {
	raw, _, err := safefs.ReadContainedReviewFile(workspace, filepath.Join(".gsd", "backlog-registry.yaml"), 1<<20)
	var registry struct {
		Tool string `yaml:"tool_name"`
		CLI  struct {
			Binary string `yaml:"binary"`
		} `yaml:"cli"`
	}
	if err == nil {
		if err := yaml.Unmarshal(raw, &registry); err != nil {
			return ResolvedBinary{}, fmt.Errorf("parse backlog registry: %w", err)
		}
		if registry.Tool != "backlogit" {
			return ResolvedBinary{}, errors.New("ship lifecycle commands require a backlogit registry")
		}
	} else if !os.IsNotExist(err) {
		return ResolvedBinary{}, fmt.Errorf("read backlog registry: %w", err)
	}
	binary := strings.TrimSpace(registry.CLI.Binary)
	if binary == "" || binary == "backlogit" {
		binary = filepath.Join(".bin", "backlogit")
		if runtime.GOOS == "windows" {
			binary += ".exe"
		}
	}
	path, err := safefs.ResolveContainedPath(workspace, filepath.FromSlash(strings.ReplaceAll(binary, `\`, "/")))
	if err != nil {
		return ResolvedBinary{}, fmt.Errorf("resolve workspace backlogit: %w", err)
	}
	file, err := os.Open(path)
	if err != nil {
		return ResolvedBinary{}, fmt.Errorf("open workspace backlogit: %w", err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return ResolvedBinary{}, err
	}
	if !info.Mode().IsRegular() {
		return ResolvedBinary{}, errors.New("workspace backlogit must be a regular file")
	}
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return ResolvedBinary{}, fmt.Errorf("hash workspace backlogit: %w", err)
	}
	return ResolvedBinary{Path: path, SHA256: hex.EncodeToString(digest.Sum(nil))}, nil
}
