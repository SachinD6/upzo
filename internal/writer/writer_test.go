package writer

import (
	"context"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgtype"

	"github.com/SachinD6/upzo/internal/model"
)

func TestDispatchOnResultSameMonitorStrictOrder(t *testing.T) {
	var mu sync.Mutex
	var seen []int
	idA := uuid.New()
	idB := uuid.New()
	w := NewWriter(nil, nil, Config{
		EvalConcurrency: 8,
		OnResult: func(_ context.Context, r model.CheckResult) {
			if r.MonitorID == idB {
				time.Sleep(time.Millisecond)
			}
			mu.Lock()
			if r.MonitorID == idA {
				seen = append(seen, r.StatusCode)
			}
			mu.Unlock()
		},
	})

	batch := make([]model.CheckResult, 0, 40)
	for i := 0; i < 20; i++ {
		batch = append(batch, model.CheckResult{MonitorID: idA, StatusCode: i + 1})
		batch = append(batch, model.CheckResult{MonitorID: idB, StatusCode: i + 1})
	}
	w.dispatchOnResult(context.Background(), batch)

	if len(seen) != 20 {
		t.Fatalf("got %d events for monitor A, want 20", len(seen))
	}
	for i, got := range seen {
		if got != i+1 {
			t.Fatalf("monitor A event order broken at %d: got %d want %d", i, got, i+1)
		}
	}
}

func TestDispatchOnResultDifferentMonitorsConcurrent(t *testing.T) {
	const monitors = 4
	started := make(chan struct{}, monitors)
	release := make(chan struct{})
	w := NewWriter(nil, nil, Config{
		EvalConcurrency: monitors,
		OnResult: func(_ context.Context, _ model.CheckResult) {
			started <- struct{}{}
			<-release
		},
	})
	batch := make([]model.CheckResult, 0, monitors)
	for i := 0; i < monitors; i++ {
		batch = append(batch, model.CheckResult{MonitorID: uuid.New(), StatusCode: 200})
	}

	done := make(chan struct{})
	go func() {
		w.dispatchOnResult(context.Background(), batch)
		close(done)
	}()

	allStarted := true
	for i := 0; i < monitors; i++ {
		select {
		case <-started:
		case <-time.After(time.Second):
			allStarted = false
		}
		if !allStarted {
			break
		}
	}
	close(release)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dispatch did not finish after releasing evaluations")
	}
	if !allStarted {
		t.Fatal("different monitors did not evaluate concurrently")
	}
}

func TestDispatchOnResultWaitsForAllEvaluations(t *testing.T) {
	gate := make(chan struct{})
	var completed sync.WaitGroup
	const monitors = 4
	completed.Add(monitors)
	w := NewWriter(nil, nil, Config{
		EvalConcurrency: monitors,
		OnResult: func(_ context.Context, _ model.CheckResult) {
			<-gate
			completed.Done()
		},
	})
	batch := make([]model.CheckResult, 0, monitors)
	for i := 0; i < monitors; i++ {
		batch = append(batch, model.CheckResult{MonitorID: uuid.New(), StatusCode: 200})
	}

	done := make(chan struct{})
	go func() {
		w.dispatchOnResult(context.Background(), batch)
		close(done)
	}()

	select {
	case <-done:
		t.Fatal("dispatch returned before evaluations finished")
	case <-time.After(50 * time.Millisecond):
	}
	close(gate)
	select {
	case <-done:
	case <-time.After(time.Second):
		t.Fatal("dispatch did not return after evaluations finished")
	}
	completed.Wait()
}

func TestPercentile95(t *testing.T) {
	if got := percentile95(nil); got != 0 {
		t.Fatalf("empty p95=%v want 0", got)
	}
	if got := percentile95([]int{42}); got != 42 {
		t.Fatalf("single p95=%v want 42", got)
	}
	values := make([]int, 100)
	for i := range values {
		values[i] = i + 1
	}
	if got := percentile95(values); got != 95 {
		t.Fatalf("p95(1..100)=%v want 95", got)
	}
	if got := percentile95([]int{10, 1, 5}); got != 10 {
		t.Fatalf("small p95=%v want 10", got)
	}
}

