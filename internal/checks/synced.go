package checks

import (
	"strconv"

	"github.com/gitua-dev/purrmit/internal/model"
)

// checkSynced adds the reason SyncedRemote to a plugin that came from the user's account and
// brings servers that connect to addresses on the internet. Discovery counted those servers on
// the plugin record (Extension.Synced), because a check sees one record at a time. A synced
// plugin with only skills or local servers, and any plugin installed on this computer, gets
// nothing.
func checkSynced(ext *model.Extension, add adder) {
	if ext.Kind != model.KindPlugin || ext.Synced == nil || ext.Synced.RemoteServers <= 0 {
		return
	}
	// It came by the user's own account; its parts are checked as any others, and one that
	// appears after the first run is new. So the fact is a note.
	add(SyncedRemote, model.OutcomeNote, "", map[string]string{ParamCount: strconv.Itoa(ext.Synced.RemoteServers)})
}

// checkPluginHooks adds the reason HooksNotRead to a plugin whose hooks discovery or the link
// check could not read (Extension.HooksNotRead).
func checkPluginHooks(ext *model.Extension, add adder) {
	if ext.Kind == model.KindPlugin && ext.HooksNotRead {
		add(HooksNotRead, model.OutcomeWorthALook, "", nil)
	}
}
