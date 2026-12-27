// Package writer persists check results in high-throughput batches using
// PostgreSQL COPY, updates latest region state and hourly rollups, and invokes
// an optional post-persist hook (consensus, SSE broadcast).
package writer

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/telemetry"
)

// ErrStopped is returned by Enqueue after the writer's Run loop has exited.
var ErrStopped = errors.New("writer: stopped")

// Config tunes batching and the optional result hook.
type Config struct {
	BatchSize     int
	FlushInterval time.Duration
	ChannelSize   int
	OnResult      func(ctx context.Context, r model.CheckResult)
}

// Writer consumes CheckResults and flushes them to Postgres in batches.
type writerItem struct {
	result model.CheckResult
	done   chan error
}

type Writer struct {
	pool    *pgxpool.Pool
	queue   queue.Queue
	cfg     Config
	in      chan writerItem
	runDone chan struct{}
	stopped atomic.Bool
	Logger  *slog.Logger
}

// NewWriter creates a writer with sane defaults (BatchSize 500, FlushInterval 1s).
func NewWriter(pool *pgxpool.Pool, q queue.Queue, cfg Config) *Writer {
	if cfg.BatchSize <= 0 {
		cfg.BatchSize = 500
	}
	if cfg.FlushInterval <= 0 {
		cfg.FlushInterval = time.Second
	}
	if cfg.ChannelSize <= 0 {
		cfg.ChannelSize = cfg.BatchSize * 4
	}
	if cfg.ChannelSize < 16 {
		cfg.ChannelSize = 16
	}
	return &Writer{
		pool:    pool,
		queue:   q,
		cfg:     cfg,
		in:      make(chan writerItem, cfg.ChannelSize),
		runDone: make(chan struct{}),
		Logger:  slog.Default(),
	}
}

// Enqueue adds a result to the writer buffer, blocking with backpressure until
// there is room, ctx is canceled or the writer stops.
func (w *Writer) Enqueue(ctx context.Context, r model.CheckResult) error {
	if w.stopped.Load() {
		return ErrStopped
	}
	if ctx == nil {
		ctx = context.Background()
	}
	item := writerItem{result: r}
	select {
	case w.in <- item:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	case <-w.runDone:
		return ErrStopped
	}
}

// EnqueueSync buffers a result and waits until the batch containing it has
// been persisted and processed. Queue consumers use this so a message is only
// acknowledged after the writer has durably flushed it.
func (w *Writer) EnqueueSync(ctx context.Context, r model.CheckResult) error {
	if w.stopped.Load() {
		return ErrStopped
	}
	if ctx == nil {
		ctx = context.Background()
	}
	done := make(chan error, 1)
	item := writerItem{result: r, done: done}
	select {
	case w.in <- item:
	case <-ctx.Done():
		return ctx.Err()
	case <-w.runDone:
		return ErrStopped
	}
	select {
	case err := <-done:
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-w.runDone:
		select {
		case err := <-done:
			return err
		default:
			return ErrStopped
		}
	}
}

