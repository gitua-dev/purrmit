#!/usr/bin/env bash
# Contract check of the clients' own config writers:
# the real Claude Code and Codex CLIs add an MCP server with their own command in a throwaway
# home, purrmit must list it where the app keeps it; they remove it, purrmit must no longer list
# it. Catches a client that moved or reshaped its config.
#
#   scripts/client_contract.sh <path to purrmit>
#
# Runs only in CI (GitHub Actions sets CI=true): on a developer machine the clients' CLIs are the
# user's own, and their login and settings must stay out of it.
set -euo pipefail

[[ ${CI:-} == true ]] || { echo "client_contract.sh runs only in CI (CI=true)" >&2; exit 2; }
purrmit=${1:?usage: client_contract.sh <path to purrmit>}
[[ -x $purrmit ]] || { echo "not executable: $purrmit" >&2; exit 2; }

home=$(mktemp -d)
trap 'rm -rf "$home"' EXIT
export HOME=$home XDG_CONFIG_HOME=$home/.config XDG_DATA_HOME=$home/.local/share XDG_STATE_HOME=$home/.local/state
unset CLAUDE_CONFIG_DIR CODEX_HOME GEMINI_CLI_HOME
mkdir -p "$XDG_CONFIG_HOME" "$HOME/.codex"

probe=purrmit-probe
fails=0

# listed <app id> <name>: prints yes or no.
listed() {
  "$purrmit" list --json --lang en | python3 -I -c '
import json, sys
app, name = sys.argv[1], sys.argv[2]
d = json.load(sys.stdin)
hit = [e for a in d["apps"] if a["id"] == app for e in a["extensions"] if e["name"] == name]
print("yes" if hit else "no")
for e in hit:
    print("   ", e["kind"], e["file"], file=sys.stderr)
' "$1" "$2"
}

expect() { # expect <what> <want> <got>
  if [[ $2 == "$3" ]]; then echo "ok   $1"; else echo "FAIL $1: want $2, got $3"; fails=$((fails + 1)); fi
}

echo "== Claude Code $(claude --version 2>/dev/null || echo '?')"
claude mcp add --scope user "$probe" -- npx -y @modelcontextprotocol/server-filesystem /tmp
expect "claude-code lists the added server" yes "$(listed claude-code "$probe")"
claude mcp remove --scope user "$probe"
expect "claude-code no longer lists it" no "$(listed claude-code "$probe")"

echo "== Codex $(codex --version 2>/dev/null || echo '?')"
codex mcp add "$probe" -- npx -y @modelcontextprotocol/server-filesystem /tmp
expect "codex lists the added server" yes "$(listed codex "$probe")"
codex mcp remove "$probe"
expect "codex no longer lists it" no "$(listed codex "$probe")"

if ((fails)); then echo "$fails contract check(s) failed"; exit 1; fi
echo "client contract green"
