package run

import (
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/model"
)

func (m *Manager) Transition(runID string, phase model.RunPhase) (model.Run, error) {
	run, err := m.ensure(runID)
	if err != nil {
		return model.Run{}, err
	}
	updated, err := run.Advance(phase, m.now())
	if err != nil {
		return model.Run{}, err
	}
	m.replace(updated)
	if err := m.record("run.transitioned", runID, updated); err != nil {
		m.replace(run)
		return model.Run{}, err
	}
	return updated, nil
}

func (m *Manager) Cancel(runID, reason string) (model.Run, error) {
	if reason == "" {
		return model.Run{}, errors.New("cancellation reason is empty")
	}
	run, err := m.ensure(runID)
	if err != nil {
		return model.Run{}, err
	}
	if run.Phase == model.PhaseCancelled {
		return run, nil
	}
	updated, err := run.Advance(model.PhaseCancelled, m.now())
	if err != nil {
		return model.Run{}, err
	}
	m.replace(updated)
	payload := map[string]any{"run": updated, "reason": reason}
	if err := m.record("run.cancelled", runID, payload); err != nil {
		m.replace(run)
		return model.Run{}, err
	}
	return updated, nil
}

func (m *Manager) AssignSpool(runID, spoolID string) (model.Run, error) {
	run, err := m.ensure(runID)
	if err != nil {
		return model.Run{}, err
	}
	if run.Cancelled || run.Phase == model.PhaseComplete {
		return model.Run{}, fmt.Errorf("run %s cannot accept spool", runID)
	}
	updated, err := run.WithSpool(spoolID, m.now())
	if err != nil {
		return model.Run{}, err
	}
	m.replace(updated)
	if err := m.record("run.spool_assigned", runID, updated); err != nil {
		m.replace(run)
		return model.Run{}, err
	}
	return updated, nil
}

func (m *Manager) BumpDrawEpoch(runID string) (model.Run, error) {
	run, err := m.ensure(runID)
	if err != nil {
		return model.Run{}, err
	}
	if run.Cancelled {
		return model.Run{}, errors.New("cancelled run cannot change draw epoch")
	}
	updated := run.NextDrawEpoch(m.now())
	m.replace(updated)
	if err := m.record("run.draw_epoch_changed", runID, updated); err != nil {
		m.replace(run)
		return model.Run{}, err
	}
	return updated, nil
}

func (m *Manager) SetCommandEpoch(runID string, epoch uint64) (model.Run, error) {
	run, err := m.ensure(runID)
	if err != nil {
		return model.Run{}, err
	}
	if epoch <= run.CommandEpoch {
		return model.Run{}, errors.New("command epoch must advance")
	}
	previous := run
	run.CommandEpoch = epoch
	run.UpdatedAt = m.now().UTC()
	m.replace(run)
	if err := m.record("run.command_epoch_changed", runID, run); err != nil {
		m.replace(previous)
		return model.Run{}, err
	}
	return run, nil
}
