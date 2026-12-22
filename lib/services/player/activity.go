package player

import (
	"context"
	"sync"
	"time"

	"raidhub/lib/messaging/publishing"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/dungeon_catalog"
	"raidhub/lib/utils/logging"
	"raidhub/lib/web/bungie"
)

// BackfillHistorySince is the oldest run start the background history crawl queues for PGCR fetching: the
// Season of the Haunted launch reset, from which activityWasStartedFromBeginning makes full clears verifiable
// (CLAUDE.md, D1). Older history rows are skipped and paging stops at them.
var BackfillHistorySince = time.Date(2022, time.May, 24, 17, 0, 0, 0, time.UTC)

// PriorityHistoryRuns caps how many runs a profile visit queues on pgcr_crawl_priority. History pages arrive
// newest first, so these are about the player's most recent runs; the rest of the history goes to the bulk
// pgcr_crawl queue, so a visit to a player with tens of thousands of runs cannot flood the realtime lane (which
// Atlas shares).
const PriorityHistoryRuns = 500

type historyPass struct {
	mode int
	keep bungie.HistoryFilter
}

// historyPasses returns the history crawls for a player: all Dungeon-mode history, then for each legacy rule only
// the rows of that hash reported under the legacy mode before its cutoff.
func historyPasses(rules []dungeon_catalog.LegacyRule) []historyPass {
	passes := []historyPass{{mode: bungie.ModeDungeon}}
	for _, rule := range rules {
		passes = append(passes, historyPass{mode: rule.Mode, keep: legacyHistoryFilter(rule)})
	}
	return passes
}

func legacyHistoryFilter(rule dungeon_catalog.LegacyRule) bungie.HistoryFilter {
	return func(a bungie.DestinyHistoricalStatsPeriodGroup) bool {
		if a.ActivityDetails.ReferenceId != rule.Hash || a.ActivityDetails.Mode != rule.Mode {
			return false
		}
		started, err := time.Parse(time.RFC3339, a.Period)
		return err == nil && started.Before(rule.Before)
	}
}

// UpdateActivityHistory crawls a player's activity history for the background backfill and queues the runs it
// finds on pgcr_crawl.
func UpdateActivityHistory(ctx context.Context, membershipId int64) error {
	return updateActivityHistory(ctx, membershipId, routing.PGCRCrawl, 0)
}

// UpdateActivityHistoryPriority crawls the history of a player whose profile was just opened and queues the runs
// on pgcr_crawl_priority. A player not stored yet (or without a membership type) is crawled first, so a first
// visit still gets their history. ctx should carry zeus.WithPriority so every Bungie request uses the realtime lane.
func UpdateActivityHistoryPriority(ctx context.Context, membershipId int64) error {
	p, err := GetPlayer(membershipId)
	if err != nil {
		return err
	}
	if p == nil || p.MembershipType == nil {
		if _, err := Crawl(ctx, membershipId, OnDemandMaxAge); err != nil {
			return err
		}
	}
	return updateActivityHistory(ctx, membershipId, routing.PGCRCrawlPriority, PriorityHistoryRuns)
}

// pgcrQueueFor returns the queue for the n-th (0-based) unique run of a history crawl: pgcrQueue for the first
// limit runs (every run when limit is 0), pgcr_crawl after that.
func pgcrQueueFor(n int, pgcrQueue string, limit int) string {
	if limit > 0 && n >= limit {
		return routing.PGCRCrawl
	}
	return pgcrQueue
}

