package coating

import (
	"errors"
	"fmt"
	"sync"
	"time"
)

type Sequence struct {
	mu       sync.Mutex
	segments map[string]SegmentState
	now      func() time.Time
}

func NewSequence(now func() time.Time) *Sequence {
	if now == nil {
		now = time.Now
	}
	return &Sequence{segments: make(map[string]SegmentState), now: now}
}

func (s *Sequence) Begin(runID, segmentID string, drawEpoch uint64, primaryTarget, secondaryTarget float64) (SegmentState, error) {
	if runID == "" || segmentID == "" || drawEpoch == 0 {
		return SegmentState{}, errors.New("coating segment identity is incomplete")
	}
	if primaryTarget <= 0 || secondaryTarget <= 0 {
		return SegmentState{}, errors.New("coating targets must be positive")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	if _, exists := s.segments[segmentID]; exists {
		return SegmentState{}, fmt.Errorf("coating segment %s already exists", segmentID)
	}
	now := s.now().UTC()
	state := SegmentState{
		RunID:     runID,
		SegmentID: segmentID,
		DrawEpoch: drawEpoch,
		Primary:   LayerState{Name: "primary", Target: primaryTarget, StartedAt: now},
		Secondary: LayerState{Name: "secondary", Target: secondaryTarget, StartedAt: now},
	}
	s.segments[segmentID] = state
	return state, nil
}

func (s *Sequence) Apply(segmentID, layer string, thickness, concentricity float64) (SegmentState, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.segments[segmentID]
	if !ok {
		return SegmentState{}, errors.New("coating segment not found")
	}
	if state.Completed {
		return SegmentState{}, errors.New("coating segment is complete")
	}
	if thickness <= 0 || concentricity < 0 || concentricity > 1 {
		return SegmentState{}, errors.New("coating application values are invalid")
	}
	selected := &state.Primary
	if layer == "secondary" {
		if state.Primary.FinishedAt.IsZero() {
			return SegmentState{}, errors.New("primary coating is not complete")
		}
		selected = &state.Secondary
	} else if layer != "primary" {
		return SegmentState{}, errors.New("unknown coating layer")
	}
	selected.Applied += thickness
	selected.Concentricity = concentricity
	if selected.Applied >= selected.Target {
		selected.FinishedAt = s.now().UTC()
	}
	state.Completed = !state.Primary.FinishedAt.IsZero() && !state.Secondary.FinishedAt.IsZero()
	s.segments[segmentID] = state
	return state, nil
}

func (s *Sequence) State(segmentID string) (SegmentState, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	state, ok := s.segments[segmentID]
	return state, ok
}
