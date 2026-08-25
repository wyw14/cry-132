package preform

import (
	"context"
	"sync"
	"testing"
	"time"
)

// TestClaimIsExclusiveAcrossLines reproduces the manipulator race where line 1
// and line 2 start loading concurrently and both observed an empty loader.
// Before the fix, the original Claim released the lock between the empty-owner
// check and installing the lease (with a sleep in between), so both runs could
// install themselves as owner and both report "loader acquired". After the
// fix, the check-and-acquire happens inside a single critical section, so only
// one run drives the manipulator and the other must wait.
func TestClaimIsExclusiveAcrossLines(t *testing.T) {
	coordinator := NewCoordinator(time.Now)

	const goroutines = 16
	type result struct {
		lease Lease
		err   error
	}
	results := make([]result, goroutines)
	var wait sync.WaitGroup
	start := make(chan struct{})
	wait.Add(goroutines)
	for index := 0; index < goroutines; index++ {
		go func(i int) {
			defer wait.Done()
			<-start
			lease, err := coordinator.Claim(
				"run-"+string(rune('a'+i)),
				"line-"+string(rune('a'+i)),
				"preform-"+string(rune('a'+i)),
				uint64(i+1),
			)
			results[i] = result{lease: lease, err: err}
		}(index)
	}
	close(start)
	wait.Wait()

	var winners []result
	for _, r := range results {
		if r.err == nil {
			winners = append(winners, r)
		}
	}
	if len(winners) != 1 {
		var loserErrs []string
		for _, r := range results {
			if r.err != nil {
				loserErrs = append(loserErrs, r.err.Error())
			}
		}
		t.Fatalf("expected exactly one run to claim the loader, got %d winners (loser errors: %v)", len(winners), loserErrs)
	}

	winner := winners[0].lease
	if winner.RunID == "" || winner.FencingToken == 0 {
		t.Fatalf("winning lease is incomplete: %+v", winner)
	}
	if owner, ok := coordinator.Owner(); !ok || owner.RunID != winner.RunID {
		t.Fatalf("loader owner %v does not match winner %v", owner, winner)
	}

	// Only the winner can drive the manipulator.
	if !coordinator.CanDrive(winner.RunID, winner.PreformGeneration, winner.FencingToken) {
		t.Fatalf("winner cannot drive the manipulator")
	}
	for _, r := range results {
		if r.err == nil {
			continue
		}
		if coordinator.CanDrive(r.lease.RunID, r.lease.PreformGeneration, r.lease.FencingToken) {
			t.Fatalf("loser %q unexpectedly allowed to drive the manipulator", r.lease.RunID)
		}
	}

	// After the winner releases, another line may claim the now-free manipulator.
	if err := coordinator.Release(winner.ID, winner.FencingToken); err != nil {
		t.Fatalf("release winner: %v", err)
	}
	next, err := coordinator.Claim("run-waiter", "line-waiter", "preform-waiter", 9)
	if err != nil {
		t.Fatalf("waiting line must claim after release, got %v", err)
	}
	if next.FencingToken != winner.FencingToken+1 {
		t.Fatalf("fencing token must advance after release, got %d then %d", winner.FencingToken, next.FencingToken)
	}
}

// TestClaimAndLoadSerializesManipulatorMove ensures the higher-level
// ClaimAndLoad path also lets only one run drive the shared loader, and that
// the losing run's preform is never moved onto the manipulator.
func TestClaimAndLoadSerializesManipulatorMove(t *testing.T) {
	coordinator := NewCoordinator(time.Now)
	loader := NewSimulatedLoader()

	ctx := context.Background()
	const contenders = 8
	var wait sync.WaitGroup
	start := make(chan struct{})
	errs := make([]error, contenders)
	leases := make([]Lease, contenders)
	wait.Add(contenders)
	for index := 0; index < contenders; index++ {
		go func(i int) {
			defer wait.Done()
			<-start
			lease, err := coordinator.ClaimAndLoad(ctx, loader, LoadRequest{
				RunID:             "run-" + string(rune('a'+i)),
				LineID:            "line-" + string(rune('a'+i)),
				PreformID:         "preform-" + string(rune('a'+i)),
				PreformGeneration: uint64(i + 1),
			})
			leases[i] = lease
			errs[i] = err
		}(index)
	}
	close(start)
	wait.Wait()

	var successCount int
	for _, err := range errs {
		if err == nil {
			successCount++
		}
	}
	if successCount != 1 {
		t.Fatalf("expected exactly one ClaimAndLoad to succeed, got %d", successCount)
	}

	moves := loader.Moves()
	if len(moves) != 1 {
		t.Fatalf("manipulator must move exactly one preform, got %d moves: %+v", len(moves), moves)
	}

	// Every loser must have failed before the loader moved anything, so the
	// manipulator never carried a second target position.
	var loserCount int
	for i, err := range errs {
		if err == nil {
			continue
		}
		loserCount++
		if leases[i].ID != "" {
			t.Fatalf("loser %d must not receive a lease, got %+v", i, leases[i])
		}
	}
	if loserCount != contenders-1 {
		t.Fatalf("expected %d losers, got %d", contenders-1, loserCount)
	}
}
