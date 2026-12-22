package player

import (
	"errors"
	"testing"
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
