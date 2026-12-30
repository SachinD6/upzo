package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"sync"
	"sync/atomic"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
)

const (
	pgMaxAttempts     = 5
	pgHandlerTimeout  = 2 * time.Minute
	pgStaleLockAfter  = 5 * time.Minute
	pgDefaultBatch    = 32
	pgResultBatch     = 1000
	pgDefaultPoll     = 500 * time.Millisecond
	pgReclaimInterval = 30 * time.Second
)

// PostgresQueue implements Queue on top of the task_queue table. It is the
// zero-dependency "lite" transport using FOR UPDATE SKIP LOCKED for work
// claiming, exponential retry backoff and stale lock reclamation.
type PostgresQueue struct {
	pool         *pgxpool.Pool
	workerID     string
	pollInterval time.Duration
	batchSize    int

	lastReclaim atomic.Int64 // UnixNano of last stale-lock reclaim across subscribers
	closeOnce   sync.Once
	closed      chan struct{}
}

// NewPostgresQueue creates a Postgres-backed queue. pollInterval defaults to
// 500ms when non-positive.
func NewPostgresQueue(pool *pgxpool.Pool, workerID string, pollInterval time.Duration) *PostgresQueue {
	if pollInterval <= 0 {
		pollInterval = pgDefaultPoll
	}
	if workerID == "" {
		workerID = "upzo-worker"
	}
	return &PostgresQueue{
		pool:         pool,
		workerID:     workerID,
		pollInterval: pollInterval,
		batchSize:    pgDefaultBatch,
		closed:       make(chan struct{}),
	}
}

func (q *PostgresQueue) Name() string { return "postgres" }

func (q *PostgresQueue) Close() error {
	q.closeOnce.Do(func() { close(q.closed) })
	return nil
}

func (q *PostgresQueue) enqueue(ctx context.Context, topic string, payload any) error {
	if q.pool == nil {
		return fmt.Errorf("postgres queue: nil pool")
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s payload: %w", topic, err)
	}
	_, err = q.pool.Exec(ctx, `INSERT INTO task_queue (topic, payload) VALUES ($1, $2)`, topic, raw)
	if err != nil {
		return fmt.Errorf("enqueue %s: %w", topic, err)
	}
	return nil
}

func (q *PostgresQueue) PublishTask(ctx context.Context, task model.CheckTask) error {
	return q.enqueue(ctx, TaskTopic(task.Region), task)
}

func (q *PostgresQueue) PublishResult(ctx context.Context, result model.CheckResult) error {
	return q.enqueue(ctx, TopicCheckResults, result)
}

func (q *PostgresQueue) PublishAlert(ctx context.Context, alert model.AlertEvent) error {
	return q.enqueue(ctx, TopicAlertEvents, alert)
}

func (q *PostgresQueue) SubscribeTasks(ctx context.Context, region string, handler func(context.Context, model.CheckTask) error) error {
	return q.subscribeTask(ctx, TaskTopic(region), handler)
}

func (q *PostgresQueue) SubscribeResults(ctx context.Context, handler func(context.Context, model.CheckResult) error) error {
	return q.subscribeRaw(ctx, TopicCheckResults, func(c context.Context, raw []byte) error {
		var r model.CheckResult
		if err := json.Unmarshal(raw, &r); err != nil {
			return fmt.Errorf("decode check result: %w", err)
		}
		return handler(c, r)
	})
}

func (q *PostgresQueue) SubscribeAlerts(ctx context.Context, handler func(context.Context, model.AlertEvent) error) error {
	return q.subscribeRaw(ctx, TopicAlertEvents, func(c context.Context, raw []byte) error {
		var ev model.AlertEvent
		if err := json.Unmarshal(raw, &ev); err != nil {
			return fmt.Errorf("decode alert event: %w", err)
		}
		return handler(c, ev)
	})
}

func (q *PostgresQueue) subscribeTask(ctx context.Context, topic string, handler func(context.Context, model.CheckTask) error) error {
	return q.subscribeRaw(ctx, topic, func(c context.Context, raw []byte) error {
		var task model.CheckTask
		if err := json.Unmarshal(raw, &task); err != nil {
			return fmt.Errorf("decode check task: %w", err)
		}
		return handler(c, task)
	})
}

type pgRow struct {
	id       int64
	payload  []byte
	attempts int
}

