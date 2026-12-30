// Package alerter delivers idempotent alert notifications to Telegram,
// Discord, Slack, signable generic webhooks and SMTP email.
package alerter

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/telemetry"
)

const alertMaxAttempts = 5

// Alerter consumes AlertEvents from the queue and dispatches them via channel
// integrations with idempotency enforced through alert_deliveries.
type Alerter struct {
	Pool            *pgxpool.Pool
	Queue           queue.Queue
	HTTPClient      *http.Client
	Logger          *slog.Logger
	TelegramBaseURL string
	TelegramLimiter *ChatRateLimiter
}

// New creates an Alerter with defaults.
func New(pool *pgxpool.Pool, q queue.Queue) *Alerter {
	return &Alerter{
		Pool:            pool,
		Queue:           q,
		HTTPClient:      safeAlertHTTPClient(),
		Logger:          slog.Default(),
		TelegramBaseURL: "https://api.telegram.org",
		TelegramLimiter: NewChatRateLimiter(time.Second),
	}
}

// Run subscribes to alert events and blocks until ctx is canceled or the queue
// closes.
func (a *Alerter) Run(ctx context.Context) error {
	if a.Queue == nil {
		return errors.New("alerter: nil queue")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	log := a.Logger
	if log == nil {
		log = slog.Default()
	}
	log.Info("alerter started")
	err := a.Queue.SubscribeAlerts(ctx, a.Handle)
	log.Info("alerter stopped", "err", err)
	return err
}

// Handle delivers a single alert event, enforcing idempotency and persisting
// delivery status when a database pool is configured.
func (a *Alerter) Handle(ctx context.Context, ev model.AlertEvent) error {
	if ctx == nil {
		ctx = context.Background()
	}
	log := a.Logger
	if log == nil {
		log = slog.Default()
	}
	if ev.ChannelID == nil {
		return errors.New("alerter: alert event missing channel_id")
	}

	claimed, skip, err := a.claimDelivery(ctx, ev)
	if err != nil {
		return err
	}
	if skip || !claimed {
		return nil
	}

	ch, err := a.loadChannel(ctx, *ev.ChannelID)
	if err != nil {
		a.finishDelivery(ctx, ev, false, err.Error())
		return err
	}
	if ch == nil || !ch.Enabled {
		// Channel removed or disabled: treat as terminal no-op.
		a.finishDelivery(ctx, ev, true, "")
		return nil
	}

	if muted, err := a.isMuted(ctx, ev); err != nil {
		log.Warn("alerter mute check failed", "err", err)
	} else if muted {
		a.finishDelivery(ctx, ev, true, "muted")
		return nil
	}

	if err := a.sendToChannel(ctx, *ch, ev); err != nil {
		telemetry.AlertsTotal.WithLabelValues(string(ch.Type), ev.Event, "failed").Inc()
		a.finishDelivery(ctx, ev, false, err.Error())
		return err
	}
	telemetry.AlertsTotal.WithLabelValues(string(ch.Type), ev.Event, "sent").Inc()
	a.finishDelivery(ctx, ev, true, "")
	return nil
}

// claimDelivery returns (claimed, alreadySentOrExhausted, error).
func (a *Alerter) claimDelivery(ctx context.Context, ev model.AlertEvent) (bool, bool, error) {
	if a.Pool == nil || ev.IdempotencyKey == "" {
		return true, false, nil
	}
	payload := ev.Payload
	if len(payload) == 0 {
		payload, _ = json.Marshal(ev)
	}
	_, err := a.Pool.Exec(ctx, `
		INSERT INTO alert_deliveries (idempotency_key, channel_id, incident_id, monitor_id, event, payload, status)
		VALUES ($1, $2, $3, $4, $5, $6, 'pending')
		ON CONFLICT (idempotency_key) DO NOTHING`,
		ev.IdempotencyKey, ev.ChannelID, ev.IncidentID, ev.MonitorID, ev.Event, payload)
	if err != nil {
		return false, false, fmt.Errorf("alerter: claim delivery: %w", err)
	}
	var status string
	var attempts int
	err = a.Pool.QueryRow(ctx, `
		SELECT status, attempts FROM alert_deliveries WHERE idempotency_key = $1`,
		ev.IdempotencyKey).Scan(&status, &attempts)
	if err != nil {
		return false, false, fmt.Errorf("alerter: load delivery: %w", err)
	}
	if status == "sent" || attempts >= alertMaxAttempts {
		return false, true, nil
	}
	if _, err := a.Pool.Exec(ctx, `
		UPDATE alert_deliveries SET attempts = attempts + 1 WHERE idempotency_key = $1`,
		ev.IdempotencyKey); err != nil {
		return false, false, fmt.Errorf("alerter: bump delivery attempt: %w", err)
	}
	return true, false, nil
}

func (a *Alerter) finishDelivery(ctx context.Context, ev model.AlertEvent, ok bool, errMsg string) {
	if a.Pool == nil || ev.IdempotencyKey == "" {
		return
	}
	if ok {
		_, err := a.Pool.Exec(ctx, `
			UPDATE alert_deliveries
			SET status = 'sent', sent_at = now(), last_error = $2
			WHERE idempotency_key = $1`, ev.IdempotencyKey, truncate(errMsg, 500))
		if err != nil {
			slog.Warn("alerter update sent status failed", "err", err)
		}
		return
	}
	_, err := a.Pool.Exec(ctx, `
		UPDATE alert_deliveries
		SET status = 'failed', last_error = $2
		WHERE idempotency_key = $1`, ev.IdempotencyKey, truncate(errMsg, 500))
	if err != nil {
		slog.Warn("alerter update failed status failed", "err", err)
	}
}

func (a *Alerter) loadChannel(ctx context.Context, id uuid.UUID) (*model.NotificationChannel, error) {
	if a.Pool == nil {
		return nil, errors.New("alerter: nil database pool")
	}
	var ch model.NotificationChannel
	var typ string
	err := a.Pool.QueryRow(ctx, `
		SELECT id, name, type, config, events, enabled, created_at, updated_at
		FROM notification_channels WHERE id = $1`, id).Scan(
		&ch.ID, &ch.Name, &typ, &ch.Config, &ch.Events, &ch.Enabled, &ch.CreatedAt, &ch.UpdatedAt)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return nil, nil
		}
		return nil, fmt.Errorf("alerter: load channel: %w", err)
	}
	ch.Type = model.ChannelType(typ)
	return &ch, nil
}

