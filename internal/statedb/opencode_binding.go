package statedb

import "time"

// WriteOpenCodeSessionBinding is the OpenCode counterpart of
// WriteClaudeSessionBinding: it rewrites $.opencode_session_id and
// $.opencode_detected_at inside tool_data without touching other keys, so a
// rebind (the pane moved to another conversation) survives peer agent-deck
// processes reloading the row. Empty sessionID clears it.
func (s *StateDB) WriteOpenCodeSessionBinding(id, sessionID string, detectedAt time.Time) error {
	return s.writeHarnessSessionBinding(id, sessionID, "opencode", detectedAt)
}
