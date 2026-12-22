package player

import (
	"testing"
	"time"

	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/profile_load"
	"raidhub/lib/web/bungie"
)

func TestMergeRunsKeepsEachRunOnceNewestFirst(t *testing.T) {
	day := func(d int) time.Time { return time.Date(2026, time.January, d, 0, 0, 0, 0, time.UTC) }
	got := mergeRuns([]profile_load.Run{
		{InstanceId: 1, DateStarted: day(1), TimePlayedSeconds: 10},
		{InstanceId: 2, DateStarted: day(2), Completed: true},
		{InstanceId: 1, DateStarted: day(1), Completed: true, TimePlayedSeconds: 5}, // second character
	})
	if len(got) != 2 || got[0].InstanceId != 2 || got[1].InstanceId != 1 {
		t.Fatalf("got %+v, want runs 2 and 1", got)
	}
	if !got[1].Completed || got[1].TimePlayedSeconds != 15 {
		t.Fatalf("characters not merged: %+v", got[1])
	}
}

func TestHistoryRunFinishedNeedsCompletionReasonZero(t *testing.T) {
	row := func(completed, reason float32) bungie.DestinyHistoricalStatsPeriodGroup {
		value := func(v float32) bungie.DestinyHistoricalStatsValue {
			return bungie.DestinyHistoricalStatsValue{Basic: bungie.DestinyHistoricalStatsValuePair{Value: v}}
		}
		return bungie.DestinyHistoricalStatsPeriodGroup{
			Period: "2026-01-01T00:00:00Z",
			Values: map[string]bungie.DestinyHistoricalStatsValue{"completed": value(completed), "completionReason": value(reason)},
		}
	}
	for _, c := range []struct {
		completed, reason float32
		want              bool
	}{{1, 0, true}, {1, 255, false}, {0, 0, false}} {
		run, err := historyRun(row(c.completed, c.reason))
		if err != nil || run.Completed != c.want {
			t.Fatalf("completed=%v reason=%v: got %v (%v), want %v", c.completed, c.reason, run.Completed, err, c.want)
		}
	}
}

func TestRunPriorityFallsWithAge(t *testing.T) {
	now := time.Date(2026, time.December, 22, 0, 0, 0, 0, time.UTC)
	if p := runPriority(now.AddDate(0, 0, -3), now); p != routing.PGCRCrawlRankedMaxPriority {
		t.Fatalf("a run from this week got priority %d", p)
	}
	last := uint8(routing.PGCRCrawlRankedMaxPriority)
	for months := 0; months < 60; months++ {
		p := runPriority(now.AddDate(0, -months, 0), now)
		if p > last || p < 1 {
			t.Fatalf("priority %d after %d months, previous %d", p, months, last)
		}
		last = p
	}
}
