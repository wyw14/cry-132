package draw

import (
	"errors"
	"sort"
	"sync"
	"time"
)

type State struct {
	RunID        string    `json:"run_id"`
	DrawEpoch    uint64    `json:"draw_epoch"`
	CommandEpoch uint64    `json:"command_epoch"`
	RampID       string    `json:"ramp_id,omitempty"`
	Active       bool      `json:"active"`
	Cancelled    bool      `json:"cancelled"`
	StartedAt    time.Time `json:"started_at"`
	UpdatedAt    time.Time `json:"updated_at"`
}

func (s State) Validate() error {
	if s.RunID == "" || s.DrawEpoch == 0 || s.CommandEpoch == 0 {
		return errors.New("draw state identity is incomplete")
	}
	if s.StartedAt.IsZero() || s.UpdatedAt.IsZero() {
		return errors.New("draw state time is incomplete")
	}
	if s.Cancelled && s.Active {
		return errors.New("cancelled draw state cannot be active")
	}
	return nil
}

type stateBook struct {
	mu     sync.Mutex
	states map[string]State
}

func newStateBook() *stateBook {
	return &stateBook{states: make(map[string]State)}
}

func (b *stateBook) get(runID string) (State, bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	state, ok := b.states[runID]
	return state, ok
}

func (b *stateBook) put(state State) {
	b.mu.Lock()
	b.states[state.RunID] = state
	b.mu.Unlock()
}

func (b *stateBook) list() []State {
	b.mu.Lock()
	defer b.mu.Unlock()
	states := make([]State, 0, len(b.states))
	for _, state := range b.states {
		states = append(states, state)
	}
	sort.Slice(states, func(left, right int) bool {
		return states[left].RunID < states[right].RunID
	})
	return states
}
