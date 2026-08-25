package journal

import (
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/model"
)

func (s *Store) AppendOperation(operation model.Operation) (Event, error) {
	if err := operation.Validate(); err != nil {
		return Event{}, err
	}
	event, err := s.Append("operation."+string(operation.Status), operation.RunID, operation)
	if err != nil {
		return Event{}, fmt.Errorf("append operation: %w", err)
	}
	return event, nil
}

func (s *Store) AppendIncident(incident model.Incident) (Event, error) {
	if incident.ID == "" || incident.Component == "" || incident.Severity == "" || incident.Message == "" {
		return Event{}, errors.New("incident is incomplete")
	}
	if incident.OccurredAt.IsZero() {
		return Event{}, errors.New("incident time is empty")
	}
	event, err := s.Append("incident.recorded", incident.RunID, incident)
	if err != nil {
		return Event{}, fmt.Errorf("append incident: %w", err)
	}
	return event, nil
}

func (s *Store) AppendInterlock(interlock model.Interlock) (Event, error) {
	if err := interlock.Validate(); err != nil {
		return Event{}, err
	}
	event, err := s.Append("interlock.observed", interlock.RunID, interlock)
	if err != nil {
		return Event{}, fmt.Errorf("append interlock: %w", err)
	}
	return event, nil
}
