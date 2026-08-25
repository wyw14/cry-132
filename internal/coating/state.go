package coating

import (
	"errors"
	"time"
)

type LayerState struct {
	Name          string    `json:"name"`
	Target        float64   `json:"target"`
	Applied       float64   `json:"applied"`
	Concentricity float64   `json:"concentricity"`
	StartedAt     time.Time `json:"started_at"`
	FinishedAt    time.Time `json:"finished_at,omitempty"`
}

type SegmentState struct {
	RunID     string     `json:"run_id"`
	SegmentID string     `json:"segment_id"`
	DrawEpoch uint64     `json:"draw_epoch"`
	Primary   LayerState `json:"primary"`
	Secondary LayerState `json:"secondary"`
	Completed bool       `json:"completed"`
}

func (l LayerState) Validate() error {
	if l.Name == "" || l.Target <= 0 || l.Applied < 0 {
		return errors.New("coating layer values are invalid")
	}
	if l.Concentricity < 0 || l.Concentricity > 1 {
		return errors.New("coating concentricity is invalid")
	}
	if l.StartedAt.IsZero() {
		return errors.New("coating layer start is empty")
	}
	if !l.FinishedAt.IsZero() && l.FinishedAt.Before(l.StartedAt) {
		return errors.New("coating layer finish precedes start")
	}
	return nil
}

func (s SegmentState) Validate() error {
	if s.RunID == "" || s.SegmentID == "" || s.DrawEpoch == 0 {
		return errors.New("coating segment identity is incomplete")
	}
	if err := s.Primary.Validate(); err != nil {
		return err
	}
	if err := s.Secondary.Validate(); err != nil {
		return err
	}
	if s.Completed && (s.Primary.FinishedAt.IsZero() || s.Secondary.FinishedAt.IsZero()) {
		return errors.New("completed coating segment has unfinished layer")
	}
	return nil
}
