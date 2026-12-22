package dto

// LobbyPlayerCount is the player count above which a run is a lobby: a checkpoint bot or a mass-join instance
// that hundreds of players pass through for about a minute. Every lobby is still stored (CLAUDE.md D3), and its
// completers are credited as usual.
const LobbyPlayerCount = 12

// IsLobbyJoiner reports whether a player passed through this run as a lobby without completing it. Their time
// does not count toward In Dungeon Time and their profile is not queued for a refresh.
func (inst *Instance) IsLobbyJoiner(pa InstancePlayer) bool {
	return inst.PlayerCount > LobbyPlayerCount && !pa.Finished
}
