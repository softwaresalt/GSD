---
title: "markdownlint baseline and shared CI/hook lint scope"
date: 2026-10-25
problem_type: process
category: ci
tags: [markdownlint, ci, pre-push, ship-5]
---

# markdownlint baseline and shared CI/hook lint scope

Task 155.001-T (SHIP-5 finding 1 precondition) measured the repository before
enforcing markdownlint.

* Command: `npx markdownlint-cli@0.49.1 --config .markdownlint.json "**/*.md" --ignore node_modules`
* Result: **0 violations** (exit 0) across 555 Markdown files.

Because the baseline is zero, both carriers run the changed-files selector and
the repository-wide `**/*.md` pass together (S1 clause v).

Shared scope, defined in `scripts/markdownlint-changed.sh` / `.ps1`:

* Selector: `git diff --name-only --diff-filter=ACMR <merge-base with origin/main> HEAD -- '*.md'`
* Config: `.markdownlint.json`
* Version: `markdownlint-cli@0.49.1`

CI (`markdownlint` job, `fetch-depth: 0`) and `.githooks/pre-push.*` call the
same script. The hook fails when markdownlint is missing; bypass with
`git push --no-verify`. `internal/markdownlintscope` asserts the equivalence.
