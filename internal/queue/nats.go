package queue

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/nats-io/nats.go/jetstream"

	"github.com/SachinD6/upzo/internal/model"
)

const (
	natsStreamName       = "UPZO"
	natsFetchBatch       = 64
	natsResultFetchBatch = 1000
	natsMaxAckPending    = 4096
	natsHandlerTimeout   = 2 * time.Minute
	natsAckWait          = 5 * time.Minute
)

// NATSQueue implements Queue on top of NATS JetStream with durable pull
// consumers, manual acks and bounded redelivery.
type NATSQueue struct {
	nc         *nats.Conn
	js         jetstream.JetStream
	queueGroup string

	closeOnce sync.Once
	closed    chan struct{}
}

// NewNATSQueue connects to NATS, ensures the UPZO stream exists and returns a
// JetStream-backed queue. queueGroup scopes durable consumers across replicas.
func NewNATSQueue(url, queueGroup string) (*NATSQueue, error) {
	if strings.TrimSpace(url) == "" {
		return nil, fmt.Errorf("nats queue: empty url")
	}
	if queueGroup == "" {
		queueGroup = "upzo"
	}
	nc, err := nats.Connect(url,
		nats.Name("upzo-"+queueGroup),
		nats.MaxReconnects(-1),
		nats.ReconnectWait(2*time.Second),
	)
	if err != nil {
		return nil, fmt.Errorf("nats connect: %w", err)
	}
	js, err := jetstream.New(nc)
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("nats jetstream: %w", err)
	}

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	_, err = js.CreateOrUpdateStream(ctx, jetstream.StreamConfig{
		Name:     natsStreamName,
		Subjects: []string{"upzo.tasks.>", TopicCheckResults, TopicAlertEvents},
		MaxAge:   24 * time.Hour,
	})
	if err != nil {
		nc.Close()
		return nil, fmt.Errorf("ensure stream %s: %w", natsStreamName, err)
	}

	return &NATSQueue{
		nc:         nc,
		js:         js,
		queueGroup: sanitizeNATSName(queueGroup),
		closed:     make(chan struct{}),
	}, nil
}

func (q *NATSQueue) Name() string { return "nats" }

// Close drains subscriptions and closes the underlying connection.
func (q *NATSQueue) Close() error {
	var err error
	q.closeOnce.Do(func() {
		close(q.closed)
		err = q.nc.Drain()
		if err != nil {
			q.nc.Close()
			return
		}
		q.nc.Close()
	})
	return err
}

func (q *NATSQueue) isClosed() bool {
	select {
	case <-q.closed:
		return true
	default:
		return false
	}
}

func (q *NATSQueue) publish(ctx context.Context, subject string, payload any) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if q.isClosed() {
		return ErrClosed
	}
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("marshal %s: %w", subject, err)
	}
	if _, err := q.js.Publish(ctx, subject, raw); err != nil {
		return fmt.Errorf("nats publish %s: %w", subject, err)
	}
	return nil
}

func (q *NATSQueue) PublishTask(ctx context.Context, task model.CheckTask) error {
	return q.publish(ctx, TaskTopic(task.Region), task)
}

func (q *NATSQueue) PublishResult(ctx context.Context, result model.CheckResult) error {
	return q.publish(ctx, TopicCheckResults, result)
}

func (q *NATSQueue) PublishAlert(ctx context.Context, alert model.AlertEvent) error {
	return q.publish(ctx, TopicAlertEvents, alert)
}

func (q *NATSQueue) SubscribeTasks(ctx context.Context, region string, handler func(context.Context, model.CheckTask) error) error {
	region = regionOrDefault(region)
	return q.subscribeRaw(ctx, TaskTopic(region), "tasks_"+region, func(c context.Context, raw []byte) error {
		var task model.CheckTask
		if err := json.Unmarshal(raw, &task); err != nil {
			return fmt.Errorf("decode check task: %w", err)
		}
		return handler(c, task)
	})
}

