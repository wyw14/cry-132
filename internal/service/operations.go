package service

import (
	"errors"
	"sort"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/model"
)

func (r *Runtime) putOperation(operation model.Operation) {
	r.mu.Lock()
	r.operations[operation.ID] = operation
	r.mu.Unlock()
}

func (r *Runtime) Operations() []model.Operation {
	r.mu.Lock()
	result := make([]model.Operation, 0, len(r.operations))
	for _, operation := range r.operations {
		result = append(result, operation)
	}
	r.mu.Unlock()
	sort.Slice(result, func(left, right int) bool {
		return result[left].CreatedAt.After(result[right].CreatedAt)
	})
	return result
}

func (r *Runtime) Operation(id string) (model.Operation, bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	operation, ok := r.operations[id]
	return operation, ok
}

func (r *Runtime) recordIncident(runID, component string, err error) {
	if err == nil {
		return
	}
	incident := model.Incident{
		ID:         uuid.NewString(),
		RunID:      runID,
		Component:  component,
		Severity:   "error",
		Message:    err.Error(),
		OccurredAt: r.now().UTC(),
	}
	r.mu.Lock()
	r.incidents[incident.ID] = incident
	r.mu.Unlock()
	_, _ = r.store.AppendIncident(incident)
}

func (r *Runtime) Incidents() []model.Incident {
	r.mu.Lock()
	result := make([]model.Incident, 0, len(r.incidents))
	for _, incident := range r.incidents {
		result = append(result, incident)
	}
	r.mu.Unlock()
	sort.Slice(result, func(left, right int) bool {
		return result[left].OccurredAt.After(result[right].OccurredAt)
	})
	return result
}

func (r *Runtime) ResolveIncident(id string) (model.Incident, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	incident, ok := r.incidents[id]
	if !ok {
		return model.Incident{}, errors.New("incident not found")
	}
	if incident.ResolvedAt == nil {
		resolved := r.now().UTC()
		incident.ResolvedAt = &resolved
		r.incidents[id] = incident
	}
	return incident, nil
}

func (r *Runtime) Equipment() []model.EquipmentStatus {
	now := r.now().UTC()
	loader := r.preforms.Snapshot()
	owner, owned := r.preforms.Owner()
	ownerRunID := ""
	if owned {
		ownerRunID = owner.RunID
	}
	statuses := []model.EquipmentStatus{
		{
			ID: "preform-loader-1", Kind: "preform_loader", OwnerRunID: ownerRunID, Generation: loader.Fencing + 1,
			Available: loader.Owner == nil, Metrics: r.preforms.Describe(), UpdatedAt: now,
		},
		{
			ID: r.furnace.DeviceID(), Kind: "furnace", Generation: r.furnace.Snapshot().Generation + 1,
			Available: r.furnace.Snapshot().RampID == "", Metrics: map[string]any{"state": r.furnace.Snapshot()}, UpdatedAt: now,
		},
	}
	for _, axis := range r.spool.Hardware().Snapshot() {
		statuses = append(statuses, model.EquipmentStatus{
			ID: axis.ID, Kind: "spool", OwnerRunID: axis.RunID, Generation: axis.Generation,
			Available: !axis.Running, Metrics: map[string]any{"state": axis}, UpdatedAt: axis.UpdatedAt,
		})
	}
	for _, state := range r.draw.Active() {
		statuses = append(statuses, model.EquipmentStatus{
			ID: "draw-" + state.RunID, Kind: "draw_controller", OwnerRunID: state.RunID,
			Generation: state.DrawEpoch, Available: false, Metrics: map[string]any{"state": state}, UpdatedAt: state.UpdatedAt,
		})
	}
	return statuses
}

func (r *Runtime) Interlocks() []model.Interlock {
	state := r.quality.Snapshot()
	result := append([]model.Interlock(nil), state.Interlocks...)
	furnaceInterlock := r.furnace.ThreadingReadiness()
	result = append(result, furnaceInterlock)
	sort.Slice(result, func(left, right int) bool {
		return result[left].ID < result[right].ID
	})
	return result
}
