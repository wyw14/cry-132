package spool_test

import (
	"context"
	"errors"
	"testing"

	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/spool"
)

type recordingBinder struct {
	called bool
}

func (b *recordingBinder) AssignSpool(runID, spoolID string) (model.Run, error) {
	b.called = true
	return model.Run{ID: runID, SpoolID: spoolID}, nil
}

type failingProofs struct{}

func (failingProofs) PersistSpoolProof(context.Context, model.SpoolProof) error {
	return errors.New("clamp proof write failed")
}

func TestSpoolHandoverWaitsForDurableClampProof(t *testing.T) {
	hardware, err := spool.NewHardware([]string{"spool-a", "spool-b"}, nil)
	if err != nil {
		t.Fatal(err)
	}
	binder := &recordingBinder{}
	coordinator, err := spool.NewCoordinator(hardware, binder, failingProofs{}, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := coordinator.Handover(context.Background(), "run-1", "spool-a", "spool-b", 1, 2.5); err == nil {
		t.Fatal("handover succeeded after durable proof failed")
	}
	if binder.called {
		t.Fatal("run ownership changed before durable clamp proof")
	}
	for _, axis := range hardware.Snapshot() {
		if axis.ID == "spool-b" && axis.Running {
			t.Fatalf("new spool started before durable clamp proof: %#v", axis)
		}
	}
}
