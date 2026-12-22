package pgcr_processing

import (
	"context"
	"errors"
	"fmt"
	"raidhub/lib/dto"
	"raidhub/lib/services/dungeon_catalog"
	"raidhub/lib/utils/logging"
	"raidhub/lib/web/bungie"
	"time"
)

var logger = logging.NewLogger("PGCR_PROCESSING_SERVICE")

// OnUnlistedDungeon, when set, receives instance ids of mode-82 PGCRs whose hash is not seeded yet (for example a
// newly released dungeon) so they can be reprocessed after the seed is updated. instance_storage sets it to
// WriteMissedLog.
var OnUnlistedDungeon func(instanceID int64)

type PGCRResult int

// PGCRResult is the result of the PGCR processing
const (
	Success PGCRResult = 1
	// NonRaid: the PGCR is not an ingestible dungeon run (see dungeon_catalog). The name is kept from RaidHub
	// to avoid churn across callers and metric labels (decision D5).
	NonRaid                PGCRResult = 2
	NotFound               PGCRResult = 3
	SystemDisabled         PGCRResult = 4
	InsufficientPrivileges PGCRResult = 5
	BadFormat              PGCRResult = 6
	// InternalError          PGCRResult = 7  DEPRECATED
	// DecodingError          PGCRResult = 8  DEPRECATED
	ExternalError PGCRResult = 9
	RateLimited   PGCRResult = 10
)

// From an id, fetch the PGCR and process it into an Instance, returning the result, the instance, and the raw PGCR
func FetchAndProcessPGCR(ctx context.Context, instanceID int64, malformedRetryCount int) (PGCRResult, *dto.Instance, *bungie.DestinyPostGameCarnageReport) {
	result, rawPGCR := FetchPGCR(ctx, instanceID, malformedRetryCount)
	if result != Success {
		return result, nil, nil
	}

	// Only listed dungeon hashes with an accepted mode are ingested (CLAUDE.md, "Confirmed Manifest Rules").
	catalog, err := dungeon_catalog.Get(ctx)
	if err != nil {
		logger.Warn("DUNGEON_CATALOG_UNAVAILABLE", err, map[string]any{logging.INSTANCE_ID: instanceID})
		return ExternalError, nil, nil
	}
	startedAt, err := time.Parse(time.RFC3339, rawPGCR.Period)
	if err != nil {
		logger.Warn("PGCR_PARSING_ERROR", err, map[string]any{logging.INSTANCE_ID: instanceID})
		return BadFormat, nil, nil
	}
	activityHash := ResolveInstanceActivityHash(rawPGCR.ActivityDetails)
	switch catalog.Classify(rawPGCR.ActivityDetails.Mode, activityHash, startedAt) {
	case dungeon_catalog.Accept:
	case dungeon_catalog.Unlisted:
		logger.Warn("UNLISTED_DUNGEON_HASH", nil, map[string]any{
			logging.INSTANCE_ID: instanceID,
			"activity_hash":     activityHash,
			"mode":              rawPGCR.ActivityDetails.Mode,
		})
		if OnUnlistedDungeon != nil {
			OnUnlistedDungeon(instanceID)
		}
		return NonRaid, nil, rawPGCR
	default:
		return NonRaid, nil, rawPGCR
	}

	pgcr, isExpectedError, err := parsePGCRToInstance(rawPGCR)

	if err != nil {
		fields := map[string]any{
			logging.INSTANCE_ID: instanceID,
		}
		if !isExpectedError {
			logger.Error("PGCR_PARSING_EXCEPTION", err, fields)
		} else {
			logger.Warn("PGCR_PARSING_ERROR", err, fields)
		}
		return BadFormat, nil, nil
	}

	return Success, pgcr, rawPGCR
}

