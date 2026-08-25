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

// CapstanStatus reports the traction-wheel (capstan) state for a run, so the
// changeover record can state the actual status of the traction wheel.
type CapstanStatus interface {
	CapstanStatus(runID string) (epoch uint64, stable bool, ok bool)
}

// DiameterLoop reports the diameter side of the diameter-and-tension closed
// loop for a run, so the changeover record can state whether the closed loop
// was intact. The held tension comes from the fixed old take-up axis.
type DiameterLoop interface {
	DiameterStable(runID string) (stable bool, ok bool)
}

type Coordinator struct {
	hardware *Hardware
	runs     RunBinder
	proofs   ProofStore
	capstan  CapstanStatus
	diameter DiameterLoop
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

// SetCapstanStatus wires the traction-wheel status port. It is optional: when
// absent, the changeover proof records the capstan status as unknown (epoch 0)
// and is rejected by PersistSpoolProof, which forces the caller to supply the
// port before any changeover can complete.
func (c *Coordinator) SetCapstanStatus(port CapstanStatus) {
	c.capstan = port
}

// SetDiameterLoop wires the diameter-and-tension closed-loop status port. It is
// optional for the same reason as SetCapstanStatus.
func (c *Coordinator) SetDiameterLoop(port DiameterLoop) {
	c.diameter = port
}

// Handover performs an automatic take-up spool change. The fixed sequence is:
//
//  1. Fix the old path. The old take-up axis must already be connected,
//     clamped, running and carrying a positive tension, so it is the fixed
//     reference before anything else happens.
//  2. Confirm the old path's tension is actually stable. The traction wheel
//     (capstan) and the diameter-and-tension closed loop are the two
//     indicators of that stability; both must be available and stable. Until
//     they are, the new path is not touched.
//  3. Only then connect the new path, clamp it and take tension on it.
//  4. Persist a handover proof that states the actual status of the take-up
//     changeover, the traction wheel and the diameter-and-tension closed loop.
//  5. Assign the run to the new spool, accelerate the new spool, stop the old
//     spool and disconnect the old path.
//
// Connecting the new path before the old path is fixed and its tension is
// stable is what previously doubled the tension and snapped the fiber: the new
// spool was already accelerating while the old clamp had not yet closed and the
// closed loop was not holding. The order below makes that unreachable.
func (c *Coordinator) Handover(ctx context.Context, runID, oldAxisID, newAxisID string, generation uint64, tension float64) (model.SpoolProof, error) {
	if ctx == nil {
		return model.SpoolProof{}, errors.New("spool handover context is nil")
	}
	if runID == "" || oldAxisID == "" || newAxisID == "" || oldAxisID == newAxisID {
		return model.SpoolProof{}, errors.New("spool handover identity is invalid")
	}
	if tension <= 0 {
		return model.SpoolProof{}, errors.New("spool handover tension must be positive")
	}
	if c.capstan == nil || c.diameter == nil {
		return model.SpoolProof{}, errors.New("spool handover status ports are not wired")
	}

	// 1. Fix the old path and confirm its tension is stable. The old axis
	//    must already be the running, tensioned path. We clamp it (ensuring
	//    the clamp is closed) and then take the same tension on it so the old
	//    path is the fixed, stable reference before the new path is touched.
	oldAxis, ok := c.hardware.Axis(oldAxisID)
	if !ok {
		return model.SpoolProof{}, fmt.Errorf("old spool axis %q not found", oldAxisID)
	}
	if !oldAxis.Connected || !oldAxis.Running || oldAxis.Tension <= 0 {
		return model.SpoolProof{}, fmt.Errorf("old spool path %q is not fixed and tensioned", oldAxisID)
	}
	if _, err := c.hardware.Clamp(oldAxisID, runID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("clamp old spool path: %w", err)
	}
	if _, err := c.hardware.TakeTension(oldAxisID, oldAxis.Tension); err != nil {
		return model.SpoolProof{}, fmt.Errorf("confirm old spool tension stable: %w", err)
	}

	// The old path is fixed, but the new path still cannot be touched until the
	// tension the old path carries is actually stable. The traction wheel
	// (capstan) and the diameter-and-tension closed loop are the two indicators
	// that the old path's tension is stable. Both must be available and stable;
	// otherwise connecting the new path would make it take tension against an
	// unanchored old path, doubling the tension and snapping the fiber. These
	// same values are the actual status the shift record must state, so they are
	// read here and recorded verbatim below.
	capstanEpoch, capstanStable, capstanOK := c.capstan.CapstanStatus(runID)
	if !capstanOK || capstanEpoch == 0 {
		return model.SpoolProof{}, fmt.Errorf("traction wheel status for run %q is unavailable", runID)
	}
	if !capstanStable {
		return model.SpoolProof{}, fmt.Errorf("traction wheel for run %q is not stable", runID)
	}
	diameterStable, diameterOK := c.diameter.DiameterStable(runID)
	if !diameterOK {
		return model.SpoolProof{}, fmt.Errorf("diameter closed loop for run %q is unavailable", runID)
	}
	if !diameterStable {
		return model.SpoolProof{}, fmt.Errorf("diameter closed loop for run %q is not stable", runID)
	}
	// The held tension of the closed loop is the tension the fixed old
	// take-up axis is carrying at the instant of changeover.
	closedLoopTension := oldAxis.Tension
	if closedLoopTension <= 0 {
		return model.SpoolProof{}, fmt.Errorf("closed-loop tension for run %q is not held", runID)
	}

	// 2. Only now connect the new path, clamp it and take tension on it.
	if _, err := c.hardware.Connect(newAxisID, runID, generation); err != nil {
		return model.SpoolProof{}, fmt.Errorf("connect new spool path: %w", err)
	}
	if _, err := c.hardware.Clamp(newAxisID, runID); err != nil {
		return model.SpoolProof{}, fmt.Errorf("clamp new spool path: %w", err)
	}
	if _, err := c.hardware.TakeTension(newAxisID, tension); err != nil {
		return model.SpoolProof{}, fmt.Errorf("take new spool tension: %w", err)
	}

	// 3. Persist the shift record stating the actual status of all three
	//    subsystems at the instant of changeover.
	proof := model.SpoolProof{
		ProofID:           uuid.NewString(),
		RunID:             runID,
		SpoolID:           newAxisID,
		PreviousID:        oldAxisID,
		ClampClosed:       true,
		TensionTaken:      true,
		CapstanEpoch:      capstanEpoch,
		CapstanStable:     capstanStable,
		DiameterStable:    diameterStable,
		ClosedLoopTension: closedLoopTension,
		RecordedAt:        c.now().UTC(),
	}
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
