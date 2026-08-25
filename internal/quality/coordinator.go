package quality

import (
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/wyw14/cry-132/internal/model"
)

type Evaluator struct {
	mu         sync.Mutex
	segments   map[string]Segment
	interlocks map[string]model.Interlock
	minSources int
	now        func() time.Time
}

func NewEvaluator(minSources int, now func() time.Time) (*Evaluator, error) {
	if minSources < 2 {
		return nil, errors.New("quality evaluator needs independent sources")
	}
	if now == nil {
		now = time.Now
	}
	return &Evaluator{
		segments:   make(map[string]Segment),
		interlocks: make(map[string]model.Interlock),
		minSources: minSources,
		now:        now,
	}, nil
}

func (e *Evaluator) Begin(runID, segmentID string, drawEpoch uint64) (Segment, error) {
	if runID == "" || segmentID == "" || drawEpoch == 0 {
		return Segment{}, errors.New("quality segment identity is incomplete")
	}
	e.mu.Lock()
	defer e.mu.Unlock()
	if _, exists := e.segments[segmentID]; exists {
		return Segment{}, fmt.Errorf("quality segment %s already exists", segmentID)
	}
	segment := Segment{
		RunID:        runID,
		SegmentID:    segmentID,
		DrawEpoch:    drawEpoch,
		Measurements: make(map[string]model.Measurement),
		UpdatedAt:    e.now().UTC(),
	}
	e.segments[segmentID] = segment
	return cloneSegment(segment), nil
}

func (e *Evaluator) AddMeasurements(segmentID string, measurements ...model.Measurement) (Segment, error) {
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	if !ok {
		return Segment{}, errors.New("quality segment not found")
	}
	if segment.Released {
		return Segment{}, errors.New("quality segment is already released")
	}
	for _, measurement := range measurements {
		if err := measurement.Validate(); err != nil {
			return Segment{}, err
		}
		if measurement.RunID != segment.RunID || measurement.SegmentID != segmentID {
			return Segment{}, errors.New("measurement does not match quality segment")
		}
		key := measurement.SourceID + ":" + measurement.Metric
		current, exists := segment.Measurements[key]
		if !exists || measurement.ObservedAt.After(current.ObservedAt) {
			segment.Measurements[key] = measurement
		}
	}
	segment.UpdatedAt = e.now().UTC()
	e.segments[segmentID] = segment
	return cloneSegment(segment), nil
}

func (e *Evaluator) IndependentSourceCount(segmentID string) int {
	e.mu.Lock()
	defer e.mu.Unlock()
	return len(e.segments[segmentID].Measurements)
}

func (e *Evaluator) Segment(segmentID string) (Segment, bool) {
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	return cloneSegment(segment), ok
}

func (e *Evaluator) Ready(segmentID string) bool {
	e.mu.Lock()
	defer e.mu.Unlock()
	segment, ok := e.segments[segmentID]
	if !ok || len(segment.Measurements) < e.minSources {
		return false
	}
	return segment.DiameterStable && segment.CoatingConcentric && segment.DoseDurable
}
