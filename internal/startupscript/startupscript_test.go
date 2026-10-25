package startupscript

import (
	"testing"
)

func TestClassifyStartupScriptAndMigration(t *testing.T) {
	shell := ResolveStartupScriptShell("start.ps1", "scripts/start.ps1.tmpl")
	if shell != "ps1" {
		t.Fatalf("expected ps1, got %q", shell)
	}

	currentContent := "# header\n$enabledSidecars = @('backlogit')\n" + ps1DefaultCustomTail + "\n"
	ver := StartupScriptContractVersion
	cls := ClassifyStartupScript("ps1", &currentContent, &ver)
	if cls["status"] != "current" {
		t.Fatalf("expected status current, got %+v", cls)
	}
	if prop := PlanStartupScriptMigration("ps1", "start.ps1", cls); prop != nil {
		t.Fatalf("expected nil migration proposal for current script, got %+v", prop)
	}

	legacyContent := "# legacy\nCOPILOT_HOME redirects the Copilot CLI database\n"
	legacyVer := "0.9.0"
	clsLegacy := ClassifyStartupScript("ps1", &legacyContent, &legacyVer)
	if clsLegacy["status"] != "known-legacy" {
		t.Fatalf("expected status known-legacy, got %+v", clsLegacy)
	}
	prop := PlanStartupScriptMigration("ps1", "start.ps1", clsLegacy)
	if prop == nil || prop["proposal_id"] != "refresh-startup-script-ps1-contract" {
		t.Fatalf("expected upgrade proposal, got %+v", prop)
	}
}