func parsePGCRToInstance(report *bungie.DestinyPostGameCarnageReport) (*dto.Instance, bool, error) {
	startDate, err := time.Parse(time.RFC3339, report.Period)
	if err != nil {
		return nil, false, err
	}

	expectedEntryCount := getStat(report.Entries[0].Values, "playerCount")
	actualEntryCount := len(report.Entries)
	if expectedEntryCount >= 0 && actualEntryCount != expectedEntryCount {
		return nil, true, fmt.Errorf("malformed pgcr: invalid entry length: %d != %d", actualEntryCount, expectedEntryCount)
	}

	entriesMissingExtended := 0
	entriesWithExtended := 0
	noOnePlayed := true
	for _, e := range report.Entries {
		if getStat(e.Values, "activityDurationSeconds") != 0 {
			noOnePlayed = false
			break
		}
		if e.Player.DestinyUserInfo.MembershipId == 0 {
			return nil, false, errors.New("malformed pgcr: player has no membership id")
		}

		if e.Extended == nil {
			entriesMissingExtended++
		} else {
			entriesWithExtended++
		}
	}
	if noOnePlayed {
		return nil, false, errors.New("malformed pgcr: no one had any duration_seconds")
	}

	// Check for malformed PGCR: entries with null extended data
	if entriesMissingExtended == len(report.Entries) {
		return nil, true, errors.New("malformed pgcr: all entries missing extended data")
	} else if entriesMissingExtended > 0 {
		return nil, true, errors.New("malformed pgcr: mixed entries with and without extended data")
	}

	// Check for malformed PGCR: missing activityWasStartedFromBeginning (same heuristic as missing extended)
	startUnix := startDate.Unix()
	if startUnix >= witchQueenStart && report.ActivityWasStartedFromBeginning == nil {
		return nil, true, errors.New("malformed pgcr: missing activityWasStartedFromBeginning")
	} else if startUnix < witchQueenStart && report.StartingPhaseIndex == nil {
		return nil, true, errors.New("malformed pgcr: missing startingPhaseIndex")
	}

	completionReason := getStat(report.Entries[0].Values, "completionReason")

	activityHash := ResolveInstanceActivityHash(report.ActivityDetails)

	result := dto.Instance{
		InstanceId: report.ActivityDetails.InstanceId,
		Hash:       activityHash,
		// assigned later
		Fresh:           nil,
		DateStarted:     startDate,
		DateCompleted:   CalculateDateCompleted(startDate, report.Entries[0]),
		DurationSeconds: CalculateDurationSeconds(startDate, report.Entries[0]),
		MembershipType:  report.ActivityDetails.MembershipType,
		Score:           getStat(report.Entries[0].Values, "teamScore"),
		SkullHashes:     []uint32{},
	}

	if report.SelectedSkullHashes != nil {
		setOfSkullHashes := make(map[uint32]struct{})
		for _, hash := range *report.SelectedSkullHashes {
			if hash == 0 {
				continue
			}
			setOfSkullHashes[hash] = struct{}{}
		}
		for hash := range setOfSkullHashes {
			result.SkullHashes = append(result.SkullHashes, hash)
		}
	}

	players := make(map[int64][]bungie.DestinyPostGameCarnageReportEntry)

	for _, e := range report.Entries {
		if val, ok := players[e.Player.DestinyUserInfo.MembershipId]; ok {
			players[e.Player.DestinyUserInfo.MembershipId] = append(val, e)
		} else {
			players[e.Player.DestinyUserInfo.MembershipId] = []bungie.DestinyPostGameCarnageReportEntry{e}
		}
	}

	var processedPlayerActivities []dto.InstancePlayer
	for _, entries := range players {
		processedPlayerActivity := dto.InstancePlayer{
			Characters: []dto.InstanceCharacter{},
			Player: dto.PlayerInfo{
				FirstSeen: startDate,
			},
		}

		for _, entry := range entries {
			character := dto.InstanceCharacter{
				CharacterId: entry.CharacterId,
				Completed:   getStat(entry.Values, "completed") == 1,
				Weapons:     []dto.InstanceCharacterWeapon{},
			}
			if entry.Player.ClassHash != 0 {
				character.ClassHash = new(uint32)
				*character.ClassHash = entry.Player.ClassHash
			}
			if entry.Player.EmblemHash != 0 {
				character.EmblemHash = new(uint32)
				*character.EmblemHash = entry.Player.EmblemHash
			}

			character.Score = getStat(entry.Values, "score")
			character.Kills = getStat(entry.Values, "kills")
			character.Deaths = getStat(entry.Values, "deaths")
			character.Assists = getStat(entry.Values, "assists")
			character.TimePlayedSeconds = getStat(entry.Values, "timePlayedSeconds")
			character.StartSeconds = getStat(entry.Values, "startSeconds")
			if entry.Extended != nil {
				character.PrecisionKills = getStat(entry.Extended.Values, "precisionKills")
				character.SuperKills = getStat(entry.Extended.Values, "weaponKillsSuper")
				character.GrenadeKills = getStat(entry.Extended.Values, "weaponKillsGrenade")
				character.MeleeKills = getStat(entry.Extended.Values, "weaponKillsMelee")

				for _, weapon := range entry.Extended.Weapons {
					processedWeapon := dto.InstanceCharacterWeapon{
						WeaponHash: weapon.ReferenceId,
					}
					processedWeapon.Kills = getStat(weapon.Values, "uniqueWeaponKills")
					processedWeapon.PrecisionKills = getStat(weapon.Values, "uniqueWeaponPrecisionKills")
					character.Weapons = append(character.Weapons, processedWeapon)
				}
			}

			processedPlayerActivity.Characters = append(processedPlayerActivity.Characters, character)

			processedPlayerActivity.Finished = processedPlayerActivity.Finished || (character.Completed && completionReason == 0)
		}

		processedPlayerActivity.TimePlayedSeconds = calculatePlayerTimePlayedSeconds(entries)

		destinyUserInfo := entries[0].Player.DestinyUserInfo

		processedPlayerActivity.Player.LastSeen = startDate.Add(time.Duration(
			processedPlayerActivity.Characters[0].StartSeconds+
				processedPlayerActivity.Characters[0].TimePlayedSeconds,
		) * time.Second)
		processedPlayerActivity.Player.MembershipId = destinyUserInfo.MembershipId
		if destinyUserInfo.MembershipType != 0 {
			processedPlayerActivity.Player.MembershipType = &destinyUserInfo.MembershipType
			processedPlayerActivity.Player.IconPath = destinyUserInfo.IconPath
			processedPlayerActivity.Player.DisplayName = destinyUserInfo.DisplayName

			if destinyUserInfo.BungieGlobalDisplayNameCode != nil {
				processedPlayerActivity.Player.BungieGlobalDisplayNameCode = bungie.FixBungieGlobalDisplayNameCode(destinyUserInfo.BungieGlobalDisplayNameCode)

				if destinyUserInfo.BungieGlobalDisplayName != nil && *destinyUserInfo.BungieGlobalDisplayName != "" {
					processedPlayerActivity.Player.BungieGlobalDisplayName = destinyUserInfo.BungieGlobalDisplayName
				}
			}
		}

		processedPlayerActivities = append(processedPlayerActivities, processedPlayerActivity)
	}

	result.Players = processedPlayerActivities
	result.PlayerCount = len(players)

	result.Completed = false
	for _, e := range processedPlayerActivities {
		if e.Finished {
			result.Completed = true
			break
		}
	}

	deathless := true
	for _, e := range processedPlayerActivities {
		for _, c := range e.Characters {
			if c.Deaths > 0 {
				deathless = false
				break
			}
		}
		if !deathless {
			break
		}
	}

	fresh, err := isFresh(report)
	if err != nil {
		return nil, false, err
	}
	result.Fresh = fresh

	if result.Completed && deathless {
		result.Flawless = result.Fresh
	} else {
		result.Flawless = new(bool) // false
	}

	return &result, false, nil
}

