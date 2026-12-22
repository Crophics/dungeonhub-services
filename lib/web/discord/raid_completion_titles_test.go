package discord

import "testing"

func TestRaidCompletionMainTitle(t *testing.T) {
	if got := RaidCompletionMainTitle("  Vesper's Host ", true); got != "Vesper's Host" {
		t.Errorf("named: %q", got)
	}
	if got := RaidCompletionMainTitle("", true); got != "Dungeon completed" {
		t.Errorf("completed fallback: %q", got)
	}
	if got := RaidCompletionMainTitle("", false); got != "Dungeon" {
		t.Errorf("incomplete fallback: %q", got)
	}
}
