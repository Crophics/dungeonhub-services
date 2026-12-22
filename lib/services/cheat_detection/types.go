package cheat_detection

import "time"

// Cheat-check reason bits, persisted in flagging.*.cheat_check_bitmask and mirrored by the API's InstanceStanding.
// Bits 1-32 identify the activity: bit n = definitions.activity_definition.id n (the 11 dungeons, then unused slots).
// Bits 33-45 are reserved (they held RaidHub's Pantheon bits). Flags from RestrictedPGCR (bit 46) on keep their
// RaidHub positions. Changing this layout requires bumping CheatCheckVersion.
const (
	Manual uint64 = 1 << iota
	ShatteredThrone
	PitOfHeresy
	Prophecy
	GraspOfAvarice
	Duality
	SpireOfTheWatcher
	GhostsOfTheDeep
	WarlordsRuin
	VespersHost
	SunderedDoctrine
	Equilibrium
	Dungeon12
	Dungeon13
	Dungeon14
	Dungeon15
	Dungeon16
	Dungeon17
	Dungeon18
	Dungeon19
	Dungeon20
	Dungeon21
	Dungeon22
	Dungeon23
	Dungeon24
	Dungeon25
	Dungeon26
	Dungeon27
	Dungeon28
	Dungeon29
	Dungeon30
	Dungeon31
	Dungeon32
	Bit33
	Bit34
	Bit35
	Bit36
	Bit37
	Bit38
	Bit39
	Bit40
	Bit41
	Bit42
	Bit43
	Bit44
	Bit45
	RestrictedPGCR
	PlayerHeavyAmmoKills
	FastLowmanCheckpoint
	UnlikelyLowman
	PlayerKillsShare
	TimeDilation
	FirstClear
	Solo
	TotalInstanceKills
	TwoPlusCheaters
	PlayerTotalKills
	PlayerWeaponDiversity
	PlayerSuperKills
	PlayerGrenadeKills
	TooFast
	TooFewPlayersCheckpoint
	TooFewPlayersFresh
)

type ResultTuple struct {
	MembershipId int64
	Probability  float64
	Explanation  string
	Reason       uint64
}

type Instance struct {
	InstanceId       int64     `json:"instanceId"`
	Activity         int       `json:"activity"`
	Version          int       `json:"version"`
	ActivityPath     string    `json:"activityPath"`
	VersionPath      string    `json:"versionPath"`
	IsDungeon        bool      `json:"isDungeon"`
	Completed        bool      `json:"completed"`
	Flawless         *bool     `json:"flawless"`
	Fresh            *bool     `json:"fresh"`
	PlayerCount      int       `json:"playerCount"`
	DateStarted      time.Time `json:"dateStarted"`
	DateCompleted    time.Time `json:"dateCompleted"`
	DaysAfterRelease float64   `json:"daysAfterRelease"`
	Season           int       `json:"season"`
	DurationSeconds  int       `json:"duration"`
	MembershipType   int       `json:"membershipType"`
	Score            int       `json:"score"`
	SkullHashes      []int64   `json:"skullHashes"`
	Players          []Player  `json:"players"`
}

type Player struct {
	MembershipId      int64       `json:"membershipId"`
	Finished          bool        `json:"finished"`
	TimePlayedSeconds int         `json:"timePlayedSeconds"`
	IsFirstClear      bool        `json:"isFirstClear"`
	Sherpas           int         `json:"sherpas"`
	Characters        []Character `json:"characters"`
}

type Character struct {
	CharacterId       int64    `json:"characterId"`
	Class             *uint32  `json:"classHash"`
	EmblemHash        *uint32  `json:"emblemHash"`
	Completed         bool     `json:"completed"`
	Score             int      `json:"score"`
	Kills             int      `json:"kills"`
	Deaths            int      `json:"deaths"`
	Assists           int      `json:"assists"`
	PrecisionKills    int      `json:"precisionKills"`
	SuperKills        int      `json:"superKills"`
	GrenadeKills      int      `json:"grenadeKills"`
	MeleeKills        int      `json:"meleeKills"`
	StartSeconds      int      `json:"startSeconds"`
	TimePlayedSeconds int      `json:"timePlayedSeconds"`
	Weapons           []Weapon `json:"weapons"`
}

type Weapon struct {
	Kills          int    `json:"kills"`
	PrecisionKills int    `json:"precisionKills"`
	Name           string `json:"name"`
	WeaponType     string `json:"weaponType"`
	AmmoType       string `json:"ammoType"`
	Slot           string `json:"slot"`
	Element        string `json:"element"`
}

type PlayerInstanceFlagStats struct {
	MembershipId int64 `db:"membership_id"`
	FlaggedCount int   `db:"flagged_count"`
	FlagsA       int   `db:"flags_type_a"`
	FlagsB       int   `db:"flags_type_b"`
	FlagsC       int   `db:"flags_type_c"`
	FlagsD       int   `db:"flags_type_d"`
}
