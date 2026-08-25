package capstan

import (
	"errors"
	"math"
)

type SetpointPolicy struct {
	NominalDiameter float64 `json:"nominal_diameter"`
	Gain            float64 `json:"gain"`
	MinimumSpeed    float64 `json:"minimum_speed"`
	MaximumSpeed    float64 `json:"maximum_speed"`
}

func (p SetpointPolicy) Validate() error {
	if p.NominalDiameter <= 0 || p.Gain <= 0 {
		return errors.New("setpoint policy diameter or gain is invalid")
	}
	if p.MinimumSpeed <= 0 || p.MaximumSpeed <= p.MinimumSpeed {
		return errors.New("setpoint policy speed range is invalid")
	}
	return nil
}

func (p SetpointPolicy) Correct(currentSpeed, observedDiameter float64) (float64, error) {
	if err := p.Validate(); err != nil {
		return 0, err
	}
	if currentSpeed <= 0 || observedDiameter <= 0 || math.IsNaN(observedDiameter) {
		return 0, errors.New("setpoint input is invalid")
	}
	errorRatio := (observedDiameter - p.NominalDiameter) / p.NominalDiameter
	corrected := currentSpeed * (1 + p.Gain*errorRatio)
	if corrected < p.MinimumSpeed {
		corrected = p.MinimumSpeed
	}
	if corrected > p.MaximumSpeed {
		corrected = p.MaximumSpeed
	}
	return corrected, nil
}

func (c *Controller) CorrectAndBegin(runID string, policy SetpointPolicy, currentSpeed, diameter, tolerance float64) (Command, error) {
	target, err := policy.Correct(currentSpeed, diameter)
	if err != nil {
		return Command{}, err
	}
	return c.BeginRamp(runID, target, tolerance)
}
