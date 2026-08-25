package preform

import (
	"context"
	"errors"
	"sync"
	"time"
)

type LoadRequest struct {
	RunID             string        `json:"run_id"`
	LineID            string        `json:"line_id"`
	PreformID         string        `json:"preform_id"`
	PreformGeneration uint64        `json:"preform_generation"`
	FencingToken      uint64        `json:"fencing_token"`
	TravelTime        time.Duration `json:"travel_time"`
}

type Loader interface {
	Move(context.Context, LoadRequest) error
}

type SimulatedLoader struct {
	mu       sync.Mutex
	moves    []LoadRequest
	lastSeen uint64
}

func NewSimulatedLoader() *SimulatedLoader {
	return &SimulatedLoader{}
}

func (l *SimulatedLoader) Move(ctx context.Context, request LoadRequest) error {
	if request.RunID == "" || request.LineID == "" || request.PreformID == "" {
		return errors.New("load request identity is incomplete")
	}
	if request.PreformGeneration == 0 || request.FencingToken == 0 {
		return errors.New("load request generation is invalid")
	}
	if request.TravelTime > 0 {
		timer := time.NewTimer(request.TravelTime)
		defer timer.Stop()
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-timer.C:
		}
	}
	l.mu.Lock()
	defer l.mu.Unlock()
	if request.FencingToken <= l.lastSeen {
		return errors.New("load request was fenced")
	}
	l.lastSeen = request.FencingToken
	l.moves = append(l.moves, request)
	return nil
}

func (l *SimulatedLoader) Moves() []LoadRequest {
	l.mu.Lock()
	defer l.mu.Unlock()
	result := make([]LoadRequest, len(l.moves))
	copy(result, l.moves)
	return result
}

func (l *SimulatedLoader) Reset() {
	l.mu.Lock()
	l.moves = nil
	l.mu.Unlock()
}
