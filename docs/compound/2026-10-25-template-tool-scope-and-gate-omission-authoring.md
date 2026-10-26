---
title: "Template authoring: tool-scoped blocks and unconfigured-gate omission"
date: 2026-10-25
problem_type: process
category: template-rendering
tags: [ship-6, templates, tool-scoped-block, omit-if-unconfigured]
---

# Template authoring: tool-scoped blocks and unconfigured-gate omission

SHIP-6 added exactly two opt-in constructs to the renderer in
`internal/verifyworkspace`. Templates that use neither render byte-identically
to before.

## Tool-scoped block

Wrap a branch that belongs to one backlog tool so generic `{{OP_*}}`,
`{{STATUS_*}}` and `{{FIELD_*}}` tokens bind to that tool and not the active one:

```text
{{#TOOL_SCOPE backlog-md}}
When `backlog-md` is the installed backlog tool, create the entry with
`{{OP_CREATE_MCP}}` and status `{{STATUS_QUEUED}}`.
{{/TOOL_SCOPE}}
```

* The header names the tool exactly once. The marker lines are removed from the
  rendered output, and each marker must be alone on its line.
* The renderer resolves the tool by lookup against names derived at check time:
  the `tool_name` of each `templates/backlog/registries/*.registry.yaml` plus the
  no-registry sentinel the workspace-profile schema declares. Never copy that list
  into a template, renderer or test.
* Rendering is an error (named file and line) for a block with no tool, an
  unknown tool, a nested block, a conditional line inside a block, a missing or
  stray close marker, or a registry-bound token under the no-registry tool.
* Only tool identity is used. Registry `features.*` flags are never read.
* Inside a block for a tool other than the active one, that tool's registry
  values win over manifest or per-artifact overrides of the same variable, because
  those overrides describe the active tool. A token the tool's registry leaves
  empty is a render error.
* Each side of a block is rendered separately, so an ordered list must not
  straddle a block boundary. Do not write the marker text in a template's own
  examples, because any `{{#TOOL_SCOPE` or `{{/TOOL_SCOPE` text is parsed as a
  marker.
* A branch that already renders correctly is left as plain prose; only convert a
  branch whose tokens must bind to a non-active tool.

## Omit an unconfigured quality gate

Start a line with `{{OMIT_IF_UNCONFIGURED}}` when it presumes a gate exists:

```text
{{OMIT_IF_UNCONFIGURED}}2. Lint (`{{LINT_COMMAND}}`)
```

The whole line is dropped when any token on it is a gate variable
(`QUALITY_GATE_<n>` or a name ending `_COMMAND`) that is absent, empty, or a `#`
sentinel comment, or any other token that is empty or a `#` sentinel. An absent
token that is not gate-shaped is left in place so the unresolved-placeholder scan
reports the typo. Otherwise only the marker is removed. A numbered list that loses
an item is renumbered, including items separated by deeper-indented sub-bullets,
but not across a blank line. Put one gate on each line, because any unconfigured
token drops the whole line. Make each line one complete structure (a list item, a
table row, one command line) so nothing dangles. The marker is opt-in per line;
an unmarked line is never changed.

After changing a template, re-render its `.github/` mirror and refresh the
manifest checksum from the raw LF bytes.
