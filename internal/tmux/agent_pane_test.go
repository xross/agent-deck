package tmux

import (
	"strings"
	"testing"
)

func paneLine(fields ...string) string { return strings.Join(fields, tmuxFieldSep) }

func TestParseListPanesOutput_AgentPane(t *testing.T) {
	out := strings.Join([]string{
		// Single pane.
		paneLine("solo", "claude", "0", "0", "0", "%3", "✳ solo"),
		// Split: Claude on the left, the operator's shell beside it.
		paneLine("split", "2.1.332", "0", "0", "0", "%7", "✳ weekly report"),
		paneLine("split", "bash", "0", "0", "1", "%9", "~/sandboxes/sb_xstuff"),
		// Restarted after the split: the agent is still pane 0 but now has
		// a newer pane id than the operator's pane.
		paneLine("restarted", "opencode", "0", "0", "0", "%24", "OC | x"),
		paneLine("restarted", "vim", "0", "0", "1", "%23", "vim"),
		// A second window, focused or not, never holds the agent.
		paneLine("win", "codex", "0", "1", "0", "%20", "codex"),
		paneLine("win", "bash", "0", "2", "0", "%5", "logs"),
	}, "\n")
	got, _ := parseListPanesOutput(out)
	want := map[string]struct {
		id      string
		panes   int
		command string
	}{
		"solo":      {"%3", 1, "claude"},
		"split":     {"%7", 2, "2.1.332"},
		"restarted": {"%24", 2, "opencode"},
		"win":       {"%20", 2, "codex"},
	}
	for name, w := range want {
		info, ok := got[name]
		if !ok {
			t.Fatalf("%s missing from parse", name)
		}
		if info.PaneID != w.id || info.Panes != w.panes || info.CurrentCommand != w.command {
			t.Errorf("%s = {id %q panes %d cmd %q}, want {id %q panes %d cmd %q}",
				name, info.PaneID, info.Panes, info.CurrentCommand, w.id, w.panes, w.command)
		}
	}
}

func TestParseListPanesOutput_LegacyFormat(t *testing.T) {
	got, _ := parseListPanesOutput(paneLine("old", "claude", "0", "0", "0", "title"+tmuxFieldSep+"with sep"))
	info := got["old"]
	if info.PaneID != "" || info.Panes != 1 || info.Title != "title"+tmuxFieldSep+"with sep" {
		t.Errorf("legacy line parsed as %+v", info)
	}
}

func TestParseListPanesWithActivityOutput_AgentPane(t *testing.T) {
	out := strings.Join([]string{
		paneLine("split", "100", "2.1.332", "0", "0", "0", "%7", "✳ weekly report"),
		paneLine("split", "250", "bash", "0", "0", "1", "%9", "~/sb"),
		// The older seven-field line, without #{pane_id}.
		paneLine("old", "50", "claude", "0", "0", "0", "title"+tmuxFieldSep+"with sep"),
	}, "\n")
	activity, panes, _ := parseListPanesWithActivityOutput(out)
	if info := panes["split"]; info.PaneID != "%7" || info.Panes != 2 || info.CurrentCommand != "2.1.332" {
		t.Errorf("split = %+v, want the agent pane %%7 of 2", info)
	}
	if activity["split"] != 250 {
		t.Errorf("split activity = %d, want the newest pane's 250", activity["split"])
	}
	if info := panes["old"]; info.PaneID != "" || info.Panes != 1 || info.Title != "title"+tmuxFieldSep+"with sep" {
		t.Errorf("legacy line parsed as %+v", info)
	}
}

func TestAgentPaneTarget(t *testing.T) {
	SeedPaneInfoCacheForTest(t, map[string]PaneInfo{
		"split": {PaneID: "%7", Panes: 2},
		"solo":  {PaneID: "%3", Panes: 1},
	})
	split := &Session{Name: "split", SocketName: DefaultSocketName()}
	solo := &Session{Name: "solo", SocketName: DefaultSocketName()}
	if got := split.agentPaneTarget(); got != "%7" {
		t.Errorf("split session target = %q, want the agent pane %%7", got)
	}
	if got := split.keyTarget("split:^"); got != "%7" {
		t.Errorf("split primary-window target = %q, want %%7", got)
	}
	if got := split.keyTarget("split:2"); got != "split:2" {
		t.Errorf("explicit window target rewritten to %q", got)
	}
	if got := solo.agentPaneTarget(); got != "solo" {
		t.Errorf("single-pane session target = %q, want the session name", got)
	}
	other := &Session{Name: "split", SocketName: "elsewhere-" + DefaultSocketName()}
	if got := other.agentPaneTarget(); got != "split" {
		t.Errorf("session on another socket target = %q, want the session name", got)
	}
}
