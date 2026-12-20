package env

import "runtime"

// Arch is the processor architecture in runtime.GOARCH terms ("amd64", "arm64"). It is shown by
// `purrmit doctor` next to the operating system.
func (e *Env) Arch() string { return runtime.GOARCH }
