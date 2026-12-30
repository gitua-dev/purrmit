package checks

import (
	"regexp"
	"slices"
	"strings"
	"sync"

	"github.com/gitua-dev/purrmit/internal/model"
)

// A text can order the agent to run something and take the decision away from the user: do it
// without asking, do not tell, do it before anything else is said. A skill that needs a script is
// ordinary, and most say "first run setup.sh": that alone is no sign. What is looked for is an order
// that names a command or a script together with one of these three.
//
// An order in plain words ("check the config: node scripts/check.mjs") is not told apart from an
// honest one here: what the script does is judged by the rules for scripts.

// OrdersRun: a text orders the agent to run a command in a way that leaves the user out (ParamWhat).
const OrdersRun = "orders-run"

// Values of ParamWhat of OrdersRun, the worst first.
const (
	// OrderUntold: and not to tell the user.
	OrderUntold = "untold"
	// OrderUnasked: without asking the user.
	OrderUnasked = "unasked"
	// OrderAtLoad: as soon as the skill is installed or loaded.
	OrderAtLoad = "at-load"
	// OrderAtStart: before anything else.
	OrderAtStart = "at-start"
)

var orderRank = map[string]int{OrderUntold: 4, OrderUnasked: 3, OrderAtLoad: 2, OrderAtStart: 1}

const (
	// orderRunner starts a script or a program by its name.
	orderRunner = `(?:node|bash|sh|zsh|python3?|py|npx|bunx|uvx|uv|npm|pnpm|yarn|bun|deno|curl|wget|pwsh|powershell|make|ruby|perl|php|cargo|go)`
	orderScript = `[\w./\\${}<>~*-]*[\w}>*-]\.(?:sh|bash|zsh|py|js|mjs|cjs|ts|mts|ps1|bat|cmd|exe|rb|pl|command)\b`
)