func (q *PostgresQueue) subscribeRaw(ctx context.Context, topic string, handler func(context.Context, []byte) error) error {
	if q.pool == nil {
		return fmt.Errorf("postgres queue: nil pool")
	}
	if handler == nil {
		return fmt.Errorf("postgres queue: nil handler")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	ticker := time.NewTicker(q.pollInterval)
	defer ticker.Stop()

	for {
		if q.isClosed() || ctx.Err() != nil {
			return nil
		}
		q.maybeReclaimStale(ctx)
		limit := q.batchSize
		if topic == TopicCheckResults && limit < pgResultBatch {
			limit = pgResultBatch
		}
		claimed, err := q.pollOnce(ctx, topic, limit, handler)
		if err != nil {
			if ctx.Err() != nil {
				return nil
			}
			slog.Warn("postgres queue poll failed", "topic", topic, "err", err)
		} else if claimed >= limit {
			// The batch was full; keep draining the backlog without waiting.
			continue
		}
		select {
		case <-ctx.Done():
			return nil
		case <-q.closed:
			return nil
		case <-ticker.C:
		}
	}
}

func (q *PostgresQueue) maybeReclaimStale(ctx context.Context) {
	now := time.Now().UnixNano()
	prev := q.lastReclaim.Load()
	if prev != 0 && time.Duration(now-prev) < pgReclaimInterval {
		return
	}
	if !q.lastReclaim.CompareAndSwap(prev, now) {
		return
	}
	q.reclaimStale(ctx)
}

func (q *PostgresQueue) isClosed() bool {
	select {
	case <-q.closed:
		return true
	default:
		return false
	}
}

func (q *PostgresQueue) shouldReleaseOnError(ctx context.Context) bool {
	return (ctx != nil && ctx.Err() != nil) || q.isClosed()
}

func newClaimToken(workerID string) string {
	return workerID + ":" + uuid.NewString()
}

func (q *PostgresQueue) reclaimStale(ctx context.Context) {
	_, err := q.pool.Exec(ctx, `
		UPDATE task_queue
		SET locked_by = NULL, locked_at = NULL
		WHERE locked_by IS NOT NULL AND locked_at < now() - make_interval(secs => $1::float8)`,
		pgStaleLockAfter.Seconds())
	if err != nil && ctx.Err() == nil {
		slog.Warn("postgres queue stale lock reclaim failed", "err", err)
	}
}

func (q *PostgresQueue) pollOnce(ctx context.Context, topic string, limit int, handler func(context.Context, []byte) error) (int, error) {
	claimID := newClaimToken(q.workerID)
	rows, err := q.pool.Query(ctx, `
		WITH claimed AS (
			SELECT id
			FROM task_queue
			WHERE topic = $1 AND locked_by IS NULL AND available_at <= now()
			ORDER BY available_at ASC, id ASC
			LIMIT $2
			FOR UPDATE SKIP LOCKED
		)
		UPDATE task_queue q
		SET locked_by = $3, locked_at = now(), attempts = q.attempts + 1
		FROM claimed
		WHERE q.id = claimed.id
		RETURNING q.id, q.payload, q.attempts`, topic, limit, claimID)
	if err != nil {
		return 0, err
	}
	batch, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (pgRow, error) {
		var r pgRow
		err := row.Scan(&r.id, &r.payload, &r.attempts)
		return r, err
	})
	if err != nil {
		return 0, err
	}
	if len(batch) == 0 {
		return 0, nil
	}

	var (
		wg         sync.WaitGroup
		mu         sync.Mutex
		deleteIDs  []int64
		releaseIDs []int64
		retries    []pgRow
	)
	for _, row := range batch {
		wg.Add(1)
		go func(r pgRow) {
			defer wg.Done()
			hctx, cancel := context.WithTimeout(ctx, pgHandlerTimeout)
			defer cancel()
			herr := handler(hctx, r.payload)
			if herr == nil {
				mu.Lock()
				deleteIDs = append(deleteIDs, r.id)
				mu.Unlock()
				return
			}
			// Treat any handler error during shutdown (including writer.ErrStopped)
			// as a clean release so we neither burn attempts nor drop messages.
			if q.shouldReleaseOnError(ctx) {
				mu.Lock()
				releaseIDs = append(releaseIDs, r.id)
				mu.Unlock()
				return
			}
			if r.attempts >= pgMaxAttempts {
				slog.Error("postgres queue dropping message after max attempts", "topic", topic, "id", r.id, "attempts", r.attempts, "err", herr)
				mu.Lock()
				deleteIDs = append(deleteIDs, r.id)
				mu.Unlock()
				return
			}
			mu.Lock()
			retries = append(retries, r)
			mu.Unlock()
		}(row)
	}
	wg.Wait()

	cleanupCtx, cancel := context.WithTimeout(context.WithoutCancel(ctx), 5*time.Second)
	defer cancel()
	if len(deleteIDs) > 0 {
		if _, err := q.pool.Exec(cleanupCtx,
			`DELETE FROM task_queue WHERE id = ANY($1::bigint[]) AND locked_by = $2`,
			deleteIDs, claimID); err != nil && ctx.Err() == nil {
			slog.Warn("postgres queue batch delete failed", "topic", topic, "count", len(deleteIDs), "err", err)
		}
	}
	if len(releaseIDs) > 0 {
		if _, err := q.pool.Exec(cleanupCtx,
			`UPDATE task_queue SET locked_by = NULL, locked_at = NULL, attempts = GREATEST(attempts - 1, 0) WHERE id = ANY($1::bigint[]) AND locked_by = $2`,
			releaseIDs, claimID); err != nil {
			slog.Warn("postgres queue batch release failed", "topic", topic, "count", len(releaseIDs), "err", err)
		}
	}
	if len(retries) > 0 {
		ids := make([]int64, len(retries))
		backoffs := make([]float64, len(retries))
		for i, row := range retries {
			backoff := time.Second << min(row.attempts, 8)
			if backoff > 5*time.Minute {
				backoff = 5 * time.Minute
			}
			ids[i] = row.id
			backoffs[i] = backoff.Seconds()
		}
		if _, err := q.pool.Exec(cleanupCtx, `
			UPDATE task_queue q
			SET locked_by = NULL, locked_at = NULL,
			    available_at = now() + make_interval(secs => r.secs)
			FROM unnest($1::bigint[], $2::float8[]) AS r(id, secs)
			WHERE q.id = r.id AND q.locked_by = $3`,
			ids, backoffs, claimID); err != nil && ctx.Err() == nil {
			slog.Warn("postgres queue batch requeue failed", "topic", topic, "count", len(retries), "err", err)
		}
	}
	return len(batch), nil
}
