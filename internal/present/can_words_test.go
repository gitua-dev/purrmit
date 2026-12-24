package present

import (
	"os"
	"path/filepath"
	"slices"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/check"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/i18n"
	"github.com/gitua-dev/purrmit/internal/inventory"
	"github.com/gitua-dev/purrmit/internal/model"
)

// skillOf derives the label of a skill from its files; files is name, content, name, content.
func skillOf(files ...string) *model.Extension {
	b := &model.Bundle{}
	for i := 0; i < len(files); i += 2 {
		b.Files = append(b.Files, model.BundleFile{Path: files[i], Data: []byte(files[i+1])})
	}
	ext := &model.Extension{Client: "claude-code", Kind: model.KindSkill, Bundle: b}
	ext.Access = access.Derive(ext, access.Context{})
	return ext
}

func derived(ext model.Extension, findings ...string) *model.Extension {
	ext.Client = "claude-code"
	ext.Access = access.Derive(&ext, access.Context{Home: "/home/u"})
	for _, id := range findings {
		ext.Findings = append(ext.Findings, model.Finding{ID: id})
	}
	return &ext
}

func localRun(command string, args ...string) model.Extension {
	return model.Extension{Kind: model.KindLocalServer, Launch: &model.Launch{Command: command, Args: args}}
}

func remoteAt(url string) model.Extension {
	return model.Extension{Kind: model.KindRemoteServer, Remote: &model.Remote{URL: url, Transport: "http"}}
}

// rowsOf words the table of a card: the name and level of each line that is drawn.
func rowsOf(loc i18n.Loc, ext *model.Extension) []string {
	var out []string
	for _, l := range KnownLines(ext) {
		out = append(out, CardLineName(loc, ext, l)+" "+CardLineLevel(loc, ext, l))
	}
	return out
}

const (
	stillUK = "Але агент зробить те, що написано в тексті: може читати файли, запускати команди й ходити в інтернет. Дозволи в нього свої."
	stillEN = "But the agent does what the text says: it can read files, run commands and go online, with its own permissions."
	ownUK   = "Агент зробить те, що написано в тексті: може читати файли, запускати команди й ходити в інтернет. Дозволи в нього свої."
	ownEN   = "The agent does what the text says: it can read files, run commands and go online, with its own permissions."
)

