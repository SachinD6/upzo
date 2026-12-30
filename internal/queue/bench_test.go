package queue

import (
	"context"
	"testing"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func BenchmarkMemoryQueueRoundtrip(b *testing.B) {
	q := NewMemoryQueue(1024)
	defer q.Close()
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()

	received := make(chan struct{}, 1)
	go func() {
		_ = q.SubscribeResults(ctx, func(context.Context, model.CheckResult) error {
			received <- struct{}{}
			return nil
		})
	}()

	monitorID := uuid.MustParse("00000000-0000-0000-0000-000000000001")
	result := model.CheckResult{MonitorID: monitorID, Region: "default", Ok: true, LatencyMs: 42}
	// Warm up subscriber registration before timing starts.
	if err := q.PublishResult(ctx, result); err != nil {
		b.Fatalf("warmup publish result: %v", err)
	}
	<-received

	b.ReportAllocs()
	b.ResetTimer()
	for i := 0; i < b.N; i++ {
		if err := q.PublishResult(ctx, result); err != nil {
			b.Fatalf("publish result: %v", err)
		}
		<-received
	}
}
