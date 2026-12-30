package alerter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"

	"github.com/SachinD6/upzo/internal/model"
)

const (
	pagerDutyEnqueueURL = "https://events.pagerduty.com/v2/enqueue"
	opsgenieAlertsURL   = "https://api.opsgenie.com/v2/alerts"
)

func alertDedupKey(ev model.AlertEvent) string {
	if ev.IncidentID != nil {
		return "incident:" + ev.IncidentID.String()
	}
	if ev.MonitorID != nil {
		return "monitor:" + ev.MonitorID.String()
	}
	if ev.IdempotencyKey != "" {
		return ev.IdempotencyKey
	}
	return ev.ID.String()
}

func alertSummary(ev model.AlertEvent) string {
	if ev.Title != "" {
		return ev.Title
	}
	name := nonEmpty(ev.MonitorName, "monitor")
	return fmt.Sprintf("%s: %s", name, strings.ToUpper(ev.Event))
}

func pagerDutySeverity(event string) string {
	switch event {
	case "down":
		return "critical"
	case "degraded", "tls_expiring", "domain_expiring":
		return "warning"
	default:
		return "info"
	}
}

func opsgeniePriority(event string) string {
	switch event {
	case "down":
		return "P1"
	case "degraded":
		return "P2"
	case "tls_expiring", "domain_expiring":
		return "P3"
	default:
		return "P5"
	}
}

// BuildPagerDutyPayload builds an Events API v2 enqueue body.
func BuildPagerDutyPayload(routingKey string, ev model.AlertEvent) map[string]any {
	action := "trigger"
	if ev.Event == "recovered" {
		action = "resolve"
	}
	out := map[string]any{
		"routing_key":  routingKey,
		"event_action": action,
		"dedup_key":    alertDedupKey(ev),
	}
	if action == "resolve" {
		return out
	}
	details := map[string]any{
		"event":          ev.Event,
		"monitor_name":   ev.MonitorName,
		"monitor_target": ev.MonitorTarget,
		"error_message":  ev.ErrorMessage,
		"message":        ev.Message,
	}
	out["payload"] = map[string]any{
		"summary":        truncate(alertSummary(ev), 1024),
		"severity":       pagerDutySeverity(ev.Event),
		"source":         nonEmpty(ev.MonitorTarget, ev.MonitorName, "upzo"),
		"custom_details": details,
	}
	return out
}

// BuildOpsgenieCreatePayload builds an Alert API create body.
func BuildOpsgenieCreatePayload(ev model.AlertEvent) map[string]any {
	desc := truncate(nonEmpty(ev.Message, ev.ErrorMessage), 15000)
	return map[string]any{
		"message":     truncate(alertSummary(ev), 130),
		"alias":       truncate(alertDedupKey(ev), 512),
		"description": desc,
		"priority":    opsgeniePriority(ev.Event),
		"source":      "upzo",
		"details": map[string]string{
			"event":          ev.Event,
			"monitor_name":   ev.MonitorName,
			"monitor_target": ev.MonitorTarget,
		},
	}
}

func (a *Alerter) sendPagerDuty(ctx context.Context, raw json.RawMessage, ev model.AlertEvent) error {
	m := decodeConfig(raw)
	key := cfgString(m, "routing_key", "integration_key")
	if key == "" {
		return fmt.Errorf("pagerduty: missing routing_key")
	}
	endpoint := cfgString(m, "api_url", "url")
	if endpoint == "" {
		endpoint = pagerDutyEnqueueURL
	}
	body, err := json.Marshal(BuildPagerDutyPayload(key, ev))
	if err != nil {
		return fmt.Errorf("pagerduty: marshal payload: %w", err)
	}
	return a.postJSON(ctx, "pagerduty", endpoint, body, nil)
}

func (a *Alerter) sendOpsgenie(ctx context.Context, raw json.RawMessage, ev model.AlertEvent) error {
	m := decodeConfig(raw)
	key := cfgString(m, "api_key", "genie_key")
	if key == "" {
		return fmt.Errorf("opsgenie: missing api_key")
	}
	base := strings.TrimRight(cfgString(m, "api_url", "url"), "/")
	if base == "" {
		base = strings.TrimRight(opsgenieAlertsURL, "/")
	} else if !strings.HasSuffix(base, "/v2/alerts") {
		base = base + "/v2/alerts"
	}
	headers := map[string]string{"Authorization": "GenieKey " + key}
	if ev.Event == "recovered" {
		alias := url.PathEscape(alertDedupKey(ev))
		endpoint := base + "/" + alias + "/close?identifierType=alias"
		body, err := json.Marshal(map[string]any{"source": "upzo", "note": nonEmpty(ev.Message, "Monitor recovered")})
		if err != nil {
			return fmt.Errorf("opsgenie: marshal close payload: %w", err)
		}
		return a.postJSON(ctx, "opsgenie", endpoint, body, headers)
	}
	body, err := json.Marshal(BuildOpsgenieCreatePayload(ev))
	if err != nil {
		return fmt.Errorf("opsgenie: marshal payload: %w", err)
	}
	return a.postJSON(ctx, "opsgenie", base, body, headers)
}

func (a *Alerter) postJSON(ctx context.Context, name, endpoint string, body []byte, headers map[string]string) error {
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(body))
	if err != nil {
		return fmt.Errorf("%s: build request: %w", name, err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Upzo-Alert/1.0")
	for k, v := range headers {
		req.Header.Set(k, v)
	}
	client := a.HTTPClient
	if client == nil {
		client = safeAlertHTTPClient()
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("%s: send: %w", name, err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("%s: http %d: %s", name, resp.StatusCode, strings.TrimSpace(truncate(string(respBody), 300)))
	}
	return nil
}
