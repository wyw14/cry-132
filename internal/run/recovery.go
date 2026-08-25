package run

import (
	"errors"
	"fmt"
	"sort"

	"github.com/wyw14/cry-132/internal/model"
)

type SnapshotStore interface {
	WriteSnapshot(name string, value any) error
	ReadSnapshot(name string, destination any) (uint64, error)
}

type managerSnapshot struct {
	Runs []model.Run `json:"runs"`
}

func (m *Manager) Save(store SnapshotStore) error {
	if store == nil {
		return errors.New("snapshot store is nil")
	}
	runs := m.List()
	return store.WriteSnapshot("runs", managerSnapshot{Runs: runs})
}

func (m *Manager) Restore(store SnapshotStore) (uint64, error) {
	if store == nil {
		return 0, errors.New("snapshot store is nil")
	}
	var snapshot managerSnapshot
	revision, err := store.ReadSnapshot("runs", &snapshot)
	if err != nil {
		return 0, err
	}
	loaded := make(map[string]model.Run, len(snapshot.Runs))
	activeLines := make(map[string]string)
	for _, run := range snapshot.Runs {
		if err := run.Validate(); err != nil {
			return 0, fmt.Errorf("restore run %s: %w", run.ID, err)
		}
		if _, exists := loaded[run.ID]; exists {
			return 0, fmt.Errorf("duplicate run %s in snapshot", run.ID)
		}
		if run.Phase != model.PhaseComplete && run.Phase != model.PhaseCancelled {
			if owner, exists := activeLines[run.LineID]; exists {
				return 0, fmt.Errorf("line %s has active runs %s and %s", run.LineID, owner, run.ID)
			}
			activeLines[run.LineID] = run.ID
		}
		loaded[run.ID] = run
	}
	m.mu.Lock()
	m.runs = loaded
	m.mu.Unlock()
	return revision, nil
}

func (m *Manager) ReplaceRecovered(runs []model.Run) error {
	sort.Slice(runs, func(left, right int) bool {
		return runs[left].UpdatedAt.Before(runs[right].UpdatedAt)
	})
	loaded := make(map[string]model.Run, len(runs))
	for _, recovered := range runs {
		if err := recovered.Validate(); err != nil {
			return err
		}
		loaded[recovered.ID] = recovered
	}
	m.mu.Lock()
	m.runs = loaded
	m.mu.Unlock()
	return nil
}
