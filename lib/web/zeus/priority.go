// Package zeus holds the contract between Bungie API clients and the Zeus proxy.
package zeus

import "context"

// PriorityHeader marks a request's class for Zeus's stats.bungie.net rate limiting. Zeus strips it before
// forwarding to Bungie.
const PriorityHeader = "X-Zeus-Priority"

// PriorityRealtime marks latency-sensitive traffic: Atlas's live PGCR crawling and on-demand profile lookups.
// Requests without it are bulk (history backfills, refreshes, retries, tools), which Zeus can cap with
// --bulk-stats-rps and --bulk-www-rps so realtime traffic keeps the rest of the per-IP budget.
const PriorityRealtime = "realtime"

// IsRealtime reports whether a header value marks realtime traffic.
func IsRealtime(value string) bool {
	return value == PriorityRealtime
}

type priorityKey struct{}

// WithPriority marks every Bungie request made with ctx (or a context derived from it) with priority, overriding
// the client's process-wide priority.
func WithPriority(ctx context.Context, priority string) context.Context {
	return context.WithValue(ctx, priorityKey{}, priority)
}

// PriorityFrom returns the priority set by WithPriority, or "" if none.
func PriorityFrom(ctx context.Context) string {
	p, _ := ctx.Value(priorityKey{}).(string)
	return p
}
