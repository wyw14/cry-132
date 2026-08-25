package spool

import (
	"context"
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/model"
)

type stubRunBinder struct {
	run    model.Run
	spools map[string]string
	err    error
}

func (s *stubRunBinder) AssignSpool(runID, spoolID string) (model.Run, error) {
	if s.err != nil {
		return model.Run{}, s.err
	}
	s.spools[runID] = spoolID
	return s.run, nil
}

type stubProofStore struct {
	proofs []model.SpoolProof
	err    error
}

func (s *stubProofStore) PersistSpoolProof(_ context.Context, proof model.SpoolProof) error {
	if s.err != nil {
		return s.err
	}
	s.proofs = append(s.proofs, proof)
	return nil
}

type stubCapstan struct {
	epoch  uint64
	stable bool
	ok     bool
}

func (s *stubCapstan) CapstanStatus(_ string) (uint64, bool, bool) {
	return s.epoch, s.stable, s.ok
}

type stubDiameter struct {
	stable bool
	ok     bool
}

func (s *stubDiameter) DiameterStable(_ string) (bool, bool) {
	return s.stable, s.ok
}

func newTestCoordinator(t *testing.T, capstan CapstanStatus, diameter DiameterLoop) (*Coordinator, *Hardware, *stubRunBinder, *stubProofStore) {
	t.Helper()
	now := func() time.Time { return time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC) }
	hardware, err := NewHardware([]string{"spool-a", "spool-b"}, now)
	if err != nil {
		t.Fatal(err)
	}
	runs := &stubRunBinder{spools: make(map[string]string)}
	proofs := &stubProofStore{}
	coordinator, err := NewCoordinator(hardware, runs, proofs, now)
	if err != nil {
		t.Fatal(err)
	}
	coordinator.SetCapstanStatus(capstan)
	coordinator.SetDiameterLoop(diameter)
	return coordinator, hardware, runs, proofs
}

// primeRunningAxis makes an axis the running, tensioned take-up path so the
// handover has a real old path to fix. This mirrors what a live draw line
// leaves behind before a changeover.
func primeRunningAxis(t *testing.T, hardware *Hardware, axisID, runID string, generation uint64, tension float64) {
	t.Helper()
	if _, err := hardware.Connect(axisID, runID, generation); err != nil {
		t.Fatal(err)
	}
	if _, err := hardware.Clamp(axisID, runID); err != nil {
		t.Fatal(err)
	}
	if _, err := hardware.TakeTension(axisID, tension); err != nil {
		t.Fatal(err)
	}
	if _, err := hardware.Start(axisID); err != nil {
		t.Fatal(err)
	}
}

func TestHandoverConnectsNewPathOnlyAfterOldPathFixedAndStable(t *testing.T) {
	capstan := &stubCapstan{epoch: 1, stable: true, ok: true}
	diameter := &stubDiameter{stable: true, ok: true}
	coordinator, hardware, runs, proofs := newTestCoordinator(t, capstan, diameter)

	const runID = "run-1"
	const oldTension = 4.2
	primeRunningAxis(t, hardware, "spool-a", runID, 1, oldTension)

	proof, err := coordinator.Handover(context.Background(), runID, "spool-a", "spool-b", 2, oldTension)
	if err != nil {
		t.Fatalf("handover failed: %v", err)
	}

	// The new path must end up running and the old path disconnected.
	newAxis, _ := hardware.Axis("spool-b")
	if !newAxis.Connected || !newAxis.ClampClosed || !newAxis.Running || newAxis.Tension != oldTension {
		t.Fatalf("new spool not running with stable tension: %#v", newAxis)
	}
	oldAxis, _ := hardware.Axis("spool-a")
	if oldAxis.Connected || oldAxis.Running || oldAxis.Tension != 0 {
		t.Fatalf("old spool was not released: %#v", oldAxis)
	}
	if runs.spools[runID] != "spool-b" {
		t.Fatalf("run was not reassigned to new spool, got %q", runs.spools[runID])
	}

	// The proof must record all three subsystems' actual status.
	if proof.SpoolID != "spool-b" || proof.PreviousID != "spool-a" {
		t.Fatalf("proof identity wrong: %#v", proof)
	}
	if !proof.ClampClosed || !proof.TensionTaken {
		t.Fatalf("proof missing take-up status: %#v", proof)
	}
	if proof.CapstanEpoch != 1 || !proof.CapstanStable {
		t.Fatalf("proof missing traction-wheel status: %#v", proof)
	}
	if !proof.DiameterStable || proof.ClosedLoopTension != oldTension {
		t.Fatalf("proof missing diameter-and-tension closed-loop status: %#v", proof)
	}
	if len(proofs.proofs) != 1 || proofs.proofs[0].ProofID != proof.ProofID {
		t.Fatalf("proof not persisted: %#v", proofs.proofs)
	}
}

