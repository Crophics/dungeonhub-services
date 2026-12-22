-- DungeonHub: lowman tag index for 3-player fireteams.
-- A dungeon fireteam is 3, so lowman means player_count <= 2 (Solo / Duo). Instances with more than 3 players
-- are stored for history but are never lowman- or leaderboard-eligible (decision D3), so they are left out here.
-- Flawless stays indexed for full (3-player) teams.

DROP INDEX IF EXISTS "core"."tag_index_partial";

CREATE INDEX "tag_index_partial" ON "core"."instance"("hash", "player_count", "fresh", "flawless")
    WHERE "completed" AND "player_count" <= 3 AND ("player_count" <= 2 OR "flawless");
