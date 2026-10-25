// Package startupscript provides startup-script contract detection for tune/verify drift classification.
package startupscript

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// StartupScriptContractVersion is the current startup-script contract version.
const StartupScriptContractVersion = "1.1.0"

var customSectionMarkers = []*regexp.Regexp{
	regexp.MustCompile(`──\s*Claude Code\s*─+`),
	regexp.MustCompile(`──\s*OpenAI Codex\s*/\s*Agents\s*─+`),
	regexp.MustCompile(`──\s*Custom\s*─+`),
}

var ps1DefaultCustomTail = strings.Join([]string{
	"# ── Claude Code ─────────────────────────────────────────────────────────────",
	"# Uncomment to run Claude Code with workspace-local state directories.",
	"# CLAUDE_CONFIG_DIR redirects Claude's config and history to the workspace.",
	"# Verify that your installed version of Claude Code supports this env variable.",
	"#",
	`# $env:CLAUDE_CONFIG_DIR = ".\.claude"`,
	"# claude",
	"",
	"# ── OpenAI Codex / Agents ────────────────────────────────────────────────────",
	"# Uncomment to run Codex with a workspace-local API key file.",
	"#",
	"# $env:OPENAI_API_KEY = (Get-Content .openai-token -Raw).Trim()",
	"# codex",
}, "\n") + "\n"

var shDefaultCustomTail = strings.Join([]string{
	"# ── Claude Code ─────────────────────────────────────────────────────────────",
	"# Uncomment to run Claude Code with workspace-local state directories.",
	"# CLAUDE_CONFIG_DIR redirects Claude's config and history to the workspace.",
	"# Verify that your installed version of Claude Code supports this env variable.",
	"#",
	`# export CLAUDE_CONFIG_DIR="./.claude"`,
	"# claude",
	"",
	"# ── OpenAI Codex / Agents ────────────────────────────────────────────────────",
	"# Uncomment to run Codex with a workspace-local API key file.",
	"#",
	`# export OPENAI_API_KEY="$(cat .openai-token)"`,
	"# codex",
}, "\n") + "\n"

// ContractDef describes a startup script shell contract.
type ContractDef struct {
	ContractName      string
	Template          string
	CurrentVersion    string
	KnownVersions     []string
	CurrentMarker     string
	LegacyMarkers     []string
	DefaultCustomTail string
}

// Contracts maps shell names ("ps1", "sh") to their contract definitions.
var Contracts = map[string]ContractDef{
	"ps1": {
		ContractName:   "startup-script-ps1",
		Template:       "scripts/start.ps1.tmpl",
		CurrentVersion: StartupScriptContractVersion,
		KnownVersions:  []string{"0.9.0", "1.0.0", StartupScriptContractVersion},
		CurrentMarker:  "$enabledSidecars = @(",
		LegacyMarkers: []string{
			"COPILOT_HOME redirects the Copilot CLI database",
			"function Invoke-EngramCommandWithProgress",
			"gsd run --workspace $PSScriptRoot -- @args",
		},
		DefaultCustomTail: ps1DefaultCustomTail,
	},
	"sh": {
		ContractName:   "startup-script-sh",
		Template:       "scripts/start.sh.tmpl",
		CurrentVersion: StartupScriptContractVersion,
		KnownVersions:  []string{"0.9.0", "1.0.0", StartupScriptContractVersion},
		CurrentMarker:  "enabled_sidecars=(",
		LegacyMarkers: []string{
			"COPILOT_HOME redirects the Copilot CLI database",
			`exec gsd run --workspace "$script_dir" -- "$@"`,
		},
		DefaultCustomTail: shDefaultCustomTail,
	},
}

// ResolveStartupScriptShell resolves the startup-script shell ("ps1" or "sh") from template or path, or "".
func ResolveStartupScriptShell(relativePath, template string) string {
	if template != "" {
		for shell, contract := range Contracts {
			if template == contract.Template {
				return shell
			}
		}
	}
	base := strings.ToLower(filepath.Base(relativePath))
	if base == "start.ps1" {
		return "ps1"
	}
	if base == "start.sh" {
		return "sh"
	}
	return ""
}

