package session

import "testing"

func TestOpenCodePaneTitleSessionTitle(t *testing.T) {
	cases := map[string]string{
		"OC | Move pane left":    "Move pane left",
		"  OC | factory review ": "factory review",
		"✳ Claude Code":          "",
		"OC|no space":            "",
	}
	for in, want := range cases {
		if got := openCodePaneTitleSessionTitle(in); got != want {
			t.Errorf("openCodePaneTitleSessionTitle(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestOpenCodeTitleMatches(t *testing.T) {
	cases := []struct {
		shown, stored string
		want          bool
	}{
		{"Move pane left", "Move pane left", true},
		{"Modernizing the xcore…", "Modernizing the xcore timing analyzer", true},
		{"Modernizing the xcore...", "Modernizing the xcore timing analyzer", true},
		{"factory review", "Move pane left", false},
		{"…", "anything", false},
	}
	for _, c := range cases {
		if got := openCodeTitleMatches(c.shown, c.stored); got != c.want {
			t.Errorf("openCodeTitleMatches(%q, %q) = %v, want %v", c.shown, c.stored, got, c.want)
		}
	}
}
