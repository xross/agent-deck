package session

import (
	"log/slog"
	"time"
)

// OpenCode 2's shared service can keep a session in session.active after its
// turn has ended, so the event stream and the status poll both go on saying
// "running" while the pane sits at an idle prompt (seen with 2.4.4, for
// minutes). The pane is OpenCode's own TUI: while a turn runs its footer
// shows the busy indicator ("esc interrupt"). A service verdict of a running
// turn is therefore checked against the pane, and the pane wins once it has
// read not-busy for openCodePaneVetoAfter without a break. A background job
// the service reports is not checked: it outlives the turn and the pane reads
// idle while it runs.

// openCodePaneVetoAfter is how long the pane must read not-busy before it
// outranks the service. Long enough to ride out a redraw or a gap between
// tool calls, short enough that a stuck light clears on its own.
const openCodePaneVetoAfter = 20 * time.Second

// openCodePaneVetoesRunningLocked reports whether the pane contradicts a
// service verdict that the bound session's turn is running. Caller holds
// i.mu; it is released for the capture, so the caller must recheck for a
// stop that landed meanwhile.
func (i *Instance) openCodePaneVetoesRunningLocked() bool {
	ts := i.tmuxSession
	if ts == nil {
		return false
	}
	i.mu.Unlock()
	status, err := ts.GetStatus()
	i.mu.Lock()
	switch {
	case err != nil || status == "active" || status == "starting":
		i.openCodePaneIdleSince = time.Time{}
		i.openCodePaneVetoed = false
		return false
	case status == "inactive":
		// The pane is gone: let the pane path report how it ended.
		return true
	}
	now := time.Now()
	if i.openCodePaneIdleSince.IsZero() {
		i.openCodePaneIdleSince = now
	}
	if now.Sub(i.openCodePaneIdleSince) < openCodePaneVetoAfter {
		return false
	}
	if !i.openCodePaneVetoed {
		i.openCodePaneVetoed = true
		sessionLog.Debug("opencode_service_running_pane_idle",
			slog.String("instance_id", i.ID),
			slog.String("title", i.Title),
			slog.String("opencode_session", i.OpenCodeSessionID),
			slog.String("pane_status", status))
	}
	return true
}
