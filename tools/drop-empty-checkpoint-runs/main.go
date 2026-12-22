// drop-empty-checkpoint-runs deletes stored checkpoint runs (fresh false) that nobody completed, the runs that
// instance storage no longer stores (dto.Instance.IsEmptyCheckpointRun). It works gently: one connection with
// parallel query off, small batches, a pause between them. Each batch is one transaction that re-checks every
// run, subtracts its time from the players' In Dungeon Time totals, deletes its rows and its raw PGCR, and
// records it in core.dropped_instance so it is never fetched again. Runs with any flag or blacklist entry are
// left alone. Clears are unaffected: nobody completed these runs.
package main

import (
	"context"
	"database/sql"
	"flag"
	"time"

	"raidhub/lib/database/postgres"
	"raidhub/lib/utils/logging"

	"github.com/lib/pq"
)

var logger = logging.NewLogger("DROP_EMPTY_CHECKPOINT_RUNS")

var (
	batchSize = flag.Int("batch", 500, "runs per transaction")
	pause     = flag.Duration("pause", 250*time.Millisecond, "pause between batches")
	limit     = flag.Int("limit", 0, "stop after this many runs (0 = all)")
	dryRun    = flag.Bool("dry-run", false, "count the runs without deleting them")
)

// eligible matches a stored empty checkpoint run without flags; $1 restricts it to a batch of IDs (NULL = all)
const eligible = `
	SELECT i.instance_id FROM core.instance i
	WHERE ($1::bigint[] IS NULL OR i.instance_id = ANY($1))
		AND i.fresh = false
		AND NOT EXISTS (SELECT 1 FROM core.instance_player ip WHERE ip.instance_id = i.instance_id AND ip.completed)
		AND NOT EXISTS (SELECT 1 FROM flagging.flag_instance f WHERE f.instance_id = i.instance_id)
		AND NOT EXISTS (SELECT 1 FROM flagging.blacklist_instance b WHERE b.instance_id = i.instance_id)
		AND NOT EXISTS (SELECT 1 FROM flagging.flag_instance_player f WHERE f.instance_id = i.instance_id)
		AND NOT EXISTS (SELECT 1 FROM flagging.blacklist_instance_player b WHERE b.instance_id = i.instance_id)`

func main() {
	logging.ParseFlags()
	flushSentry, recoverSentry := logger.InitSentry()
	defer flushSentry()
	defer recoverSentry()
	postgres.Wait()

	ctx := context.Background()
	conn, err := postgres.DB.Conn(ctx)
	if err != nil {
		logger.Fatal("ERROR_OPENING_CONNECTION", err, nil)
	}
	defer conn.Close()
	// keep memory low: no parallel workers for this session
	if _, err := conn.ExecContext(ctx, "SET max_parallel_workers_per_gather = 0"); err != nil {
		logger.Fatal("ERROR_SETTING_SESSION", err, nil)
	}

	ids, err := collect(ctx, conn)
	if err != nil {
		logger.Fatal("ERROR_COLLECTING_RUNS", err, nil)
	}
	if *limit > 0 && len(ids) > *limit {
		ids = ids[:*limit]
	}
	logger.Info("EMPTY_CHECKPOINT_RUNS_FOUND", map[string]any{"runs": len(ids), "dry_run": *dryRun})
	if *dryRun {
		return
	}

	start := time.Now()
	dropped := 0
	for lo := 0; lo < len(ids); lo += *batchSize {
		hi := min(lo+*batchSize, len(ids))
		n, err := dropBatch(ctx, conn, ids[lo:hi])
		if err != nil {
			logger.Fatal("ERROR_DROPPING_BATCH", err, map[string]any{"dropped_so_far": dropped})
		}
		dropped += n
		if (lo / *batchSize)%20 == 0 {
			logger.Info("DROP_PROGRESS", map[string]any{"dropped": dropped, "of": len(ids), "elapsed": time.Since(start).Round(time.Second).String()})
		}
		time.Sleep(*pause)
	}
	logger.Info("DROP_EMPTY_CHECKPOINT_RUNS_COMPLETE", map[string]any{"dropped": dropped, "duration": time.Since(start).Round(time.Second).String()})
}

func collect(ctx context.Context, conn *sql.Conn) ([]int64, error) {
	rows, err := conn.QueryContext(ctx, eligible+" ORDER BY i.instance_id", nil)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		ids = append(ids, id)
	}
	return ids, rows.Err()
}

func dropBatch(ctx context.Context, conn *sql.Conn, batch []int64) (int, error) {
	tx, err := conn.BeginTx(ctx, nil)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()

	// re-check inside the transaction
	rows, err := tx.QueryContext(ctx, eligible+" FOR UPDATE OF i", pq.Array(batch))
	if err != nil {
		return 0, err
	}
	var ids []int64
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return 0, err
		}
		ids = append(ids, id)
	}
	rows.Close()
	if len(ids) == 0 {
		return 0, tx.Commit()
	}
	arr := pq.Array(ids)

	// In Dungeon Time: a non-completer's time was counted only in runs of at most 12 players (dto.LobbyPlayerCount)
	steps := []string{
		`UPDATE core.player p SET total_time_played_seconds = GREATEST(p.total_time_played_seconds - s.t, 0)
		FROM (SELECT ip.membership_id, SUM(ip.time_played_seconds) t FROM core.instance_player ip
			JOIN core.instance i ON i.instance_id = ip.instance_id
			WHERE ip.instance_id = ANY($1) AND i.player_count <= 12 GROUP BY ip.membership_id) s
		WHERE p.membership_id = s.membership_id`,
		`UPDATE core.player_stats ps SET total_time_played_seconds = GREATEST(ps.total_time_played_seconds - s.t, 0)
		FROM (SELECT ip.membership_id, av.activity_id, SUM(ip.time_played_seconds) t FROM core.instance_player ip
			JOIN core.instance i ON i.instance_id = ip.instance_id
			JOIN definitions.activity_version av ON av.hash = i.hash
			WHERE ip.instance_id = ANY($1) AND i.player_count <= 12 GROUP BY ip.membership_id, av.activity_id) s
		WHERE ps.membership_id = s.membership_id AND ps.activity_id = s.activity_id`,
		`DELETE FROM extended.instance_character_weapon WHERE instance_id = ANY($1)`,
		`DELETE FROM extended.instance_character WHERE instance_id = ANY($1)`,
		`DELETE FROM core.instance_player WHERE instance_id = ANY($1)`,
		`DELETE FROM core.instance WHERE instance_id = ANY($1)`,
		`DELETE FROM raw.pgcr WHERE instance_id = ANY($1)`,
		`INSERT INTO core.dropped_instance (instance_id, reason) SELECT unnest($1::bigint[]), 'empty_checkpoint'
		ON CONFLICT (instance_id) DO NOTHING`,
	}
	for _, q := range steps {
		if _, err := tx.ExecContext(ctx, q, arr); err != nil {
			return 0, err
		}
	}
	return len(ids), tx.Commit()
}
