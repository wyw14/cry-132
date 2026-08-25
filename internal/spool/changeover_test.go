package spool

import (
	"context"
	"errors"
	"path/filepath"
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/journal"
	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/run"
)

type failingProofStore struct {
	inner *JournalProofStore
	fail  bool
	calls int
}

func (f *failingProofStore) PersistSpoolProof(ctx context.Context, proof model.SpoolProof) error {
	f.calls++
	if f.fail {
		return errors.New("clamp proof write failed")
	}
	return f.inner.PersistSpoolProof(ctx, proof)
}

// TestHandoverPersistsProofBeforeStarting verifies the commit ordering: the
// handover proof (clamped + tension taken) must be durable before the new
// spool starts spinning. A failure to persist the proof must prevent the new
// axis from running and must not rebind the run.
func TestHandoverPersistsProofBeforeStarting(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	storeDir := t.TempDir()
	store, err := journal.Open(filepath.Join(storeDir, "journal"))
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	runs := run.NewManager(store, func() time.Time { return now })

	seed, err := model.NewRun("run-1", "line-1", "preform-1", 1, now)
	if err != nil {
		t.Fatalf("new run: %v", err)
	}
	if err := runs.ReplaceRecovered([]model.Run{seed}); err != nil {
		t.Fatalf("seed run: %v", err)
	}

	hardware, err := NewHardware([]string{"spool-a", "spool-b"}, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new hardware: %v", err)
	}
	// Simulate an in-flight run on spool-a: connected, clamped, under tension,
	// spinning.
	if _, err := hardware.Connect("spool-a", "run-1", 1); err != nil {
		t.Fatalf("connect a: %v", err)
	}
	if _, err := hardware.Clamp("spool-a", "run-1"); err != nil {
		t.Fatalf("clamp a: %v", err)
	}
	if _, err := hardware.TakeTension("spool-a", 2.5); err != nil {
		t.Fatalf("tension a: %v", err)
	}
	if _, err := hardware.Start("spool-a"); err != nil {
		t.Fatalf("start a: %v", err)
	}

	proofStore, err := NewJournalProofStore(store)
	if err != nil {
		t.Fatalf("new proof store: %v", err)
	}
	failing := &failingProofStore{inner: proofStore, fail: true}

	coordinator, err := NewCoordinator(hardware, runs, failing, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new coordinator: %v", err)
	}

	_, err = coordinator.Handover(context.Background(), "run-1", "spool-a", "spool-b", 1, 3.0)
	if err == nil {
		t.Fatal("handover should fail when proof persistence fails")
	}

	// The new spool must NOT be running, and the run must still be bound to the
	// old spool identity — nothing was committed because the proof never landed.
	bState := axisByID(hardware.Snapshot(), "spool-b")
	if bState.Running {
		t.Fatalf("new spool must not be running after failed handover: %+v", bState)
	}
	runState, ok := runs.Get("run-1")
	if !ok {
		t.Fatalf("run missing")
	}
	if runState.SpoolID != "" && runState.SpoolID != "spool-a" {
		t.Fatalf("run spool must not be rebound to new spool, got %q", runState.SpoolID)
	}

	// No proof should be durable.
	if _, _, readErr := proofStore.Read("run-1"); readErr == nil {
		t.Fatalf("proof must not be readable after failed persistence")
	}
	if failing.calls != 1 {
		t.Fatalf("proof persistence must be attempted exactly once, got %d", failing.calls)
	}
}

// TestHandoverRecoversAfterRestart verifies that after a successful handover,
// restarting the proof store on a fresh journal handle yields the persisted
// proof, which is what the recovery ownership gate relies on.
func TestHandoverRecoversAfterRestart(t *testing.T) {
	now := time.Date(2026, 8, 25, 12, 0, 0, 0, time.UTC)
	storeDir := t.TempDir()
	store, err := journal.Open(filepath.Join(storeDir, "journal"))
	if err != nil {
		t.Fatalf("open journal: %v", err)
	}
	runs := run.NewManager(store, func() time.Time { return now })
	seed, err := model.NewRun("run-1", "line-1", "preform-1", 1, now)
	if err != nil {
		t.Fatalf("new run: %v", err)
	}
	if err := runs.ReplaceRecovered([]model.Run{seed}); err != nil {
		t.Fatalf("seed run: %v", err)
	}
	hardware, err := NewHardware([]string{"spool-a", "spool-b"}, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new hardware: %v", err)
	}
	if _, err := hardware.Connect("spool-a", "run-1", 1); err != nil {
		t.Fatalf("connect a: %v", err)
	}
	if _, err := hardware.Clamp("spool-a", "run-1"); err != nil {
		t.Fatalf("clamp a: %v", err)
	}
	if _, err := hardware.TakeTension("spool-a", 2.5); err != nil {
		t.Fatalf("tension a: %v", err)
	}
	if _, err := hardware.Start("spool-a"); err != nil {
		t.Fatalf("start a: %v", err)
	}
	proofStore, err := NewJournalProofStore(store)
	if err != nil {
		t.Fatalf("new proof store: %v", err)
	}
	coordinator, err := NewCoordinator(hardware, runs, proofStore, func() time.Time { return now })
	if err != nil {
		t.Fatalf("new coordinator: %v", err)
	}

	proof, err := coordinator.Handover(context.Background(), "run-1", "spool-a", "spool-b", 1, 3.0)
	if err != nil {
		t.Fatalf("handover failed: %v", err)
	}
	if proof.ClampClosed != true || proof.TensionTaken != true {
		t.Fatalf("proof must be complete: %+v", proof)
	}

	// Reopen the journal as if the process restarted.
	reopened, err := journal.Open(filepath.Join(storeDir, "journal"))
	if err != nil {
		t.Fatalf("reopen journal: %v", err)
	}
	recoveredProofs, err := NewJournalProofStore(reopened)
	if err != nil {
		t.Fatalf("new recovered proof store: %v", err)
	}
	got, _, err := recoveredProofs.Read("run-1")
	if err != nil {
		t.Fatalf("recovered proof read failed: %v", err)
	}
	if got.SpoolID != "spool-b" || !got.ClampClosed || !got.TensionTaken {
		t.Fatalf("recovered proof mismatch: %+v", got)
	}
}

func axisByID(states []AxisState, id string) AxisState {
	for _, state := range states {
		if state.ID == id {
			return state
		}
	}
	return AxisState{}
}
