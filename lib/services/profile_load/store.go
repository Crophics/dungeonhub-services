// Package profile_load loads the profiles somebody opened: it keeps the runs a player's Bungie history lists but
// the database lacks (core.profile_load_run) and feeds them to the PGCR crawl ahead of the background history.
package profile_load

import (
	"time"

	"raidhub/lib/database/postgres"
	"raidhub/lib/utils/logging"

	"github.com/lib/pq"
)

var logger = logging.NewLogger("PROFILE_LOAD")

const (
	// rereadAfter is how old a history read must be before opening the profile reads it again
	rereadAfter = "1 hour"
	// readTimeout frees a claim whose worker died
	readTimeout = "2 minutes"
	// maxOpenLoads bounds the work a bot opening profiles can create; further profiles use the background crawl
	maxOpenLoads = 300
)

// Run is one row of a player's history.
type Run struct {
	InstanceId        int64
	Hash              uint32
	DateStarted       time.Time
	Completed         bool // the player finished it
	TimePlayedSeconds int
}

// Open records that somebody has the profile open. It reports false when too many profiles are loading already.
func Open(membershipId int64) (bool, error) {
	result, err := postgres.DB.Exec(`INSERT INTO core.profile_load (membership_id)
		SELECT $1::bigint
		WHERE EXISTS (SELECT 1 FROM core.profile_load WHERE membership_id = $1)
			OR (SELECT COUNT(*) FROM core.profile_load WHERE finished_at IS NULL) < $2
		ON CONFLICT (membership_id) DO UPDATE SET last_viewed_at = NOW()`, membershipId, maxOpenLoads)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// ClaimRead reports whether the caller should read the player's history now: it was not read recently and nobody
// else is reading it, so opening a profile many times reads it once.
func ClaimRead(membershipId int64) (bool, error) {
	result, err := postgres.DB.Exec(`UPDATE core.profile_load
		SET reading_since = NOW(), requested_at = NOW(), finished_at = NULL
		WHERE membership_id = $1
			AND (history_read_at IS NULL OR history_read_at < NOW() - INTERVAL '`+rereadAfter+`')
			AND (reading_since IS NULL OR reading_since < NOW() - INTERVAL '`+readTimeout+`')`, membershipId)
	if err != nil {
		return false, err
	}
	n, err := result.RowsAffected()
	return n > 0, err
}

// ReleaseRead gives up a claim after a failed read so the next attempt can start at once.
func ReleaseRead(membershipId int64) {
	if _, err := postgres.DB.Exec(`UPDATE core.profile_load SET reading_since = NULL WHERE membership_id = $1`, membershipId); err != nil {
		logger.Warn("PROFILE_LOAD_RELEASE_FAILED", err, map[string]any{logging.MEMBERSHIP_ID: membershipId})
	}
}

// FinishRead records that the whole history was read.
func FinishRead(membershipId int64) error {
	_, err := postgres.DB.Exec(`UPDATE core.profile_load SET history_read_at = NOW(), reading_since = NULL
		WHERE membership_id = $1`, membershipId)
	return err
}

// AddRuns keeps the runs that are neither stored nor dropped yet.
func AddRuns(membershipId int64, runs []Run) error {
	if len(runs) == 0 {
		return nil
	}
	ids, hashes := make([]int64, len(runs)), make([]int64, len(runs))
	started, completed := make([]string, len(runs)), make([]bool, len(runs))
	seconds := make([]int64, len(runs))
	for i, r := range runs {
		ids[i], hashes[i], completed[i], seconds[i] = r.InstanceId, int64(r.Hash), r.Completed, int64(r.TimePlayedSeconds)
		started[i] = r.DateStarted.UTC().Format(time.RFC3339)
	}
	_, err := postgres.DB.Exec(`INSERT INTO core.profile_load_run
			(membership_id, instance_id, hash, date_started, completed, time_played_seconds)
		SELECT $1, r.* FROM UNNEST($2::bigint[], $3::bigint[], $4::timestamptz[], $5::boolean[], $6::int[])
			AS r(instance_id, hash, date_started, completed, seconds)
		WHERE NOT EXISTS (SELECT 1 FROM core.instance i WHERE i.instance_id = r.instance_id)
			AND NOT EXISTS (SELECT 1 FROM core.dropped_instance d WHERE d.instance_id = r.instance_id)
		ON CONFLICT (membership_id, instance_id) DO UPDATE SET
			completed = profile_load_run.completed OR EXCLUDED.completed`,
		membershipId, pq.Array(ids), pq.Array(hashes), pq.Array(started), pq.Array(completed), pq.Array(seconds))
	return err
}

// MarkFetched records that a run was handed to storage (or was stored already).
func MarkFetched(instanceId int64) error {
	_, err := postgres.DB.Exec(`UPDATE core.profile_load_run SET fetched_at = NOW()
		WHERE instance_id = $1 AND fetched_at IS NULL`, instanceId)
	return err
}

// Discard forgets a run that cannot be stored now (not a dungeon, not found, blocked by Bungie), so a profile
// never waits for it.
func Discard(instanceId int64) error {
	_, err := postgres.DB.Exec(`DELETE FROM core.profile_load_run WHERE instance_id = $1`, instanceId)
	return err
}

// OlderClearsKnown reports whether the player's clears from before the history cutoff were counted already.
func OlderClearsKnown(membershipId int64) (bool, error) {
	var known bool
	err := postgres.DB.QueryRow(`SELECT EXISTS (SELECT 1 FROM core.player_older_clears WHERE membership_id = $1)`, membershipId).Scan(&known)
	return known, err
}

// SaveOlderClears stores how many of runs the player finished per dungeon. Runs that are stored count in the
// normal totals already, so they are left out.
func SaveOlderClears(membershipId int64, runs []Run) error {
	ids, hashes := []int64{}, []int64{}
	for _, r := range runs {
		if r.Completed {
			ids, hashes = append(ids, r.InstanceId), append(hashes, int64(r.Hash))
		}
	}
	_, err := postgres.DB.Exec(`INSERT INTO core.player_older_clears (membership_id, clears)
		SELECT $1, COALESCE(jsonb_object_agg(activity_id, clears), '{}') FROM (
			SELECT av.activity_id, COUNT(*) AS clears
			FROM UNNEST($2::bigint[], $3::bigint[]) AS r(instance_id, hash)
			JOIN definitions.activity_version av ON av.hash = r.hash
			WHERE NOT EXISTS (SELECT 1 FROM core.instance i WHERE i.instance_id = r.instance_id)
			GROUP BY av.activity_id
		) per_dungeon
		ON CONFLICT (membership_id) DO UPDATE SET clears = EXCLUDED.clears, read_at = NOW()`,
		membershipId, pq.Array(ids), pq.Array(hashes))
	return err
}
