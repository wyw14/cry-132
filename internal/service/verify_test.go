package service_test

import (
	"context"
	"testing"

	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/service"
)

func TestRecoveryLoadsLineGenerationBeforeTakeup(t *testing.T) {
	directory := t.TempDir()
	runtime, err := service.Open(service.DefaultConfig(directory))
	if err != nil {
		t.Fatal(err)
	}
	operation, err := runtime.Execute(context.Background(), service.OperationRequest{
		Kind: "start_run", LineID: "line-1", PreformID: "preform-1", Generation: 1,
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := runtime.Execute(context.Background(), service.OperationRequest{
		Kind: "change_spool", RunID: operation.RunID, OldSpoolID: "spool-a", NewSpoolID: "spool-b", Tension: 2.5,
	}); err != nil {
		t.Fatal(err)
	}
	if err := runtime.Store().WriteSnapshot("runs", map[string]any{
		"runs": []model.Run{{
			ID: operation.RunID, LineID: "line-1", PreformID: "preform-1", PreformGeneration: 1,
			DrawEpoch: 1, CommandEpoch: 1, SpoolID: "spool-a", Phase: model.PhaseHeating,
		}},
	}); err != nil {
		t.Fatal(err)
	}
	if _, err := service.Open(service.DefaultConfig(directory)); err == nil {
		t.Fatal("recovery started takeup before validating run and spool generation")
	}
}
