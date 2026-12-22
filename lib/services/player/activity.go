package player

import (
	"context"
	"errors"
	"slices"
	"sync"
	"sync/atomic"
	"time"

	"raidhub/lib/messaging/publishing"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/dungeon_catalog"
	"raidhub/lib/services/pgcr_processing"
	"raidhub/lib/services/profile_load"
	"raidhub/lib/utils/logging"
	"raidhub/lib/web/bungie"
)

// BackfillHistorySince is the oldest run start the background history crawl queues for PGCR fetching: the
// Season of the Haunted launch reset, from which activityWasStartedFromBeginning makes full clears verifiable
// (CLAUDE.md, D1). Older history rows are skipped and paging stops at them.
var BackfillHistorySince = time.Date(2022, time.May, 24, 17, 0, 0, 0, time.UTC)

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

// UpdateActivityHistory crawls a player's activity history for the background backfill and queues the runs that are
// not stored yet: the ones the player finished on pgcr_crawl_ranked, newest first, the rest on pgcr_crawl.
func UpdateActivityHistory(ctx context.Context, membershipId int64) error {
	var runs []profile_load.Run
	var mu sync.Mutex
	read, _, err := readHistory(ctx, membershipId, 1, func(rows []profile_load.Run) error {
		mu.Lock()
		defer mu.Unlock()
		runs = append(runs, rows...)
		return nil
	})
	if err != nil || !read {
		return err
	}

	runs = mergeRuns(runs)
	ids := make([]int64, len(runs))
	for i, r := range runs {
		ids[i] = r.InstanceId
	}
	known, err := profile_load.StoredOrDropped(ids)
	if err != nil {
		return err
	}
	finished, unfinished := 0, 0
	for _, r := range runs {
		if _, ok := known[r.InstanceId]; ok {
			continue
		}
		if r.Completed {
			finished++
			err = publishing.PublishInt64MessageWithPriority(ctx, routing.PGCRCrawlRanked, r.InstanceId, runPriority(r.DateStarted, time.Now()))
		} else {
			unfinished++
			err = publishing.PublishInt64Message(ctx, routing.PGCRCrawl, r.InstanceId)
		}
		if err != nil {
			return err // retried: runs queued twice are fetched once
		}
	}
	logger.Info("ACTIVITY_HISTORY_QUEUED", map[string]any{
		logging.MEMBERSHIP_ID: membershipId,
		logging.COUNT:         len(runs),
		"finished":            finished,
		"unfinished":          unfinished,
	})
	return UpdateHistoryLastCrawled(membershipId)
}

// LoadOpenedProfile runs when somebody opens (or keeps open) a profile: it reads the player's history, unless that
// was done within the last hour, and hands the missing runs to profile_load, which fetches them ahead of the
// background history. A player not stored yet (or without a membership type) is crawled first, so a first visit
// still gets their history. ctx should carry zeus.PrioritySearch.
func LoadOpenedProfile(ctx context.Context, membershipId int64) error {
	open, err := profile_load.Open(membershipId)
	if err != nil {
		return err
	}
	if !open {
		logger.Warn("TOO_MANY_PROFILES_LOADING", nil, map[string]any{logging.MEMBERSHIP_ID: membershipId})
		return publishing.PublishInt64Message(ctx, routing.ActivityCrawl, membershipId)
	}
	claimed, err := profile_load.ClaimRead(membershipId)
	if err != nil || !claimed {
		return err
	}
	if err := loadHistory(ctx, membershipId); err != nil {
		profile_load.ReleaseRead(membershipId)
		return err
	}
	return nil
}

