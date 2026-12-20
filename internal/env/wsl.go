package env

import (
	"path/filepath"
	"strings"
)

// maxWindowsProfiles caps how many Windows user folders one scan looks at.
const maxWindowsProfiles = 64

// windowsViewKey marks an Env made by WindowsViews. No real environment variable can have a NUL
// in its name, so the mark cannot come from the process environment.
const windowsViewKey = "\x00windows-view"

// Windows profile folders that belong to no person.
var skippedWindowsProfiles = map[string]bool{
	"public": true, "default": true, "default user": true, "all users": true,
}

// IsWSL reports whether purrmit runs inside Windows Subsystem for Linux: WSL_DISTRO_NAME is set,
// or /proc/version (read through {sysroot}) names Microsoft. Only a Linux Env can be WSL.
func (e *Env) IsWSL() bool {
	if e.OS != "linux" || e.IsWindowsView() {
		return false
	}
	if e.Getenv("WSL_DISTRO_NAME") != "" {
		return true
	}
	path, ok := e.Expand("{sysroot}/proc/version")
	if !ok {
		return false
	}
	data, err := e.ReadFile(path)
	if err != nil {
		return false
	}
	return strings.Contains(strings.ToLower(string(data)), "microsoft")
}

// IsWindowsView reports whether this Env is a view of one Windows user folder, as seen from WSL.
func (e *Env) IsWindowsView() bool {
	_, ok := e.vars[windowsViewKey]
	return ok
}

// WindowsViews returns, inside WSL, one Env per Windows user folder under /mnt/c/Users, with
// Windows path rules. The views carry no environment variables of the WSL side and no working
// directory: project folders and relocation variables belong to the Linux side only. Outside WSL
// it returns nil, so nothing under /mnt is ever looked at there.
func (e *Env) WindowsViews() []*Env {
	if !e.IsWSL() {
		return nil
	}
	users, ok := e.Expand("{sysroot}/mnt/c/Users")
	if !ok {
		return nil
	}
	entries, err := e.ReadDir(users)
	if err != nil {
		return nil
	}
	var views []*Env
	for _, entry := range entries {
		if !entry.IsDir() || skippedWindowsProfiles[strings.ToLower(entry.Name())] {
			continue
		}
		if len(views) == maxWindowsProfiles {
			break
		}
		views = append(views, e.windowsView(filepath.Join(users, entry.Name())))
	}
	return views
}

func (e *Env) windowsView(home string) *Env {
	return &Env{
		OS:      "windows",
		Home:    home,
		Now:     e.Now,
		SysRoot: e.SysRoot,
		vars:    map[string]string{windowsViewKey: "1"},
		jail:    e.jail,
		// A refused path is reported through the same hook as on the Linux side.
		onEscape: e.onEscape,
	}
}

// UserNames returns the names of the people whose folders this Env sees: the owner of Home and,
// inside WSL, the Windows users. `purrmit doctor` replaces them in the paths it prints.
func (e *Env) UserNames() []string {
	var names []string
	add := func(name string) {
		if name == "" || name == "." || name == string(filepath.Separator) {
			return
		}
		for _, have := range names {
			if strings.EqualFold(have, name) {
				return
			}
		}
		names = append(names, name)
	}
	add(filepath.Base(e.Home))
	for _, view := range e.WindowsViews() {
		add(filepath.Base(view.Home))
	}
	return names
}
