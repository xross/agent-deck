package tmux

import "testing"

// openCodePermissionFrame is the bottom of an OpenCode 2.x pane with the
// permission dialog open in place of the composer: the pending tool row's
// spinner keeps drawing above it.
const openCodePermissionFrame = `     I'll run the build to check the change.
     ⠏ 1 edit, 3 thoughts, 2 reads
  ┃
  ┃  △ Permission required
  ┃    $ make build
  ┃
  ┃  Allow once   Always allow   Reject
  ┃
  ╹▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
   ⇆ select  enter confirm  esc reject`

// openCodeWorkingFrame is the same pane while OpenCode works.
const openCodeWorkingFrame = `     I'll run the build to check the change.
     ⠏ 1 edit, 3 thoughts, 2 reads
  ┃
  ┃  Build · GPT-6.2 Sol OpenAI · xhigh
  ╹▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀▀
   ⬝⬝⬝⬝⬝⬝⬝⬝ esc interrupt          348.5K (55%)  ctrl+p commands`

func TestClassifySubstate_OpenCodeMenus(t *testing.T) {
	tests := []struct {
		name    string
		content string
		want    Substate
	}{
		{"permission dialog", openCodePermissionFrame, SubstateInteractiveMenu},
		{"reject with reason step", "  ┃  △ Reject permission\n  ┃  Tell OpenCode what to do differently\n   enter confirm  esc cancel", SubstateInteractiveMenu},
		{"question tool", "  ┃  Which file?\n  ┃  1. a.go\n  ┃  2. Type your own answer\n   enter submit   esc dismiss", SubstateInteractiveMenu},
		{"working", openCodeWorkingFrame, SubstateNone},
		{"permission talked about in the transcript", "     The Permission required dialog appears when a tool asks.\n" + openCodeWorkingFrame, SubstateNone},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := NewPromptDetector("opencode").ClassifySubstate(tt.content); got != tt.want {
				t.Errorf("ClassifySubstate = %q, want %q", got, tt.want)
			}
		})
	}
}

func TestOpenCodePermissionDialogReadsAsPrompt(t *testing.T) {
	d := NewPromptDetector("opencode")
	if !d.HasPrompt(openCodePermissionFrame) {
		t.Error("permission dialog should read as waiting on the user")
	}
	if d.HasPrompt(openCodeWorkingFrame) {
		t.Error("working frame should not read as a prompt")
	}
}