func loadHistory(ctx context.Context, membershipId int64) error {
	p, err := GetPlayer(membershipId)
	if err != nil {
		return err
	}
	if p == nil || p.MembershipType == nil {
		if _, err := Crawl(ctx, membershipId, OnDemandMaxAge); err != nil {
			return err
		}
	}
	// Runs are handed over page by page, so fetching starts while older pages are still being read
	read, older, err := readHistory(ctx, membershipId, 3, func(rows []profile_load.Run) error {
		return profile_load.AddRuns(membershipId, mergeRuns(rows))
	})
	if err != nil {
		return err
	}
	if err := profile_load.FinishRead(membershipId); err != nil {
		return err
	}
	if !read {
		return nil
	}
	if err := UpdateHistoryLastCrawled(membershipId); err != nil {
		return err
	}
	if err := countOlderClears(ctx, membershipId, older); err != nil {
		// The profile itself is loaded; the next read tries this again
		logger.Warn("OLDER_CLEARS_NOT_COUNTED", err, map[string]any{logging.MEMBERSHIP_ID: membershipId})
	}
	return nil
}

// countOlderClears counts, once per player, the runs finished before BackfillHistorySince. older is where the
// history read stopped.
func countOlderClears(ctx context.Context, membershipId int64, older []historyPart) error {
	known, err := profile_load.OlderClearsKnown(membershipId)
	if err != nil || known {
		return err
	}
	for i := range older {
		older[i].pass.keep = olderThan(BackfillHistorySince, older[i].pass.keep)
	}
	var runs []profile_load.Run
	var mu sync.Mutex
	_, private, err := readParts(ctx, membershipId, older, 2, time.Time{}, func(rows []profile_load.Run) error {
		mu.Lock()
		defer mu.Unlock()
		runs = append(runs, rows...)
		return nil
	})
	if err != nil || private {
		return err
	}
	return profile_load.SaveOlderClears(membershipId, mergeRuns(runs))
}

// olderThan narrows keep to rows that started before cutoff.
func olderThan(cutoff time.Time, keep bungie.HistoryFilter) bungie.HistoryFilter {
	return func(row bungie.DestinyHistoricalStatsPeriodGroup) bool {
		started, err := time.Parse(time.RFC3339, row.Period)
		return err == nil && started.Before(cutoff) && (keep == nil || keep(row))
	}
}

// runPriority maps a run's age to a message priority on pgcr_crawl_ranked, so newer runs are fetched first.
func runPriority(started, now time.Time) uint8 {
	months := now.Sub(started).Hours() / (24 * 30)
	limits := []float64{1, 3, 6, 9, 12, 18, 24, 36}
	for i, limit := range limits {
		if months < limit {
			return routing.PGCRCrawlRankedMaxPriority - uint8(i)
		}
	}
	return routing.PGCRCrawlRankedMaxPriority - uint8(len(limits))
}

// mergeRuns returns each run once, newest first. A player who switched characters has one row per character; the
// run counts as finished if any of them finished it.
func mergeRuns(rows []profile_load.Run) []profile_load.Run {
	index := make(map[int64]int, len(rows))
	merged := make([]profile_load.Run, 0, len(rows))
	for _, r := range rows {
		if i, ok := index[r.InstanceId]; ok {
			merged[i].Completed = merged[i].Completed || r.Completed
			merged[i].TimePlayedSeconds += r.TimePlayedSeconds
			continue
		}
		index[r.InstanceId] = len(merged)
		merged = append(merged, r)
	}
	slices.SortStableFunc(merged, func(a, b profile_load.Run) int { return b.DateStarted.Compare(a.DateStarted) })
	return merged
}

// historyRun converts a history row. Finished follows the same rule as a stored run's instance_player.completed.
func historyRun(row bungie.DestinyHistoricalStatsPeriodGroup) (profile_load.Run, error) {
	started, err := time.Parse(time.RFC3339, row.Period)
	if err != nil {
		return profile_load.Run{}, err
	}
	stat := func(key string) int { return int(row.Values[key].Basic.Value) }
	return profile_load.Run{
		InstanceId:        row.ActivityDetails.InstanceId,
		Hash:              pgcr_processing.ResolveInstanceActivityHash(row.ActivityDetails),
		DateStarted:       started,
		Completed:         stat("completed") == 1 && stat("completionReason") == 0,
		TimePlayedSeconds: stat("timePlayedSeconds"),
	}, nil
}

