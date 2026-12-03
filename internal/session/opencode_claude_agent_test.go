package session

import (
	"os"
	"path/filepath"
	"testing"
)

// The newest "model" in a Claude transcript wins; synthetic entries are not
// a claude- model and are skipped.
func TestLastTranscriptModel(t *testing.T) {
	path := filepath.Join(t.TempDir(), "s.jsonl")
	body := `{"message":{"model":"claude-fable-5-2"}}
{"message":{"model":"claude-opus-5-5"}}
{"message":{"model":"<synthetic>"}}
`
	if err := os.WriteFile(path, []byte(body), 0o600); err != nil {
		t.Fatal(err)
	}
	if got := lastTranscriptModel(path, int64(len(body))); got != "claude-opus-5-5" {
		t.Fatalf("lastTranscriptModel = %q, want claude-opus-5-5", got)
	}
}
