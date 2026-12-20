package verdict

import (
	"testing"
	"time"

	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/store"
)

// A window that read memory earlier and saves later preserves what another window
// learned in between: the later scan (LastSeen), that a thing is known, that it was checked.
func TestStaleWindowKeepsTheOthersScan(t *testing.T) {
	e := testEnv(t)
	scan := func() []clients.AppResult { return world(server("claude-code", "x"), server("claude-code", "y")) }
	Open(e).Judge(scan())

	at(e, day0.Add(24*time.Hour))
	a := Open(e)
	appsA := scan()
	a.Judge(appsA)

	at(e, day0.Add(72*time.Hour))
	Open(e).Judge(scan())

	at(e, day0.Add(73*time.Hour))
	if err := a.Answer(appsA, []Ref{{App: 0, Ext: 1}}, store.AnswerKeep); err != nil {
		t.Fatal(err)
	}
	seen, err := store.LoadSeen(e)
	if err != nil {
		t.Fatal(err)
	}
	x := seen.Items[key(e, &appsA[0].Extensions[0], nil)]
	if x == nil || !x.LastSeen.Equal(day0.Add(72*time.Hour)) {
		t.Fatalf("x = %+v, want the other window's scan of day 3 kept", x)
	}
}
