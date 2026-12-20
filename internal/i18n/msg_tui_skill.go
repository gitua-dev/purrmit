package i18n

// Words of the agent skill in the interface: the group
// `ПОРАДА` on Overview, the skill screen and the row of the settings. The title is SettingsSkill;
// the questions, the write states and the restart lines are the card's (msg_tui_write.go), the
// failure line of one app and its retry the install's (msg_tui_install.go).

// Overview.
var (
	// SkillGroup is the title of the group, drawn in capitals.
	SkillGroup = M("Порада", "Tip")
	// SkillRowNote: the dim short line on the right of the row.
	SkillRowNote = M("перевіряти до встановлення", "check before install")
	// SkillGroupAbout: the pane of the group's header.
	SkillGroupAbout = M(
		"Порада, не проблема: скіл просить агента перевіряти розширення перед встановленням. «Не зараз» прибере її назавжди.",
		"A tip, not a problem: the skill asks the agent to check extensions before install. \"Not now\" dismisses it permanently.")
)

// The skill screen.
var (
	SkillAbout = M(
		"Скіл просить агента перед встановленням перевірити розширення через purrmit, показати тобі результат і ставити лише після твого «так».",
		"The skill asks the agent to check an extension with purrmit before installing it, show you the result and install only after your \"yes\".")
	SkillNotALock = M(
		"Це прохання до агента, а не замок: інколи він може його пропустити. Усе, що пройде повз, я покажу при наступному запуску.",
		"This is a request to the agent, not a lock: sometimes it may skip it. Whatever gets past it, I will show at the next launch.")

	// The notes of a row that has no tick.
	SkillRowAdded = M("додано", "added")
	SkillRowStale = M("застарів", "out of date")
	SkillRowOwn   = M(
		"твій скіл purrmit-check лишиться як є",
		"your purrmit-check skill stays as is")
	SkillRowAccountOnly = M("скіли додаються лише в самому застосунку", "skills are added only in the app itself")
	SkillRowNotYet      = M("сюди я ще не вмію додавати скіли", "I cannot add skills here yet")

	SkillAdd = M("Додати скіл", "Add the skill")
	// SkillUpdate: a stale skill is replaced.
	SkillUpdate = M("Оновити", "Update")
	SkillNotNow = M("Не зараз", "Not now")

	// SkillAskUpdate: the question before a stale skill is replaced (its folder moves
	// into purrmit's store first, like a card's remove; AskRemoveKeep follows it).
	SkillAskUpdate = M(
		"Оновити скіл {name} у {apps}?",
		"Update the {name} skill in {apps}?")

	SkillAdded = M("Додано. Спробуй: попроси агента щось поставити.", "Added. Try it: ask an agent to install something.")
	// SkillWriting: the plans are being written.
	SkillWriting = M("Записую…", "Writing…")
)

// The row `Скіл для агентів` of the settings.
var (
	SkillAddedIn = M("додано в {apps}", "added to {apps}")
	SkillStaleIn = M("застарів у {apps}", "out of date in {apps}")
	SkillNone    = M("не додано", "not added")
	// SkillNotOffered and SkillNotOfferedFlash: a build without the writer of the skill.
	SkillNotOffered      = M("тут недоступний", "not available here")
	SkillNotOfferedFlash = M("У цій збірці purrmit не додає скіл для агентів.", "purrmit does not add the skill for agents in this build.")
)