// readHistory reads a player's whole dungeon history since BackfillHistorySince and passes it to emit in pieces,
// from several goroutines. It returns false without an error when there is nothing to read (unknown or private
// player), and an error worth retrying when any part could not be read. The parts it returns are where the history
// before the cutoff starts.
func readHistory(ctx context.Context, membershipId int64, pagesAtOnce int, emit func([]profile_load.Run) error) (bool, []historyPart, error) {
	p, err := GetPlayer(membershipId)
	if err != nil {
		return false, nil, err
	}
	if p == nil || p.MembershipType == nil {
		logger.Warn("PLAYER_NOT_READY_FOR_HISTORY", nil, map[string]any{logging.MEMBERSHIP_ID: membershipId})
		return false, nil, nil
	}
	membershipType := *p.MembershipType

	characters, err := GetPlayerCharacters(ctx, membershipId)
	if err != nil {
		logger.Warn("CHARACTERS_GET_ERROR", err, map[string]any{logging.MEMBERSHIP_ID: membershipId})
		return false, nil, err
	}

	// One pass over Dungeon (mode 82) history, plus one filtered pass per legacy-mode rule
	// (e.g. The Shattered Throne under Story mode before Lightfall).
	catalog, err := dungeon_catalog.Get(ctx)
	if err != nil {
		logger.Warn("DUNGEON_CATALOG_UNAVAILABLE", err, map[string]any{logging.MEMBERSHIP_ID: membershipId})
		return false, nil, err
	}

	var parts []historyPart
	for _, char := range characters {
		for _, pass := range historyPasses(catalog.LegacyRules()) {
			parts = append(parts, historyPart{membershipType: membershipType, characterId: char.CharacterID, pass: pass})
		}
	}
	var count atomic.Int64
	older, private, err := readParts(ctx, membershipId, parts, pagesAtOnce, BackfillHistorySince, func(runs []profile_load.Run) error {
		count.Add(int64(len(runs)))
		return emit(runs)
	})
	if err != nil {
		return false, nil, err
	}
	checkAndUpdatePrivacy(membershipId, private)
	logger.Info("ACTIVITIES_FETCHED", map[string]any{
		logging.MEMBERSHIP_ID: membershipId,
		logging.COUNT:         count.Load(),
	})
	return true, older, nil
}

// historyPart is one pass over one character's history, starting at firstPage.
type historyPart struct {
	membershipType int
	characterId    int64
	pass           historyPass
	firstPage      int
}

// readParts reads the parts at the same time, back to since (zero: to the beginning). It returns the parts that
// continue before since, and whether the player hides their history.
func readParts(ctx context.Context, membershipId int64, parts []historyPart, pagesAtOnce int, since time.Time, emit func([]profile_load.Run) error) ([]historyPart, bool, error) {
	var wg sync.WaitGroup
	cutoffPages, errs := make([]int, len(parts)), make([]error, len(parts))
	for i, part := range parts {
		wg.Add(1)
		go func() {
			defer wg.Done()
			cutoffPages[i], errs[i] = bungie.Client.ReadActivityHistory(ctx, part.membershipType, membershipId, part.characterId, part.firstPage, pagesAtOnce, part.pass.mode, part.pass.keep, since,
				func(rows []bungie.DestinyHistoricalStatsPeriodGroup) error {
					runs := make([]profile_load.Run, 0, len(rows))
					for _, row := range rows {
						run, err := historyRun(row)
						if err != nil {
							return err
						}
						runs = append(runs, run)
					}
					return emit(runs)
				})
		}()
	}
	wg.Wait()

	var older []historyPart
	private := false
	for i, err := range errs {
		var pageErr *bungie.HistoryPageError
		switch {
		case err == nil:
			if cutoffPages[i] >= 0 {
				next := parts[i]
				next.firstPage = cutoffPages[i]
				older = append(older, next)
			}
		case errors.Is(err, bungie.ErrHistoryPrivate):
			private = true
		case errors.As(err, &pageErr) && !pageErr.Transient:
			// Trying again gives the same answer (e.g. a deleted character), so keep what the others returned
			logger.Warn("ACTIVITY_HISTORY_FETCH_ERROR", err, map[string]any{logging.MEMBERSHIP_ID: membershipId})
		default:
			return nil, false, err
		}
	}
	return older, private, nil
}
