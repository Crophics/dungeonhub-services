package dto

// IsEmptyCheckpointRun reports whether a run started from a checkpoint (fresh is false) and nobody completed it:
// a checkpoint lobby or a checkpoint grab that a player joined and left. Such runs are not stored (see
// core.dropped_instance). A fresh run, a run with unknown freshness (pre-Haunted, fresh NULL; CLAUDE.md D1) and
// any completed run are kept.
func (inst *Instance) IsEmptyCheckpointRun() bool {
	if inst.Fresh == nil || *inst.Fresh {
		return false
	}
	for _, p := range inst.Players {
		if p.Finished {
			return false
		}
	}
	return true
}
