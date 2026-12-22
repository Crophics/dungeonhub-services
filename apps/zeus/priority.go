package main

import (
	"context"
	"math"
	"net/http"

	"golang.org/x/time/rate"

	"raidhub/lib/web/zeus"
)

const (
	priorityRealtime = "realtime"
	priorityBulk     = "bulk"
)

// takePriority returns the request's priority class and removes the header so it never reaches Bungie.
func takePriority(r *http.Request) string {
	value := r.Header.Get(zeus.PriorityHeader)
	r.Header.Del(zeus.PriorityHeader)
	if zeus.IsRealtime(value) {
		return priorityRealtime
	}
	return priorityBulk
}

// newBulkStatsLimiter caps bulk stats.bungie.net traffic per IP at rps; nil (no cap) when rps <= 0.
func newBulkStatsLimiter(rps float64) *rate.Limiter {
	if rps <= 0 {
		return nil
	}
	return rate.NewLimiter(rate.Limit(rps), int(math.Max(1, math.Ceil(rps))))
}

// waitStatsLimiters admits a stats request. Bulk requests pass the bulk cap first and then the shared per-IP
// limiter; realtime requests only the shared one, so they keep at least (shared - bulk) of the budget.
func waitStatsLimiters(ctx context.Context, priority string, bulk, shared *rate.Limiter) error {
	if priority != priorityRealtime && bulk != nil {
		if err := bulk.Wait(ctx); err != nil {
			return err
		}
	}
	if shared != nil {
		return shared.Wait(ctx)
	}
	return nil
}
