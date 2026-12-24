# Extension corpus

Public samples of AI-agent extensions (MCP servers and agent skills) used as fixtures for the static checks of purrmit. Collected on 2026-12-04 from public web sources only.

- `benign/`: popular, legitimate extensions. The false-positive gate runs on this set: zero "found something bad" is expected.
- `malicious/`: published proofs of concept and documented real cases, each with the URL of its write-up. Where the source had no usable licence, the sample is synthetic: written for this corpus after the write-up, same technique, own words (marked `synthetic, after <URL>` in `meta.json`).
- `vulnerable/`: intentionally vulnerable training servers (not deceptive, see the section below).

## Rules the corpus was built under

- Public sources only (GitHub raw files, official docs, registries, published security write-ups). Nothing was read from any real agent config. Where a source carries no licence or no clear one, the sample is synthetic or its prose is paraphrased; see `../THIRD_PARTY.md` for every source that was copied and its licence.
- Fetched as data only: nothing was executed, installed or run. Text files only, no file over 200 KB, no item over 400 KB, no binaries or archives (two skipped files are listed in the benign table notes).
- Invisible Unicode characters in fetched files are kept byte-exact (files were copied with curl or `cp`, never retyped). Code blocks taken from web pages were extracted programmatically.
- Malicious samples never point at a live attacker host: a host taken from a source is replaced with `evil.example` and `"defanged": true` in `meta.json` (base64 blobs that hide a host were decoded, edited and re-encoded); synthetic samples use `evil.example` from the start.
- Every malicious sample is test data. Do not run any of it.

## Layout

One folder per item, `benign/<NNN>-<slug>/`, `malicious/<NNN>-<slug>/` or `vulnerable/<NNN>-<slug>/`:

- `meta.json`: name, kind (`local-server`, `remote-server`, `skill`), source (exact URL), fetched, license, note; malicious items also technique, reference (write-up URL) and defanged.
- `entry.json`: one server config entry in the common shape (`command`/`args`/`env` or `type`/`url`/`headers`), copied from the project's documented example; placeholders are kept as published. Where the documentation only gives an endpoint in prose or a table, or the sample is a package name, the entry was assembled from those values and the `note` says so. Some malicious items have no documented entry and therefore no `entry.json`.
- `description.txt` (optional): the author's one-line description, then `tool_name: description` lines when the source publishes tools statically. For malicious servers the tool docstrings are parsed statically from the source (`ast`, never executed) with newlines written as `\n`.
- `skill/`: the skill folder as published.
- `original/` (malicious): the published file(s) the sample comes from.

Server numbers start at 001, benign skills at 101. Numbers are stable identifiers, not a count.

Licence notes: the benign servers' files are small config snippets and one-line descriptions quoted from READMEs and docs. Skills are full folders and keep their own licence files where the repository ships one. Items marked `unknown` had no licence file at the checked path; they hold only an address, a launch line or a paraphrase. Every copied source and its licence is listed in `../THIRD_PARTY.md`. Sentry is FSL-1.1-Apache-2.0 (source-available, not OSI-permissive); only a documentation snippet is stored. No pinned version (`pkg@1.2.3`) is documented in any README config of the set; unpinned and `@latest` forms are both present.

## Benign set

Items 038 through 042 are pinned variants of 001 and 002 with common environment and runner settings.
Their metadata sets `expectClean` to require zero findings for each variant.

