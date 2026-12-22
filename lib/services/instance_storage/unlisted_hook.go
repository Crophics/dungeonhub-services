package instance_storage

import "raidhub/lib/services/pgcr_processing"

// Mode-82 PGCRs whose hash is not seeded yet (for example a new dungeon's launch weekend) go to the missed-PGCR
// log, so process-missed-pgcrs ingests them once seeds/dungeons.json lists the new hashes.
func init() {
	pgcr_processing.OnUnlistedDungeon = WriteMissedLog
}