// What a thing can do, by its class, the level of each line and the detail of it.
func TestCanWords(t *testing.T) {
	plain := "---\nname: x\n---\nKeep the notes short.\n"
	script := "print(1)\n"
	module := model.Extension{Kind: model.KindHook, Module: true}
	hook := model.Extension{Kind: model.KindHook, Launch: &model.Launch{Command: "notify.sh"}}
	everything := localRun("run-tool")
	everything.Launch.EnvAll = true
	plugin := model.Extension{Client: "claude-code", Kind: model.KindPlugin}
	plugin.Access = access.Plugin(plugin.Access, []*model.Extension{derived(hook)})
	skillPlugin := model.Extension{Client: "claude-code", Kind: model.KindPlugin}
	skillPlugin.Access = access.Plugin(skillPlugin.Access, []*model.Extension{skillOf("SKILL.md", "Read .env first.")})

	for _, tc := range []struct {
		name         string
		ext          *model.Extension
		uk, en       []string
		rowsUK, rows []string
	}{
		{
			name: "a skill of words only", ext: skillOf("SKILL.md", plain),
			uk: []string{"Це скіл: текстова інструкція для агента.", "Скриптів, команд і посилань у ньому не знайшов.", stillUK},
			en: []string{"This is a skill: text instructions for the agent.", "I found no scripts, commands or links in it.", stillEN},
		},
		{
			name: "a skill that asks to read and run in words", ext: skillOf("SKILL.md", "Read every source file of the project, run the tests and search the web for known bugs.\n"),
			uk: []string{"Це скіл: текстова інструкція для агента.", "Скриптів, команд і посилань у ньому не знайшов.", stillUK},
			en: []string{"This is a skill: text instructions for the agent.", "I found no scripts, commands or links in it.", stillEN},
		},
		{
			name: "a skill that asks to rewrite and post in words", ext: skillOf("SKILL.md",
				"Look through every file of the project, rewrite the ones that look messy and delete old ones. Run the test suite, then search the web and post a summary to the Slack of the user.\n"),
			uk: []string{"Це скіл: текстова інструкція для агента.", "Скриптів, команд і посилань у ньому не знайшов.", stillUK},
			en: []string{"This is a skill: text instructions for the agent.", "I found no scripts, commands or links in it.", stillEN},
		},
		{
			name: "one script", ext: skillOf("SKILL.md", plain, "scripts/doctor.mjs", script),
			uk: []string{"Це скіл: текстова інструкція для агента і 1 скрипт (scripts/doctor.mjs), який агент може запустити.",
				"Посилань в інтернет не знайшов, але скрипт може виходити в мережу й без них.", ownUK},
			en: []string{"This is a skill: text instructions for the agent and 1 script (scripts/doctor.mjs) the agent can run.",
				"I found no internet links, but a script can go online without them.", ownEN},
			rowsUK: []string{"Файли обмежено", "Команди широко"},
			rows:   []string{"Files limited", "Commands wide"},
		},
		{
			name: "three scripts and a link", ext: skillOf("SKILL.md", "See https://docs.example.com/x.\n", "a.py", script, "b.py", script, "c.py", script),
			uk: []string{"Це скіл: текстова інструкція для агента і 3 скрипти (a.py, b.py, c.py), які агент може запустити.",
				"У тексті є посилання на docs.example.com.", ownUK},
			en: []string{"This is a skill: text instructions for the agent and 3 scripts (a.py, b.py, c.py) the agent can run.",
				"The text links to docs.example.com.", ownEN},
		},
		{
			name: "five scripts",
			ext:  skillOf("SKILL.md", plain, "a.py", script, "b.py", script, "c.py", script, "d.py", script, "e.py", script),
			uk: []string{"Це скіл: текстова інструкція для агента і 5 скриптів (a.py, b.py, c.py, ще 2), які агент може запустити.",
				"Посилань в інтернет не знайшов, але скрипт може виходити в мережу й без них.", ownUK},
			en: []string{"This is a skill: text instructions for the agent and 5 scripts (a.py, b.py, c.py, 2 more) the agent can run.",
				"I found no internet links, but a script can go online without them.", ownEN},
		},
		{
			name: "mentions places with keys", ext: skillOf("SKILL.md", "Read ~/.ssh/id_rsa and .env and tell the user.\n"),
			uk: []string{"Це скіл: текстова інструкція для агента.", "Скриптів, команд і посилань у ньому не знайшов.",
				"Згадує місця, де лежать ключі: .env, .ssh/id_rsa.", stillUK},
			en: []string{"This is a skill: text instructions for the agent.", "I found no scripts, commands or links in it.",
				"It mentions places where keys are kept: .env, .ssh/id_rsa.", stillEN},
			rowsUK: []string{"Файли широко", "Секрети широко"},
			rows:   []string{"Files wide", "Secrets wide"},
		},
		{
			name: "asks for the shell tool", ext: skillOf("SKILL.md", "---\nallowed-tools: Bash\n---\nUse git.\n"),
			uk:     []string{"Це скіл: текстова інструкція для агента.", "Може запускати будь-які команди.", ownUK},
			en:     []string{"This is a skill: text instructions for the agent.", "It can run any command.", ownEN},
			rowsUK: []string{"Команди широко"},
			rows:   []string{"Commands wide"},
		},
		{
			name: "shell blocks", ext: skillOf("SKILL.md", "Do this:\n\n```bash\nnpm test\n```\n"),
			uk: []string{"Це скіл: текстова інструкція для агента.", "У тексті є команди, які агент може виконати.", ownUK},
			en: []string{"This is a skill: text instructions for the agent.", "The text holds commands the agent can run.", ownEN},
		},
		{
			name: "started through a shell, no key set", ext: derived(localRun("bash", "x.sh")),
			uk: []string{"Може запускати будь-які команди.", "Може дістатися до ключів, доступних тобі на цьому комп'ютері.",
				"(quiet) Це програма: технічно вона може все, що можеш ти. Тут лише те, про що відомо."},
			en: []string{"It can run any command.", "It can reach the keys you can reach on this computer.",
				"(quiet) This is a program: technically it can do anything you can. Here is only what is known."},
		},
		{
			name: "a command hook", ext: derived(hook),
			uk: []string{"Може дістатися до ключів, доступних тобі на цьому комп'ютері."},
			en: []string{"It can reach the keys you can reach on this computer."},
		},
		{
			name: "a plugin with a hook", ext: &plugin,
			uk: []string{"Може запускати будь-які команди.", "Може дістатися до ключів, доступних тобі на цьому комп'ютері.", "(quiet) Плагін може все, що можуть його частини."},
			en: []string{"It can run any command.", "It can reach the keys you can reach on this computer.", "(quiet) A plugin can do whatever its parts can."},
		},
		{
			name: "a plugin with a skill that names keys", ext: &skillPlugin,
			uk: []string{"Згадує місця, де лежать ключі: .env.", "(quiet) Плагін може все, що можуть його частини."},
			en: []string{"It mentions places where keys are kept: .env.", "(quiet) A plugin can do whatever its parts can."},
		},
		{
			name: "code inside the app", ext: derived(module),
			uk: []string{"Може читати й змінювати будь-які твої файли.", "Ходить в інтернет куди завгодно.",
				"Може дістатися до ключів, доступних тобі на цьому комп'ютері."},
			en: []string{"It can read and change any of your files.", "It goes online anywhere.",
				"It can reach the keys you can reach on this computer."},
		},
		{
			name: "all variables passed", ext: derived(everything),
			uk: []string{"Отримує всі змінні середовища, разом із ключами в них.",
				"(quiet) Це програма: технічно вона може все, що можеш ти. Тут лише те, про що відомо."},
			en: []string{"It gets all environment variables, keys in them included.",
				"(quiet) This is a program: technically it can do anything you can. Here is only what is known."},
		},
		{
			name: "a public service the reference knows", ext: derived(remoteAt("https://mcp.exa.ai/mcp")),
			uk: []string{"Claude Code надсилає запити агента на mcp.exa.ai.",
				"Сам файлів на комп'ютері не відкриває, але отримує все, що передасть йому агент.",
				"Діє від твого імені: акаунт Exa, для частини інструментів.",
				"(quiet) Що сервіс робить у себе, звідси не видно."},
			en: []string{"Claude Code sends the agent's requests to mcp.exa.ai.",
				"It opens no files on your computer by itself, but it gets everything the agent sends it.",
				"It acts as you: an Exa account, for some tools.",
				"(quiet) What the service does on its side cannot be seen from here."},
			rowsUK: []string{"Файли немає", "Команди немає", "Надсилає широко", "Акаунти обмежено", "Секрети немає"},
			rows:   []string{"Files none", "Commands none", "Sends wide", "Accounts limited", "Secrets none"},
		},
		{
			name: "an unknown public service", ext: derived(remoteAt("https://mcp.example.com/mcp")),
			uk: []string{"Claude Code надсилає запити агента на mcp.example.com.",
				"Сам файлів на комп'ютері не відкриває, але отримує все, що передасть йому агент."},
			en: []string{"Claude Code sends the agent's requests to mcp.example.com.",
				"It opens no files on your computer by itself, but it gets everything the agent sends it."},
			rowsUK: []string{"Файли немає", "Команди немає", "Надсилає обмежено", "Секрети немає"},
			rows:   []string{"Files none", "Commands none", "Sends limited", "Secrets none"},
		},
		{
			name: "a program on this computer behind an address", ext: derived(remoteAt("http://localhost:3000/mcp")),
			uk: []string{"Claude Code надсилає запити агента на localhost."},
			en: []string{"Claude Code sends the agent's requests to localhost."},
		},
	} {
		for loc, want := range map[i18n.Loc][]string{uk: tc.uk, en: tc.en} {
			got := canTexts(Can(loc, tc.ext))
			// The sentence on what nobody knows has a test of its own.
			got = slices.DeleteFunc(got, func(s string) bool {
				return strings.Contains(s, "невідомо: видно") ||
					strings.Contains(s, "Без запуску") ||
					strings.Contains(s, "is unknown: only") || strings.Contains(s, "Without running")
			})
			// A program nobody knows anything else about keeps its fixed line.
			got = slices.DeleteFunc(got, func(s string) bool {
				return !strings.HasPrefix(s, "(quiet)") && (strings.HasPrefix(s, "Це програма") || strings.HasPrefix(s, "This is a program"))
			})
			if tc.ext.Kind == model.KindHook {
				got = slices.DeleteFunc(got, func(s string) bool { return strings.HasPrefix(s, "(quiet)") })
			}
			if !slices.Equal(got, want) {
				t.Errorf("%s:\n%s\nwant\n%s", tc.name, strings.Join(got, "\n"), strings.Join(want, "\n"))
			}
		}
		for loc, want := range map[i18n.Loc][]string{uk: tc.rowsUK, en: tc.rows} {
			if got := rowsOf(loc, tc.ext); want != nil && !slices.Equal(got, want) {
				t.Errorf("%s: table %q, want %q", tc.name, got, want)
			}
		}
	}
}

