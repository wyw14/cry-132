package capstan

import (
	"errors"
	"sort"
)

type State struct {
	Commands []Command         `json:"commands"`
	Epochs   map[string]uint64 `json:"epochs"`
}

func (c *Controller) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := State{
		Commands: make([]Command, 0, len(c.commands)),
		Epochs:   make(map[string]uint64, len(c.epochs)),
	}
	for _, command := range c.commands {
		state.Commands = append(state.Commands, command)
	}
	for runID, epoch := range c.epochs {
		state.Epochs[runID] = epoch
	}
	sort.Slice(state.Commands, func(left, right int) bool {
		return state.Commands[left].RunID < state.Commands[right].RunID
	})
	return state
}

func (c *Controller) Restore(state State) error {
	commands := make(map[string]Command, len(state.Commands))
	epochs := make(map[string]uint64, len(state.Epochs))
	for runID, epoch := range state.Epochs {
		if runID == "" || epoch == 0 {
			return errors.New("capstan epoch state is invalid")
		}
		epochs[runID] = epoch
	}
	for _, command := range state.Commands {
		if command.ID == "" || command.RunID == "" || command.Epoch == 0 || command.Target <= 0 {
			return errors.New("capstan command state is invalid")
		}
		if command.Epoch > epochs[command.RunID] {
			return errors.New("capstan command exceeds recorded epoch")
		}
		if _, exists := commands[command.RunID]; exists {
			return errors.New("duplicate capstan command for run")
		}
		commands[command.RunID] = command
	}
	c.mu.Lock()
	c.commands = commands
	c.epochs = epochs
	c.mu.Unlock()
	return nil
}

func (c *Controller) EquipmentState(runID string) map[string]any {
	command, ok := c.Current(runID)
	if !ok {
		return map[string]any{"run_id": runID, "active": false}
	}
	return map[string]any{
		"run_id":     runID,
		"active":     true,
		"command_id": command.ID,
		"epoch":      command.Epoch,
		"target":     command.Target,
		"stable":     command.Stable,
	}
}
