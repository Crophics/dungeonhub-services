package queueworkers

import (
	"time"

	"raidhub/lib/messaging/processing"
	"raidhub/lib/messaging/routing"
	"raidhub/lib/services/player"
	"raidhub/lib/utils/logging"
	"raidhub/lib/web/zeus"

	amqp "github.com/rabbitmq/amqp091-go"
)

// ActivityHistoryTopic creates a new activity history topic
func ActivityHistoryTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:          routing.ActivityCrawl,
		MinWorkers:         1,
		MaxWorkers:         10, // see player_crawl: bulk www workers share one capped lane
		DesiredWorkers:     3,
		KeepInReady:        true,
		PrefetchCount:      1,
		ScaleUpThreshold:   100,
		ScaleDownThreshold: 10,
		ScaleUpPercent:     0.2,
		ScaleDownPercent:   0.1,
		BungieSystemDeps:   []string{"Destiny2", "Activities", "D2Profiles"},
		MaxRetryCount:      0,
		RetryDelay:         processing.ExponentialRetryDelay(time.Second),
	}, processActivityHistory)
}

// ActivityHistoryPriorityTopic crawls the history of players whose profile was just opened (API). Every Bungie
// request uses Zeus's realtime lane and the runs found go to pgcr_crawl_priority.
func ActivityHistoryPriorityTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:             routing.ActivityCrawlPriority,
		MinWorkers:            2,
		MaxWorkers:            8,
		DesiredWorkers:        3,
		KeepInReady:           true,
		PrefetchCount:         1,
		ScaleUpThreshold:      10,
		ScaleDownThreshold:    2,
		ScaleUpPercent:        0.5,
		ScaleDownPercent:      0.1,
		MinWorkersPerStep:     1,
		MaxWorkersPerStep:     4,
		ConsecutiveChecksUp:   1,
		ConsecutiveChecksDown: 3,
		ScaleCooldown:         30 * time.Second,
		BungieSystemDeps:      []string{"Destiny2", "Activities"},
		MaxRetryCount:         3,
		RetryDelay:            processing.ExponentialRetryDelay(5 * time.Second),
	}, processActivityHistoryPriority)
}

func processActivityHistoryPriority(worker processing.WorkerInterface, message amqp.Delivery) error {
	membershipId, err := processing.ParseInt64(worker, message.Body)
	if err != nil {
		return err
	}
	ctx := zeus.WithPriority(worker.Context(), zeus.PriorityRealtime)
	if err := player.UpdateActivityHistoryPriority(ctx, membershipId); err != nil {
		worker.Error("PRIORITY_ACTIVITY_HISTORY_PROCESSING_ERROR", err, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return err
	}
	return nil
}

// processActivityHistory handles activity history messages
func processActivityHistory(worker processing.WorkerInterface, message amqp.Delivery) error {
	membershipId, err := processing.ParseInt64(worker, message.Body)
	if err != nil {
		return err
	}
	fields := map[string]any{
		logging.MEMBERSHIP_ID: membershipId,
	}
	worker.Debug("PROCESSING_ACTIVITY_HISTORY", fields)

	// Call player activity history logic
	err = player.UpdateActivityHistory(worker.Context(), membershipId)

	if err != nil {
		worker.Error("ACTIVITY_HISTORY_PROCESSING_ERROR", err, map[string]any{
			logging.MEMBERSHIP_ID: membershipId,
		})
		return err
	}

	return nil
}
