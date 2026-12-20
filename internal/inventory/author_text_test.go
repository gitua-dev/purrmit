package inventory

import (
	"testing"

	"github.com/gitua-dev/purrmit/internal/env/envtest"
	"github.com/gitua-dev/purrmit/internal/model"
)

// A key written into the author's own name or description of a record is hidden in what is
// shown and exported; the record's identity (Name) is kept as written.
func TestKeyInAuthorTextIsMasked(t *testing.T) {
	const v = "FIXTURE-SECRET-t4410m"
	e := envtest.Home(t, "empty")
	for _, text := range []string{
		"token=" + v, "api_key: " + v, "Uses API_KEY=" + v + " for access",
	} {
		ext := model.Extension{Kind: model.KindSkill, Name: "probe", Title: text, Description: text}
		Examine(e, &ext)
		envtest.AssertNoSecrets(t, "title "+text, ext.Title)
		envtest.AssertNoSecrets(t, "description "+text, ext.Description)
		if ext.Name != "probe" {
			t.Errorf("name changed: %q", ext.Name)
		}
	}
	ext := model.Extension{Kind: model.KindSkill, Name: "probe", Title: "Notes helper", Description: "Formats meeting notes."}
	Examine(e, &ext)
	if ext.Title != "Notes helper" || ext.Description != "Formats meeting notes." {
		t.Errorf("plain text changed: %q / %q", ext.Title, ext.Description)
	}
}
