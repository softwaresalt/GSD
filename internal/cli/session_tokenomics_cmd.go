package cli

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"strconv"
	"strings"

	"github.com/softwaresalt/GSD/internal/gates"
	"github.com/softwaresalt/GSD/internal/session"
	"github.com/softwaresalt/GSD/internal/tokenomics"
	"github.com/softwaresalt/GSD/internal/toon"
)

const SessionUsage = `gsd session — workspace-locked shipment session leases

Usage:
  gsd session acquire --shipment <id> --session-id <sid> [--role ship|stage]
    [--pr-mode combined|split] [--pid <int>] [--workspace <path>] [--json]
    [--format toon|json|text]
  gsd session resume --shipment <id> --session-id <new_sid> --checkpoint <filename>
    [--role ship|stage] [--confirm-owner-dead] [--pid <int>]
    [--workspace <path>] [--json] [--format toon|json|text]
  gsd session verify --shipment <id> --session-id <sid> [--workspace <path>]
    [--json] [--format toon|json|text]
  gsd session status [--shipment <id>] [--workspace <path>] [--json]
    [--format toon|json|text]
  gsd session record-usage --shipment <id> --session-id <sid>
    --evidence-class exact|approximate --input-tokens <n> --output-tokens <n>
    [--cache-read-tokens <n>] [--turns <n>] [--ai-cost <float>] [--workspace <path>]
    [--json] [--format toon|json|text]
  gsd session release --shipment <id> --session-id <sid>
    [--merge-sha <sha> | --anchor-sha <sha>] [--evidence-class exact|approximate|unavailable]
    [--input-tokens <n>] [--cache-read-tokens <n>] [--output-tokens <n>]
    [--turns <n>] [--ai-cost <float>] [--workspace <path>] [--json]
    [--format toon|json|text]
  gsd session brief --shipment <id> [--resume] [--workspace <path>] [--json]
    [--format toon|json|raw]
  gsd session capability-health [--phase <id>] [--index-token <token>] [--header]
    [--workspace <path>] [--json] [--format toon|json|text]

Direct acquisition supports Stage only; Ship must use gsd ship start for File Budget admission.
`

const TokenomicsUsage = `gsd tokenomics — producer-backed token accounting and test-duration export

Usage:
  gsd tokenomics [--shipment <id>] [--since <iso-date>]
    [--export-durations-tsv [<path>]] [--workspace <path>] [--json]
    [--format toon|table|json|text]
`

type commandFlags struct {
	values map[string]string
	bools  map[string]bool
	seen   map[string]bool
	format OutputFormat
	json   bool
}

func runSession(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 || hasHelpFlag(args) {
		write(stdout, SessionUsage)
		return 0
	}
	subcommand := args[0]
	run := map[string]func([]string, io.Writer, io.Writer) int{
		"acquire":           runSessionAcquire,
		"resume":            runSessionResume,
		"verify":            runSessionVerify,
		"status":            runSessionStatus,
		"record-usage":      runSessionRecordUsage,
		"release":           runSessionRelease,
		"brief":             runSessionBrief,
		"capability-health": runSessionCapabilityHealth,
	}[subcommand]
	if run == nil {
		writef(stderr, "gsd session: unknown subcommand %q\n", subcommand)
		write(stderr, SessionUsage)
		return 2
	}
	return run(args[1:], stdout, stderr)
}

func parseCommandFlags(args []string, valueFlags, boolFlags map[string]bool, defaultFormat OutputFormat) (commandFlags, error) {
	format, rest, err := parseExtendedOutputFormat(args)
	if err != nil {
		return commandFlags{}, err
	}
	flags := commandFlags{
		values: make(map[string]string),
		bools:  make(map[string]bool),
		seen:   make(map[string]bool),
		format: format,
	}
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		name, inline, hasInline := strings.Cut(arg, "=")
		if arg == "--json" {
			if flags.json {
				return flags, fmt.Errorf("duplicate argument --json")
			}
			flags.json = true
			continue
		}
		if hasInline && (valueFlags[name] || boolFlags[name]) {
			arg = name
		}
		if boolFlags[arg] {
			if hasInline {
				return flags, fmt.Errorf("%s does not take a value", arg)
			}
			if flags.seen[arg] {
				return flags, fmt.Errorf("duplicate argument %s", arg)
			}
			flags.seen[arg] = true
			flags.bools[arg] = true
			continue
		}
		if valueFlags[arg] {
			if flags.seen[arg] {
				return flags, fmt.Errorf("duplicate argument %s", arg)
			}
			flags.seen[arg] = true
			value := inline
			if !hasInline {
				if i+1 >= len(rest) || strings.HasPrefix(rest[i+1], "--") {
					return flags, fmt.Errorf("missing value for %s", arg)
				}
				i++
				value = rest[i]
			}
			if value == "" {
				return flags, fmt.Errorf("%s requires a non-empty value", arg)
			}
			flags.values[arg] = value
			continue
		}
		return flags, fmt.Errorf("unknown argument %q", arg)
	}
	if flags.json && flags.format == FormatUnset {
		flags.format = FormatJSON
	}
	if flags.format == FormatUnset {
		flags.format = defaultFormat
	}
	return flags, nil
}

