package furnace

import (
	"errors"
	"sort"

	"github.com/wyw14/cry-132/internal/model"
)

type State struct {
	DeviceID   string                    `json:"device_id"`
	RunID      string                    `json:"run_id"`
	Generation uint64                    `json:"generation"`
	Target     float64                   `json:"target"`
	Current    float64                   `json:"current"`
	PurgeError string                    `json:"purge_error,omitempty"`
	Samples    []model.TemperatureSample `json:"samples"`
	RampID     string                    `json:"ramp_id,omitempty"`
}

func (s State) Validate() error {
	if s.DeviceID == "" {
		return errors.New("furnace state device is empty")
	}
	if s.RunID == "" && s.Generation != 0 {
		return errors.New("furnace generation has no run")
	}
	if s.RunID != "" && s.Generation == 0 {
		return errors.New("furnace run has no generation")
	}
	for _, sample := range s.Samples {
		if err := sample.Validate(); err != nil {
			return err
		}
		if sample.DeviceID != s.DeviceID || sample.RunID != s.RunID || sample.PreformGeneration != s.Generation {
			return errors.New("furnace sample does not match active generation")
		}
	}
	return nil
}

func (c *Controller) Snapshot() State {
	c.mu.Lock()
	defer c.mu.Unlock()
	return State{
		DeviceID:   c.deviceID,
		RunID:      c.runID,
		Generation: c.generation,
		Target:     c.target,
		Current:    c.current,
		PurgeError: c.purgeErr,
		Samples:    append([]model.TemperatureSample(nil), c.samples...),
		RampID:     c.rampID,
	}
}

func (c *Controller) Restore(state State) error {
	if err := state.Validate(); err != nil {
		return err
	}
	sort.Slice(state.Samples, func(left, right int) bool {
		return state.Samples[left].ObservedAt.Before(state.Samples[right].ObservedAt)
	})
	c.mu.Lock()
	if c.rampCancel != nil {
		c.mu.Unlock()
		return errors.New("cannot restore furnace during ramp")
	}
	c.deviceID = state.DeviceID
	c.runID = state.RunID
	c.generation = state.Generation
	c.target = state.Target
	c.current = state.Current
	c.purgeErr = state.PurgeError
	c.samples = append([]model.TemperatureSample(nil), state.Samples...)
	c.rampID = ""
	c.rampDone = nil
	c.mu.Unlock()
	return nil
}

func (c *Controller) Samples() []model.TemperatureSample {
	return c.Snapshot().Samples
}