func getStat(values map[string]bungie.DestinyHistoricalStatsValue, key string) int {
	if stat, ok := values[key]; ok {
		return int(stat.Basic.Value)
	} else {
		return 0
	}
}

func calculatePlayerTimePlayedSeconds(characters []bungie.DestinyPostGameCarnageReportEntry) int {
	activityDurationSeconds := getStat(characters[0].Values, "activityDurationSeconds")
	timeline := make([]int, activityDurationSeconds+1)
	for _, character := range characters {
		startSecond := getStat(character.Values, "startSeconds")
		timePlayedSeconds := getStat(character.Values, "timePlayedSeconds")
		endSecond := startSecond + timePlayedSeconds

		if startSecond <= activityDurationSeconds {
			timeline[startSecond]++
		}

		if endSecond <= activityDurationSeconds {
			timeline[endSecond]--
		}
	}

	durationSeconds := 0
	currentCharacters := 0
	for _, val := range timeline {
		currentCharacters += val
		if currentCharacters > 0 {
			durationSeconds++
		}
	}

	return durationSeconds
}

func CalculateDurationSeconds(startDate time.Time, entry bungie.DestinyPostGameCarnageReportEntry) int {
	return getStat(entry.Values, "activityDurationSeconds")
}

func CalculateDateCompleted(startDate time.Time, entry bungie.DestinyPostGameCarnageReportEntry) time.Time {
	seconds := getStat(entry.Values, "activityDurationSeconds")
	return startDate.Add(time.Duration(seconds) * time.Second)
}

var (
	witchQueenStart = time.Date(2022, time.February, 22, 9, 0, 0, 0, time.FixedZone("PST", -8*60*60)).Unix()
	hauntedStart    = time.Date(2022, time.May, 24, 10, 0, 0, 0, time.FixedZone("PDT", -7*60*60)).Unix()
)

// ResolveInstanceActivityHash returns the activity hash to store on the instance row: referenceId when present,
// otherwise directorActivityHash. For dungeons the two fields were identical in every PGCR and history row checked
// while building seeds/dungeons.json.
func ResolveInstanceActivityHash(ad bungie.DestinyHistoricalStatsActivity) uint32 {
	if ad.ReferenceId != 0 && ad.ReferenceId != ad.DirectorActivityHash {
		return ad.ReferenceId
	}
	return ad.DirectorActivityHash
}

// isFresh returns whether the run started from the beginning (decision D1, CLAUDE.md).
// From Haunted (May 2022) on, activityWasStartedFromBeginning is used as reported. Earlier runs return nil
// (unknown): no dungeon has verified startingPhaseIndex rules, and the Witch Queen "deathless means fresh"
// fallback is a heuristic, so pre-Haunted runs never count as fresh for Solo Flawless or speedrun boards.
func isFresh(pgcr *bungie.DestinyPostGameCarnageReport) (*bool, error) {
	start, err := time.Parse(time.RFC3339, pgcr.Period)
	if err != nil {
		logger.Warn("Error parsing 'period'", err, map[string]any{logging.INSTANCE_ID: pgcr.ActivityDetails.InstanceId})
		return nil, err
	}
	if start.Unix() >= hauntedStart {
		return pgcr.ActivityWasStartedFromBeginning, nil
	}
	return nil, nil
}