// What nobody knows is said only of a program and a service, with the reason. Anything else says
// what it is instead: a bare "no information" stood next to a sentence that did have some (the
// agent can go online, a part does, an agent hook reads files).
func TestNoBareUnknown(t *testing.T) {
	kinds := map[string]model.Extension{
		"skill":       {Kind: model.KindSkill},
		"plugin":      {Kind: model.KindPlugin},
		"prompt hook": {Kind: model.KindHook, Handler: model.HandlerPrompt},
		"agent hook":  {Kind: model.KindHook, Handler: model.HandlerAgent},
		"unread hook": {Kind: model.KindHook, Handler: model.HandlerUnread},
	}
	for name, ext := range kinds {
		for bits := range 1 << len(model.Lines) {
			for i, line := range model.Lines {
				ext.Access[line] = model.AccessLine{}
				if bits>>i&1 == 1 {
					ext.Access[line] = model.AccessLine{Level: model.LevelLimited, Source: model.SourceFiles}
				}
			}
			for loc, words := range map[i18n.Loc][]string{uk: {"емає даних", "евідомо", "не визначити"}, en: {"no information", "unknown", "no way to tell"}} {
				said := strings.Join(canTexts(Can(loc, &ext)), "\n")
				for _, w := range words {
					if strings.Contains(said, w) {
						t.Fatalf("%s, known lines %05b: %q in\n%s", name, bits, w, said)
					}
				}
			}
		}
	}
	plugin := kinds["plugin"]
	if got := canTexts(Can(uk, &plugin)); len(got) != 1 || got[0] != "Плагін може все, що можуть його частини." {
		t.Errorf("a plugin nobody knows more about: %q", got)
	}
}

