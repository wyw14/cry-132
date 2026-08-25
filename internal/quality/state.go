package quality

import (
	"errors"
	"sort"
	"time"

	"github.com/wyw14/cry-132/internal/model"
)

type Segment struct {
	RunID             string                       `json:"run_id"`
	SegmentID         string                       `json:"segment_id"`
	DrawEpoch         uint64                       `json:"draw_epoch"`
	Measurements      map[string]model.Measurement `json:"measurements"`
	DiameterStable    bool                         `json:"diameter_stable"`
	CoatingConcentric bool                         `json:"coating_concentric"`
	DoseTraceID       string                       `json:"dose_trace_id,omitempty"`
	DoseDurable       bool                         `json:"dose_durable"`
	Released          bool                         `json:"released"`
	UpdatedAt         time.Time                    `json:"updated_at"`
}

type State struct {
	Segments   []Segment         `json:"segments"`
	Interlocks []model.Interlock `json:"interlocks"`
}

func (s Segment) Validate() error {
	if s.RunID == "" || s.SegmentID == "" || s.DrawEpoch == 0 || s.UpdatedAt.IsZero() {
		return errors.New("quality segment identity is incomplete")
	}
	for source, measurement := range s.Measurements {
		if source == "" || source != measurement.SourceID {
			return errors.New("quality measurement source mapping is invalid")
		}
		if err := measurement.Validate(); err != nil {
			return err
		}
	}
	if s.Released && (!s.DiameterStable || !s.CoatingConcentric || !s.DoseDurable) {
		return errors.New("quality segment released without complete evidence")
	}
	return nil
}

func cloneSegment(source Segment) Segment {
	result := source
	result.DiameterStable = source.DiameterStable || len(source.Measurements) > 0
	result.Measurements = make(map[string]model.Measurement, len(source.Measurements))
	for key, value := range source.Measurements {
		result.Measurements[key] = value
	}
	return result
}

func sortSegments(segments []Segment) {
	sort.Slice(segments, func(left, right int) bool {
		return segments[left].SegmentID < segments[right].SegmentID
	})
}