func TestHandoverRefusesNewPathBeforeOldPathFixed(t *testing.T) {
	capstan := &stubCapstan{epoch: 1, stable: true, ok: true}
	diameter := &stubDiameter{stable: true, ok: true}
	coordinator, hardware, _, _ := newTestCoordinator(t, capstan, diameter)

	const runID = "run-1"
	// spool-a is connected and clamped but NOT running and NOT tensioned: the
	// old path is not the fixed, stable reference. The handover must refuse to
	// touch the new path.
	if _, err := hardware.Connect("spool-a", runID, 1); err != nil {
		t.Fatal(err)
	}
	if _, err := hardware.Clamp("spool-a", runID); err != nil {
		t.Fatal(err)
	}

	_, err := coordinator.Handover(context.Background(), runID, "spool-a", "spool-b", 2, 4.2)
	if err == nil {
		t.Fatal("handover must fail when old path is not fixed and tensioned")
	}

	// The new path must remain untouched — the bug was that the new spool was
	// already accelerating while the old clamp was still open.
	newAxis, _ := hardware.Axis("spool-b")
	if newAxis.Connected || newAxis.ClampClosed || newAxis.Running {
		t.Fatalf("new spool was touched before old path was fixed: %#v", newAxis)
	}
}

func TestHandoverRequiresTensionStableBeforeNewPath(t *testing.T) {
	const runID = "run-1"
	const oldTension = 4.2

	// The traction wheel and the diameter-and-tension closed loop are the two
	// indicators that the old path's tension is stable. Until both are available
	// and stable, the new path must not be touched and no proof may persist —
	// the bug was that an unstable closed loop let the new spool accelerate
	// while the old clamp had not yet closed, doubling the tension and snapping
	// the fiber.
	tests := []struct {
		name     string
		capstan  CapstanStatus
		diameter DiameterLoop
		wantErr  bool
	}{
		{
			name:     "capstan status unavailable",
			capstan:  &stubCapstan{epoch: 0, stable: false, ok: false},
			diameter: &stubDiameter{stable: true, ok: true},
			wantErr:  true,
		},
		{
			name:     "diameter status unavailable",
			capstan:  &stubCapstan{epoch: 1, stable: true, ok: true},
			diameter: &stubDiameter{stable: false, ok: false},
			wantErr:  true,
		},
		{
			name:     "capstan unstable blocks new path",
			capstan:  &stubCapstan{epoch: 1, stable: false, ok: true},
			diameter: &stubDiameter{stable: true, ok: true},
			wantErr:  true,
		},
		{
			name:     "diameter closed loop unstable blocks new path",
			capstan:  &stubCapstan{epoch: 1, stable: true, ok: true},
			diameter: &stubDiameter{stable: false, ok: true},
			wantErr:  true,
		},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			coordinator, hardware, _, proofs := newTestCoordinator(t, tt.capstan, tt.diameter)
			primeRunningAxis(t, hardware, "spool-a", runID, 1, oldTension)
			_, err := coordinator.Handover(context.Background(), runID, "spool-a", "spool-b", 2, oldTension)
			if tt.wantErr && err == nil {
				t.Fatal("handover must fail when the old path tension is not confirmed stable")
			}
			if !tt.wantErr && err != nil {
				t.Fatalf("handover failed unexpectedly: %v", err)
			}
			if tt.wantErr {
				if len(proofs.proofs) != 0 {
					t.Fatalf("proof must not be persisted before tension is stable: %#v", proofs.proofs)
				}
				// The new path must remain untouched — the bug was that the new
				// spool was already accelerating while the old clamp was open.
				newAxis, _ := hardware.Axis("spool-b")
				if newAxis.Connected || newAxis.ClampClosed || newAxis.Running {
					t.Fatalf("new spool was touched before tension was stable: %#v", newAxis)
				}
			}
		})
	}
}

func TestHandoverRefusesWithoutStatusPortsWired(t *testing.T) {
	now := func() time.Time { return time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC) }
	hardware, err := NewHardware([]string{"spool-a", "spool-b"}, now)
	if err != nil {
		t.Fatal(err)
	}
	coordinator, err := NewCoordinator(hardware, &stubRunBinder{spools: make(map[string]string)}, &stubProofStore{}, now)
	if err != nil {
		t.Fatal(err)
	}
	primeRunningAxis(t, hardware, "spool-a", "run-1", 1, 4.2)
	_, err = coordinator.Handover(context.Background(), "run-1", "spool-a", "spool-b", 2, 4.2)
	if err == nil {
		t.Fatal("handover must fail when status ports are not wired")
	}
}
