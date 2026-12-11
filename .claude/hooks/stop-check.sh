#!/usr/bin/env bash
# Stop hook: when Claude finishes a turn, verify that dirty code still builds.
#
# Checks each working tree the session may have changed: the project dir, the
# session's current directory, and every tree post-edit.sh recorded an edit in
# (e.g. a worktree under .worktrees/<name>/). In each, it runs only the check
# relevant to what changed (per that tree's `git status`):
#   .go dirty            -> go build ./...
#   ui/frontend/ dirty   -> tsc --noEmit
#
# Build / typecheck only — NOT the test suites (too slow for every turn-end; the
# hard gate is the pre-push git hook in devenv.nix). On failure it blocks once
# (exit 2) to nudge a fix; `stop_hook_active` guards against an infinite loop.
set -uo pipefail

input=$(cat)
active=$(jq -r '.stop_hook_active // false' <<<"$input")
cwd=$(jq -r '.cwd // empty' <<<"$input")
session=$(jq -r '.session_id // empty' <<<"$input" | tr -cd 'A-Za-z0-9_-')

toplevel() { [ -n "$1" ] && git -C "$1" rev-parse --show-toplevel 2>/dev/null; }

project=$(toplevel "${CLAUDE_PROJECT_DIR:-$PWD}")
roots=$(
  {
    [ -n "$project" ] && echo "$project"
    toplevel "$cwd"
    if [ -n "$project" ] && [ -n "$session" ] &&
      common=$(git -C "$project" rev-parse --path-format=absolute --git-common-dir 2>/dev/null); then
      state="$common/claude-hooks"
      # Drop the lists of sessions that ended long ago (post-edit.sh touches a
      # live session's list on every edit).
      find "$state" -name 'touched-*' -mtime +7 -delete 2>/dev/null
      list="$state/touched-$session"
      [ -f "$list" ] && while IFS= read -r r; do toplevel "$r"; done <"$list"
    fi
  } | awk 'NF && !seen[$0]++'
)
[ -n "$roots" ] || exit 0

fail=0
check() {
  local root=$1 where="" dirty out
  [ "$root" = "$project" ] || where=" in $root"
  # -uall lists untracked files individually; without it a new file in a new
  # dir collapses to "?? dir/" and would slip past the per-language detection.
  dirty=$(git -C "$root" status --porcelain -uall)
  [ -n "$dirty" ] || return 0

  if printf '%s\n' "$dirty" | grep -qE '\.go$'; then
    if ! out=$( (cd "$root" && go build ./...) 2>&1); then
      { echo "go build ./...$where failed:"; echo "$out"; } >&2
      fail=1
    fi
  fi
  if printf '%s\n' "$dirty" | grep -q 'ui/frontend/'; then
    if [ ! -d "$root/ui/frontend/node_modules" ]; then
      echo "$root/ui/frontend/node_modules is missing, so the frontend was not type-checked: run \`npm ci\` in $root/ui/frontend." >&2
      fail=1
    elif ! out=$( (cd "$root/ui/frontend" && ./node_modules/.bin/tsc --noEmit) 2>&1); then
      { echo "tsc --noEmit (frontend)$where failed:"; echo "$out"; } >&2
      fail=1
    fi
  fi
}
while IFS= read -r root; do check "$root"; done <<<"$roots"

[ "$fail" -eq 0 ] && exit 0
[ "$active" = "true" ] && { echo "(checks still failing — not blocking again to avoid a loop)" >&2; exit 0; }
exit 2
