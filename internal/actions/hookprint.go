package actions

import (
	"github.com/gitua-dev/purrmit/internal/formats"
)

// handlerPrint is the fingerprint of one hook handler where it sits: its event's key as written,
// every field of its group but the handler list (the matcher and whatever else the group holds),
// and the handler's complete parsed object. Formatting and the order of keys do not count
// (treeDigest); any other difference of a field does. Undo uses it to tell that a handler is the
// one purrmit changed, not another one in its place or one that only looks the same on a card.
func handlerPrint(event string, group, handler *formats.Node) string {
	return digest(event + "\x00" + treeDigest(groupFields(group)) + "\x00" + treeDigest(handler))
}

// groupFields is a group without its "hooks" list.
func groupFields(group *formats.Node) *formats.Node {
	if group == nil || group.Kind != formats.Object {
		return group
	}
	out := &formats.Node{Kind: formats.Object}
	for _, m := range group.Members {
		if m.Key != "hooks" {
			out.Members = append(out.Members, m)
		}
	}
	return out
}
