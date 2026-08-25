package diameter

import (
	"errors"
	"fmt"
	"time"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/model"
)

type RawReading struct {
	GaugeID    string    `json:"gauge_id"`
	RunID      string    `json:"run_id"`
	DrawEpoch  uint64    `json:"draw_epoch"`
	Nanometers int64     `json:"nanometers"`
	ReceivedAt time.Time `json:"received_at"`
	SensorTime time.Time `json:"sensor_time"`
}

func Normalize(reading RawReading) (model.DiameterSample, error) {
	if reading.GaugeID == "" || reading.RunID == "" || reading.DrawEpoch == 0 {
		return model.DiameterSample{}, errors.New("raw diameter reading identity is incomplete")
	}
	if reading.Nanometers <= 0 {
		return model.DiameterSample{}, errors.New("raw diameter reading must be positive")
	}
	if reading.SensorTime.IsZero() || reading.ReceivedAt.IsZero() {
		return model.DiameterSample{}, errors.New("raw diameter reading time is incomplete")
	}
	if reading.SensorTime.After(reading.ReceivedAt.Add(time.Second)) {
		return model.DiameterSample{}, errors.New("raw diameter sensor time is in the future")
	}
	sample := model.DiameterSample{
		GaugeID:    reading.GaugeID,
		RunID:      reading.RunID,
		DrawEpoch:  reading.DrawEpoch,
		Microns:    float64(reading.Nanometers) / 1000,
		ObservedAt: reading.SensorTime.UTC(),
	}
	return sample, sample.Validate()
}

func Measurements(sample model.DiameterSample, segmentID string) ([]model.Measurement, error) {
	if segmentID == "" {
		return nil, errors.New("segment identity is empty")
	}
	if err := sample.Validate(); err != nil {
		return nil, err
	}
	diameter := model.Measurement{
		ID:         uuid.NewString(),
		RunID:      sample.RunID,
		SegmentID:  segmentID,
		SourceID:   sample.GaugeID,
		Metric:     "diameter",
		Value:      sample.Microns,
		ObservedAt: sample.ObservedAt,
	}
	area, err := model.DiameterArea(sample, uuid.NewString())
	if err != nil {
		return nil, fmt.Errorf("derive diameter area: %w", err)
	}
	area.SegmentID = segmentID
	area.SourceID = sample.GaugeID + "-area-derived"
	return []model.Measurement{diameter, area}, nil
}

func (c *Coordinator) Receive(reading RawReading) (RunWindow, []model.Measurement, error) {
	sample, err := Normalize(reading)
	if err != nil {
		return RunWindow{}, nil, err
	}
	window, err := c.Ingest(sample)
	if err != nil {
		return RunWindow{}, nil, err
	}
	measurements, err := Measurements(sample, fmt.Sprintf("%s-%d", sample.RunID, sample.DrawEpoch))
	if err != nil {
		return RunWindow{}, nil, err
	}
	return window, measurements, nil
}