func (flags commandFlags) workspace() string {
	if workspace := flags.values["--workspace"]; workspace != "" {
		return workspace
	}
	return "."
}

func requireCommandFlags(flags commandFlags, names ...string) error {
	for _, name := range names {
		if flags.values[name] == "" {
			return fmt.Errorf("%s is required", name)
		}
	}
	return nil
}

func allowCommandFormats(flags commandFlags, allowed ...OutputFormat) error {
	for _, format := range allowed {
		if flags.format == format {
			return nil
		}
	}
	return fmt.Errorf("--format %s is not supported by this subcommand", outputFormatName(flags.format))
}

func parseNonNegativeInt(flags commandFlags, name string) (int, error) {
	raw := flags.values[name]
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("%s must be a non-negative integer", name)
	}
	return value, nil
}

func parsePositivePID(flags commandFlags) (int, error) {
	raw := flags.values["--pid"]
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.Atoi(raw)
	if err != nil || value <= 1 {
		return 0, fmt.Errorf("--pid must be an integer greater than one")
	}
	return value, nil
}

func parseAICCost(flags commandFlags) (float64, error) {
	raw := flags.values["--ai-cost"]
	if raw == "" {
		raw = flags.values["--aic-cost"]
	}
	if raw == "" {
		return 0, nil
	}
	value, err := strconv.ParseFloat(raw, 64)
	if err != nil || value < 0 {
		return 0, fmt.Errorf("--ai-cost must be a non-negative number")
	}
	return value, nil
}

func runSessionAcquire(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{"--shipment": true, "--session-id": true, "--role": true, "--pr-mode": true, "--pid": true, "--workspace": true},
		map[string]bool{}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := requireCommandFlags(flags, "--shipment", "--session-id"); err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	if role := flags.values["--role"]; role == "" || role == "ship" {
		writeln(stderr, "direct Ship session acquisition is refused; use gsd ship start for File Budget admission")
		return 1
	}
	pid, err := parsePositivePID(flags)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	prMode := flags.values["--pr-mode"]
	if flags.values["--role"] == "stage" && prMode == "" {
		prMode, err = gates.ResolveWorkflowPRMode(flags.workspace(), "")
		if err != nil {
			return sessionOperationError(err, stderr)
		}
	}
	lease, err := session.Acquire(context.Background(), flags.workspace(), session.AcquireOptions{
		ShipmentID: flags.values["--shipment"],
		SessionID:  flags.values["--session-id"],
		Role:       session.SessionRole(flags.values["--role"]),
		PRMode:     prMode,
		PID:        pid,
	})
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	return writeSessionOutput(flags.format, lease, sessionLeaseText(lease), "", stdout, stderr)
}

func runSessionResume(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{"--shipment": true, "--session-id": true, "--checkpoint": true, "--role": true, "--pid": true, "--workspace": true, "--pr-mode": true},
		map[string]bool{"--confirm-owner-dead": true}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := requireCommandFlags(flags, "--shipment", "--session-id", "--checkpoint"); err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	pid, err := parsePositivePID(flags)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	lease, err := session.Resume(context.Background(), flags.workspace(), session.ResumeOptions{
		ShipmentID:       flags.values["--shipment"],
		SessionID:        flags.values["--session-id"],
		Checkpoint:       flags.values["--checkpoint"],
		Role:             session.SessionRole(flags.values["--role"]),
		ConfirmOwnerDead: flags.bools["--confirm-owner-dead"],
		PID:              pid,
		PRMode:           flags.values["--pr-mode"],
	})
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	return writeSessionOutput(flags.format, lease, sessionLeaseText(lease), "", stdout, stderr)
}

