package consensus

import (
	"context"
	"sync"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func state(region string, ok bool, latencyMs int, age time.Duration, now time.Time) model.RegionState {
	return model.RegionState{
		Region:    region,
		Ok:        ok,
		LatencyMs: latencyMs,
		CheckedAt: now.Add(-age),
	}
}

func TestEvaluateQuorumSingleRegionHealthyAndDown(t *testing.T) {
	now := time.Now().UTC()
	healthy := []model.RegionState{state("default", true, 30, time.Second, now)}

	res := EvaluateQuorum(QuorumInput{
		CurrentStatus:        model.StatusUp,
		RegionStates:         healthy,
		QuorumThreshold:      1,
		FailureThreshold:     2,
		RecoveryThreshold:    2,
		IntervalSeconds:      60,
		ConsecutiveFailures:  3,
		ConsecutiveSuccesses: 3,
		Now:                  now,
	})
	if res.NextStatus != model.StatusUp {
		t.Fatalf("expected up, got %s", res.NextStatus)
	}
	if res.FailingRegions != 0 || res.PassingRegions != 1 {
		t.Fatalf("unexpected counts: %+v", res)
	}
	if res.ConsecutiveFailures != 0 || res.ConsecutiveSuccesses != 4 {
		t.Fatalf("unexpected counters: %+v", res)
	}

	failing := []model.RegionState{state("default", false, 0, time.Second, now)}
	// First failure below failure_threshold=2 holds up status.
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:     model.StatusUp,
		RegionStates:      failing,
		QuorumThreshold:   1,
		FailureThreshold:  2,
		RecoveryThreshold: 2,
		IntervalSeconds:   60,
		Now:               now,
	})
	if res.NextStatus != model.StatusUp || !res.QuorumFailed || res.ConsecutiveFailures != 1 {
		t.Fatalf("first failure should hold up and count 1: %+v", res)
	}
	// Second consecutive failure trips down.
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:       model.StatusUp,
		RegionStates:        failing,
		QuorumThreshold:     1,
		FailureThreshold:    2,
		RecoveryThreshold:   2,
		IntervalSeconds:     60,
		ConsecutiveFailures: 1,
		Now:                 now,
	})
	if res.NextStatus != model.StatusDown || res.ConsecutiveFailures != 2 {
		t.Fatalf("second failure should be down: %+v", res)
	}
}

func TestEvaluateQuorumTwoOfThree(t *testing.T) {
	now := time.Now().UTC()

	twoFailing := []model.RegionState{
		state("us-east", false, 0, time.Second, now),
		state("eu-west", false, 0, 2*time.Second, now),
		state("ap-south", true, 50, time.Second, now),
	}
	res := EvaluateQuorum(QuorumInput{
		CurrentStatus:     model.StatusUp,
		RegionStates:      twoFailing,
		QuorumThreshold:   2,
		FailureThreshold:  1,
		RecoveryThreshold: 2,
		IntervalSeconds:   60,
		Now:               now,
	})
	if res.NextStatus != model.StatusDown {
		t.Fatalf("2/3 failing with quorum 2 should be down: %+v", res)
	}
	if !res.QuorumFailed || res.FailingRegions != 2 || res.PassingRegions != 1 {
		t.Fatalf("unexpected quorum result: %+v", res)
	}

	oneFailing := []model.RegionState{
		state("us-east", true, 50, time.Second, now),
		state("eu-west", false, 0, time.Second, now),
		state("ap-south", true, 60, time.Second, now),
	}
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:     model.StatusUp,
		RegionStates:      oneFailing,
		QuorumThreshold:   2,
		FailureThreshold:  1,
		RecoveryThreshold: 2,
		IntervalSeconds:   60,
		Now:               now,
	})
	if res.NextStatus != model.StatusDegraded {
		t.Fatalf("1/3 failing with quorum 2 should be degraded: %+v", res)
	}
	if res.QuorumFailed || !res.Degraded || res.FailingRegions != 1 {
		t.Fatalf("unexpected degraded result: %+v", res)
	}
}

func TestEvaluateQuorumIgnoresStaleRegionStates(t *testing.T) {
	now := time.Now().UTC()
	// Two stale failures must be ignored; only the fresh healthy region counts.
	states := []model.RegionState{
		state("us-east", false, 0, 10*time.Minute, now),
		state("eu-west", false, 0, 6*time.Minute, now),
		state("ap-south", true, 40, time.Second, now),
	}
	res := EvaluateQuorum(QuorumInput{
		CurrentStatus:        model.StatusDown,
		RegionStates:         states,
		QuorumThreshold:      2,
		FailureThreshold:     1,
		RecoveryThreshold:    2,
		IntervalSeconds:      60,
		ConsecutiveSuccesses: 1,
		Now:                  now,
	})
	if res.StaleIgnored != 2 {
		t.Fatalf("expected 2 stale ignored, got %d", res.StaleIgnored)
	}
	if res.FailingRegions != 0 || res.QuorumFailed {
		t.Fatalf("stale failures should not count: %+v", res)
	}
	// Recovery threshold 2 with 1 prior success => now recovers.
	if res.NextStatus != model.StatusUp || res.ConsecutiveSuccesses != 2 {
		t.Fatalf("expected recovery to up: %+v", res)
	}
}