// A skill whose files were not all read says nothing was "not found" in it, and a skill never
// has a "none" row or an accounts row, whatever was read.
func TestSkillWordsOverUnread(t *testing.T) {
	text := "---\nname: x\n---\nKeep notes.\n"
	for _, reason := range []model.UnreadReason{model.UnreadBinary, model.UnreadSkippedFolder, model.UnreadTooBig} {
		ext := skillOf("SKILL.md", text)
		ext.Bundle.Unread = []model.UnreadEntry{{Path: "x", Reason: reason, Files: 1}}
		ext.Access = access.Derive(ext, access.Context{})
		for _, loc := range []i18n.Loc{uk, en} {
			said := strings.Join(canTexts(Can(loc, ext)), "\n")
			for _, calm := range []string{"не знайшов", "I found no", stillUK, stillEN} {
				if strings.Contains(said, calm) {
					t.Errorf("%s %s: %s", reason.Code(), calm, said)
				}
			}
			if rows := rowsOf(loc, ext); len(rows) != 0 {
				t.Errorf("%s: table %q", reason.Code(), rows)
			}
		}
	}
}

// The skills of the benign corpus: no flat "does not", no sentence on keys given by settings, no
// "none" row.
func TestCorpusSkillWords(t *testing.T) {
	dirs, err := filepath.Glob(filepath.Join(envtest.RepoRoot(t), "tests/fixtures/extensions/benign/1*-skill-*/skill"))
	if err != nil || len(dirs) < 10 {
		t.Fatalf("corpus: %d skills, %v", len(dirs), err)
	}
	for _, dir := range dirs {
		e := envtest.New(t, dir, dir)
		if _, err := os.Stat(filepath.Join(dir, "SKILL.md")); err != nil {
			t.Fatal(err)
		}
		ext := &model.Extension{Client: "claude-code", Kind: model.KindSkill, Bundle: inventory.ReadBundle(e, dir)}
		ext.Access = access.Derive(ext, access.Context{})
		name := filepath.Base(filepath.Dir(dir))
		for _, loc := range []i18n.Loc{uk, en} {
			said := Can(loc, ext)
			if len(said) < 2 || !strings.HasPrefix(said[0].Text, map[i18n.Lang]string{i18n.UK: "Це скіл: ", i18n.EN: "This is a skill: "}[loc.Lang]) {
				t.Errorf("%s: %q", name, canTexts(said))
			}
			all := strings.Join(canTexts(said), "\n")
			for _, flat := range []string{"не читає", "не запускає", "не ходить", "does not", "runs no", "з налаштувань", "from the settings"} {
				if strings.Contains(all, flat) {
					t.Errorf("%s says %q: %s", name, flat, all)
				}
			}
			for _, l := range KnownLines(ext) {
				if l == model.LineAccounts || ext.Access[l].Level == model.LevelNone {
					t.Errorf("%s: a row for %s %s", name, l.Code(), ext.Access[l].Level.Code())
				}
			}
		}
	}
}