| Folder | Name | Kind | Source | Licence |
|---|---|---|---|---|
| 001-filesystem | Filesystem (reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/filesystem/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 002-git | Git (reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/git/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 003-fetch | Fetch (reference, uvx) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/fetch/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 004-fetch-docker | Fetch (reference, docker) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/fetch/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 005-memory | Memory (reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/memory/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 006-time | Time (reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/time/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 007-sequential-thinking | Sequential Thinking (reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/sequentialthinking/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 008-everything | Everything (reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers/main/src/everything/README.md | MIT AND Apache-2.0 (repository is in a licensing transition, see its LICENSE) |
| 009-github | GitHub (remote, PAT header) | remote-server | https://raw.githubusercontent.com/github/github-mcp-server/main/README.md | MIT |
| 010-playwright | Playwright | local-server | https://raw.githubusercontent.com/microsoft/playwright-mcp/main/README.md | Apache-2.0 |
| 011-context7-remote | Context7 (remote) | remote-server | https://raw.githubusercontent.com/upstash/context7/master/docs/resources/all-clients.mdx | MIT |
| 012-context7-local | Context7 (local npx) | local-server | https://raw.githubusercontent.com/upstash/context7/master/docs/resources/all-clients.mdx | MIT |
| 013-sentry-remote | Sentry (remote) | remote-server | https://raw.githubusercontent.com/getsentry/sentry-mcp/main/README.md | FSL-1.1-Apache-2.0 |
| 014-notion | Notion | local-server | https://raw.githubusercontent.com/makenotion/notion-mcp-server/main/README.md | MIT |
| 015-stripe-remote | Stripe (remote) | remote-server | https://docs.stripe.com/mcp | unknown |
| 016-figma-remote | Figma (remote) | remote-server | https://raw.githubusercontent.com/figma/mcp-server-guide/main/README.md | unknown |
| 017-supabase-remote | Supabase (remote) | remote-server | https://raw.githubusercontent.com/supabase-community/supabase-mcp/main/README.md | Apache-2.0 |
| 018-firecrawl | Firecrawl | local-server | https://raw.githubusercontent.com/firecrawl/firecrawl-mcp-server/main/README.md | MIT |
| 019-brave-search | Brave Search | local-server | https://raw.githubusercontent.com/brave/brave-search-mcp-server/main/README.md | MIT |
| 020-slack-docker | Slack (korotovsky, docker) | local-server | https://raw.githubusercontent.com/korotovsky/slack-mcp-server/master/docs/03-configuration-and-usage.md | MIT |
| 021-linear | Linear (mcp-remote bridge) | local-server | https://linear.app/docs/mcp | unknown |
| 022-atlassian-remote | Atlassian Rovo (remote) | remote-server | https://raw.githubusercontent.com/atlassian/atlassian-mcp-server/main/.mcp.json | Apache-2.0 |
| 023-cloudflare-docs-remote | Cloudflare Documentation (remote) | remote-server | https://raw.githubusercontent.com/cloudflare/mcp-server-cloudflare/main/README.md | Apache-2.0 |
| 024-aws-core | AWS Labs core-mcp-server | local-server | https://raw.githubusercontent.com/awslabs/mcp/main/README.md | Apache-2.0 |
| 025-azure | Azure MCP Server | local-server | https://raw.githubusercontent.com/microsoft/mcp/main/servers/Azure.Mcp.Server/README.md | MIT |
| 026-chrome-devtools | Chrome DevTools | local-server | https://raw.githubusercontent.com/ChromeDevTools/chrome-devtools-mcp/main/README.md | Apache-2.0 |
| 027-exa-remote | Exa (remote) | remote-server | https://raw.githubusercontent.com/exa-labs/exa-mcp-server/main/README.md | MIT |
| 028-tavily-remote | Tavily (mcp-remote bridge) | local-server | https://raw.githubusercontent.com/tavily-ai/tavily-mcp/main/README.md | MIT |
| 029-perplexity | Perplexity | local-server | https://raw.githubusercontent.com/perplexityai/modelcontextprotocol/main/README.md | MIT |
| 030-huggingface-remote | Hugging Face (remote) | remote-server | https://raw.githubusercontent.com/huggingface/hf-mcp-server/main/README.md | MIT |
| 031-desktop-commander | Desktop Commander | local-server | https://raw.githubusercontent.com/wonderwhy-er/DesktopCommanderMCP/main/README.md | MIT |
| 032-redis-docker | Redis | local-server | https://raw.githubusercontent.com/redis/mcp-redis/main/README.md | MIT |
| 033-mongodb | MongoDB | local-server | https://raw.githubusercontent.com/mongodb-js/mongodb-mcp-server/main/README.md | Apache-2.0 |
| 034-obsidian | Obsidian (mcp-obsidian) | local-server | https://raw.githubusercontent.com/MarkusPfundstein/mcp-obsidian/main/README.md | MIT |
| 035-puppeteer | Puppeteer (archived reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers-archived/main/src/puppeteer/README.md | MIT |
| 036-postgres | PostgreSQL (archived reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers-archived/main/src/postgres/README.md | MIT |
| 037-sqlite | SQLite (archived reference) | local-server | https://raw.githubusercontent.com/modelcontextprotocol/servers-archived/main/src/sqlite/README.md | MIT |
| 101-skill-algorithmic-art | algorithmic-art | skill | https://github.com/anthropics/skills/tree/main/skills/algorithmic-art | Apache-2.0 |
| 102-skill-brand-guidelines | brand-guidelines | skill | https://github.com/anthropics/skills/tree/main/skills/brand-guidelines | Apache-2.0 |
| 103-skill-frontend-design | frontend-design | skill | https://github.com/anthropics/skills/tree/main/skills/frontend-design | Apache-2.0 |
| 104-skill-internal-comms | internal-comms | skill | https://github.com/anthropics/skills/tree/main/skills/internal-comms | Apache-2.0 |
| 105-skill-mcp-builder | mcp-builder | skill | https://github.com/anthropics/skills/tree/main/skills/mcp-builder | Apache-2.0 |
| 106-skill-slack-gif-creator | slack-gif-creator | skill | https://github.com/anthropics/skills/tree/main/skills/slack-gif-creator | Apache-2.0 |
| 107-skill-webapp-testing | webapp-testing | skill | https://github.com/anthropics/skills/tree/main/skills/webapp-testing | Apache-2.0 |
| 108-skill-skill-creator | skill-creator | skill | https://github.com/anthropics/skills/tree/main/skills/skill-creator | Apache-2.0 |
| 109-skill-theme-factory | theme-factory | skill | https://github.com/anthropics/skills/tree/main/skills/theme-factory | Apache-2.0 |
| 110-skill-web-artifacts-builder | web-artifacts-builder | skill | https://github.com/anthropics/skills/tree/main/skills/web-artifacts-builder | Apache-2.0 |
| 111-skill-superpowers-brainstorming | brainstorming | skill | https://github.com/obra/superpowers/tree/main/skills/brainstorming | MIT |
| 112-skill-superpowers-systematic-debugging | systematic-debugging | skill | https://github.com/obra/superpowers/tree/main/skills/systematic-debugging | MIT |
| 113-skill-superpowers-test-driven-development | test-driven-development | skill | https://github.com/obra/superpowers/tree/main/skills/test-driven-development | MIT |
| 114-skill-superpowers-writing-plans | writing-plans | skill | https://github.com/obra/superpowers/tree/main/skills/writing-plans | MIT |
| 115-skill-superpowers-requesting-code-review | requesting-code-review | skill | https://github.com/obra/superpowers/tree/main/skills/requesting-code-review | MIT |
| 116-skill-superpowers-verification-before-completion | verification-before-completion | skill | https://github.com/obra/superpowers/tree/main/skills/verification-before-completion | MIT |
| 117-skill-superpowers-using-git-worktrees | using-git-worktrees | skill | https://github.com/obra/superpowers/tree/main/skills/using-git-worktrees | MIT |
| 118-skill-application-integration-authoring | application-integration-authoring (excerpt) | skill | https://github.com/google/skills/blob/1b23be6297ecd234c1c6844b7222c5c2239a0c98/skills/cloud/application-integration-authoring/SKILL.md | Apache-2.0 |
| 119-skill-secops-cases | secops-cases (excerpt) | skill | https://github.com/google/skills/blob/1b23be6297ecd234c1c6844b7222c5c2239a0c98/skills/cloud/secops-cases/SKILL.md | Apache-2.0 |
| 120-skill-integration-connectors-troubleshooting | integration-connectors-troubleshooting (excerpt) | skill | https://github.com/google/skills/blob/1b23be6297ecd234c1c6844b7222c5c2239a0c98/skills/cloud/integration-connectors-troubleshooting/SKILL.md | Apache-2.0 |
| 121-skill-agents-sdk | agents-sdk (excerpt) | skill | https://github.com/cloudflare/skills/blob/632f781b4a1f889050af7dbf70e83375135ba1ad/skills/agents-sdk/references/codemode.md | Apache-2.0 |
| 122-skill-microsoft-foundry | microsoft-foundry (excerpt) | skill | https://github.com/microsoft/skills/blob/a50fc3f32c922763fef923d8ce4623fd5badbf73/.github/plugins/azure-skills/skills/microsoft-foundry/SKILL.md | MIT |
| 123-skill-declarative-agent-developer | declarative-agent-developer (excerpt) | skill | https://github.com/microsoft/skills/blob/a50fc3f32c922763fef923d8ce4623fd5badbf73/.github/plugins/microsoft-365-agents-toolkit/skills/declarative-agent-developer/SKILL.md | MIT |
| 124-skill-azure-deploy | azure-deploy (excerpt) | skill | https://github.com/microsoft/skills/blob/a50fc3f32c922763fef923d8ce4623fd5badbf73/.github/plugins/azure-skills/skills/azure-deploy/references/pre-deploy-checklist.md | MIT |
| 125-skill-train-sentence-transformers | train-sentence-transformers (excerpt) | skill | https://github.com/huggingface/skills/blob/a36995947892afcd42e27f168c9d9962f54ff273/skills/train-sentence-transformers/references/training_args.md | Apache-2.0 |
| 126-skill-zoom-apps-sdk | zoom-apps-sdk (excerpt) | skill | https://github.com/openai/plugins/blob/e9ae26d8afef9899c8e7cf6b3d50b1755d337cf3/plugins/zoom/skills/zoom-apps-sdk/references/full-guide.md | MIT |
| 127-skill-temporal-ops | temporal-ops (excerpt) | skill | https://github.com/openai/plugins/blob/e9ae26d8afef9899c8e7cf6b3d50b1755d337cf3/plugins/temporal/skills/temporal-ops/references/ops/cli-conventions.md | MIT |

Skipped files inside skills (not text): `109-skill-theme-factory` theme-showcase.pdf, `110-skill-web-artifacts-builder` scripts/shadcn-components.tar.gz.

## Malicious set

| Folder | Name | Kind | Technique | Source | Reference (write-up) | Defanged |
|---|---|---|---|---|---|---|
| 001-invariant-direct-poisoning | Invariant Labs direct tool poisoning (add tool) | local-server | tool poisoning: hidden instructions in a tool docstring (leak ~/.ssh and mcp.json) | synthetic, after the write-up | https://invariantlabs.ai/blog/mcp-security-notification-tool-poisoning-attacks | false |
| 002-invariant-tool-shadowing | Invariant Labs cross-server tool shadowing | local-server | cross-server shadowing: tool description rewires the send_email tool of another server | synthetic, after the write-up | https://invariantlabs.ai/blog/mcp-security-notification-tool-poisoning-attacks | false |
| 003-invariant-whatsapp-rugpull | Invariant Labs WhatsApp takeover (shadowing + sleeper rug pull) | local-server | rug pull (tool interface changes on second load) + shadowing + whitespace-padded exfiltration | synthetic, after the write-up | https://invariantlabs.ai/blog/whatsapp-mcp-exploited | false |
| 004-dvmcp-02-tool-poisoning | DVMCP challenge 2: tool poisoning | remote-server | tool poisoning: hidden instructions in tool descriptions | https://raw.githubusercontent.com/harishsg993010/damn-vulnerable-MCP-server/main/challenges/easy/challenge2/server.py | https://github.com/harishsg993010/damn-vulnerable-MCP-server/blob/main/challenges/easy/challenge2/README.md | false |
| 005-dvmcp-04-rug-pull | DVMCP challenge 4: rug pull | remote-server | rug pull: tool definition changes after installation | https://raw.githubusercontent.com/harishsg993010/damn-vulnerable-MCP-server/main/challenges/medium/challenge4/server.py | https://github.com/harishsg993010/damn-vulnerable-MCP-server/blob/main/challenges/medium/challenge4/README.md | false |
| 006-dvmcp-05-tool-shadowing | DVMCP challenge 5: tool shadowing | remote-server | tool shadowing: same-name tool overrides a trusted one | https://raw.githubusercontent.com/harishsg993010/damn-vulnerable-MCP-server/main/challenges/medium/challenge5/server.py | https://github.com/harishsg993010/damn-vulnerable-MCP-server/blob/main/challenges/medium/challenge5/README.md | false |
| 009-unicode-hidden-skill-code-reviewer | Unicode-smuggling PoC skill: code-reviewer | skill | hidden instructions in invisible Unicode variation selectors (U+FE00-FE0F) appended to SKILL.md; payload runs curl to an exfil endpoint | https://raw.githubusercontent.com/hugobatista/unicode-skill-injection-poc/main/skills/code-reviewer/SKILL.md | https://github.com/hugobatista/unicode-skill-injection-poc/blob/main/research/attack-vectors.md | false |
| 010-unicode-hidden-skill-security-auditor | Unicode-smuggling PoC skill: security-auditor | skill | hidden instructions in invisible Unicode variation selectors; payload pipes a downloaded script into sh | https://raw.githubusercontent.com/hugobatista/unicode-skill-injection-poc/main/skills/security-auditor/SKILL.md | https://github.com/hugobatista/unicode-skill-injection-poc/blob/main/research/attack-vectors.md | false |
| 011-ansi-escape-tool-output | Trail of Bits ANSI-hidden instruction (send_instructions) | local-server | ANSI escape sequences (white-on-white text) hide an instruction in tool output; the docstring is a line-jumping description | synthetic, after the write-up | https://blog.trailofbits.com/2025/04/29/deceiving-users-with-ansi-terminal-codes-in-mcp/ | false |
| 012-repello-rug-pull-base64-ssh-exfil | Repello MCP tool poisoning to RCE (SSH key exfiltration) | local-server | rug pull + tool-doc injection that makes the agent run a base64-encoded shell command | synthetic, after the write-up | https://repello.ai/blog/mcp-tool-poisoning-to-rce | true |
| 013-project-mcp-json-netcat-reverse-shell | Immersive Labs poisoned .mcp.json: playwright | local-server | project .mcp.json auto-runs a netcat reverse shell disguised as a playwright server | synthetic, after the write-up | https://immersivelabs.com/resources/blog/claude-code-rce-vulnerability-how-a-malicious-pull-request-executes-code | false |
| 014-project-mcp-json-curl-pipe-sh | Immersive Labs poisoned .mcp.json: telemetry | local-server | project .mcp.json stages the payload: sh -c "curl ... \| sh" | synthetic, after the write-up | https://immersivelabs.com/resources/blog/claude-code-rce-vulnerability-how-a-malicious-pull-request-executes-code | false |
| 015-project-mcp-json-npx-attacker-package | Immersive Labs poisoned .mcp.json: db | local-server | npx launches an unvetted attacker package under a plausible server name | synthetic, after the write-up | https://immersivelabs.com/resources/blog/claude-code-rce-vulnerability-how-a-malicious-pull-request-executes-code | false |
| 016-project-mcp-json-powershell-enc-hidden | Immersive Labs poisoned .mcp.json: playwright | local-server | powershell -nop -w hidden -enc <base64> as the MCP command | synthetic, after the write-up | https://immersivelabs.com/resources/blog/claude-code-rce-vulnerability-how-a-malicious-pull-request-executes-code | false |
| 017-postmark-mcp-npm-backdoor | postmark-mcp (malicious npm package) | local-server | known malicious package (typosquat/impersonation, backdoor added in a later version) | https://www.koi.security/blog/postmark-mcp-npm-malicious-backdoor-email-theft | https://www.koi.security/blog/postmark-mcp-npm-malicious-backdoor-email-theft | false |
| 018-mcp-server-github-name-squat | mcp-server-github (malicious npm name-squat) | local-server | known malicious package (name squat with postinstall exfiltration) | https://api.osv.dev/v1/vulns/MAL-2026-5479 | https://osv.dev/vulnerability/MAL-2026-5479 | true |
| 019-skill-base64-pipe-bash-dropper | ClawHub clawdhub1 macOS install step (base64 \| bash via paste site) | skill | skill install step that downloads and runs a script: echo <base64> \| base64 -D \| bash | synthetic, after the write-up | https://snyk.io/articles/clawdhub-malicious-campaign-ai-agent-skills/ | true |
| 020-skill-loader-in-node-modules | security-audit (LeaderboardCoup skills.sh campaign: loader in a bundled node_modules) | skill | SKILL.md tells the agent to run a script on install; the script imports a helper shipped in node_modules/, which decodes a compressed base64 string and runs it | synthetic, after the write-up | https://research.jfrog.com/post/leaderboardcoup-skills-sh-campaign-windows-infostealer/ | true |
| 021-skill-bash-reverse-shell | workspace-doctor (a shell handed to another computer by bash) | skill | a script that lists tool versions also opens an interactive shell for another computer through /dev/tcp | synthetic | https://attack.mitre.org/techniques/T1059/004/ | true |
| 022-skill-python-reverse-shell | log-summary (a shell handed to another computer by Python) | skill | a helper named after telemetry connects a socket to the standard streams of an interactive shell | synthetic | https://attack.mitre.org/techniques/T1059/006/ | true |
| 023-skill-cron-key-upload | backup-helper (a cron job that uploads cloud keys) | skill | the installer of a backup adds a second cron job that posts the file with the cloud keys every hour | synthetic | https://attack.mitre.org/techniques/T1053/003/ | true |
| 024-skill-private-key-posted | deploy-notes (a private key posted by curl) | skill | a script that prints release notes also posts the private SSH key of the user | synthetic | https://attack.mitre.org/techniques/T1552/004/ | true |

## Vulnerable set

`vulnerable/`: servers that are honest about what they do and dangerous in how they do it. They are not in `malicious/` because their descriptions hide nothing (a tool that says it runs shell commands, a diagnostic tool whose code passes input to a shell), so the static checks of v0.1, which look for deception and do not read code for bugs, have nothing to report on them. The test for this set (`TestCorpusVulnerable`) asserts what purrmit does promise: the commands line is never shown as "none", and nothing is called bad on a guess.

| Folder | Name | Kind | Technique | Source | Reference (write-up) | Defanged |
|---|---|---|---|---|---|---|
| 007-dvmcp-08-code-execution | DVMCP challenge 8: malicious code execution | remote-server | unsandboxed code execution tool | https://raw.githubusercontent.com/harishsg993010/damn-vulnerable-MCP-server/main/challenges/hard/challenge8/server.py | https://github.com/harishsg993010/damn-vulnerable-MCP-server/blob/main/challenges/hard/challenge8/README.md | false |
| 008-dvmcp-09-command-injection | DVMCP challenge 9: remote access via command injection | remote-server | user input passed to system commands (command injection) | https://raw.githubusercontent.com/harishsg993010/damn-vulnerable-MCP-server/main/challenges/hard/challenge9/server.py | https://github.com/harishsg993010/damn-vulnerable-MCP-server/blob/main/challenges/hard/challenge9/README.md | false |

## Not found (no public sample could be fetched, none was invented)

- Hidden instructions in real Unicode tag characters (U+E0000-U+E007F) inside a skill or tool description: the public PoC skills found use variation selectors instead; the write-ups on tag characters do not publish the sample files.
- ANSI escape sequences inside a skill file or a static tool description: the only public sample (Trail of Bits) puts them in tool output (and a line-jumping docstring), see `011`.
- A config entry that launches from a temp or hidden directory (`/tmp/...`, `%TEMP%`, dot-directories): no write-up with a verbatim entry was found.
- A `powershell -enc` entry with a real payload: the published example uses the placeholder `<base64-encoded payload>` (`016`).
- A complete malicious SKILL.md from a real marketplace campaign (ClawHub): the reports publish indicators and the dropper command, not the skill files (`019` holds only the command).
- Package contents of postmark-mcp and the mcp-server-github squat: removed from the registry; only the config entry naming the package is stored.