func (a *Alerter) isMuted(ctx context.Context, ev model.AlertEvent) (bool, error) {
	if a.Pool == nil || ev.MonitorID == nil {
		return false, nil
	}
	var raw []byte
	err := a.Pool.QueryRow(ctx, `SELECT value FROM settings WHERE key = 'monitor_mutes'`).Scan(&raw)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, err
	}
	var mutes map[string]string
	if err := json.Unmarshal(raw, &mutes); err != nil {
		return false, nil
	}
	untilStr, ok := mutes[ev.MonitorID.String()]
	if !ok {
		return false, nil
	}
	until, err := time.Parse(time.RFC3339, untilStr)
	if err != nil {
		if unix, perr := strconv.ParseInt(untilStr, 10, 64); perr == nil {
			until = time.Unix(unix, 0)
		} else {
			return false, nil
		}
	}
	return time.Now().Before(until), nil
}

// sendToChannel dispatches an event to a concrete notification channel.
func (a *Alerter) sendToChannel(ctx context.Context, ch model.NotificationChannel, ev model.AlertEvent) error {
	switch ch.Type {
	case model.ChannelTelegram:
		return a.sendTelegram(ctx, ch.Config, ev)
	case model.ChannelDiscord, model.ChannelSlack, model.ChannelWebhook:
		return a.sendWebhook(ctx, ch.Type, ch.Config, ev)
	case model.ChannelEmail:
		return sendEmail(ctx, ch.Config, ev)
	case model.ChannelPagerDuty:
		return a.sendPagerDuty(ctx, ch.Config, ev)
	case model.ChannelOpsgenie:
		return a.sendOpsgenie(ctx, ch.Config, ev)
	default:
		return fmt.Errorf("alerter: unsupported channel type %q", ch.Type)
	}
}

// TestChannel implements the API ChannelTester interface by sending a test
// notification to the supplied channel configuration using the receiver's HTTP client.
func (a *Alerter) TestChannel(ctx context.Context, ch model.NotificationChannel) error {
	if ctx == nil {
		ctx = context.Background()
	}
	ev := model.AlertEvent{
		ID:            uuid.New(),
		Event:         "test",
		Title:         "Upzo test notification",
		Message:       "This is a test alert from Upzo. Your notification channel is wired correctly.",
		MonitorName:   "Upzo Test",
		MonitorTarget: "https://upzo.dev",
	}
	err := a.sendToChannel(ctx, ch, ev)
	status := "sent"
	if err != nil {
		status = "failed"
	}
	telemetry.AlertsTotal.WithLabelValues(string(ch.Type), "test", status).Inc()
	return err
}

// SendTest sends a test notification directly to a channel configuration.
func SendTest(ctx context.Context, ch model.NotificationChannel) error {
	return New(nil, nil).TestChannel(ctx, ch)
}

func decodeConfig(raw json.RawMessage) map[string]any {
	out := map[string]any{}
	if len(raw) == 0 {
		return out
	}
	_ = json.Unmarshal(raw, &out)
	return out
}

func cfgString(m map[string]any, keys ...string) string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			if strings.TrimSpace(t) != "" {
				return t
			}
		case float64:
			return strconv.FormatFloat(t, 'f', -1, 64)
		case json.Number:
			return t.String()
		case bool:
			return strconv.FormatBool(t)
		}
	}
	return ""
}

func cfgStrings(m map[string]any, keys ...string) []string {
	for _, k := range keys {
		v, ok := m[k]
		if !ok || v == nil {
			continue
		}
		switch t := v.(type) {
		case string:
			if strings.TrimSpace(t) == "" {
				return nil
			}
			parts := strings.Split(t, ",")
			out := make([]string, 0, len(parts))
			for _, p := range parts {
				if p = strings.TrimSpace(p); p != "" {
					out = append(out, p)
				}
			}
			return out
		case []any:
			out := make([]string, 0, len(t))
			for _, item := range t {
				if s, ok := item.(string); ok && strings.TrimSpace(s) != "" {
					out = append(out, strings.TrimSpace(s))
				}
			}
			return out
		}
	}
	return nil
}

func truncate(s string, max int) string {
	if max <= 0 || len(s) <= max {
		return s
	}
	n := max
	for n > 0 && !utf8.RuneStart(s[n]) {
		n--
	}
	return s[:n]
}
