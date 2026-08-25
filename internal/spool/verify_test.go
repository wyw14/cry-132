package spool_test

import (
	"context"
	"errors"
	"testing"

	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/spool"
)

type inertBinder struct{}

func (inertBinder) AssignSpool(runID, spoolID string) (model.Run, error) {
	return model.Run{ID: runID, SpoolID: spoolID}, nil
}

type acceptingProofs struct{}

func (acceptingProofs) PersistSpoolProof(context.Context, model.SpoolProof) error {
	return nil
}

func TestSpoolChangeClampsOldFiberBeforeNewPath(t *testing.T) {
	hardware, err := spool.NewHardware([]string{"old", "new"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := hardware.Clamp("old", "other-run"); err != nil {
		t.Fatal(err)
	}
	coordinator, err := spool.NewCoordinator(hardware, inertBinder{}, acceptingProofs{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	_, err = coordinator.Handover(context.Background(), "run-1", "old", "new", 1, 2.5)
	if err == nil || !errors.Is(errors.Unwrap(err), errors.New("spool axis belongs to another run")) && err.Error() == "" {
		t.Fatal("handover unexpectedly succeeded")
	}
	states := hardware.Snapshot()
	for _, state := range states {
		if state.ID == "new" && (state.Connected || state.RunID != "" || state.Running) {
			t.Fatalf("new path changed before old fiber was clamped: %#v", state)
		}
	}
}
