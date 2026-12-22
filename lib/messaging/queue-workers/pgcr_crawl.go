package queueworkers

import (
	"context"
	"fmt"
	"sync/atomic"
	"time"

	"raidhub/lib/messaging/messages"
	"raidhub/lib/messaging/processing"
	"raidhub/lib/messaging/publishing"
	"raidhub/lib/messaging/rabbit"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/instance"
	"raidhub/lib/services/instance_storage"
	"raidhub/lib/services/pgcr_processing"
	"raidhub/lib/services/profile_load"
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
	return backfillPgcr(worker, message, routing.PGCRCrawl, func() bool { return profile_load.Active() || rankedBacklog.Load() })
}

// PgcrCrawlRankedTopic fetches background history runs their player finished, newest first.
func PgcrCrawlRankedTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:        routing.PGCRCrawlRanked,
		MaxPriority:      routing.PGCRCrawlRankedMaxPriority,
		MinWorkers:       60,
		MaxWorkers:       60,
		DesiredWorkers:   60,
		KeepInReady:      true,
		PrefetchCount:    1,
		BungieSystemDeps: []string{"Destiny2"},
		MaxRetryCount:    20,
		RetryDelay:       processing.ExponentialRetryDelay(time.Second),
	}, processPgcrCrawlRanked)
}

func processPgcrCrawlRanked(worker processing.WorkerInterface, message amqp.Delivery) error {
	return backfillPgcr(worker, message, routing.PGCRCrawlRanked, profile_load.Active)
}

// rankedBacklog is whether pgcr_crawl_ranked has messages waiting.
var rankedBacklog atomic.Bool

// WatchRankedBacklog keeps rankedBacklog current until ctx is done.
func WatchRankedBacklog(ctx context.Context) {
	tick := time.NewTicker(5 * time.Second)
	defer tick.Stop()
	var ch *amqp.Channel
	for {
		if ch == nil || ch.IsClosed() {
			ch, _ = rabbit.Conn.Channel()
		}
		if ch != nil {
			if q, err := ch.QueueDeclarePassive(routing.PGCRCrawlRanked, true, false, false, false, nil); err == nil {
				rankedBacklog.Store(q.Messages > 0)
			}
		}
		select {
		case <-ctx.Done():
			return
		case <-tick.C:
		}
	}
}

const (
	// backfillPatience stays below RabbitMQ's 30 minute limit for holding a message
	backfillPatience = 20 * time.Minute
	backfillCheck    = 500 * time.Millisecond
)

// backfillPgcr handles a background run once nothing more important is waiting. The run is held here rather than
// at Zeus, where it would time out and use up its retries. After backfillPatience it goes to the back of its
// queue: postponed, never dropped.
func backfillPgcr(worker processing.WorkerInterface, message amqp.Delivery, queue string, mustWait func() bool) error {
	since := time.Now()
	for mustWait() {
		select {
		case <-worker.Context().Done():
			return context.Cause(worker.Context())
		case <-time.After(backfillCheck):
		}
		if time.Since(since) > backfillPatience {
			instanceId, err := processing.ParseInt64(worker, message.Body)
			if err != nil {
				return err
			}
			return publishing.PublishInt64MessageWithPriority(worker.Context(), queue, instanceId, message.Priority)
		}
	}
	_, err := handlePgcrCrawl(worker, message, worker.Context())
	return err
}

// PgcrCrawlPriorityTopic fetches the runs of opened profiles, ahead of the background history.
// lib/services/profile_load keeps its queue short and shares it between the profiles.
func PgcrCrawlPriorityTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName: routing.PGCRCrawlPriority,
		// Always all of them: scaling reacts after minutes, a profile loads in seconds
		MinWorkers:       50,
		MaxWorkers:       50,
		DesiredWorkers:   50,
		KeepInReady:      true,
		PrefetchCount:    1,
		BungieSystemDeps: []string{"Destiny2"},
		MaxRetryCount:    20,
		RetryDelay:       processing.ExponentialRetryDelay(time.Second),
	}, processPgcrCrawlPriority)
}

