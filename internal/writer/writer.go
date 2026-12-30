// Package writer persists check results in high-throughput batches using
// PostgreSQL COPY, updates latest region state and hourly rollups, and invokes
// an optional post-persist hook (consensus, SSE broadcast).
package writer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"log/slog"
	"sort"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/telemetry"
)

// ErrStopped is returned by Enqueue after the writer's Run loop has exited.
var ErrStopped = errors.New("writer: stopped")

// Config tunes batching and the optional result hook.
type Config struct {
	BatchSize       int
	FlushInterval   time.Duration
	ChannelSize     int
	OnResult        func(ctx context.Context, r model.CheckResult)
	EvalConcurrency int
}

// Writer consumes CheckResults and flushes them to Postgres in batches.
type writerItem struct {
	result model.CheckResult
	done   chan error
}

type Writer struct {
	pool      *pgxpool.Pool
	queue     queue.Queue
	cfg       Config
	in        chan writerItem
	runDone   chan struct{}
	drainDone chan struct{}
	stopped   atomic.Bool
	Logger    *slog.Logger
	persistFn func(ctx context.Context, batch []model.CheckResult) error
}

const syncWaitOnCancel = 20 * time.Second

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
	if cfg.EvalConcurrency <= 0 {
		cfg.EvalConcurrency = 16
	}
	return &Writer{
		pool:      pool,
		queue:     q,
		cfg:       cfg,
		in:        make(chan writerItem, cfg.ChannelSize),
		runDone:   make(chan struct{}),
		drainDone: make(chan struct{}),
		Logger:    slog.Default(),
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
		// The item was already accepted into w.in; wait for Run to finish
		// draining/flushing it so queue consumers do not requeue a row that
		// is still persisted during shutdown.
		if w.drainDone == nil {
			return ctx.Err()
		}
		timer := time.NewTimer(syncWaitOnCancel)
		defer timer.Stop()
		select {
		case err := <-done:
			return err
		case <-w.drainDone:
			select {
			case err := <-done:
				return err
			default:
				return ctx.Err()
			}
		case <-timer.C:
			return ctx.Err()
		}
	case <-w.runDone:
		if w.drainDone == nil {
			select {
			case err := <-done:
				return err
			default:
				return ErrStopped
			}
		}
		select {
		case err := <-done:
			return err
		case <-w.drainDone:
			select {
			case err := <-done:
				return err
			default:
				return ErrStopped
			}
		}
	}
}

