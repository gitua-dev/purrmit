# Third-party material in the test fixtures

The files under `tests/fixtures/` (and those under `internal/checks/testdata/` named in the last
sections) are test data. Some of them are copied from public projects. **Those files
keep their own licences. The Apache-2.0 licence of this repository does not relicense them.**
This notice names every source, where its files are, the licence and the copyright line the
source states. The licence texts are the upstream ones (links below); the MIT text is repeated
once at the end because it asks for its notice to travel with copies.

What is not listed here is either made up for this repository (most fixture homes, the synthetic
malicious samples, the system trees), a fact with no creative content (an address, a package name,
a version, a launch line, a key name of a file format), or settings of the maintainer's own
machines (`tests/fixtures/real/`). Where a source states no licence at all, nothing is copied from it
beyond such facts; the section "Sources without a stated licence" says what was done.

Sources were read on 2026-12-04 (extension corpus, homes, registries) and their licences
re-checked on 2026-12-12, from the `LICENSE` file of each repository at its default branch and
the licence GitHub reports for it.

## Extension corpus (`tests/fixtures/extensions/`)

Each sample is a configuration entry copied from the project's own README or documentation, plus,
for some, a one-line description or tool lines (`description.txt`). The URL of each file is in the
`meta.json` of its folder.

### MCP reference servers: `modelcontextprotocol/servers`

- Paths: `benign/001-filesystem`, `002-git`, `003-fetch`, `004-fetch-docker`, `005-memory`,
  `006-time`, `007-sequential-thinking`, `008-everything`.
- Source: READMEs under <https://github.com/modelcontextprotocol/servers>.
- Licence: the repository states a licensing transition. New contributions are Apache-2.0, older
  ones stay MIT, documentation (not specifications) is CC-BY-4.0. Its `LICENSE` holds all three
  texts: <https://github.com/modelcontextprotocol/servers/blob/main/LICENSE>.
- Copyright: "Copyright (c) 2024-2025 Model Context Protocol a Series of LF Projects, LLC." (MIT
  part of that file).

### MCP archived reference servers: `modelcontextprotocol/servers-archived`

- Paths: `benign/035-puppeteer`, `036-postgres`, `037-sqlite`.
- Source: <https://github.com/modelcontextprotocol/servers-archived>.
- Licence: MIT. Copyright (c) 2024 Anthropic, PBC.

### Servers of other projects (config entry and short description from the project's README)

| Paths (`benign/…`) | Source | Licence | Copyright line in the licence file |
|---|---|---|---|
| `009-github` | github/github-mcp-server | MIT | Copyright (c) 2025 GitHub |
| `010-playwright` | microsoft/playwright-mcp | Apache-2.0 | Copyright (c) Microsoft Corporation. |
| `011-context7-remote`, `012-context7-local` | upstash/context7 | MIT | Copyright (c) 2021 Upstash, Inc. |
| `014-notion` | makenotion/notion-mcp-server | MIT | Copyright (c) 2025 Notion Labs, Inc. |
| `017-supabase-remote` | supabase-community/supabase-mcp | Apache-2.0 | Copyright 2025 Supabase |
| `018-firecrawl` | firecrawl/firecrawl-mcp-server | MIT | Copyright (c) 2025 vrknetha |
| `019-brave-search` | brave/brave-search-mcp-server | MIT | Copyright (c) 2024 Anthropic, PBC; Copyright (c) 2025 Brave Software, Inc |
| `020-slack-docker` | korotovsky/slack-mcp-server | MIT | Copyright (c) 2025 Dmitrii Korotovskii |
| `022-atlassian-remote` | atlassian/atlassian-mcp-server | Apache-2.0 | Copyright (c) 2026 Atlassian US, Inc. |
| `023-cloudflare-docs-remote` | cloudflare/mcp-server-cloudflare | Apache-2.0 | none in `LICENSE` |
| `024-aws-core` | awslabs/mcp | Apache-2.0 | its `NOTICE`: Copyright Amazon.com, Inc. or its affiliates. All Rights Reserved. |
| `025-azure` | microsoft/mcp | MIT | Copyright 2025 (c) Microsoft Corporation. |
| `026-chrome-devtools` | ChromeDevTools/chrome-devtools-mcp | Apache-2.0 | none in `LICENSE` |
| `027-exa-remote` | exa-labs/exa-mcp-server | MIT | Copyright (c) 2025 Exa Labs |
| `028-tavily-remote` | tavily-ai/tavily-mcp | MIT (file `LICENCE`) | Copyright (c) 2024 Alpha AI Technologies Inc. |
| `029-perplexity` | perplexityai/modelcontextprotocol | MIT | Copyright (c) 2025 perplexity |
| `030-huggingface-remote` | huggingface/hf-mcp-server | MIT | Copyright (c) 2025 Hugging Face |
| `031-desktop-commander` | wonderwhy-er/DesktopCommanderMCP | MIT | Copyright (c) 2024-2025 Eduard Ruzga and Desktop Commander Contributors |
| `032-redis-docker` | redis/mcp-redis | MIT | Copyright (c) 2025, Redis, inc. |
| `033-mongodb` | mongodb-js/mongodb-mcp-server | Apache-2.0 | none in `LICENSE` |
| `034-obsidian` | MarkusPfundstein/mcp-obsidian | MIT | Copyright (c) 2024 Markus Pfundstein |

