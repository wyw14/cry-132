package furnace_test

import (
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/furnace"
)

func TestThreadingReadinessPreservesPurgeFailure(t *testing.T) {
	controller, err := furnace.NewController("furnace-1", nil)
	if err != nil {
		t.Fatal(err)
	}
	err = controller.Restore(furnace.State{
		DeviceID: "furnace-1", RunID: "run-1", Generation: 1,
		Target: 2000, Current: 2000, PurgeError: "flow below minimum",
	})
	if err != nil {
		t.Fatal(err)
	}
	interlock := controller.ThreadingReadiness()
	if interlock.Ready || interlock.Reason == "" || interlock.UpdatedAt.Before(time.Now().Add(-time.Minute)) {
		t.Fatalf("purge failure was hidden by furnace readiness: %#v", interlock)
	}
}
