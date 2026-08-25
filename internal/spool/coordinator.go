package spool

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/model"
)

type RunBinder interface {
	AssignSpool(runID, spoolID string) (model.Run, error)
}

type ProofStore interface {
	PersistSpoolProof(context.Context, model.SpoolProof) error
}

type Coordinator struct {
	hardware *Hardware
	runs     RunBinder
	proofs   ProofStore
	now      func() time.Time
}

func NewCoordinator(hardware *Hardware, runs RunBinder, proofs ProofStore, now func() time.Time) (*Coordinator, error) {
	if hardware == nil || runs == nil || proofs == nil {
		return nil, errors.New("spool coordinator dependency is nil")
	}
	if now == nil {
		now = time.Now
	}
	return &Coordinator{hardware: hardware, runs: runs, proofs: proofs, now: now}, nil
}

func (c *Coordinator) Handover(ctx context.Context, runID, oldAxisID, newAxisID string, generation uint64, tension float64) (model.SpoolProof, error) {
	if ctx == nil {
		return model.SpoolProof{}, errors.New("spool handover context is nil")
	}
	if runID == "" || oldAxisID == "" || newAxisID == "" || oldAxisID == newAxisID {
		return model.SpoolProof{}, errors.New("spool handover identity is invalid")
	}
	if _, err := c.hardware.Clamp(oldAxisID, runID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("clamp old spool path: %w", err)
	}
	if _, err := c.hardware.Connect(newAxisID, runID, generation); err != nil {
		return model.SpoolProof{}, fmt.Errorf("connect new spool path: %w", err)
	}
	if _, err := c.hardware.Clamp(newAxisID, runID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("clamp new spool path: %w", err)
	}
	if _, err := c.hardware.TakeTension(newAxisID, tension); err != nil {
		return model.SpoolProof{}, fmt.Errorf("take new spool tension: %w", err)
	}
	proof := model.SpoolProof{
		ProofID:      uuid.NewString(),
		RunID:        runID,
		SpoolID:      newAxisID,
		PreviousID:   oldAxisID,
		ClampClosed:  true,
		TensionTaken: true,
		RecordedAt:   c.now().UTC(),
	}
	// The proof is the durable handover commit point: it records that the new
	// spool is clamped and has taken tension. It must be persisted BEFORE the
	// run is rebound or any axis is started, otherwise a crash after AssignSpool
	// (or after the new axis starts spinning) but before the proof is durable
	// leaves a running spool whose ownership cannot be verified on recovery.
	if err := c.proofs.PersistSpoolProof(ctx, proof); err != nil {
		return model.SpoolProof{}, fmt.Errorf("persist spool handover proof: %w", err)
	}
	if _, err := c.runs.AssignSpool(runID, newAxisID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("assign new spool to run: %w", err)
	}
	if _, err := c.hardware.Start(newAxisID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("start new spool: %w", err)
	}
	if _, err := c.hardware.Stop(oldAxisID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("stop old spool: %w", err)
	}
	if _, err := c.hardware.Disconnect(oldAxisID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("disconnect old spool: %w", err)
	}
	return proof, nil
}

func (c *Coordinator) Hardware() *Hardware {
	return c.hardware
}