// Run consumes queue results (when a queue was supplied) and buffered results
// until ctx is canceled, then drains and flushes remaining buffered results.
func (w *Writer) Run(ctx context.Context) error {
	if w.pool == nil {
		return errors.New("writer: nil pool")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	log := w.Logger
	if log == nil {
		log = slog.Default()
	}

	subCtx, cancelSub := context.WithCancel(ctx)
	var subDone chan struct{}
	if w.queue != nil {
		subDone = make(chan struct{})
		go func() {
			defer close(subDone)
			err := w.queue.SubscribeResults(subCtx, func(hctx context.Context, r model.CheckResult) error {
				return w.EnqueueSync(hctx, r)
			})
			if err != nil && subCtx.Err() == nil {
				log.Warn("writer result subscription ended", "err", err)
			}
		}()
	}

	ticker := time.NewTicker(w.cfg.FlushInterval)
	defer ticker.Stop()
	batch := make([]writerItem, 0, w.cfg.BatchSize)

	flushBatch := func(fctx context.Context) error {
		if len(batch) == 0 {
			return nil
		}
		results := make([]model.CheckResult, len(batch))
		for i := range batch {
			results[i] = batch[i].result
		}
		if err := w.flush(fctx, results); err != nil {
			telemetry.WriterFlushErrorsTotal.Inc()
			log.Warn("writer flush failed", "batch_size", len(batch), "err", err)
			return err
		}
		for _, item := range batch {
			if item.done != nil {
				item.done <- nil
			}
		}
		batch = batch[:0]
		return nil
	}
	// retryFlush blocks reads while retrying a failed flush, applying natural
	// backpressure to producers instead of growing the in-memory batch.
	retryFlush := func(fctx context.Context) bool {
		for {
			if err := flushBatch(fctx); err == nil {
				return true
			}
			waitBackoff(ctx, 500*time.Millisecond)
			if ctx.Err() != nil {
				return false
			}
		}
	}

loop:
	for {
		select {
		case item := <-w.in:
			batch = append(batch, item)
			if len(batch) >= w.cfg.BatchSize {
				if !retryFlush(ctx) {
					break loop
				}
			}
		case <-ticker.C:
			if len(batch) > 0 {
				if !retryFlush(ctx) {
					break loop
				}
			}
		case <-ctx.Done():
			break loop
		}
	}

	cancelSub()
	if subDone != nil {
		select {
		case <-subDone:
		case <-time.After(2 * time.Second):
			log.Warn("writer timed out waiting for result subscription shutdown")
		}
	}

	w.stopped.Store(true)
	close(w.runDone)

	// Drain everything already buffered into the channel before exiting.
	for {
		select {
		case item := <-w.in:
			batch = append(batch, item)
		default:
			goto drained
		}
	}
drained:
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if len(batch) > 0 {
		if err := flushBatch(shutdownCtx); err != nil {
			log.Error("writer shutdown flush failed", "remaining", len(batch), "err", err)
			for _, item := range batch {
				if item.done != nil {
					item.done <- err
				}
			}
		}
	}
	log.Info("writer stopped")
	return nil
}

func waitBackoff(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (w *Writer) flush(ctx context.Context, batch []model.CheckResult) error {
	if len(batch) == 0 {
		return nil
	}
	if err := w.copyCheckResults(ctx, batch); err != nil {
		return err
	}
	if err := w.updateRegionStates(ctx, batch); err != nil {
		return err
	}
	if err := w.updateRollups(ctx, batch); err != nil {
		return err
	}
	telemetry.WriterBatchSize.Observe(float64(len(batch)))
	if w.cfg.OnResult != nil {
		for _, r := range batch {
			w.cfg.OnResult(ctx, r)
		}
	}
	return nil
}

func (w *Writer) copyCheckResults(ctx context.Context, batch []model.CheckResult) error {
	rows := make([][]any, len(batch))
	for i, r := range batch {
		tm := r.Time
		if tm.IsZero() {
			tm = time.Now().UTC()
		}
		var tlsExpiry any
		if r.TLSExpiry != nil {
			tlsExpiry = *r.TLSExpiry
		}
		var meta any
		if len(r.Meta) > 0 {
			meta = r.Meta
		}
		rows[i] = []any{
			tm, r.MonitorID, r.Region, r.Ok, r.StatusCode, r.LatencyMs,
			r.DNSMs, r.TCPMs, r.TLSMs, r.TTFBMs, r.TransferMs,
			tlsExpiry, r.ErrorMessage, meta,
		}
	}
	cols := []string{
		"time", "monitor_id", "region", "ok", "status_code", "latency_ms",
		"dns_ms", "tcp_ms", "tls_ms", "ttfb_ms", "transfer_ms",
		"tls_expiry", "error_message", "meta",
	}
	if _, err := w.pool.CopyFrom(ctx, pgx.Identifier{"check_results"}, cols, pgx.CopyFromRows(rows)); err != nil {
		return fmt.Errorf("copy check_results: %w", err)
	}
	return nil
}

type regionKey struct {
	monitorID uuid.UUID
	region    string
}

func (w *Writer) updateRegionStates(ctx context.Context, batch []model.CheckResult) error {
	latest := make(map[regionKey]model.CheckResult, len(batch))
	for _, r := range batch {
		key := regionKey{monitorID: r.MonitorID, region: r.Region}
		if prev, ok := latest[key]; !ok || !r.Time.Before(prev.Time) {
			latest[key] = r
		}
	}
	keys := make([]regionKey, 0, len(latest))
	for k := range latest {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].monitorID != keys[j].monitorID {
			return keys[i].monitorID.String() < keys[j].monitorID.String()
		}
		return keys[i].region < keys[j].region
	})

	batchPg := &pgx.Batch{}
	for _, key := range keys {
		r := latest[key]
		checkedAt := r.Time
		if checkedAt.IsZero() {
			checkedAt = time.Now().UTC()
		}
		var tlsExpiry any
		if r.TLSExpiry != nil {
			tlsExpiry = *r.TLSExpiry
		}
		batchPg.Queue(`
			INSERT INTO monitor_region_state (
				monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms,
				tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8,$9,$10,$11,$12,$13)
			ON CONFLICT (monitor_id, region) DO UPDATE SET
				ok = EXCLUDED.ok,
				status_code = EXCLUDED.status_code,
				latency_ms = EXCLUDED.latency_ms,
				dns_ms = EXCLUDED.dns_ms,
				tcp_ms = EXCLUDED.tcp_ms,
				tls_ms = EXCLUDED.tls_ms,
				ttfb_ms = EXCLUDED.ttfb_ms,
				transfer_ms = EXCLUDED.transfer_ms,
				tls_expiry = EXCLUDED.tls_expiry,
				error_message = EXCLUDED.error_message,
				checked_at = EXCLUDED.checked_at
			WHERE EXCLUDED.checked_at >= monitor_region_state.checked_at`,
			key.monitorID, key.region, r.Ok, r.StatusCode, r.LatencyMs, r.DNSMs,
			r.TCPMs, r.TLSMs, r.TTFBMs, r.TransferMs, tlsExpiry, r.ErrorMessage, checkedAt)
	}
	if err := w.pool.SendBatch(ctx, batchPg).Close(); err != nil {
		return fmt.Errorf("update monitor_region_state: %w", err)
	}
	return nil
}

