package cheat_detection

import (
	"time"
)

// Version ids (definitions.version_definition.id), see seeds/dungeons.json.
const (
	Any       = 0
	Standard  = 1
	Master    = 4
	Contest   = 32
	Explorer  = 64 // Rite of the Nine
	Eternity  = 65 // Rite of the Nine
	Ultimatum = 66 // Rite of the Nine
)

func stringOfVersion(version int) string {
	switch version {
	case Any:
		return "Any"
	case Standard:
		return "Standard"
	case Master:
		return "Master"
	case Contest:
		return "Contest"
	case Explorer:
		return "Explorer"
	case Eternity:
		return "Eternity"
	case Ultimatum:
		return "Ultimatum"
	default:
		return "Unknown"
	}
}

type DateRange struct {
	Start time.Time
	End   time.Time
}

type LowmanData struct {
	MinPlayers    int
	Range         []DateRange
	CheatedChance float64
	MinTime       time.Duration
}

type SpeedrunData struct {
	RecordTime time.Duration `json:"time"`
	RecordSet  time.Time     `json:"date"`
}

type ActivityHeuristic struct {
	ActivityId         int8
	ActivityBit        uint64
	ActivityName       string
	CheckpointName     string
	CheckpointLowman   map[int][]LowmanData
	FreshLowman        map[int][]LowmanData
	SpeedrunCurve      func(daysAfterRelease float64) float64
	MinFreshKills      int
	MinCheckpointKills int
}

// dungeonHeuristic is the shared 3-player baseline for every dungeon:
//   - no lowman rules: every dungeon can be cleared solo, so a low player count is never impossible by itself;
//   - no speedrun curve and no minimum kill counts: there is no dungeon record or kill-floor data yet.
//
// The activity-independent checks still apply (per-player kill, grenade, super, heavy-ammo and weapon-diversity
// rates, kill share, time dilation, two or more cheaters). Add per-dungeon LowmanData, SpeedrunCurve or kill
// floors here once they are measured from real data.
func dungeonHeuristic(activityID int8, bit uint64, name string) ActivityHeuristic {
	return ActivityHeuristic{
		ActivityId:     activityID,
		ActivityBit:    bit,
		ActivityName:   name,
		CheckpointName: name + " (checkpoint)",
	}
}

// dungeonHeuristics is keyed by definitions.activity_definition.id (seeds/dungeons.json).
var dungeonHeuristics = map[int]ActivityHeuristic{
	1:  dungeonHeuristic(1, ShatteredThrone, "The Shattered Throne"),
	2:  dungeonHeuristic(2, PitOfHeresy, "Pit of Heresy"),
	3:  dungeonHeuristic(3, Prophecy, "Prophecy"),
	4:  dungeonHeuristic(4, GraspOfAvarice, "Grasp of Avarice"),
	5:  dungeonHeuristic(5, Duality, "Duality"),
	6:  dungeonHeuristic(6, SpireOfTheWatcher, "Spire of the Watcher"),
	7:  dungeonHeuristic(7, GhostsOfTheDeep, "Ghosts of the Deep"),
	8:  dungeonHeuristic(8, WarlordsRuin, "Warlord's Ruin"),
	9:  dungeonHeuristic(9, VespersHost, "Vesper's Host"),
	10: dungeonHeuristic(10, SunderedDoctrine, "Sundered Doctrine"),
	11: dungeonHeuristic(11, Equilibrium, "Equilibrium"),
}
