package subscriptions

import "testing"

func TestSubscriptionRaidBitForActivityID(t *testing.T) {
	for id := int64(1); id <= 11; id++ { // the 11 seeded dungeons
		bit, ok := subscriptionRaidBitForActivityID(id)
		if !ok || bit != uint64(1)<<uint(id) {
			t.Errorf("dungeon %d: bit=%d ok=%v", id, bit, ok)
		}
	}
	for _, id := range []int64{0, 33, 101, 102} {
		if bit, ok := subscriptionRaidBitForActivityID(id); ok || bit != 0 {
			t.Errorf("id %d should have no bit, got %d", id, bit)
		}
	}
}
