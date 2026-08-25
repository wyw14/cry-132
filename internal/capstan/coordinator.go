package capstan

import (
	"errors"
	"fmt"
	"math"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/model"
)

type Command struct {
	ID          string    `json:"id"`
	RunID       string    `json:"run_id"`
	Epoch       uint64    `json:"epoch"`
	Target      float64   `json:"target"`
	Tolerance   float64   `json:"tolerance"`
	Stable      bool      `json:"stable"`
	CreatedAt   time.Time `json:"created_at"`
	ConfirmedAt time.Time `json:"confirmed_at,omitempty"`
}

type Controller struct {
	mu       sync.Mutex
	commands map[string]Command
	epochs   map[string]uint64
	now      func() time.Time
}

func NewController(now func() time.Time) *Controller {
	if now == nil {
		now = time.Now
	}
	return &Controller{
		commands: make(map[string]Command),
		epochs:   make(map[string]uint64),
		now:      now,
	}
}

func (c *Controller) BeginRamp(runID string, target, tolerance float64) (Command, error) {
	if runID == "" {
		return Command{}, errors.New("run identity is empty")
	}
	if target <= 0 || tolerance <= 0 || math.IsNaN(target) || math.IsNaN(tolerance) {
		return Command{}, errors.New("speed target is invalid")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	c.epochs[runID]++
	command := Command{
		ID:        uuid.NewString(),
		RunID:     runID,
		Epoch:     c.epochs[runID],
		Target:    target,
		Tolerance: tolerance,
		CreatedAt: c.now().UTC(),
	}
	c.commands[runID] = command
	return command, nil
}

func (c *Controller) Accept(ack model.SpeedAcknowledgement) (Command, error) {
	if ack.RunID == "" || ack.CommandID == "" || ack.Epoch == 0 {
		return Command{}, errors.New("speed acknowledgement identity is incomplete")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	command, ok := c.commands[ack.RunID]
	if !ok {
		return Command{}, errors.New("speed command is not active")
	}
	if command.ID != ack.CommandID || command.Epoch != ack.Epoch {
		return Command{}, errors.New("speed acknowledgement belongs to retired command")
	}
	if !ack.Stable || math.Abs(ack.MetersPerS-command.Target) > command.Tolerance {
		return Command{}, fmt.Errorf("speed %.3f is not stable at %.3f", ack.MetersPerS, command.Target)
	}
	command.Stable = true
	command.ConfirmedAt = ack.ObservedAt.UTC()
	if command.ConfirmedAt.IsZero() {
		command.ConfirmedAt = c.now().UTC()
	}
	c.commands[ack.RunID] = command
	return command, nil
}

func (c *Controller) Current(runID string) (Command, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	command, ok := c.commands[runID]
	return command, ok
}

func (c *Controller) Stop(runID string) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, ok := c.commands[runID]; !ok {
		return false
	}
	delete(c.commands, runID)
	return true
}
