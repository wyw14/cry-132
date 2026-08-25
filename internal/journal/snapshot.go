package journal

import (
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

type SnapshotEnvelope struct {
	Name     string          `json:"name"`
	Revision uint64          `json:"revision"`
	Value    json.RawMessage `json:"value"`
}

func validSnapshotName(name string) bool {
	if name == "" || name == "." || name == ".." {
		return false
	}
	return !strings.ContainsAny(name, `/\\`)
}

func (s *Store) WriteSnapshot(name string, value any) error {
	if !validSnapshotName(name) {
		return errors.New("snapshot name is invalid")
	}
	valueBytes, err := json.Marshal(value)
	if err != nil {
		return fmt.Errorf("encode snapshot value: %w", err)
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	envelope := SnapshotEnvelope{
		Name:     name,
		Revision: s.revision,
		Value:    valueBytes,
	}
	data, err := json.MarshalIndent(envelope, "", "  ")
	if err != nil {
		return fmt.Errorf("encode snapshot envelope: %w", err)
	}
	target := filepath.Join(s.snapshotDir, name+".json")
	temporary, err := os.CreateTemp(s.snapshotDir, name+"-*.tmp")
	if err != nil {
		return fmt.Errorf("create snapshot temporary file: %w", err)
	}
	temporaryPath := temporary.Name()
	cleanup := func() {
		temporary.Close()
		os.Remove(temporaryPath)
	}
	if _, err := temporary.Write(append(data, '\n')); err != nil {
		cleanup()
		return fmt.Errorf("write snapshot temporary file: %w", err)
	}
	if err := temporary.Sync(); err != nil {
		cleanup()
		return fmt.Errorf("sync snapshot temporary file: %w", err)
	}
	if err := temporary.Close(); err != nil {
		os.Remove(temporaryPath)
		return fmt.Errorf("close snapshot temporary file: %w", err)
	}
	if err := os.Remove(target); err != nil && !errors.Is(err, os.ErrNotExist) {
		os.Remove(temporaryPath)
		return fmt.Errorf("replace old snapshot: %w", err)
	}
	if err := os.Rename(temporaryPath, target); err != nil {
		os.Remove(temporaryPath)
		return fmt.Errorf("publish snapshot: %w", err)
	}
	return nil
}

func (s *Store) ReadSnapshot(name string, destination any) (uint64, error) {
	if !validSnapshotName(name) {
		return 0, errors.New("snapshot name is invalid")
	}
	data, err := os.ReadFile(filepath.Join(s.snapshotDir, name+".json"))
	if err != nil {
		return 0, fmt.Errorf("read snapshot: %w", err)
	}
	var envelope SnapshotEnvelope
	if err := json.Unmarshal(data, &envelope); err != nil {
		return 0, fmt.Errorf("decode snapshot envelope: %w", err)
	}
	if envelope.Name != name {
		return 0, errors.New("snapshot identity does not match file")
	}
	if err := json.Unmarshal(envelope.Value, destination); err != nil {
		return 0, fmt.Errorf("decode snapshot value: %w", err)
	}
	return envelope.Revision, nil
}

func (s *Store) SnapshotExists(name string) bool {
	if !validSnapshotName(name) {
		return false
	}
	_, err := os.Stat(filepath.Join(s.snapshotDir, name+".json"))
	return err == nil
}
