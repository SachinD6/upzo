package probe

import (
	"context"
	"fmt"
	"log/slog"
	"net"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/trace"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/telemetry"
)

const (
	defaultConcurrency     = 16
	defaultHostConcurrency = 8
)

// Worker consumes CheckTasks for a region, executes bounded concurrent probes
// and publishes CheckResults back to the queue.
type Worker struct {
	Queue           queue.Queue
	Runner          *Runner
	Region          string
	Concurrency     int
	HostConcurrency int
	Logger          *slog.Logger
}

// NewWorker creates a worker with sane concurrency defaults.
func NewWorker(q queue.Queue, region string) *Worker {
	if region == "" {
		region = "default"
	}
	return &Worker{
		Queue:           q,
		Runner:          NewRunner(),
		Region:          region,
		Concurrency:     defaultConcurrency,
		HostConcurrency: defaultHostConcurrency,
		Logger:          slog.Default(),
	}
}

// Run subscribes to the region's task topic and blocks until ctx is canceled
// or the queue closes.
func (w *Worker) Run(ctx context.Context) error {
	if w.Queue == nil {
		return fmt.Errorf("probe worker: nil queue")
	}
	if w.Region == "" {
		w.Region = "default"
	}
	if w.Runner == nil {
		w.Runner = NewRunner()
	}
	if w.Concurrency <= 0 {
		w.Concurrency = defaultConcurrency
	}
	if w.HostConcurrency <= 0 {
		w.HostConcurrency = defaultHostConcurrency
	}
	log := w.Logger
	if log == nil {
		log = slog.Default()
	}
	if ctx == nil {
		ctx = context.Background()
	}

	type hostGate struct {
		sem  chan struct{}
		refs int
	}

	global := make(chan struct{}, w.Concurrency)
	var hostMu sync.Mutex
	hosts := make(map[string]*hostGate)

	checkoutHostGate := func(host string) *hostGate {
		hostMu.Lock()
		defer hostMu.Unlock()
		g, ok := hosts[host]
		if !ok {
			g = &hostGate{sem: make(chan struct{}, w.HostConcurrency)}
			hosts[host] = g
		}
		g.refs++
		return g
	}

	releaseHostGate := func(host string, g *hostGate) {
		hostMu.Lock()
		g.refs--
		if g.refs <= 0 && hosts[host] == g {
			delete(hosts, host)
		}
		hostMu.Unlock()
	}

	handler := func(hctx context.Context, task model.CheckTask) error {
		if task.Region == "" {
			task.Region = w.Region
		}
		host := taskHost(task)
		gate := checkoutHostGate(host)
		defer releaseHostGate(host, gate)

		if err := acquire(hctx, gate.sem); err != nil {
			return err
		}
		defer release(gate.sem)
		if err := acquire(hctx, global); err != nil {
			return err
		}
		defer release(global)

		// Let accepted checks finish within their own task timeout even if the
		// subscription context is canceled, so graceful shutdown does not drop
		// in-flight results. New work still stops at acquire above.
		execCtx := context.WithoutCancel(hctx)
		baseCtx := telemetry.ExtractTraceParent(execCtx, task.TraceParent)
		spanCtx, span := telemetry.Tracer().Start(baseCtx, "worker.check",
			trace.WithAttributes(
				attribute.String("monitor.id", task.MonitorID.String()),
				attribute.String("monitor.type", string(task.Type)),
				attribute.String("region", task.Region),
			),
		)
		task.TraceParent = telemetry.InjectTraceParent(spanCtx)
		start := time.Now()
		res := w.Runner.Execute(spanCtx, task)
		span.End()
		elapsed := time.Since(start)

		if res.MonitorID == uuid.Nil {
			res.MonitorID = task.MonitorID
		}
		if res.Region == "" {
			res.Region = task.Region
		}
		if res.FenceToken == 0 {
			res.FenceToken = task.FenceToken
		}

		telemetry.ChecksTotal.WithLabelValues(res.Region, string(task.Type), strconv.FormatBool(res.Ok)).Inc()
		telemetry.CheckDurationSeconds.WithLabelValues(res.Region, string(task.Type)).Observe(elapsed.Seconds())

		pubCtx, cancel := context.WithTimeout(execCtx, 5*time.Second)
		defer cancel()
		if err := w.Queue.PublishResult(pubCtx, res); err != nil {
			log.Warn("publish check result failed", "monitor_id", task.MonitorID, "region", task.Region, "err", err)
			return err
		}
		return nil
	}

	log.Info("probe worker started", "region", w.Region, "concurrency", w.Concurrency)
	err := w.Queue.SubscribeTasks(ctx, w.Region, handler)
	log.Info("probe worker stopped", "region", w.Region, "err", err)
	return err
}

func acquire(ctx context.Context, sem chan struct{}) error {
	select {
	case sem <- struct{}{}:
		return nil
	case <-ctx.Done():
		return ctx.Err()
	}
}

func release(sem chan struct{}) { <-sem }

func taskHost(task model.CheckTask) string {
	target := stripScheme(task.Target)
	if task.Type == model.MonitorTCP {
		if host, _, err := net.SplitHostPort(target); err == nil {
			return strings.ToLower(host)
		}
	}
	if i := strings.IndexAny(target, "/?#"); i >= 0 {
		target = target[:i]
	}
	if host, _, err := net.SplitHostPort(target); err == nil {
		target = host
	}
	if target == "" {
		return "unknown"
	}
	return strings.ToLower(target)
}
