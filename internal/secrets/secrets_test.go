package secrets_test

import (
	"encoding/json"
	"fmt"
	"log/slog"
	"strings"
	"testing"

	"github.com/gitua-dev/purrmit/internal/secrets"
)

func TestValueNeverPrintsInClear(t *testing.T) {
	const raw = "ghp_FixtureSecretValue0123456789"
	v := secrets.New(raw)
	type holder struct {
		Name  string
		Value secrets.Value
		Ptr   *secrets.Value
		Map   map[string]secrets.Value
		List  []secrets.Value
	}
	h := holder{Name: "GITHUB_TOKEN", Value: v, Ptr: &v, Map: map[string]secrets.Value{"k": v}, List: []secrets.Value{v}}

	var outputs []string
	for _, verb := range []string{"%v", "%+v", "%#v", "%s", "%q", "%x", "%X", "%d", "%T%v"} {
		outputs = append(outputs, fmt.Sprintf(verb, v), fmt.Sprintf(verb, h), fmt.Sprintf(verb, &h))
	}
	outputs = append(outputs, fmt.Sprint(v), fmt.Sprintln(h), v.String(), v.GoString())
	js, err := json.Marshal(h)
	if err != nil {
		t.Fatal(err)
	}
	outputs = append(outputs, string(js))
	var log strings.Builder
	slog.New(slog.NewTextHandler(&log, nil)).Info("x", "v", v, "h", h)
	slog.New(slog.NewJSONHandler(&log, nil)).Info("x", "v", v, "h", h)
	outputs = append(outputs, log.String())

	for _, out := range outputs {
		if strings.Contains(out, raw) || strings.Contains(out, fmt.Sprintf("%x", raw)) {
			t.Errorf("secret leaked: %s", out)
		}
	}
	if v.Reveal() != raw {
		t.Error("Reveal must return the raw value")
	}
	if !strings.Contains(string(js), secrets.Mask) {
		t.Errorf("JSON should carry the mask: %s", js)
	}
}
