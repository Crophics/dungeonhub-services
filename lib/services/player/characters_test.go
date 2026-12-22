package player

import (
	"slices"
	"testing"

	"raidhub/lib/web/bungie"
)

func TestAllCharactersIncludesDeletedOnesOnce(t *testing.T) {
	ever := []bungie.DestinyHistoricalStatsPerCharacter{{CharacterId: 2}, {CharacterId: 9}, {CharacterId: 0}, {CharacterId: 9}}
	var ids []int64
	for _, c := range allCharacters(7, []string{"1", "2", "bad"}, ever) {
		if c.MembershipId != 7 {
			t.Errorf("membership id = %d", c.MembershipId)
		}
		ids = append(ids, c.CharacterID)
	}
	if want := []int64{1, 2, 9}; !slices.Equal(ids, want) {
		t.Errorf("characters = %v, want %v", ids, want)
	}
}
