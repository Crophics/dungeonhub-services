package main

import (
	"context"
	"math"
	"net/http"
	"slices"
	"sync"

	"golang.org/x/time/rate"

	"raidhub/lib/web/zeus"
)

// takePriority returns the request's priority class and removes the header so it never reaches Bungie.
func takePriority(r *http.Request) string {
	value := r.Header.Get(zeus.PriorityHeader)
	r.Header.Del(zeus.PriorityHeader)
	if slices.Contains(zeus.Priorities, value) {
		return value
	}
	return zeus.PriorityBulk
}

// newBulkLimiter caps bulk traffic to one Bungie host per IP at rps; nil (no cap) when rps <= 0.
func newBulkLimiter(rps float64) *rate.Limiter {
	if rps <= 0 {
		return nil
	}
	return rate.NewLimiter(rate.Limit(rps), int(math.Max(1, math.Ceil(rps))))
}

// laneLimiter hands out one IP's request budget by strict priority: every token goes to the highest class with a
// request waiting, first come first served within a class.
type laneLimiter struct {
	limiter *rate.Limiter
	mu      sync.Mutex
	waiting [][]*laneRequest // by index in zeus.Priorities
	wake    chan struct{}
}

type laneRequest struct {
	granted chan struct{}
}

func newLaneLimiter(limit rate.Limit, burst int) *laneLimiter {
	l := &laneLimiter{
		limiter: rate.NewLimiter(limit, burst),
		waiting: make([][]*laneRequest, len(zeus.Priorities)),
		wake:    make(chan struct{}, 1),
	}
	go l.run()
	return l
}

func (l *laneLimiter) run() {
	for range l.wake {
		for l.hasWaiting() {
			// Take the token first and choose afterwards, so a live request that arrives meanwhile goes first
			_ = l.limiter.Wait(context.Background())
			for !l.grantNext() {
				// Everyone gave up while the token was on its way: keep it for the next request
				<-l.wake
			}
		}
	}
}

func (l *laneLimiter) hasWaiting() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	return slices.ContainsFunc(l.waiting, func(lane []*laneRequest) bool { return len(lane) > 0 })
}

func (l *laneLimiter) grantNext() bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	for i, lane := range l.waiting {
		if len(lane) > 0 {
			close(lane[0].granted)
			l.waiting[i] = lane[1:]
			return true
		}
	}
	return false
}

// Wait blocks until the request may be sent or ctx is done.
func (l *laneLimiter) Wait(ctx context.Context, priority string) error {
	lane := slices.Index(zeus.Priorities, priority)
	if lane < 0 {
		lane = len(zeus.Priorities) - 1
	}
	request := &laneRequest{granted: make(chan struct{})}
	l.mu.Lock()
	l.waiting[lane] = append(l.waiting[lane], request)
	l.mu.Unlock()
	select {
	case l.wake <- struct{}{}:
	default:
	}

	select {
	case <-request.granted:
		return nil
	case <-ctx.Done():
		l.mu.Lock()
		defer l.mu.Unlock()
		if i := slices.Index(l.waiting[lane], request); i >= 0 {
			l.waiting[lane] = slices.Delete(l.waiting[lane], i, i+1)
			return ctx.Err()
		}
		return nil // granted at the same moment
	}
}

// waitLimiters admits a request. Bulk requests pass the bulk cap first, then everyone shares the per-IP budget by
// priority.
func waitLimiters(ctx context.Context, priority string, bulk *rate.Limiter, shared *laneLimiter) error {
	if priority == zeus.PriorityBulk && bulk != nil {
		if err := bulk.Wait(ctx); err != nil {
			return err
		}
	}
	if shared != nil {
		return shared.Wait(ctx, priority)
	}
	return nil
}
