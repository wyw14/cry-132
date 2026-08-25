package journal

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Event struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	RunID      string          `json:"run_id,omitempty"`
	Revision   uint64          `json:"revision"`
	OccurredAt time.Time       `json:"occurred_at"`
	Payload    json.RawMessage `json:"payload"`
}

type Store struct {
	mu          sync.Mutex
	directory   string
	eventPath   string
	snapshotDir string
	revision    uint64
}

func Open(directory string) (*Store, error) {
	if directory == "" {
		return nil, errors.New("journal directory is empty")
	}
	clean := filepath.Clean(directory)
	if err := os.MkdirAll(clean, 0o755); err != nil {
		return nil, fmt.Errorf("create journal directory: %w", err)
	}
	snapshotDir := filepath.Join(clean, "snapshots")
	if err := os.MkdirAll(snapshotDir, 0o755); err != nil {
		return nil, fmt.Errorf("create snapshot directory: %w", err)
	}
	store := &Store{
		directory:   clean,
		eventPath:   filepath.Join(clean, "events.jsonl"),
		snapshotDir: snapshotDir,
	}
	if err := store.loadRevision(); err != nil {
		return nil, err
	}
	return store, nil
}

func (s *Store) loadRevision() error {
	file, err := os.Open(s.eventPath)
	if errors.Is(err, os.ErrNotExist) {
		return nil
	}
	if err != nil {
		return fmt.Errorf("open event log: %w", err)
	}
	defer file.Close()
	scanner := bufio.NewScanner(file)
	buffer := make([]byte, 64*1024)
	scanner.Buffer(buffer, 4*1024*1024)
	for scanner.Scan() {
		var event Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return fmt.Errorf("decode event log: %w", err)
		}
		if event.Revision > s.revision {
			s.revision = event.Revision
		}
	}
	if err := scanner.Err(); err != nil {
		return fmt.Errorf("scan event log: %w", err)
	}
	return nil
}

func (s *Store) Append(kind, runID string, value any) (Event, error) {
	if kind == "" {
		return Event{}, errors.New("event kind is empty")
	}
	payload, err := json.Marshal(value)
	if err != nil {
		return Event{}, fmt.Errorf("encode event payload: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	event := Event{
		ID:         uuid.NewString(),
		Kind:       kind,
		RunID:      runID,
		Revision:   s.revision + 1,
		OccurredAt: time.Now().UTC(),
		Payload:    payload,
	}
	line, err := json.Marshal(event)
	if err != nil {
		return Event{}, fmt.Errorf("encode event: %w", err)
	}
	file, err := os.OpenFile(s.eventPath, os.O_CREATE|os.O_APPEND|os.O_WRONLY, 0o644)
	if err != nil {
		return Event{}, fmt.Errorf("open event log for append: %w", err)
	}
	defer file.Close()
	if _, err := file.Write(append(line, '\n')); err != nil {
		return Event{}, fmt.Errorf("append event: %w", err)
	}
	if err := file.Sync(); err != nil {
		return Event{}, fmt.Errorf("sync event log: %w", err)
	}
	s.revision = event.Revision
	return event, nil
}

func (s *Store) Revision() uint64 {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.revision
}

func (s *Store) Directory() string {
	return s.directory
}
