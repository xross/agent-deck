package tmux

import (
	"sync"
	"time"
)

// A session-name target (`-t agentdeck_foo`) is the session's ACTIVE pane.
// Once the operator splits the agent window (say, a shell beside Claude) or
// opens another window and focuses it, that is no longer the agent: status
// was read from the shell's screen and `session send` typed into the shell.
// Screen reads and keystrokes meant for the agent go to agentPaneTarget
// instead, which names the agent's pane by its immutable id whenever the
// session has more than one pane. A single-pane session keeps the session
// name, so nothing changes for it.

// paneInfoLazyRefreshInterval bounds the on-demand pane listing a process
// without the TUI's per-tick refresh (the CLI) makes to resolve agent panes:
// one `list-panes -a` serves every session for the cache's freshness window.
const paneInfoLazyRefreshInterval = 2 * time.Second

var (
	paneInfoLazyMu   sync.Mutex
	paneInfoLazyLast time.Time
)

// ensurePaneInfoFresh refreshes the pane cache when it is stale and no
// refresh ran in the last paneInfoLazyRefreshInterval.
func ensurePaneInfoFresh() {
	paneInfoLazyMu.Lock()
	defer paneInfoLazyMu.Unlock()
	paneCacheMu.RLock()
	fresh := paneCacheData != nil && time.Since(paneCacheTime) <= 4*time.Second
	paneCacheMu.RUnlock()
	if fresh || time.Since(paneInfoLazyLast) < paneInfoLazyRefreshInterval {
		return
	}
	paneInfoLazyLast = time.Now()
	RefreshPaneInfoCache()
}

// agentPaneID returns the agent pane's tmux id when the session has more
// than one pane, "" when the session-name target already is the agent (one
// pane) or the pane cannot be resolved.
func (s *Session) agentPaneID() string {
	if s == nil {
		return ""
	}
	// The pane cache lists the default socket's server only.
	if s.SocketName != DefaultSocketName() {
		return ""
	}
	name := s.TmuxName()
	info, ok := GetCachedPaneInfo(name)
	if !ok {
		ensurePaneInfoFresh()
		info, ok = GetCachedPaneInfo(name)
	}
	if !ok || info.Panes < 2 || paneIDNumber(info.PaneID) < 0 {
		return ""
	}
	return info.PaneID
}

// agentPaneTarget is the tmux target for the agent's pane: its pane id in a
// multi-pane session, else the session name.
func (s *Session) agentPaneTarget() string {
	return s.agentPaneTargetOr(s.TmuxName())
}

// agentPaneTargetOr is agentPaneTarget with an explicit fallback target for
// the single-pane case, for callers that address the primary window.
func (s *Session) agentPaneTargetOr(fallback string) string {
	if id := s.agentPaneID(); id != "" {
		return id
	}
	return fallback
}

// keyTarget maps a session-level target (the session name or the primary
// window) to the agent pane; any other target (an explicit window or pane)
// is returned unchanged.
func (s *Session) keyTarget(target string) string {
	name := s.TmuxName()
	if target == name || target == name+":^" {
		return s.agentPaneTargetOr(target)
	}
	return target
}
