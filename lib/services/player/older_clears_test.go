package player

import (
	"testing"

	"raidhub/lib/web/bungie"
)

func TestOlderThanKeepsOnlyRowsBeforeTheCutoff(t *testing.T) {
	row := func(period string, mode int) bungie.DestinyHistoricalStatsPeriodGroup {
		return bungie.DestinyHistoricalStatsPeriodGroup{Period: period, ActivityDetails: bungie.DestinyHistoricalStatsActivity{Mode: mode}}
	}
	onlyMode2 := func(r bungie.DestinyHistoricalStatsPeriodGroup) bool { return r.ActivityDetails.Mode == 2 }

	for _, c := range []struct {
		row  bungie.DestinyHistoricalStatsPeriodGroup
		keep bungie.HistoryFilter
		want bool
	}{
		{row("2022-05-24T16:59:59Z", 82), nil, true},
		{row("2022-05-24T17:00:00Z", 82), nil, false}, // stored as a normal run
		{row("2021-01-01T00:00:00Z", 82), onlyMode2, false},
		{row("2021-01-01T00:00:00Z", 2), onlyMode2, true},
		{row("not a date", 82), nil, false},
	} {
		if got := olderThan(BackfillHistorySince, c.keep)(c.row); got != c.want {
			t.Errorf("%v: kept = %v, want %v", c.row.Period, got, c.want)
		}
	}
}
