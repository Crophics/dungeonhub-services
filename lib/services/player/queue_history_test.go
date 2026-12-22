package player

import (
	"errors"
	"testing"

	"raidhub/lib/messaging/routing"
)

func TestQueueHistoryInstancesPublishesEachDistinctId(t *testing.T) {
	ids := make(chan int64, 5)
	for _, id := range []int64{11, 12, 11, 13, 12} {
		ids <- id
	}
	close(ids)

	var published []int64
	count, failed := queueHistoryInstances(ids, func(id int64) error {
		published = append(published, id)
		return nil
	})

	if count != 5 || failed != 0 {
		t.Fatalf("count=%d failed=%d, want 5 and 0", count, failed)
	}
	if want := []int64{11, 12, 13}; len(published) != len(want) || published[0] != 11 || published[1] != 12 || published[2] != 13 {
		t.Fatalf("published %v, want %v", published, want)
	}
}

func TestQueueHistoryInstancesCountsFailuresAndKeepsDraining(t *testing.T) {
	ids := make(chan int64, 3)
	ids <- 1
	ids <- 2
	ids <- 3
	close(ids)

	calls := 0
	count, failed := queueHistoryInstances(ids, func(id int64) error {
		calls++
		if id == 2 {
			return errors.New("broker down")
		}
		return nil
	})

	if count != 3 || failed != 1 || calls != 3 {
		t.Fatalf("count=%d failed=%d calls=%d, want 3, 1 and 3", count, failed, calls)
	}
}

func TestPgcrQueueForCapsPriorityRuns(t *testing.T) {
	if q := pgcrQueueFor(0, routing.PGCRCrawlPriority, 500); q != routing.PGCRCrawlPriority {
		t.Fatalf("first run went to %s", q)
	}
	if q := pgcrQueueFor(499, routing.PGCRCrawlPriority, 500); q != routing.PGCRCrawlPriority {
		t.Fatalf("500th run went to %s", q)
	}
	if q := pgcrQueueFor(500, routing.PGCRCrawlPriority, 500); q != routing.PGCRCrawl {
		t.Fatalf("501st run went to %s, want bulk", q)
	}
	if q := pgcrQueueFor(100000, routing.PGCRCrawl, 0); q != routing.PGCRCrawl {
		t.Fatalf("uncapped bulk run went to %s", q)
	}
}
