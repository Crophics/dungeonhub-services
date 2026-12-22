package cheat_detection

import "testing"

// The reason bits are persisted, so their positions must not move.
func TestBitLayout(t *testing.T) {
	dungeonBits := []uint64{ShatteredThrone, PitOfHeresy, Prophecy, GraspOfAvarice, Duality, SpireOfTheWatcher,
		GhostsOfTheDeep, WarlordsRuin, VespersHost, SunderedDoctrine, Equilibrium}
	for i, bit := range dungeonBits {
		id := i + 1
		if bit != uint64(1)<<uint(id) {
			t.Errorf("dungeon %d bit = %d, want 1<<%d", id, bit, id)
		}
		if h := dungeonHeuristics[id]; h.ActivityBit != bit || int(h.ActivityId) != id {
			t.Errorf("dungeon %d heuristic: id=%d bit=%d", id, h.ActivityId, h.ActivityBit)
		}
	}
	if Dungeon32 != uint64(1)<<32 || Bit33 != uint64(1)<<33 || Bit45 != uint64(1)<<45 {
		t.Error("reserved bits moved")
	}
	if RestrictedPGCR != uint64(1)<<46 || TooFewPlayersFresh != uint64(1)<<62 {
		t.Errorf("flag bits moved: RestrictedPGCR=1<<%d", bitIndex(RestrictedPGCR))
	}
	if len(dungeonHeuristics) != 11 {
		t.Errorf("want 11 dungeon heuristics, got %d", len(dungeonHeuristics))
	}
}

func bitIndex(v uint64) int {
	for i := 0; i < 64; i++ {
		if v == uint64(1)<<uint(i) {
			return i
		}
	}
	return -1
}
