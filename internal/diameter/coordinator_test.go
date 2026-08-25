package diameter

import (
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/model"
)

func testPolicy() Policy {
	return Policy{
		Nominal:          125,
		Tolerance:        0.7,
		RequiredDuration: 500 * time.Millisecond,
		MaximumGap:       200 * time.Millisecond,
		MinimumSamples:   3,
	}
}

func sampleAt(runID string, epoch uint64, microns float64, at time.Time) model.DiameterSample {
	return model.DiameterSample{
		GaugeID:    "gauge-1",
		RunID:      runID,
		DrawEpoch:  epoch,
		Microns:    microns,
		ObservedAt: at,
	}
}

func TestIngestDoesNotStabilizeAcrossGap(t *testing.T) {
	coordinator, err := NewCoordinator(testPolicy())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)

	// Steady, in-tolerance samples during the constant-velocity segment.
	for i := 0; i < 12; i++ {
		window, err := coordinator.Ingest(sampleAt("run-1", 1, 125, start.Add(time.Duration(i)*50*time.Millisecond)))
		if err != nil {
			t.Fatalf("ingest steady sample %d: %v", i, err)
		}
		if i >= 10 && !window.Stable {
			t.Fatalf("expected steady segment to be stable after sample %d", i)
		}
		if i >= 10 && len(window.Samples) != i+1 {
			t.Fatalf("expected %d samples before the gap, got %d", i+1, len(window.Samples))
		}
	}

	// Online diameter gauge goes silent for 90 seconds — far beyond MaximumGap.
	// The first reading after recovery lands back inside tolerance.
	recovered := start.Add(90 * time.Second)
	window, err := coordinator.Ingest(sampleAt("run-1", 1, 125, recovered))
	if err != nil {
		t.Fatalf("ingest recovered sample: %v", err)
	}
	if window.Stable {
		t.Fatalf("segment must not be stable immediately after a gap larger than MaximumGap")
	}
	if len(window.Samples) != 1 {
		t.Fatalf("gap must reset the evidence window, expected 1 sample got %d", len(window.Samples))
	}
	if duration := window.Duration(); duration != 0 {
		t.Fatalf("gap must reset accumulated diameter-qualified duration, got %v", duration)
	}

	// Stability must be re-earned from fresh continuous sampling only.
	for i := 1; i < 12; i++ {
		next, err := coordinator.Ingest(sampleAt("run-1", 1, 125, recovered.Add(time.Duration(i) * 50 * time.Millisecond)))
		if err != nil {
			t.Fatalf("ingest post-gap sample %d: %v", i, err)
		}
		if i < 10 && next.Stable {
			t.Fatalf("segment must remain unstable until enough continuous samples accumulate, sample %d", i)
		}
		window = next
	}
	if !window.Stable {
		t.Fatalf("segment should become stable again after sufficient continuous post-gap sampling")
	}
	if got := window.Duration(); got < testPolicy().RequiredDuration {
		t.Fatalf("post-gap stable duration %v must cover the required duration %v", got, testPolicy().RequiredDuration)
	}
}

func TestIngestStaysStableWithinGap(t *testing.T) {
	coordinator, err := NewCoordinator(testPolicy())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)

	// Samples within MaximumGap (50ms apart, below the 200ms limit) must accumulate normally.
	for i := 0; i < 12; i++ {
		window, err := coordinator.Ingest(sampleAt("run-1", 1, 125, start.Add(time.Duration(i)*50*time.Millisecond)))
		if err != nil {
			t.Fatalf("ingest sample %d: %v", i, err)
		}
		if i >= 10 && !window.Stable {
			t.Fatalf("expected stable after sample %d within gap", i)
		}
		if len(window.Samples) != i+1 {
			t.Fatalf("expected %d samples, got %d", i+1, len(window.Samples))
		}
	}
}

func TestIngestResetOnOutOfToleranceSurvivesGap(t *testing.T) {
	coordinator, err := NewCoordinator(testPolicy())
	if err != nil {
		t.Fatal(err)
	}
	start := time.Date(2026, 8, 25, 10, 0, 0, 0, time.UTC)

	if _, err := coordinator.Ingest(sampleAt("run-1", 1, 125, start)); err != nil {
		t.Fatal(err)
	}
	if _, err := coordinator.Ingest(sampleAt("run-1", 1, 127, start.Add(50*time.Millisecond))); err != nil {
		t.Fatal(err)
	}
	// Out-of-tolerance reading resets the window just like a gap does.
	window, err := coordinator.Ingest(sampleAt("run-1", 1, 125, start.Add(100*time.Millisecond)))
	if err != nil {
		t.Fatal(err)
	}
	if window.Stable {
		t.Fatalf("segment must not be stable after an out-of-tolerance reset")
	}
}
