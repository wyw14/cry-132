package diameter_test

import (
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/diameter"
	"github.com/wyw14/cry-132/internal/model"
)

func TestDrawSpeedEpochResetsDiameterStabilityWindow(t *testing.T) {
	coordinator, err := diameter.NewCoordinator(diameter.Policy{
		Nominal: 125, Tolerance: 0.5, RequiredDuration: time.Minute,
		MaximumGap: 30 * time.Second, MinimumSamples: 3,
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC()
	for index, observedAt := range []time.Time{start, start.Add(20 * time.Second), start.Add(40 * time.Second)} {
		if _, err := coordinator.Ingest(model.DiameterSample{
			GaugeID: "gauge-1", RunID: "run-1", DrawEpoch: 1, Microns: 125, ObservedAt: observedAt,
		}); err != nil {
			t.Fatalf("epoch one sample %d: %v", index, err)
		}
	}
	window, err := coordinator.Ingest(model.DiameterSample{
		GaugeID: "gauge-1", RunID: "run-1", DrawEpoch: 2, Microns: 125, ObservedAt: start.Add(65 * time.Second),
	})
	if err != nil {
		t.Fatal(err)
	}
	if window.Stable || len(window.Samples) != 1 || window.DrawEpoch != 2 {
		t.Fatalf("speed epoch reused prior diameter evidence: %#v", window)
	}
}
