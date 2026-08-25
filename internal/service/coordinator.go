package service

import (
	"context"
	"errors"
	"fmt"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/diameter"
	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/preform"
)

type OperationRequest struct {
	Kind               string  `json:"kind"`
	RunID              string  `json:"run_id,omitempty"`
	LineID             string  `json:"line_id,omitempty"`
	PreformID          string  `json:"preform_id,omitempty"`
	Generation         uint64  `json:"generation,omitempty"`
	Temperature        float64 `json:"temperature,omitempty"`
	Speed              float64 `json:"speed,omitempty"`
	OldSpoolID         string  `json:"old_spool_id,omitempty"`
	NewSpoolID         string  `json:"new_spool_id,omitempty"`
	Tension            float64 `json:"tension,omitempty"`
	SegmentID          string  `json:"segment_id,omitempty"`
	DrawEpoch          uint64  `json:"draw_epoch,omitempty"`
	GaugeID            string  `json:"gauge_id,omitempty"`
	DiameterNanometers int64   `json:"diameter_nanometers,omitempty"`
	PrimaryThickness   float64 `json:"primary_thickness,omitempty"`
	SecondaryThickness float64 `json:"secondary_thickness,omitempty"`
	Concentricity      float64 `json:"concentricity,omitempty"`
	DoseMilliJoules    float64 `json:"dose_millijoules,omitempty"`
}

func (r *Runtime) Execute(ctx context.Context, request OperationRequest) (model.Operation, error) {
	if ctx == nil || request.Kind == "" {
		return model.Operation{}, errors.New("operation request is incomplete")
	}
	operation := model.Operation{
		ID:        uuid.NewString(),
		Kind:      request.Kind,
		RunID:     request.RunID,
		Status:    model.OperationRunning,
		CreatedAt: r.now().UTC(),
	}
	r.putOperation(operation)
	_, _ = r.store.AppendOperation(operation)
	err := r.dispatch(ctx, request, &operation)
	finished := r.now().UTC()
	operation.FinishedAt = &finished
	if err != nil {
		operation.Status = model.OperationFailed
		operation.Detail = err.Error()
		r.recordIncident(request.RunID, request.Kind, err)
	} else {
		operation.Status = model.OperationSucceeded
		operation.Detail = "completed"
	}
	r.putOperation(operation)
	_, appendErr := r.store.AppendOperation(operation)
	if err != nil {
		return operation, err
	}
	if appendErr != nil {
		return operation, appendErr
	}
	if err := r.Save(); err != nil {
		return operation, err
	}
	return operation, nil
}

func (r *Runtime) dispatch(ctx context.Context, request OperationRequest, operation *model.Operation) error {
	switch request.Kind {
	case "start_run":
		runState, err := r.startRun(ctx, request)
		if err == nil {
			operation.RunID = runState.ID
		}
		return err
	case "start_draw":
		return r.startDraw(ctx, request)
	case "cancel_run":
		return r.cancelRun(request.RunID)
	case "change_spool":
		return r.changeSpool(ctx, request)
	case "record_diameter":
		return r.recordDiameter(request)
	case "release_segment":
		_, err := r.cure.CommitRelease(ctx, request.SegmentID)
		return err
	case "coat_segment":
		return r.coatSegment(request)
	case "record_uv_dose":
		return r.recordUVDose(request)
	case "advance_draw_epoch":
		return r.advanceDrawEpoch(request.RunID)
	case "complete_furnace_ramp":
		_, err := r.draw.CompleteRamp(ctx, request.RunID)
		return err
	default:
		return fmt.Errorf("unsupported operation kind %q", request.Kind)
	}
}

func (r *Runtime) startRun(ctx context.Context, request OperationRequest) (model.Run, error) {
	runState, err := r.runs.Start(request.LineID, request.PreformID, request.Generation)
	if err != nil {
		return model.Run{}, err
	}
	load := preform.LoadRequest{
		RunID:             runState.ID,
		LineID:            runState.LineID,
		PreformID:         runState.PreformID,
		PreformGeneration: runState.PreformGeneration,
		TravelTime:        r.travelTime,
	}
	lease, err := r.preforms.ClaimAndLoad(ctx, r.loader, load)
	if err != nil {
		_, _ = r.runs.Cancel(runState.ID, err.Error())
		return model.Run{}, err
	}
	if !r.preforms.CanDrive(runState.ID, runState.PreformGeneration, lease.FencingToken) {
		return model.Run{}, errors.New("loader lease cannot drive active preform")
	}
	if err := r.furnace.Bind(runState.ID, runState.PreformGeneration); err != nil {
		return model.Run{}, err
	}
	return r.runs.Transition(runState.ID, model.PhaseHeating)
}

