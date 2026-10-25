// Package telemetry implements the opt-in task telemetry epoch and tool event subsystem.
package telemetry

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

// Defaults for telemetry configuration.
const (
	DefaultTelemetryRelativePath = ".gsd/telemetry/epochs.sqlite3"
	DefaultJSONLRelativeDir      = ".gsd/telemetry/epochs"
	DefaultRetentionDays         = 90
	DefaultMaxLinesPerSegment    = 1000
	DefaultMaxBytesPerSegment    = 5 * 1024 * 1024
)

var (
	truthyEnvValues = map[string]bool{"1": true, "true": true, "yes": true, "on": true}
	falsyEnvValues  = map[string]bool{"0": true, "false": true, "no": true, "off": true}
)

// TelemetryConfig holds resolved configuration for telemetry collection.
type TelemetryConfig struct {
	Enabled                 bool
	DatabasePath            string
	RetentionDays           int
	JSONLOutputDir          string
	JSONLMaxLinesPerSegment int
	JSONLMaxBytesPerSegment int
}

// Validate checks TelemetryConfig invariants.
func (c TelemetryConfig) Validate() error {
	if c.RetentionDays < 1 {
		return fmt.Errorf("retention_days must be >= 1, got %d", c.RetentionDays)
	}
	if c.JSONLMaxLinesPerSegment < 1 {
		return fmt.Errorf("jsonl_max_lines_per_segment must be >= 1, got %d", c.JSONLMaxLinesPerSegment)
	}
	if c.JSONLMaxBytesPerSegment < 512 {
		return fmt.Errorf("jsonl_max_bytes_per_segment must be >= 512, got %d", c.JSONLMaxBytesPerSegment)
	}
	return nil
}

// LoadTelemetryConfig resolves telemetry configuration from workspace profile/manifest and env overrides.
func LoadTelemetryConfig(workspace string, env map[string]string) (TelemetryConfig, error) {
	ws := workspace
	if ws == "" {
		ws, _ = os.Getwd()
	}
	ws, _ = filepath.Abs(ws)
	if env == nil {
		env = make(map[string]string)
		for _, kv := range os.Environ() {
			k, v, _ := strings.Cut(kv, "=")
			env[k] = v
		}
	}

	rawBlock := readYamlTelemetryBlock(ws)
	enabled := false
	if b, ok := rawBlock["enabled"].(bool); ok {
		enabled = b
	}

	dbPath := filepath.Join(ws, filepath.FromSlash(DefaultTelemetryRelativePath))
	if rawDB, ok := rawBlock["database_path"].(string); ok && strings.TrimSpace(rawDB) != "" {
		p := strings.TrimSpace(rawDB)
		if filepath.IsAbs(p) {
			dbPath = p
		} else {
			dbPath = filepath.Join(ws, filepath.FromSlash(p))
		}
	}

	jsonlDir := filepath.Join(ws, filepath.FromSlash(DefaultJSONLRelativeDir))
	if rawJDir, ok := rawBlock["jsonl_output_dir"].(string); ok && strings.TrimSpace(rawJDir) != "" {
		p := strings.TrimSpace(rawJDir)
		if filepath.IsAbs(p) {
			jsonlDir = p
		} else {
			jsonlDir = filepath.Join(ws, filepath.FromSlash(p))
		}
	}

	retentionDays := DefaultRetentionDays
	if v, ok := asPositiveInt(rawBlock["retention_days"]); ok {
		retentionDays = v
	}

	maxLines := DefaultMaxLinesPerSegment
	if v, ok := asPositiveInt(rawBlock["jsonl_max_lines_per_segment"]); ok {
		maxLines = v
	}

	maxBytes := DefaultMaxBytesPerSegment
	if v, ok := asIntAtLeast(rawBlock["jsonl_max_bytes_per_segment"], 512); ok {
		maxBytes = v
	}

	if envFlag := strings.ToLower(strings.TrimSpace(env["GSD_TELEMETRY_ENABLED"])); envFlag != "" {
		if truthyEnvValues[envFlag] {
			enabled = true
		} else if falsyEnvValues[envFlag] {
			enabled = false
		}
	}

	if envDB := strings.TrimSpace(env["GSD_TELEMETRY_DB"]); envDB != "" {
		if filepath.IsAbs(envDB) {
			dbPath = envDB
		} else {
			dbPath = filepath.Join(ws, filepath.FromSlash(envDB))
		}
	}

	if envJDir := strings.TrimSpace(env["GSD_TELEMETRY_JSONL_DIR"]); envJDir != "" {
		if filepath.IsAbs(envJDir) {
			jsonlDir = envJDir
		} else {
			jsonlDir = filepath.Join(ws, filepath.FromSlash(envJDir))
		}
	}

	if envRet := strings.TrimSpace(env["GSD_TELEMETRY_RETENTION_DAYS"]); envRet != "" {
		if parsed, err := strconv.Atoi(envRet); err == nil && parsed >= 1 {
			retentionDays = parsed
		}
	}

	cfg := TelemetryConfig{
		Enabled:                 enabled,
		DatabasePath:            dbPath,
		RetentionDays:           retentionDays,
		JSONLOutputDir:          jsonlDir,
		JSONLMaxLinesPerSegment: maxLines,
		JSONLMaxBytesPerSegment: maxBytes,
	}
	if err := cfg.Validate(); err != nil {
		return TelemetryConfig{}, err
	}
	return cfg, nil
}

func asPositiveInt(v any) (int, bool) {
	return asIntAtLeast(v, 1)
}

func asIntAtLeast(v any, minVal int) (int, bool) {
	switch val := v.(type) {
	case int:
		if val >= minVal {
			return val, true
		}
	case float64:
		if int(val) >= minVal {
			return int(val), true
		}
	}
	return 0, false
}

func readYamlTelemetryBlock(workspace string) map[string]any {
	candidates := []string{
		filepath.Join(workspace, ".gsd", "workspace-profile.yaml"),
		filepath.Join(workspace, ".gsd", "harness-manifest.yaml"),
	}
	for _, p := range candidates {
		raw, err := os.ReadFile(p)
		if err != nil {
			continue
		}
		var doc map[string]any
		if err := yaml.Unmarshal(raw, &doc); err != nil || doc == nil {
			continue
		}
		if tb, ok := doc["telemetry"].(map[string]any); ok {
			return tb
		}
	}
	return map[string]any{}
}