func updateActivityHistory(ctx context.Context, membershipId int64, pgcrQueue string, priorityLimit int) error {
	// Parse membership ID
	logger.Debug("ACTIVITY_HISTORY_UPDATE_STARTED", map[string]any{
		logging.MEMBERSHIP_ID: membershipId,
	})

	// Get player to check current privacy status
	p, err := GetPlayer(membershipId)
	if err != nil {
		logger.Error("PLAYER_GET_ERROR", err, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return err
	}
	if p == nil {
		logger.Warn("PLAYER_NOT_FOUND", nil, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return nil
	}
	if p.MembershipType == nil {
		logger.Warn("PLAYER_MEMBERSHIP_TYPE_UNKNOWN", nil, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return nil
	}
	membershipType := *p.MembershipType

	// Get all characters for this player
	characters, err := GetPlayerCharacters(ctx, membershipId)
	if err != nil {
		logger.Warn("CHARACTERS_GET_ERROR", err, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return err
	}

	// One pass over Dungeon (mode 82) history, plus one filtered pass per legacy-mode rule
	// (e.g. The Shattered Throne under Story mode before Lightfall).
	catalog, err := dungeon_catalog.Get(ctx)
	if err != nil {
		logger.Warn("DUNGEON_CATALOG_UNAVAILABLE", err, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return err
	}
	passes := historyPasses(catalog.LegacyRules())

	// Fetch activity history for each character concurrently
	var wg sync.WaitGroup
	instanceIds := make(chan int64, 100)
	hasPrivacyError := false
	var privacyErrorMu sync.Mutex

	wg.Add(len(characters))
	for _, char := range characters {
		go func(characterId int64) {
			defer wg.Done()
			for _, pass := range passes {
				result := bungie.Client.GetActivityHistoryInChannel(ctx, membershipType, membershipId, characterId, 5, pass.mode, pass.keep, BackfillHistorySince, instanceIds)

				if result.Error != nil {
					logger.Warn("ACTIVITY_HISTORY_FETCH_ERROR", result.Error, map[string]any{
						logging.MEMBERSHIP_ID: membershipId,
						logging.CHARACTER_ID:  characterId,
						"mode":                pass.mode,
					})
				}

				// Check for privacy restriction
				if result.PrivacyErrorCode == bungie.DestinyPrivacyRestriction {
					privacyErrorMu.Lock()
					hasPrivacyError = true
					privacyErrorMu.Unlock()
					return
				}
			}
		}(char.CharacterID)
	}

	// Close instanceIds channel when all fetches are done
	go func() {
		wg.Wait()
		close(instanceIds)
	}()

	// Queue every run for the PGCR crawl, which skips runs already stored and fetches and stores the rest, so a
	// player's whole dungeon history (and every fireteam member's clear in it) reaches the database.
	published := 0
	activityCount, failed := queueHistoryInstances(instanceIds, func(id int64) error {
		queue := pgcrQueueFor(published, pgcrQueue, priorityLimit)
		published++
		return publishing.PublishInt64Message(ctx, queue, id)
	})
	if failed > 0 {
		logger.Warn("HISTORY_INSTANCES_PUBLISH_FAILED", nil, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
			logging.COUNT:         failed,
		})
	}
	logger.Info("ACTIVITIES_FETCHED", map[string]any{
		logging.MEMBERSHIP_ID: membershipId,
		logging.COUNT:         activityCount,
	})

	// Update privacy status if it changed
	checkAndUpdatePrivacy(membershipId, hasPrivacyError)

	// Update the last crawled timestamp
	err = UpdateHistoryLastCrawled(membershipId)
	if err != nil {
		logger.Warn("HISTORY_LAST_CRAWLED_UPDATE_ERROR", err, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return err
	}

	logger.Info("ACTIVITY_HISTORY_UPDATE_COMPLETE", map[string]any{
		logging.MEMBERSHIP_ID: membershipId,
		logging.ACTIVITIES:    activityCount,
		logging.STATUS:        "success",
	})

	return nil
}

// queueHistoryInstances drains ids, publishing each distinct instance id once. It returns the number of ids read
// and the number whose publish failed. The channel is always drained so the history fetchers never block.
func queueHistoryInstances(ids <-chan int64, publish func(int64) error) (count int, failed int) {
	seen := make(map[int64]struct{})
	for id := range ids {
		count++
		if _, dup := seen[id]; dup {
			continue
		}
		seen[id] = struct{}{}
		if err := publish(id); err != nil {
			failed++
		}
	}
	return count, failed
}
