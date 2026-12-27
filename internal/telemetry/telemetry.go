// Package telemetry owns Prometheus metrics and OpenTelemetry tracing setup
// for the Upzo engine. Metric registration is idempotent so multiple packages
// (or repeated tests) can import it without panicking on duplicate collectors.
package telemetry

import (
	"context"
	"fmt"
	"strings"
	"sync"

	"github.com/prometheus/client_golang/prometheus"
	"go.opentelemetry.io/otel"
	"go.opentelemetry.io/otel/attribute"
	"go.opentelemetry.io/otel/exporters/otlp/otlptrace/otlptracehttp"
	"go.opentelemetry.io/otel/propagation"
	"go.opentelemetry.io/otel/sdk/resource"
	sdktrace "go.opentelemetry.io/otel/sdk/trace"
	"go.opentelemetry.io/otel/trace"

	"github.com/SachinD6/upzo/internal/model"
)

var (
	ChecksTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "upzo_checks_total",
		Help: "Total probe checks executed, partitioned by region, type and outcome.",
	}, []string{"region", "type", "ok"})

	CheckDurationSeconds = prometheus.NewHistogramVec(prometheus.HistogramOpts{
		Name:    "upzo_check_duration_seconds",
		Help:    "Wall clock duration of executed probe checks.",
		Buckets: []float64{0.005, 0.01, 0.025, 0.05, 0.1, 0.25, 0.5, 1, 2.5, 5, 10, 30},
	}, []string{"region", "type"})

	SchedulerDispatchedTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "upzo_scheduler_dispatched_total",
		Help: "Total check tasks dispatched by the scheduler, by region.",
	}, []string{"region"})

	SchedulerJitterSeconds = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "upzo_scheduler_jitter_seconds",
		Help:    "Delay between a monitor's scheduled run time and actual dispatch.",
		Buckets: []float64{0.001, 0.01, 0.05, 0.1, 0.25, 0.5, 1, 2, 5, 10, 30},
	})

	WriterBatchSize = prometheus.NewHistogram(prometheus.HistogramOpts{
		Name:    "upzo_writer_batch_size",
		Help:    "Number of check results flushed in each writer batch.",
		Buckets: []float64{1, 5, 10, 25, 50, 100, 250, 500, 1000, 2500, 5000},
	})

	WriterFlushErrorsTotal = prometheus.NewCounter(prometheus.CounterOpts{
		Name: "upzo_writer_flush_errors_total",
		Help: "Total failed writer flush attempts.",
	})

	AlertsTotal = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "upzo_alerts_total",
		Help: "Total alert delivery attempts, by channel type, event and status.",
	}, []string{"channel_type", "event", "status"})

	QueueDepth = prometheus.NewGaugeVec(prometheus.GaugeOpts{
		Name: "upzo_queue_depth",
		Help: "Approximate number of queued messages per topic.",
	}, []string{"topic"})

	ActiveIncidents = prometheus.NewGauge(prometheus.GaugeOpts{
		Name: "upzo_active_incidents",
		Help: "Number of unresolved incidents.",
	})
)

var registerOnce sync.Once

func init() {
	registerMetrics()
}

func registerMetrics() {
	registerOnce.Do(func() {
		mustRegister(ChecksTotal)
		mustRegister(CheckDurationSeconds)
		mustRegister(SchedulerDispatchedTotal)
		mustRegister(SchedulerJitterSeconds)
		mustRegister(WriterBatchSize)
		mustRegister(WriterFlushErrorsTotal)
		mustRegister(AlertsTotal)
		mustRegister(QueueDepth)
		mustRegister(ActiveIncidents)
	})
}

// mustRegister tolerates duplicate names so tests or embedded callers that
// already registered the metrics do not crash the process.
func mustRegister(c prometheus.Collector) {
	err := prometheus.DefaultRegisterer.Register(c)
	if err == nil {
		return
	}
	if _, ok := err.(prometheus.AlreadyRegisteredError); ok {
		return
	}
	panic(err)
}

const tracerName = "github.com/SachinD6/upzo"

// Tracer returns the package-scoped OpenTelemetry tracer.
func Tracer() trace.Tracer {
	return otel.Tracer(tracerName)
}

// InitTracing configures the global tracer provider. With an empty endpoint it
// returns a no-op shutdown function, keeping local/lite runs dependency free.
func InitTracing(ctx context.Context, serviceName, otlpEndpoint string) (func(context.Context) error, error) {
	noop := func(context.Context) error { return nil }
	if strings.TrimSpace(otlpEndpoint) == "" {
		return noop, nil
	}
	if serviceName == "" {
		serviceName = "upzo"
	}

	opts := []otlptracehttp.Option{}
	if strings.HasPrefix(otlpEndpoint, "http://") || strings.HasPrefix(otlpEndpoint, "https://") {
		opts = append(opts, otlptracehttp.WithEndpointURL(otlpEndpoint))
	} else {
		opts = append(opts, otlptracehttp.WithEndpoint(otlpEndpoint), otlptracehttp.WithInsecure())
	}

	exp, err := otlptracehttp.New(ctx, opts...)
	if err != nil {
		return nil, fmt.Errorf("create otlp exporter: %w", err)
	}
	res := resource.NewSchemaless(attribute.String("service.name", serviceName))
	tp := sdktrace.NewTracerProvider(
		sdktrace.WithBatcher(exp),
		sdktrace.WithResource(res),
	)
	otel.SetTracerProvider(tp)
	otel.SetTextMapPropagator(propagation.NewCompositeTextMapPropagator(
		propagation.TraceContext{},
		propagation.Baggage{},
	))

	return func(shutdownCtx context.Context) error {
		if shutdownCtx == nil {
			shutdownCtx = context.Background()
		}
		return tp.Shutdown(shutdownCtx)
	}, nil
}

type carrier map[string]string

func (c carrier) Get(key string) string { return c[key] }
func (c carrier) Set(key, value string) { c[key] = value }
func (c carrier) Keys() []string        { return []string{"traceparent", "tracestate"} }

// InjectTraceParent serialises the active span context into a W3C traceparent.
func InjectTraceParent(ctx context.Context) string {
	c := carrier{}
	propagation.TraceContext{}.Inject(ctx, c)
	return c["traceparent"]
}

// ExtractTraceParent parses an incoming traceparent string into a context.
// Invalid or empty values are ignored and the parent context is returned.
func ExtractTraceParent(ctx context.Context, traceParent string) context.Context {
	if strings.TrimSpace(traceParent) == "" {
		return ctx
	}
	return propagation.TraceContext{}.Extract(ctx, carrier{"traceparent": traceParent})
}

// InjectTaskTrace attaches the active span's traceparent to a CheckTask.
func InjectTaskTrace(ctx context.Context, task *model.CheckTask) {
	if task == nil {
		return
	}
	if tp := InjectTraceParent(ctx); tp != "" {
		task.TraceParent = tp
	}
}

// ExtractResultTrace restores the trace context carried by a CheckResult.
func ExtractResultTrace(ctx context.Context, result model.CheckResult) context.Context {
	return ExtractTraceParent(ctx, result.TraceParent)
}
