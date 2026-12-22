// Package zeus holds the contract between Bungie API clients and the Zeus proxy.
package zeus

// PriorityHeader marks a request's class for Zeus's stats.bungie.net rate limiting. Zeus strips it before
// forwarding to Bungie.
const PriorityHeader = "X-Zeus-Priority"

// PriorityRealtime is used by Atlas for live PGCR crawling. Requests without it are bulk traffic (history
// backfills, retries, tools), which Zeus can cap with --bulk-stats-rps so realtime crawling keeps the rest of
// the per-IP budget.
const PriorityRealtime = "realtime"

// IsRealtime reports whether a header value marks realtime traffic.
func IsRealtime(value string) bool {
	return value == PriorityRealtime
}