func (q *NATSQueue) SubscribeResults(ctx context.Context, handler func(context.Context, model.CheckResult) error) error {
	return q.subscribeRaw(ctx, TopicCheckResults, "results", func(c context.Context, raw []byte) error {
		var result model.CheckResult
		if err := json.Unmarshal(raw, &result); err != nil {
			return fmt.Errorf("decode check result: %w", err)
		}
		return handler(c, result)
	})
}

func (q *NATSQueue) SubscribeAlerts(ctx context.Context, handler func(context.Context, model.AlertEvent) error) error {
	return q.subscribeRaw(ctx, TopicAlertEvents, "alerts", func(c context.Context, raw []byte) error {
		var alert model.AlertEvent
		if err := json.Unmarshal(raw, &alert); err != nil {
			return fmt.Errorf("decode alert event: %w", err)
		}
		return handler(c, alert)
	})
}

func regionOrDefault(region string) string {
	if region == "" {
		return "default"
	}
	return region
}

func (q *NATSQueue) subscribeRaw(ctx context.Context, subject, suffix string, handler func(context.Context, []byte) error) error {
	if ctx == nil {
		ctx = context.Background()
	}
	if handler == nil {
		return fmt.Errorf("nats queue: nil handler")
	}
	durable := sanitizeNATSName("upzo_" + suffix + "_" + q.queueGroup)
	cfg := jetstream.ConsumerConfig{
		Durable:       durable,
		FilterSubject: subject,
		AckPolicy:     jetstream.AckExplicitPolicy,
		AckWait:       natsAckWait,
		MaxDeliver:    5,
		MaxAckPending: natsMaxAckPending,
		DeliverPolicy: jetstream.DeliverAllPolicy,
	}
	cons, err := q.js.CreateOrUpdateConsumer(ctx, natsStreamName, cfg)
	if err != nil {
		return fmt.Errorf("nats consumer %s: %w", durable, err)
	}

	for {
		if q.isClosed() {
			return nil
		}
		select {
		case <-ctx.Done():
			return nil
		case <-q.closed:
			return nil
		default:
		}

		fetchCount := natsFetchBatch
		if subject == TopicCheckResults {
			fetchCount = natsResultFetchBatch
		}
		batch, err := cons.Fetch(fetchCount, jetstream.FetchMaxWait(500*time.Millisecond))
		if err != nil {
			if ctx.Err() != nil || q.isClosed() {
				return nil
			}
			slog.Warn("nats fetch failed", "subject", subject, "err", err)
			sleepCtx(ctx, q.closed, 500*time.Millisecond)
			continue
		}

		var wg sync.WaitGroup
		for msg := range batch.Messages() {
			wg.Add(1)
			go func(m jetstream.Msg) {
				defer wg.Done()
				hctx, cancel := context.WithTimeout(ctx, natsHandlerTimeout)
				defer cancel()
				if herr := handler(hctx, m.Data()); herr != nil {
					if ctx.Err() != nil || q.isClosed() {
						_ = m.Nak()
						return
					}
					slog.Warn("nats handler failed", "subject", m.Subject(), "err", herr)
					_ = m.NakWithDelay(time.Second)
					return
				}
				if aerr := m.Ack(); aerr != nil {
					slog.Warn("nats ack failed", "subject", m.Subject(), "err", aerr)
				}
			}(msg)
		}
		wg.Wait()
		if berr := batch.Error(); berr != nil && ctx.Err() == nil && !q.isClosed() {
			slog.Warn("nats batch error", "subject", subject, "err", berr)
			sleepCtx(ctx, q.closed, 250*time.Millisecond)
		}
	}
}

func sleepCtx(ctx context.Context, closed <-chan struct{}, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-closed:
	case <-t.C:
	}
}

func sanitizeNATSName(s string) string {
	var b strings.Builder
	for _, r := range s {
		switch {
		case r >= 'a' && r <= 'z', r >= 'A' && r <= 'Z', r >= '0' && r <= '9', r == '_', r == '-':
			b.WriteRune(r)
		default:
			b.WriteByte('_')
		}
	}
	out := b.String()
	if out == "" {
		return "upzo_" + strconv.Itoa(int(time.Now().UnixNano()%1e6))
	}
	return out
}
