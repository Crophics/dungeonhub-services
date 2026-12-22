package queueworkers

import (
	"context"
	"fmt"
	"time"

	"raidhub/lib/messaging/messages"
	"raidhub/lib/messaging/processing"
	"raidhub/lib/messaging/publishing"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/instance"
	"raidhub/lib/services/instance_storage"
	"raidhub/lib/services/pgcr_processing"
	"raidhub/lib/utils/logging"
	"raidhub/lib/web/zeus"

	amqp "github.com/rabbitmq/amqp091-go"
)

// PgcrCrawlTopic creates a new PGCR crawl topic
func PgcrCrawlTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:          routing.PGCRCrawl,
		MinWorkers:         1,
		MaxWorkers:         60, // history backfills queue thousands of runs per player
		DesiredWorkers:     30, // start near Zeus's stats budget instead of scaling up from 2 (+1 per 5-10 min)
		KeepInReady:        true,
		PrefetchCount:      1,
		ScaleUpThreshold:   100,
		ScaleDownThreshold: 10,
		ScaleUpPercent:     0.2,
		ScaleDownPercent:   0.1,
		BungieSystemDeps:   []string{"Destiny2"},
		MaxRetryCount:      20, // Critical - main functionality
		RetryDelay:         processing.ExponentialRetryDelay(time.Second),
	}, processPgcrCrawl)
}

// processPgcrCrawl handles PGCR crawl messages
// It fetches and processes PGCRs from the Bungie API, then stores them if they're raids
func processPgcrCrawl(worker processing.WorkerInterface, message amqp.Delivery) error {
	return handlePgcrCrawl(worker, message, worker.Context())
}

// PgcrCrawlPriorityTopic fetches the PGCRs found by priority history crawls (profiles just opened) through Zeus's
// realtime lane, ahead of the bulk pgcr_crawl backlog.
func PgcrCrawlPriorityTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:             routing.PGCRCrawlPriority,
		MinWorkers:            2,
		MaxWorkers:            30,
		DesiredWorkers:        10,
		KeepInReady:           true,
		PrefetchCount:         1,
		ScaleUpThreshold:      50,
		ScaleDownThreshold:    5,
		ScaleUpPercent:        0.5,
		ScaleDownPercent:      0.1,
		MinWorkersPerStep:     2,
		MaxWorkersPerStep:     10,
		ConsecutiveChecksUp:   1,
		ConsecutiveChecksDown: 3,
		ScaleCooldown:         30 * time.Second,
		BungieSystemDeps:      []string{"Destiny2"},
		MaxRetryCount:         20,
		RetryDelay:            processing.ExponentialRetryDelay(time.Second),
	}, processPgcrCrawlPriority)
}

func processPgcrCrawlPriority(worker processing.WorkerInterface, message amqp.Delivery) error {
	return handlePgcrCrawl(worker, message, zeus.WithPriority(worker.Context(), zeus.PriorityRealtime))
}

// transientPgcrError is a failed fetch that says nothing about the run itself, so the crawl must be retried.
type transientPgcrError struct {
	instanceId int64
	result     pgcr_processing.PGCRResult
}

func (e *transientPgcrError) Error() string {
	return fmt.Sprintf("pgcr %d not fetched (result %d), will retry", e.instanceId, e.result)
}

func handlePgcrCrawl(worker processing.WorkerInterface, message amqp.Delivery, ctx context.Context) error {
	instanceId, err := processing.ParseInt64(worker, message.Body)
	if err != nil {
		return err
	}

	fields := map[string]any{
		logging.INSTANCE_ID: instanceId,
	}

	worker.Debug("PGCR_CRAWL_STARTED", fields)

	// Check if instance already exists in database
	exists, err := instance.CheckExists(instanceId)
	if err != nil {
		worker.Error("FAILED_TO_CHECK_PGCR_EXISTENCE", err, fields)
		return err
	}

	if exists {
		worker.Debug("INSTANCE_ALREADY_EXISTS", map[string]any{logging.INSTANCE_ID: instanceId})
		return nil // Already stored, no need to fetch again
	}

	// Fetch and process the PGCR from Bungie API
	result, instance, pgcr := pgcr_processing.FetchAndProcessPGCR(ctx, instanceId, 0)

	switch result {
	case pgcr_processing.Success:
		// Successfully fetched and processed a raid PGCR - publish to storage queue
		storeMessage := messages.NewPGCRStoreMessage(instance, pgcr)
		if publishErr := publishing.PublishJSONMessage(worker.Context(), routing.InstanceStore, storeMessage); publishErr != nil {
			worker.Error("FAILED_TO_PUBLISH_PGCR_FOR_STORAGE", publishErr, map[string]any{
				logging.INSTANCE_ID: instanceId,
			})
			instance_storage.WriteMissedLog(instanceId)
			return publishErr
		}
		worker.Info("PGCR_CRAWL_SUCCESS", map[string]any{
			logging.INSTANCE_ID: instanceId,
			logging.STATUS:      "published_to_store",
		})
		return nil

	case pgcr_processing.NonRaid:
		// Not a raid - this is expected, just skip
		worker.Debug("PGCR_NOT_A_RAID", map[string]any{logging.INSTANCE_ID: instanceId})
		return nil

	case pgcr_processing.NotFound:
		// PGCR doesn't exist
		worker.Info("PGCR_NOT_FOUND", map[string]any{logging.INSTANCE_ID: instanceId})
		return nil

	case pgcr_processing.InsufficientPrivileges:
		// Blocked by Bungie - publish to retry queue
		if publishErr := publishing.PublishInt64Message(worker.Context(), routing.PGCRRetry, instanceId); publishErr != nil {
			worker.Error("FAILED_TO_PUBLISH_TO_RETRY_QUEUE", publishErr, map[string]any{
				logging.INSTANCE_ID: instanceId,
			})
			return publishErr
		}
		worker.Info("PGCR_PUBLISHED_TO_RETRY", map[string]any{logging.INSTANCE_ID: instanceId})
		return nil

	case pgcr_processing.SystemDisabled, pgcr_processing.RateLimited, pgcr_processing.ExternalError:
		// Nothing is known about the run yet (maintenance, throttling, timeout, Zeus or Hermes restarting).
		// Acking here would lose it, so return an error: the message goes back through the delayed exchange.
		return &transientPgcrError{instanceId: instanceId, result: result}

	case pgcr_processing.BadFormat:
		// Malformed - log but don't retry
		worker.Warn("PGCR_PROCESSING_ERROR", nil, map[string]any{
			logging.INSTANCE_ID: instanceId,
			"result":            result,
		})
		return nil

	default:
		worker.Error("UNKNOWN_PGCR_RESULT", nil, map[string]any{
			logging.INSTANCE_ID: instanceId,
			"result":            result,
		})
		return nil
	}
}
