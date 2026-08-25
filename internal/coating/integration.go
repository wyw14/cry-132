package coating

import (
	"errors"
	"sort"
)

type Snapshot struct {
	Segments []SegmentState `json:"segments"`
}

func (s *Sequence) Snapshot() Snapshot {
	s.mu.Lock()
	defer s.mu.Unlock()
	snapshot := Snapshot{Segments: make([]SegmentState, 0, len(s.segments))}
	for _, state := range s.segments {
		snapshot.Segments = append(snapshot.Segments, state)
	}
	sort.Slice(snapshot.Segments, func(left, right int) bool {
		return snapshot.Segments[left].SegmentID < snapshot.Segments[right].SegmentID
	})
	return snapshot
}

func (s *Sequence) Restore(snapshot Snapshot) error {
	segments := make(map[string]SegmentState, len(snapshot.Segments))
	for _, state := range snapshot.Segments {
		if err := state.Validate(); err != nil {
			return err
		}
		if _, exists := segments[state.SegmentID]; exists {
			return errors.New("duplicate coating segment")
		}
		segments[state.SegmentID] = state
	}
	s.mu.Lock()
	s.segments = segments
	s.mu.Unlock()
	return nil
}

func (s *Sequence) Completed(runID string) []SegmentState {
	snapshot := s.Snapshot()
	result := make([]SegmentState, 0)
	for _, state := range snapshot.Segments {
		if state.RunID == runID && state.Completed {
			result = append(result, state)
		}
	}
	return result
}

func (s *Sequence) Concentricity(segmentID string) (float64, error) {
	state, ok := s.State(segmentID)
	if !ok {
		return 0, errors.New("coating segment not found")
	}
	if !state.Completed {
		return 0, errors.New("coating segment is not complete")
	}
	return (state.Primary.Concentricity + state.Secondary.Concentricity) / 2, nil
}
