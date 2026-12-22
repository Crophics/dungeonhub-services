package dto

import "testing"

func TestIsLobbyJoiner(t *testing.T) {
	lobby := &Instance{PlayerCount: 742}
	team := &Instance{PlayerCount: 3}
	edge := &Instance{PlayerCount: LobbyPlayerCount}
	cases := []struct {
		name     string
		inst     *Instance
		finished bool
		want     bool
	}{
		{"lobby non-completer", lobby, false, true},
		{"lobby completer keeps everything", lobby, true, false},
		{"fireteam non-completer", team, false, false},
		{"exactly the threshold is not a lobby", edge, false, false},
	}
	for _, c := range cases {
		if got := c.inst.IsLobbyJoiner(InstancePlayer{Finished: c.finished}); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
