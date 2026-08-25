package model

import (
	"errors"
	"time"
)

type OperationStatus string

const (
	OperationPending   OperationStatus = "pending"
	OperationRunning   OperationStatus = "running"
	OperationSucceeded OperationStatus = "succeeded"
	OperationFailed    OperationStatus = "failed"
)

type Operation struct {
	ID         string          `json:"id"`
	Kind       string          `json:"kind"`
	RunID      string          `json:"run_id"`
	Status     OperationStatus `json:"status"`
	Detail     string          `json:"detail"`
	CreatedAt  time.Time       `json:"created_at"`
	FinishedAt *time.Time      `json:"finished_at,omitempty"`
}

type EquipmentStatus struct {
	ID         string         `json:"id"`
	Kind       string         `json:"kind"`
	OwnerRunID string         `json:"owner_run_id,omitempty"`
	Generation uint64         `json:"generation"`
	Available  bool           `json:"available"`
	Metrics    map[string]any `json:"metrics"`
	UpdatedAt  time.Time      `json:"updated_at"`
}

type Interlock struct {
	ID        string    `json:"id"`
	RunID     string    `json:"run_id"`
	Name      string    `json:"name"`
	Ready     bool      `json:"ready"`
	Reason    string    `json:"reason"`
	UpdatedAt time.Time `json:"updated_at"`
}

type Incident struct {
	ID         string     `json:"id"`
	RunID      string     `json:"run_id"`
	Component  string     `json:"component"`
	Severity   string     `json:"severity"`
	Message    string     `json:"message"`
	OccurredAt time.Time  `json:"occurred_at"`
	ResolvedAt *time.Time `json:"resolved_at,omitempty"`
}

type SpoolProof struct {
	ProofID      string    `json:"proof_id"`
	RunID        string    `json:"run_id"`
	SpoolID      string    `json:"spool_id"`
	PreviousID   string    `json:"previous_id"`
	ClampClosed  bool      `json:"clamp_closed"`
	TensionTaken bool      `json:"tension_taken"`
	RecordedAt   time.Time `json:"recorded_at"`
}

func (o Operation) Validate() error {
	if o.ID == "" || o.Kind == "" || o.Status == "" || o.CreatedAt.IsZero() {
		return errors.New("operation is incomplete")
	}
	return nil
}

func (s EquipmentStatus) Validate() error {
	if s.ID == "" || s.Kind == "" || s.Generation == 0 || s.UpdatedAt.IsZero() {
		return errors.New("equipment status is incomplete")
	}
	return nil
}

func (i Interlock) Validate() error {
	if i.ID == "" || i.Name == "" || i.UpdatedAt.IsZero() {
		return errors.New("interlock is incomplete")
	}
	if !i.Ready && i.Reason == "" {
		return errors.New("blocked interlock needs a reason")
	}
	return nil
}

func (p SpoolProof) Validate() error {
	if p.ProofID == "" || p.RunID == "" || p.SpoolID == "" || p.RecordedAt.IsZero() {
		return errors.New("spool proof is incomplete")
	}
	if !p.ClampClosed || !p.TensionTaken {
		return errors.New("spool proof is not complete")
	}
	return nil
}
