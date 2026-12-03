package session

import (
	"database/sql"
	"errors"
	"os"
	"strings"
	"time"

	"github.com/asheshgoplani/agent-deck/internal/tmux"
)

// OpenCode titles its terminal "OC | <session title>" after the session the
// TUI is showing. A new conversation started inside the pane (/new, or a
// session picked from the list) moves that title while agent-deck stays
// bound to the old session: a bound 2.x instance never rotates to a sibling.
// The pane title is the pane's own TUI speaking, so it is used to follow the
// pane to the session it now shows.

const openCodePaneTitlePrefix = "OC | "

// openCodePaneTitleSessionTitle returns the session title in an OpenCode
// pane title, "" when the title is not OpenCode's.
func openCodePaneTitleSessionTitle(paneTitle string) string {
	title, ok := strings.CutPrefix(strings.TrimSpace(paneTitle), openCodePaneTitlePrefix)
	if !ok {
		return ""
	}
	return strings.TrimSpace(title)
}

// openCodeTitleMatches reports whether a stored session title is the one a
// pane title shows; a long title may be cut short with an ellipsis there.
func openCodeTitleMatches(shown, stored string) bool {
	if shown == stored {
		return true
	}
	for _, ellipsis := range []string{"…", "..."} {
		if prefix, ok := strings.CutSuffix(shown, ellipsis); ok && prefix != "" {
			return strings.HasPrefix(stored, strings.TrimSpace(prefix))
		}
	}
	return false
}

// openCodePaneTitleSession returns the session the pane's title says the
// OpenCode TUI is showing when that is not currentID: the most recently
// updated unarchived session with that title in the current session's
// directory. "" keeps the binding: no fresh OpenCode pane title, the title
// still names the current session, or no session matches it.
func (i *Instance) openCodePaneTitleSession(currentID string) string {
	i.mu.RLock()
	tmuxSession := i.tmuxSession
	i.mu.RUnlock()
	if currentID == "" || tmuxSession == nil {
		return ""
	}
	info, ok := tmux.GetCachedPaneInfo(tmuxSession.TmuxName())
	if !ok {
		return ""
	}
	shown := openCodePaneTitleSessionTitle(info.Title)
	if shown == "" {
		return ""
	}
	id, err := openCodeSessionByTitle(currentID, shown)
	if err != nil {
		sessionLog.Debug("opencode_pane_title_lookup_failed")
		return ""
	}
	return id
}

// openCodeSessionByTitle looks shown up in OpenCode's store, read-only.
func openCodeSessionByTitle(currentID, shown string) (string, error) {
	path := openCodeDBPath()
	if path == "" {
		return "", nil
	}
	if _, err := os.Stat(path); err != nil {
		if errors.Is(err, os.ErrNotExist) {
			return "", nil
		}
		return "", err
	}
	db, err := sql.Open("sqlite", "file:"+path+"?mode=ro&_pragma=busy_timeout(2000)&_pragma=query_only(1)")
	if err != nil {
		return "", err
	}
	defer db.Close()
	db.SetMaxOpenConns(1)

	var currentTitle, directory string
	err = db.QueryRow(`SELECT title, directory FROM session_v2 WHERE id = ?`, currentID).Scan(&currentTitle, &directory)
	if errors.Is(err, sql.ErrNoRows) {
		return "", nil
	}
	if err != nil {
		return "", err
	}
	if openCodeTitleMatches(shown, currentTitle) {
		return "", nil
	}
	rows, err := db.Query(`SELECT id, title FROM session_v2
		WHERE directory = ? AND id != ? AND time_archived IS NULL
		ORDER BY time_updated DESC LIMIT 200`, directory, currentID)
	if err != nil {
		return "", err
	}
	defer rows.Close()
	for rows.Next() {
		var id, title string
		if err := rows.Scan(&id, &title); err != nil {
			return "", err
		}
		if openCodeTitleMatches(shown, title) {
			return id, nil
		}
	}
	return "", rows.Err()
}

// openCodeTitleScanInterval rate-limits followOpenCodePaneTitle.
const openCodeTitleScanInterval = 5 * time.Second

// followOpenCodePaneTitle rebinds an OpenCode instance to the session its
// pane title shows, through the same path as the discovery scan. Used for
// idle instances, which the discovery scan skips. The caller must not hold
// i.mu.
func (i *Instance) followOpenCodePaneTitle() {
	i.mu.Lock()
	if time.Since(i.lastOpenCodeTitleScanAt) < openCodeTitleScanInterval {
		i.mu.Unlock()
		return
	}
	i.lastOpenCodeTitleScanAt = time.Now()
	currentID := i.OpenCodeSessionID
	i.mu.Unlock()
	if id := i.openCodePaneTitleSession(currentID); id != "" {
		i.applyOpenCodeSessionCandidate(currentID, id)
	}
}
