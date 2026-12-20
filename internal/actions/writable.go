package actions

import (
	"github.com/gitua-dev/purrmit/internal/env"
	"github.com/gitua-dev/purrmit/internal/writer"
)

// writable checks a prepared change the way Apply will write it, before the question is asked: the
// settings file of its plan and both ends of its move, through the folders the system reaches
// (writer.WritablePath, with the change's project as an anchor). A way through a link that leads
// away is refused now, not after the user said yes; Apply checks again, since the disk can change
// in between. A change that failed to prepare passes as it is.
func writable(e *env.Env) func(*Change, error) (*Change, error) {
	return func(c *Change, err error) (*Change, error) {
		if err != nil || c == nil {
			return c, err
		}
		we := e.WithProject(c.project())
		if c.plan != nil && c.plan.Path != "" {
			if _, err := writer.WritablePath(we, c.plan.Path); err != nil {
				return nil, err
			}
		}
		if c.move != nil {
			for _, p := range []string{c.move.from, c.move.to} {
				if _, err := movePath(we, p); err != nil {
					return nil, err
				}
			}
		}
		return c, nil
	}
}
