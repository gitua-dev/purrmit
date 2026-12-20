package actions

import "github.com/gitua-dev/purrmit/internal/writer"

// ChangeFootprint exposes a planned edit or move to the external corpus test.
func ChangeFootprint(c *Change) (plan *writer.Plan, from, to string) {
	if c.move != nil {
		from, to = c.move.from, c.move.to
	}
	return c.plan, from, to
}
