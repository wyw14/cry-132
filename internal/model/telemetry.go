package model

import (
	"errors"
	"math"
	"time"
)

type TemperatureSample struct {
	DeviceID          string    `json:"device_id"`
	RunID             string    `json:"run_id"`
	PreformGeneration uint64    `json:"preform_generation"`
	Celsius           float64   `json:"celsius"`
	ObservedAt        time.Time `json:"observed_at"`
}

type DiameterSample struct {
	GaugeID    string    `json:"gauge_id"`
	RunID      string    `json:"run_id"`
	DrawEpoch  uint64    `json:"draw_epoch"`
	Microns    float64   `json:"microns"`
	ObservedAt time.Time `json:"observed_at"`
}

type SpeedAcknowledgement struct {
	CommandID  string    `json:"command_id"`
	RunID      string    `json:"run_id"`
	Epoch      uint64    `json:"epoch"`
	MetersPerS float64   `json:"meters_per_second"`
	Stable     bool      `json:"stable"`
	ObservedAt time.Time `json:"observed_at"`
}

type DoseTrace struct {
	TraceID     string    `json:"trace_id"`
	RunID       string    `json:"run_id"`
	SegmentID   string    `json:"segment_id"`
	DrawEpoch   uint64    `json:"draw_epoch"`
	MilliJoules float64   `json:"millijoules"`
	StartedAt   time.Time `json:"started_at"`
	EndedAt     time.Time `json:"ended_at"`
}

type Measurement struct {
	ID         string    `json:"id"`
	RunID      string    `json:"run_id"`
	SegmentID  string    `json:"segment_id"`
	SourceID   string    `json:"source_id"`
	Metric     string    `json:"metric"`
	Value      float64   `json:"value"`
	ObservedAt time.Time `json:"observed_at"`
}

func (s TemperatureSample) Validate() error {
	if s.DeviceID == "" || s.RunID == "" || s.PreformGeneration == 0 {
		return errors.New("temperature sample identity is incomplete")
	}
	if math.IsNaN(s.Celsius) || math.IsInf(s.Celsius, 0) {
		return errors.New("temperature sample is not finite")
	}
	if s.ObservedAt.IsZero() {
		return errors.New("temperature sample time is empty")
	}
	return nil
}

func (s DiameterSample) Validate() error {
	if s.GaugeID == "" || s.RunID == "" || s.DrawEpoch == 0 {
		return errors.New("diameter sample identity is incomplete")
	}
	if s.Microns <= 0 || math.IsNaN(s.Microns) || math.IsInf(s.Microns, 0) {
		return errors.New("diameter must be positive and finite")
	}
	if s.ObservedAt.IsZero() {
		return errors.New("diameter sample time is empty")
	}
	return nil
}

func (d DoseTrace) Validate() error {
	if d.TraceID == "" || d.RunID == "" || d.SegmentID == "" || d.DrawEpoch == 0 {
		return errors.New("dose trace identity is incomplete")
	}
	if d.MilliJoules <= 0 || !d.EndedAt.After(d.StartedAt) {
		return errors.New("dose trace range is invalid")
	}
	return nil
}

func (m Measurement) Validate() error {
	if m.ID == "" || m.RunID == "" || m.SegmentID == "" || m.SourceID == "" || m.Metric == "" {
		return errors.New("measurement identity is incomplete")
	}
	if math.IsNaN(m.Value) || math.IsInf(m.Value, 0) || m.ObservedAt.IsZero() {
		return errors.New("measurement value is invalid")
	}
	return nil
}

func DiameterArea(sample DiameterSample, id string) (Measurement, error) {
	if err := sample.Validate(); err != nil {
		return Measurement{}, err
	}
	radius := sample.Microns / 2
	return Measurement{
		ID:         id,
		RunID:      sample.RunID,
		SourceID:   sample.GaugeID,
		Metric:     "area",
		Value:      math.Pi * radius * radius,
		ObservedAt: sample.ObservedAt,
	}, nil
}
