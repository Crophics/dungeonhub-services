package pgcr_processing

import (
	"testing"

	"raidhub/lib/web/bungie"
)

func boolPtr(b bool) *bool { return &b }

func TestIsFreshD1(t *testing.T) {
	phase0 := 0
	tests := []struct {
		name    string
		period  string
		started *bool
		want    *bool
	}{
		// Haunted and later: activityWasStartedFromBeginning as reported.
		{"haunted fresh", "2022-05-24T17:00:00Z", boolPtr(true), boolPtr(true)},
		{"current checkpoint", "2026-10-28T12:00:00Z", boolPtr(false), boolPtr(false)},
		{"current missing flag", "2026-10-28T12:00:00Z", nil, nil},
		// Before Haunted: unknown, even when Bungie reports true or startingPhaseIndex 0 (D1).
		{"witch queen reported fresh", "2022-03-01T18:00:00Z", boolPtr(true), nil},
		{"witch queen deathless checkpoint (old heuristic)", "2022-03-01T18:00:00Z", boolPtr(false), nil},
		{"beyond light", "2021-01-01T18:00:00Z", boolPtr(false), nil},
		{"pre beyond light phase 0", "2019-10-30T00:28:45Z", nil, nil},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			got, err := isFresh(&bungie.DestinyPostGameCarnageReport{
				Period:                          tt.period,
				ActivityWasStartedFromBeginning: tt.started,
				StartingPhaseIndex:              &phase0,
			})
			if err != nil {
				t.Fatal(err)
			}
			if (got == nil) != (tt.want == nil) || (got != nil && *got != *tt.want) {
				t.Errorf("isFresh = %v, want %v", fmtBool(got), fmtBool(tt.want))
			}
		})
	}
}

func fmtBool(b *bool) string {
	if b == nil {
		return "nil"
	}
	if *b {
		return "true"
	}
	return "false"
}

func TestResolveInstanceActivityHash(t *testing.T) {
	same := bungie.DestinyHistoricalStatsActivity{ReferenceId: 2032534090, DirectorActivityHash: 2032534090}
	if got := ResolveInstanceActivityHash(same); got != 2032534090 {
		t.Errorf("identical fields: got %d", got)
	}
	noRef := bungie.DestinyHistoricalStatsActivity{DirectorActivityHash: 313828469}
	if got := ResolveInstanceActivityHash(noRef); got != 313828469 {
		t.Errorf("missing referenceId: got %d", got)
	}
}
