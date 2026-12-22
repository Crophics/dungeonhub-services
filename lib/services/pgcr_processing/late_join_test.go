package pgcr_processing

import (
	"testing"

	"raidhub/lib/web/bungie"
)

func stat(v float32) bungie.DestinyHistoricalStatsValue {
	return bungie.DestinyHistoricalStatsValue{Basic: bungie.DestinyHistoricalStatsValuePair{Value: v}}
}

func entry(membershipID, characterID int64, startSeconds, timePlayed, kills float32) bungie.DestinyPostGameCarnageReportEntry {
	return bungie.DestinyPostGameCarnageReportEntry{
		Player:      bungie.DestinyPostGameCarnageReportPlayer{DestinyUserInfo: bungie.DestinyUserInfo{MembershipId: membershipID, MembershipType: 3}},
		CharacterId: characterID,
		Values: map[string]bungie.DestinyHistoricalStatsValue{
			"playerCount": stat(2), "activityDurationSeconds": stat(1500), "completed": stat(1), "completionReason": stat(0),
			"startSeconds": stat(startSeconds), "timePlayedSeconds": stat(timePlayed), "kills": stat(kills), "deaths": stat(0),
		},
		Extended: &bungie.DestinyPostGameCarnageReportExtendedData{},
	}
}

// RaidHub behaviour: a player who joins a fresh solo run at the final boss turns it into a fresh 2-player
// instance. Fresh is instance-level (activityWasStartedFromBeginning), so both players are credited with a full
// clear, and it is flawless if nobody died. Lowman tags come from the distinct player count: Duo, not Solo.
func TestLateJoinerMakesFreshDuo(t *testing.T) {
	report := &bungie.DestinyPostGameCarnageReport{
		ActivityDetails:                 bungie.DestinyHistoricalStatsActivity{InstanceId: 1, Mode: bungie.ModeDungeon, ReferenceId: 2823159265, DirectorActivityHash: 2823159265, MembershipType: 3},
		Period:                          "2026-10-01T18:00:00Z",
		ActivityWasStartedFromBeginning: boolPtr(true),
		Entries: []bungie.DestinyPostGameCarnageReportEntry{
			entry(1, 11, 0, 1500, 300),  // soloed the whole run
			entry(2, 22, 1320, 180, 20), // joined for the last three minutes
		},
	}

	inst, _, err := parsePGCRToInstance(report)
	if err != nil {
		t.Fatal(err)
	}
	if inst.PlayerCount != 2 {
		t.Errorf("PlayerCount = %d, want 2", inst.PlayerCount)
	}
	if inst.Fresh == nil || !*inst.Fresh || inst.Flawless == nil || !*inst.Flawless || !inst.Completed {
		t.Errorf("want completed fresh flawless instance, got completed=%v fresh=%s flawless=%s", inst.Completed, fmtBool(inst.Fresh), fmtBool(inst.Flawless))
	}
	for _, p := range inst.Players {
		if !p.Finished {
			t.Errorf("player %d should be credited with the clear", p.Player.MembershipId)
		}
		if p.Player.MembershipId == 2 && p.TimePlayedSeconds != 180 {
			t.Errorf("late joiner time played = %d, want 180", p.TimePlayedSeconds)
		}
	}
}
