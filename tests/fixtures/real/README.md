# Samples from real machines

These are settings files of two real machines, copied by a scrubbing helper that is not part of
this repository. The copies retain the structure of the settings files. Fixed format words,
version labels and short numbers stay readable. Free text can use placeholders such as
`<string 3>`. Names that appear in paths or cross-references use portable placeholders such
as `dir-10`, `plugin-3` and `server-2`, with the same spelling inside files and on disk.
Common home directories kept by the scrubber include `Documents`, `Desktop`, `Downloads`,
`Library`, `AppData`, `.config` and `.local`. A project folder named `Claude` or `Codex`
gets a placeholder. The known app locations, such as `~/.config/Claude` and `~/.codex`,
keep their format names.

For replay, use the sample's `home/` as the new home and `system/` as the system tree.
Expand `{home}` and `{system}` in the copied JSON and TOML to their corresponding
absolute paths. WSL samples use `{home-windows-N}` for each additional Windows home.
Start discovery in the copied project folder if the original was read from a project,
and use the corresponding copied config locations for any relocation variables.
`looked.txt` is a listing for review. It uses `~` for home paths. Review every sample
before sharing it.

`.claude.json` and `claude_desktop_config.json` are trimmed to the keys discovery reads (the
apps' own state and feature flags are left out); discovery gives the same result on the trimmed
files as on the full copies.

| Set | From | Notes |
|---|---|---|
| `macos` | macOS 27, 2026-12-06 | 200 files: Claude Code (state file, settings with two hooks of a third-party tool, synced skills and plugins as `synced/<id>`, skills), Claude Desktop, Codex (config with `[[skills.config]]`, hooks, `notify`, skills, a plugin cache of curated and remote marketplaces), Antigravity (CLI and IDE built-in skills, `mcp_config.json`, hooks), OpenCode (JS plugins in `plugins/`), shared `~/.agents/skills`. Limits of the scrubbing at the time: shell words in hook commands (`-n`, `export`, `cat`), `${HOME-}`, the dot of hidden folders and `approve` are replaced, so the checks `launch-hidden-path` and `auto-approve` do not reproduce on it. With `{home}` expanded, discovery gives the 154 rows of the real machine. Every file read by a person before it was added |
| `windows` | Windows 11, 2026-12-06 | 271 files: Claude Code (synced folders), Claude Desktop (Store build), Codex (hooks, plugins, skills), Antigravity (hooks, plugins, built-in skills), OpenCode (`opencode.jsonc`, plugins). Same scrubbing limits (`VAR=x` loses `=`, `Interrupt` replaced, a `;` path list is one path); a project folder `Documents` shows as `plugin-4`. Every file read by a person before it was added |
