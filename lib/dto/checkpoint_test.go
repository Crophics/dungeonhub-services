package dto

import "testing"

func TestIsEmptyCheckpointRun(t *testing.T) {
	yes, no := true, false
	nobody := []InstancePlayer{{Finished: false}, {Finished: false}}
	someone := []InstancePlayer{{Finished: false}, {Finished: true}}
	cases := []struct {
		name    string
		fresh   *bool
		players []InstancePlayer
		want    bool
	}{
		{"checkpoint run nobody completed", &no, nobody, true},
		{"checkpoint run with a completer is kept", &no, someone, false},
		{"fresh incomplete run is kept", &yes, nobody, false},
		{"unknown freshness (pre-Haunted) is kept", nil, nobody, false},
	}
	for _, c := range cases {
		inst := &Instance{Fresh: c.fresh, Players: c.players}
		if got := inst.IsEmptyCheckpointRun(); got != c.want {
			t.Errorf("%s: got %v, want %v", c.name, got, c.want)
		}
	}
}
