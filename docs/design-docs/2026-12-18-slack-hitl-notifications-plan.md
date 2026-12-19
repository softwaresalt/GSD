---
title: "One-way Slack HITL notifications (`gsd notify`): implementation plan"
description: "Outbound-only, fail-open Slack notifications for human-in-the-loop pauses: a stdlib-only internal/notify package, a gsd notify CLI, Go-level hooks for halts the binary emits, and template/docs integration."
doc_type: design
status: proposed
source: "docs/design-docs/2026-12-18-slack-hitl-notifications-plan.md"
date: "2026-12-18"
created_at: "2026-12-18T18:55:00Z"
imported_from: "session plan (f3361bec-329f-4c88-af6e-939ffb345a4a); content below is verbatim"
handoff_status: ready_for_stage
---

# Plan: One-way Slack HITL notifications (`gsd notify`)

## Problem

When GSD needs human-in-the-loop (HITL) input to proceed, the operator may not be watching the terminal.
Add a **native Go, outbound-only** Slack notification so the operator is pinged in a specific channel.
No inbound handling (no Socket Mode, no buttons, no modals, no reply listener).

The design borrows only the *outbound* mechanics of Agent-Intercom
(`gsd-references/tools/intercom`, Rust). The intercom pieces reused as patterns:

| Intercom source | Pattern adopted |
|---|---|
| `src/slack/client.rs` (`chat_post_message`, queue worker) | `chat.postMessage` with the **bot token** (`xoxb-`); retry with exponential backoff (1s initial, 30s max); honor Slack `retry_after` on rate limits |
| `src/slack/blocks.rs` (`severity_section`, `slack_escape`, `truncate_text`) | Severity emoji prefix, mrkdwn escaping of `& < >`, UTF-8-safe truncation |
| `src/config.rs` (`load_credential`) | Credentials come from environment variables, never a committed file; tokens redacted in debug output |
| `.intercom/agent-intercom-manifest.json` | Bot needs only the `chat:write` scope for this use (the bot must be invited to the channel) |

Explicitly **not** adopted: Socket Mode and `SLACK_APP_TOKEN` (`xapp-`), `SLACK_MEMBER_IDS`, `SLACK_TEAM_ID`,
SQLite queue/persistence, MCP server, action buttons and modals, ACP, stall detection, and `[[workspace]]` mapping.

## Decisions (confirmed with operator)

1. **Credentials, minimal:** only `SLACK_BOT_TOKEN` (`xoxb-…`) and `SLACK_CHANNEL_ID` (`C…`/`G…`) in `.env.local`.
   - A one-way post needs no App ID or Bot ID, so they are not used.
   - Note: the operator's brief mentioned "App and Bot IDs". The Slack API call uses the bot token plus the channel ID.
   - Do **not** add an app-level token.
2. **Trigger scope:** a `gsd notify` CLI (called by agent/skill templates right before a HITL pause) **plus** Go-level hooks for halts that the Go binary itself emits.
3. **Failure policy:** **fail-open** by default. A failed or unconfigured notification never blocks or fails the workflow; it warns on stderr and exits 0.
   - `--strict` opts into a non-zero exit.
   - **Bounded retry with backoff** covers intermittent network or API failures.

## Verified codebase facts (the implementer can rely on these)

- Go module `github.com/softwaresalt/GSD` (go 1.24). Dependencies are only `x/sys`, `yaml.v3`, and `modernc.org/sqlite`.
  - `net/http` is already used in `internal/deploy`.
  - **No Slack SDK**: use stdlib `net/http` + `encoding/json` (Constitution VI: no speculative dependencies).
- `cmd/gsd/main.go` only calls `internal/cli.Run`. Subcommands are a `switch` in `internal/cli/cli.go` (`RunWith`), with the usage text in `Usage`. Each command lives in its own `*_cmd.go` (e.g. `telemetry_cmd.go`). There is **no** existing `TestMain` in `internal/cli`.
- `.env.local` is gitignored (`.env.*`). It is rendered create-only (0600) from `templates/scripts/.env.local.tmpl` via `internal/deploy/scaffold_surfaces.go`. `start.ps1`/`start.sh` export every `KEY=VALUE` into the process env (unset-only), so child shells of the agent inherit `SLACK_*`.
- `deploy.LoadEnvLocalContext(ctx, workspace)` (`internal/deploy/deploy.go` ~L1073) safely loads **unset** keys from `<ws>/.env.local`:
  - refuses symlinks/reparse points and tracked files;
  - denies `GSD_*`, `GIT_*`, `PATH`, `GITHUB_TOKEN`, etc. `SLACK_*` is allowed.
  - Reuse it for runs where `start.*` was not used (e.g. VS Code terminals).
