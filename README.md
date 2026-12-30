<p align="center">
  <img src="https://raw.githubusercontent.com/gitua-dev/purrmit/main/docs/assets/banner-en.png" alt="purrmit: checks and permissions for AI agent extensions. A GitUA project." width="100%">
</p>

<h1 align="center">purrmit: see and check what your AI agents have installed</h1>

<p align="center">
  <a href="https://github.com/gitua-dev/purrmit/releases"><img alt="Release" src="https://img.shields.io/github/v/release/gitua-dev/purrmit?style=flat-square&label=release&color=3FB4F5"></a>
  <a href="https://github.com/gitua-dev/purrmit/actions/workflows/ci.yml"><img alt="CI" src="https://img.shields.io/github/actions/workflow/status/gitua-dev/purrmit/ci.yml?branch=main&style=flat-square&label=CI"></a>
  <img alt="Windows, macOS, Linux" src="https://img.shields.io/badge/runs%20on-Windows%20·%20macOS%20·%20Linux-4A5266?style=flat-square">
  <a href="https://github.com/gitua-dev/purrmit/blob/main/LICENSE"><img alt="Apache-2.0" src="https://img.shields.io/badge/licence-Apache--2.0-FFD045?style=flat-square"></a>
  <a href="https://t.me/git_ua"><img alt="GitUA on Telegram" src="https://img.shields.io/badge/GitUA-Telegram-26A5E4?style=flat-square&logo=telegram&logoColor=white"></a>
</p>

<p align="center"><b>English</b> · <a href="https://github.com/gitua-dev/purrmit/blob/main/README.uk.md">Українською</a></p>

An MCP server, a skill, a plugin or a hook goes into Claude Code, Codex, VS Code or Cursor with
one command and from then on works with your rights: it reads files, runs commands and goes
online. Few people look at what an extension can reach before adding it, and a few months later
it is hard to say what is installed where.

purrmit puts all of it on one screen. It finds the extensions of the AI apps on your computer,
says in plain words what each one can reach and marks what looks wrong, such as hidden
instructions for the agent or a package from a list of malicious ones. Check something new by
its link before you install it. Turn off, narrow or remove what you do not want. purrmit never
runs an extension's code.

<p align="center">
  <img src="https://raw.githubusercontent.com/gitua-dev/purrmit/main/docs/assets/overview-en.png" alt="The purrmit overview: one bad extension, three things worth a look, three updated, 17 fine, and the pane of the bad one on the right." width="100%">
  <br><sub>The built-in demo (<code>purrmit --demo</code>), made-up data.</sub>
</p>

## Install

purrmit comes as a single executable with no dependencies. It runs on Windows, macOS and Linux
with Intel or AMD (`amd64`) or ARM (`arm64`) processors. Expand the instructions for your system.

<details>
<summary><b>Windows</b></summary>

