package inventory

import (
	"reflect"
	"sync"

	"github.com/gitua-dev/purrmit/internal/checks"
	"github.com/gitua-dev/purrmit/internal/clients"
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/model"
)

// Memory keeps, from one scan of a launch to the next, what the text rules found in the folders: they
// are nearly all the work of a scan, and between two scans nearly every folder stays as it was.
//
// Every file is read again each time, and what was found before is taken only for a bundle equal to the
// old one in every field. The text rules see nothing but that bundle and the kind of the extension,
// so they would find the same again. Everything else about a record is worked out anew: its launch, its
// keys, its access, the unread entries, how a finding is shown.
//
// It holds what the last scan used and nothing older. The zero value is empty and ready. It is safe
// for use by several goroutines.
type Memory struct {
	mu   sync.Mutex
	last kept
}

// kept is what a scan used: the bundles by where they came from, and what was found in them.
type kept struct {
	bundles map[bundleKey]*model.Bundle
	found   map[foundKey]*checks.Cache
}

// bundleKey is where a bundle came from: a folder read whole, or, with the ID of a plugin, the
// plugin's own part of its folder.
type bundleKey struct{ dir, plugin string }

// foundKey is all that what the text rules find depends on.
type foundKey struct {
	bundle *model.Bundle
	kind   model.Kind
}

func newKept() kept {
	return kept{bundles: map[bundleKey]*model.Bundle{}, found: map[foundKey]*checks.Cache{}}
}

// Load is LoadProgress that takes over what the scan before it found in the folders that are the
// same.
func (mem *Memory) Load(e *env.Env, progress func(app clients.AppResult)) Inventory {
	w := newWork(e)
	mem.mu.Lock()
	w.last = mem.last
	mem.mu.Unlock()
	inv := w.load(progress)
	mem.mu.Lock()
	mem.last = w.now
	mem.mu.Unlock()
	return inv
}

// settle is the bundle to go on with for one just read: the one of the scan before when the two are
// the same.
func (w *work) settle(key bundleKey, b *model.Bundle) *model.Bundle {
	if b == nil {
		return nil
	}
	if was := w.last.bundles[key]; was != nil && reflect.DeepEqual(was, b) {
		b = was
	}
	w.mu.Lock()
	defer w.mu.Unlock()
	w.now.bundles[key] = b
	return b
}

// foundIn is where the findings of the files of ext are kept, by its bundle and kind.
func (w *work) foundIn(ext *model.Extension) *checks.Cache {
	if ext.Bundle == nil {
		return nil
	}
	key := foundKey{ext.Bundle, ext.Kind}
	w.mu.Lock()
	defer w.mu.Unlock()
	c := w.now.found[key]
	if c == nil {
		if c = w.last.found[key]; c == nil {
			c = checks.NewCache()
		}
		w.now.found[key] = c
	}
	return c
}
