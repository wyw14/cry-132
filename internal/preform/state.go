package preform

import (
	"errors"
	"fmt"
)

type State struct {
	Owner   *Lease `json:"owner,omitempty"`
	Fencing uint64 `json:"fencing"`
}

func (s State) Validate() error {
	if s.Owner == nil {
		return nil
	}
	if s.Owner.ID == "" || s.Owner.RunID == "" || s.Owner.LineID == "" || s.Owner.PreformID == "" {
		return errors.New("loader owner identity is incomplete")
	}
	if s.Owner.PreformGeneration == 0 || s.Owner.FencingToken == 0 {
		return errors.New("loader owner generation is invalid")
	}
	if s.Owner.FencingToken > s.Fencing {
		return errors.New("loader owner fencing exceeds state")
	}
	if s.Owner.AcquiredAt.IsZero() {
		return errors.New("loader acquisition time is empty")
	}
	return nil
}

func (c *Coordinator) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := State{Fencing: c.fencing}
	if c.owner != nil {
		owner := *c.owner
		state.Owner = &owner
	}
	return state
}

func (c *Coordinator) Restore(state State) error {
	if err := state.Validate(); err != nil {
		return fmt.Errorf("restore loader state: %w", err)
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fencing = state.Fencing
	c.owner = nil
	if state.Owner != nil {
		owner := *state.Owner
		c.owner = &owner
	}
	return nil
}

func (c *Coordinator) CanDrive(runID string, generation, fencing uint64) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	return c.owner != nil &&
		c.owner.RunID == runID &&
		c.owner.PreformGeneration == generation &&
		c.owner.FencingToken == fencing
}

func (c *Coordinator) Describe() map[string]any {
	state := c.Snapshot()
	description := map[string]any{
		"available": state.Owner == nil,
		"fencing":   state.Fencing,
	}
	if state.Owner != nil {
		description["owner_run_id"] = state.Owner.RunID
		description["line_id"] = state.Owner.LineID
		description["preform_id"] = state.Owner.PreformID
		description["generation"] = state.Owner.PreformGeneration
	}
	return description
}
