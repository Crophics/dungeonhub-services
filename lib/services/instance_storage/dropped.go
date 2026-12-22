package instance_storage

import "raidhub/lib/database/postgres"

// DroppedEmptyCheckpoint is the core.dropped_instance reason for a checkpoint run nobody completed.
const DroppedEmptyCheckpoint = "empty_checkpoint"

func recordDroppedInstance(instanceId int64) error {
	_, err := postgres.DB.Exec(`INSERT INTO core.dropped_instance (instance_id, reason) VALUES ($1, $2)
		ON CONFLICT (instance_id) DO NOTHING`, instanceId, DroppedEmptyCheckpoint)
	return err
}