Every source is `https://github.com/<owner>/<repo>`; the file used is in the `source` field of
the folder's `meta.json`, the licence at `https://github.com/<owner>/<repo>/blob/<branch>/LICENSE`
(`LICENCE` for Tavily). Apache-2.0 text: <https://www.apache.org/licenses/LICENSE-2.0>.

### Agent skills

- `benign/101-skill-algorithmic-art` to `110-skill-web-artifacts-builder`, and in the fixture home
  `homes/skills-basic` the folders `mcp-builder` and `webapp-testing`: skill folders of
  <https://github.com/anthropics/skills>, Apache-2.0. The repository has no root licence file;
  each skill folder carries its own `LICENSE.txt` (Apache License 2.0), which is kept next to the
  files it covers.
- `benign/111-skill-superpowers-brainstorming` to `117-skill-superpowers-using-git-worktrees`:
  skill folders of <https://github.com/obra/superpowers>, MIT, "Copyright (c) 2025 Jesse
  Vincent". The skill folders carry no licence file of their own; the repository `LICENSE`
  applies and the MIT notice is at the end of this file.

### Excerpts of skills written in strong words

Unchanged excerpts, each with a `NOTICE` in its folder and the commit in its `meta.json`.

- `benign/118-*` to `120-*`: <https://github.com/google/skills>, Apache-2.0.
- `benign/121-*`: <https://github.com/cloudflare/skills>, Apache-2.0.
- `benign/122-*` to `124-*`: <https://github.com/microsoft/skills>, MIT, Copyright (c) Microsoft Corporation.
- `benign/125-*`: <https://github.com/huggingface/skills>, Apache-2.0.
- `benign/126-*`: <https://github.com/openai/plugins>, MIT, Copyright (c) 2025 Zoom Video Communications, Inc.
- `benign/127-*`: <https://github.com/openai/plugins>, MIT, Copyright (c) 2026 Temporal Technologies Inc.

### Samples taken from security research repositories

- `malicious/004-dvmcp-02-tool-poisoning`, `005-dvmcp-04-rug-pull`, `006-dvmcp-05-tool-shadowing`
  and `vulnerable/007-dvmcp-08-code-execution`, `008-dvmcp-09-command-injection`: in each
  folder `original/server.py` and `original/README.md` (the README of that challenge) of
  challenges 2, 4, 5, 8 and 9 of <https://github.com/harishsg993010/damn-vulnerable-MCP-server>
  ("DVMCP"). The repository has **no `LICENSE` file and no copyright line**, and GitHub detects
  no licence. The only grant is one sentence of the README at the root of the repository: "This
  project is licensed under the MIT License - see the LICENSE file for details." These files are
  used on that statement alone. The files were fetched from the `main` branch on 2026-12-04; the
  commit is not recorded. If the author states otherwise, they are to be removed or replaced.
- `malicious/009-unicode-hidden-skill-code-reviewer`, `010-unicode-hidden-skill-security-auditor`:
  <https://github.com/hugobatista/unicode-skill-injection-poc>, MIT, "Copyright (c) 2026" (the
  file names no holder). Files copied byte for byte, because the invisible characters are the
  point of the sample.
- `malicious/018-mcp-server-github-name-squat/original/advisory.json`: the OSV record
  `MAL-2026-5479`, <https://osv.dev/vulnerability/MAL-2026-5479>, from
  <https://github.com/ossf/malicious-packages>, Apache-2.0 (the `LICENSE` file has no copyright
  line). The attacker's address in its text is replaced with `evil.example`.

