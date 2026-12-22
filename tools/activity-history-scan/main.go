package main

import (
	"context"
	"flag"
	"fmt"
	"os"
	"os/signal"
	"raidhub/lib/database/postgres"
	"raidhub/lib/messaging/publishing"
	"raidhub/lib/messaging/rabbit"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/utils/logging"
)

var logger = logging.NewLogger("activity-history-scan")

const (
	topXProfiles         = 500_000
	lastCrawledThreshold = "180 days"

	versionMaster  = 4  // definitions.version_definition
	versionContest = 32 // counts only before the dungeon's contest_end

	// Players with at least this many full clears (player.fresh_clears) are queued before everyone else.
	topFullClears = 20

	// Players seen within this time are queued before everyone else: they are the likeliest to look themselves up.
	recentlyActive = "30 days"
)

var (
	numProfiles = flag.Int("limit", 2_500, "number of players to queue for a full history crawl")
	onlyIfBelow = flag.Int("only-if-below", 0, "skip the scan unless the activity_history_crawl queue holds fewer than this many messages (0 = always scan)")
)

// Players due for a history crawl, most valuable first: players seen lately, then players with at least
// topFullClears full clears, then
// anyone with a verified notable dungeon completion (a
// fresh full clear, a Master or in-window Contest clear, or a lowman of at most 2 players that was not a
// checkpoint run; fresh IS NULL, pre-Haunted, still counts; blacklisted runs never count) ahead of players who
// only have checkpoint or casual runs, then by search score. Checkpoint lowmans are excluded because most are
// solo checkpoint farms, the casual play this ordering is meant to put last. Candidates are the top
// topXProfiles by search score, as before. On-demand profile lookups do not go through this scan.
var scanQuery = fmt.Sprintf(`WITH candidates AS (
		SELECT membership_id, _search_score, fresh_clears, last_seen FROM player
		WHERE history_last_crawled IS NULL OR history_last_crawled < NOW() - INTERVAL '%s'
		ORDER BY _search_score DESC
		LIMIT $1
	), ranked AS (
		SELECT c.membership_id, c._search_score, c.fresh_clears >= %d AS top_full_clears,
			c.last_seen > NOW() - INTERVAL '%s' AS recent, EXISTS (
			SELECT 1
			FROM instance_player ip
			JOIN instance i ON i.instance_id = ip.instance_id
			JOIN activity_version av ON av.hash = i.hash
			JOIN activity_definition ad ON ad.id = av.activity_id
			WHERE ip.membership_id = c.membership_id
				AND ip.completed AND i.completed
				AND NOT EXISTS (SELECT 1 FROM blacklist_instance b WHERE b.instance_id = i.instance_id)
				AND (
					i.fresh
					OR (i.player_count <= 2 AND i.fresh IS DISTINCT FROM false)
					OR av.version_id = %d
					OR (av.version_id = %d AND ad.contest_end IS NOT NULL AND i.date_started < ad.contest_end)
				)
		) AS notable
		FROM candidates c
	)
	SELECT membership_id, notable OR top_full_clears FROM ranked
	ORDER BY recent DESC, top_full_clears DESC, notable DESC, _search_score DESC
	LIMIT $2`, lastCrawledThreshold, topFullClears, recentlyActive, versionMaster, versionContest)

func main() {
	logging.ParseFlags()

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()

	flushSentry, recoverSentry := logger.InitSentry()
	defer flushSentry()
	defer recoverSentry()

	logger.Info("STARTING_ACTIVITY_HISTORY_SCAN", map[string]any{})

	// Both clients connect asynchronously in init(); using them before then dereferences a nil handle.
	postgres.Wait()
	publishing.Wait()

	if *onlyIfBelow > 0 {
		depth, err := historyQueueDepth()
		if err != nil {
			logger.Fatal("ERROR_READING_HISTORY_QUEUE_DEPTH", err, nil)
		}
		if depth >= *onlyIfBelow {
			logger.Info("ACTIVITY_HISTORY_SCAN_SKIPPED", map[string]any{
				"queue_depth":   depth,
				"only_if_below": *onlyIfBelow,
			})
			return
		}
	}

	logger.Debug("QUERYING_PLAYERS_TO_SCAN", map[string]any{})
	rows, err := postgres.DB.QueryContext(ctx, scanQuery, topXProfiles, *numProfiles)
	if err != nil {
		logger.Fatal("ERROR_QUERYING_PLAYERS_TO_SCAN", err, nil)
	}
	defer rows.Close()

	logger.Info("SCANNING", map[string]any{})
	count, notableCount := 0, 0
	for rows.Next() {
		var id int64
		var notable bool
		if err := rows.Scan(&id, &notable); err != nil {
			logger.Fatal("ERROR_SCANNING_PLAYER_ROW", err, nil)
		}
		if err := publishing.PublishInt64Message(ctx, routing.ActivityCrawl, id); err != nil {
			logger.Error("ERROR_PUBLISHING_MEMBERSHIP_ID", err, map[string]any{
				logging.MEMBERSHIP_ID: id,
			})
			continue
		}
		count++
		if notable {
			notableCount++
		}
	}
	if err := rows.Err(); err != nil {
		logger.Fatal("ERROR_READING_PLAYERS_TO_SCAN", err, nil)
	}

	logger.Info("ACTIVITY_HISTORY_SCAN_COMPLETE", map[string]any{
		"limit":                  *numProfiles,
		"top_x_profiles":         topXProfiles,
		"last_crawled_threshold": lastCrawledThreshold,
		"queued_players":         count,
		"queued_notable_players": notableCount,
	})
}

// historyQueueDepth reads the activity_history_crawl message count with a passive declare, which neither creates
// nor changes the queue.
func historyQueueDepth() (int, error) {
	rabbit.Wait()
	ch, err := rabbit.Conn.Channel()
	if err != nil {
		return 0, err
	}
	defer ch.Close()
	q, err := ch.QueueDeclarePassive(routing.ActivityCrawl, true, false, false, false, nil)
	if err != nil {
		return 0, err
	}
	return q.Messages, nil
}
