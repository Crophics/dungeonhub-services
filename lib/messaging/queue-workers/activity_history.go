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

// ActivityHistoryPriorityTopic serves the profiles people have open (API). The API repeats a player while their
// profile stays open; only the first message reads the history, the rest just record that somebody is watching.
func ActivityHistoryPriorityTopic() processing.Topic {
	return processing.NewTopic(processing.TopicConfig{
		QueueName:        routing.ActivityCrawlPriority,
		MinWorkers:       8,
		MaxWorkers:       8,
		DesiredWorkers:   8,
		KeepInReady:      true,
		PrefetchCount:    1,
		BungieSystemDeps: []string{"Destiny2", "Activities"},
		MaxRetryCount:    3,
		RetryDelay:       processing.ExponentialRetryDelay(5 * time.Second),
	}, processActivityHistoryPriority)
}

func processActivityHistoryPriority(worker processing.WorkerInterface, message amqp.Delivery) error {
	membershipId, err := processing.ParseInt64(worker, message.Body)
	if err != nil {
		return err
	}
	ctx := zeus.WithPriority(worker.Context(), zeus.PrioritySearch)
	if err := player.LoadOpenedProfile(ctx, membershipId); err != nil {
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
