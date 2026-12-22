package main

import (
	"context"
	"net/http"
	"testing"
	"time"

	"golang.org/x/time/rate"

	"raidhub/lib/web/zeus"
)

func TestTakePriorityClassifiesAndStripsHeader(t *testing.T) {
	r, _ := http.NewRequest(http.MethodGet, "http://zeus/Platform/Destiny2/Stats/PostGameCarnageReport/1/", nil)
	r.Header.Set(zeus.PriorityHeader, zeus.PriorityRealtime)
	if got := takePriority(r); got != priorityRealtime {
		t.Fatalf("priority = %q, want realtime", got)
	}
	if r.Header.Get(zeus.PriorityHeader) != "" {
		t.Fatal("priority header must not be forwarded to Bungie")
	}

	r2, _ := http.NewRequest(http.MethodGet, "http://zeus/", nil)
	r2.Header.Set(zeus.PriorityHeader, "something-else")
	if got := takePriority(r2); got != priorityBulk {
		t.Fatalf("unknown priority = %q, want bulk", got)
	}
}

func TestBulkCapDoesNotDelayRealtime(t *testing.T) {
	// A bulk limiter with no budget left: bulk requests would wait ~10s, realtime ones must not.
	bulk := rate.NewLimiter(rate.Limit(0.1), 1)
	bulk.Allow() // spend the only token
	shared := rate.NewLimiter(rate.Inf, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	if err := waitStatsLimiters(ctx, priorityRealtime, bulk, shared); err != nil {
		t.Fatalf("realtime request waited on the bulk cap: %v", err)
	}
	if err := waitStatsLimiters(ctx, priorityBulk, bulk, shared); err == nil {
		t.Fatal("bulk request passed an exhausted bulk cap")
	}
}

func TestNoBulkCapByDefault(t *testing.T) {
	if newBulkStatsLimiter(0) != nil {
		t.Fatal("--bulk-stats-rps 0 must keep the previous behaviour (no cap)")
	}
	if l := newBulkStatsLimiter(22); l == nil || l.Limit() != 22 || l.Burst() != 22 {
		t.Fatalf("limiter = %+v, want 22/s burst 22", l)
	}
}
