package launch

import "strings"

// The options of powershell.exe and pwsh, in the one place every reader of a PowerShell command
// line takes them from. PowerShell accepts any beginning of an option's name that is long
// enough to tell it from the others, so each option is a full name and the shortest beginning
// that names it; options with a value take the next argument.

type psOption struct {
	name string
	min  int // the shortest beginning PowerShell takes for this option
}

var (
	psValueOptions = []psOption{
		{"windowstyle", 1}, {"executionpolicy", 2}, {"inputformat", 3}, {"outputformat", 1},
		{"version", 1}, {"psconsolefile", 2}, {"configurationname", 4}, {"workingdirectory", 2},
		{"custompipename", 2}, {"settingsfile", 2},
	}
	psSwitches = []psOption{
		{"noprofile", 3}, {"nologo", 3}, {"noninteractive", 4}, {"noexit", 3}, {"mta", 3}, {"sta", 3},
		{"login", 1}, {"interactive", 1},
	}
	// psAliases are the short names PowerShell documents next to the long ones.
	psValueAliases = []string{"ep", "ex", "if", "of", "wd", "config"}
)

// psOptionName returns the name of a PowerShell option, lower-cased, without its dash; "" when
// the argument is no option.
func psOptionName(arg string) string {
	low := strings.ToLower(arg)
	if len(low) < 2 || low[0] != '-' && low[0] != '/' {
		return ""
	}
	return low[1:]
}

func psMatches(name string, opts []psOption) bool {
	for _, o := range opts {
		if len(name) >= o.min && strings.HasPrefix(o.name, name) {
			return true
		}
	}
	return false
}

// IsPSEncodedFlag matches -EncodedCommand and every beginning of it PowerShell accepts (-e, -en,
// -enc, ...), and -ec.
func IsPSEncodedFlag(arg string) bool {
	name := psOptionName(arg)
	return name != "" && (name == "ec" || strings.HasPrefix("encodedcommand", name))
}

// isPSCommandFlag matches -Command and its beginnings (-c, -co, ...).
func isPSCommandFlag(arg string) bool {
	low := strings.ToLower(arg)
	return len(low) > 1 && low[0] == '-' && strings.HasPrefix("-command", low)
}

// isPSFileFlag matches -File and its beginnings (-f, -fi, ...).
func isPSFileFlag(arg string) bool {
	low := strings.ToLower(arg)
	return len(low) > 1 && low[0] == '-' && strings.HasPrefix("-file", low)
}

// isPSValueOption matches an option that takes the next argument as its value: -WindowStyle,
// -ExecutionPolicy and the rest, written in full, as a beginning or as a documented alias.
func isPSValueOption(arg string) bool {
	name := psOptionName(arg)
	if name == "" || IsPSEncodedFlag(arg) || isPSCommandFlag(arg) || isPSFileFlag(arg) {
		return false
	}
	for _, a := range psValueAliases {
		if name == a {
			return true
		}
	}
	return psMatches(name, psValueOptions)
}

// isPSSwitch matches an option without a value: -NoProfile, -NonInteractive and the rest.
func isPSSwitch(arg string) bool {
	name := psOptionName(arg)
	return name != "" && (name == "nop" || name == "noni" || psMatches(name, psSwitches))
}
