package session

import (
	"testing"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/tmux"
)

func reloadPair(id, prevPane, nextPane string) (prev, next *Instance) {
	prev = NewInstanceWithTool(id, "/tmp", "claude")
	prev.ID = id
	prev.tmuxSession = tmux.ReconnectSessionLazy(prevPane, id, "/tmp", "claude", "idle")
	next = NewInstanceWithTool(id, "/tmp", "claude")
	next.ID = id
	next.tmuxSession = tmux.ReconnectSessionLazy(nextPane, id, "/tmp", "claude", "idle")
	return prev, next
}

// The TUI swaps in freshly loaded sessions on every storage reload.
// CarryOverReloadState hands each rebuilt tmux session the one the same
// Instance ID had before, so the sidebar keeps the detail the old one last
// showed until the next status pass. Whether a pair inherits (same pane name)
// or starts clean (pane restarted between loads) is decided by
// tmux.Session.InheritCachedSubstate and tested in internal/tmux
// (TestInheritCachedSubstate_SamePaneKeepsDetail and
// TestInheritCachedSubstate_DifferentPaneStaysEmpty).
func TestCarryOverReloadState_PairsSameSessionByID(t *testing.T) {
	prev, next := reloadPair("carry-same", "agentdeck_carry_1111", "agentdeck_carry_1111")
	other, _ := reloadPair("carry-other", "agentdeck_carry_3333", "agentdeck_carry_3333")

	pairs := reloadCarryPairs([]*Instance{other, prev}, []*Instance{next})

	if len(pairs) != 1 {
		t.Fatalf("reloadCarryPairs returned %d pairs, want 1", len(pairs))
	}
	if pairs[0].next != next.GetTmuxSession() {
		t.Fatalf("pair.next is not the rebuilt session's tmux session")
	}
	if pairs[0].prev != prev.GetTmuxSession() {
		t.Fatalf("pair.prev is not the tmux session the same ID had before the reload")
	}
}

// A session that was not loaded before the reload has nothing to inherit.
func TestCarryOverReloadState_NewSessionHasNoPrev(t *testing.T) {
	prev, _ := reloadPair("carry-old", "agentdeck_carry_1111", "agentdeck_carry_1111")
	_, next := reloadPair("carry-new", "agentdeck_carry_2222", "agentdeck_carry_2222")

	pairs := reloadCarryPairs([]*Instance{prev}, []*Instance{next})

	if len(pairs) != 1 || pairs[0].prev != nil {
		t.Fatalf("reloadCarryPairs = %+v, want one pair with no prev", pairs)
	}
}

// Remote sessions are not part of the storage reload. They reach the TUI as
// RemoteSessionInfo rows from the remote host's own `agent-deck list` over
// SSH, which runs the CLI load path on that host. The TUI holds no tmux
// session or acknowledgment for them, so there is nothing to carry over.
func TestCarryOverReloadState_RemoteSessions(t *testing.T) {
	t.Skip("not applicable: RemoteSessionInfo comes from the remote's own CLI load over SSH, not the local storage reload")
}

// The OpenCode stream status lives only in memory. A reload that dropped it
// made the next stream reading look like a transition, which cleared the
// seen mark of every idle OpenCode session at once (they all turned waiting).
func TestCarryOverReloadState_KeepsOpenCodeStreamStatus(t *testing.T) {
	prev, next := reloadPair("carry-sse", "agentdeck_carry_5555", "agentdeck_carry_5555")
	next.CreatedAt, next.LastStartedAt = prev.CreatedAt, prev.LastStartedAt
	at := time.Now()
	prev.UpdateOpenCodeSSEStatus("waiting", at)
	prev.GetTmuxSession().Acknowledge()
	next.GetTmuxSession().Acknowledge()

	CarryOverReloadState([]*Instance{prev}, []*Instance{next})

	if next.sseStatus != "waiting" || !next.sseLastUpdate.Equal(at) {
		t.Fatalf("stream status not carried: %q at %v", next.sseStatus, next.sseLastUpdate)
	}
	next.UpdateOpenCodeSSEStatus("waiting", time.Now())
	if !next.GetTmuxSession().IsAcknowledged() {
		t.Fatal("the same stream status after a reload must keep the seen mark")
	}
}

// The first stream reading an instance gets is not a transition and must not
// clear the seen mark; a real change afterwards still does.
func TestUpdateOpenCodeSSEStatus_FirstReadingKeepsSeenMark(t *testing.T) {
	inst := NewInstanceWithTool("sse-first", "/tmp", "opencode")
	inst.tmuxSession = tmux.ReconnectSessionLazy("agentdeck_sse_first_7777", "sse-first", "/tmp", "opencode", "idle")
	inst.GetTmuxSession().Acknowledge()

	inst.UpdateOpenCodeSSEStatus("waiting", time.Now())
	if !inst.GetTmuxSession().IsAcknowledged() {
		t.Fatal("the first stream reading cleared the seen mark")
	}
	inst.UpdateOpenCodeSSEStatus("running", time.Now())
	inst.UpdateOpenCodeSSEStatus("waiting", time.Now())
	if inst.GetTmuxSession().IsAcknowledged() {
		t.Fatal("a finished turn must clear the seen mark")
	}
}