- `internal/telemetry.SanitizeText` scrubs secrets but has **no Slack token pattern** (`xox[abprs]-…`). It must be added.
- Go-level halt sources (decision logic is pure; side effects belong at the CLI boundary):
  - `internal/review/reviewgovernance.go` (~L296-302) sets `BudgetStatus` to `REMEDIATION_INTERVIEW_REQUIRED` or `DARK_MODE_HALTED`; the CLI consumer is `internal/cli/review_cmd.go`.
  - `internal/gates/core.go` `CheckCircuitBreaker` (L790, used at L825/L900); the consumers are in `internal/cli` (`gate_cmd.go` / `efficiency_gates.go`) and must be located.
  - `internal/modelrouting/resolver.go` emits `ESCALATION_DEGRADED: *`; the consumer is `internal/cli/routing_cmd.go` (`gsd routing resolve`, exit 1).
- LLM-agent HITL pauses are **not visible to Go code** (the agent calls `ask_user` or takes the operator-halt path). Template text is the only trigger for these. Relevant sources: `templates/agents/_stage|_ship|_orchestrator.agent.md.tmpl`, their `templates/self-install/agents/` twins, `skills/gsd-interview-me`, `skills/gsd-dark-mode`, `instructions/circuit-breaker`, and `instructions/escalation-protocol` (the "defined once, referenced elsewhere" pattern).
- Circuit-breaker note: `MAXIMUM_RETRY_THRESHOLD = 3` counts non-zero exits. Fail-open `gsd notify` exits 0, so it never feeds the breaker. The notifier's internal retries are a separate, bounded mechanism and must **not** be described as breaker attempts.

## Design

### Package `internal/notify` (stdlib only, no cobra, no globals except defaults)

```text
config.go     Config{BotToken, ChannelID}; FromEnv(getenv func(string) string) (Config, error)
              - validates token prefix "xoxb-" and channel ID ^[CGD][A-Z0-9]{8,}$
              - Config.String()/GoString() redact the token
event.go      Event{Kind, Title, Reason, Action, Scope, Workspace, Branch, ShipmentID, Time}
              Kind consts: hitl_input_required | circuit_breaker | dark_mode_halted |
                           remediation_interview_required | escalation_degraded | test
              Event.Blocks()/Text(): severity emoji + header + mrkdwn section(s)
              - slack_escape (& < >), truncate (~2600 bytes/section, UTF-8-safe), telemetry.SanitizeText on all free text
              - plain `text` fallback is required by chat.postMessage
              - no @-mentions/link_names; timestamp is UTC (…Z)
client.go     Client{HTTP *http.Client; BaseURL string; Now/Sleep injectable; Rand injectable}
              Send(ctx, Config, Event) (Result, error)
              - POST https://slack.com/api/chat.postMessage, JSON body, `Authorization: Bearer`
              - BaseURL is a struct field for tests ONLY; it is NOT env-configurable
                (an env override would let a poisoned env exfiltrate the bot token)
              - require https unless host is httptest loopback in tests
              - response: {"ok":bool,"error":"..."}; read with bounded io.LimitReader (64 KiB)
retry.go      attempts = 4 (1 try + 3 retries); per-attempt timeout 8s; overall budget 20s
              backoff 1s,2s,4s (+/-20% jitter, cap 30s, never beyond remaining budget)
              retryable: transport errors/timeouts, HTTP 429 (honor Retry-After, give up if it exceeds budget), HTTP 5xx,
                         Slack errors ratelimited|internal_error|service_unavailable|fatal_error|request_timeout
              terminal (no retry): invalid_auth|not_authed|account_inactive|token_revoked|missing_scope|
                         channel_not_found|not_in_channel|is_archived|msg_too_long|invalid_blocks|restricted_action
              Result{Status: sent|skipped|failed, Attempts int, SlackError string, Err}
```

Security and containment:
- The token is only ever sent to slack.com over TLS. It is never logged, echoed, put in JSON output, written to telemetry, or stored in `docs/memory/` checkpoints. Error strings are passed through `SanitizeText`.
- The `.env.local` path check is inherited from `LoadEnvLocalContext` (workspace containment, Constitution III/IV).
- Not configured (`SLACK_BOT_TOKEN`/`SLACK_CHANNEL_ID` unset or invalid) => `Result{Status: skipped}`, with a one-line stderr hint that never prints values.

