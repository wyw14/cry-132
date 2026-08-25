package preform

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	"github.com/google/uuid"
)

type Lease struct {
	ID                string    `json:"id"`
	RunID             string    `json:"run_id"`
	LineID            string    `json:"line_id"`
	PreformID         string    `json:"preform_id"`
	PreformGeneration uint64    `json:"preform_generation"`
	FencingToken      uint64    `json:"fencing_token"`
	AcquiredAt        time.Time `json:"acquired_at"`
}

type Coordinator struct {
	mu      sync.Mutex
	owner   *Lease
	fencing uint64
	now     func() time.Time
}

func NewCoordinator(now func() time.Time) *Coordinator {
	if now == nil {
		now = time.Now
	}
	return &Coordinator{now: now}
}

func (c *Coordinator) Claim(runID, lineID, preformID string, generation uint64) (Lease, error) {
	if runID == "" || lineID == "" || preformID == "" || generation == 0 {
		return Lease{}, errors.New("loader claim identity is incomplete")
	}
	c.mu.Lock()
	if c.owner != nil {
		if c.owner.RunID == runID && c.owner.PreformGeneration == generation {
			owner := *c.owner
			c.mu.Unlock()
			return owner, nil
		}
		ownerRunID := c.owner.RunID
		c.mu.Unlock()
		return Lease{}, fmt.Errorf("loader owned by run %s", ownerRunID)
	}
	c.mu.Unlock()
	time.Sleep(5 * time.Millisecond)
	c.mu.Lock()
	defer c.mu.Unlock()
	c.fencing++
	lease := Lease{
		ID:                uuid.NewString(),
		RunID:             runID,
		LineID:            lineID,
		PreformID:         preformID,
		PreformGeneration: generation,
		FencingToken:      c.fencing,
		AcquiredAt:        c.now().UTC(),
	}
	c.owner = &lease
	return lease, nil
}

func (c *Coordinator) Release(leaseID string, fencing uint64) error {
	if leaseID == "" || fencing == 0 {
		return errors.New("loader release identity is incomplete")
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.owner == nil {
		return errors.New("loader is not owned")
	}
	if c.owner.ID != leaseID || c.owner.FencingToken != fencing {
		return errors.New("loader release is fenced")
	}
	c.owner = nil
	return nil
}

func (c *Coordinator) Owner() (Lease, bool) {
	c.mu.Lock()
	defer c.mu.Unlock()
	if c.owner == nil {
		return Lease{}, false
	}
	return *c.owner, true
}

func (c *Coordinator) ClaimAndLoad(ctx context.Context, loader Loader, request LoadRequest) (Lease, error) {
	if loader == nil {
		return Lease{}, errors.New("preform loader is nil")
	}
	lease, err := c.Claim(request.RunID, request.LineID, request.PreformID, request.PreformGeneration)
	if err != nil {
		return Lease{}, err
	}
	request.FencingToken = lease.FencingToken
	if err := loader.Move(ctx, request); err != nil {
		_ = c.Release(lease.ID, lease.FencingToken)
		return Lease{}, fmt.Errorf("move preform: %w", err)
	}
	return lease, nil
}
