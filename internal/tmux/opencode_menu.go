package tmux

import (
	"regexp"
	"strings"
)

// openCodePermissionHeader matches the header OpenCode's permission dialog
// draws in place of the composer while a tool call waits for approval:
// "△ Permission required" above the Allow once / Always allow / Reject
// buttons, and "△ Reject permission" on its reject-with-reason step.
var openCodePermissionHeader = regexp.MustCompile(`△\s+(?:Permission required|Reject permission)`)

// hasOpenCodePermissionUI reports whether OpenCode's permission dialog is
// open near the bottom of the pane.
func hasOpenCodePermissionUI(content string) bool {
	recent := StripANSI(strings.Join(lastNLines(content, 40), "\n"))
	return openCodePermissionHeader.MatchString(recent)
}

// hasOpenCodeInteractiveMenu reports whether OpenCode is waiting on the
// user to answer a permission dialog or a question.
func hasOpenCodeInteractiveMenu(content string) bool {
	return hasOpenCodePermissionUI(content) || hasOpenCodeQuestionUI(content)
}
