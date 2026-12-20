package clients

import (
	"github.com/gitua-dev/purrmit/internal/formats"
	"github.com/gitua-dev/purrmit/internal/model"
)

// eventMap builds an event map node by hand: events keep the order they were first added in.
type eventMap struct {
	node  *formats.Node
	index map[string]int
}

func newEventMap() *eventMap {
	return &eventMap{node: &formats.Node{Kind: formats.Object}, index: map[string]int{}}
}

// add appends groups to an event, creating the event on its first use.
func (m *eventMap) add(event string, groups ...*formats.Node) {
	i, ok := m.index[event]
	if !ok {
		i = len(m.node.Members)
		m.index[event] = i
		m.node.Members = append(m.node.Members, formats.Member{Key: event, Value: &formats.Node{Kind: formats.Array}})
	}
	arr := m.node.Members[i].Value
	arr.Items = append(arr.Items, groups...)
}

// withFields copies an object node with some members replaced; a key in set that the object
// does not have is appended.
func withFields(obj *formats.Node, set map[string]*formats.Node) *formats.Node {
	out := &formats.Node{Kind: formats.Object, Members: make([]formats.Member, 0, len(obj.Members)+len(set))}
	done := map[string]bool{}
	for _, m := range obj.Members {
		if v, ok := set[m.Key]; ok {
			out.Members = append(out.Members, formats.Member{Key: m.Key, Value: v})
			done[m.Key] = true
			continue
		}
		out.Members = append(out.Members, m)
	}
	for k, v := range set {
		if !done[k] {
			out.Members = append(out.Members, formats.Member{Key: k, Value: v})
		}
	}
	return out
}

// liveHookRecords reads two views of one file's hooks: all holds every handler, live only those
// that are switched on. A program with at least one live handler keeps just those events; a
// program whose handlers are all switched off stays in the list with the state "disabled" and
// all its events, so that the user still sees it. Names and order come from the full view, so a
// switch does not rename a hook. unread keeps the handlers it cannot read (ownHookRecords).
func liveHookRecords(all, live *formats.Node, base model.Extension, flat, unread bool) []model.Extension {
	recs, _ := liveNamedHookRecordsCapped(all, live, base, flat, nil, unread)
	return recs
}

// liveHookRecordsCapped is liveHookRecords, and whether the file held more handlers than are
// read.
func liveHookRecordsCapped(all, live *formats.Node, base model.Extension, flat, unread bool) ([]model.Extension, bool) {
	return liveNamedHookRecordsCapped(all, live, base, flat, nil, unread)
}

// liveNamedHookRecordsCapped is liveHookRecords with the names a file gives some programs
// (namedHookRecords) and whether the file held more handlers than maxHooksPerFile.
func liveNamedHookRecordsCapped(all, live *formats.Node, base model.Extension, flat bool, names map[string]string, unread bool) ([]model.Extension, bool) {
	records, capped := hookRecordsAt(all, base, flat, names, unread, nil)
	if live == all {
		return records, capped
	}
	on := map[string]model.Extension{}
	for _, r := range namedHookRecords(live, base, flat, nil, unread) {
		on[r.Program] = r
	}
	for i := range records {
		if r, ok := on[records[i].Program]; ok {
			records[i].Events, records[i].Launch = r.Events, r.Launch
		} else {
			records[i].State = model.StateDisabled
		}
	}
	return records, capped
}
