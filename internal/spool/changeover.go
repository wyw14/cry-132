package spool

import (
	"context"
	"errors"
	"fmt"

	"github.com/wyw14/cry-132/internal/journal"
	"github.com/wyw14/cry-132/internal/model"
)

type JournalProofStore struct {
	store *journal.Store
}

func NewJournalProofStore(store *journal.Store) (*JournalProofStore, error) {
	if store == nil {
		return nil, errors.New("journal store is nil")
	}
	return &JournalProofStore{store: store}, nil
}

func (s *JournalProofStore) PersistSpoolProof(ctx context.Context, proof model.SpoolProof) error {
	if ctx == nil {
		return errors.New("spool proof context is nil")
	}
	if err := proof.Validate(); err != nil {
		return err
	}
	select {
	case <-ctx.Done():
		return ctx.Err()
	default:
	}
	if _, err := s.store.Append("spool.handover_proved", proof.RunID, proof); err != nil {
		return fmt.Errorf("append spool proof: %w", err)
	}
	if err := s.store.WriteSnapshot("spool-"+proof.RunID, proof); err != nil {
		return fmt.Errorf("write spool proof snapshot: %w", err)
	}
	return nil
}

func (s *JournalProofStore) Read(runID string) (model.SpoolProof, uint64, error) {
	var proof model.SpoolProof
	revision, err := s.store.ReadSnapshot("spool-"+runID, &proof)
	if err != nil {
		return model.SpoolProof{}, 0, err
	}
	if err := proof.Validate(); err != nil {
		return model.SpoolProof{}, 0, err
	}
	return proof, revision, nil
}
