#!/usr/bin/env bash
# .githooks/pre-push.sh
# gsd dogfood instance of the unified CI + local-gating primitive (P-019).
# Generated from templates/scripts/pre-push-quality-gates.sh.tmpl, resolved for
# gsd's real toolchain: the stdlib unittest suite + markdownlint.
#
# Runs the local quality gates before a push and BLOCKS the push (exit 1) on any
# failure. markdownlint is REQUIRED (missing linter blocks the push; see scripts/markdownlint-changed.sh). Single
# deterministic pass — no retry loop (circuit-breaker compatible).
#
# OPT-IN activation (see .githooks/README.md). This hook is committed but NOT
# active by default; nothing in the repo sets core.hooksPath for you.

set -uo pipefail

GIT_TOPLEVEL="$(git rev-parse --show-toplevel)" || exit 1
cd "$GIT_TOPLEVEL" || exit 1
REPO_ROOT="$(pwd -P)" || exit 1

case "$GIT_TOPLEVEL" in
  [A-Za-z]:/*)
    CEILING_SEP=";"
    CEILING_ROOT="$GIT_TOPLEVEL"
    ;;
  *)
    CEILING_SEP=":"
    CEILING_ROOT="$REPO_ROOT"
    ;;
esac

DEFAULT_AGENT_TEMP_DIR="$REPO_ROOT/.gsd/runtime/tmp"
AGENT_TEMP_DIR="${AGENT_TEMP_DIR:-}"
AGENT_TEMP_DIR="${AGENT_TEMP_DIR%$'\r'}"
AGENT_TEMP_DIR="${AGENT_TEMP_DIR//\\//}"

validate_candidate_temp_dir() {
  cand="$1"
  [ -n "$cand" ] || return 1
  if [ "$CEILING_ROOT" != "$REPO_ROOT" ]; then
    case "$cand" in
      "$CEILING_ROOT"/*) cand="${REPO_ROOT}/${cand#"$CEILING_ROOT"/}" ;;
    esac
  fi
  case "$cand" in
    *:*|*\;*|..|*/..|../*|*/../*) return 1 ;;
  esac
  case "$cand" in
    /*) ;;
    *) cand="$REPO_ROOT/${cand#./}" ;;
  esac
  while :; do
    collapsed="${cand//\/\///}"
    [ "$collapsed" = "$cand" ] && break
    cand="$collapsed"
  done
  while [ "${cand%/}" != "$cand" ]; do
    cand="${cand%/}"
  done
  case "$cand" in
    "$REPO_ROOT"/*) ;;
    *) return 1 ;;
  esac
  rel="${cand#"$REPO_ROOT"/}"
  case "$rel" in
    .git|.git/*) return 1 ;;
  esac
  cur="$REPO_ROOT"
  old_ifs="$IFS"
  IFS="/"
  for seg in $rel; do
    [ -n "$seg" ] || continue
    if [ "$seg" = "." ] || [ "$seg" = ".." ]; then
      IFS="$old_ifs"
      return 1
    fi
    cur="$cur/$seg"
    if [ -L "$cur" ] || { [ -e "$cur" ] && [ ! -d "$cur" ]; }; then
      IFS="$old_ifs"
      return 1
    fi
  done
  IFS="$old_ifs"
  AGENT_TEMP_DIR="$cand"
  return 0
}

if ! validate_candidate_temp_dir "$AGENT_TEMP_DIR"; then
  AGENT_TEMP_DIR="$DEFAULT_AGENT_TEMP_DIR"
fi

rel_final="${AGENT_TEMP_DIR#"$REPO_ROOT"/}"
cur_check="$REPO_ROOT"
old_ifs="$IFS"
IFS="/"
for seg in $rel_final; do
  [ -n "$seg" ] || continue
  cur_check="$cur_check/$seg"
  if [ -L "$cur_check" ] || { [ -e "$cur_check" ] && [ ! -d "$cur_check" ]; }; then
    IFS="$old_ifs"
    echo "ERROR: refusing symlink or non-directory ancestor in AGENT_TEMP_DIR: $cur_check" >&2
    exit 1
  fi
done
IFS="$old_ifs"

mkdir -p "$AGENT_TEMP_DIR" || exit 1
[ -d "$AGENT_TEMP_DIR" ] && [ ! -L "$AGENT_TEMP_DIR" ] || exit 1
RESOLVED_AGENT_TEMP_DIR="$(cd -P -- "$AGENT_TEMP_DIR" && pwd -P)" || exit 1
[ "$RESOLVED_AGENT_TEMP_DIR" = "$AGENT_TEMP_DIR" ] || exit 1
case "$RESOLVED_AGENT_TEMP_DIR" in
  "$REPO_ROOT"/*) ;;
  *) exit 1 ;;
esac

export AGENT_TEMP_DIR
export TEMP="$AGENT_TEMP_DIR"
export TMP="$AGENT_TEMP_DIR"
export TMPDIR="$AGENT_TEMP_DIR"

append_git_ceiling() {
  val="$1"
  [ -n "$val" ] || return 0
  if [ -z "${GIT_CEILING_DIRECTORIES:-}" ]; then
    GIT_CEILING_DIRECTORIES="$val"
    return 0
  fi
  case "${CEILING_SEP}${GIT_CEILING_DIRECTORIES}${CEILING_SEP}" in
    *"${CEILING_SEP}${val}${CEILING_SEP}"*) ;;
    *) GIT_CEILING_DIRECTORIES="${GIT_CEILING_DIRECTORIES}${CEILING_SEP}${val}" ;;
  esac
}

append_git_ceiling "$AGENT_TEMP_DIR"
if [ "$CEILING_ROOT" != "$REPO_ROOT" ]; then
  append_git_ceiling "${CEILING_ROOT}/${AGENT_TEMP_DIR#"$REPO_ROOT"/}"
fi
export GIT_CEILING_DIRECTORIES

# Drain stdin (ref updates) so git does not see a broken pipe.
cat >/dev/null 2>&1 || true

FAILED=0

echo "[Build] go build ./..."
if ! go build ./...; then
  echo "ERROR: go build failed — push blocked (P-019)." >&2
  FAILED=1
fi

echo "[Vet] go vet ./..."
if ! go vet ./...; then
  echo "ERROR: go vet failed — push blocked (P-019)." >&2
  FAILED=1
fi

echo "[Test] go run ./cmd/gsd test-graph run --base origin/main --no-cumulative"
if ! go run ./cmd/gsd test-graph run --base origin/main --no-cumulative; then
  echo "ERROR: go test suite failed — push blocked (P-019)." >&2
  FAILED=1
fi

echo "[Docs] scripts/markdownlint-changed.sh"
if ! bash scripts/markdownlint-changed.sh; then
  echo "ERROR: markdownlint failed or is missing (P-008) — push blocked." >&2
  FAILED=1
fi

if [ "$FAILED" -ne 0 ]; then
  echo "One or more quality gates failed. Fix them, or push with --no-verify to bypass." >&2
  exit 1
fi

echo "All local quality gates passed."
exit 0