func processPgcrCrawlPriority(worker processing.WorkerInterface, message amqp.Delivery) error {
	outcome, err := handlePgcrCrawl(worker, message, zeus.WithPriority(worker.Context(), zeus.PrioritySearch))
	if err != nil {
		return err
	}
	instanceId, err := processing.ParseInt64(worker, message.Body)
	if err != nil {
		return err
	}
	if outcome != alreadyStored {
		profile_load.CountFetch()
	}
	if outcome == notStorable {
		return profile_load.Discard(instanceId)
	}
	return profile_load.MarkFetched(instanceId)
}

// crawlOutcome is what became of a run whose crawl ended without an error.
type crawlOutcome int

const (
	alreadyStored crawlOutcome = iota // stored, or dropped on purpose, before this crawl
	sentToStorage
	notStorable // not a dungeon, not found, malformed, or blocked by Bungie for now
)

// transientPgcrError is a failed fetch that says nothing about the run itself, so the crawl must be retried.
type transientPgcrError struct {
	instanceId int64
	result     pgcr_processing.PGCRResult
}

func (e *transientPgcrError) Error() string {
	return fmt.Sprintf("pgcr %d not fetched (result %d), will retry", e.instanceId, e.result)
}

func handlePgcrCrawl(worker processing.WorkerInterface, message amqp.Delivery, ctx context.Context) (crawlOutcome, error) {
	instanceId, err := processing.ParseInt64(worker, message.Body)
	if err != nil {
		return notStorable, err
	}

	fields := map[string]any{
		logging.INSTANCE_ID: instanceId,
	}

	worker.Debug("PGCR_CRAWL_STARTED", fields)

	// Check if instance already exists in database
	exists, err := instance.CheckExists(instanceId)
	if err != nil {
		worker.Error("FAILED_TO_CHECK_PGCR_EXISTENCE", err, fields)
		return notStorable, err
	}

	if exists {
		worker.Debug("INSTANCE_ALREADY_EXISTS", map[string]any{logging.INSTANCE_ID: instanceId})
		return alreadyStored, nil // no need to fetch again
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
			return notStorable, publishErr
		}
		worker.Info("PGCR_CRAWL_SUCCESS", map[string]any{
			logging.INSTANCE_ID: instanceId,
			logging.STATUS:      "published_to_store",
		})
		return sentToStorage, nil

	case pgcr_processing.NonRaid:
		// Not a raid - this is expected, just skip
		worker.Debug("PGCR_NOT_A_RAID", map[string]any{logging.INSTANCE_ID: instanceId})
		return notStorable, nil

	case pgcr_processing.NotFound:
		// PGCR doesn't exist
		worker.Info("PGCR_NOT_FOUND", map[string]any{logging.INSTANCE_ID: instanceId})
		return notStorable, nil

	case pgcr_processing.InsufficientPrivileges:
		// Blocked by Bungie - publish to retry queue
		if publishErr := publishing.PublishInt64Message(worker.Context(), routing.PGCRRetry, instanceId); publishErr != nil {
			worker.Error("FAILED_TO_PUBLISH_TO_RETRY_QUEUE", publishErr, map[string]any{
				logging.INSTANCE_ID: instanceId,
			})
			return notStorable, publishErr
		}
		worker.Info("PGCR_PUBLISHED_TO_RETRY", map[string]any{logging.INSTANCE_ID: instanceId})
		return notStorable, nil

	case pgcr_processing.SystemDisabled, pgcr_processing.RateLimited, pgcr_processing.ExternalError:
		// Nothing is known about the run yet (maintenance, throttling, timeout, Zeus or Hermes restarting).
		// Acking here would lose it, so return an error: the message goes back through the delayed exchange.
		return notStorable, &transientPgcrError{instanceId: instanceId, result: result}

	case pgcr_processing.BadFormat:
		// Malformed - log but don't retry
		worker.Warn("PGCR_PROCESSING_ERROR", nil, map[string]any{
			logging.INSTANCE_ID: instanceId,
			"result":            result,
		})
		return notStorable, nil

	default:
		worker.Error("UNKNOWN_PGCR_RESULT", nil, map[string]any{
			logging.INSTANCE_ID: instanceId,
			"result":            result,
		})
		return notStorable, nil
	}
}
