package diameter

import (
	"errors"
	"time"

	"github.com/wyw14/cry-132/internal/model"
)

type Policy struct {
	Nominal          float64       `json:"nominal"`
	Tolerance        float64       `json:"tolerance"`
	RequiredDuration time.Duration `json:"required_duration"`
	MaximumGap       time.Duration `json:"maximum_gap"`
	MinimumSamples   int           `json:"minimum_samples"`
}

type RunWindow struct {
	RunID     string                 `json:"run_id"`
	DrawEpoch uint64                 `json:"draw_epoch"`
	Samples   []model.DiameterSample `json:"samples"`
	Stable    bool                   `json:"stable"`
}

type State struct {
	Policy  Policy      `json:"policy"`
	Windows []RunWindow `json:"windows"`
}

func (p Policy) Validate() error {
	if p.Nominal <= 0 || p.Tolerance <= 0 {
		return errors.New("diameter nominal or tolerance is invalid")
	}
	if p.RequiredDuration <= 0 || p.MaximumGap <= 0 || p.MaximumGap >= p.RequiredDuration {
		return errors.New("diameter time policy is invalid")
	}
	if p.MinimumSamples < 2 {
		return errors.New("diameter minimum samples is invalid")
	}
	return nil
}

func (w RunWindow) Duration() time.Duration {
	if len(w.Samples) < 2 {
		return 0
	}
	return w.Samples[len(w.Samples)-1].ObservedAt.Sub(w.Samples[0].ObservedAt)
}

func (w RunWindow) Last() (model.DiameterSample, bool) {
	if len(w.Samples) == 0 {
		return model.DiameterSample{}, false
	}
	return w.Samples[len(w.Samples)-1], true
}

func copyWindow(source RunWindow) RunWindow {
	result := source
	result.Samples = append([]model.DiameterSample(nil), source.Samples...)
	return result
}
