package player

import (
	"testing"
	"time"

	"raidhub/lib/services/dungeon_catalog"
	"raidhub/lib/web/bungie"
)

func TestHistoryPasses(t *testing.T) {
	cutoff := time.Date(2023, time.February, 21, 0, 0, 0, 0, time.UTC)
	passes := historyPasses([]dungeon_catalog.LegacyRule{{Hash: 2032534090, Mode: bungie.ModeStory, Before: cutoff}})
	if len(passes) != 2 || passes[0].mode != bungie.ModeDungeon || passes[0].keep != nil || passes[1].mode != bungie.ModeStory {
		t.Fatalf("unexpected passes: %+v", passes)
	}

	keep := passes[1].keep
	row := func(ref uint32, mode int, period string) bungie.DestinyHistoricalStatsPeriodGroup {
		return bungie.DestinyHistoricalStatsPeriodGroup{Period: period, ActivityDetails: bungie.DestinyHistoricalStatsActivity{ReferenceId: ref, Mode: mode}}
	}
	tests := []struct {
		name string
		row  bungie.DestinyHistoricalStatsPeriodGroup
		want bool
	}{
		{"throne story before cutoff", row(2032534090, bungie.ModeStory, "2018-09-25T19:38:17Z"), true},
		{"throne story last day", row(2032534090, bungie.ModeStory, "2023-02-20T22:39:58Z"), true},
		{"throne story after cutoff", row(2032534090, bungie.ModeStory, "2023-02-21T00:00:00Z"), false},
		{"other story mission", row(1234, bungie.ModeStory, "2019-01-01T00:00:00Z"), false},
		{"bad period", row(2032534090, bungie.ModeStory, "not a date"), false},
	}
	for _, tt := range tests {
		if got := keep(tt.row); got != tt.want {
			t.Errorf("%s: keep = %v, want %v", tt.name, got, tt.want)
		}
	}

	if got := historyPasses(nil); len(got) != 1 || got[0].mode != bungie.ModeDungeon {
		t.Fatalf("no rules: %+v", got)
	}
}