### CLI: `internal/cli/notify_cmd.go`, wired into `cli.go` switch + `Usage`

```text
gsd notify send --kind <kind> --title <text> [--reason <text>] [--action <text>]
                [--scope <text>] [--shipment <id>] [--workspace <dir>]
                [--strict] [--dry-run] [--format text|json]
gsd notify check [--workspace <dir>] [--format text|json]   # reports configured yes/no + token shape OK; never prints values
gsd notify test  [--workspace <dir>] [--strict]             # sends a clearly-labelled test message
```

- The workspace defaults to cwd. The command calls `deploy.LoadEnvLocalContext` (unset-only), then `notify.FromEnv(os.Getenv)`.
- Branch is read via the existing git helper if one exists (else omitted).
- Exit codes:
  - fail-open: 0 for sent/skipped/failed (failure → stderr warning).
  - `--strict`: 1 for skipped/failed.
  - 2 for usage errors.
- `--dry-run` renders the payload (token never included) without any network call.
- `--format json` follows the existing CLI conventions (see `format_output.go`).
  - Do not serialize raw operator content beyond the sanitized fields (see compound doc `2026-08-15-never-serialize-raw-operator-content-into-json-reports`).

### Go-level hooks (at the CLI boundary only; pure decision functions stay pure)

A small `Emitter` interface in `internal/cli` (`Notify(ctx, workspace, notify.Event)`), default implementation = load env + `Client.Send` fail-open.
Hook points:
1. `review_cmd.go`: when the governance decision `BudgetStatus` is `DARK_MODE_HALTED` or `REMEDIATION_INTERVIEW_REQUIRED` → kinds `dark_mode_halted` / `remediation_interview_required`. The payload carries only the halt reason, scope and required operator action (no finding text).
2. Circuit-breaker trip consumer(s) of `gates.CheckCircuitBreaker` → `circuit_breaker`, with gate name, attempt/ceiling and a pointer to the `docs/memory/...circuit-break-*.md` checkpoint if the CLI knows it.
3. `routing_cmd.go`: `ESCALATION_DEGRADED` (exit 1 path) → `escalation_degraded`, with the degraded token (`same-route`/`route-unavailable`/`chain-exhausted`).

Test-safety: add `internal/cli` `TestMain` (or `export_test`-style var) that installs a **no-op/fake Emitter**, so no existing or new CLI test can ever hit the network or read a real `.env.local`.
Hook sends are synchronous and bounded by the 20s budget; they run **after** the command's own result is computed and **never** change its output or exit code.

### Template / agent integration (edit `templates/`, never installed copies)

- New instruction `templates/instructions/hitl-notification.instructions.md.tmpl` is the single canonical definition:
  - when to notify (before any `ask_user`, operator-halt, `DARK_MODE_HALTED`, `ESCALATION_DEGRADED`, circuit-breaker prompt, remediation interview, or any other "operator input required" stop);
  - the exact command shape;
  - fail-open semantics, and that a failed notify is **not** a reason to stop or to retry, and does not count toward the circuit breaker;
  - never include secrets or raw finding text;
  - one notification per halt, not per retry.
  - Wire it exactly like `escalation-protocol.instructions.md.tmpl` (see `.gsd/harness-manifest.yaml`, `internal/verifyworkspace/verify.go`, and the contracts tests for where such instructions are registered).
- Add a one-line reference (no duplicated definition) in:
  - `_stage`, `_ship`, `_orchestrator` agents (both `templates/agents/` and `templates/self-install/agents/`);
  - `gsd-interview-me` and `gsd-dark-mode` skills;
  - `circuit-breaker` instruction (Escalation Protocol "Prompt" step);
  - `escalation-protocol` instruction (operator-halt path).
- `templates/scripts/.env.local.tmpl`: add a commented block documenting `SLACK_BOT_TOKEN` and `SLACK_CHANNEL_ID`, with a note that `.env.local` is create-only so existing installs must add the keys manually.
  - Do **not** add `GSD_`-prefixed keys (the loader denies them).
- `docs/environment-setup.md`: new "Slack HITL notifications" subsection, covering:
  - creating a Slack app with `chat:write`, installing it, and inviting the bot to the channel;
  - finding the channel ID;
  - the two `.env.local` keys;
  - `gsd notify check` and `gsd notify test`;
  - a fail-open and one-way statement.
  - Also update the `Usage`/CLI docs and `README`/`CHANGELOG` per repo convention.