// ClassifyStartupScript classifies a startup script against the thin-shim contract markers.
// content is nil when the file is missing from the workspace.
func ClassifyStartupScript(shell string, content *string, manifestContractVersion *string) map[string]any {
	contract := Contracts[shell]
	known := make([]string, len(contract.KnownVersions))
	copy(known, contract.KnownVersions)
	var evidence []string

	var manifestVerAny any
	if manifestContractVersion != nil {
		manifestVerAny = *manifestContractVersion
	}

	classification := map[string]any{
		"shell":                     shell,
		"contract_name":             contract.ContractName,
		"current_version":           contract.CurrentVersion,
		"known_versions":            known,
		"manifest_contract_version": manifestVerAny,
	}

	if manifestContractVersion != nil {
		isKnown := false
		for _, kv := range contract.KnownVersions {
			if kv == *manifestContractVersion {
				isKnown = true
				break
			}
		}
		if !isKnown {
			evidence = append(evidence, fmt.Sprintf(
				"Manifest records unknown contract_version '%s'; known versions are %s.",
				*manifestContractVersion, strings.Join(contract.KnownVersions, ", "),
			))
			classification["status"] = "ambiguous"
			classification["evidence"] = evidence
			return classification
		}
	}

	if content == nil {
		evidence = append(evidence, "Installed startup script is missing from the workspace.")
		classification["status"] = "missing"
		classification["evidence"] = evidence
		return classification
	}

	text := *content
	currentMarkerPresent := hasActiveMarker(text, contract.CurrentMarker)
	var legacyHits []string
	for _, marker := range contract.LegacyMarkers {
		if strings.Contains(text, marker) {
			legacyHits = append(legacyHits, marker)
		}
	}

	if currentMarkerPresent && len(legacyHits) == 0 {
		_, tail := findCustomTail(text)
		evidence = append(evidence, "Matched current delegation marker: "+contract.CurrentMarker)
		if tail != "" {
			if strings.TrimRight(tail, " \t\r\n") == strings.TrimRight(contract.DefaultCustomTail, " \t\r\n") {
				evidence = append(evidence, "Supported custom-section scaffold matches the current default tail.")
				classification["status"] = "current"
			} else {
				evidence = append(evidence, "Detected preserved custom-section tail after the current delegation block.")
				classification["status"] = "customized"
				classification["custom_sections"] = summarizeCustomTail(tail)
			}
		} else {
			evidence = append(evidence, "No supported custom-section tail was present after the current delegation block.")
			classification["status"] = "current"
		}
		classification["evidence"] = evidence
		return classification
	}

	if len(legacyHits) > 0 && !currentMarkerPresent {
		evidence = append(evidence, "Matched legacy startup-script marker(s): "+strings.Join(legacyHits, ", "))
		evidence = append(evidence, "Current thin-shim delegation marker was not found.")
		classification["status"] = "known-legacy"
		_, tail := findCustomTail(text)
		if strings.TrimSpace(tail) != "" {
			evidence = append(evidence, "Detected a preserved custom-section tail in the legacy script; it must be extracted and reattached (not discarded) when this script is refreshed to the current contract.")
			classification["custom_sections"] = summarizeCustomTail(tail)
		}
		classification["evidence"] = evidence
		return classification
	}

	if currentMarkerPresent && len(legacyHits) > 0 {
		evidence = append(evidence, "Matched current delegation marker: "+contract.CurrentMarker)
		evidence = append(evidence, "Matched legacy startup-script marker(s): "+strings.Join(legacyHits, ", "))
		classification["status"] = "ambiguous"
		classification["evidence"] = evidence
		return classification
	}

	evidence = append(evidence, "No recognized current or legacy startup-script markers were found.")
	classification["status"] = "ambiguous"
	classification["evidence"] = evidence
	return classification
}