func runSessionVerify(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{"--shipment": true, "--session-id": true, "--workspace": true},
		map[string]bool{}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := requireCommandFlags(flags, "--shipment", "--session-id"); err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	lease, err := session.Verify(context.Background(), flags.workspace(), session.VerifyOptions{
		ShipmentID: flags.values["--shipment"], SessionID: flags.values["--session-id"],
	})
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	return writeSessionOutput(flags.format, lease, sessionLeaseText(lease), "", stdout, stderr)
}

func runSessionStatus(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{"--shipment": true, "--workspace": true},
		map[string]bool{}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	var result any
	var text string
	if flags.values["--shipment"] != "" {
		lease, statusErr := session.Status(context.Background(), flags.workspace(), flags.values["--shipment"])
		if statusErr != nil {
			return sessionOperationError(statusErr, stderr)
		}
		result = lease
		text = sessionLeaseText(lease)
	} else {
		leases, listErr := session.ListSessions(context.Background(), flags.workspace())
		if listErr != nil {
			return sessionOperationError(listErr, stderr)
		}
		result = leases
		var builder strings.Builder
		for i := range leases {
			builder.WriteString(sessionLeaseText(&leases[i]))
		}
		text = builder.String()
	}
	return writeSessionOutput(flags.format, result, text, "", stdout, stderr)
}

func runSessionRecordUsage(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{
			"--shipment": true, "--session-id": true, "--evidence-class": true,
			"--input-tokens": true, "--cache-read-tokens": true, "--output-tokens": true,
			"--turns": true, "--ai-cost": true, "--aic-cost": true, "--workspace": true,
		},
		map[string]bool{}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := requireCommandFlags(flags, "--shipment", "--session-id", "--evidence-class", "--input-tokens", "--output-tokens"); err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	if flags.values["--evidence-class"] != session.EvidenceExact && flags.values["--evidence-class"] != session.EvidenceApproximate {
		return sessionUsageError(fmt.Errorf("--evidence-class must be exact or approximate"), stderr)
	}
	usage, err := parseSessionUsage(flags)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	lease, err := session.RecordUsage(context.Background(), flags.workspace(), session.RecordUsageOptions{
		ShipmentID: flags.values["--shipment"], SessionID: flags.values["--session-id"], Usage: usage,
	})
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	return writeSessionOutput(flags.format, lease, sessionLeaseText(lease), "", stdout, stderr)
}

func runSessionRelease(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{
			"--shipment": true, "--session-id": true, "--merge-sha": true, "--anchor-sha": true,
			"--evidence-class": true, "--input-tokens": true, "--cache-read-tokens": true,
			"--output-tokens": true, "--turns": true, "--ai-cost": true, "--aic-cost": true,
			"--workspace": true,
		},
		map[string]bool{}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := requireCommandFlags(flags, "--shipment", "--session-id"); err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	usage, err := parseSessionUsage(flags)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	usageFlags := []string{"--evidence-class", "--input-tokens", "--cache-read-tokens", "--output-tokens", "--turns", "--ai-cost", "--aic-cost"}
	usageSupplied := anyCommandFlagSeen(flags, usageFlags...)
	options := session.ReleaseOptions{
		ShipmentID: flags.values["--shipment"], SessionID: flags.values["--session-id"],
		MergeSHA: flags.values["--merge-sha"], AnchorSHA: flags.values["--anchor-sha"],
	}
	if usageSupplied {
		if usage.EvidenceClass == "" {
			usage.EvidenceClass = session.EvidenceUnavailable
		}
		options.Usage = &usage
	}
	lease, err := session.Release(context.Background(), flags.workspace(), options)
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	return writeSessionOutput(flags.format, lease, sessionLeaseText(lease), "", stdout, stderr)
}

func runSessionBrief(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{"--shipment": true, "--workspace": true},
		map[string]bool{"--resume": true}, FormatRaw)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := requireCommandFlags(flags, "--shipment"); err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatRaw); err != nil {
		return sessionUsageError(err, stderr)
	}
	if flags.bools["--resume"] {
		result := session.BriefResult{Path: ".gsd/runtime/shipment-brief.md", Skipped: true}
		return writeSessionOutput(flags.format, result, "", "", stdout, stderr)
	}
	result, err := session.EmitShipmentBrief(context.Background(), flags.workspace(), session.EmitBriefOptions{
		ShipmentID: flags.values["--shipment"],
	})
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	return writeSessionOutput(flags.format, result, "", result.Content, stdout, stderr)
}

