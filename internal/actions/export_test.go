package actions

// PauseSweep makes the cleanup of moved folders call pause between reading the history and listing
// the folders; the returned function takes it away.
func PauseSweep(pause func()) func() {
	sweepPause = pause
	return func() { sweepPause = nil }
}
