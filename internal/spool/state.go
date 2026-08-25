package spool

import (
	"errors"
	"sort"
	"sync"
	"time"
)

type AxisState struct {
	ID          string    `json:"id"`
	RunID       string    `json:"run_id,omitempty"`
	Generation  uint64    `json:"generation"`
	Connected   bool      `json:"connected"`
	ClampClosed bool      `json:"clamp_closed"`
	Tension     float64   `json:"tension"`
	Running     bool      `json:"running"`
	UpdatedAt   time.Time `json:"updated_at"`
}

type Hardware struct {
	mu   sync.Mutex
	axes map[string]AxisState
	now  func() time.Time
}

func NewHardware(axisIDs []string, now func() time.Time) (*Hardware, error) {
	if len(axisIDs) < 2 {
		return nil, errors.New("spool hardware needs at least two axes")
	}
	if now == nil {
		now = time.Now
	}
	hardware := &Hardware{axes: make(map[string]AxisState, len(axisIDs)), now: now}
	for _, axisID := range axisIDs {
		if axisID == "" {
			return nil, errors.New("spool axis identity is empty")
		}
		if _, exists := hardware.axes[axisID]; exists {
			return nil, errors.New("duplicate spool axis identity")
		}
		hardware.axes[axisID] = AxisState{ID: axisID, Generation: 1, UpdatedAt: now().UTC()}
	}
	return hardware, nil
}

func (h *Hardware) update(axisID string, apply func(*AxisState) error) (AxisState, error) {
	h.mu.Lock()
	defer h.mu.Unlock()
	axis, ok := h.axes[axisID]
	if !ok {
		return AxisState{}, errors.New("spool axis not found")
	}
	if err := apply(&axis); err != nil {
		return AxisState{}, err
	}
	axis.UpdatedAt = h.now().UTC()
	h.axes[axisID] = axis
	return axis, nil
}

func (h *Hardware) Snapshot() []AxisState {
	h.mu.Lock()
	defer h.mu.Unlock()
	result := make([]AxisState, 0, len(h.axes))
	for _, axis := range h.axes {
		result = append(result, axis)
	}
	sort.Slice(result, func(left, right int) bool {
		return result[left].ID < result[right].ID
	})
	return result
}

// Axis returns a copy of the current axis state without mutating it, so
// callers can verify preconditions (for example that the old take-up path is
// fixed and carrying stable tension) before driving a changeover.
func (h *Hardware) Axis(axisID string) (AxisState, bool) {
	h.mu.Lock()
	defer h.mu.Unlock()
	axis, ok := h.axes[axisID]
	return axis, ok
}

func (h *Hardware) Restore(states []AxisState) error {
	axes := make(map[string]AxisState, len(states))
	for _, axis := range states {
		if axis.ID == "" || axis.Generation == 0 || axis.UpdatedAt.IsZero() {
			return errors.New("spool axis state is invalid")
		}
		if _, exists := axes[axis.ID]; exists {
			return errors.New("duplicate spool axis state")
		}
		axes[axis.ID] = axis
	}
	h.mu.Lock()
	h.axes = axes
	h.mu.Unlock()
	return nil
}
