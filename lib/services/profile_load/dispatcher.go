package profile_load

import (
	"context"
	"sync/atomic"
	"time"

	"raidhub/lib/database/postgres"
	"raidhub/lib/messaging/publishing"
	"raidhub/lib/messaging/routing"

	"github.com/lib/pq"
)

const (
	dispatchInterval = 500 * time.Millisecond
	tidyInterval     = 5 * time.Second
	speedWindow      = 10 * time.Second
	// maxOutstanding is how many runs wait on pgcr_crawl_priority or are being fetched. About two seconds of
	// work: enough to keep the workers busy, small enough that a newly opened profile gets its share at once.
	maxOutstanding = 70
	// maxSharing is how many open profiles share the capacity at a time
	maxSharing = 40
)

var (
	active  atomic.Bool
	fetches atomic.Int64
)

// Active reports whether opened profiles still have runs to fetch. The background history waits meanwhile.
func Active() bool { return active.Load() }

// CountFetch counts a run fetched from Bungie, for the measured speed.
func CountFetch() { fetches.Add(1) }

// Takes the next runs in turns, one per open profile: finished clears first, newest first. Profiles somebody is
// looking at go before the rest. An open page keeps reporting itself, so a profile that was only requested once (a
// closed tab, a bot fetching pages) loses its place after 20 seconds.
const pickQuery = `WITH loads AS (
		SELECT membership_id, last_viewed_at > NOW() - INTERVAL '1 minute' AND (
				last_viewed_at > requested_at + INTERVAL '5 seconds' OR requested_at > NOW() - INTERVAL '20 seconds'
			) AS watched, requested_at
		FROM core.profile_load l
		WHERE finished_at IS NULL AND EXISTS (
			SELECT 1 FROM core.profile_load_run r
			WHERE r.membership_id = l.membership_id AND r.queued_at IS NULL AND r.fetched_at IS NULL)
		ORDER BY 2 DESC, requested_at
		LIMIT $2
	), next AS (
		SELECT r.instance_id, r.turn, l.watched, l.requested_at
		FROM loads l
		CROSS JOIN LATERAL (
			SELECT instance_id, ROW_NUMBER() OVER (ORDER BY completed DESC, date_started DESC) AS turn
			FROM core.profile_load_run
			WHERE membership_id = l.membership_id AND queued_at IS NULL AND fetched_at IS NULL
			ORDER BY completed DESC, date_started DESC
			LIMIT $1
		) r
		ORDER BY l.watched DESC, r.turn, l.requested_at
		LIMIT $1
	)
	UPDATE core.profile_load_run r SET queued_at = NOW()
	FROM (SELECT DISTINCT instance_id FROM next) n
	WHERE r.instance_id = n.instance_id AND r.fetched_at IS NULL
	RETURNING r.instance_id`

// RunDispatcher feeds pgcr_crawl_priority until ctx is done. Only one process may run it.
func RunDispatcher(ctx context.Context) {
	tick := time.NewTicker(dispatchInterval)
	defer tick.Stop()
	var lastTidy time.Time
	windowStart, busy := time.Now(), true
	fetches.Store(0)
	for {
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
		if time.Since(lastTidy) >= tidyInterval {
			lastTidy = time.Now()
			if err := tidy(); err != nil {
				logger.Warn("PROFILE_LOAD_TIDY_FAILED", err, nil)
			}
		}
		outstanding, more, err := dispatch(ctx)
		if err != nil {
			logger.Warn("PROFILE_LOAD_DISPATCH_FAILED", err, nil)
			continue
		}
		active.Store(outstanding > 0 || more)

		// Only a window with work waiting all the time says how fast loading can go
		busy = busy && outstanding >= maxOutstanding/2
		if elapsed := time.Since(windowStart); elapsed >= speedWindow {
			fetched := fetches.Swap(0)
			if busy && fetched > 0 {
				if err := saveSpeed(float64(fetched) / elapsed.Seconds()); err != nil {
					logger.Warn("PROFILE_LOAD_SPEED_FAILED", err, nil)
				}
			}
			windowStart, busy = time.Now(), true
		}
	}
}

// dispatch tops the queue up. It returns the number of outstanding runs and whether more wait behind them.
func dispatch(ctx context.Context) (outstanding int, more bool, err error) {
	err = postgres.DB.QueryRow(`SELECT COUNT(DISTINCT instance_id) FROM core.profile_load_run
		WHERE queued_at IS NOT NULL AND fetched_at IS NULL`).Scan(&outstanding)
	if err != nil || outstanding >= maxOutstanding {
		return outstanding, true, err
	}
	want := maxOutstanding - outstanding
	rows, err := postgres.DB.Query(pickQuery, want, maxSharing)
	if err != nil {
		return outstanding, false, err
	}
	picked := make(map[int64]struct{}, want)
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			rows.Close()
			return outstanding, false, err
		}
		picked[id] = struct{}{}
	}
	rows.Close()
	if err := rows.Err(); err != nil {
		return outstanding, false, err
	}
	for id := range picked {
		if err := publishing.PublishInt64Message(ctx, routing.PGCRCrawlPriority, id); err != nil {
			// Offer it again on a later turn
			_, _ = postgres.DB.Exec(`UPDATE core.profile_load_run SET queued_at = NULL WHERE instance_id = $1`, id)
			return outstanding, true, err
		}
		outstanding++
	}
	return outstanding, len(picked) >= want, nil
}

// tidy removes runs that reached the database, offers runs again whose message got lost, and closes loads with
// nothing left.
func tidy() error {
	for _, query := range []string{
		`DELETE FROM core.profile_load_run r WHERE fetched_at IS NOT NULL AND (
			EXISTS (SELECT 1 FROM core.instance i WHERE i.instance_id = r.instance_id)
			OR EXISTS (SELECT 1 FROM core.dropped_instance d WHERE d.instance_id = r.instance_id)
			OR fetched_at < NOW() - INTERVAL '10 minutes')`, // storing failed; process-missed-pgcrs has it
		`UPDATE core.profile_load_run SET queued_at = NULL
			WHERE queued_at < NOW() - INTERVAL '5 minutes' AND fetched_at IS NULL`,
		`UPDATE core.profile_load l SET finished_at = NOW()
			WHERE finished_at IS NULL AND history_read_at IS NOT NULL AND reading_since IS NULL
				AND NOT EXISTS (SELECT 1 FROM core.profile_load_run r WHERE r.membership_id = l.membership_id)`,
	} {
		if _, err := postgres.DB.Exec(query); err != nil {
			return err
		}
	}
	return nil
}

func saveSpeed(runsPerSecond float64) error {
	_, err := postgres.DB.Exec(`UPDATE core.profile_load_speed
		SET runs_per_second = 0.5 * runs_per_second + 0.5 * $1, updated_at = NOW()`, runsPerSecond)
	return err
}

// StoredOrDropped returns which of ids need no fetching any more.
func StoredOrDropped(ids []int64) (map[int64]struct{}, error) {
	rows, err := postgres.DB.Query(`SELECT instance_id FROM core.instance WHERE instance_id = ANY($1)
		UNION SELECT instance_id FROM core.dropped_instance WHERE instance_id = ANY($1)`, pq.Array(ids))
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	known := make(map[int64]struct{})
	for rows.Next() {
		var id int64
		if err := rows.Scan(&id); err != nil {
			return nil, err
		}
		known[id] = struct{}{}
	}
	return known, rows.Err()
}
