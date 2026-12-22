-- DungeonHub: official splash art per dungeon.
-- pgcr_image is the Bungie manifest pgcrImage (DestinyActivityDefinition) of the dungeon launch hash, a path under
-- https://www.bungie.net. The API serves it as the splash art when no splash CDN (CDN_SPLASH_BASE_URL) is configured.
-- Values come from seeds/dungeons.json (built by seeds/scripts/7-build-seed.mjs from the manifest).

ALTER TABLE "definitions"."activity_definition" ADD COLUMN "pgcr_image" TEXT;

COMMENT ON COLUMN "definitions"."activity_definition"."pgcr_image" IS
    'Bungie manifest pgcrImage path (relative to https://www.bungie.net) of the launch hash; splash art fallback.';

-- Databases seeded before this migration already have the rows; fresh databases get the values from the seed.
UPDATE "definitions"."activity_definition" AS ad
SET "pgcr_image" = v.pgcr_image
FROM (VALUES
    (1, '/img/destiny_content/pgcr/mission_labyrinth.jpg'),
    (2, '/img/destiny_content/pgcr/dungeon_pit_of_heresy.jpg'),
    (3, '/img/destiny_content/pgcr/dungeon_prophecy.jpg'),
    (4, '/img/destiny_content/pgcr/30th-anniversary-grasp-of-avarice.jpg'),
    (5, '/img/destiny_content/pgcr/dungeon_duality.jpg'),
    (6, '/img/destiny_content/pgcr/dungeon_spire_of_the_watcher.jpg'),
    (7, '/img/destiny_content/pgcr/dungeon_ghosts_of_the_deep.jpg'),
    (8, '/img/destiny_content/pgcr/dungeon_ridgeline.jpg'),
    (9, '/img/destiny_content/pgcr/vespers_host.jpg'),
    (10, '/img/destiny_content/pgcr/dungeon_delver.jpg'),
    (11, '/img/destiny_content/pgcr/dungeon_equilibrium.jpg')
) AS v(id, pgcr_image)
WHERE ad."id" = v.id;
