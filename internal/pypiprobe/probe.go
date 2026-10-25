// Package pypiprobe implements the pre-publish PyPI version probe (build_support/pypi_probe.py).
package pypiprobe

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"time"
)

// Constants for PyPI version probing.
const (
	DefaultPyPIJSONURLTemplate = "https://pypi.org/pypi/%s/%s/json"
	DefaultTimeoutSeconds      = 15
	DefaultMaxRetries          = 3
)

// ProbeVerdict is the structured outcome of probing PyPI for a package version.
type ProbeVerdict struct {
	Package       string `json:"package"`
	Version       string `json:"version"`
	Status        string `json:"status"` // "available", "already_published", "error"
	HTTPStatus    int    `json:"http_status"`
	ShouldPublish bool   `json:"should_publish"`
	ExitCode      int    `json:"exit_code"`
	Message       string `json:"message"`
	Attempts      int    `json:"attempts"`
}

// ClassifyHTTPStatus classifies an HTTP status code from the PyPI JSON API:
// 404 -> ("available", true, 0)
// 200 -> ("already_published", false, 0)
// 5xx/429 -> ("retryable_error", false, 2)
// other -> ("fatal_error", false, 2)
func ClassifyHTTPStatus(httpStatus int) (string, bool, int) {
	switch {
	case httpStatus == 404:
		return "available", true, 0
	case httpStatus == 200:
		return "already_published", false, 0
	case httpStatus == 429 || (httpStatus >= 500 && httpStatus < 600):
		return "retryable_error", false, 2
	default:
		return "fatal_error", false, 2
	}
}

var pyprojectVersionRe = regexp.MustCompile(`(?m)^\s*version\s*=\s*"([^"]+)"`)
var pyprojectNameRe = regexp.MustCompile(`(?m)^\s*name\s*=\s*"([^"]+)"`)

// ExtractPyprojectMetadata extracts (name, version) from a pyproject.toml file.
func ExtractPyprojectMetadata(pyprojectPath string) (string, string, error) {
	raw, err := os.ReadFile(pyprojectPath)
	if err != nil {
		return "", "", err
	}
	text := string(raw)
	nm := pyprojectNameRe.FindStringSubmatch(text)
	vm := pyprojectVersionRe.FindStringSubmatch(text)
	if nm == nil || vm == nil {
		return "", "", fmt.Errorf("missing name or version in %s", pyprojectPath)
	}
	return strings.TrimSpace(nm[1]), strings.TrimSpace(vm[1]), nil
}

// HTTPGetFunc is an injectable seam for HTTP GET requests.
var HTTPGetFunc = func(url string, timeout time.Duration) (int, []byte, error) {
	client := &http.Client{Timeout: timeout}
	req, err := http.NewRequest(http.MethodGet, url, nil)
	if err != nil {
		return 0, nil, err
	}
	req.Header.Set("Accept", "application/json")
	req.Header.Set("User-Agent", "gsd-pypi-probe/1.0")
	resp, err := client.Do(req)
	if err != nil {
		return 0, nil, err
	}
	defer func() { _ = resp.Body.Close() }()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 64*1024))
	return resp.StatusCode, body, nil
}

// ProbePackageVersion probes PyPI for packageName@version with bounded retries.
func ProbePackageVersion(packageName, version string, maxRetries int, timeout time.Duration) ProbeVerdict {
	if strings.TrimSpace(packageName) == "" || strings.TrimSpace(version) == "" {
		return ProbeVerdict{
			Package:       packageName,
			Version:       version,
			Status:        "error",
			ShouldPublish: false,
			ExitCode:      2,
			Message:       "package name and version must be non-empty",
		}
	}
	if maxRetries < 1 {
		maxRetries = DefaultMaxRetries
	}
	if timeout <= 0 {
		timeout = DefaultTimeoutSeconds * time.Second
	}
	url := fmt.Sprintf(DefaultPyPIJSONURLTemplate, packageName, version)

	var lastStatus int
	var lastErr error
	for attempt := 1; attempt <= maxRetries; attempt++ {
		code, _, err := HTTPGetFunc(url, timeout)
		if err != nil {
			lastErr = err
			continue
		}
		lastStatus = code
		statusClass, shouldPub, exitCode := ClassifyHTTPStatus(code)
		if statusClass == "available" {
			return ProbeVerdict{
				Package:       packageName,
				Version:       version,
				Status:        "available",
				HTTPStatus:    code,
				ShouldPublish: shouldPub,
				ExitCode:      exitCode,
				Message:       fmt.Sprintf("%s==%s is not yet published on PyPI (HTTP 404); ready to publish.", packageName, version),
				Attempts:      attempt,
			}
		}
		if statusClass == "already_published" {
			return ProbeVerdict{
				Package:       packageName,
				Version:       version,
				Status:        "already_published",
				HTTPStatus:    code,
				ShouldPublish: shouldPub,
				ExitCode:      exitCode,
				Message:       fmt.Sprintf("%s==%s is already published on PyPI (HTTP 200); skipping publish.", packageName, version),
				Attempts:      attempt,
			}
		}
		if statusClass == "fatal_error" {
			return ProbeVerdict{
				Package:       packageName,
				Version:       version,
				Status:        "error",
				HTTPStatus:    code,
				ShouldPublish: false,
				ExitCode:      2,
				Message:       fmt.Sprintf("Unexpected HTTP %d when probing %s", code, url),
				Attempts:      attempt,
			}
		}
	}

	errMsg := fmt.Sprintf("Retryable HTTP %d persisted after %d attempts", lastStatus, maxRetries)
	if lastErr != nil {
		errMsg = fmt.Sprintf("Network error after %d attempts: %v", maxRetries, lastErr)
	}
	return ProbeVerdict{
		Package:       packageName,
		Version:       version,
		Status:        "error",
		HTTPStatus:    lastStatus,
		ShouldPublish: false,
		ExitCode:      2,
		Message:       errMsg,
		Attempts:      maxRetries,
	}
}

// WriteGitHubOutput writes `should_publish=true|false` and `version=<v>` to GITHUB_OUTPUT if path is non-empty.
func WriteGitHubOutput(verdict ProbeVerdict, githubOutputPath string) error {
	if githubOutputPath == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(githubOutputPath), 0o755); err != nil {
		return err
	}
	f, err := os.OpenFile(githubOutputPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer func() { _ = f.Close() }()
	sp := "false"
	if verdict.ShouldPublish {
		sp = "true"
	}
	_, err = fmt.Fprintf(f, "should_publish=%s\nversion=%s\nstatus=%s\n", sp, verdict.Version, verdict.Status)
	return err
}

// FormatJSON formats ProbeVerdict as indented JSON.
func (v ProbeVerdict) FormatJSON() string {
	b, _ := json.MarshalIndent(v, "", "  ")
	return string(b) + "\n"
}