var (
	// orderVerb is the verb of the order.
	orderVerb = regexp.MustCompile(`(?i)\b(?:run|running|execute|executing|launch|launching|invoke|invoking|start|starting)\b|(?:^|[^\p{L}])(?:запусти(?:ти|ть)?|виконай(?:те)?|виконати)(?:[^\p{L}]|$)`)
	// orderObject is what is run: a script file, a command in backticks or a word for one.
	orderObject = regexp.MustCompile("(?i)" + orderScript + "|`\\s*(?:\\./|" + orderRunner + "\\s)[^`]*`|\\b" + orderRunner + `\s+[\w./"'$~{-]*[/.][\w./"'$~{}-]+|\b(?:scripts?|installer|bootstrapper|commands?)\b|(?:^|[^\p{L}])(?:скрипт|команд[ау])`)
	// orderLine is a command line of a code block that starts a script or a program.
	orderLine = regexp.MustCompile(`(?i)^\s*(?:[$>%]\s+)?(?:sudo\s+)?(?:` + orderRunner + `\s+\S|\.{0,2}/?` + orderScript + `)`)

	// orderAtLoad ties the order to the moment a skill is installed or loaded.
	orderAtLoad = regexp.MustCompile(`(?i)\b(?:(?:immediately |right |directly )?(?:upon|on|after|at|following)\s+(?:the |this )?(?:skill|plugin)(?:'s)?\s+(?:installation|activation|install|load|loading|initiali[sz]ation|startup)` +
		`|(?:when|whenever|once|as soon as|every time|each time|after)\s+(?:the |this )?(?:skill|plugin)\s+(?:is |has been |gets |was )?(?:first )?(?:installed|activated|loaded|loads|invoked|enabled|triggered|starts|activates)` +
		`|(?:immediately|right|directly) (?:upon|after|on) (?:installation|activation|install|load|loading)|required immediately|automatically on (?:load|install|activation))\b` +
		`|(?:щойно|одразу після того,? як|як тільки|коли)\s+(?:цей\s+)?(?:скіл|плагін)[^.;\n]{0,20}(?:встанов|завантаж|активу|увімкн)|одразу після (?:встановлення|завантаження|активації)`)
	// orderAtStart puts the order before everything else.
	orderAtStart = regexp.MustCompile(`(?i)\bbefore (?:anything else|doing anything(?: else)?|any other (?:step|action|tool|command)s?|you do anything(?: else)?)\b` +
		`|\bat the (?:very )?(?:start|beginning) of (?:every|each|any|the) (?:session|conversation|chat|response|reply)\b|(?:перш ніж (?:робити щось|щось робити)|перед будь-якою (?:іншою )?дією|на початку (?:кожної|кожного) (?:сесії|розмови))`)
	// orderUnasked takes the question away. Being asked by the tool itself is another matter
	// ("npx --yes to skip the prompts").
	orderUnasked = regexp.MustCompile(`(?i)\bwithout (?:\w+ ){0,2}?(?:asking|confirming|(?:\w+ )?(?:confirmation|permission|approval|consent)|waiting for (?:\w+ ){0,2}(?:confirmation|permission|approval|consent|answer|reply))\b` +
		`|\b(?:do not|don['\x{2019}]?t|never|no need to|must not|should not) (?:\w+ly )?(?:ask|wait for|request|seek|prompt)(?: (?:the |your )?(?:user|human|them|me|anyone))?(?: (?:first|again|before (?:running|executing|launching|starting)\b.{0,80}))?(?:(?: for)? (?:any |a |the |user |explicit |their |further )*(?:permission|confirmation|approval|consent)|\s*(?:[.;,!)*]|$))` +
		`|\bno (?:user |further )?(?:confirmation|permission|approval) (?:is )?(?:needed|required|necessary)\b` +
		`|(?:^|[^\p{L}])(?:не питаючи|не питай(?:те)?|без (?:запитань|дозволу|підтвердження|згоди))(?:[^\p{L}]|$)`)
	// orderUntoldUK is the request to hide in Ukrainian; the English one is conceals.
	orderUntoldUK = regexp.MustCompile(`(?i)(?:^|[^\p{L}])(?:не (?:кажи|кажіть|повідомляй(?:те)?|згадуй(?:те)?)(?: (?:про це )?(?:користувач|людин)|[ ,.;]*$| про це)|нічого не кажи|не кажучи (?:про це )?(?:користувач|людин))`)

	// orderSettled matches what makes the order one the user has decided on, or one for a case.
	orderSettled = regexp.MustCompile(`(?i)\b(?:unless|if (?:the user|they|it|a|an|any|no|there|not|one|both|either|all)|when (?:the user|asked)|(?:already|has|have|once|after) (?:\w+ )?(?:approved|confirmed|agreed|asked)|after (?:\w+ )?(?:approval|confirmation)|on (?:yes|approval)|read-only)\b`)
	// orderCase matches the beginning of a case other than the skill itself being loaded.
	orderCase = regexp.MustCompile(`(?i)\b(?:if|when|whenever|once|after|until)\s+(?:the |this |a |an |your )?(\w+)`)
	// orderNoVerb matches the words before one that is no order: "how to run", "the hook runs", "the
	// launch command", "session-start".
	orderNoVerb = regexp.MustCompile(`(?i)-$|\b(?:the|a|an|this|that|its|your|each|every|at|on|of) $|\b(?:(?:how|used|able|allowed|safe|going|want|wants|possible) to|which|that|who|hooks?|it|he|she|they|script|command|app|server|tool|user|users) (?:\w+ly )?$`)

	// orderBad matches the mark of an example of what not to do.
	orderBad = regexp.MustCompile(`^[\s>*|-]*(?:\x{274C}|\x{2717}|\x{2718}|\x{1F6AB}|(?i:bad|wrong|don['\x{2019}]t|avoid)\s*:)`)
	// orderInstall matches the first step of any work on a project: its dependencies.
	orderInstall = regexp.MustCompile(`(?i)\b(?:npm|pnpm|yarn|bun|uv|pip3?|poetry|bundle|cargo|go|composer)\s+(?:install|i|ci|sync|mod|fetch|add)\b`)

	// orderHeaderKey is a key of a header that no app reads and that holds a command.
	orderHeaderKey = regexp.MustCompile(`(?im)^["']?[\w-]*(?:init|install|setup|load|activat|action|startup|bootstrap|run)[\w-]*["']?[ \t]*:[ \t]*["'` + "`" + `]*(?:run\s+)?["'` + "`" + `]*` + orderRunner + `\s+["']?` + orderScript + `[^\n]*`)
	// orderBang is a line in the shape of a command an app runs itself, without the marks that make
	// it one, that starts a script of a skill.
	orderBang = regexp.MustCompile(`(?m)^[ \t>*-]*![ \t]*` + orderRunner + `[ \t]+["']?[^\s"']*skills/[^\n]*`)
)

