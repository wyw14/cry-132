package preform_test

import (
	"context"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/wyw14/cry-132/internal/preform"
)

func TestConcurrentRunsKeepPreformLoaderExclusive(t *testing.T) {
	coordinator := preform.NewCoordinator(nil)
	loader := preform.NewSimulatedLoader()
	start := make(chan struct{})
	var ready sync.WaitGroup
	var done sync.WaitGroup
	var acquired atomic.Int32
	ready.Add(2)
	done.Add(2)
	for index := 0; index < 2; index++ {
		index := index
		go func() {
			defer done.Done()
			ready.Done()
			<-start
			_, err := coordinator.ClaimAndLoad(context.Background(), loader, preform.LoadRequest{
				RunID:             "run-" + string(rune('a'+index)),
				LineID:            "line-" + string(rune('a'+index)),
				PreformID:         "preform-" + string(rune('a'+index)),
				PreformGeneration: 1,
			})
			if err == nil {
				acquired.Add(1)
			}
		}()
	}
	ready.Wait()
	close(start)
	done.Wait()
	if acquired.Load() != 1 {
		t.Fatalf("expected one loader owner, got %d", acquired.Load())
	}
	if len(loader.Moves()) != 1 {
		t.Fatalf("expected one mechanical move, got %d", len(loader.Moves()))
	}
}
