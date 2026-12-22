package queueworkers

import (
	"time"

	"raidhub/lib/messaging/messages"
	"raidhub/lib/messaging/processing"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/instance_storage"
	"raidhub/lib/utils/logging"

	amqp "github.com/rabbitmq/amqp091-go"
)

// InstanceStoreTopic creates a new instance store topic
func InstanceStoreTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:  routing.InstanceStore,
		MinWorkers: 1,
		// One worker: first clears, sherpas and fastest clears are read and then updated, so two runs of the same
		// player stored at once can both count as the first. One worker stores 50+ runs a second.
		MaxWorkers:         1,
		DesiredWorkers:     1,
		KeepInReady:        false,
		PrefetchCount:      1,
		ScaleUpThreshold:   1000,
		ScaleDownThreshold: 100,
		ScaleUpPercent:     0.2,
		ScaleDownPercent:   0.1,
		MaxRetryCount:      3, // We write to a dlq anyways, so we don't need to retry
		RetryDelay:         processing.ExponentialRetryDelay(time.Second),
	}, processInstanceStore)
}

// processInstanceStore handles instance store messages
func processInstanceStore(worker processing.WorkerInterface, message amqp.Delivery) error {
	msg, err := processing.ParseJSONUnretryable[messages.PGCRStoreMessage](worker, message.Body)
	if err != nil {
		return err
	}

	fields := map[string]any{
		logging.INSTANCE_ID: msg.Instance.InstanceId,
	}
	worker.Debug("PROCESSING_INSTANCE_STORE", fields)

	// Store the PGCR using the orchestrator
	_, _, err = instance_storage.StorePGCR(worker.Context(), &msg.Instance, &msg.PGCR)
	if err != nil {
		instance_storage.WriteMissedLog(msg.Instance.InstanceId)
		return nil
	}
	worker.Debug("INSTANCE_STORE_MESSAGE_PROCESSED", map[string]any{logging.INSTANCE_ID: msg.Instance.InstanceId})
	return nil
}
