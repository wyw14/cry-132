package quality_test

import (
	"testing"
	"time"

	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/quality"
)

func TestFiberQualityRequiresIndependentMeasurements(t *testing.T) {
	evaluator, err := quality.NewEvaluator(2, nil)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := evaluator.Begin("run-1", "segment-1", 1); err != nil {
		t.Fatal(err)
	}
	now := time.Now().UTC()
	measurements := []model.Measurement{
		{ID: "diameter", RunID: "run-1", SegmentID: "segment-1", SourceID: "laser-1", Metric: "diameter", Value: 125, ObservedAt: now},
		{ID: "area", RunID: "run-1", SegmentID: "segment-1", SourceID: "laser-1", Metric: "area", Value: 12271, ObservedAt: now},
	}
	if _, err := evaluator.AddMeasurements("segment-1", measurements...); err != nil {
		t.Fatal(err)
	}
	if count := evaluator.IndependentSourceCount("segment-1"); count != 1 {
		t.Fatalf("one physical source counted as %d independent votes", count)
	}
	if evaluator.Ready("segment-1") {
		t.Fatal("quality segment became ready with one physical measurement source")
	}
}
