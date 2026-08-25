package draw

import (
	"context"
	"errors"
	"fmt"
)

func (c *Coordinator) Cancel(runID string) (State, error) {
	c.mu.Lock()
	cancel, ok := c.cancels[runID]
	if ok {
		delete(c.cancels, runID)
	}
	c.mu.Unlock()
	if !ok {
		return State{}, errors.New("draw run is not active")
	}
	cancel()
	c.furnace.StopRamp()
	c.capstan.Stop(runID)
	state, ok := c.book.get(runID)
	if !ok {
		return State{}, errors.New("draw state not found")
	}
	state.Active = false
	state.Cancelled = true
	state.UpdatedAt = c.now().UTC()
	c.book.put(state)
	return state, nil
}

func (c *Coordinator) CompleteRamp(ctx context.Context, runID string) (State, error) {
	if err := c.furnace.WaitRamp(ctx); err != nil {
		return State{}, fmt.Errorf("wait furnace ramp: %w", err)
	}
	state, ok := c.book.get(runID)
	if !ok {
		return State{}, errors.New("draw state not found")
	}
	if state.Cancelled {
		return state, errors.New("draw run was cancelled")
	}
	state.RampID = ""
	state.UpdatedAt = c.now().UTC()
	c.book.put(state)
	return state, nil
}

func (c *Coordinator) AdvanceEpoch(runID string, drawEpoch, commandEpoch uint64) (State, error) {
	state, ok := c.book.get(runID)
	if !ok {
		return State{}, errors.New("draw state not found")
	}
	if drawEpoch <= state.DrawEpoch || commandEpoch <= state.CommandEpoch {
		return State{}, errors.New("draw epochs must advance")
	}
	state.DrawEpoch = drawEpoch
	state.CommandEpoch = commandEpoch
	state.UpdatedAt = c.now().UTC()
	c.book.put(state)
	return state, nil
}

func (c *Coordinator) Active() []State {
	states := c.book.list()
	result := make([]State, 0, len(states))
	for _, state := range states {
		if state.Active {
			result = append(result, state)
		}
	}
	return result
}
