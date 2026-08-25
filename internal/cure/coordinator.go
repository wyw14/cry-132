package cure

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/quality"
)

type TraceStore interface {
	PersistDose(context.Context, model.DoseTrace) error
}

type QualityGate interface {
	MarkDoseDurable(segmentID, traceID string) (quality.Segment, error)
	Release(segmentID string) error
}

type Coordinator struct {
	accumulator *Accumulator
	store       TraceStore
	quality     QualityGate
}

func NewCoordinator(accumulator *Accumulator, store TraceStore, quality QualityGate) (*Coordinator, error) {
	if accumulator == nil || store == nil || quality == nil {
		return nil, errors.New("cure coordinator dependency is nil")
	}
	return &Coordinator{accumulator: accumulator, store: store, quality: quality}, nil
}

func (c *Coordinator) AddDose(runID, segmentID string, drawEpoch uint64, dose float64, observedAt time.Time) (Window, error) {
	return c.accumulator.Add(runID, segmentID, drawEpoch, dose, observedAt)
}

func (c *Coordinator) CommitRelease(ctx context.Context, segmentID string) (model.DoseTrace, error) {
	if ctx == nil {
		return model.DoseTrace{}, errors.New("cure release context is nil")
	}
	trace, err := c.accumulator.Trace(segmentID)
	if err != nil {
		return model.DoseTrace{}, err
	}
	if err := c.store.PersistDose(ctx, trace); err != nil {
		return model.DoseTrace{}, fmt.Errorf("persist UV dose trace: %w", err)
	}
	if _, err := c.quality.MarkDoseDurable(segmentID, trace.TraceID); err != nil {
		return model.DoseTrace{}, fmt.Errorf("mark UV dose durable: %w", err)
	}
	if err := c.quality.Release(segmentID); err != nil {
		return model.DoseTrace{}, fmt.Errorf("release quality segment: %w", err)
	}
	c.accumulator.Reset(segmentID)
	return trace, nil
}

func (c *Coordinator) Window(segmentID string) (Window, bool) {
	c.accumulator.mu.Lock()
	defer c.accumulator.mu.Unlock()
	window, ok := c.accumulator.windows[segmentID]
	return window, ok
}