- Add a Slack token redaction pattern (`xox[abprs]-[A-Za-z0-9-]{10,}`) to `internal/telemetry/events.go` `secretPatterns` (+ test).
- After template edits: `go build -o .bin/gsd.exe ./cmd/gsd`, `.\.bin\gsd.exe render-self --workspace .`, then `render-self --workspace . --check`.

## Todos (dependency order)

1. **notify-config-event**: `internal/notify` config, event formatting, escaping/truncation/sanitize (+ tests).
2. **notify-client-retry**: `Client.Send` over `net/http`, retry classification, backoff, and budget (+ `httptest` tests).
3. **telemetry-slack-redaction**: add the Slack token pattern to `secretPatterns` (+ test).
4. **notify-cli**: `notify_cmd.go`, `cli.go` wiring, `Usage`, exit codes, `--dry-run`/`--strict`/`--format`.
5. **cli-hooks**: `Emitter` + `TestMain` no-op, then the three hook points (review, circuit breaker, routing).
6. **templates-docs**: instruction template + references + `.env.local.tmpl` + `docs/environment-setup.md` (+ CLI docs/CHANGELOG); `render-self` and `--check`.
7. **verify**: full quality-gate run (below).

Dependencies: 2→1; 4→1,2,3; 5→4; 6→4 (command shape final); 7→all.

## Test plan (write tests first, per Constitution II)

`internal/notify` (table-driven, `httptest.Server`, injected clock/sleep so tests are instant):
- Config: missing/invalid token or channel; the token is redacted in `%v`/`%+v`/`%#v`.
- Event: escaping of `& < >`; truncation at a UTF-8 boundary; fallback text present; secrets scrubbed; UTC timestamp.
- Client success: asserts method, URL path, `Authorization`, JSON body (`channel`, `text`, `blocks`).
- Retry matrix:
  - 500 then 200 → sent, attempts=2;
  - 429 with `Retry-After` honored;
  - `ok:false` with `ratelimited` retried;
  - transport timeout retried;
  - `invalid_auth`/`channel_not_found`/`not_in_channel` → no retry, attempts=1;
  - persistent 5xx → failed after exactly 4 attempts;
  - the overall budget cutoff is respected;
  - the `Retry-After` value is capped;
  - context cancellation stops immediately.
- Oversize response body is bounded.
- Token never appears in any returned error or log.

`internal/cli`:
- `notify send`/`check`/`test` exit codes for fail-open vs `--strict`.
- `--dry-run` makes no network call and its output has no token.
- JSON output shape.
- Hooks call the fake Emitter exactly once with the right kind. The review, gate and routing outputs and exit codes are **unchanged** (golden/existing tests still pass).
- A tracked or symlinked `.env.local` is refused (inherited from the loader).

Manual smoke (operator-driven, not CI): set the two keys in the gitignored `.env.local`, run `gsd notify check`, then `gsd notify test`.

## Verification / quality gates

```text
go build -o .bin/gsd.exe ./cmd/gsd
go test ./internal/notify/... ./internal/cli/... ./internal/telemetry/... ./internal/verifyworkspace/...
go test ./...
golangci-lint run
gofmt -l cmd internal              # if CRLF noise appears, compare against LF blobs before concluding
.\.bin\gsd.exe render-self --workspace . --check
.\.bin\gsd.exe verify-workspace ...    # per repo docs, if template wiring is touched
```
Also confirm: no `{{VARIABLE}}` left unresolved; markdownlint heading hierarchy (MD001/MD025/MD041) on new docs/templates; YAML frontmatter valid on the new instruction template; all cross-references resolve.

## Risks / notes

- Slack has no idempotency key, so a retry after an ambiguous timeout can post a duplicate. This is acceptable for an alert.
- The Go hooks add up to the 20s budget to an already-halting command, only on failure paths and only when configured.
- Agent-template triggers are advisory (LLM-followed); the Go hooks are the deterministic part. State this plainly in the instruction and docs.
- The bot must be a member of the channel. `not_in_channel` is a terminal error and should produce an actionable stderr hint.
- `.env.local` is create-only, so existing workspaces need a manual edit (documented).
- Scope boundary: no inbound/reply handling, no buttons, no persistence/queue, no per-workspace channel mapping, no de-duplication/throttling store. A throttling store could be a follow-up if hook noise is observed.
- Optional (decide during implementation): emit one telemetry outcome event per send via the existing tool-events sink. Do it only if the sink API makes it cheap (≈20 lines); otherwise defer to a follow-up.
- Pre-existing gaps are untouched: ADO/other chat providers; MCP exposure of `notify`.
