#!/usr/bin/env bash
# scripts/markdownlint-changed.sh
# Single shared markdownlint scope for CI and the pre-push hook (SHIP-5 S1).
#   selector: Markdown files changed vs the merge-base with the default branch
#   config:   .markdownlint.json (no overrides)
#   version:  one pinned markdownlint-cli
# A repository-wide pass is also run because the measured baseline is zero
# violations (docs/compound/2026-10-25-markdownlint-baseline-and-shared-scope.md).
# Usage: scripts/markdownlint-changed.sh [--list]
#   --list prints the changed-file selection only.
# Env: BASE_REF overrides the default branch ref (default origin/main).

set -uo pipefail

MARKDOWNLINT_VERSION="0.49.1"
MARKDOWNLINT_CONFIG=".markdownlint.json"
BASE_REF="${BASE_REF:-origin/main}"

cd "$(git rev-parse --show-toplevel)" || exit 1

base="$(git merge-base "$BASE_REF" HEAD 2>/dev/null)" || {
  echo "ERROR: cannot compute merge-base with $BASE_REF (shallow clone? use fetch-depth 0)." >&2
  exit 1
}

changed="$(git diff --name-only --diff-filter=ACMR "$base" HEAD -- '*.md' ':(exclude).backlogit')"

if [ "${1:-}" = "--list" ]; then
  [ -n "$changed" ] && printf '%s\n' "$changed"
  exit 0
fi

if ! command -v markdownlint >/dev/null 2>&1; then
  echo "ERROR: markdownlint not found — Markdown lint gate cannot run (P-008)." >&2
  echo "       Install with: npm install -g markdownlint-cli@${MARKDOWNLINT_VERSION}" >&2
  echo "       Or bypass this gate with: git push --no-verify" >&2
  exit 1
fi

rc=0
if [ -n "$changed" ]; then
  echo "[Docs] markdownlint (changed vs $BASE_REF)"
  mapfile -t files <<<"$changed"
  markdownlint --config "$MARKDOWNLINT_CONFIG" -- "${files[@]}" || rc=1
fi

echo "[Docs] markdownlint (repository-wide, baseline zero)"
markdownlint --config "$MARKDOWNLINT_CONFIG" --ignore node_modules "**/*.md" || rc=1

exit "$rc"
