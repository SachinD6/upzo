package queue

import (
	"context"
	"errors"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func TestMemoryQueuePubSubRoundtrip(t *testing.T) {
	q := NewMemoryQueue(8)
	defer q.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	gotTask := make(chan model.CheckTask, 1)
	taskDone := make(chan error, 1)
	go func() {
		taskDone <- q.SubscribeTasks(ctx, "eu", func(_ context.Context, task model.CheckTask) error {
			gotTask <- task
			return nil
		})
	}()
	gotResult := make(chan model.CheckResult, 1)
	resDone := make(chan error, 1)
	go func() {
		resDone <- q.SubscribeResults(ctx, func(_ context.Context, r model.CheckResult) error {
			gotResult <- r
			return nil
		})
	}()
	gotAlert := make(chan model.AlertEvent, 1)
	alertDone := make(chan error, 1)
	go func() {
		alertDone <- q.SubscribeAlerts(ctx, func(_ context.Context, ev model.AlertEvent) error {
			gotAlert <- ev
			return nil
		})
	}()

	// Give subscribers a moment to register.
	time.Sleep(20 * time.Millisecond)

	monID := uuid.New()
	task := model.CheckTask{TaskID: "t1", MonitorID: monID, Region: "eu", Target: "https://example.com"}
	if err := q.PublishTask(ctx, task); err != nil {
		t.Fatalf("publish task: %v", err)
	}
	select {
	case got := <-gotTask:
		if got.TaskID != "t1" || got.MonitorID != monID {
			t.Fatalf("unexpected task: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for task")
	}

	res := model.CheckResult{MonitorID: monID, Region: "eu", Ok: true, LatencyMs: 42}
	if err := q.PublishResult(ctx, res); err != nil {
		t.Fatalf("publish result: %v", err)
	}
	select {
	case got := <-gotResult:
		if got.LatencyMs != 42 || !got.Ok {
			t.Fatalf("unexpected result: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for result")
	}

	alert := model.AlertEvent{MonitorID: &monID, Event: "down", IdempotencyKey: "k1"}
	if err := q.PublishAlert(ctx, alert); err != nil {
		t.Fatalf("publish alert: %v", err)
	}
	select {
	case got := <-gotAlert:
		if got.IdempotencyKey != "k1" {
			t.Fatalf("unexpected alert: %+v", got)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for alert")
	}

	cancel()
	for name, ch := range map[string]chan error{"tasks": taskDone, "results": resDone, "alerts": alertDone} {
		select {
		case err := <-ch:
			if err != nil {
				t.Fatalf("%s subscribe returned error: %v", name, err)
			}
		case <-time.After(time.Second):
			t.Fatalf("%s subscribe did not exit on cancel", name)
		}
	}
}

func TestMemoryQueueBacklogBeforeSubscribe(t *testing.T) {
	q := NewMemoryQueue(4)
	defer q.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	monID := uuid.New()
	if err := q.PublishResult(ctx, model.CheckResult{MonitorID: monID, Region: "default", Ok: true}); err != nil {
		t.Fatal(err)
	}
	got := make(chan model.CheckResult, 1)
	done := make(chan error, 1)
	go func() {
		done <- q.SubscribeResults(ctx, func(_ context.Context, r model.CheckResult) error {
			got <- r
			return nil
		})
	}()
	select {
	case r := <-got:
		if r.MonitorID != monID {
			t.Fatalf("unexpected result: %+v", r)
		}
	case <-time.After(time.Second):
		t.Fatal("timed out waiting for backlogged result")
	}
	cancel()
	<-done
}

func TestMemoryQueueCloseRejectsAndUnblocks(t *testing.T) {
	q := NewMemoryQueue(2)
	ctx := context.Background()
	subDone := make(chan error, 1)
	go func() {
		subDone <- q.SubscribeResults(ctx, func(context.Context, model.CheckResult) error { return nil })
	}()
	time.Sleep(10 * time.Millisecond)
	if err := q.Close(); err != nil {
		t.Fatalf("close: %v", err)
	}
	if err := q.Close(); err != nil {
		t.Fatalf("second close: %v", err)
	}
	select {
	case err := <-subDone:
		if err != nil {
			t.Fatalf("subscribe returned error on close: %v", err)
		}
	case <-time.After(time.Second):
		t.Fatal("subscribe did not exit on close")
	}
	err := q.PublishResult(context.Background(), model.CheckResult{})
	if !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed, got %v", err)
	}
	if err := q.PublishTask(context.Background(), model.CheckTask{}); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed for task, got %v", err)
	}
	if err := q.SubscribeAlerts(context.Background(), func(context.Context, model.AlertEvent) error { return nil }); !errors.Is(err, ErrClosed) {
		t.Fatalf("expected ErrClosed on subscribe, got %v", err)
	}
}
