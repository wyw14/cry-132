package diameter_test

import (
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/diameter"
	"github.com/wyw14/cry-132/internal/model"
)

func TestDiameterStabilityBreaksOnGaugeGap(t *testing.T) {
	coordinator, err := diameter.NewCoordinator(diameter.Policy{
		Nominal:          125,
		Tolerance:        0.5,
		RequiredDuration: time.Minute,
		MaximumGap:       20 * time.Second,
		MinimumSamples:   3,
	})
	if err != nil {
		t.Fatal(err)
	}
	start := time.Now().UTC()
	for _, observedAt := range []time.Time{start, start.Add(10 * time.Second), start.Add(100 * time.Second)} {
		window, err := coordinator.Ingest(model.DiameterSample{
			GaugeID: "gauge-1", RunID: "run-1", DrawEpoch: 1, Microns: 125, ObservedAt: observedAt,
		})
		if err != nil {
			t.Fatal(err)
		}
		if observedAt == start.Add(100*time.Second) && (window.Stable || len(window.Samples) != 1) {
			t.Fatalf("gauge gap remained in stable window: %#v", window)
		}
	}
}