func TestEvaluateQuorumMaintenanceAndPausedOverride(t *testing.T) {
	now := time.Now().UTC()
	states := []model.RegionState{state("default", false, 0, time.Second, now)}

	res := EvaluateQuorum(QuorumInput{
		CurrentStatus:   model.StatusDown,
		Maintenance:     true,
		RegionStates:    states,
		QuorumThreshold: 1,
		Now:             now,
	})
	if res.NextStatus != model.StatusMaintenance {
		t.Fatalf("maintenance should override to maintenance, got %s", res.NextStatus)
	}
	if res.ConsecutiveFailures != 0 || res.ConsecutiveSuccesses != 0 {
		t.Fatalf("maintenance should reset counters: %+v", res)
	}

	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:   model.StatusDown,
		Paused:          true,
		RegionStates:    states,
		QuorumThreshold: 1,
		Now:             now,
	})
	if res.NextStatus != model.StatusPaused {
		t.Fatalf("paused should override to paused, got %s", res.NextStatus)
	}
}

func TestEvaluateQuorumLatencyDegraded(t *testing.T) {
	now := time.Now().UTC()
	res := EvaluateQuorum(QuorumInput{
		CurrentStatus:   model.StatusUp,
		RegionStates:    []model.RegionState{state("default", true, 450, time.Second, now)},
		QuorumThreshold: 1,
		MaxLatencyMs:    200,
		Now:             now,
	})
	if res.NextStatus != model.StatusDegraded || !res.Degraded || !res.LatencyDegraded {
		t.Fatalf("high latency should be degraded: %+v", res)
	}
	// From degraded, a healthy fast result returns to up immediately.
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:   model.StatusDegraded,
		RegionStates:    []model.RegionState{state("default", true, 50, time.Second, now)},
		QuorumThreshold: 1,
		MaxLatencyMs:    200,
		Now:             now,
	})
	if res.NextStatus != model.StatusUp {
		t.Fatalf("degraded should recover to up: %+v", res)
	}
}

func TestEvaluateQuorumHysteresisThresholds(t *testing.T) {
	now := time.Now().UTC()
	failing := []model.RegionState{state("default", false, 0, time.Second, now)}
	healthy := []model.RegionState{state("default", true, 20, time.Second, now)}

	// Degraded -> down needs FailureThreshold consecutive quorum failures.
	res := EvaluateQuorum(QuorumInput{
		CurrentStatus:       model.StatusDegraded,
		RegionStates:        failing,
		QuorumThreshold:     1,
		FailureThreshold:    3,
		RecoveryThreshold:   2,
		Now:                 now,
		ConsecutiveFailures: 1,
	})
	if res.NextStatus != model.StatusDegraded || res.ConsecutiveFailures != 2 {
		t.Fatalf("failure 2/3 should stay degraded: %+v", res)
	}
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:       model.StatusDegraded,
		RegionStates:        failing,
		QuorumThreshold:     1,
		FailureThreshold:    3,
		RecoveryThreshold:   2,
		Now:                 now,
		ConsecutiveFailures: 2,
	})
	if res.NextStatus != model.StatusDown || res.ConsecutiveFailures != 3 {
		t.Fatalf("failure 3/3 should go down: %+v", res)
	}

	// Down -> up needs RecoveryThreshold consecutive successes.
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:        model.StatusDown,
		RegionStates:         healthy,
		QuorumThreshold:      1,
		FailureThreshold:     3,
		RecoveryThreshold:    2,
		ConsecutiveSuccesses: 0,
		Now:                  now,
	})
	if res.NextStatus != model.StatusDown || res.ConsecutiveSuccesses != 1 {
		t.Fatalf("first success should stay down: %+v", res)
	}
	res = EvaluateQuorum(QuorumInput{
		CurrentStatus:        model.StatusDown,
		RegionStates:         healthy,
		QuorumThreshold:      1,
		FailureThreshold:     3,
		RecoveryThreshold:    2,
		ConsecutiveSuccesses: 1,
		Now:                  now,
	})
	if res.NextStatus != model.StatusUp || res.ConsecutiveSuccesses != 2 {
		t.Fatalf("second success should recover: %+v", res)
	}
}