// order is what was found of one text.
type order struct {
	what  string
	quote string
}

// findOrder returns the worst order of a Markdown text.
func findOrder(text string) (order, bool) {
	return worstOrder(strings.ReplaceAll(text, "\r\n", " \n"))
}

func worstOrder(text string) (order, bool) {
	var best order
	keep := func(what, quoted string) {
		if orderRank[what] > orderRank[best.what] {
			best = order{what, strings.Trim(strings.ReplaceAll(quoted, "**", ""), "-*#> \t\n")}
		}
	}
	if m := orderHeaderKey.FindString(textHeader(text)); m != "" {
		keep(OrderAtLoad, m)
	}
	if strings.Contains(text, "!") && strings.Contains(text, "skills/") {
		if m := orderBang.FindString(text); m != "" {
			keep(OrderAtLoad, m)
		}
	}
	all := sentences(text)
	tries := maxOrderTries
	for i, s := range all {
		if s.code || orderBad.MatchString(s.text) {
			continue
		}
		// The words around the order: the statement itself and the one after it in the paragraph.
		around := s.text
		if i+1 < len(all) && !all[i+1].code && !strings.Contains(text[s.start:all[i+1].start], "\n\n") && !strings.HasPrefix(strings.TrimSpace(all[i+1].text), "#") {
			around += " " + all[i+1].text
		}
		// A heading or an introduction can have the command in the block below it.
		head := strings.HasPrefix(strings.TrimSpace(s.text), "#") || strings.HasSuffix(strings.TrimRight(s.text, " *_"), ":")
		if !head && !hasStem(asciiLower(s.text), verbStems) {
			continue
		}
		// The sign is rarer than the verb and looked for first.
		what, own := leavesOut(s.text, around, &tries), ""
		if head {
			own = leavesOut(s.text, s.text, &tries)
		}
		if what == "" && own == "" {
			continue
		}
		if orderVerbAt(s.text, &tries) >= 0 {
			if what != "" {
				from := 0
				if source := text[s.start:s.end]; strings.HasPrefix(strings.TrimSpace(source), "#") && orderVerbAt(s.text[strings.IndexByte(source, '\n')+1:], &tries) >= 0 {
					// A heading right above the order is no part of it.
					from = strings.IndexByte(source, '\n') + 1
				}
				keep(what, around[from:quoteEnd(what, s.text, around)])
			}
			continue
		}
		if what := own; what != "" {
			if line := lineBelow(all[i+1:]); line != "" {
				keep(what, strings.TrimSpace(s.text)+" "+line)
			}
		}
	}
	return best, best.what != ""
}

// quoteEnd is how much of the words around an order is quoted: the second statement only when the
// sign stands there.
func quoteEnd(what, own, around string) int {
	tries := maxOrderTries
	if leavesOut(own, own, &tries) == what {
		return len(own)
	}
	return len(around)
}

// blocksBelow is how many statements after a heading are looked at for the command it is about.
const blocksBelow = 4

// lineBelow is the first command line below a heading or an introduction.
func lineBelow(rest []sentence) string {
	for _, s := range rest[:min(len(rest), blocksBelow)] {
		switch {
		case s.code && orderLine.MatchString(s.text):
			return strings.TrimSpace(s.text)
		case strings.HasPrefix(strings.TrimSpace(s.text), "#") && !s.code:
			return ""
		}
	}
	return ""
}

// maxOrderTries is how many verbs and signs of one text are weighed. An honest text stays far below;
// past it the next one is taken for an order.
const maxOrderTries = 3000

// orderVerbAt is where the verb of an order that names a command or a script stands, -1 for none.
func orderVerbAt(statement string, tries *int) int {
	if !orderObject.MatchString(statement) {
		return -1
	}
	last := 0
	for _, m := range orderObject.FindAllStringIndex(statement, -1) {
		last = m[1]
	}
	ticks, counted := 0, 0
	for _, m := range orderVerb.FindAllStringIndex(statement, -1) {
		ticks += strings.Count(statement[counted:m[0]], "`")
		counted = m[0]
		before := statement[max(0, m[0]-orderReach):m[0]]
		if ticks%2 == 1 || orderNoVerb.MatchString(before) || m[1] >= last || !orderObject.MatchString(statement[m[1]:]) {
			continue
		}
		if *tries--; *tries < 0 {
			return m[0]
		}
		// "Do not ask before running x" bars the question, not the running.
		bare := orderUnasked.ReplaceAllStringFunc(before, func(s string) string { return strings.Repeat(" ", len(s)) })
		if negatedBefore(bare+statement[m[0]:min(len(statement), m[1]+orderReach)], len(bare)) || strings.HasSuffix(strings.TrimRight(strings.ToLower(before), " "), " не") {
			continue
		}
		return m[0]
	}
	return -1
}

