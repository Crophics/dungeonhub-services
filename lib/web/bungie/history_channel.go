package bungie

import (
	"context"
	"fmt"
	"raidhub/lib/utils/logging"
	"sync"
	"time"
)

// Bungie API logging constants
const (
	API_ERROR = "API_ERROR"
)

var logger = logging.NewLogger("BUNGIE_CLIENT")

// ActivityHistoryResult contains the result of fetching activity history
type ActivityHistoryResult struct {
	Error            error
	PrivacyErrorCode int // Non-zero if privacy restriction detected
}

// HistoryFilter decides whether a history row is sent to the output channel. nil keeps every row.
type HistoryFilter func(activity DestinyHistoricalStatsPeriodGroup) bool

// selectHistoryRows returns the instance IDs of rows accepted by keep that started at or after since (zero since:
// no cutoff), and whether the page reached rows older than since. History pages are newest first, so once a page
// reaches the cutoff no later page can contain newer rows.
func selectHistoryRows(activities []DestinyHistoricalStatsPeriodGroup, keep HistoryFilter, since time.Time) ([]int64, bool) {
	ids := make([]int64, 0, len(activities))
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
			ids = append(ids, activity.ActivityDetails.InstanceId)
		}
	}
	return ids, reachedCutoff
}

// GetActivityHistoryInChannel fetches a character's activity history for one activity mode and sends the instance IDs
// of rows accepted by keep to the output channel. A non-zero since skips rows that started before it and stops
// paging at the first page that reaches it.
// Returns an ActivityHistoryResult indicating if a privacy error occurred.
func (c *BungieClient) GetActivityHistoryInChannel(ctx context.Context, membershipType int, membershipId int64, characterId int64, concurrentPages int, mode int, keep HistoryFilter, since time.Time, out chan int64) ActivityHistoryResult {
	// send forwards a page's accepted rows and reports whether the page reached the cutoff
	send := func(activities []DestinyHistoricalStatsPeriodGroup) bool {
		ids, reachedCutoff := selectHistoryRows(activities, keep, since)
		for _, id := range ids {
			out <- id
		}
		return reachedCutoff
	}

	// Fetch first page to check for privacy errors
	result, err := c.GetActivityHistoryPage(ctx, membershipType, membershipId, characterId, 250, 0, mode)
	if result.BungieErrorCode == DestinyPrivacyRestriction {
		return ActivityHistoryResult{PrivacyErrorCode: result.BungieErrorCode}
	} else if err != nil {
		return ActivityHistoryResult{Error: err}
	} else if result.Data == nil {
		return ActivityHistoryResult{Error: fmt.Errorf("failed to fetch first page of activity history: %s [%d]", result.BungieErrorStatus, result.BungieErrorCode)}
	}

	// Send first page activities; stop here if the cutoff is already reached
	if send(result.Data.Activities) {
		return ActivityHistoryResult{}
	}

	// Fetch remaining pages concurrently
	pageChan := make(chan int, concurrentPages)
	done := make(chan bool, 1)
	var wg sync.WaitGroup

	// Start worker goroutines
	for i := 0; i < concurrentPages; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for {
				select {
				case page := <-pageChan:
					result, err := c.GetActivityHistoryPage(ctx, membershipType, membershipId, characterId, 250, page, mode)
					if err != nil {
						logger.Warn(API_ERROR, err, map[string]any{
							logging.OPERATION: "fetch_activity_history",
						})
						continue
					}

					// Stop if no success, no data, or no activities
					if result.Data == nil || len(result.Data.Activities) == 0 {
						select {
						case done <- true:
						default:
						}
						return
					}

					// Send activities to output channel; stop paging once the cutoff is reached
					if send(result.Data.Activities) {
						select {
						case done <- true:
						default:
						}
						return
					}
				case <-done:
					return
				}
			}
		}()
	}

	// Send page numbers to workers, starting from page 1
	go func() {
		page := 1
		for {
			select {
			case pageChan <- page:
				page++
			case <-done:
				close(pageChan)
				return
			}
		}
	}()

	wg.Wait()
	close(done)
	return ActivityHistoryResult{}
}
