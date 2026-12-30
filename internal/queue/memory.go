package queue

import (
	"context"
	"errors"
	"log/slog"
	"sync"

	"github.com/SachinD6/upzo/internal/model"
)

// ErrClosed is returned when publishing to or subscribing on a closed queue.
var ErrClosed = errors.New("queue: closed")

// MemoryQueue is an in-process, goroutine-safe Queue implementation. It is
// used by tests, single-node lite mode and ultra-fast benchmarks.
type MemoryQueue struct {
	mu         sync.Mutex
	closed     bool
	bufferSize int
	tasks      map[string]*memBus[model.CheckTask]
	results    *memBus[model.CheckResult]
	alerts     *memBus[model.AlertEvent]
}

// NewMemoryQueue creates a MemoryQueue. bufferSize bounds per-subscriber and
// backlog buffering (minimum 1).
func NewMemoryQueue(bufferSize int) *MemoryQueue {
	if bufferSize < 1 {
		bufferSize = 1
	}
	return &MemoryQueue{
		bufferSize: bufferSize,
		tasks:      make(map[string]*memBus[model.CheckTask]),
		results:    newMemBus[model.CheckResult](bufferSize),
		alerts:     newMemBus[model.AlertEvent](bufferSize),
	}
}

func (q *MemoryQueue) Name() string { return "memory" }

func (q *MemoryQueue) taskBus(region string) (*memBus[model.CheckTask], bool) {
	q.mu.Lock()
	defer q.mu.Unlock()
	if q.closed {
		return nil, false
	}
	topic := TaskTopic(region)
	bus, ok := q.tasks[topic]
	if !ok {
		bus = newMemBus[model.CheckTask](q.bufferSize)
		q.tasks[topic] = bus
	}
	return bus, true
}

// PublishTask routes a task to its region topic.
func (q *MemoryQueue) PublishTask(ctx context.Context, task model.CheckTask) error {
	bus, ok := q.taskBus(task.Region)
	if !ok {
		return ErrClosed
	}
	return bus.publish(ctx, task)
}

// SubscribeTasks consumes tasks for a region until ctx is canceled or the
// queue is closed.
func (q *MemoryQueue) SubscribeTasks(ctx context.Context, region string, handler func(context.Context, model.CheckTask) error) error {
	bus, ok := q.taskBus(region)
	if !ok {
		return ErrClosed
	}
	return bus.subscribe(ctx, handler)
}

func (q *MemoryQueue) PublishResult(ctx context.Context, result model.CheckResult) error {
	q.mu.Lock()
	closed := q.closed
	q.mu.Unlock()
	if closed {
		return ErrClosed
	}
	return q.results.publish(ctx, result)
}

func (q *MemoryQueue) SubscribeResults(ctx context.Context, handler func(context.Context, model.CheckResult) error) error {
	q.mu.Lock()
	closed := q.closed
	q.mu.Unlock()
	if closed {
		return ErrClosed
	}
	return q.results.subscribe(ctx, handler)
}

func (q *MemoryQueue) PublishAlert(ctx context.Context, alert model.AlertEvent) error {
	q.mu.Lock()
	closed := q.closed
	q.mu.Unlock()
	if closed {
		return ErrClosed
	}
	return q.alerts.publish(ctx, alert)
}

func (q *MemoryQueue) SubscribeAlerts(ctx context.Context, handler func(context.Context, model.AlertEvent) error) error {
	q.mu.Lock()
	closed := q.closed
	q.mu.Unlock()
	if closed {
		return ErrClosed
	}
	return q.alerts.subscribe(ctx, handler)
}

// Close shuts down all subscriptions and rejects further publishes. It is
// safe to call multiple times.
func (q *MemoryQueue) Close() error {
	q.mu.Lock()
	if q.closed {
		q.mu.Unlock()
		return nil
	}
	q.closed = true
	buses := make([]*memBus[model.CheckTask], 0, len(q.tasks))
	for _, b := range q.tasks {
		buses = append(buses, b)
	}
	q.mu.Unlock()
	for _, b := range buses {
		b.close()
	}
	q.results.close()
	q.alerts.close()
	return nil
}

