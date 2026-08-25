package quality

import (
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/model"
)

func (e *Evaluator) SetDiameterStable(segmentID string, stable bool) (Segment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	if !ok {
		return Segment{}, errors.New("quality segment not found")
	}
	if segment.Released && !stable {
		return Segment{}, errors.New("released segment cannot lose diameter evidence")
	}
	segment.DiameterStable = stable
	segment.UpdatedAt = e.now().UTC()
	e.segments[segmentID] = segment
	return cloneSegment(segment), nil
}

func (e *Evaluator) SetCoatingConcentric(segmentID string, concentric bool) (Segment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	if !ok {
		return Segment{}, errors.New("quality segment not found")
	}
	if segment.Released && !concentric {
		return Segment{}, errors.New("released segment cannot lose coating evidence")
	}
	segment.CoatingConcentric = concentric
	segment.UpdatedAt = e.now().UTC()
	e.segments[segmentID] = segment
	return cloneSegment(segment), nil
}

func (e *Evaluator) MarkDoseDurable(segmentID, traceID string) (Segment, error) {
	if traceID == "" {
		return Segment{}, errors.New("dose trace identity is empty")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	if !ok {
		return Segment{}, errors.New("quality segment not found")
	}
	segment.DoseTraceID = traceID
	segment.DoseDurable = true
	segment.UpdatedAt = e.now().UTC()
	e.segments[segmentID] = segment
	return cloneSegment(segment), nil
}

func (e *Evaluator) Release(segmentID string) error {
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	if !ok {
		return errors.New("quality segment not found")
	}
	if len(segment.Measurements) < e.minSources {
		return fmt.Errorf("quality segment has %d independent sources, need %d", len(segment.Measurements), e.minSources)
	}
	if !segment.DiameterStable || !segment.CoatingConcentric || !segment.DoseDurable {
		return errors.New("quality evidence is incomplete")
	}
	segment.Released = true
	segment.UpdatedAt = e.now().UTC()
	e.segments[segmentID] = segment
	return nil
}

func (e *Evaluator) SetInterlock(interlock model.Interlock) error {
	if err := interlock.Validate(); err != nil {
		return err
	}
	e.mu.Lock()
	if current, exists := e.interlocks[interlock.ID]; exists && current.Ready {
		interlock = current
	}
	e.interlocks[interlock.ID] = interlock
	e.mu.Unlock()
	return nil
}

func (e *Evaluator) Interlock(id string) (model.Interlock, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	interlock, ok := e.interlocks[id]
	return interlock, ok
}
