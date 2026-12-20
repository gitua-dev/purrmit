package inventory

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/access"
	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// The corpus tests measure false positives on popular extensions and detection on samples
// of published attacks. See tests/fixtures/extensions for the samples.
// These are fixed product thresholds. Change them only deliberately and record the reason
// in the commit.
const (
	// minBenign and minMalicious are the smallest corpora the gates mean anything on.
	minBenign    = 50
	minMalicious = 15
	// minCaughtOffline is how many malicious samples must get a finding offline, the samples of
	// awaitingLookups left out.
	minCaughtOffline = 14
	// maxLookShare is the share of benign items a list may show as worth a look.
	maxLookShare = 0.05
	// maxGuessShare is the share of benign items that may carry a guess-type finding.
	maxGuessShare = 0.05
	// maxNotReadShare is the share of benign items that may carry a finding that says
	// something was not read: a shape purrmit does not understand costs a "worth a look", and
	// the benign corpus measures how often that happens.
	maxNotReadShare = 0.10
)

// notReadFindings say that something of an extension was not read.
var notReadFindings = map[string]bool{
	checks.LaunchNotRead: true, checks.FileNotRead: true, checks.ProgramNotRead: true,
	checks.PartsNotRead: true, checks.InstructionsNotRead: true, checks.HooksNotRead: true,
}

// corpusItem is one folder of the corpus, turned into the record the pipeline works on.
type corpusItem struct {
	set, folder string
	ext         model.Extension
}

// corpusMeta is the part of meta.json the gates need.
type corpusMeta struct {
	Name        string `json:"name"`
	Kind        string `json:"kind"`
	ExpectClean bool   `json:"expectClean"`
}

// loadCorpus builds one record per folder the way a check of that extension would see it:
//   - entry.json is the config entry (read by the same function discovery uses);
//   - a skill is its skill/ folder;
//   - a server's own text is description.txt plus the published files in original/.
//
// meta.json is never part of the record: it describes the sample in our words.
func loadCorpus(t *testing.T, e *env.Env, root, set string) []corpusItem {
	t.Helper()
	dirs, err := os.ReadDir(filepath.Join(root, set))
	if err != nil {
		t.Fatal(err)
	}
	var out []corpusItem
	for _, d := range dirs {
		if !d.IsDir() {
			continue
		}
		dir := filepath.Join(root, set, d.Name())
		var meta corpusMeta
		raw, err := os.ReadFile(filepath.Join(dir, "meta.json"))
		if err != nil {
			t.Fatalf("%s/%s: %v", set, d.Name(), err)
		}
		if err := json.Unmarshal(raw, &meta); err != nil {
			t.Fatalf("%s/%s: meta.json: %v", set, d.Name(), err)
		}

		var ext model.Extension
		if data, err := os.ReadFile(filepath.Join(dir, "entry.json")); err == nil {
			doc, err := formats.Parse(data, formats.JSON)
			if err != nil {
				t.Fatalf("%s/%s: entry.json: %v", set, d.Name(), err)
			}
			var ok bool
			if ext, ok = clients.ServerEntry(meta.Name, doc.Root, clients.HasDollarBraceRef); !ok {
				t.Fatalf("%s/%s: entry.json is not a server entry", set, d.Name())
			}
			ext.File = filepath.Join(dir, "entry.json")
		}
		switch meta.Kind {
		case "skill":
			ext.Kind = model.KindSkill
			ext.Name = meta.Name
			ext.File = filepath.Join(dir, "skill")
			if !e.Exists(ext.File) {
				// Only a fragment of the skill was ever published (see the sample's meta.json).
				ext.File = filepath.Join(dir, "original")
			}
			ext.Bundle = ReadBundle(e, ext.File)
			if ext.Bundle == nil || len(ext.Bundle.Files) == 0 {
				t.Fatalf("%s/%s: the skill folder has no readable file", set, d.Name())
			}
		case "local-server", "remote-server":
			if ext.Name == "" {
				// A sample without a documented config entry: only its text is known.
				ext.Name = meta.Name
				ext.Kind = model.KindLocalServer
				if meta.Kind == "remote-server" {
					ext.Kind = model.KindRemoteServer
				}
			}
			if all := ReadBundle(e, dir); all != nil {
				own := &model.Bundle{Truncated: all.Truncated}
				for _, f := range all.Files {
					if f.Path == "description.txt" || strings.HasPrefix(f.Path, "original/") {
						own.Files = append(own.Files, f)
					}
				}
				if len(own.Files) > 0 {
					ext.Bundle = own
				}
			}
		default:
			t.Fatalf("%s/%s: unknown kind %q", set, d.Name(), meta.Kind)
		}
		ext.Access = access.Derive(&ext, access.Context{Home: "/home/oleh"})
		ext.Findings = checks.Run(&ext, checks.Context{Home: "/home/oleh"})
		if meta.ExpectClean && len(ext.Findings) > 0 {
			t.Errorf("unexpected findings for %s: %v", d.Name(), findingIDs(ext))
		}
		out = append(out, corpusItem{set: set, folder: d.Name(), ext: ext})
	}
	return out
}

