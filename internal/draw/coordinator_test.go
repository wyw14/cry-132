package draw

import (
	"context"
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/capstan"
	"github.com/wyw14/cry-132/internal/furnace"
)

// newTestCoordinator wires the draw coordinator to the real in-memory furnace
// and capstan controllers, mirroring the production wiring in service.Open.
func newTestCoordinator(t *testing.T) (*Coordinator, *furnace.Controller, *capstan.Controller) {
	t.Helper()
	now := time.Now
	furnaceCtrl, err := furnace.NewController("draw-furnace-1", now)
	if err != nil {
		t.Fatalf("new furnace: %v", err)
	}
	capstanCtrl := capstan.NewController(now)
	coord, err := NewCoordinator(furnaceCtrl, capstanCtrl, now)
	if err != nil {
		t.Fatalf("new draw coordinator: %v", err)
	}
	return coord, furnaceCtrl, capstanCtrl
}

// TestRunLifecycleContextStopsFurnaceRamp guards fix #1: the furnace ramp must
// be bound to the run lifecycle context. Cancelling the run context alone has to
// stop the ramp even before an explicit draw.Cancel. With the old
// context.Background() coupling this blocks until the ramp times out.
func TestRunLifecycleContextStopsFurnaceRamp(t *testing.T) {
	coord, furnaceCtrl, _ := newTestCoordinator(t)

	if err := furnaceCtrl.Bind("run-1", 1); err != nil {
		t.Fatalf("bind furnace: %v", err)
	}
	parent, parentCancel := context.WithCancel(context.Background())
	defer parentCancel()

	// An unreachable target so the ramp cannot complete on its own within the
	// test window; only cancellation can end it.
	if _, err := coord.Start(parent, "run-1", 1, 1, 1e6, 5.0); err != nil {
		t.Fatalf("start draw: %v", err)
	}
	if rampID := furnaceCtrl.Snapshot().RampID; rampID == "" {
		t.Fatalf("furnace ramp not active after draw start")
	}

	// Let the ramp advance at least one tick so we know it was alive.
	time.Sleep(20 * time.Millisecond)
	if furnaceCtrl.Snapshot().Current <= 0 {
		t.Fatalf("furnace ramp did not advance before cancel")
	}

	// Cancel only the run lifecycle context — mirrors service.cancelRun firing
	// the stored run cancel before touching draw.Cancel.
	parentCancel()

	timeout, timeoutCancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer timeoutCancel()
	if err := furnaceCtrl.WaitRamp(timeout); err != nil {
		t.Fatalf("furnace ramp did not stop after run context cancel: %v", err)
	}
	stopped := furnaceCtrl.Snapshot()
	if stopped.RampID != "" {
		t.Fatalf("furnace ramp still active after cancel: %q", stopped.RampID)
	}
	// After the ramp goroutine has exited, the temperature must not climb
	// any further along the retired run's heating curve.
	time.Sleep(30 * time.Millisecond)
	if after := furnaceCtrl.Snapshot(); after.Current != stopped.Current {
		t.Fatalf("furnace continued ramping after cancel: stopped=%.1f now=%.1f",
			stopped.Current, after.Current)
	}
}

// TestCancelRetiresFurnaceRampAndCapstan guards fix #2: an explicit draw.Cancel
// must retire both the furnace ramp and the capstan command and mark the draw
// state cancelled, so no retired-run heating setpoints survive.
func TestCancelRetiresFurnaceRampAndCapstan(t *testing.T) {
	coord, furnaceCtrl, capstanCtrl := newTestCoordinator(t)

	runID := "run-1"
	if err := furnaceCtrl.Bind(runID, 1); err != nil {
		t.Fatalf("bind furnace: %v", err)
	}
	parent, parentCancel := context.WithCancel(context.Background())
	defer parentCancel()

	if _, err := coord.Start(parent, runID, 1, 1, 1e6, 5.0); err != nil {
		t.Fatalf("start draw: %v", err)
	}
	if rampID := furnaceCtrl.Snapshot().RampID; rampID == "" {
		t.Fatalf("furnace ramp not active after draw start")
	}
	if _, ok := capstanCtrl.Current(runID); !ok {
		t.Fatalf("capstan command not active after draw start")
	}

	// Mirror service.cancelRun: cancel the run context, then draw.Cancel.
	parentCancel()
	if _, err := coord.Cancel(runID); err != nil {
		t.Fatalf("cancel draw: %v", err)
	}

	timeout, timeoutCancel := context.WithTimeout(context.Background(), 500*time.Millisecond)
	defer timeoutCancel()
	if err := furnaceCtrl.WaitRamp(timeout); err != nil {
		t.Fatalf("furnace ramp did not stop after draw cancel: %v", err)
	}
	if got := furnaceCtrl.Snapshot().RampID; got != "" {
		t.Fatalf("furnace ramp still active after cancel: %q", got)
	}
	if _, ok := capstanCtrl.Current(runID); ok {
		t.Fatalf("capstan command still active after cancel")
	}
	state, ok := coord.State(runID)
	if !ok {
		t.Fatalf("draw state missing after cancel")
	}
	if state.Active || !state.Cancelled {
		t.Fatalf("draw state not retired: active=%v cancelled=%v", state.Active, state.Cancelled)
	}
}
