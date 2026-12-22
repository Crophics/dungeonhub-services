// flag-checkpoint-bots finds checkpoint bot accounts by behaviour and takes them off the leaderboards.
//
// A bot parks at a dungeon checkpoint for hours while hundreds of players join for about a minute to take the
// checkpoint. Bots are not rare completers: they are still in the lobby when a real fireteam finishes from their
// checkpoint, so CheckpointBot accounts complete 20-40% of their runs. What sets them apart is time: nearly all
// of it in lobbies of more than -lobby-players players, many hours per lobby, across many lobbies.
//
// Matches are recorded in flagging.checkpoint_bot and get cheat_level 2 (leaderboards keep cheat_level < 2).
// Level 2 does not cascade to their runs, so completers keep their clears (CLAUDE.md D3). Existing higher
// levels are kept. Reset a false positive with the clear-player or clear-flags tools.
package main

import (
	"flag"
	"time"

	"raidhub/lib/database/postgres"
	"raidhub/lib/utils/logging"
)

var logger = logging.NewLogger("FLAG_CHECKPOINT_BOTS")

var (
	lobbyPlayers  = flag.Int("lobby-players", 25, "runs with more players than this are lobbies")
	minLobbyShare = flag.Float64("min-lobby-share", 0.9, "minimum share of the account's time spent in lobbies")
	minLobbyHours = flag.Float64("min-lobby-hours", 150, "minimum total hours in lobbies")
	minHoursEach  = flag.Float64("min-hours-per-lobby", 6, "minimum average hours per lobby")
	minLobbies    = flag.Int("min-lobbies", 10, "minimum number of lobbies")
	dryRun        = flag.Bool("dry-run", false, "list matches without flagging them")
)

const botLevel = 2

const candidatesQuery = `
WITH lobby AS (
	SELECT ip.membership_id, SUM(ip.time_played_seconds) AS lobby_seconds, COUNT(*) AS lobby_runs
	FROM core.instance_player ip
	JOIN core.instance i ON i.instance_id = ip.instance_id
	WHERE i.player_count > $1::int
	GROUP BY ip.membership_id
	HAVING SUM(ip.time_played_seconds) >= $3::float8 * 3600 AND COUNT(*) >= $5::int
), totals AS (
	SELECT l.membership_id, l.lobby_seconds, l.lobby_runs, SUM(ip.time_played_seconds) AS total_seconds
	FROM lobby l
	JOIN core.instance_player ip ON ip.membership_id = l.membership_id
	GROUP BY l.membership_id, l.lobby_seconds, l.lobby_runs
)
SELECT t.membership_id, t.lobby_seconds, t.total_seconds, t.lobby_runs,
	COALESCE(p.bungie_global_display_name || '#' || p.bungie_global_display_name_code, p.display_name, '') AS name
FROM totals t
JOIN core.player p ON p.membership_id = t.membership_id
WHERE t.lobby_seconds >= $2::float8 * t.total_seconds
	AND t.lobby_seconds >= $4::float8 * 3600 * t.lobby_runs
ORDER BY t.lobby_seconds DESC`

type candidate struct {
	membershipId int64
	lobbySeconds int64
	totalSeconds int64
	lobbyRuns    int
	name         string
}

func main() {
	logging.ParseFlags()
	flushSentry, recoverSentry := logger.InitSentry()
	defer flushSentry()
	defer recoverSentry()
	postgres.Wait()

	start := time.Now()
	rows, err := postgres.DB.Query(candidatesQuery, *lobbyPlayers, *minLobbyShare, *minLobbyHours, *minHoursEach, *minLobbies)
	if err != nil {
		logger.Fatal("ERROR_QUERYING_CANDIDATES", err, nil)
	}
	var found []candidate
	for rows.Next() {
		var c candidate
		if err := rows.Scan(&c.membershipId, &c.lobbySeconds, &c.totalSeconds, &c.lobbyRuns, &c.name); err != nil {
			logger.Fatal("ERROR_SCANNING_CANDIDATE", err, nil)
		}
		found = append(found, c)
	}
	rows.Close()

	flagged := 0
	for _, c := range found {
		fields := map[string]any{
			logging.MEMBERSHIP_ID: c.membershipId,
			"name":                c.name,
			"lobby_hours":         c.lobbySeconds / 3600,
			"lobby_share":         float64(c.lobbySeconds) / float64(c.totalSeconds),
			"lobby_runs":          c.lobbyRuns,
		}
		if *dryRun {
			logger.Info("CHECKPOINT_BOT_CANDIDATE", fields)
			continue
		}
		if err := flagBot(c); err != nil {
			logger.Warn("ERROR_FLAGGING_CHECKPOINT_BOT", err, fields)
			continue
		}
		flagged++
		logger.Info("CHECKPOINT_BOT_FLAGGED", fields)
	}

	logger.Info("FLAG_CHECKPOINT_BOTS_COMPLETE", map[string]any{
		"candidates":  len(found),
		"flagged":     flagged,
		"dry_run":     *dryRun,
		"duration_ms": time.Since(start).Milliseconds(),
	})
}

func flagBot(c candidate) error {
	tx, err := postgres.DB.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`
		INSERT INTO flagging.checkpoint_bot (membership_id, lobby_seconds, total_seconds, lobby_runs)
		VALUES ($1, $2, $3, $4)
		ON CONFLICT (membership_id) DO UPDATE SET
			lobby_seconds = EXCLUDED.lobby_seconds,
			total_seconds = EXCLUDED.total_seconds,
			lobby_runs = EXCLUDED.lobby_runs,
			updated_at = NOW()`, c.membershipId, c.lobbySeconds, c.totalSeconds, c.lobbyRuns); err != nil {
		return err
	}
	if _, err := tx.Exec(`UPDATE core.player SET cheat_level = GREATEST(cheat_level, $1) WHERE membership_id = $2`,
		botLevel, c.membershipId); err != nil {
		return err
	}
	return tx.Commit()
}