// PlanStartupScriptMigration builds a deterministic migration proposal from a startup-script classification.
func PlanStartupScriptMigration(shell, relativePath string, classification map[string]any) map[string]any {
	status, _ := classification["status"].(string)
	if status == "current" {
		return nil
	}
	contract := Contracts[shell]
	proposalIDs := map[string]string{
		"missing":      fmt.Sprintf("generate-startup-script-%s", shell),
		"known-legacy": fmt.Sprintf("refresh-startup-script-%s-contract", shell),
		"customized":   fmt.Sprintf("refresh-customized-startup-script-%s-contract", shell),
		"ambiguous":    fmt.Sprintf("review-startup-script-%s-contract", shell),
	}
	summaries := map[string]string{
		"missing":      fmt.Sprintf("Generate missing %s from the current thin-shim startup-script contract.", relativePath),
		"known-legacy": fmt.Sprintf("Refresh legacy %s to the current thin-shim startup-script contract.", relativePath),
		"customized":   fmt.Sprintf("Refresh %s to the current thin-shim startup-script contract while preserving supported custom sections.", relativePath),
		"ambiguous":    fmt.Sprintf("Review %s manually before changing its startup-script contract.", relativePath),
	}
	actions := map[string]string{
		"missing":      "Generate the script from the current template, then record the accepted contract version and checksum in the manifest.",
		"known-legacy": "Back up the installed script under the target workspace's dated gsd backup area before refresh, refresh it from the current template, and update manifest contract/checksum metadata only after the accepted refresh lands.",
		"customized":   "Back up the installed script under the target workspace's dated gsd backup area before refresh, refresh the core delegation block from the current template, deterministically reattach the preserved supported custom section(s) by re-reading them from the original installed script (never from this proposal's summary metadata), and update manifest contract/checksum metadata only after the accepted refresh lands.",
		"ambiguous":    "Do not auto-apply. Surface the script for operator review and choose a manual migration or regeneration path.",
	}

	severity := "degrading"
	if status == "missing" {
		severity = "breaking"
	}
	evList, _ := classification["evidence"].([]string)
	evCopy := make([]string, len(evList))
	copy(evCopy, evList)

	proposal := map[string]any{
		"proposal_id":   proposalIDs[status],
		"contract":      contract.ContractName,
		"path":          relativePath,
		"to_version":    contract.CurrentVersion,
		"status":        status,
		"severity":      severity,
		"summary":       summaries[status],
		"action":        actions[status],
		"manual_review": status == "ambiguous",
		"evidence":      evCopy,
	}
	if cs, ok := classification["custom_sections"]; ok && cs != nil {
		proposal["custom_sections"] = cs
		if status == "known-legacy" {
			proposal["action"] = "Back up the installed script under the target workspace's dated gsd backup area before refresh, refresh the core delegation block from the current template, deterministically reattach the preserved supported custom section(s) by re-reading them from the original installed legacy script (never from this proposal's summary metadata), and update manifest contract/checksum metadata only after the accepted refresh lands."
		}
	}
	return proposal
}

func summarizeCustomTail(tail string) map[string]any {
	encoded := []byte(tail)
	sum := sha256.Sum256(encoded)
	lines := splitLines(tail)
	return map[string]any{
		"sha256":      hex.EncodeToString(sum[:]),
		"byte_length": len(encoded),
		"line_count":  len(lines),
	}
}

func hasActiveMarker(content, marker string) bool {
	for _, line := range splitLines(content) {
		if strings.Contains(line, marker) && !strings.HasPrefix(strings.TrimSpace(line), "#") {
			return true
		}
	}
	return false
}

func findCustomTail(content string) (string, string) {
	offset := 0
	for _, line := range splitLinesKeepEnds(content) {
		for _, pat := range customSectionMarkers {
			if pat.MatchString(line) {
				return content[:offset], content[offset:]
			}
		}
		offset += len(line)
	}
	return content, ""
}

func splitLines(s string) []string {
	if s == "" {
		return nil
	}
	norm := strings.ReplaceAll(s, "\r\n", "\n")
	norm = strings.TrimSuffix(norm, "\n")
	return strings.Split(norm, "\n")
}

func splitLinesKeepEnds(s string) []string {
	var lines []string
	start := 0
	for i := 0; i < len(s); i++ {
		if s[i] == '\n' {
			lines = append(lines, s[start:i+1])
			start = i + 1
		}
	}
	if start < len(s) {
		lines = append(lines, s[start:])
	}
	return lines
}
