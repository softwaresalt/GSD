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
* A branch that already renders correctly is left as plain prose; only convert a
  branch whose tokens must bind to a non-active tool.

## Omit an unconfigured quality gate

Start a line with `{{OMIT_IF_UNCONFIGURED}}` when it presumes a gate exists:

```text
{{OMIT_IF_UNCONFIGURED}}2. Lint (`{{LINT_COMMAND}}`)
```

The whole line is dropped when any token on it is absent, empty, or a `#`
sentinel comment. Otherwise only the marker is removed. A numbered list that
loses an item is renumbered. Make each line one complete structure (a list item,
a table row, one command line) so nothing dangles. The marker is opt-in per
line; an unmarked line is never changed.

After changing a template, re-render its `.github/` mirror and refresh the
manifest checksum from the raw LF bytes.
