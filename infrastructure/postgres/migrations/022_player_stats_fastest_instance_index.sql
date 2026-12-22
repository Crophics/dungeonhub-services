-- player_stats.fastest_instance_id references core.instance ON DELETE SET NULL. Without an index every deleted
-- instance made Postgres scan all of player_stats, so deleting runs (drop-empty-checkpoint-runs, replace)
-- managed about 15 instances a second; with it, several hundred.
CREATE INDEX IF NOT EXISTS idx_player_stats_fastest_instance_id ON "core"."player_stats" ("fastest_instance_id")
    WHERE "fastest_instance_id" IS NOT NULL;
