-- DungeonHub: revised D3 (CLAUDE.md).
-- Instances with more than 3 players still credit full / flawless clears to every player who completed them, so
-- Flawless lookups must cover any player_count. Lowman tags (Solo / Duo) remain player_count <= 2, which already
-- excludes instances with more than 3 players. Replaces the index from 014.

DROP INDEX IF EXISTS "core"."tag_index_partial";

CREATE INDEX "tag_index_partial" ON "core"."instance"("hash", "player_count", "fresh", "flawless")
    WHERE "completed" AND ("player_count" <= 2 OR "flawless");