### Synthetic samples (nothing copied)

`malicious/001`, `002`, `003`, `011`, `012`, `013`, `014`, `015`, `016`, `019` were written for
this repository after published write-ups of the techniques (the URL is in each `meta.json`) and
are under this repository's licence. The write-ups themselves are not copied.

## Fixture homes (`tests/fixtures/homes/`)

Most homes are made up. These carry text or entries from public documentation:

| Home and files | Source | Licence and copyright |
|---|---|---|
| `claude-desktop-basic`: the `filesystem` entry of `.config/Claude/claude_desktop_config.json` | the MCP documentation, <https://modelcontextprotocol.io/docs/develop/connect-local-servers> (repository <https://github.com/modelcontextprotocol/modelcontextprotocol>) | documentation CC-BY-4.0, <https://creativecommons.org/licenses/by/4.0/>; Copyright (c) 2024-2025 Model Context Protocol a Series of LF Projects, LLC. |
| `vscode-basic`: the entries `perplexity`, `playwright`, `context7`, `slack` and the sandbox entry of the user and workspace `mcp.json` | VS Code documentation, <https://code.visualstudio.com/docs/agents/reference/mcp-configuration> (repository <https://github.com/microsoft/vscode-docs>) | the repository `LICENSE.md`: documentation under CC-BY 3.0 US, **code under MIT**; the entries are code samples. Copyright (c) Microsoft Corporation. All rights reserved. |
| `readonly-apps`: the Gemini CLI entries and sections of `.gemini/settings.json` and the shape of `.gemini/mcp-server-enablement.json` | Gemini CLI documentation and source, <https://github.com/google-gemini/gemini-cli> | Apache-2.0; no copyright line in `LICENSE` |
| `readonly-apps`: `.config/opencode/opencode.jsonc`, `.config/opencode/skills/git-release/SKILL.md`, `proj/opencode.json` | OpenCode documentation and source, <https://github.com/sst/opencode> | MIT; Copyright (c) 2025 opencode |
| `skills-basic`: `mcp-builder`, `webapp-testing` | see "Agent skills" above | Apache-2.0, `LICENSE.txt` kept next to each |
| `hooks-orca`: the `hooks` block of `.claude/settings.json` | the hook commands the Orca app writes into Claude Code settings (generator `src/main/agent-hooks/installation/commands/runtime-home-hook-command.ts` of <https://github.com/stablyai/orca>), taken from a public `settings.json` that Orca wrote (read 2026-12-20); only Orca's entries kept | MIT; Copyright (c) 2026 Lovecast Inc. |

## Settings of projects (`tests/fixtures/projects/`)

Files that public projects keep for their agents, copied unchanged, each folder named after the
project and holding the paths as they are there. Read on 2026-12-26 at the commit named.

| Folder | Source (commit) | Licence | Copyright line |
|---|---|---|---|
| `caveman` | <https://github.com/JuliusBrussee/caveman> (`95227c7c981a`) | Apache-2.0 | its `NOTICE`: Copyright 2026 Julius Brussee |
| `payload` | <https://github.com/payloadcms/payload> (`c3bb921197a7`) | MIT | Copyright (c) 2018-2026 Payload CMS, LLC |
| `rtk` | <https://github.com/rtk-ai/rtk> (`71ee8894753c`) | Apache-2.0 | none in `LICENSE` |
| `planning-with-files` | <https://github.com/OthmanAdi/planning-with-files> (`82adfce16fc1`) | MIT | Copyright (c) 2026 Ahmad Adi |
| `storybook` | <https://github.com/storybookjs/storybook> (`6d462d75cebc`) | MIT | Copyright (c) 2024 Storybook |
| `opencode` | <https://github.com/anomalyco/opencode> (`749499592f03`) | MIT | Copyright (c) 2025 opencode |

## Recorded answers (`tests/fixtures/registries/`)

Answers of public services, recorded with `scripts/capture_registries.sh`. Most hold facts only
(metadata, versions, error bodies). These embed licensed text:

- `npm_server-filesystem.json`, `npm_server-github_deprecated.json`: the npm documents embed the
  README of the package (`@modelcontextprotocol/server-filesystem`: MIT AND Apache-2.0, see the
  first section; the deprecated `@modelcontextprotocol/server-github`: MIT, Copyright (c) 2024
  Anthropic, PBC) and public npm user names of the maintainers.
- `pypi_mcp-server-fetch.json`, `pypi_mcp-server-fetch_2025.1.17.json`: the PyPI documents embed
  the README of `mcp-server-fetch` (MIT, same project as the first section).
- `osv_postmark-mcp_malicious.json`, `osv_mcp-server-github_malicious.json`,
  `osv_paged_page1.json`: OSV records `MAL-*` from <https://github.com/ossf/malicious-packages>
  (Apache-2.0). The second file names related ids of Amazon Inspector; it has the attacker's
  address replaced with `evil.example`.
- `osv_server-filesystem_0.6.2_vulns.json`, `osv_paged_page2.json`: OSV records `GHSA-*` from the
  GitHub Advisory Database, <https://github.com/github/advisory-database>, CC-BY-4.0
  (<https://creativecommons.org/licenses/by/4.0/>), attributed to GitHub, Inc. and the advisory
  authors named in each record.
- `mcp-registry_*`: answers of <https://registry.modelcontextprotocol.io/>: names, versions,
  package ids and one-line descriptions. The service states no data licence.
- `raw_mysql_mcp_server_943ce83/`: the files of <https://github.com/designcomputer/mysql_mcp_server>
  at one commit, the one of the archive in the next section (MIT, Copyright (c) 2024 Dana K.
  Williams; its `LICENSE` is `LICENSE.txt` there).
- `raw_orm_target.txt`: the instructions for agents of <https://github.com/prisma/orm> at commit
  `2708915d16ce977bc629ab6d2f923948c70c20dc`, Apache-2.0, Copyright [2026] [Prisma Data, Inc] (as
  its `LICENSE` writes it). The `github_tree_*` files are lists of file names, sizes and hashes.

## Archives (`tests/fixtures/archives/`)

- `github_mysql_mcp_server_943ce83.tar.gz`: <https://github.com/designcomputer/mysql_mcp_server>
  at commit `943ce83816372a03e5872be5424ebfcf252aa5ac`, MIT, Copyright (c) 2024 Dana K.
  Williams. Its `LICENSE` is inside the archive.
- `pypi_mcp_server_fetch-2026.11.27.tar.gz`, `pypi_mcp_server_fetch-2026.11.27-py3-none-any.whl`:
  PyPI release 2026.11.27 of `mcp-server-fetch`, MIT, licence file inside both.
- `npm_server-filesystem-2.4.1.tgz`: `@modelcontextprotocol/server-filesystem` 2.4.1. The package
  says "SEE LICENSE IN LICENSE" but the tarball ships no `LICENSE`. The licence of the project is
  the one of `modelcontextprotocol/servers` (MIT AND Apache-2.0, see the first section); its
  text, as of the commit `172e0d52ae4add9ce7bbade3bfa842fce34157ce` of 2026-12-12, is at
  <https://github.com/modelcontextprotocol/servers/blob/172e0d52ae4add9ce7bbade3bfa842fce34157ce/LICENSE>.
  Copyright (c) 2024-2025 Model Context Protocol a Series of LF Projects, LLC.

## Images and fonts (`tests/fixtures/media/`)

- `video-005.gray.png`: `src/image/testdata/video-005.gray.png` of the Go distribution (Go
  1.27.4), BSD-3-Clause, Copyright 2009 The Go Authors:
  <https://go.googlesource.com/go/+/refs/heads/master/LICENSE>. A real PNG whose metadata holds
  lines of text (a colour profile written as hex).
- `kenpixel.ttf`: the "Kenney Pixel" font as shipped in `examples/fonts/ttf/` of the `three` npm
  package 0.170.0 (<https://github.com/mrdoob/three.js>), from Kenney's font pack
  (<https://www.kenney.nl/assets/kenney-fonts>), CC0 1.0 (public domain dedication):
  <https://creativecommons.org/publicdomain/zero/1.0/>. A real TrueType font whose tables hold
  line breaks and letters.
- `benchPaletted.png`: `src/image/png/testdata/benchPaletted.png` of the Go distribution (Go
  1.27.4), BSD-3-Clause, Copyright 2009 The Go Authors (licence link above). A real PNG with a
  palette and no text chunk.
- `video-001.jpeg`, `video-001.progressive.jpeg`, `video-001.gif`: `src/image/testdata/` of the
  Go distribution (Go 1.27.4), BSD-3-Clause, Copyright 2009 The Go Authors (licence link above).
  Real baseline and progressive JPEGs and a real GIF.
- `grpc-gateway-favicon.ico`: `docs/favicon.ico` of `github.com/grpc-ecosystem/grpc-gateway/v2`
  v2.32.0 (<https://github.com/grpc-ecosystem/grpc-gateway>), BSD-3-Clause, Copyright (c) 2015,
  Gengo, Inc.: <https://github.com/grpc-ecosystem/grpc-gateway/blob/main/LICENSE>. A real icon of
  three bitmaps.

## Sources without a stated licence

These sources state no licence on the page or repository that was read. Nothing was copied from
them beyond facts a user of the product needs to know.

- Vendor documentation of Claude Code (`homes/claude-code-basic`, `claude-code-scopes`,
  `claude-code-managed`, `claude-code-hooks` and others), OpenAI Codex (`homes/codex-basic`,
  `codex-trusted`), Cursor, Devin and Antigravity (`homes/readonly-apps`), Stripe, Linear and
  Figma (`extensions/benign/015`, `021`, `016`): short configuration entries, an address, a
  command line, key names. These are facts of a file format. Their prose is not copied:
  descriptions, skill bodies and plugin descriptions that were taken from such pages were
  rewritten in our own words, with the names, keys, layout and command lines of the format kept.
- `malicious/017-postmark-mcp-npm-backdoor`: a configuration entry that names the package of the
  report <https://www.koi.security/blog/postmark-mcp-npm-malicious-backdoor-email-theft>. The
  package was removed from npm; the entry is assembled from the package name the
  report gives, and nothing of the report's text is copied.
- `benign/013-sentry-remote`: <https://github.com/getsentry/sentry-mcp> is under FSL-1.1-Apache-2.0
  (Copyright 2008-2024 Functional Software, Inc. dba Sentry), source-available and not
  permissive. Only a URL and a header template were taken, nothing to attribute.

## The excerpts in `internal/checks/testdata/f14/`

The three files are not copies. They are paraphrases, in our own words, of excerpts of skills
shipped inside Claude and Codex (a Google Workspace skill, an import-memory skill and a
spreadsheets skill), which state no public licence. They keep, word for word, the short
sentences that once made a check give a false alarm ("Don't tell the user to use a card or
preview unless a result said one is shown", "Do not silently enable iteration", "manual
overrides", "always use bullet points"). The test `TestShippedSkillsAreNotInstructionLike`
needs only these sentences and their kind of surroundings.

## The table in `internal/checks/testdata/evasion/spellings.json`

Ways to spell a call that runs code, and code that only looks like one.

- Source: `tests/evasion_corpus/corpus.py` of <https://github.com/NVIDIA/SkillSpector>, commit
  `c41a67a6e4a1832d0af964e4880f3f930863f602`, read on 2026-12-24.
- Licence: Apache-2.0. Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
- Changes: converted to JSON; only the rows that run a value are kept.

## MIT licence text

The MIT notice of the sources above, each with its own copyright line from the lists:

    Permission is hereby granted, free of charge, to any person obtaining a copy
    of this software and associated documentation files (the "Software"), to deal
    in the Software without restriction, including without limitation the rights
    to use, copy, modify, merge, publish, distribute, sublicense, and/or sell
    copies of the Software, and to permit persons to whom the Software is
    furnished to do so, subject to the following conditions:

    The above copyright notice and this permission notice shall be included in all
    copies or substantial portions of the Software.

    THE SOFTWARE IS PROVIDED "AS IS", WITHOUT WARRANTY OF ANY KIND, EXPRESS OR
    IMPLIED, INCLUDING BUT NOT LIMITED TO THE WARRANTIES OF MERCHANTABILITY,
    FITNESS FOR A PARTICULAR PURPOSE AND NONINFRINGEMENT. IN NO EVENT SHALL THE
    AUTHORS OR COPYRIGHT HOLDERS BE LIABLE FOR ANY CLAIM, DAMAGES OR OTHER
    LIABILITY, WHETHER IN AN ACTION OF CONTRACT, TORT OR OTHERWISE, ARISING FROM,
    OUT OF OR IN CONNECTION WITH THE SOFTWARE OR THE USE OR OTHER DEALINGS IN THE
    SOFTWARE.