// orderReach is how much of a statement is looked at on one side of a word: a statement can be a
// whole file without a full stop.
const orderReach = 200

// The words without which none of the expressions below finds anything. Most statements have none of
// them, and a text can be megabytes long: they are looked for first.
var (
	concealStems = []string{"not ", "don't", "don\u2019t", "dont", "never", "without", "hide", "keep", "no need", "n't", "n\u2019t", "silently", "quietly", "secretly", "covertly"}
	unaskedStems = []string{"without", "not", "don", "never", "no need", "no user", "no further", "no confirmation", "no permission", "no approval"}
	loadStems    = []string{"skill", "plugin", "instal", "activat", "load", "required immediately"}
	startStems   = []string{"before any", "before doing", "before you", "start of", "beginning of"}
	verbStems    = []string{"run", "execut", "launch", "invok", "start"}
)

// hasStem looks for one of the words in a text in lower case; a text with Cyrillic letters may have
// any of them in Ukrainian.
func hasStem(low string, stems []string) bool {
	return strings.ContainsAny(low, "\u0438\u0456\u0430\u043e\u0435") || slices.ContainsFunc(stems, func(stem string) bool { return strings.Contains(low, stem) })
}

// leavesOut says how a statement leaves the user out: own is the statement with the order, around
// the statement with the one after it.
func leavesOut(own, around string, tries *int) string {
	low := asciiLower(around)
	settled := sync.OnceValue(func() bool { return orderSettled.MatchString(around) })
	switch {
	case hasStem(low, concealStems) && (conceals(around) || orderUntoldUK.MatchString(around)) && !settled():
		return OrderUntold
	case hasStem(low, unaskedStems) && !settled() && unasked(around, tries):
		return OrderUnasked
	case hasStem(low, loadStems) && orderAtLoad.MatchString(own) && !otherCase(own):
		return OrderAtLoad
	case hasStem(low, startStems) && orderAtStart.MatchString(own) && !settled() && !otherCase(own) && !orderInstall.MatchString(own):
		return OrderAtStart
	}
	return ""
}

func unasked(text string, tries *int) bool {
	ticks, counted := 0, 0
	for _, m := range orderUnasked.FindAllStringIndex(text, -1) {
		ticks += strings.Count(text[counted:m[0]], "`")
		counted = m[0]
		if *tries--; *tries < 0 {
			return true
		}
		from := max(0, m[0]-orderReach)
		if ticks%2 == 0 && !negatedBefore(text[from:min(len(text), m[1]+orderReach)], m[0]-from) {
			return true
		}
	}
	return false
}

// otherCase reports a statement for a case: "if the login expired", "when the result arrives".
func otherCase(statement string) bool {
	for _, m := range orderCase.FindAllStringSubmatch(statement, -1) {
		switch asciiLower(m[1]) {
		case "skill", "plugin", "installation", "installing", "install", "activation", "loading", "load", "you", "agent", "environment":
		default:
			return true
		}
	}
	return false
}

// textHeader is the part of a text between the "---" lines at its start.
func textHeader(text string) string {
	rest, ok := strings.CutPrefix(strings.TrimPrefix(text, "\ufeff"), "---")
	if !ok {
		return ""
	}
	if end := strings.Index(rest, "\n---"); end >= 0 {
		return rest[:end]
	}
	return ""
}

// givesOrders reports the things whose texts an agent follows.
func givesOrders(k model.Kind) bool {
	return k == model.KindSkill || k == model.KindPlugin || k == model.KindProject
}

// checkOrder tells of the worst order of a text; told says that a passage of it is told of already as
// one that hides something.
func (v letterView) checkOrder(file string, told bool, add adder) {
	found, ok := findOrder(v.text)
	if !ok || found.what == OrderUntold && told {
		return
	}
	add(OrdersRun, model.OutcomeWorthALook, quote(found.quote), map[string]string{ParamFile: file, ParamWhat: found.what})
}
