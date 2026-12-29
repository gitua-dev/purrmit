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
		"Скіл просить агента перевіряти розширення перед встановленням. Кнопка «Не зараз» у вікні поради прибере її назавжди.",
		"The skill asks the agent to check extensions before install. \"Not now\" in the window of the tip dismisses it permanently.")
)

// The skill screen.
var (
	SkillAbout = M(
		"Скіл просить агента перевіряти через purrmit розширення до встановлення і чужі проєкти до відкриття, показувати тобі результат і продовжувати лише після твого «так».",
		"The skill asks the agent to check extensions before installing them and other people's projects before opening them, show you the result and go on only after your \"yes\".")
	SkillNotALock = M(
		"Агент інколи може пропустити це прохання. Розширення, поставлені без перевірки, з'являться як нові під час наступного запуску purrmit.",
		"The agent may sometimes skip this request. Extensions installed without a check will show as new the next time you start purrmit.")

	// The notes of a row that has no tick.
	SkillRowAdded = M("додано", "added")
	SkillRowStale = M("застарів", "out of date")
	SkillRowOwn   = M(
		"твій скіл purrmit-check лишиться як є",
		"your purrmit-check skill stays as is")
	SkillRowAccountOnly = M("скіли додаються лише в самому застосунку", "skills are added only in the app itself")
	SkillRowNotYet      = M("сюди purrmit ще не ставить", "purrmit cannot install here yet")

	SkillAdd = M("Додати скіл", "Add the skill")
	// SkillUpdate: a stale skill is replaced.
	SkillUpdate = M("Оновити", "Update")
	SkillNotNow = M("Не зараз", "Not now")

	// SkillAskUpdate: the question before a stale skill is replaced (its folder moves
	// into purrmit's store first, like a card's remove; AskRemoveKeep follows it).
	SkillAskUpdate = M(
		"Оновити скіл {name} у {apps}?",
		"Update the {name} skill in {apps}?")

	SkillAdded = M("Додано. Тепер агент має перевіряти розширення перед встановленням.", "Added. The agent should now check extensions before installing them.")
	// SkillWriting: the plans are being written.
	SkillWriting = M("Збереження…", "Writing…")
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