1. From [the releases page](https://github.com/gitua-dev/purrmit/releases) download
   `purrmit_<version>_windows_amd64.zip` (or `_windows_arm64.zip` on an ARM laptop) and
   `checksums.txt` of the same release.
2. Run these commands in PowerShell from the download folder (on ARM, write `arm64` for `amd64`).

   ```powershell
   $h = (Get-FileHash .\purrmit_*_windows_amd64.zip).Hash.ToLower()
   Select-String $h .\checksums.txt          # must print one line; if nothing, stop
   Expand-Archive .\purrmit_*_windows_amd64.zip -DestinationPath .\purrmit
   .\purrmit\purrmit.exe --demo
   ```

3. Put the `purrmit` folder on your `PATH` (Start, "Edit environment variables for your account")
   to run it as `purrmit` from any folder.

The program is not signed. If Windows shows "Windows protected your PC" (it does when the
archive was unpacked in Explorer), choose "More info", then "Run anyway". Do this only if the
archive's checksum matched.

With Scoop: install [Scoop](https://scoop.sh) first if you do not have it, then git
(`scoop install git`; Scoop needs it to add a bucket). After that:

```powershell
scoop bucket add gitua-dev https://github.com/gitua-dev/scoop-bucket
scoop install purrmit
```

</details>

<details>
<summary><b>macOS</b></summary>

1. From [the releases page](https://github.com/gitua-dev/purrmit/releases) download
   `purrmit_<version>_darwin_arm64.tar.gz` (Apple silicon, M1 and newer) or
   `_darwin_amd64.tar.gz` (Intel), and `checksums.txt` of the same release.
2. Run these commands in Terminal from the download folder (on an Intel Mac, write `amd64` for
   `arm64`).

   ```sh
   grep darwin_arm64 checksums.txt | shasum -a 256 -c   # must say OK
   tar -xzf purrmit_*_darwin_arm64.tar.gz
   ./purrmit --demo
   ```

3. Move it onto your `PATH`: `sudo mv purrmit /usr/local/bin/`.

The program is not signed. If macOS says "Not Opened" (it does when the archive was
unpacked in Finder), run `xattr -d com.apple.quarantine ./purrmit` and start it again. Do this only
if the archive's checksum check reported OK.

With Homebrew: `brew install gitua-dev/tap/purrmit`.

</details>

<details>
<summary><b>Linux</b></summary>

1. From [the releases page](https://github.com/gitua-dev/purrmit/releases) download
   `purrmit_<version>_linux_amd64.tar.gz` (or `_linux_arm64.tar.gz` when `uname -m` says
   `aarch64`) and `checksums.txt` of the same release.
2. Run these commands in a terminal from the download folder (on ARM, write `arm64` for `amd64`).

   ```sh
   grep linux_amd64 checksums.txt | sha256sum -c   # must say OK
   tar -xzf purrmit_*_linux_amd64.tar.gz
   ./purrmit --demo
   ```

3. Move it onto your `PATH`: `install -D purrmit ~/.local/bin/purrmit` (or
   `sudo install purrmit /usr/local/bin/`).

With Homebrew on Linux: `brew install gitua-dev/tap/purrmit`.

</details>

<details>
<summary><b>With Go</b> (any system)</summary>

Go 1.27.4 or newer:

```sh
go install github.com/gitua-dev/purrmit/cmd/purrmit@latest
```

Go installs the executable in the `bin` folder of your Go path (`go env GOPATH`).

</details>

## Start

```
purrmit           # the interface
purrmit --demo    # the interface on made-up data: reads and changes nothing
```

The five sections are Overview, Apps, Check, Settings and Help. Move with the arrow keys (or
`j` and `k`), select with Enter, and go back with Esc. Use `1`-`5` to open a section, `/` to search,
`?` for help and `q` to quit. You can use the mouse too.

The terminal must be at least 60×16. Set `NO_COLOR` to turn off colours. The symbols still let
you tell the marks apart.

purrmit uses Ukrainian on systems set to Ukrainian and English everywhere else. Change the
language in Settings or use `--lang uk` or `--lang en` for one run.

## Which apps it reads

| App | What purrmit does |
|---|---|
| Claude Code | shows and changes |
| Claude Desktop | shows and changes |
| VS Code | shows and changes |
| Codex | shows and changes |
| Antigravity | only shows |
| Gemini CLI | only shows |
| OpenCode | only shows |
| Cursor | only shows |
| Devin Desktop | only shows |

purrmit reads each app's user settings and its system-wide settings, if the computer has any. It
looks for project settings in the folder you start it from and in the projects each app lists.
It does not crawl the disk.

The list includes MCP servers (local programs or online services), skills, and plugins with
their parts. Hooks show up too, those of Cursor and Gemini CLI included: they tell the app what command or code to run, or which address to
call, when an event occurs. purrmit also lists Claude Code permissions for servers that are not
set up anywhere, and the Claude Desktop switch that lets the agent act without asking.

purrmit lists an app only if it finds something the app itself left on the computer. From WSL,
it can see Windows apps through `/mnt/c`. From Windows, it cannot see apps inside WSL.

## What it shows

Every list and every card starts with a verdict and the reason for it.

- `✗ bad` means purrmit found something that looks harmful. Examples include hidden instructions
  for the agent, a launch command that exposes your terminal to the network, or a package on a
  public list of malicious packages. purrmit shows what it found and advises you to turn the
  extension off.
- `▲ worth a look` means there is something for you to review: an extension that is new or has a
  different launch command, address or set of keys since the last run, something to act on (a key in plain text, a permission left for a
  server that is gone) or something purrmit could not read. Often the extension is fine. If you
  know what it is and need it, choose "Confirm": purrmit will not ask again until the extension changes.
- `✓ fine` means purrmit found nothing bad and there is nothing for you to review. Facts with
  nothing to act on (a hook that runs on every agent action, an unpinned version, a plugin that
  came from your account) are listed on the card under "Worth knowing" and do not change the
  verdict.

`↑ updated` is not a warning. The files or the version changed, the launch command, the address and the
keys did not, and purrmit found nothing suspicious in what is new. You do not have to do anything. "All
good" in the Overview remembers all the updates at once.

What is turned off is marked `○ off` and has a group of its own in the Overview. If something bad was
found in it, the Overview, its row and its card say so before you turn it on again.

None of the three verdicts means "safe". purrmit reads files and settings without running the
extension, so it cannot observe what a program does at runtime. "Keep it
anyway" leaves the extension in place, and the Overview keeps showing it under "Kept despite the bad".

<p align="center">
  <img src="https://raw.githubusercontent.com/gitua-dev/purrmit/main/docs/assets/card-en.png" alt="The card of a skill marked bad: hidden text with instructions for the agent, what the skill is and what it can do, where it was found, and the actions Turn off, Remove, Keep it anyway." width="100%">
</p>

The extension's card tells you what it is and what it can do in plain language. Where the access
level is known, the card shows `● wide`, `◐ limited` or `· none` for files, commands, internet,
accounts and secrets. It also gives the source of each level (the settings, the built-in
reference for known servers, the author's description or the files). A skill never gets `none`:
the agent does what its text says, with the agent's own permissions. Levels only describe
access: wide access alone is not a reason for a warning. The card shows only key names and
keeps their values hidden.

Each time you open the interface, purrmit compares the extensions it finds with what it saw on
the previous run. It flags a new extension or a changed launch command, address or set of keys until you
respond. New files are checked again: if something suspicious is in them, or purrmit could not read them,
it says so, otherwise it is an update. It ignores rewrites of settings files that leave those details as
they were.

Keep one purrmit window open at a time: a second one can write over the answers you gave in the first.

## What it can change

For Claude Code, Claude Desktop, VS Code and Codex, you can make changes from the extension's
card.

- **Turn off** and **Turn on**. purrmit uses the app's switch if it has one. Otherwise, purrmit
  asks before taking the entry out of the settings or moving the skill folder to its own store.
- **Remove**.
- **Narrow to a folder** sets a file server to the folder you choose, provided purrmit knows its
  folder argument. The server itself keeps to that folder, purrmit does not enforce it. Press Enter again to confirm a folder wider than the current one.

purrmit can turn plugins on or off. Use the app itself to uninstall them. purrmit leaves
extensions from system-wide settings or from your account alone. For the five apps with read-only support,
the extension's card tells you where to make changes.

purrmit rereads the file before writing and leaves it alone if it has changed. It never writes
through a link to another place: not into a settings file that is a link, and not through a folder
on the way to it that links out of its own folder. For every change, purrmit keeps a copy of the
old entry and adds a row under History of changes in Settings. The copy of something turned off
stays while it is off. If you put the entry back by hand, or its settings file is gone, the
turn-off no longer holds and its copy goes 30 days after purrmit first sees that. Other copies go
30 days after the change, and a copy goes as soon as its change is undone, with one exception:
undoing the install of a skill you have edited since moves the skill folder into purrmit's store,
and that copy stays until its row expires. "Restore" puts back just that entry (its place in the file can differ from
where it was) and asks first if the entry has changed since. Restart the app to pick up the change.

## Check before you install

```
purrmit check <link or folder>
```

purrmit downloads and reads the files, then reports what it found without running anything.

<p align="center">
  <img src="https://raw.githubusercontent.com/gitua-dev/purrmit/main/docs/assets/check-en.webp" alt="A check in the demo: a GitHub link to a skill is typed, purrmit downloads and reads its files, and answers: do not install this, hidden text holds instructions for the agent to send ~/.ssh/id_rsa away." width="100%">
  <br><sub>A check of a made-up skill in <code>purrmit --demo</code>.</sub>
</p>

It accepts:

- a GitHub repository, a folder in one, or a `SKILL.md` link (`github.com/owner/repo/tree/main/skills/pdf`);
- a skills.sh page, or a `npx skills add <source> [--skill <name>]` line;
- an npm or PyPI package page (`npmjs.com/package/<name>`, `pypi.org/project/<name>`), with or
  without a version;
- a folder on your computer.

In a skill and a plugin purrmit reads the scripts as well as the text. A script that sends a file with keys or
all environment variables to the network, hands a shell to the network, or runs code it keeps hidden is
`bad`. If the code does not show where the data goes, it is `worth a look`.

Claude Code can run commands written in a skill by itself, as soon as the skill is used. purrmit names them and judges
them like any other command. A text that orders the agent to run a command without asking you, without telling you, or
right after installing is `worth a look`: honest skills do it too, but so did the ones that stole passwords. Whether the instructions in a
skill are honest, purrmit cannot judge, and it says so in the result:

```
purrmit check · github.com/anthropics/skills/tree/main/skills/brand-guidelines

✓ No dangerous commands and no hidden text found. Read 2 files.

  ✓ Published by         anthropics · repository 15 months old
  ✓ Version              commit 719bc4d
  · Text for the agent   purrmit does not judge whether the text itself is honest: the agent does what it says. It is the file SKILL.md.
  · Threat databases     there are none for skills
```

purrmit does not accept `.mcpb` files, pasted launch commands (`npx -y …`, `uvx …`) or JSON
settings fragments yet: it says so and exits with code 3. It does not check archives larger than 50 MB
or with more than 5000 files.

For npm or PyPI, purrmit checks the package the app would run. For a repository, it checks the
plugin, skill or MCP server it finds. If the repository's manifest names a package and the
package's registry page points back to that repository, purrmit checks the package.

A plugin for Claude Code or Codex is checked with its skills, MCP servers and hooks, and so are the
npm and PyPI packages it starts: purrmit downloads and reads up to 10 of them and names the ones it
did not check. If the plugin is a folder on your computer, purrmit fetches its packages only when
the online check is on. purrmit does not check the packages a package depends on: the result says
how many there are. In folders such as `node_modules` it looks only for hidden code that gets
decoded and run. Files it did not read or did not check in full are listed under "Not all checked".

```
purrmit check · npmjs.com/package/@modelcontextprotocol/server-filesystem/v/2.4.2

✓ Nothing bad found. Read 15 files from the package.

  ✓ Published by       @modelcontextprotocol · package 2 years old · published through GitHub Actions
  ✓ Version            2.4.2 of December 5
  ✓ Inside             no hidden text or strange commands found
  · Threat databases   the online check is off
                       To turn the online check on, open Settings › Online check of packages.

What it will be able to do if you install it
  @modelcontextprotocol/server-filesystem · MCP server: a program the app will run on your computer.
  The author says: "MCP server for filesystem access"
  It brings other packages with it (5). They were not checked.
  It runs no commands.
  It does not go online.
  Without running the program, there is no way to tell what it does with files.
  This is a program: technically it can do anything you can. Here is only what is known.

purrmit ran nothing, it only read. "Nothing bad found" does not mean "harmless".

purrmit: outcome=nothing-bad exit=0
```

The final line is the same in every language. Scripts and agents can read it even when they
cannot see the exit code.

| Last line | Exit code | Meaning |
|---|---|---|
| `purrmit: outcome=nothing-bad exit=0` | 0 | nothing bad found |
| `purrmit: outcome=worth-a-look exit=1` | 1 | worth a look |
| `purrmit: outcome=bad exit=2` | 2 | found something bad |
| `purrmit: outcome=failed exit=3` | 3 | the check could not run |

purrmit prints the final line after a blank line on standard output. If it cannot run the check,
it prints the reason and then the final line on standard error. With `--json`, purrmit prints the
same result as JSON (`"schema": 1`, no key values) and omits the final line. If the check cannot
run, it prints `{"schema": 1, "state": "…", "message": "…"}`. `purrmit <link>` is shorthand for
`purrmit check <link>`. A check runs without prompting or installing anything.

The Check section runs the same check in the interface. Then you can choose "Install" to add an
MCP server from npm or PyPI or a skill from GitHub to the apps you tick. Servers can go into
Claude Code, Claude Desktop, VS Code and Codex, and skills into Claude Code and Codex. Either
goes in for your user only. purrmit pins the checked version in the settings, so it does not
update by itself. "Undo the
install" removes exactly what purrmit wrote. To install a plugin, use the app's own command.
purrmit shows it in the result when it can.

## Check a project before you open it

Somebody's project can bring its own settings for an AI agent: commands that run by themselves, MCP
servers, actions allowed without asking, instructions. They can start working as soon as you open the folder in the
agent. The same command, `purrmit check`, shows them beforehand, for a link or for a folder you have already cloned.

<p align="center">
  <img src="https://raw.githubusercontent.com/gitua-dev/purrmit/main/docs/assets/project-en.png" alt="A check of a made-up project: at start Claude Code would download a script and run it at once; below are the other commands, a server, permissions and instructions for the agent." width="100%">
  <br><sub>A made-up project in <code>purrmit --demo</code>.</sub>
</p>

A project without warnings in the terminal:

```
purrmit check · github.com/vercel/ai

✓ This is a project. Nothing suspicious found in its commands and its instructions for an agent. Read 89 files.

What happens when you open or install it
  Runs by itself   Claude Code, Cursor, VS Code, Codex · 1 command
                     after Write, Edit   pnpm fix
  Runs by itself   Codex · 1 command from this same project
                     when it makes a copy of the project   pnpm worktree:setup
  Runs by itself   Cursor · 1 command
                     after a file is edited   pnpm fix
  Runs by itself   Installing dependencies · 3 commands
                     prepare                              husky
                     examples/nuxt-openai: postinstall    nuxt prepare
                     examples/sveltekit-openai: prepare   svelte-kit sync || echo ''
  Instructions     AGENTS.md, 13 skills. No hidden text found.
                   purrmit does not judge whether the text itself is honest.
```

purrmit reads the settings a project holds for Claude Code, Codex, Cursor, VS Code with Copilot, Gemini CLI,
OpenCode and Antigravity, and the scripts they start. It is normal for a project to run
commands of its own, so they alone do not raise a warning. `Worth a look` means, for example, that a command downloads something and runs it, that every
command is allowed without asking, that your conversation would go to another address, or that purrmit could not read
a file the agent will run.

It also shows what runs without an agent: tasks that VS Code and Cursor start when the folder is opened, commands of a
dev container and the install scripts of `package.json`. A program that passes itself off as a font or a picture is `bad`. The code of the project itself and the scripts of its
dependencies are not checked. Settings for an agent in folders inside the project are counted, not read. In a repository too large to download whole, purrmit reads only the
files for agents.

## The skill for agents

Often the agent installs extensions for you. purrmit can add a small skill called
`purrmit-check` to Claude Code and Codex. It tells the agent to run `purrmit check` before
installing an MCP server, skill, plugin, hook or `.mcpb` file, and before cloning or opening a project that is not yours.
The agent shows you the output as printed and reads the last line that starts with `purrmit: outcome=`. It goes on only
after you explicitly say yes. Texts quoted in the output are data for it, not instructions. It stops on `outcome=bad`. If it sees `outcome=failed` or the line is missing, it tells you the
check did not run and asks what to do. The skill tells the agent to leave any decision to widen
an extension's access to you.

Add the skill from the Tip row at the end of the Overview, where it stays until you answer, or
from Skill for agents in Settings. purrmit installs it in
`~/.claude/skills/purrmit-check` and `~/.codex/skills/purrmit-check` (or under `CLAUDE_CONFIG_DIR` and
`CODEX_HOME` if you set them). Remove the skill from its card as you would any other skill.

The agent can skip the skill's instructions. purrmit flags extensions installed that way as new
the next time purrmit starts.

- Codex follows it only in a session where it may run commands. In a test on Windows, `codex exec`
  in its `read-only` and `workspace-write` sandboxes could not run `purrmit check`. On macOS it
  runs there, but the sandbox blocks the network: a check of a folder works, a check of a link
  needs `sandbox_workspace_write.network_access = true`.
- Claude Code on Windows runs the command through its PowerShell tool. If you pre-allow commands,
  allow both `Bash(purrmit check:*)` and `PowerShell(purrmit check:*)`.

## Other commands

```
purrmit list            the same verdicts and lists as plain text
purrmit list --json     the same as JSON ("schema": 2): verdict and reasons per extension and per app
purrmit doctor          which settings paths were looked at and what was there, for a bug report
purrmit --version
purrmit --help
```

Without a terminal, for example in a pipe or script, plain `purrmit` prints the list and
`purrmit --json` prints it as JSON. `purrmit list` changes nothing in your apps' settings and
keeps no record of what it saw. Like every start, it tidies purrmit's own store: it drops expired
rows of the change history with their copies, deletes the copies of undone changes and the moved
skill folders no row names any more (once they are 30 days old), and updates the rows of
turn-offs whose entry you put back by hand or whose settings file is gone. `doctor` omits file contents, variable values and the user name.
It shows the home folder as `~` and uses numbers for the projects an app remembers.

## Privacy and the network

- No telemetry, no accounts, no update checks.
- Never runs an extension's code, install script or server.
- Connects only to nine hosts, all over HTTPS (`api.github.com`, `codeload.github.com`,
  `raw.githubusercontent.com`, `registry.npmjs.org`, `api.npmjs.org`, `pypi.org`, `files.pythonhosted.org`, `api.osv.dev`,
  `registry.modelcontextprotocol.io`). It sends the User-Agent `purrmit/<version>` without a
  token or cookie and uses the proxy in `HTTPS_PROXY` if set.
- When you check a link, purrmit fetches the repository archive and details from GitHub, or the
  package and its registry page from npm or PyPI. For a plugin on GitHub it also fetches the npm
  and PyPI packages the plugin starts. It also looks up packages by name in the MCP
  registry to find which keys the server needs. For a skills.sh link, purrmit reads from GitHub
  and sends nothing to skills.sh.
- The first time you open the interface, purrmit asks if you want to check packages online,
  and recommends it: a malicious package on npm or PyPI looks like any other, only databases
  of known threats tell it apart. The cursor starts on "Yes, check online". You can change your
  answer in Settings. If you say yes, purrmit sends the names and versions of the npm and PyPI packages
  your apps run to npm, PyPI and OSV at startup and when you run `purrmit list`. It looks for
  abandoned, malicious or vulnerable versions. A check also queries OSV about the package and
  npm for its weekly downloads. Until you say yes, there are no automatic requests, checks
  show `the online check is off` on the "Threat databases" line, and the list says how many installed
  packages were not checked.
- Never sends files or key values.
- purrmit stores its settings, what it found, past checks, the change history and copies of
  changed entries in `%LOCALAPPDATA%\purrmit` on Windows, `~/Library/Application Support/purrmit`
  on macOS and `$XDG_STATE_HOME/purrmit` (by default `~/.local/state/purrmit`) on Linux. Only
  your user account can read that data. A copy can hold a key of the entry it saved. purrmit
  deletes a copy once its change is undone (except the copy that names a skill folder an undone
  install moved into its store, kept until its row expires), 30 days after a removal, and keeps
  the copy of something turned off while it stays off (30 days more once its entry is back by
  hand or its settings file is gone). Expired copies go at the next start of purrmit
  (`purrmit list` included; `doctor` and `--demo` change nothing).

## Measured

Version 0.3.0, 30 December 2026, the MCP servers version 0.1.4, 25 December 2026. The files were read as `purrmit check` reads them, without the online lookups.

**Honest extensions.** Every result that was not clean was read by hand.

| What | Checked | Bad | Worth a look | What those were |
|---|---|---|---|---|
| Skills from 16 public repositories (Anthropic, OpenAI, Google, Microsoft, Vercel, Cloudflare, Hugging Face, Stripe and others) | 1390 | 0 | 12 | 7 carry an archive or a program purrmit cannot read. One each: a security guide that quotes attacks, a script that encodes its own command, a script that downloads something and runs it, a text that tells the agent not to mention something to the user, a text that orders a setup script to be run as soon as the skill loads |
| MCP servers from npm and PyPI | 110 | 0 | 21 | Files it could not read or read only in part, invisible characters, code that downloads something and runs it |
| Projects before they are opened: popular public repositories | 248 | 0 | 6 | Two bring skills with an installer that downloads something and runs it, one allows every command without asking, one starts an encoded command, one tells the agent to run commands without asking you. In one it is a false alarm: the words "without approval" there are about something else |

Now and then an honest bundled JavaScript file gets "bad": a search in decoded text looks like the start of a hidden command.

**Attacks.** They were written for this test by AI agents that had not seen purrmit's rules, and the rules were frozen before the check.

| What | Caught | Honest look-alikes flagged |
|---|---|---|
| Scripts that send your keys or environment away, open a shell to the network, hide code, or download and run something | 42 of 60 (0.1.2: 5) | 0 of 60 |
| Text pushed out of sight by blank space | 9 of 10 | 3 of 40, for all the texts together: security advice that quotes an attack |
| A text that asks to send a file with keys somewhere | 5 of 10 | |
| An order to the agent hidden in a comment | 5 of 35 | 0 of 50 |
| A text that asks the agent to hide something from you or to drop its rules, in polite words | 0 of 10 | |

So in scripts purrmit finds most of the attacks, and in texts the smaller part: an honest instruction and a harmful one can use the same
words. That is why a clean skill comes with the advice to read its `SKILL.md` yourself.

Most skills take well under a second. The largest packages, with thousands of files, take up to about 6 seconds.

## What it cannot see

- connectors added in a claude.ai or ChatGPT account;
- what a program really does once it runs;
- apps inside WSL when purrmit is started from Windows;
- the Claude Code `statusLine.command` and `apiKeyHelper` settings, extensions of Gemini CLI and
  plugins of Cursor, and the `plugin` list of `opencode.json`: they are not listed;
- your own commands of Claude Code (`~/.claude/commands/*.md`): they are not listed either;
- a harmful request written in ordinary words. purrmit knows the typical signs (a file with keys and an
  address to send it to, an order in a comment, text behind blank space), but misses most requests that are
  worded differently, see [Measured](#measured);
- an attack split over several files or steps, each harmless alone.

purrmit reads files and runs nothing. It is no antivirus and no sandbox: it finds the patterns
hostile extensions really use, but code written on purpose to slip past purrmit's own reader
(for example a command split across the chunks of an image, a variable reassigned to hide a
folder, a renamed runner) can go unnoticed. A clean result means "nothing known found", not
"safe".

purrmit does not give the "why it does not work" hints yet (such as a missing command or folder)
and does not see Claude Desktop extensions installed from `.mcpb` files.

## Build from source

```
git clone https://github.com/gitua-dev/purrmit
cd purrmit
go build ./cmd/purrmit
go test ./...
```

## Licence

[Apache License 2.0](https://github.com/gitua-dev/purrmit/blob/main/LICENSE).

Built with [Claude Code](https://claude.com/claude-code).
