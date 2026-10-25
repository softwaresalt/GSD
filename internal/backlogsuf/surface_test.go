package backlogsuf

import (
	"testing"
)

func TestCLICommandPathAndRegistryErrors(t *testing.T) {
	p := CLICommandPath("backlogit shipment claim {{shipment_id}} --agent ship", "backlogit")
	if p != "shipment claim" {
		t.Fatalf("unexpected CLICommandPath: %q", p)
	}

	validReg := map[string]any{
		"operations": map[string]any{
			"poll_hook_events": map[string]any{"cli_command": RequiredHookCLICommands["poll_hook_events"]},
			"ack_hook_events":  map[string]any{"cli_command": RequiredHookCLICommands["ack_hook_events"]},
		},
	}
	if errs := RegistryCLISurfaceErrors(validReg, nil); len(errs) != 0 {
		t.Fatalf("expected 0 errors on valid registry, got %v", errs)
	}

	badReg := map[string]any{
		"operations": map[string]any{
			"poll_hook_events": map[string]any{"cli_command": "backlogit wrong poll"},
			"ack_hook_events":  map[string]any{},
		},
	}
	if errs := RegistryCLISurfaceErrors(badReg, nil); len(errs) != 2 {
		t.Fatalf("expected 2 errors on bad registry, got %v", errs)
	}
}

func TestSelectSurfaceAndFallback(t *testing.T) {
	reg := map[string]any{
		"operations": map[string]any{
			"get_task": map[string]any{
				"mcp_tool":    "backlogit_get_item",
				"cli_command": "backlogit get {id}",
			},
		},
	}

	surf, err := SelectSurface(reg, "get_task", []string{"mcp", "cli"})
	if err != nil || surf != "mcp" {
		t.Fatalf("unexpected primary surface: %q, %v", surf, err)
	}

	surfFallback, err := SelectSurface(reg, "get_task", []string{"cli"})
	if err != nil || surfFallback != "cli" {
		t.Fatalf("unexpected fallback surface: %q, %v", surfFallback, err)
	}

	_, err = SelectSurface(reg, "get_task", nil)
	if err == nil {
		t.Fatal("expected ToolUnavailableError when no surface is working")
	}
}

func TestParseHookPollAndAckSequence(t *testing.T) {
	raw := `{"pending_count": 2, "events": [{"seq": 10, "type": "priority"}, {"seq": 15, "type": "nudge"}], "derived_signals": [{"seq": 999}]}`
	events, signals, err := ParseHookPoll(raw)
	if err != nil || len(events) != 2 || len(signals) != 1 {
		t.Fatalf("ParseHookPoll failed: %v, %v, %v", events, signals, err)
	}
	ack := AckSequence(events)
	if ack == nil || *ack != 15 {
		t.Fatalf("expected ack sequence 15, got %v", ack)
	}
}