func runSessionCapabilityHealth(args []string, stdout, stderr io.Writer) int {
	flags, err := parseCommandFlags(args,
		map[string]bool{"--phase": true, "--index-token": true, "--workspace": true},
		map[string]bool{"--header": true}, FormatText)
	if err != nil {
		return sessionUsageError(err, stderr)
	}
	if err := allowCommandFormats(flags, FormatTOON, FormatJSON, FormatText); err != nil {
		return sessionUsageError(err, stderr)
	}
	health, err := session.ProjectCapabilityHealth(context.Background(), flags.workspace(), session.CapabilityHealthOptions{
		Phase: flags.values["--phase"], IndexFreshnessToken: flags.values["--index-token"],
	})
	if err != nil {
		return sessionOperationError(err, stderr)
	}
	if flags.bools["--header"] {
		writeln(stdout, health.Header())
		return 0
	}
	return writeSessionOutput(flags.format, health, health.Header()+"\n", "", stdout, stderr)
}

func parseSessionUsage(flags commandFlags) (session.SessionUsage, error) {
	input, err := parseNonNegativeInt(flags, "--input-tokens")
	if err != nil {
		return session.SessionUsage{}, err
	}
	cacheRead, err := parseNonNegativeInt(flags, "--cache-read-tokens")
	if err != nil {
		return session.SessionUsage{}, err
	}
	output, err := parseNonNegativeInt(flags, "--output-tokens")
	if err != nil {
		return session.SessionUsage{}, err
	}
	turns, err := parseNonNegativeInt(flags, "--turns")
	if err != nil {
		return session.SessionUsage{}, err
	}
	cost, err := parseAICCost(flags)
	if err != nil {
		return session.SessionUsage{}, err
	}
	return session.SessionUsage{
		InputTokens: input, CacheReadTokens: cacheRead, OutputTokens: output,
		Turns: turns, AICCost: cost, EvidenceClass: flags.values["--evidence-class"],
	}, nil
}

func anyCommandFlagSeen(flags commandFlags, names ...string) bool {
	for _, name := range names {
		if flags.seen[name] {
			return true
		}
	}
	return false
}

func sessionLeaseText(lease *session.Lease) string {
	if lease == nil {
		return ""
	}
	return fmt.Sprintf("shipment=%s session_id=%s role=%s attempt=%d status=%s phase=%s\n",
		lease.ShipmentID, lease.SessionID, lease.Role, lease.Attempt, lease.Status, lease.Phase)
}

func sessionUsageError(err error, stderr io.Writer) int {
	writef(stderr, "gsd session: %v\n", err)
	return 2
}

func sessionOperationError(err error, stderr io.Writer) int {
	writef(stderr, "gsd session: %v\n", err)
	return 1
}

func writeSessionOutput(format OutputFormat, value any, text, raw string, stdout, stderr io.Writer) int {
	jsonBytes, err := json.Marshal(value)
	if err != nil {
		writef(stderr, "gsd: encode output: %v\n", err)
		return 1
	}
	switch format {
	case FormatJSON:
		jsonBytes = append(jsonBytes, '\n')
		_, err = stdout.Write(jsonBytes)
	case FormatTOON:
		var projected []byte
		projected, _, err = toon.EncodeJSONBytesAdaptive(jsonBytes)
		if err == nil {
			projected = append(projected, '\n')
			_, err = stdout.Write(projected)
		}
	case FormatRaw:
		_, err = io.WriteString(stdout, raw)
	default:
		_, err = io.WriteString(stdout, text)
	}
	if err != nil {
		writef(stderr, "gsd: write output: %v\n", err)
		return 1
	}
	return 0
}

type tokenomicsCLIResult struct {
	tokenomics.TokenomicsReport
	DurationExport *tokenomics.DurationExport `json:"duration_export,omitempty"`
}