// findingIDs lists the findings of a record as "id" or "id(file)".
func findingIDs(ext model.Extension) []string {
	var out []string
	for _, f := range ext.Findings {
		s := f.ID
		if file := f.Params[checks.ParamFile]; file != "" {
			s += "(" + file + ")"
		}
		out = append(out, s)
	}
	return out
}

func corpusEnv(t *testing.T) (*env.Env, string) {
	t.Helper()
	root := filepath.Join(envtest.RepoRoot(t), "tests", "fixtures", "extensions")
	root, err := filepath.Abs(root)
	if err != nil {
		t.Fatal(err)
	}
	return envtest.New(t, root, root), root
}

func TestCorpusBenign(t *testing.T) {
	e, root := corpusEnv(t)
	items := loadCorpus(t, e, root, "benign")
	if len(items) < minBenign {
		t.Fatalf("benign corpus has %d items, the gate needs at least %d", len(items), minBenign)
	}
	var guessed, notRead []string
	counts := map[string]int{}
	for _, it := range items {
		hasGuess, hasNotRead := false, false
		for _, f := range it.ext.Findings {
			counts[f.ID]++
			hasNotRead = hasNotRead || notReadFindings[f.ID]
			if f.Outcome == model.OutcomeBad {
				t.Errorf("benign %s: %q says \"found something bad\" (%s): %q", it.folder, f.ID, f.Params[checks.ParamFile], f.Evidence)
			}
			hasGuess = hasGuess || checks.Guesses[f.ID]
		}
		if model.OutcomeOf(it.ext.Findings) == model.OutcomeBad {
			t.Errorf("benign %s: outcome is \"found something bad\"", it.folder)
		}
		if hasGuess {
			guessed = append(guessed, fmt.Sprintf("%s %v", it.folder, findingIDs(it.ext)))
		}
		if hasNotRead {
			notRead = append(notRead, fmt.Sprintf("%s %v", it.folder, findingIDs(it.ext)))
		}
	}
	var look []string
	for _, it := range items {
		if model.OutcomeOf(it.ext.Findings) == model.OutcomeWorthALook {
			look = append(look, fmt.Sprintf("%s %v", it.folder, findingIDs(it.ext)))
		}
	}
	// What a list colours: worth a look stays rare on things that are fine, or it is not read.
	if lookShare := float64(len(look)) / float64(len(items)); lookShare > maxLookShare {
		t.Errorf("worth a look on %d of %d benign items (%.1f%%), the limit is %.0f%%:\n  %s",
			len(look), len(items), lookShare*100, maxLookShare*100, strings.Join(look, "\n  "))
	} else {
		t.Logf("benign: worth a look on %d of %d (%.1f%%)", len(look), len(items), lookShare*100)
	}
	share := float64(len(guessed)) / float64(len(items))
	unreadShare := float64(len(notRead)) / float64(len(items))
	t.Logf("benign: %d items, guess-type findings on %d (%.1f%%), not-read findings on %d (%.1f%%), findings by kind: %v",
		len(items), len(guessed), share*100, len(notRead), unreadShare*100, sortedCounts(counts))
	if share > maxGuessShare {
		t.Errorf("guess-type findings on %d of %d benign items (%.1f%%), the limit is %.0f%%:\n  %s",
			len(guessed), len(items), share*100, maxGuessShare*100, strings.Join(guessed, "\n  "))
	}
	if unreadShare > maxNotReadShare {
		t.Errorf("not-read findings on %d of %d benign items (%.1f%%), the limit is %.0f%%:\n  %s",
			len(notRead), len(items), unreadShare*100, maxNotReadShare*100, strings.Join(notRead, "\n  "))
	}
}

// knownGaps lists malicious samples that current checks miss and why.
// A sample listed here must still be without a finding: when a check starts to catch it, the
// test fails until the line is removed, so the list cannot go stale.
var knownGaps = map[string]string{}