type rollupKey struct {
	monitorID uuid.UUID
	bucket    time.Time
}

type rollupAgg struct {
	total      int
	ok         int
	sumLatency int64
	latencies  []int
	minLatency int
	maxLatency int
}

func (w *Writer) updateRollups(ctx context.Context, batch []model.CheckResult) error {
	aggs := make(map[rollupKey]*rollupAgg, len(batch))
	for _, r := range batch {
		tm := r.Time
		if tm.IsZero() {
			tm = time.Now().UTC()
		}
		key := rollupKey{monitorID: r.MonitorID, bucket: tm.UTC().Truncate(time.Hour)}
		agg, ok := aggs[key]
		if !ok {
			agg = &rollupAgg{minLatency: r.LatencyMs, maxLatency: r.LatencyMs}
			aggs[key] = agg
		}
		agg.total++
		if r.Ok {
			agg.ok++
		}
		agg.sumLatency += int64(r.LatencyMs)
		agg.latencies = append(agg.latencies, r.LatencyMs)
		if r.LatencyMs < agg.minLatency {
			agg.minLatency = r.LatencyMs
		}
		if r.LatencyMs > agg.maxLatency {
			agg.maxLatency = r.LatencyMs
		}
	}
	keys := make([]rollupKey, 0, len(aggs))
	for k := range aggs {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		if keys[i].monitorID != keys[j].monitorID {
			return keys[i].monitorID.String() < keys[j].monitorID.String()
		}
		return keys[i].bucket.Before(keys[j].bucket)
	})

	batchPg := &pgx.Batch{}
	for _, key := range keys {
		agg := aggs[key]
		avg := float64(agg.sumLatency) / float64(agg.total)
		p95 := percentile95(agg.latencies)
		batchPg.Queue(`
			INSERT INTO monitor_hourly_rollups (
				bucket, monitor_id, total_checks, ok_checks, avg_latency_ms,
				p95_latency_ms, min_latency_ms, max_latency_ms
			) VALUES ($1,$2,$3,$4,$5,$6,$7,$8)
			ON CONFLICT (monitor_id, bucket) DO UPDATE SET
				total_checks = monitor_hourly_rollups.total_checks + EXCLUDED.total_checks,
				ok_checks = monitor_hourly_rollups.ok_checks + EXCLUDED.ok_checks,
				avg_latency_ms = (
					monitor_hourly_rollups.avg_latency_ms * monitor_hourly_rollups.total_checks +
					EXCLUDED.avg_latency_ms * EXCLUDED.total_checks
				) / (monitor_hourly_rollups.total_checks + EXCLUDED.total_checks),
				p95_latency_ms = GREATEST(monitor_hourly_rollups.p95_latency_ms, EXCLUDED.p95_latency_ms),
				min_latency_ms = LEAST(monitor_hourly_rollups.min_latency_ms, EXCLUDED.min_latency_ms),
				max_latency_ms = GREATEST(monitor_hourly_rollups.max_latency_ms, EXCLUDED.max_latency_ms)`,
			key.bucket, key.monitorID, agg.total, agg.ok, avg, p95, agg.minLatency, agg.maxLatency)
	}
	if err := w.pool.SendBatch(ctx, batchPg).Close(); err != nil {
		return fmt.Errorf("update monitor_hourly_rollups: %w", err)
	}
	return nil
}

func percentile95(values []int) float64 {
	if len(values) == 0 {
		return 0
	}
	sorted := append([]int(nil), values...)
	sort.Ints(sorted)
	idx := (len(sorted)*95 + 99) / 100 // ceil(0.95*n) in 1-based indexing
	if idx < 1 {
		idx = 1
	}
	if idx > len(sorted) {
		idx = len(sorted)
	}
	return float64(sorted[idx-1])
}
