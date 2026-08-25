package journal

import (
	"bufio"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sort"
)

type ReplayFilter struct {
	AfterRevision uint64
	RunID         string
	Kinds         map[string]bool
}

type ReplaySummary struct {
	FirstRevision uint64 `json:"first_revision"`
	LastRevision  uint64 `json:"last_revision"`
	Matched       int    `json:"matched"`
	Total         int    `json:"total"`
}

func eventMatches(event Event, filter ReplayFilter) bool {
	if event.Revision <= filter.AfterRevision {
		return false
	}
	if filter.RunID != "" && event.RunID != filter.RunID {
		return false
	}
	if len(filter.Kinds) > 0 && !filter.Kinds[event.Kind] {
		return false
	}
	return true
}

func (s *Store) Replay(filter ReplayFilter, apply func(Event) error) (ReplaySummary, error) {
	if apply == nil {
		return ReplaySummary{}, errors.New("replay callback is nil")
	}
	file, err := os.Open(s.eventPath)
	if errors.Is(err, os.ErrNotExist) {
		return ReplaySummary{}, nil
	}
	if err != nil {
		return ReplaySummary{}, fmt.Errorf("open event log for replay: %w", err)
	}
	defer file.Close()
	summary := ReplaySummary{}
	scanner := bufio.NewScanner(file)
	buffer := make([]byte, 64*1024)
	scanner.Buffer(buffer, 4*1024*1024)
	for scanner.Scan() {
		var event Event
		if err := json.Unmarshal(scanner.Bytes(), &event); err != nil {
			return summary, fmt.Errorf("decode replay event: %w", err)
		}
		summary.Total++
		if !eventMatches(event, filter) {
			continue
		}
		if summary.FirstRevision == 0 {
			summary.FirstRevision = event.Revision
		}
		if event.Revision <= summary.LastRevision {
			return summary, errors.New("event revisions are not strictly increasing")
		}
		if err := apply(event); err != nil {
			return summary, fmt.Errorf("apply replay event %d: %w", event.Revision, err)
		}
		summary.LastRevision = event.Revision
		summary.Matched++
	}
	if err := scanner.Err(); err != nil {
		return summary, fmt.Errorf("scan replay log: %w", err)
	}
	return summary, nil
}

func (s *Store) Events(filter ReplayFilter) ([]Event, error) {
	events := make([]Event, 0)
	_, err := s.Replay(filter, func(event Event) error {
		events = append(events, event)
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.Slice(events, func(left, right int) bool {
		return events[left].Revision < events[right].Revision
	})
	return events, nil
}

func (s *Store) Verify() (ReplaySummary, error) {
	return s.Replay(ReplayFilter{}, func(event Event) error {
		if event.ID == "" || event.Kind == "" || event.Revision == 0 || event.OccurredAt.IsZero() {
			return errors.New("event envelope is incomplete")
		}
		if !json.Valid(event.Payload) {
			return errors.New("event payload is invalid")
		}
		return nil
	})
}
