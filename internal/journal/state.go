package journal

import (
	"errors"
	"os"
	"time"
)

type Health struct {
	Directory       string    `json:"directory"`
	Revision        uint64    `json:"revision"`
	EventLogPresent bool      `json:"event_log_present"`
	VerifiedEvents  int       `json:"verified_events"`
	CheckedAt       time.Time `json:"checked_at"`
}

func (s *Store) Health() (Health, error) {
	summary, err := s.Verify()
	if err != nil {
		return Health{}, err
	}
	_, statErr := os.Stat(s.eventPath)
	present := statErr == nil
	if statErr != nil && !errors.Is(statErr, os.ErrNotExist) {
		return Health{}, statErr
	}
	return Health{
		Directory:       s.directory,
		Revision:        s.Revision(),
		EventLogPresent: present,
		VerifiedEvents:  summary.Matched,
		CheckedAt:       time.Now().UTC(),
	}, nil
}

func (h Health) Ready() bool {
	return h.Directory != "" && h.Revision >= uint64(h.VerifiedEvents)
}

func (h Health) Validate() error {
	if h.Directory == "" || h.CheckedAt.IsZero() {
		return errors.New("journal health is incomplete")
	}
	if h.Revision < uint64(h.VerifiedEvents) {
		return errors.New("journal health revision is inconsistent")
	}
	return nil
}
