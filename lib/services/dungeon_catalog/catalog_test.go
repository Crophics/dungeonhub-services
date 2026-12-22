package dungeon_catalog

import (
	"testing"
	"time"

	"raidhub/lib/web/bungie"
)

const (
	shatteredThrone uint32 = 2032534090
	prophecy        uint32 = 1077850348
	crotasEndRaid   uint32 = 4179289725 // marked mode 82 in the manifest, not seeded
)

var cutoff = time.Date(2023, time.February, 21, 0, 0, 0, 0, time.UTC)

func testCatalog() *Catalog {
	return NewCatalog(
		[]uint32{shatteredThrone, prophecy},
		[]LegacyRule{
			{Hash: shatteredThrone, Mode: bungie.ModeStory, Before: cutoff},
			{Hash: 999, Mode: bungie.ModeStory, Before: cutoff}, // unlisted hash: ignored
		},
	)
}

func TestClassify(t *testing.T) {
	c := testCatalog()
	before := cutoff.Add(-time.Hour)
	after := cutoff.Add(time.Hour)

	tests := []struct {
		name    string
		mode    int
		hash    uint32
		started time.Time
		want    Decision
	}{
		{"listed dungeon, mode 82", bungie.ModeDungeon, prophecy, after, Accept},
		{"listed dungeon, mode 82, old era", bungie.ModeDungeon, prophecy, before, Accept},
		{"shattered throne story mode before cutoff", bungie.ModeStory, shatteredThrone, before, Accept},
		{"shattered throne story mode at cutoff", bungie.ModeStory, shatteredThrone, cutoff, NotDungeon},
		{"shattered throne story mode after cutoff", bungie.ModeStory, shatteredThrone, after, NotDungeon},
		{"shattered throne mode 82 after cutoff", bungie.ModeDungeon, shatteredThrone, after, Accept},
		{"story mode for a hash without a legacy rule", bungie.ModeStory, prophecy, before, NotDungeon},
		{"other mode for a listed hash", 4, prophecy, after, NotDungeon},
		{"mode 82 but not seeded", bungie.ModeDungeon, crotasEndRaid, after, Unlisted},
		{"story mode for an unlisted hash with an ignored rule", bungie.ModeStory, 999, before, NotDungeon},
		{"unrelated activity", 6, 12345, after, NotDungeon},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			if got := c.Classify(tt.mode, tt.hash, tt.started); got != tt.want {
				t.Errorf("Classify(%d, %d, %s) = %s, want %s", tt.mode, tt.hash, tt.started.Format(time.RFC3339), got, tt.want)
			}
		})
	}
}

func TestLegacyRules(t *testing.T) {
	rules := testCatalog().LegacyRules()
	if len(rules) != 1 || rules[0].Hash != shatteredThrone || rules[0].Mode != bungie.ModeStory || !rules[0].Before.Equal(cutoff) {
		t.Fatalf("LegacyRules() = %+v, want only the Shattered Throne story rule", rules)
	}
	if !testCatalog().IsListed(shatteredThrone) || testCatalog().IsListed(999) {
		t.Fatal("IsListed mismatch")
	}
}
