package routing

// Queue routing constants for all async processing
const (
	// Player data processing queues
	PlayerCrawl = "player_crawl"
	// On-demand profile lookups from the API, kept apart from the bulk refreshes instance storage queues on
	// player_crawl so a lookup never waits behind a backfill.
	PlayerCrawlPriority = "player_crawl_priority"
	ActivityCrawl       = "activity_history_crawl"
	// Players whose profile somebody has open (API). Their history is read once and loaded ahead of everything but
	// live runs (lib/services/profile_load).
	ActivityCrawlPriority = "activity_history_crawl_priority"
	CharacterFill         = "character_fill"
	ClanCrawl             = "clan_crawl"

	// PGCR processing queues
	PGCRRetry = "pgcr_blocked_retry"
	PGCRCrawl = "pgcr_crawl"
	// Runs of opened profiles, fed a few at a time by lib/services/profile_load.
	PGCRCrawlPriority = "pgcr_crawl_priority"
	// Background history runs their player finished, newest first (message priority). pgcr_crawl, which holds
	// unfinished runs and everything queued before this queue existed, waits until this one is empty.
	PGCRCrawlRanked            = "pgcr_crawl_ranked"
	PGCRCrawlRankedMaxPriority = 9

	// Instance data processing queues
	InstanceStore      = "instance_store"
	InstanceCheatCheck = "instance_cheat_check"

	// Subscription pipeline (order: refresh -> match -> delivery). See lib/services/subscriptions/README.md.
	InstanceParticipantRefresh = "instance_participant_refresh"
	SubscriptionMatch          = "subscription_match"
	SubscriptionDelivery       = "subscription_delivery"
)
