package run

import (
	"errors"
	"fmt"
	"sort"
	"sync"
	"time"

	"github.com/google/uuid"

	"github.com/wyw14/cry-132/internal/journal"
	"github.com/wyw14/cry-132/internal/model"
)

type EventWriter interface {
	Append(kind, runID string, value any) (journal.Event, error)
}

type Manager struct {
	mu     sync.RWMutex
	runs   map[string]model.Run
	writer EventWriter
	now    func() time.Time
}

func NewManager(writer EventWriter, now func() time.Time) *Manager {
	if now == nil {
		now = time.Now
	}
	return &Manager{
		runs:   make(map[string]model.Run),
		writer: writer,
		now:    now,
	}
}

func (m *Manager) Start(lineID, preformID string, generation uint64) (model.Run, error) {
	run, err := model.NewRun(uuid.NewString(), lineID, preformID, generation, m.now())
	if err != nil {
		return model.Run{}, err
	}
	m.mu.Lock()
	for _, current := range m.runs {
		if current.LineID == lineID && current.Phase != model.PhaseComplete && current.Phase != model.PhaseCancelled {
			m.mu.Unlock()
			return model.Run{}, fmt.Errorf("line %s already has active run %s", lineID, current.ID)
		}
	}
	m.runs[run.ID] = run
	m.mu.Unlock()
	if err := m.record("run.started", run.ID, run); err != nil {
		m.mu.Lock()
		delete(m.runs, run.ID)
		m.mu.Unlock()
		return model.Run{}, err
	}
	return run, nil
}

func (m *Manager) Get(runID string) (model.Run, bool) {
	m.mu.RLock()
	defer m.mu.RUnlock()
	run, ok := m.runs[runID]
	return run, ok
}

func (m *Manager) List() []model.Run {
	m.mu.RLock()
	result := make([]model.Run, 0, len(m.runs))
	for _, run := range m.runs {
		result = append(result, run)
	}
	m.mu.RUnlock()
	sort.Slice(result, func(left, right int) bool {
		return result[left].UpdatedAt.Before(result[right].UpdatedAt)
	})
	return result
}

func (m *Manager) replace(run model.Run) {
	m.mu.Lock()
	m.runs[run.ID] = run
	m.mu.Unlock()
}

func (m *Manager) record(kind, runID string, value any) error {
	if m.writer == nil {
		return nil
	}
	_, err := m.writer.Append(kind, runID, value)
	return err
}

func (m *Manager) ensure(runID string) (model.Run, error) {
	run, ok := m.Get(runID)
	if !ok {
		return model.Run{}, errors.New("run not found")
	}
	return run, nil
}