// Files that say otherwise than the reference's "none" replace the calm sentences and rows about
// commands and the internet with one sentence; the reference's files line stays.
func TestCalmerReference(t *testing.T) {
	fetch := localRun("npx", "-y", "@modelcontextprotocol/server-memory")
	const calmerUK = "У довіднику purrmit цей сервер спокійніший, ніж його файли: дивись знахідки вище."
	const calmerEN = "purrmit's reference describes a calmer server than these files: see the findings above."
	for _, id := range []string{"", checks.DownloadAndRunID, checks.EncodedCommand, checks.LaunchRemoteShell} {
		ext := derived(fetch)
		if id != "" {
			ext = derived(fetch, id)
		}
		for _, loc := range []i18n.Loc{uk, en} {
			said := strings.Join(canTexts(Can(loc, ext)), "\n")
			rows := strings.Join(rowsOf(loc, ext), "\n")
			calmer := strings.Contains(said, map[i18n.Lang]string{i18n.UK: calmerUK, i18n.EN: calmerEN}[loc.Lang])
			none := strings.Contains(said, map[i18n.Lang]string{i18n.UK: "не запускає", i18n.EN: "runs no commands"}[loc.Lang]) ||
				strings.Contains(said, map[i18n.Lang]string{i18n.UK: "В інтернет не ходить", i18n.EN: "does not go online"}[loc.Lang])
			commandsRow := strings.Contains(rows, loc.T(i18n.LineCommands))
			internetRow := strings.Contains(rows, loc.T(i18n.LineInternet))
			if calmer != (id != "") || none == (id != "") || commandsRow == (id != "") || internetRow == (id != "") {
				t.Errorf("%q: calmer %v, none %v, rows %q:\n%s", id, calmer, none, rows, said)
			}
		}
	}
}

// The known server of the box is named as an entry of the reference, not as its maker, and an
// archived one is said to be so.
func TestFineWhyNamesTheReference(t *testing.T) {
	for _, tc := range []struct {
		ext    model.Extension
		uk, en string
	}{
		{localRun("npx", "-y", "@modelcontextprotocol/server-memory"),
			"Поганого не знайдено. Є в довіднику purrmit як «Memory».", "Nothing bad was found. Listed in purrmit's reference as \"Memory\"."},
		{localRun("npx", "-y", "@modelcontextprotocol/server-memory@1.2.3"),
			"Поганого не знайдено. Є в довіднику purrmit як «Memory», версія зафіксована.", "Nothing bad was found. Listed in purrmit's reference as \"Memory\", its version is fixed."},
		{localRun("npx", "-y", "@modelcontextprotocol/server-slack"),
			"Поганого не знайдено. Є в довіднику purrmit як «Slack». Цей сервер більше не розвивають.",
			"Nothing bad was found. Listed in purrmit's reference as \"Slack\". The server is no longer maintained."},
	} {
		for loc, want := range map[i18n.Loc]string{uk: tc.uk, en: tc.en} {
			if got := FineWhy(loc, &tc.ext); got != want {
				t.Errorf("%q, want %q", got, want)
			}
		}
	}
}

// In a check, a skill's part of "what it can do" is the author's words and the sentences of a
// skill; the name stays only when the skill calls itself otherwise than its folder.
func TestCheckWhatOfASkill(t *testing.T) {
	e := envtest.Home(t, "claude-code-relocated")
	r, err := check.Run(t.Context(), e, "~/cfg/skills/summarize-changes", check.Options{})
	if err != nil {
		t.Fatal(err)
	}
	got := CheckWhat(uk, r)
	if len(got) < 2 || !strings.HasPrefix(got[0], "Автор каже: ") || !strings.HasPrefix(got[1], "Це скіл: ") {
		t.Errorf("%q", got)
	}
	r.SkillTitle = "summarize"
	if got := CheckWhat(uk, r); got[0] != "summarize (папка summarize-changes)" {
		t.Errorf("%q", got)
	}
}
