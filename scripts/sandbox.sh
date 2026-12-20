#!/usr/bin/env bash
# Runs a command with a throwaway home directory built from a fixture set, so that
# nothing ever reads or writes the real agent configs of this machine.
#
#   scripts/sandbox.sh <fixture-set> -- <command> [args...]
#   scripts/sandbox.sh claude-code-basic -- bin/purrmit --version
#   scripts/sandbox.sh --keep claude-code-basic -- bin/purrmit      keep the directory and print its path
#   scripts/sandbox.sh --in work/shop claude-code-scopes -- bin/purrmit list
#                                                       start in a folder of the home (a project)
#
# <fixture-set> is a directory under tests/fixtures/homes/; its content becomes the home.
# The text {home} inside fixture files becomes the sandbox home, as in the tests (envtest.Home).
#
# PURRMIT_WRITE_JAIL confines every write of purrmit to the sandbox home: a fixture that names a
# project outside it cannot make a manual run change a real file of the machine it runs on.
#
# The environment is built from scratch (env -i), so the apps' relocation variables
# (CLAUDE_CONFIG_DIR, CODEX_HOME, GEMINI_CLI_HOME) are unset and every app is looked for at its
# default place under the sandbox home. Setting them here would move the paths away from the
# fixture layout. To test a relocation, pass it yourself: sandbox.sh set -- env CODEX_HOME=... cmd
set -euo pipefail
root="$(cd "$(dirname "$0")/.." && pwd)"

keep=""
start_in=""
while [[ ${1:-} == --* && ${1:-} != "--" ]]; do
  case $1 in
    --keep) keep=1; shift ;;
    --in) start_in=${2:?sandbox.sh: --in needs a folder relative to the home}; shift 2 ;;
    *) echo "sandbox.sh: unknown option $1" >&2; exit 2 ;;
  esac
done
set_name=${1:?usage: sandbox.sh [--keep] [--in <folder>] <fixture-set> -- <command> [args...]}
shift
[[ ${1:-} == "--" ]] || { echo "sandbox.sh: expected -- before the command" >&2; exit 2; }
shift
[[ $# -gt 0 ]] || { echo "sandbox.sh: no command given" >&2; exit 2; }

src="$root/tests/fixtures/homes/$set_name"
[[ -d $src ]] || { echo "sandbox.sh: no fixture set '$set_name' in tests/fixtures/homes/" >&2; exit 2; }

home=$(mktemp -d "${TMPDIR:-/tmp}/purrmit-sandbox.XXXXXX")
if [[ -n $keep ]]; then echo "sandbox home: $home" >&2; else trap 'rm -rf "$home"' EXIT; fi
cp -a "$src/." "$home/"
rm -f "$home/.gitkeep"
# Fixture files name absolute paths as {home}/...; fill in the real sandbox home.
{ grep -rlZF --null '{home}' "$home" 2>/dev/null || true; } | xargs -0 -r sed -i "s|{home}|$home|g"

# A relative command path is resolved against the repository root, not the sandbox.
cmd=$1; shift
[[ $cmd == */* && $cmd != /* ]] && cmd="$root/$cmd"
# The command is found on the real PATH now; inside the sandbox PATH holds only the fixture's own
# .sandbox-bin, so programs installed on the machine (claude, codex, gemini) never make an app
# present (purrmit counts an app's program on PATH as a trace).
if [[ $cmd != /* ]]; then
  resolved=$(command -v -- "$cmd") || { echo "sandbox.sh: command not found: $cmd" >&2; exit 2; }
  cmd=$resolved
fi

cd "$home/$start_in"
env -i \
  PATH="$home/.sandbox-bin" TERM="${TERM:-xterm-256color}" LANG="${LANG:-C.UTF-8}" \
  HOME="$home" USERPROFILE="$home" \
  PURRMIT_WRITE_JAIL="$home" \
  XDG_CONFIG_HOME="$home/.config" XDG_DATA_HOME="$home/.local/share" \
  XDG_STATE_HOME="$home/.local/state" XDG_CACHE_HOME="$home/.cache" \
  APPDATA="$home/AppData/Roaming" LOCALAPPDATA="$home/AppData/Local" \
  "$cmd" "$@"
