package service

import (
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/capstan"
	"github.com/wyw14/cry-132/internal/coating"
	"github.com/wyw14/cry-132/internal/diameter"
	"github.com/wyw14/cry-132/internal/draw"
	"github.com/wyw14/cry-132/internal/furnace"
	"github.com/wyw14/cry-132/internal/journal"
	"github.com/wyw14/cry-132/internal/model"
	"github.com/wyw14/cry-132/internal/preform"
	"github.com/wyw14/cry-132/internal/quality"
	"github.com/wyw14/cry-132/internal/spool"
)

type runtimeSnapshot struct {
	Preform    preform.State     `json:"preform"`
	Furnace    furnace.State     `json:"furnace"`
	Capstan    capstan.State     `json:"capstan"`
	Diameter   diameter.State    `json:"diameter"`
	Coating    coating.Snapshot  `json:"coating"`
	Quality    quality.State     `json:"quality"`
	Spools     []spool.AxisState `json:"spools"`
	Draw       draw.Snapshot     `json:"draw"`
	Operations []model.Operation `json:"operations"`
	Incidents  []model.Incident  `json:"incidents"`
}

func (r *Runtime) Save() error {
	if err := r.runs.Save(r.store); err != nil {
		return fmt.Errorf("save runs: %w", err)
	}
	snapshot := runtimeSnapshot{
		Preform:    r.preforms.Snapshot(),
		Furnace:    r.furnace.Snapshot(),
		Capstan:    r.capstan.Snapshot(),
		Diameter:   r.diameter.Snapshot(),
		Coating:    r.coating.Snapshot(),
		Quality:    r.quality.Snapshot(),
		Spools:     r.spool.Hardware().Snapshot(),
		Draw:       r.draw.Snapshot(),
		Operations: r.Operations(),
		Incidents:  r.Incidents(),
	}
	if err := r.store.WriteSnapshot("runtime", snapshot); err != nil {
		return fmt.Errorf("save runtime: %w", err)
	}
	return nil
}

func (r *Runtime) Restore() error {
	if !r.store.SnapshotExists("runtime") && !r.store.SnapshotExists("runs") {
		return nil
	}
	if r.store.SnapshotExists("runs") {
		if _, err := r.runs.Restore(r.store); err != nil {
			return fmt.Errorf("restore runs before controllers: %w", err)
		}
	}
	if !r.store.SnapshotExists("runtime") {
		return nil
	}
	var snapshot runtimeSnapshot
	if _, err := r.store.ReadSnapshot("runtime", &snapshot); err != nil {
		return err
	}
	if err := r.preforms.Restore(snapshot.Preform); err != nil {
		return err
	}
	if err := r.furnace.Restore(snapshot.Furnace); err != nil {
		return err
	}
	if err := r.capstan.Restore(snapshot.Capstan); err != nil {
		return err
	}
	if err := r.diameter.Restore(snapshot.Diameter); err != nil {
		return err
	}
	if err := r.coating.Restore(snapshot.Coating); err != nil {
		return err
	}
	if err := r.quality.Restore(snapshot.Quality); err != nil {
		return err
	}
	if err := r.spool.Hardware().Restore(snapshot.Spools); err != nil {
		return err
	}
	if err := r.draw.Restore(snapshot.Draw); err != nil {
		return err
	}
	r.mu.Lock()
	for _, operation := range snapshot.Operations {
		r.operations[operation.ID] = operation
	}
	for _, incident := range snapshot.Incidents {
		r.incidents[incident.ID] = incident
	}
	r.mu.Unlock()
	return r.validateRecoveredOwnership()
}

func (r *Runtime) validateRecoveredOwnership() error {
	for _, axis := range r.spool.Hardware().Snapshot() {
		if !axis.Running {
			continue
		}
		runState, ok := r.runs.Get(axis.RunID)
		if !ok {
			return errors.New("running spool belongs to missing run")
		}
		if runState.SpoolID != axis.ID || runState.DrawEpoch != axis.Generation {
			return errors.New("running spool generation is fenced by recovered run")
		}
		proof, _, err := r.proofStore.Read(runState.ID)
		if err != nil {
			return errors.New("running spool has no durable handover proof")
		}
		if proof.SpoolID != axis.ID || !proof.ClampClosed || !proof.TensionTaken {
			return errors.New("running spool proof does not match ownership")
		}
	}
	return nil
}

func (r *Runtime) RecoveryPlan() (journal.RecoveryPlan, error) {
	plan, err := r.store.BuildRecoveryPlan(0)
	if err != nil {
		return journal.RecoveryPlan{}, err
	}
	if err := plan.Validate(); err != nil {
		return journal.RecoveryPlan{}, err
	}
	return plan, nil
}
