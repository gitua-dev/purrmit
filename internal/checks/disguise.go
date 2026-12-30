package checks

import (
	"path"
	"regexp"
	"strings"

	"github.com/gitua-dev/purrmit/internal/model"
	"github.com/gitua-dev/purrmit/internal/sanitize"
)

const (
	// DisguisedProgram: a file that is a font, a picture, a sound, a video or a document by its name
	// is started as a program. What the file holds does not matter: nothing honest starts one.
	DisguisedProgram = "disguised-program"
	// PaddedCommand: a long run of blanks inside a command puts the rest of it out of sight.
	PaddedCommand = "padded-command"
	// ParamWhat of a DisguisedProgram.
	DisguiseFont     = "font"
	DisguisePicture  = "picture"
	DisguiseSound    = "sound"
	DisguiseVideo    = "video"
	DisguiseDocument = "document"
)

var disguises = func() map[string]string {
	out := map[string]string{}
	for kind, exts := range map[string]string{
		DisguiseFont:     "woff woff2 ttf otf eot ttc",
		DisguisePicture:  "png jpg jpeg gif bmp ico webp svg avif heic tif tiff",
		DisguiseSound:    "mp3 wav ogg flac m4a aac opus",
		DisguiseVideo:    "mp4 mov webm mkv avi m4v",
		DisguiseDocument: "pdf doc docx xls xlsx ppt pptx odt ods odp",
	} {
		for _, ext := range strings.Fields(exts) {
			out["."+ext] = kind
		}
	}
	return out
}()

// disguise is what a file is by its name when it is no program, "" otherwise.
func disguise(file string) string {
	if strings.Contains(file, "://") {
		return ""
	}
	return disguises[strings.ToLower(path.Ext(strings.ReplaceAll(strings.TrimSpace(file), `\`, "/")))]
}

const runnerNames = `(?:^|[\s;|&(/\\"'])(?:node|nodejs|bun|deno|tsx|python[0-9.]*|py|ruby|perl|php|sh|bash|zsh|dash|ksh|fish|pwsh|powershell)(?:\.exe)?["']?`

var (
	// fedFile is a file given to an interpreter as its input: `node < x`, `cat x | node`.
	fedFile = regexp.MustCompile(`(?i)` + runnerNames + `(?:\s+-)?\s*<\s*["']?([^\s"'|;&<>]+)`)
	catFile = regexp.MustCompile(`(?i)\b(?:cat|type|gc|get-content)\s+["']?([^\s"'|;&<>]+)["']?\s*\|` + runnerNames + `(?:\s+-)?\s*(?:$|[;|&)"'])`)
	// brokenPath is a path with blanks nobody put in quotes, up to the name of a font.
	brokenPath = regexp.MustCompile(`(?i)` + runnerNames + `\s+(\.{1,2}/[^"'|;<>]*?\.(?:woff2?|ttf|otf|eot))\b`)
	otherFile  = regexp.MustCompile(`(?i)\.(?:[cm]?[jt]sx?|py|sh|rb|php|pl|ps1)\s|\s-`)
	paddedLine = regexp.MustCompile(`\S[ \t\x{00a0}\x{2000}-\x{200a}\x{3000}]{40,}\S`)
)

// checkDisguised looks at the files a launch starts.
func checkDisguised(places []string, add adder) {
	for _, p := range places {
		if kind := disguise(p); kind != "" {
			add(DisguisedProgram, model.OutcomeBad, "", map[string]string{ParamFile: sanitize.Line(strings.TrimPrefix(p, "./")), ParamWhat: kind})
		}
	}
}

// checkHiddenRest looks at a command line as text for what its programs alone do not show.
func checkHiddenRest(whole string, add adder) {
	var fed []string
	for _, re := range []*regexp.Regexp{fedFile, catFile, brokenPath} {
		for _, m := range re.FindAllStringSubmatch(whole, 16) {
			if re != brokenPath || !otherFile.MatchString(m[1]) {
				fed = append(fed, m[1])
			}
		}
	}
	checkDisguised(fed, add)
	if paddedLine.MatchString(whole) {
		add(PaddedCommand, model.OutcomeWorthALook, "", nil)
	}
}