// Run consumes queue results (when a queue was supplied) and buffered results
// until ctx is canceled, then drains and flushes remaining buffered results.
func (w *Writer) Run(ctx context.Context) error {
	if w.pool == nil && w.persistFn == nil {
		return errors.New("writer: nil pool")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	if w.drainDone != nil {
		defer close(w.drainDone)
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
	if w.persistFn != nil {
		if err := w.persistFn(ctx, batch); err != nil {
			return err
		}
	} else {
		if err := w.copyCheckResults(ctx, batch); err != nil {
			return err
		}
		if err := w.updateRegionStates(ctx, batch); err != nil {
			return err
		}
		if err := w.updateRollups(ctx, batch); err != nil {
			return err
		}
	}
	telemetry.WriterBatchSize.Observe(float64(len(batch)))
	if w.cfg.OnResult != nil {
		w.dispatchOnResult(ctx, batch)
	}
	return nil
}

// dispatchOnResult evaluates OnResult per monitor. Results for one monitor run
// sequentially in arrival order, while different monitors run concurrently up
// to EvalConcurrency. It returns only after every result in the batch has been
// evaluated, so batch acknowledgement remains ack-after-consensus.
func (w *Writer) dispatchOnResult(ctx context.Context, batch []model.CheckResult) {
	type monitorGroup struct {
		results []model.CheckResult
	}
	groups := make([]*monitorGroup, 0, len(batch))
	byID := make(map[uuid.UUID]*monitorGroup, len(batch))
	for _, r := range batch {
		g, ok := byID[r.MonitorID]
		if !ok {
			g = &monitorGroup{}
			byID[r.MonitorID] = g
			groups = append(groups, g)
		}
		g.results = append(g.results, r)
	}
	runGroup := func(g *monitorGroup) {
		for _, r := range g.results {
			w.cfg.OnResult(ctx, r)
		}
	}
	limit := w.cfg.EvalConcurrency
	if limit <= 1 || len(groups) <= 1 {
		for _, g := range groups {
			runGroup(g)
		}
		return
	}
	if limit > len(groups) {
		limit = len(groups)
	}
	var next atomic.Int64
	var wg sync.WaitGroup
	wg.Add(limit)
	for i := 0; i < limit; i++ {
		go func() {
			defer wg.Done()
			for {
				idx := int(next.Add(1) - 1)
				if idx >= len(groups) {
					return
				}
				runGroup(groups[idx])
			}
		}()
	}
	wg.Wait()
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

const updateRegionStatesSQL = `
		INSERT INTO monitor_region_state (
			monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms,
			tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at
		)
		SELECT u.monitor_id, u.region, u.ok, u.status_code, u.latency_ms, u.dns_ms, u.tcp_ms,
		       u.tls_ms, u.ttfb_ms, u.transfer_ms, u.tls_expiry, u.error_message, u.checked_at
		FROM unnest(
			$1::uuid[], $2::text[], $3::boolean[], $4::int[], $5::int[], $6::int[],
			$7::int[], $8::int[], $9::int[], $10::int[], $11::timestamptz[], $12::text[], $13::timestamptz[]
		) AS u(
			monitor_id, region, ok, status_code, latency_ms, dns_ms, tcp_ms,
			tls_ms, ttfb_ms, transfer_ms, tls_expiry, error_message, checked_at
		)
		INNER JOIN monitors m ON m.id = u.monitor_id
		ORDER BY u.monitor_id, u.region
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
		WHERE EXCLUDED.checked_at >= monitor_region_state.checked_at`

const updateRollupsSQL = `
		INSERT INTO monitor_hourly_rollups (
			bucket, monitor_id, total_checks, ok_checks, avg_latency_ms,
			p95_latency_ms, min_latency_ms, max_latency_ms
		)
		SELECT u.bucket, u.monitor_id, u.total_checks, u.ok_checks, u.avg_latency_ms,
		       u.p95_latency_ms, u.min_latency_ms, u.max_latency_ms
		FROM unnest(
			$1::timestamptz[], $2::uuid[], $3::int[], $4::int[], $5::float8[],
			$6::float8[], $7::int[], $8::int[]
		) AS u(
			bucket, monitor_id, total_checks, ok_checks, avg_latency_ms,
			p95_latency_ms, min_latency_ms, max_latency_ms
		)
		ORDER BY u.monitor_id, u.bucket
		ON CONFLICT (monitor_id, bucket) DO UPDATE SET
			total_checks = monitor_hourly_rollups.total_checks + EXCLUDED.total_checks,
			ok_checks = monitor_hourly_rollups.ok_checks + EXCLUDED.ok_checks,
			avg_latency_ms = COALESCE(
				(
					monitor_hourly_rollups.avg_latency_ms * monitor_hourly_rollups.total_checks +
					EXCLUDED.avg_latency_ms * EXCLUDED.total_checks
				) / NULLIF(monitor_hourly_rollups.total_checks + EXCLUDED.total_checks, 0),
				0
			),
			p95_latency_ms = GREATEST(monitor_hourly_rollups.p95_latency_ms, EXCLUDED.p95_latency_ms),
			min_latency_ms = LEAST(monitor_hourly_rollups.min_latency_ms, EXCLUDED.min_latency_ms),
			max_latency_ms = GREATEST(monitor_hourly_rollups.max_latency_ms, EXCLUDED.max_latency_ms)`

type regionKey struct {
	monitorID uuid.UUID
	region    string
}

func (w *Writer) updateRegionStates(ctx context.Context, batch []model.CheckResult) error {
	if len(batch) == 0 {
		return nil
	}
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
		if cmp := bytes.Compare(keys[i].monitorID[:], keys[j].monitorID[:]); cmp != 0 {
			return cmp < 0
		}
		return keys[i].region < keys[j].region
	})

	n := len(keys)
	monitorIDs := make([]uuid.UUID, n)
	regions := make([]string, n)
	oks := make([]bool, n)
	statusCodes := make([]int32, n)
	latencies := make([]int32, n)
	dnsMs := make([]int32, n)
	tcpMs := make([]int32, n)
	tlsMs := make([]int32, n)
	ttfbMs := make([]int32, n)
	transferMs := make([]int32, n)
	tlsExpiries := make([]pgtype.Timestamptz, n)
	errorMessages := make([]string, n)
	checkedAts := make([]time.Time, n)
	now := time.Now().UTC()
	for i, key := range keys {
		r := latest[key]
		checkedAt := r.Time
		if checkedAt.IsZero() {
			checkedAt = now
		}
		monitorIDs[i] = r.MonitorID
		regions[i] = key.region
		oks[i] = r.Ok
		statusCodes[i] = int32(r.StatusCode)
		latencies[i] = int32(r.LatencyMs)
		dnsMs[i] = int32(r.DNSMs)
		tcpMs[i] = int32(r.TCPMs)
		tlsMs[i] = int32(r.TLSMs)
		ttfbMs[i] = int32(r.TTFBMs)
		transferMs[i] = int32(r.TransferMs)
		if r.TLSExpiry != nil {
			tlsExpiries[i] = pgtype.Timestamptz{Time: *r.TLSExpiry, Valid: true}
		}
		errorMessages[i] = r.ErrorMessage
		checkedAts[i] = checkedAt
	}
	_, err := w.pool.Exec(ctx, updateRegionStatesSQL,
		monitorIDs, regions, oks, statusCodes, latencies, dnsMs, tcpMs,
		tlsMs, ttfbMs, transferMs, tlsExpiries, errorMessages, checkedAts)
	if err != nil {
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
	if len(batch) == 0 {
		return nil
	}
	aggs := make(map[rollupKey]*rollupAgg, len(batch))
	now := time.Now().UTC()
	for _, r := range batch {
		tm := r.Time
		if tm.IsZero() {
			tm = now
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
		if cmp := bytes.Compare(keys[i].monitorID[:], keys[j].monitorID[:]); cmp != 0 {
			return cmp < 0
		}
		return keys[i].bucket.Before(keys[j].bucket)
	})

	n := len(keys)
	buckets := make([]time.Time, n)
	monitorIDs := make([]uuid.UUID, n)
	totals := make([]int32, n)
	oks := make([]int32, n)
	avgs := make([]float64, n)
	p95s := make([]float64, n)
	minLatencies := make([]int32, n)
	maxLatencies := make([]int32, n)
	for i, key := range keys {
		agg := aggs[key]
		buckets[i] = key.bucket
		monitorIDs[i] = key.monitorID
		totals[i] = int32(agg.total)
		oks[i] = int32(agg.ok)
		avgs[i] = float64(agg.sumLatency) / float64(agg.total)
		p95s[i] = percentile95(agg.latencies)
		minLatencies[i] = int32(agg.minLatency)
		maxLatencies[i] = int32(agg.maxLatency)
	}
	_, err := w.pool.Exec(ctx, updateRollupsSQL,
		buckets, monitorIDs, totals, oks, avgs, p95s, minLatencies, maxLatencies)
	if err != nil {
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
