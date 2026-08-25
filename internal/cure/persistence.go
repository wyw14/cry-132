package cure

import (
	"context"
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/journal"
	"github.com/wyw14/cry-132/internal/model"
)

type JournalTraceStore struct {
	store *journal.Store
}

func NewJournalTraceStore(store *journal.Store) (*JournalTraceStore, error) {
	if store == nil {
		return nil, errors.New("journal store is nil")
	}
	return &JournalTraceStore{store: store}, nil
}

func (s *JournalTraceStore) PersistDose(ctx context.Context, trace model.DoseTrace) error {
	if ctx == nil {
		return errors.New("dose persistence context is nil")
	}
	if err := trace.Validate(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if _, err := s.store.Append("cure.dose_durable", trace.RunID, trace); err != nil {
		return fmt.Errorf("append dose trace: %w", err)
	}
	if err := s.store.WriteSnapshot("dose-"+trace.SegmentID, trace); err != nil {
		return fmt.Errorf("write dose snapshot: %w", err)
	}
	return nil
}

func (s *JournalTraceStore) ReadDose(segmentID string) (model.DoseTrace, uint64, error) {
	if segmentID == "" {
		return model.DoseTrace{}, 0, errors.New("segment identity is empty")
	}
	var trace model.DoseTrace
	revision, err := s.store.ReadSnapshot("dose-"+segmentID, &trace)
	if err != nil {
		return model.DoseTrace{}, 0, err
	}
	if err := trace.Validate(); err != nil {
		return model.DoseTrace{}, 0, err
	}
	return trace, revision, nil
}
