package stats

import (
	"database/sql"
)

// UpdatePlayerSumOfBest sets player.sum_of_best to the sum of the player's fastest fresh clear of every non-sunset
// dungeon (decision D4), or leaves it unchanged until the player has a fastest clear of each one.
func UpdatePlayerSumOfBest(
	membershipId int64, tx *sql.Tx,
) (sql.Result, error) {
	return tx.Exec(`WITH c AS (SELECT COUNT(*) as expected FROM activity_definition WHERE is_dungeon AND NOT is_sunset)
		UPDATE player p
		SET sum_of_best = ptd.total_duration
		FROM (
			SELECT
				ps.membership_id,
				SUM(a.duration) AS total_duration
			FROM player_stats ps
			JOIN activity_definition r ON ps.activity_id = r.id
			LEFT JOIN instance a ON ps.fastest_instance_id = a.instance_id
			WHERE a.duration IS NOT NULL AND is_dungeon AND NOT is_sunset
				AND ps.membership_id = $1
			GROUP BY ps.membership_id
			HAVING COUNT(a.instance_id) = (SELECT expected FROM c)
		) ptd
		WHERE p.membership_id = ptd.membership_id;`, membershipId)

}
