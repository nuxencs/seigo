package sync

import (
	"testing"
	"time"

	"github.com/nuxencs/seigo/internal/providers"
)

func TestForwardAdvancePreservesRewindsAndNewCompetingActions(t *testing.T) {
	at := time.Unix(1700000000, 0)
	left := Observation{ID: "left", AccountItemID: "left-item", ExplicitAction: true, ObservedAt: at, ActionAt: at, Playback: providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 300_000}}
	right := Observation{ID: "right", AccountItemID: "right-item", ExplicitAction: true, ObservedAt: at, ActionAt: at, Playback: providers.Playback{Status: providers.PlaybackInProgress, PositionMS: 60_000}}
	conflict := Conflict{Left: left, Right: right, CreatedAt: at}
	for _, test := range []struct {
		name              string
		status            providers.PlaybackStatus
		position          int64
		peerChanged, want bool
	}{
		{"forward", providers.PlaybackInProgress, 360_000, false, true},
		{"watched", providers.PlaybackWatched, 0, false, true},
		{"rewind", providers.PlaybackInProgress, 120_000, false, false},
		{"mark unwatched", providers.PlaybackUnwatched, 0, false, false},
		{"both changed", providers.PlaybackWatched, 0, true, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			current, peer := left, right
			current.ID, current.ObservedAt, current.ActionAt = "new-left", at.Add(time.Minute), at.Add(time.Minute)
			current.Playback = providers.Playback{Status: test.status, PositionMS: test.position}
			if test.peerChanged {
				peer.ID = "new-right"
				peer.Playback.PositionMS = 10_000
				peer.ObservedAt = at.Add(time.Minute)
			}
			_, got := forwardConflictAdvance(conflict, map[string]Observation{"left-item": current, "right-item": peer})
			if got != test.want {
				t.Fatalf("forward advance = %t, want %t", got, test.want)
			}
		})
	}
}
