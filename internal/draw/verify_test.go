package draw_test

import (
	"context"
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/capstan"
	"github.com/wyw14/cry-132/internal/draw"
	"github.com/wyw14/cry-132/internal/furnace"
)

func TestCancelledDrawStopsFurnaceRampWorker(t *testing.T) {
	furnaceController, err := furnace.NewController("furnace-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := furnaceController.Bind("run-1", 1); err != nil {
		t.Fatal(err)
	}
	drawController, err := draw.NewCoordinator(furnaceController, capstan.NewController(nil), nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := drawController.Start(context.Background(), "run-1", 1, 1, 1000, 10); err != nil {
		t.Fatal(err)
	}
	time.Sleep(12 * time.Millisecond)
	if _, err := drawController.Cancel("run-1"); err != nil {
		t.Fatal(err)
	}
	time.Sleep(10 * time.Millisecond)
	stopped := furnaceController.Snapshot().Current
	time.Sleep(30 * time.Millisecond)
	final := furnaceController.Snapshot()
	if final.Current != stopped || final.RampID != "" {
		t.Fatalf("furnace continued after draw cancellation: stopped=%.1f final=%#v", stopped, final)
	}
}
