package bungie

import (
	"testing"
	"time"
)

func row(id int64, period string) DestinyHistoricalStatsPeriodGroup {
	return DestinyHistoricalStatsPeriodGroup{Period: period, ActivityDetails: DestinyHistoricalStatsActivity{InstanceId: id}}
}

func TestSelectHistoryRowsCutoff(t *testing.T) {
	since := time.Date(2022, time.May, 24, 17, 0, 0, 0, time.UTC)
	page := []DestinyHistoricalStatsPeriodGroup{
		row(3, "2023-01-01T00:00:00Z"),
		row(2, "2022-05-24T17:00:00Z"), // exactly at the cutoff: kept
		row(1, "2022-05-24T16:59:59Z"), // before: skipped, and paging should stop
	}

	rows, reached := selectHistoryRows(page, nil, since)
	if len(rows) != 2 || rows[0].ActivityDetails.InstanceId != 3 || rows[1].ActivityDetails.InstanceId != 2 || !reached {
		t.Fatalf("rows=%v reached=%v, want [3 2] true", rows, reached)
	}

	rows, reached = selectHistoryRows(page[:2], nil, since)
	if len(rows) != 2 || reached {
		t.Fatalf("page without old rows: rows=%v reached=%v, want 2 ids and false", rows, reached)
	}
}

func TestSelectHistoryRowsNoCutoffKeepsEverything(t *testing.T) {
	page := []DestinyHistoricalStatsPeriodGroup{row(2, "2019-01-01T00:00:00Z"), row(1, "2018-09-25T21:00:00Z")}
	rows, reached := selectHistoryRows(page, nil, time.Time{})
	if len(rows) != 2 || reached {
		t.Fatalf("rows=%v reached=%v, want both rows and false", rows, reached)
	}
}

func TestSelectHistoryRowsAppliesKeepAfterCutoff(t *testing.T) {
	since := time.Date(2022, time.May, 24, 17, 0, 0, 0, time.UTC)
	page := []DestinyHistoricalStatsPeriodGroup{row(5, "2023-01-01T00:00:00Z"), row(4, "2023-01-02T00:00:00Z")}
	rows, _ := selectHistoryRows(page, func(a DestinyHistoricalStatsPeriodGroup) bool { return a.ActivityDetails.InstanceId == 4 }, since)
	if len(rows) != 1 || rows[0].ActivityDetails.InstanceId != 4 {
		t.Fatalf("rows=%v, want [4]", rows)
	}
}
