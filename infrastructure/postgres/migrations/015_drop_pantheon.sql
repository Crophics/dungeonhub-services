-- DungeonHub: drop Pantheon-only leaderboards (raid boss-rush mode, not a dungeon).
-- Pantheon activity/version rows are seed data and are no longer seeded (seeds/default.json). Existing rows in an
-- already-populated database are left alone because core.instance references activity_version.

DROP MATERIALIZED VIEW IF EXISTS "leaderboard"."individual_pantheon_version_leaderboard";
DROP MATERIALIZED VIEW IF EXISTS "leaderboard"."team_pantheon_custom_race_leaderboard";