func (r *Runtime) startDraw(ctx context.Context, request OperationRequest) error {
	runState, ok := r.runs.Get(request.RunID)
	if !ok {
		return errors.New("run not found")
	}
	if runState.Phase != model.PhaseHeating && runState.Phase != model.PhaseThreading {
		return errors.New("run is not ready to start draw")
	}
	runCtx, cancel := context.WithCancel(ctx)
	r.mu.Lock()
	r.contexts[runState.ID] = cancel
	r.mu.Unlock()
	if _, err := r.draw.Start(runCtx, runState.ID, runState.DrawEpoch, runState.CommandEpoch, request.Temperature, request.Speed); err != nil {
		cancel()
		return err
	}
	if runState.Phase == model.PhaseHeating {
		if _, err := r.runs.Transition(runState.ID, model.PhaseThreading); err != nil {
			return err
		}
	}
	_, err := r.runs.Transition(runState.ID, model.PhaseDrawing)
	return err
}

func (r *Runtime) cancelRun(runID string) error {
	r.mu.Lock()
	cancel := r.contexts[runID]
	delete(r.contexts, runID)
	r.mu.Unlock()
	if cancel != nil {
		cancel()
	}
	if _, active := r.draw.State(runID); active {
		_, _ = r.draw.Cancel(runID)
	}
	_, err := r.runs.Cancel(runID, "operator cancellation")
	return err
}

func (r *Runtime) changeSpool(ctx context.Context, request OperationRequest) error {
	runState, ok := r.runs.Get(request.RunID)
	if !ok {
		return errors.New("run not found")
	}
	_, err := r.spool.Handover(ctx, runState.ID, request.OldSpoolID, request.NewSpoolID, runState.DrawEpoch, request.Tension)
	return err
}

func (r *Runtime) recordDiameter(request OperationRequest) error {
	received := r.now().UTC()
	window, measurements, err := r.diameter.Receive(diameter.RawReading{
		GaugeID:    request.GaugeID,
		RunID:      request.RunID,
		DrawEpoch:  request.DrawEpoch,
		Nanometers: request.DiameterNanometers,
		ReceivedAt: received,
		SensorTime: received,
	})
	if err != nil {
		return err
	}
	segmentID := request.SegmentID
	if segmentID == "" {
		segmentID = fmt.Sprintf("%s-%d", request.RunID, request.DrawEpoch)
	}
	if _, exists := r.quality.Segment(segmentID); !exists {
		if _, err := r.quality.Begin(request.RunID, segmentID, request.DrawEpoch); err != nil {
			return err
		}
	}
	for index := range measurements {
		measurements[index].SegmentID = segmentID
	}
	if _, err := r.quality.AddMeasurements(segmentID, measurements...); err != nil {
		return err
	}
	_, err = r.quality.SetDiameterStable(segmentID, window.Stable)
	return err
}

func (r *Runtime) coatSegment(request OperationRequest) error {
	if request.SegmentID == "" || request.RunID == "" || request.DrawEpoch == 0 {
		return errors.New("coating operation identity is incomplete")
	}
	if _, exists := r.coating.State(request.SegmentID); !exists {
		if _, err := r.coating.Begin(request.RunID, request.SegmentID, request.DrawEpoch, request.PrimaryThickness, request.SecondaryThickness); err != nil {
			return err
		}
	}
	if _, err := r.coating.Apply(request.SegmentID, "primary", request.PrimaryThickness, request.Concentricity); err != nil {
		return err
	}
	if _, err := r.coating.Apply(request.SegmentID, "secondary", request.SecondaryThickness, request.Concentricity); err != nil {
		return err
	}
	if len(r.coating.Completed(request.RunID)) == 0 {
		return errors.New("coating segment did not complete")
	}
	concentricity, err := r.coating.Concentricity(request.SegmentID)
	if err != nil {
		return err
	}
	if _, exists := r.quality.Segment(request.SegmentID); !exists {
		if _, err := r.quality.Begin(request.RunID, request.SegmentID, request.DrawEpoch); err != nil {
			return err
		}
	}
	_, err = r.quality.SetCoatingConcentric(request.SegmentID, concentricity >= 0.95)
	return err
}

func (r *Runtime) recordUVDose(request OperationRequest) error {
	if _, err := r.cure.AddDose(request.RunID, request.SegmentID, request.DrawEpoch, request.DoseMilliJoules, r.now().UTC()); err != nil {
		return err
	}
	_, ok := r.cure.Window(request.SegmentID)
	if !ok {
		return errors.New("UV dose window was not retained")
	}
	return nil
}

func (r *Runtime) advanceDrawEpoch(runID string) error {
	runState, err := r.runs.BumpDrawEpoch(runID)
	if err != nil {
		return err
	}
	if _, err := r.draw.AdvanceEpoch(runID, runState.DrawEpoch, runState.CommandEpoch); err != nil {
		return err
	}
	r.diameter.Reset(runID, runState.DrawEpoch)
	window, ok := r.diameter.Window(runID)
	if !ok || window.DrawEpoch != runState.DrawEpoch {
		return errors.New("diameter window did not advance with draw epoch")
	}
	return nil
}
