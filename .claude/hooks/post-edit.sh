#!/usr/bin/env bash
# PostToolUse hook (Edit|Write): format + lint the file Claude just touched.
#
# Reads the tool-call JSON on stdin and acts on `.tool_input.file_path`:
#   *.go            -> gofmt -w, then golangci-lint on the file's package
#   ui/frontend/*   -> prettier --write, then (for js/ts) eslint --fix
#
# The repository root is the working tree that holds the file, not
# CLAUDE_PROJECT_DIR, so an edit under .worktrees/<name>/ is linted against
# that worktree. The root is recorded for the session, so stop-check.sh also
# builds the trees the session edited.
#
# A non-zero golangci-lint / eslint result exits 2, which routes the captured
# output back to Claude so it fixes the finding before moving on. Anything else
# (other file types, missing file, file outside a git tree) is a no-op. Assumes
# go / golangci-lint / jq are on PATH (launch Claude Code from inside
# `devenv shell`).
set -uo pipefail

input=$(cat)
file=$(jq -r '.tool_input.file_path // empty' <<<"$input")
[ -n "$file" ] && [ -f "$file" ] || exit 0
# git reports real paths; resolve symlinks so the prefix checks below match.
file=$(realpath "$file") || exit 0

common_dir() { git -C "$1" rev-parse --path-format=absolute --git-common-dir 2>/dev/null; }

root=$(git -C "$(dirname "$file")" rev-parse --show-toplevel 2>/dev/null)
[ -n "$root" ] || exit 0
common=$(common_dir "$root") || exit 0

# Act only on this repository (the main checkout or one of its worktrees),
# not on a file in some other repository the session can reach.
project=${CLAUDE_PROJECT_DIR:-$PWD}
[ "$common" = "$(common_dir "$project")" ] || exit 0

# Remember the tree for stop-check.sh. The list lives in the repository's
# common git dir, which every worktree shares; touching it on every edit keeps
# stop-check.sh's stale-list cleanup off a live session's list.
session=$(jq -r '.session_id // empty' <<<"$input" | tr -cd 'A-Za-z0-9_-')
if [ -n "$session" ] && mkdir -p "$common/claude-hooks" 2>/dev/null; then
  list="$common/claude-hooks/touched-$session"
  grep -qxF "$root" "$list" 2>/dev/null || echo "$root" >>"$list"
  touch "$list"
fi

case "$file" in
  *.go)
    gofmt -w "$file"
    dir=$(dirname "$file")
    rel="${dir#"$root"/}"
    if ! out=$(cd "$root" && golangci-lint run "./$rel" 2>&1); then
      { echo "golangci-lint findings in ./$rel:"; echo "$out"; } >&2
      exit 2
    fi
    ;;
  "$root"/ui/frontend/*)
    fe="$root/ui/frontend"
    if [ ! -d "$fe/node_modules" ]; then
      echo "$fe/node_modules is missing, so the file was not formatted or linted: run \`npm ci\` in $fe." >&2
      exit 2
    fi
    # From $fe: prettier reads its ignore files from the working directory,
    # and the main checkout's .gitignore lists .worktrees/.
    (cd "$fe" && ./node_modules/.bin/prettier --write "$file" >/dev/null 2>&1) || true
    case "$file" in
      *.ts | *.tsx | *.js | *.jsx)
        if ! out=$(cd "$fe" && ./node_modules/.bin/eslint --fix "$file" 2>&1); then
          { echo "eslint findings in $file:"; echo "$out"; } >&2
          exit 2
        fi
        ;;
    esac
    ;;
esac
exit 0
