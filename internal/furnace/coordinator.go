package furnace

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/model"
)

type Controller struct {
	mu         sync.Mutex
	deviceID   string
	runID      string
	generation uint64
	target     float64
	current    float64
	purgeErr   string
	samples    []model.TemperatureSample
	rampID     string
	rampCancel context.CancelFunc
	rampDone   chan struct{}
	now        func() time.Time
}

func NewController(deviceID string, now func() time.Time) (*Controller, error) {
	if deviceID == "" {
		return nil, errors.New("furnace device identity is empty")
	}
	if now == nil {
		now = time.Now
	}
	return &Controller{deviceID: deviceID, now: now}, nil
}

func (c *Controller) Bind(runID string, generation uint64) error {
	if runID == "" || generation == 0 {
		return errors.New("furnace binding is incomplete")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rampCancel != nil {
		return errors.New("furnace ramp is active")
	}
	c.runID = runID
	c.generation = generation
	c.samples = nil
	c.purgeErr = ""
	return nil
}

func (c *Controller) StartRamp(parent context.Context, target, step float64, interval time.Duration) (string, error) {
	if parent == nil {
		return "", errors.New("furnace ramp context is nil")
	}
	if target <= 0 || step <= 0 || interval <= 0 {
		return "", errors.New("furnace ramp parameters are invalid")
	}
	c.mu.Lock()
	if c.runID == "" || c.generation == 0 {
		c.mu.Unlock()
		return "", errors.New("furnace is not bound")
	}
	if c.rampCancel != nil {
		c.mu.Unlock()
		return "", errors.New("furnace ramp is already active")
	}
	ctx, cancel := context.WithCancel(parent)
	rampID := uuid.NewString()
	done := make(chan struct{})
	c.target = target
	c.rampID = rampID
	c.rampCancel = cancel
	c.rampDone = done
	c.mu.Unlock()
	go c.ramp(ctx, rampID, step, interval, done)
	return rampID, nil
}

func (c *Controller) ramp(ctx context.Context, rampID string, step float64, interval time.Duration, done chan struct{}) {
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	defer close(done)
	for {
		select {
		case <-ctx.Done():
			c.finishRamp(rampID)
			return
		case observedAt := <-ticker.C:
			if c.advanceRamp(rampID, step, observedAt) {
				c.finishRamp(rampID)
				return
			}
		}
	}
}

func (c *Controller) advanceRamp(rampID string, step float64, observedAt time.Time) bool {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rampID != rampID {
		return true
	}
	c.current += step
	if c.current > c.target {
		c.current = c.target
	}
	sample := model.TemperatureSample{
		DeviceID:          c.deviceID,
		RunID:             c.runID,
		PreformGeneration: c.generation,
		Celsius:           c.current,
		ObservedAt:        observedAt.UTC(),
	}
	c.samples = append(c.samples, sample)
	return c.current >= c.target
}

func (c *Controller) finishRamp(rampID string) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.rampID == rampID {
		c.rampID = ""
		c.rampCancel = nil
	}
}

func (c *Controller) StopRamp() bool {
	c.mu.Lock()
	cancel := c.rampCancel
	c.mu.Unlock()
	if cancel == nil {
		return false
	}
	cancel()
	return true
}

func (c *Controller) WaitRamp(ctx context.Context) error {
	c.mu.Lock()
	done := c.rampDone
	c.mu.Unlock()
	if done == nil {
		return nil
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-done:
		return nil
	}
}

func (c *Controller) DeviceID() string {
	return c.deviceID
}

func (c *Controller) String() string {
	state := c.Snapshot()
	return fmt.Sprintf("%s run=%s generation=%d temperature=%.1f", c.deviceID, state.RunID, state.Generation, state.Current)
}