// MemQueueDepth reports the approximate backlog + queued count for a topic.
// It is intentionally best-effort and used only for metrics/tests.
func (q *MemoryQueue) MemQueueDepth(topic string) int {
	q.mu.Lock()
	defer q.mu.Unlock()
	if topic == TopicCheckResults {
		return q.results.depth()
	}
	if topic == TopicAlertEvents {
		return q.alerts.depth()
	}
	if b, ok := q.tasks[topic]; ok {
		return b.depth()
	}
	return 0
}

// memBus is a typed fan-out bus with an optional backlog when no subscriber
// is attached yet.
type memBus[T any] struct {
	mu       sync.Mutex
	capacity int
	subs     map[*memSub[T]]struct{}
	backlog  []T
	closed   bool
	done     chan struct{}
}

type memSub[T any] struct {
	ch   chan T
	done chan struct{}
}

func newMemBus[T any](capacity int) *memBus[T] {
	if capacity < 1 {
		capacity = 1
	}
	return &memBus[T]{
		capacity: capacity,
		subs:     make(map[*memSub[T]]struct{}),
		done:     make(chan struct{}),
	}
}

func (b *memBus[T]) publish(ctx context.Context, msg T) error {
	if ctx == nil {
		ctx = context.Background()
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return ErrClosed
	}
	if len(b.subs) == 0 {
		if len(b.backlog) >= b.capacity {
			copy(b.backlog, b.backlog[1:])
			b.backlog[len(b.backlog)-1] = msg
		} else {
			b.backlog = append(b.backlog, msg)
		}
		b.mu.Unlock()
		return nil
	}
	if len(b.subs) == 1 {
		var single *memSub[T]
		for s := range b.subs {
			single = s
		}
		b.mu.Unlock()
		select {
		case single.ch <- msg:
		case <-single.done:
		case <-b.done:
			return ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		}
		return nil
	}
	subs := make([]*memSub[T], 0, len(b.subs))
	for s := range b.subs {
		subs = append(subs, s)
	}
	b.mu.Unlock()

	for _, s := range subs {
		select {
		case s.ch <- msg:
		case <-s.done:
		case <-b.done:
			return ErrClosed
		case <-ctx.Done():
			return ctx.Err()
		}
	}
	return nil
}

func (b *memBus[T]) subscribe(ctx context.Context, handler func(context.Context, T) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if handler == nil {
		return errors.New("queue: nil handler")
	}
	sub := &memSub[T]{
		ch:   make(chan T, b.capacity),
		done: make(chan struct{}),
	}
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return ErrClosed
	}
	b.subs[sub] = struct{}{}
	backlog := b.backlog
	b.backlog = nil
	b.mu.Unlock()

	for _, msg := range backlog {
		select {
		case sub.ch <- msg:
		case <-sub.done:
		case <-b.done:
		case <-ctx.Done():
		}
	}

	handlerCtx, cancel := context.WithCancel(ctx)
	var wg sync.WaitGroup
	defer func() {
		b.mu.Lock()
		delete(b.subs, sub)
		b.mu.Unlock()
		close(sub.done)
		cancel()
		wg.Wait()
	}()

	for {
		select {
		case <-ctx.Done():
			return nil
		case <-b.done:
			return nil
		case msg := <-sub.ch:
			wg.Add(1)
			go func(m T) {
				defer wg.Done()
				if err := handler(handlerCtx, m); err != nil {
					slog.Debug("memory queue handler returned error", "err", err)
				}
			}(msg)
		}
	}
}

func (b *memBus[T]) close() {
	b.mu.Lock()
	if b.closed {
		b.mu.Unlock()
		return
	}
	b.closed = true
	close(b.done)
	b.mu.Unlock()
}

func (b *memBus[T]) depth() int {
	b.mu.Lock()
	defer b.mu.Unlock()
	d := len(b.backlog)
	for s := range b.subs {
		d += len(s.ch)
	}
	return d
}