func runTokenomics(args []string, stdout, stderr io.Writer) int {
	if hasHelpFlag(args) {
		write(stdout, TokenomicsUsage)
		return 0
	}
	format, rest, err := parseExtendedOutputFormat(args)
	if err != nil {
		writef(stderr, "gsd tokenomics: %v\n", err)
		return 2
	}
	jsonFlag, exportDurations, exportPath := false, false, ""
	workspace, shipment, since := ".", "", ""
	seen := map[string]bool{}
	for i := 0; i < len(rest); i++ {
		arg := rest[i]
		name, inline, hasInline := strings.Cut(arg, "=")
		switch name {
		case "--json":
			if hasInline || jsonFlag {
				writef(stderr, "gsd tokenomics: invalid or duplicate --json\n")
				return 2
			}
			jsonFlag = true
		case "--workspace", "--shipment", "--since":
			if seen[name] {
				writef(stderr, "gsd tokenomics: duplicate %s\n", name)
				return 2
			}
			seen[name] = true
			value := inline
			if !hasInline {
				if i+1 >= len(rest) || strings.HasPrefix(rest[i+1], "--") {
					writef(stderr, "gsd tokenomics: missing value for %s\n", name)
					return 2
				}
				i++
				value = rest[i]
			}
			switch name {
			case "--workspace":
				workspace = value
			case "--shipment":
				shipment = value
			case "--since":
				since = value
			}
		case "--export-durations-tsv":
			if exportDurations {
				write(stderr, "gsd tokenomics: duplicate --export-durations-tsv\n")
				return 2
			}
			exportDurations = true
			if hasInline {
				exportPath = inline
			} else if i+1 < len(rest) && !strings.HasPrefix(rest[i+1], "--") {
				i++
				exportPath = rest[i]
			}
		default:
			writef(stderr, "gsd tokenomics: unknown argument %q\n", arg)
			return 2
		}
	}
	if jsonFlag && format == FormatUnset {
		format = FormatJSON
	}
	if format == FormatUnset {
		format = FormatText
	}
	switch format {
	case FormatTOON, FormatTable, FormatJSON, FormatText:
	default:
		writef(stderr, "gsd tokenomics: --format %s is not supported\n", outputFormatName(format))
		return 2
	}
	report, err := tokenomics.BuildReport(context.Background(), tokenomics.ReportOptions{
		Workspace: workspace, ShipmentID: shipment, Since: since,
	})
	if err != nil {
		writef(stderr, "gsd tokenomics: %v\n", err)
		return 1
	}
	result := tokenomicsCLIResult{TokenomicsReport: report}
	if exportDurations {
		export, exportErr := tokenomics.ExportDurationTSV(context.Background(), workspace, exportPath)
		if exportErr != nil {
			writef(stderr, "gsd tokenomics: %v\n", exportErr)
			return 1
		}
		result.DurationExport = &export
	}
	return writeTokenomicsOutput(format, result, stdout, stderr)
}

func writeTokenomicsOutput(format OutputFormat, result tokenomicsCLIResult, stdout, stderr io.Writer) int {
	raw, err := json.Marshal(result)
	if err != nil {
		writef(stderr, "gsd tokenomics: encode output: %v\n", err)
		return 1
	}
	switch format {
	case FormatJSON:
		raw = append(raw, '\n')
		_, err = stdout.Write(raw)
	case FormatTOON:
		var projected []byte
		projected, _, err = toon.EncodeJSONBytesAdaptive(raw)
		if err == nil {
			projected = append(projected, '\n')
			_, err = stdout.Write(projected)
		}
	case FormatTable:
		var builder strings.Builder
		builder.WriteString("shipment_id\tinput_tokens\tcache_read_tokens\toutput_tokens\ttotal_tokens\tturns\tai_cost\tevidence\tattempts\tepochs\tllm_calls\n")
		for _, shipment := range result.Shipments {
			fmt.Fprintf(&builder, "%s\t%d\t%d\t%d\t%d\t%d\t%.6f\t%s\t%d\t%d\t%d\n",
				shipment.ShipmentID, shipment.InputTokens, shipment.CacheReadTokens,
				shipment.OutputTokens, shipment.TotalTokens, shipment.Turns, shipment.AICCost,
				shipment.EvidenceClass, shipment.SessionAttempts, shipment.EpochCount, result.LLMCalls)
		}
		_, err = io.WriteString(stdout, builder.String())
	default:
		_, err = fmt.Fprintf(stdout, "llm_calls=%d shipments=%d total_tokens=%d\n",
			result.LLMCalls, len(result.Shipments), result.Totals.TotalTokens)
		for _, shipment := range result.Shipments {
			_, err = fmt.Fprintf(stdout, "%s evidence=%s attempts=%d epochs=%d total_tokens=%d\n",
				shipment.ShipmentID, shipment.EvidenceClass, shipment.SessionAttempts,
				shipment.EpochCount, shipment.TotalTokens)
			if err != nil {
				break
			}
		}
		if err == nil && result.DurationExport != nil {
			_, err = fmt.Fprintf(stdout, "duration_export=%s rows=%d\n", result.DurationExport.Path, len(result.DurationExport.Rows))
		}
	}
	if err != nil {
		writef(stderr, "gsd tokenomics: write output: %v\n", err)
		return 1
	}
	return 0
}
