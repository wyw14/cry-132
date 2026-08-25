package cure

import (
	"errors"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/model"
)

type Window struct {
	TraceID     string    `json:"trace_id"`
	RunID       string    `json:"run_id"`
	SegmentID   string    `json:"segment_id"`
	DrawEpoch   uint64    `json:"draw_epoch"`
	MilliJoules float64   `json:"millijoules"`
	StartedAt   time.Time `json:"started_at"`
	LastAt      time.Time `json:"last_at"`
}

type Accumulator struct {
	mu      sync.Mutex
	windows map[string]Window
}

func NewAccumulator() *Accumulator {
	return &Accumulator{windows: make(map[string]Window)}
}

func (a *Accumulator) Add(runID, segmentID string, drawEpoch uint64, dose float64, observedAt time.Time) (Window, error) {
	if runID == "" || segmentID == "" || drawEpoch == 0 || dose <= 0 || observedAt.IsZero() {
		return Window{}, errors.New("UV dose sample is invalid")
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	window := a.windows[segmentID]
	if window.TraceID == "" || window.DrawEpoch != drawEpoch {
		window = Window{
			TraceID:   uuid.NewString(),
			RunID:     runID,
			SegmentID: segmentID,
			DrawEpoch: drawEpoch,
			StartedAt: observedAt.UTC(),
		}
	}
	if window.RunID != runID || window.DrawEpoch != drawEpoch {
		return Window{}, errors.New("UV dose sample belongs to another window")
	}
	if !window.LastAt.IsZero() && !observedAt.After(window.LastAt) {
		return Window{}, errors.New("UV dose samples must be ordered")
	}
	window.MilliJoules += dose
	window.LastAt = observedAt.UTC()
	a.windows[segmentID] = window
	return window, nil
}

func (a *Accumulator) Trace(segmentID string) (model.DoseTrace, error) {
	a.mu.Lock()
	defer a.mu.Unlock()
	window, ok := a.windows[segmentID]
	if !ok || window.LastAt.IsZero() || !window.LastAt.After(window.StartedAt) {
		return model.DoseTrace{}, errors.New("UV dose window is incomplete")
	}
	trace := model.DoseTrace{
		TraceID:     window.TraceID,
		RunID:       window.RunID,
		SegmentID:   window.SegmentID,
		DrawEpoch:   window.DrawEpoch,
		MilliJoules: window.MilliJoules,
		StartedAt:   window.StartedAt,
		EndedAt:     window.LastAt,
	}
	return trace, trace.Validate()
}

func (a *Accumulator) Reset(segmentID string) {
	a.mu.Lock()
	delete(a.windows, segmentID)
	a.mu.Unlock()
}
