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
	if got := takePriority(r); got != zeus.PriorityRealtime {
		t.Fatalf("priority = %q, want realtime", got)
	}
	if r.Header.Get(zeus.PriorityHeader) != "" {
		t.Fatal("priority header must not be forwarded to Bungie")
	}

	r2, _ := http.NewRequest(http.MethodGet, "http://zeus/", nil)
	r2.Header.Set(zeus.PriorityHeader, "something-else")
	if got := takePriority(r2); got != zeus.PriorityBulk {
		t.Fatalf("unknown priority = %q, want bulk", got)
	}
}

func TestBulkCapDoesNotDelayRealtime(t *testing.T) {
	// A bulk limiter with no budget left: bulk requests would wait ~10s, realtime ones must not.
	bulk := rate.NewLimiter(rate.Limit(0.1), 1)
	bulk.Allow() // spend the only token
	shared := newLaneLimiter(rate.Inf, 1)

	ctx, cancel := context.WithTimeout(context.Background(), 200*time.Millisecond)
	defer cancel()

	if err := waitLimiters(ctx, zeus.PriorityRealtime, bulk, shared); err != nil {
		t.Fatalf("realtime request waited on the bulk cap: %v", err)
	}
	if err := waitLimiters(ctx, zeus.PriorityBulk, bulk, shared); err == nil {
		t.Fatal("bulk request passed an exhausted bulk cap")
	}
}

func TestNoBulkCapByDefault(t *testing.T) {
	if newBulkLimiter(0) != nil {
		t.Fatal("--bulk-stats-rps 0 must keep the previous behaviour (no cap)")
	}
	if l := newBulkLimiter(22); l == nil || l.Limit() != 22 || l.Burst() != 22 {
		t.Fatalf("limiter = %+v, want 22/s burst 22", l)
	}
}

func TestLaneLimiterServesHighestPriorityFirst(t *testing.T) {
	l := newLaneLimiter(rate.Every(20*time.Millisecond), 1)
	if err := l.Wait(context.Background(), zeus.PriorityBulk); err != nil { // spend the burst
		t.Fatal(err)
	}
	order := make(chan string, 9)
	for _, p := range []string{zeus.PriorityBulk, zeus.PrioritySearch, zeus.PriorityRealtime} {
		for range 3 {
			go func() {
				if l.Wait(context.Background(), p) == nil {
					order <- p
				}
			}()
		}
	}
	got := []string{}
	for range 9 {
		got = append(got, <-order)
	}
	// The first token may be granted before every goroutine queued, so check the rest
	for i := 2; i < len(got); i++ {
		if got[i] != zeus.PriorityBulk && got[i-1] == zeus.PriorityBulk {
			t.Fatalf("a bulk request went before a waiting %s request: %v", got[i], got)
		}
	}
	if got[8] != zeus.PriorityBulk {
		t.Fatalf("bulk must be served last: %v", got)
	}
}

func TestLaneLimiterCanceledRequestLeavesTheLine(t *testing.T) {
	l := newLaneLimiter(rate.Every(50*time.Millisecond), 1)
	_ = l.Wait(context.Background(), zeus.PriorityBulk)
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Millisecond)
	defer cancel()
	if l.Wait(ctx, zeus.PrioritySearch) == nil {
		t.Fatal("expected the request to give up")
	}
	ctx2, cancel2 := context.WithTimeout(context.Background(), time.Second)
	defer cancel2()
	if err := l.Wait(ctx2, zeus.PriorityBulk); err != nil {
		t.Fatalf("the next request must still be served: %v", err)
	}
}
