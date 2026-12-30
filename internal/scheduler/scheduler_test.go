package scheduler

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
)

func TestNewSchedulerDefaults(t *testing.T) {
	s := NewScheduler(nil, nil, Config{})
	cfg := s.Config()
	if cfg.NodeID == "" {
		t.Fatal("expected generated NodeID")
	}
	if cfg.Interval != time.Second {
		t.Fatalf("Interval=%v want 1s", cfg.Interval)
	}
	if cfg.BatchSize != 200 {
		t.Fatalf("BatchSize=%d want 200", cfg.BatchSize)
	}
	if cfg.MaxBatchesPerTick != 10 {
		t.Fatalf("MaxBatchesPerTick=%d want 10", cfg.MaxBatchesPerTick)
	}
	if cfg.LeaseTTL != 15*time.Second {
		t.Fatalf("LeaseTTL=%v want 15s", cfg.LeaseTTL)
	}
	if cfg.DefaultRegion != "default" {
		t.Fatalf("DefaultRegion=%q want default", cfg.DefaultRegion)
	}
}

func TestTickOnceDrainsBacklogUpToMaxBatches(t *testing.T) {
	s := NewScheduler(nil, nil, Config{BatchSize: 200, MaxBatchesPerTick: 10})
	var calls int
	s.heartbeatFn = func(context.Context) error { return nil }
	s.privateRegionsFn = func(context.Context) (map[string]bool, error) { return map[string]bool{}, nil }
	s.dispatchDueFn = func(context.Context, map[string]bool) (int, error) {
		calls++
		return 200, nil // always full backlog
	}
	s.staleHeartbeatFn = func(context.Context) (int, error) { return 0, nil }

	if err := s.TickOnce(context.Background()); err != nil {
		t.Fatalf("TickOnce error: %v", err)
	}
	if calls != 10 {
		t.Fatalf("dispatch calls=%d want 10 (capped at MaxBatchesPerTick)", calls)
	}
}

func TestTickOnceStopsEarlyWhenPartialBatch(t *testing.T) {
	s := NewScheduler(nil, nil, Config{BatchSize: 200, MaxBatchesPerTick: 10})
	counts := []int{200, 200, 42}
	var calls int
	s.heartbeatFn = func(context.Context) error { return nil }
	s.privateRegionsFn = func(context.Context) (map[string]bool, error) { return map[string]bool{}, nil }
	s.dispatchDueFn = func(context.Context, map[string]bool) (int, error) {
		n := counts[calls]
		calls++
		return n, nil
	}
	s.staleHeartbeatFn = func(context.Context) (int, error) { return 0, nil }

	if err := s.TickOnce(context.Background()); err != nil {
		t.Fatalf("TickOnce error: %v", err)
	}
	if calls != 3 {
		t.Fatalf("dispatch calls=%d want 3", calls)
	}
}

func TestTickOnceStopsOnErrorAndCancel(t *testing.T) {
	s := NewScheduler(nil, nil, Config{BatchSize: 100, MaxBatchesPerTick: 10})
	var calls int
	s.heartbeatFn = func(context.Context) error { return nil }
	s.privateRegionsFn = func(context.Context) (map[string]bool, error) { return map[string]bool{}, nil }
	s.dispatchDueFn = func(context.Context, map[string]bool) (int, error) {
		calls++
		if calls == 2 {
			return 100, errors.New("queue unavailable")
		}
		return 100, nil
	}
	s.staleHeartbeatFn = func(context.Context) (int, error) { return 0, nil }

	if err := s.TickOnce(context.Background()); err == nil {
		t.Fatal("expected error from TickOnce")
	}
	if calls != 2 {
		t.Fatalf("dispatch calls=%d want 2", calls)
	}

	// Context cancellation stops immediately.
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	calls = 0
	s.dispatchDueFn = func(context.Context, map[string]bool) (int, error) {
		calls++
		return 100, nil
	}
	if err := s.TickOnce(ctx); err != nil {
		t.Fatalf("unexpected error on canceled ctx: %v", err)
	}
	if calls != 0 {
		t.Fatalf("expected 0 dispatch calls on canceled ctx, got %d", calls)
	}
}

func TestDispatchMonitorSkipsPrivateRegions(t *testing.T) {
	q := queue.NewMemoryQueue(8)
	defer q.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	got := make(chan model.CheckTask, 4)
	done := make(chan error, 1)
	go func() {
		done <- q.SubscribeTasks(ctx, "us-east", func(_ context.Context, task model.CheckTask) error {
			got <- task
			return nil
		})
	}()
	time.Sleep(15 * time.Millisecond)

	s := NewScheduler(nil, q, Config{DefaultRegion: "default"})
	monID := uuid.New()
	err := s.dispatchMonitor(ctx, claimedMonitor{
		id:          monID,
		name:        "api",
		typ:         string(model.MonitorHTTP),
		target:      "https://example.com",
		method:      "GET",
		timeoutMs:   5000,
		regions:     []string{"us-east", "vpc-internal"},
		leaseFence:  7,
		dueAt:       time.Now().UTC(),
		verifyTLS:   true,
		followRedir: true,
	}, map[string]bool{"vpc-internal": true})
	if err != nil {
		t.Fatalf("dispatchMonitor error: %v", err)
	}

	select {
	case task := <-got:
		if task.MonitorID != monID || task.Region != "us-east" || task.FenceToken != 7 {
			t.Fatalf("unexpected task: %+v", task)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for public region task")
	}
	if depth := q.MemQueueDepth(queue.TaskTopic("vpc-internal")); depth != 0 {
		t.Fatalf("expected private region skipped, got depth=%d", depth)
	}

	cancel()
	<-done
}
