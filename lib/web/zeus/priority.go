// Package zeus holds the contract between Bungie API clients and the Zeus proxy.
package zeus

import "context"

// PriorityHeader marks a request's class for Zeus's rate limiting. Zeus strips it before forwarding to Bungie.
const PriorityHeader = "X-Zeus-Priority"

// Priority classes, highest first. When requests wait for the per-IP budget, Zeus always serves the highest class
// that has one waiting, so a lower class only gets what the classes above it leave.
const (
	// PriorityRealtime marks Atlas's live PGCR crawling (and the tiny availability check).
	PriorityRealtime = "realtime"
	// PrioritySearch marks work for a profile somebody just opened.
	PrioritySearch = "search"
	// PriorityRefresh marks scheduled jobs that must finish in reasonable time, such as the weekly clan crawl.
	PriorityRefresh = "refresh"
	// PriorityBulk is every request without a known class: history backfills, refreshes, retries and tools.
	// Zeus can also cap it with --bulk-stats-rps and --bulk-www-rps.
	PriorityBulk = "bulk"
)

// Priorities lists the classes, highest first.
var Priorities = []string{PriorityRealtime, PrioritySearch, PriorityRefresh, PriorityBulk}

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
