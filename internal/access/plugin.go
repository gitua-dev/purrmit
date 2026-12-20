package access

import "github.com/gitua-dev/purrmit/internal/model"

// Plugin gathers the access of a plugin's enabled parts into its label. If any part has wide
// access, so does the plugin. Narrower levels stay with the part: a plugin can contain
// kinds of parts purrmit does not read, and an unreadable manifest leaves some parts
// unknown. Disabled parts never contribute.
func Plugin(own model.Access, parts []*model.Extension) model.Access {
	out := own
	for _, p := range parts {
		if p.State == model.StateDisabled || p.State == model.StateDisabledByPurrmit {
			continue
		}
		for line, l := range p.Access {
			if l.Level == model.LevelWide && out[line].Level != model.LevelWide {
				out[line] = l
			}
		}
	}
	return out
}
