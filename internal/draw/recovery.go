package draw

import (
	"context"
	"errors"
)

type Snapshot struct {
	States []State `json:"states"`
}

func (c *Coordinator) Snapshot() Snapshot {
	return Snapshot{States: c.book.list()}
}

func (c *Coordinator) Restore(snapshot Snapshot) error {
	book := newStateBook()
	for _, state := range snapshot.States {
		if err := state.Validate(); err != nil {
			return err
		}
		if state.Active {
			state.Active = false
		}
		if _, exists := book.states[state.RunID]; exists {
			return errors.New("duplicate draw state")
		}
		book.states[state.RunID] = state
	}
	c.mu.Lock()
	for _, cancel := range c.cancels {
		cancel()
	}
	c.cancels = make(map[string]context.CancelFunc)
	c.book = book
	c.mu.Unlock()
	return nil
}
