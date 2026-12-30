package alerter

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func TestBuildPagerDutyPayloadTriggerAndResolve(t *testing.T) {
	incidentID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	down := model.AlertEvent{
		IncidentID:    &incidentID,
		MonitorName:   "API",
		MonitorTarget: "https://api.example.com",
		Event:         "down",
		Title:         "API is down",
		ErrorMessage:  "status 503",
	}
	got := BuildPagerDutyPayload("rk-test", down)
	if got["event_action"] != "trigger" {
		t.Fatalf("event_action=%v", got["event_action"])
	}
	if got["routing_key"] != "rk-test" {
		t.Fatalf("routing_key=%v", got["routing_key"])
	}
	if got["dedup_key"] != "incident:"+incidentID.String() {
		t.Fatalf("dedup_key=%v", got["dedup_key"])
	}
	payload, _ := got["payload"].(map[string]any)
	if payload["severity"] != "critical" {
		t.Fatalf("severity=%v", payload["severity"])
	}
	if payload["summary"] != "API is down" {
		t.Fatalf("summary=%v", payload["summary"])
	}

	recovered := down
	recovered.Event = "recovered"
	got = BuildPagerDutyPayload("rk-test", recovered)
	if got["event_action"] != "resolve" {
		t.Fatalf("resolve event_action=%v", got["event_action"])
	}
	if _, ok := got["payload"]; ok {
		t.Fatal("resolve payload should omit nested payload")
	}
	if got["dedup_key"] != "incident:"+incidentID.String() {
		t.Fatalf("resolve dedup_key=%v", got["dedup_key"])
	}
}

func TestBuildOpsgenieCreatePayload(t *testing.T) {
	monitorID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	ev := model.AlertEvent{
		MonitorID:     &monitorID,
		MonitorName:   "DB",
		MonitorTarget: "db.internal:5432",
		Event:         "down",
		ErrorMessage:  "connection refused",
	}
	got := BuildOpsgenieCreatePayload(ev)
	if got["alias"] != "monitor:"+monitorID.String() {
		t.Fatalf("alias=%v", got["alias"])
	}
	if got["priority"] != "P1" {
		t.Fatalf("priority=%v", got["priority"])
	}
	if got["message"] != "DB: DOWN" {
		t.Fatalf("message=%v", got["message"])
	}
	if got["description"] != "connection refused" {
		t.Fatalf("description=%v", got["description"])
	}
}

func TestTruncateUTF8AndOpsgenieCaps(t *testing.T) {
	s := strings.Repeat("🔥", 50)
	got := truncate(s, 130)
	if len(got) > 130 || !utf8.ValidString(got) {
		t.Fatalf("truncate split UTF-8 rune: len=%d valid=%v", len(got), utf8.ValidString(got))
	}

	ev := model.AlertEvent{
		Event:          "down",
		Title:          strings.Repeat("é", 200),
		IdempotencyKey: strings.Repeat("a", 800),
		Message:        strings.Repeat("x", 20000),
	}
	p := BuildOpsgenieCreatePayload(ev)
	if len(p["alias"].(string)) > 512 {
		t.Fatalf("alias not capped: %d", len(p["alias"].(string)))
	}
	if len(p["description"].(string)) > 15000 {
		t.Fatalf("description not capped: %d", len(p["description"].(string)))
	}
	if !utf8.ValidString(p["message"].(string)) || len(p["message"].(string)) > 130 {
		t.Fatalf("message invalid/too long: len=%d valid=%v", len(p["message"].(string)), utf8.ValidString(p["message"].(string)))
	}
}

func TestSafeAlertHTTPClientBlocksLoopback(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("UPZO_ALLOW_PRIVATE_WEBHOOKS", "")
	a := New(nil, nil)
	cfg, _ := json.Marshal(map[string]any{"webhook_url": srv.URL})
	if err := a.sendWebhook(context.Background(), model.ChannelWebhook, cfg, model.AlertEvent{Event: "test"}); err == nil {
		t.Fatal("expected alert webhook client to block loopback by default")
	}
	if err := a.postJSON(context.Background(), "pagerduty", srv.URL, []byte(`{}`), nil); err == nil {
		t.Fatal("expected postJSON client to block loopback by default")
	}
}

func TestTelegramPollerRejectsUnauthorizedChat(t *testing.T) {
	p := NewTelegramPoller(nil, "tok")
	p.AllowedChatIDs = map[int64]bool{111: true}
	var answered string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		if strings.HasSuffix(r.URL.Path, "answerCallbackQuery") {
			answered, _ = body["text"].(string)
		}
		_, _ = w.Write([]byte(`{"ok":true,"result":true}`))
	}))
	defer srv.Close()

	cq := &telegramCallbackQuery{
		ID:   "q1",
		Data: "ack:11111111-1111-1111-1111-111111111111",
		Message: &telegramMessage{
			MessageID: 1,
			Chat: struct {
				ID int64 `json:"id"`
			}{ID: 999},
		},
	}
	if err := p.handleCallback(context.Background(), srv.Client(), srv.URL, cq); err == nil {
		t.Fatal("expected unauthorized chat callback to be rejected")
	}
	if answered != "Unauthorized chat" {
		t.Fatalf("expected Unauthorized chat answer, got %q", answered)
	}
}
