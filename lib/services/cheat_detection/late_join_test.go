package cheat_detection

import (
	"math"
	"testing"
	"time"
)

// A second player joins a fresh solo Duality run at the final boss. RaidHub treats this as a 2-player instance
// and attributes instance-level probabilities with participationCurve; these values pin RaidHub's constants.
func TestLateJoinParticipationMatchesRaidHub(t *testing.T) {
	const totalKills, totalTime = 320, 1680
	solo := participationCurve(2, 300, totalKills, 1500, totalTime)
	joiner := participationCurve(2, 20, totalKills, 180, totalTime)

	if math.Abs(solo-0.974) > 0.002 {
		t.Errorf("solo player's participation = %.4f, want ~0.974 (RaidHub constants)", solo)
	}
	if math.Abs(joiner-0.0281) > 0.001 {
		t.Errorf("late joiner's participation = %.4f, want ~0.0281 (RaidHub constants)", joiner)
	}
	if got := participationCurve(1, 300, totalKills, 1500, totalTime); got != 0 {
		t.Errorf("solo instances attribute nothing, got %.4f", got)
	}
}

func TestLateJoinFreshDuoIsNotALowmanFlag(t *testing.T) {
	fresh, flawless := true, true
	start := time.Date(2026, time.October, 1, 18, 0, 0, 0, time.UTC)
	weapon := func(kills int, name string) Weapon {
		return Weapon{Kills: kills, Name: name, AmmoType: "Primary"}
	}
	instance := &Instance{
		InstanceId: 1, Activity: 5, Version: Standard, Completed: true, Fresh: &fresh, Flawless: &flawless,
		PlayerCount: 2, DurationSeconds: 1500, DateStarted: start, DateCompleted: start.Add(1500 * time.Second),
		Players: []Player{
			{MembershipId: 1, Finished: true, TimePlayedSeconds: 1500, Characters: []Character{{
				Completed: true, Kills: 300, TimePlayedSeconds: 1500,
				Weapons: []Weapon{weapon(120, "a"), weapon(90, "b"), weapon(60, "c"), weapon(30, "d")},
			}}},
			{MembershipId: 2, Finished: true, TimePlayedSeconds: 180, Characters: []Character{{
				Completed: true, Kills: 20, StartSeconds: 1320, TimePlayedSeconds: 180,
				Weapons: []Weapon{weapon(12, "a"), weapon(8, "b")},
			}}},
		},
	}

	result, players := dungeonHeuristics[5].apply(instance)
	lowmanBits := TooFewPlayersFresh | TooFewPlayersCheckpoint | UnlikelyLowman | FastLowmanCheckpoint | Solo
	if result.Reason&lowmanBits != 0 {
		t.Errorf("late-join duo flagged as lowman: reason=%b explanation=%q", result.Reason, result.Explanation)
	}
	if result.Reason&TimeDilation != 0 {
		t.Errorf("late joiner must not trigger time dilation (players' time exceeds the duration): %q", result.Explanation)
	}
	if len(players) != 2 {
		t.Fatalf("want results for both players, got %d", len(players))
	}
}
