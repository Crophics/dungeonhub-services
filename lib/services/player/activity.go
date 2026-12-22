package player

import (
	"context"
	"sync"
	"time"

	"raidhub/lib/services/dungeon_catalog"
	"raidhub/lib/utils/logging"
	"raidhub/lib/web/bungie"
)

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

// UpdateActivityHistory updates the activity history for a player
func UpdateActivityHistory(ctx context.Context, membershipId int64) error {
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
				result := bungie.Client.GetActivityHistoryInChannel(ctx, membershipType, membershipId, characterId, 5, pass.mode, pass.keep, instanceIds)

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

	// Collect instance IDs
	activityCount := 0
	for range instanceIds {
		activityCount++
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
