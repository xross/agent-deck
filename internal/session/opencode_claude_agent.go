package session

import (
	"database/sql"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"
	"time"
)

// OpenCode's "claude-agent" provider runs Claude Code underneath and records
// only the alias the user picked ("opus", "sonnet"), while the TUI shows the
// version it resolved to ("Opus 5.5"). Each of its replies carries the
// Claude Code session behind it (part.native.sessionID), whose transcript
// names the exact model ("claude-opus-5-5"). openCodeClaudeAgentModel
// follows that link.

const openCodeClaudeAgentProvider = "claude-agent"

// openCodeClaudeAgentModel returns the exact Claude model behind an OpenCode
// claude-agent session, "" when it cannot be found.
func openCodeClaudeAgentModel(db *sql.DB, id string) string {
	native := openCodeString(db, `SELECT json_extract(data, '$.native.sessionID') FROM session_part
  WHERE session_id = ? AND json_extract(data, '$.native.sessionID') IS NOT NULL
  ORDER BY rowid DESC LIMIT 1`, id)
	if native == "" || strings.ContainsAny(native, `/\`) {
		return ""
	}
	return claudeTranscriptModel(native)
}

var (
	claudeTranscriptModelRE = regexp.MustCompile(`"model":"(claude-[A-Za-z0-9.\-\[\]]+)"`)

	claudeTranscriptModelMu    sync.Mutex
	claudeTranscriptModelCache = map[string]claudeTranscriptModelEntry{}
)

type claudeTranscriptModelEntry struct {
	path    string
	modTime time.Time
	size    int64
	model   string
}

// claudeTranscriptModel returns the newest model named in Claude Code's
// transcript for sessionID, reading only the file's tail and only when it
// changed since the last read.
func claudeTranscriptModel(sessionID string) string {
	claudeTranscriptModelMu.Lock()
	entry, ok := claudeTranscriptModelCache[sessionID]
	claudeTranscriptModelMu.Unlock()

	path := entry.path
	if !ok || path == "" {
		matches, _ := filepath.Glob(filepath.Join(GetClaudeConfigDir(), "projects", "*", sessionID+".jsonl"))
		if len(matches) == 0 {
			return ""
		}
		path = matches[0]
	}
	info, err := os.Stat(path)
	if err != nil {
		return ""
	}
	if ok && entry.path == path && entry.modTime.Equal(info.ModTime()) && entry.size == info.Size() {
		return entry.model
	}
	model := lastTranscriptModel(path, info.Size())
	claudeTranscriptModelMu.Lock()
	claudeTranscriptModelCache[sessionID] = claudeTranscriptModelEntry{path: path, modTime: info.ModTime(), size: info.Size(), model: model}
	claudeTranscriptModelMu.Unlock()
	return model
}

// lastTranscriptModel scans the last 1MB of a transcript for its newest
// "model":"claude-…" value.
func lastTranscriptModel(path string, size int64) string {
	const tail = 1 << 20
	f, err := os.Open(path)
	if err != nil {
		return ""
	}
	defer f.Close()
	offset := max(size-tail, 0)
	buf := make([]byte, size-offset)
	n, _ := f.ReadAt(buf, offset)
	matches := claudeTranscriptModelRE.FindAllSubmatch(buf[:n], -1)
	if len(matches) == 0 {
		return ""
	}
	return string(matches[len(matches)-1][1])
}
