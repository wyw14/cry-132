package furnace

import (
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/model"
)

func (c *Controller) RecordSample(sample model.TemperatureSample) error {
	if err := sample.Validate(); err != nil {
		return err
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if sample.DeviceID != c.deviceID {
		return errors.New("temperature sample belongs to another furnace")
	}
	if sample.RunID != c.runID || sample.PreformGeneration != c.generation {
		return errors.New("temperature sample belongs to retired preform generation")
	}
	if len(c.samples) > 0 && !sample.ObservedAt.After(c.samples[len(c.samples)-1].ObservedAt) {
		return errors.New("temperature samples must be ordered")
	}
	c.current = sample.Celsius
	c.samples = append(c.samples, sample)
	return nil
}

func (c *Controller) SetPurgeFailure(err error) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if err == nil {
		c.purgeErr = ""
		return
	}
	c.purgeErr = err.Error()
}

func (c *Controller) ThreadingReadiness() model.Interlock {
	c.mu.Lock()
	defer c.mu.Unlock()
	ready := c.runID != "" && c.generation > 0 && c.target > 0 && c.current >= c.target && c.purgeErr == ""
	reason := ""
	if c.runID == "" {
		reason = "furnace is not bound"
	} else if c.purgeErr != "" {
		reason = fmt.Sprintf("protective gas purge failed: %s", c.purgeErr)
	} else if c.current < c.target {
		reason = "furnace temperature is below target"
	}
	return model.Interlock{
		ID:        c.deviceID + "-threading",
		RunID:     c.runID,
		Name:      "threading_ready",
		Ready:     ready,
		Reason:    reason,
		UpdatedAt: c.now().UTC(),
	}
}

func (c *Controller) ClearBinding(runID string) error {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.runID != runID {
		return errors.New("furnace run binding does not match")
	}
	if c.rampCancel != nil {
		return errors.New("furnace ramp is active")
	}
	c.runID = ""
	c.generation = 0
	c.target = 0
	c.current = 0
	c.purgeErr = ""
	c.samples = nil
	return nil
}
