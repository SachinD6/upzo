package queue

import (
	"context"

	"github.com/SachinD6/upzo/internal/model"
)

const (
	TopicCheckTasksPrefix = "upzo.tasks"
	TopicCheckResults     = "upzo.results"
	TopicAlertEvents      = "upzo.alerts"
)

// TaskTopic returns the region-scoped dispatch subject for a probe fleet.
func TaskTopic(region string) string {
	if region == "" {
		region = "default"
	}
	return TopicCheckTasksPrefix + "." + region
}

// Queue decouples scheduler, probe workers, writer, and alerter.
// Easy mode uses Postgres (SKIP LOCKED); Scale mode swaps in NATS JetStream.
type Queue interface {
	Name() string
	PublishTask(ctx context.Context, task model.CheckTask) error
	SubscribeTasks(ctx context.Context, region string, handler func(context.Context, model.CheckTask) error) error
	PublishResult(ctx context.Context, result model.CheckResult) error
	SubscribeResults(ctx context.Context, handler func(context.Context, model.CheckResult) error) error
	PublishAlert(ctx context.Context, alert model.AlertEvent) error
	SubscribeAlerts(ctx context.Context, handler func(context.Context, model.AlertEvent) error) error
	Close() error
}
