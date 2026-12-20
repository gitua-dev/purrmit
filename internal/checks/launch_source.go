package checks

import (
	"strings"

	"github.com/gitua-dev/purrmit/internal/launch"
	"github.com/gitua-dev/purrmit/internal/model"
)

const (
	LaunchOtherSource = "launch-other-source"
	LaunchSteering    = "launch-steering"
)

func checkLaunchSource(info launch.Info, add adder) {
	if info.OtherSource {
		add(LaunchOtherSource, model.OutcomeWorthALook, "", map[string]string{ParamHost: info.SourceHost})
	}
	seen := map[string]bool{}
	for _, name := range info.InjectionNames {
		if !seen[name] {
			add(LaunchSteering, model.OutcomeWorthALook, "", map[string]string{ParamName: name})
			seen[name] = true
		}
	}
}

// An inline option such as --registry=URL already has a value. Using it
// as the next argument's label could disclose credentials in the URL.
func separateValueFlag(arg string) bool {
	return strings.HasPrefix(arg, "-") && !strings.Contains(arg, "=")
}
