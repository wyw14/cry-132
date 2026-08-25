package model

import (
	"errors"
	"fmt"
	"time"
)

type RunPhase string

const (
	PhaseLoading   RunPhase = "loading"
	PhaseHeating   RunPhase = "heating"
	PhaseThreading RunPhase = "threading"
	PhaseDrawing   RunPhase = "drawing"
	PhaseSpooling  RunPhase = "spooling"
	PhaseTailing   RunPhase = "tailing"
	PhaseComplete  RunPhase = "complete"
	PhaseCancelled RunPhase = "cancelled"
)

var phaseOrder = map[RunPhase]int{
	PhaseLoading:   0,
	PhaseHeating:   1,
	PhaseThreading: 2,
	PhaseDrawing:   3,
	PhaseSpooling:  4,
	PhaseTailing:   5,
	PhaseComplete:  6,
	PhaseCancelled: 7,
}

type Run struct {
	ID                string    `json:"id"`
	LineID            string    `json:"line_id"`
	PreformID         string    `json:"preform_id"`
	PreformGeneration uint64    `json:"preform_generation"`
	DrawEpoch         uint64    `json:"draw_epoch"`
	CommandEpoch      uint64    `json:"command_epoch"`
	SpoolID           string    `json:"spool_id"`
	Phase             RunPhase  `json:"phase"`
	Cancelled         bool      `json:"cancelled"`
	UpdatedAt         time.Time `json:"updated_at"`
}

func NewRun(id, lineID, preformID string, generation uint64, now time.Time) (Run, error) {
	if id == "" || lineID == "" || preformID == "" {
		return Run{}, errors.New("run identity is incomplete")
	}
	if generation == 0 {
		return Run{}, errors.New("preform generation must be positive")
	}
	return Run{
		ID:                id,
		LineID:            lineID,
		PreformID:         preformID,
		PreformGeneration: generation,
		DrawEpoch:         1,
		CommandEpoch:      1,
		Phase:             PhaseLoading,
		UpdatedAt:         now.UTC(),
	}, nil
}

func (r Run) Validate() error {
	if r.ID == "" || r.LineID == "" || r.PreformID == "" {
		return errors.New("run identity is incomplete")
	}
	if r.PreformGeneration == 0 || r.DrawEpoch == 0 || r.CommandEpoch == 0 {
		return errors.New("run generation is invalid")
	}
	if _, ok := phaseOrder[r.Phase]; !ok {
		return fmt.Errorf("unknown run phase %q", r.Phase)
	}
	if r.Cancelled && r.Phase != PhaseCancelled {
		return errors.New("cancelled run must use cancelled phase")
	}
	return nil
}

func CanTransition(from, to RunPhase) bool {
	if from == PhaseCancelled || from == PhaseComplete {
		return false
	}
	if to == PhaseCancelled {
		return true
	}
	left, leftOK := phaseOrder[from]
	right, rightOK := phaseOrder[to]
	return leftOK && rightOK && right == left+1
}

func (r Run) Advance(to RunPhase, now time.Time) (Run, error) {
	if !CanTransition(r.Phase, to) {
		return Run{}, fmt.Errorf("cannot move run %s from %s to %s", r.ID, r.Phase, to)
	}
	r.Phase = to
	r.UpdatedAt = now.UTC()
	if to == PhaseCancelled {
		r.Cancelled = true
	}
	return r, nil
}

func (r Run) WithSpool(spoolID string, now time.Time) (Run, error) {
	if spoolID == "" {
		return Run{}, errors.New("spool identity is empty")
	}
	r.SpoolID = spoolID
	r.UpdatedAt = now.UTC()
	return r, nil
}

func (r Run) NextDrawEpoch(now time.Time) Run {
	r.DrawEpoch++
	r.CommandEpoch++
	r.UpdatedAt = now.UTC()
	return r
}
