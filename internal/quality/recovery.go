package quality

import (
	"errors"
	"sort"

	"github.com/wyw14/cry-132/internal/model"
)

func (e *Evaluator) Snapshot() State {
	e.mu.Lock()
	defer e.mu.Unlock()
	state := State{
		Segments:   make([]Segment, 0, len(e.segments)),
		Interlocks: make([]model.Interlock, 0, len(e.interlocks)),
	}
	for _, segment := range e.segments {
		state.Segments = append(state.Segments, cloneSegment(segment))
	}
	for _, interlock := range e.interlocks {
		state.Interlocks = append(state.Interlocks, interlock)
	}
	sortSegments(state.Segments)
	sort.Slice(state.Interlocks, func(left, right int) bool {
		return state.Interlocks[left].ID < state.Interlocks[right].ID
	})
	return state
}

func (e *Evaluator) Restore(state State) error {
	segments := make(map[string]Segment, len(state.Segments))
	for _, segment := range state.Segments {
		if err := segment.Validate(); err != nil {
			return err
		}
		if _, exists := segments[segment.SegmentID]; exists {
			return errors.New("duplicate quality segment")
		}
		segments[segment.SegmentID] = cloneSegment(segment)
	}
	interlocks := make(map[string]model.Interlock, len(state.Interlocks))
	for _, interlock := range state.Interlocks {
		if err := interlock.Validate(); err != nil {
			return err
		}
		if _, exists := interlocks[interlock.ID]; exists {
			return errors.New("duplicate quality interlock")
		}
		interlocks[interlock.ID] = interlock
	}
	e.mu.Lock()
	e.segments = segments
	e.interlocks = interlocks
	e.mu.Unlock()
	return nil
}

func (e *Evaluator) Released(runID string) []Segment {
	state := e.Snapshot()
	result := make([]Segment, 0)
	for _, segment := range state.Segments {
		if segment.RunID == runID && segment.Released {
			result = append(result, segment)
		}
	}
	return result
}
