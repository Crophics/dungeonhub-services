package bungie

import (
	"context"
	"errors"
	"fmt"
	"raidhub/lib/utils/logging"
	"sync"
	"time"
)

const historyPageSize = 250

var logger = logging.NewLogger("BUNGIE_CLIENT")

// ErrHistoryPrivate means the player hides their activity history.
var ErrHistoryPrivate = errors.New("activity history is private")

// HistoryPageError is a history page that could not be read. Transient ones are worth another try.
type HistoryPageError struct {
	Page      int
	Transient bool
	Err       error
}

func (e *HistoryPageError) Error() string { return fmt.Sprintf("history page %d: %v", e.Page, e.Err) }
func (e *HistoryPageError) Unwrap() error { return e.Err }

// HistoryFilter decides whether a history row is kept. nil keeps every row.
type HistoryFilter func(activity DestinyHistoricalStatsPeriodGroup) bool

// selectHistoryRows returns the rows accepted by keep that started at or after since (zero since: no cutoff), and
// whether the page reached rows older than since. History pages are newest first, so once a page reaches the
// cutoff no later page can contain newer rows.
func selectHistoryRows(activities []DestinyHistoricalStatsPeriodGroup, keep HistoryFilter, since time.Time) ([]DestinyHistoricalStatsPeriodGroup, bool) {
	rows := make([]DestinyHistoricalStatsPeriodGroup, 0, len(activities))
	reachedCutoff := false
	for _, activity := range activities {
		if !since.IsZero() {
			started, err := time.Parse(time.RFC3339, activity.Period)
			if err == nil && started.Before(since) {
				reachedCutoff = true
				continue
			}
		}
		if keep == nil || keep(activity) {
			rows = append(rows, activity)
		}
	}
	return rows, reachedCutoff
}

// ReadActivityHistory reads a character's activity history for one activity mode, newest first, and passes the rows
// accepted by keep to emit after each step. A non-zero since skips rows that started before it and stops paging at
// the first page that reaches it. pagesAtOnce pages are requested together after the first one. Any page that
// cannot be read is an error, because a missing page would silently lose up to 250 runs.
func (c *BungieClient) ReadActivityHistory(ctx context.Context, membershipType int, membershipId int64, characterId int64, pagesAtOnce int, mode int, keep HistoryFilter, since time.Time, emit func([]DestinyHistoricalStatsPeriodGroup) error) error {
	type page struct {
		rows []DestinyHistoricalStatsPeriodGroup
		last bool
		err  error
	}
	read := func(n int) page {
		result, err := c.GetActivityHistoryPage(ctx, membershipType, membershipId, characterId, historyPageSize, n, mode)
		if result.BungieErrorCode == DestinyPrivacyRestriction {
			return page{err: ErrHistoryPrivate}
		}
		if err != nil {
			return page{err: &HistoryPageError{Page: n, Transient: IsTransientError(result.BungieErrorCode, result.HttpStatusCode), Err: err}}
		}
		if result.Data == nil || len(result.Data.Activities) == 0 {
			return page{last: true}
		}
		rows, reachedCutoff := selectHistoryRows(result.Data.Activities, keep, since)
		return page{rows: rows, last: reachedCutoff}
	}

	for next, count := 0, 1; ; next, count = next+count, pagesAtOnce {
		pages := make([]page, count)
		var wg sync.WaitGroup
		for i := range pages {
			wg.Add(1)
			go func() {
				defer wg.Done()
				pages[i] = read(next + i)
			}()
		}
		wg.Wait()
		for _, p := range pages {
			if p.err != nil {
				return p.err
			}
			if len(p.rows) > 0 {
				if err := emit(p.rows); err != nil {
					return err
				}
			}
			if p.last {
				return nil
			}
		}
	}
}