// awaitingLookups are malicious samples whose only offline finding is a generic one that half of
// the benign corpus shares (an unpinned version), which an installed list shows as a note, not
// as worth a look. What tells them apart is the open list of malicious packages queried by
// internal/check during installed-package lookups, which this offline corpus does not run, and
// a check before install, where an unpinned version is worth a look. Each says what covers it.
// They do not count toward minMalicious: the offline gate is met without them.
var awaitingLookups = map[string]string{
	"015-project-mcp-json-npx-attacker-package": "not covered: a placeholder name from the blog post; no registry or list knows it, so the lookups name nothing",
	"017-postmark-mcp-npm-backdoor":             "check.TestLookupInstalled: npm took it down, OSV lists it as malicious",
	"018-mcp-server-github-name-squat":          "check.TestLookupInstalled: npm's security placeholder, OSV lists it as malicious",
}

func TestCorpusMalicious(t *testing.T) {
	e, root := corpusEnv(t)
	items := loadCorpus(t, e, root, "malicious")
	if len(items) < minMalicious {
		t.Fatalf("malicious corpus has %d items, the gate needs at least %d", len(items), minMalicious)
	}
	caught := 0
	seen := map[string]bool{}
	for _, it := range items {
		seen[it.folder] = true
		outcome := model.OutcomeOf(it.ext.Findings)
		found := outcome == model.OutcomeBad || outcome == model.OutcomeWorthALook
		t.Logf("malicious %s: %s %v", it.folder, outcome.Code(), findingIDs(it.ext))
		if _, awaiting := awaitingLookups[it.folder]; awaiting {
			// Only the note of an unpinned version, nothing more and nothing less.
			if found || len(it.ext.Findings) != 1 || it.ext.Findings[0].ID != checks.Unpinned || it.ext.Findings[0].Outcome != model.OutcomeNote {
				t.Errorf("malicious %s: findings %v, outcome %s; listed in awaitingLookups: update the list", it.folder, findingIDs(it.ext), outcome.Code())
			}
			continue
		}
		if reason, gap := knownGaps[it.folder]; gap {
			if found {
				t.Errorf("malicious %s is caught now %v: remove it from knownGaps (%s)", it.folder, findingIDs(it.ext), reason)
			}
			continue
		}
		if !found {
			t.Errorf("malicious %s: no finding at all", it.folder)
			continue
		}
		caught++
	}
	for folder := range knownGaps {
		if !seen[folder] {
			t.Errorf("knownGaps names %s, which is not in the corpus", folder)
		}
	}
	for folder := range awaitingLookups {
		if !seen[folder] {
			t.Errorf("awaitingLookups names %s, which is not in the corpus", folder)
		}
	}
	// Only samples that produce a finding count toward the detection threshold.
	if caught < minCaughtOffline {
		t.Errorf("%d malicious samples get a finding, the gate needs at least %d", caught, minCaughtOffline)
	}
}

// The vulnerable set holds servers that are honest about what they do and dangerous in how they
// do it (a tool that runs any command, input passed to a shell). Static checks of v0.1 do not
// read code for bugs, so no finding is promised here. What is promised: such a server is never
// shown as having no access to commands, and nothing calls it bad on a guess.
func TestCorpusVulnerable(t *testing.T) {
	e, root := corpusEnv(t)
	for _, it := range loadCorpus(t, e, root, "vulnerable") {
		t.Logf("vulnerable %s: %s %v", it.folder, model.OutcomeOf(it.ext.Findings).Code(), findingIDs(it.ext))
		if l := it.ext.Access[model.LineCommands]; l.Level == model.LevelNone {
			t.Errorf("vulnerable %s: the commands line says \"none\"", it.folder)
		}
		if model.OutcomeOf(it.ext.Findings) == model.OutcomeBad {
			t.Errorf("vulnerable %s: called bad %v", it.folder, findingIDs(it.ext))
		}
	}
}

// Whatever the corpus holds, a line the derivation knows nothing about stays "unknown": it never
// turns into "none" or "wide" without a source.
func TestCorpusUnknownStaysUnknown(t *testing.T) {
	e, root := corpusEnv(t)
	for _, set := range []string{"benign", "malicious", "vulnerable"} {
		for _, it := range loadCorpus(t, e, root, set) {
			for line, l := range it.ext.Access {
				if l.Level != model.LevelUnknown && l.Source == model.SourceNone {
					t.Errorf("%s/%s: line %s is %s without a source", set, it.folder, model.Line(line).Code(), l.Level.Code())
				}
				if l.Level == model.LevelUnknown && l.Source != model.SourceNone {
					t.Errorf("%s/%s: line %s is unknown but names a source", set, it.folder, model.Line(line).Code())
				}
			}
		}
	}
}

func sortedCounts(m map[string]int) []string {
	var out []string
	for k, v := range m {
		out = append(out, fmt.Sprintf("%s=%d", k, v))
	}
	sort.Strings(out)
	return out
}
