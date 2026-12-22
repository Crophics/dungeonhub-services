package cheat_detection

import (
	"raidhub/lib/database/postgres"
	"raidhub/lib/utils/logging"
)

// Logger is declared in database_layer.go

const (
	// 3.0.0: dungeon activity bits and heuristics (raid / Pantheon layout retired).
	CheatCheckVersion = "beta-3.0.0"
	Threshold         = 0.05
	PlayerThreshold   = 0.02
)

// This function should be idempotent such that it can be run multiple times without causing issues.
// Returns
// `instanceResult` which is the result of the instance check
// `flaggedPlayers` which is a list of players that were flagged
func CheckForCheats(instanceId int64) (*Instance, ResultTuple, []ResultTuple, bool, error) {
	instance, err := getInstance(instanceId)
	if err != nil {
		logger.Warn(CHEAT_CHECK_ERROR, err, map[string]any{
			logging.INSTANCE_ID: instanceId,
			logging.OPERATION:   "get_instance",
		})
		return nil, ResultTuple{}, nil, false, err
	}

	heuristic := getActivityHeuristic(instance)

	instanceResult, playerResults := heuristic.apply(instance)
	isSolo := len(playerResults) == 1

	if instanceResult.Probability <= Threshold && len(playerResults) == 0 {
		return instance, instanceResult, nil, isSolo, nil
	}

	tx, err := postgres.DB.Begin()
	if err != nil {
		return instance, instanceResult, nil, isSolo, err
	}

	defer tx.Rollback()

	if instanceResult.Probability > Threshold {
		err = flagInstance(FlagInstance{
			InstanceId:        instance.InstanceId,
			CheatCheckVersion: CheatCheckVersion,
			CheatCheckBitmask: instanceResult.Reason,
			CheatProbability:  instanceResult.Probability,
			Explanation:       instanceResult.Explanation,
		}, tx)

		if err != nil {
			return instance, instanceResult, nil, isSolo, err
		}
	}

	flaggedPlayers := make([]ResultTuple, 0)
	for membershipId, result := range playerResults {
		if result.Probability > Threshold {
			err = flagPlayerInstance(FlagInstancePlayer{
				InstanceId:        instance.InstanceId,
				MembershipId:      membershipId,
				CheatCheckVersion: CheatCheckVersion,
				CheatCheckBitmask: result.Reason,
				CheatProbability:  result.Probability,
				Explanation:       result.Explanation,
			}, tx)
			if err != nil {
				return instance, instanceResult, flaggedPlayers, isSolo, err
			}
			flaggedPlayers = append(flaggedPlayers, result)
		}
	}

	err = tx.Commit()
	if err != nil {
		return instance, instanceResult, flaggedPlayers, isSolo, err
	}

	return instance, instanceResult, flaggedPlayers, isSolo, nil
}

func getActivityHeuristic(instance *Instance) *ActivityHeuristic {
	if h, ok := dungeonHeuristics[instance.Activity]; ok {
		return &h
	}
	return &ActivityHeuristic{
		ActivityName:   "Unknown Dungeon",
		CheckpointName: "Unknown Checkpoint",
	}
}