func TestEnqueueSyncAckWaitsUntilAllEvaluationsFinish(t *testing.T) {
	const batchSize = 4
	evalStarted := make(chan struct{}, batchSize)
	evalRelease := make(chan struct{})
	var evalCompleted atomic.Int32

	w := NewWriter(nil, nil, Config{
		BatchSize:       batchSize,
		FlushInterval:   50 * time.Millisecond,
		EvalConcurrency: batchSize,
		OnResult: func(_ context.Context, _ model.CheckResult) {
			evalStarted <- struct{}{}
			<-evalRelease
			evalCompleted.Add(1)
		},
	})
	w.persistFn = func(_ context.Context, _ []model.CheckResult) error {
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- w.Run(ctx)
	}()

	ackCh := make(chan error, batchSize)
	for i := 0; i < batchSize; i++ {
		r := model.CheckResult{MonitorID: uuid.New(), Region: "us-east", Ok: true, StatusCode: 200}
		go func(res model.CheckResult) {
			ackCh <- w.EnqueueSync(ctx, res)
		}(r)
	}

	for i := 0; i < batchSize; i++ {
		select {
		case <-evalStarted:
		case <-time.After(time.Second):
			cancel()
			t.Fatalf("only %d/%d evaluations started concurrently", i, batchSize)
		}
	}

	// No EnqueueSync caller may receive an ack while evaluations are still in flight.
	select {
	case err := <-ackCh:
		cancel()
		t.Fatalf("EnqueueSync returned early before evaluations finished: err=%v", err)
	case <-time.After(50 * time.Millisecond):
	}

	close(evalRelease)
	for i := 0; i < batchSize; i++ {
		select {
		case err := <-ackCh:
			if err != nil {
				cancel()
				t.Fatalf("EnqueueSync returned error: %v", err)
			}
		case <-time.After(time.Second):
			cancel()
			t.Fatalf("timed out waiting for EnqueueSync ack %d/%d", i+1, batchSize)
		}
	}
	if got := evalCompleted.Load(); got != batchSize {
		t.Fatalf("evalCompleted=%d want %d", got, batchSize)
	}

	cancel()
	select {
	case err := <-runDone:
		if err != nil {
			t.Fatalf("writer.Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("writer.Run did not exit cleanly")
	}
}

func TestUnnestParamEncoding(t *testing.T) {
	m := pgtype.NewMap()
	now := time.Now().UTC()
	cases := []struct {
		name string
		oid  uint32
		val  any
	}{
		{"uuid[]", pgtype.UUIDArrayOID, []uuid.UUID{uuid.New(), uuid.New()}},
		{"text[]", pgtype.TextArrayOID, []string{"us-east", "eu-west"}},
		{"bool[]", pgtype.BoolArrayOID, []bool{true, false}},
		{"int4[]", pgtype.Int4ArrayOID, []int32{200, 500}},
		{"float8[]", pgtype.Float8ArrayOID, []float64{12.5, 95.0}},
		{"timestamptz[]", pgtype.TimestamptzArrayOID, []time.Time{now, now.Add(-time.Hour)}},
		{"nullable timestamptz[]", pgtype.TimestamptzArrayOID, []pgtype.Timestamptz{{Time: now, Valid: true}, {Valid: false}}},
	}
	for _, tc := range cases {
		plan := m.PlanEncode(tc.oid, pgtype.BinaryFormatCode, tc.val)
		if plan == nil {
			t.Fatalf("pgx PlanEncode returned nil for %s (oid=%d, type=%T)", tc.name, tc.oid, tc.val)
		}
		buf, err := plan.Encode(tc.val, nil)
		if err != nil {
			t.Fatalf("pgx Encode failed for %s: %v", tc.name, err)
		}
		if len(buf) == 0 {
			t.Fatalf("pgx Encode returned empty buffer for %s", tc.name)
		}
	}
}

func TestUpdateSQLPreservesOrderBy(t *testing.T) {
	rsIdx := strings.Index(updateRegionStatesSQL, "ORDER BY u.monitor_id, u.region")
	rsConflict := strings.Index(updateRegionStatesSQL, "ON CONFLICT")
	if rsIdx < 0 || rsIdx > rsConflict {
		t.Fatalf("updateRegionStatesSQL must contain ORDER BY u.monitor_id, u.region before ON CONFLICT")
	}

	roIdx := strings.Index(updateRollupsSQL, "ORDER BY u.monitor_id, u.bucket")
	roConflict := strings.Index(updateRollupsSQL, "ON CONFLICT")
	if roIdx < 0 || roIdx > roConflict {
		t.Fatalf("updateRollupsSQL must contain ORDER BY u.monitor_id, u.bucket before ON CONFLICT")
	}
}

func TestEnqueueSyncWaitsForShutdownFlush(t *testing.T) {
	var flushed atomic.Int32
	w := NewWriter(nil, nil, Config{
		BatchSize:     10,
		FlushInterval: time.Hour,
	})
	w.persistFn = func(_ context.Context, batch []model.CheckResult) error {
		time.Sleep(40 * time.Millisecond)
		flushed.Add(int32(len(batch)))
		return nil
	}

	ctx, cancel := context.WithCancel(context.Background())
	runDone := make(chan error, 1)
	go func() {
		runDone <- w.Run(ctx)
	}()

	ackCh := make(chan error, 1)
	go func() {
		ackCh <- w.EnqueueSync(ctx, model.CheckResult{MonitorID: uuid.New(), Region: "us-east", Ok: true})
	}()

	// Give EnqueueSync time to place the item into w.in, then cancel ctx.
	time.Sleep(25 * time.Millisecond)
	cancel()

	select {
	case err := <-ackCh:
		if err != nil {
			t.Fatalf("expected nil ack after shutdown flush of accepted item, got %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("timed out waiting for EnqueueSync shutdown flush")
	}
	if got := flushed.Load(); got != 1 {
		t.Fatalf("flushed=%d want 1", got)
	}
	<-runDone

	if err := w.EnqueueSync(context.Background(), model.CheckResult{MonitorID: uuid.New()}); err != ErrStopped {
		t.Fatalf("expected ErrStopped after Run exit, got %v", err)
	}
}
