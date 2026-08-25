package diameter

import (
	"errors"
	"math"
	"sort"
	"sync"

	"github.com/wyw14/cry-132/internal/model"
)

type Coordinator struct {
	mu      sync.Mutex
	policy  Policy
	windows map[string]RunWindow
}

func NewCoordinator(policy Policy) (*Coordinator, error) {
	if err := policy.Validate(); err != nil {
		return nil, err
	}
	return &Coordinator{
		policy:  policy,
		windows: make(map[string]RunWindow),
	}, nil
}

func (c *Coordinator) Ingest(sample model.DiameterSample) (RunWindow, error) {
	if err := sample.Validate(); err != nil {
		return RunWindow{}, err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	window := c.windows[sample.RunID]
	if window.RunID == "" || window.DrawEpoch != sample.DrawEpoch {
		window = RunWindow{RunID: sample.RunID, DrawEpoch: sample.DrawEpoch}
	}
	if last, ok := window.Last(); ok {
		if !sample.ObservedAt.After(last.ObservedAt) {
			return RunWindow{}, errors.New("diameter samples must be strictly ordered")
		}
		if sample.ObservedAt.Sub(last.ObservedAt) > c.policy.MaximumGap {
			window.Samples = nil
			window.Stable = false
		}
	}
	if math.Abs(sample.Microns-c.policy.Nominal) > c.policy.Tolerance {
		window.Samples = nil
		window.Stable = false
	}
	window.Samples = append(window.Samples, sample)
	window.Stable = len(window.Samples) >= c.policy.MinimumSamples && window.Duration() >= c.policy.RequiredDuration
	c.windows[sample.RunID] = window
	return copyWindow(window), nil
}

func (c *Coordinator) Window(runID string) (RunWindow, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	window, ok := c.windows[runID]
	return copyWindow(window), ok
}

func (c *Coordinator) Reset(runID string, drawEpoch uint64) RunWindow {
	c.mu.Lock()
	defer c.mu.Unlock()
	window := RunWindow{RunID: runID, DrawEpoch: drawEpoch}
	c.windows[runID] = window
	return window
}

func (c *Coordinator) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	state := State{Policy: c.policy, Windows: make([]RunWindow, 0, len(c.windows))}
	for _, window := range c.windows {
		state.Windows = append(state.Windows, copyWindow(window))
	}
	sort.Slice(state.Windows, func(left, right int) bool {
		return state.Windows[left].RunID < state.Windows[right].RunID
	})
	return state
}

func (c *Coordinator) Restore(state State) error {
	if err := state.Policy.Validate(); err != nil {
		return err
	}
	windows := make(map[string]RunWindow, len(state.Windows))
	for _, window := range state.Windows {
		if window.RunID == "" || window.DrawEpoch == 0 {
			return errors.New("diameter window identity is invalid")
		}
		for _, sample := range window.Samples {
			if err := sample.Validate(); err != nil {
				return err
			}
			if sample.RunID != window.RunID || sample.DrawEpoch != window.DrawEpoch {
				return errors.New("diameter sample does not match window")
			}
		}
		windows[window.RunID] = copyWindow(window)
	}
	c.mu.Lock()
	c.policy = state.Policy
	c.windows = windows
	c.mu.Unlock()
	return nil
}
