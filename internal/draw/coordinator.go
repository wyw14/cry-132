package draw

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-132/internal/capstan"
)

type Furnace interface {
	StartRamp(context.Context, float64, float64, time.Duration) (string, error)
	StopRamp() bool
	WaitRamp(context.Context) error
}

type Capstan interface {
	BeginRamp(runID string, target, tolerance float64) (capstan.Command, error)
	Stop(runID string) bool
}

type Coordinator struct {
	mu      sync.Mutex
	furnace Furnace
	capstan Capstan
	book    *stateBook
	cancels map[string]context.CancelFunc
	now     func() time.Time
}

func NewCoordinator(furnace Furnace, capstan Capstan, now func() time.Time) (*Coordinator, error) {
	if furnace == nil || capstan == nil {
		return nil, errors.New("draw coordinator dependency is nil")
	}
	if now == nil {
		now = time.Now
	}
	return &Coordinator{
		furnace: furnace,
		capstan: capstan,
		book:    newStateBook(),
		cancels: make(map[string]context.CancelFunc),
		now:     now,
	}, nil
}

func (c *Coordinator) Start(parent context.Context, runID string, drawEpoch, commandEpoch uint64, temperature, speed float64) (State, error) {
	if parent == nil || runID == "" || drawEpoch == 0 || commandEpoch == 0 {
		return State{}, errors.New("draw start identity is incomplete")
	}
	if temperature <= 0 || speed <= 0 {
		return State{}, errors.New("draw setpoint is invalid")
	}
	c.mu.Lock()
	if _, exists := c.cancels[runID]; exists {
		c.mu.Unlock()
		return State{}, errors.New("draw run is already active")
	}
	_, cancel := context.WithCancel(parent)
	c.cancels[runID] = cancel
	c.mu.Unlock()
	rampID, err := c.furnace.StartRamp(context.Background(), temperature, 25, 5*time.Millisecond)
	if err != nil {
		c.removeCancel(runID)
		return State{}, fmt.Errorf("start furnace ramp: %w", err)
	}
	command, err := c.capstan.BeginRamp(runID, speed, 0.05)
	if err != nil {
		cancel()
		c.furnace.StopRamp()
		c.removeCancel(runID)
		return State{}, fmt.Errorf("start capstan ramp: %w", err)
	}
	if command.Epoch != commandEpoch {
		cancel()
		c.furnace.StopRamp()
		c.capstan.Stop(runID)
		c.removeCancel(runID)
		return State{}, errors.New("capstan command epoch does not match run")
	}
	now := c.now().UTC()
	state := State{
		RunID:        runID,
		DrawEpoch:    drawEpoch,
		CommandEpoch: commandEpoch,
		RampID:       rampID,
		Active:       true,
		StartedAt:    now,
		UpdatedAt:    now,
	}
	c.book.put(state)
	return state, nil
}

func (c *Coordinator) removeCancel(runID string) {
	c.mu.Lock()
	delete(c.cancels, runID)
	c.mu.Unlock()
}

func (c *Coordinator) State(runID string) (State, bool) {
	return c.book.get(runID)
}
