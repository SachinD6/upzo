package alerter

import (
	"bytes"
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

// SignWebhook returns the X-Upzo-Signature header value for a webhook body.
func SignWebhook(secret string, body []byte) string {
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	return "sha256=" + hex.EncodeToString(mac.Sum(nil))
}

// VerifyWebhookSignature checks a signature produced by SignWebhook.
func VerifyWebhookSignature(secret string, body []byte, signature string) bool {
	expected := SignWebhook(secret, body)
	return hmac.Equal([]byte(expected), []byte(signature))
}

func (a *Alerter) sendWebhook(ctx context.Context, typ model.ChannelType, raw json.RawMessage, ev model.AlertEvent) error {
	m := decodeConfig(raw)
	url := cfgString(m, "webhook_url", "url")
	if url == "" {
		return fmt.Errorf("%s: missing webhook_url", typ)
	}
	var body []byte
	var err error
	switch typ {
	case model.ChannelDiscord:
		body, err = json.Marshal(buildDiscordPayload(ev))
	case model.ChannelSlack:
		body, err = json.Marshal(buildSlackPayload(ev))
	default:
		body, err = json.Marshal(buildGenericWebhookPayload(ev))
	}
	if err != nil {
		return fmt.Errorf("%s: marshal payload: %w", typ, err)
	}

	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%s: build request: %w", typ, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Upzo-Alert/1.0")
	if typ == model.ChannelWebhook {
		secret := cfgString(m, "secret", "signing_secret")
		if secret != "" {
			req.Header.Set("X-Upzo-Signature", SignWebhook(secret, body))
		}
		req.Header.Set("X-Upzo-Event", ev.Event)
		if ev.IdempotencyKey != "" {
			req.Header.Set("X-Upzo-Idempotency-Key", ev.IdempotencyKey)
		}
	}

	client := a.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: send: %w", typ, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s: webhook returned http %d: %s", typ, resp.StatusCode, strings.TrimSpace(truncate(string(respBody), 300)))
	}
	return nil
}

func buildDiscordPayload(ev model.AlertEvent) map[string]any {
	color := 0x0D9488
	switch ev.Event {
	case "down":
		color = 0xEF4444
	case "recovered":
		color = 0x10B981
	case "degraded":
		color = 0xF59E0B
	case "tls_expiring", "domain_expiring":
		color = 0xEAB308
	}
	title := ev.Title
	if title == "" {
		title = fmt.Sprintf("%s: %s", ev.MonitorName, strings.ToUpper(ev.Event))
	}
	desc := ev.Message
	if desc == "" {
		desc = ev.ErrorMessage
	}
	fields := []map[string]any{
		{"name": "Monitor", "value": truncate(nonEmpty(ev.MonitorName, "unknown"), 1024), "inline": true},
		{"name": "Event", "value": truncate(strings.ToUpper(ev.Event), 1024), "inline": true},
	}
	if ev.MonitorTarget != "" {
		fields = append(fields, map[string]any{"name": "Target", "value": truncate(ev.MonitorTarget, 1024), "inline": false})
	}
	if ev.ErrorMessage != "" {
		fields = append(fields, map[string]any{"name": "Reason", "value": truncate(ev.ErrorMessage, 1024), "inline": false})
	}
	if ev.Event == "recovered" && ev.DurationSec > 0 {
		fields = append(fields, map[string]any{
			"name":   "Downtime",
			"value":  formatAlerterDuration(time.Duration(ev.DurationSec) * time.Second),
			"inline": true,
		})
	}
	embed := map[string]any{
		"title":       truncate(title, 256),
		"description": truncate(desc, 4096),
		"color":       color,
		"fields":      fields,
		"footer":      map[string]any{"text": "Upzo"},
		"timestamp":   time.Now().UTC().Format(time.RFC3339),
	}
	return map[string]any{"embeds": []map[string]any{embed}}
}

func buildSlackPayload(ev model.AlertEvent) map[string]any {
	title := ev.Title
	if title == "" {
		title = fmt.Sprintf("%s: %s", ev.MonitorName, strings.ToUpper(ev.Event))
	}
	fields := []map[string]any{
		{"type": "mrkdwn", "text": fmt.Sprintf("*Monitor*\n%s", nonEmpty(ev.MonitorName, "unknown"))},
		{"type": "mrkdwn", "text": fmt.Sprintf("*Event*\n%s", strings.ToUpper(ev.Event))},
	}
	if ev.MonitorTarget != "" {
		fields = append(fields, map[string]any{"type": "mrkdwn", "text": fmt.Sprintf("*Target*\n%s", ev.MonitorTarget)})
	}
	if ev.ErrorMessage != "" {
		fields = append(fields, map[string]any{"type": "mrkdwn", "text": fmt.Sprintf("*Reason*\n%s", ev.ErrorMessage)})
	}
	if ev.Event == "recovered" && ev.DurationSec > 0 {
		fields = append(fields, map[string]any{
			"type": "mrkdwn",
			"text": fmt.Sprintf("*Downtime*\n%s", formatAlerterDuration(time.Duration(ev.DurationSec)*time.Second)),
		})
	}
	blocks := []map[string]any{
		{
			"type": "header",
			"text": map[string]any{"type": "plain_text", "text": truncate(title, 150), "emoji": true},
		},
		{"type": "section", "fields": fields},
	}
	if msg := nonEmpty(ev.Message, ev.ErrorMessage); msg != "" {
		blocks = append(blocks, map[string]any{
			"type": "context",
			"elements": []map[string]any{
				{"type": "mrkdwn", "text": truncate(msg, 3000)},
			},
		})
	}
	return map[string]any{"blocks": blocks}
}

func buildGenericWebhookPayload(ev model.AlertEvent) map[string]any {
	return map[string]any{
		"id":              ev.ID,
		"idempotency_key": ev.IdempotencyKey,
		"event":           ev.Event,
		"title":           ev.Title,
		"message":         ev.Message,
		"error_message":   ev.ErrorMessage,
		"monitor_id":      ev.MonitorID,
		"monitor_name":    ev.MonitorName,
		"monitor_target":  ev.MonitorTarget,
		"incident_id":     ev.IncidentID,
		"regions":         ev.Regions,
		"duration_sec":    ev.DurationSec,
		"payload":         ev.Payload,
		"sent_at":         time.Now().UTC().Format(time.RFC3339),
	}
}

func nonEmpty(values ...string) string {
	for _, v := range values {
		if v != "" {
			return v
		}
	}
	return ""
}

var errMissingEmailRecipients = errors.New("email: missing recipients")