func BenchmarkEvaluateQuorum(b *testing.B) {
	now := time.Now().UTC()
	in := QuorumInput{
		CurrentStatus: model.StatusUp,
		RegionStates: []model.RegionState{
			state("us-east", true, 42, time.Second, now),
			state("eu-west", true, 55, 2*time.Second, now),
			state("ap-south", true, 63, time.Second, now),
		},
		QuorumThreshold:      2,
		MaxLatencyMs:         500,
		FailureThreshold:     2,
		RecoveryThreshold:    2,
		IntervalSeconds:      60,
		ConsecutiveSuccesses: 1,
		Now:                  now,
	}
	b.ReportAllocs()
	for b.Loop() {
		res := EvaluateQuorum(in)
		if res.NextStatus != model.StatusUp {
			b.Fatalf("unexpected status %s", res.NextStatus)
		}
	}
}

func TestEvaluateQuorumConcurrent(t *testing.T) {
	now := time.Now().UTC()
	var wg sync.WaitGroup
	for g := 0; g < 16; g++ {
		wg.Add(1)
		go func(id int) {
			defer wg.Done()
			states := []model.RegionState{
				state("us-east", id%2 == 0, 40+id, time.Second, now),
				state("eu-west", true, 55, time.Second, now),
				state("ap-south", id%3 != 0, 70, time.Second, now),
			}
			for i := 0; i < 200; i++ {
				res := EvaluateQuorum(QuorumInput{
					CurrentStatus:     model.StatusUp,
					RegionStates:      states,
					QuorumThreshold:   2,
					MaxLatencyMs:      200,
					FailureThreshold:  2,
					RecoveryThreshold: 2,
					IntervalSeconds:   60,
					Now:               now,
				})
				if res.NextStatus == "" {
					t.Errorf("empty NextStatus")
					return
				}
			}
		}(g)
	}
	wg.Wait()
}

func TestMonitorLockStripeDistribution(t *testing.T) {
	seen := make(map[uint32]int, monitorLockStripes)
	for i := 0; i < 1024; i++ {
		id := uuid.New()
		stripe := monitorLockStripe(id)
		if stripe >= monitorLockStripes {
			t.Fatalf("stripe out of range: %d", stripe)
		}
		seen[stripe]++
	}
	if len(seen) < monitorLockStripes/2 {
		t.Fatalf("poor lock stripe distribution: only %d/%d stripes hit", len(seen), monitorLockStripes)
	}
}

func TestShouldSendExpiryAlert(t *testing.T) {
	now := time.Date(2026, 1, 1, 0, 0, 0, 0, time.UTC)
	soon := now.Add(5 * 24 * time.Hour)
	expired := now.Add(-2 * time.Hour)
	far := now.Add(60 * 24 * time.Hour)

	domainMon := monitorRecord{typ: string(model.MonitorDomain), tlsWarnDays: 14}
	tlsMon := monitorRecord{typ: string(model.MonitorTLS), tlsWarnDays: 14}

	if !shouldSendExpiryAlert(domainMon, model.CheckResult{TLSExpiry: &soon}, model.StatusDown, now) {
		t.Fatal("expected domain_expiring to fire for expiring (not yet expired) domain even when StatusDown")
	}
	if shouldSendExpiryAlert(domainMon, model.CheckResult{TLSExpiry: &expired}, model.StatusDown, now) {
		t.Fatal("did not expect domain_expiring for already-expired domain in StatusDown")
	}
	if shouldSendExpiryAlert(domainMon, model.CheckResult{TLSExpiry: &far}, model.StatusUp, now) {
		t.Fatal("did not expect domain_expiring outside warn window")
	}
	if shouldSendExpiryAlert(tlsMon, model.CheckResult{TLSExpiry: &soon}, model.StatusDown, now) {
		t.Fatal("did not expect tls_expiring when TLS monitor is StatusDown")
	}
	if !shouldSendExpiryAlert(tlsMon, model.CheckResult{TLSExpiry: &soon}, model.StatusDegraded, now) {
		t.Fatal("expected tls_expiring when TLS monitor is StatusDegraded")
	}
	if shouldSendExpiryAlert(domainMon, model.CheckResult{TLSExpiry: &soon}, model.StatusMaintenance, now) {
		t.Fatal("did not expect expiry alert during maintenance")
	}
	if shouldSendExpiryAlert(domainMon, model.CheckResult{TLSExpiry: &soon}, model.StatusPaused, now) {
		t.Fatal("did not expect expiry alert while paused")
	}
}

func TestEngineSetContextAndShutdown(t *testing.T) {
	eng := NewEngine(nil, nil)
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	eng.SetContext(ctx)

	shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), time.Second)
	defer shutdownCancel()
	if err := eng.Shutdown(shutdownCtx); err != nil {
		t.Fatalf("unexpected Shutdown error: %v", err)
	}
}
