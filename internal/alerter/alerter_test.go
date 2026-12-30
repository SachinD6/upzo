package alerter

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func TestSignWebhookHMAC(t *testing.T) {
	secret := "super-secret"
	body := []byte(`{"event":"down","monitor":"api"}`)
	sig := SignWebhook(secret, body)
	if !strings.HasPrefix(sig, "sha256=") {
		t.Fatalf("signature missing prefix: %q", sig)
	}
	mac := hmac.New(sha256.New, []byte(secret))
	mac.Write(body)
	want := "sha256=" + hex.EncodeToString(mac.Sum(nil))
	if sig != want {
		t.Fatalf("signature mismatch: got %q want %q", sig, want)
	}
	if !VerifyWebhookSignature(secret, body, sig) {
		t.Fatal("expected signature to verify")
	}
	if VerifyWebhookSignature(secret, []byte(`tampered`), sig) {
		t.Fatal("expected tampered body to fail verification")
	}
	if VerifyWebhookSignature("wrong", body, sig) {
		t.Fatal("expected wrong secret to fail verification")
	}
}

func TestFormatTelegramDownMessageAndButtons(t *testing.T) {
	incidentID := uuid.New()
	monitorID := uuid.New()
	expiry := time.Date(2026, 1, 2, 3, 4, 5, 0, time.UTC)
	ev := model.AlertEvent{
		MonitorID:     &monitorID,
		IncidentID:    &incidentID,
		MonitorName:   "API <prod> & edge",
		MonitorTarget: "https://api.example.com/health?a=1&b=2",
		Event:         "down",
		ErrorMessage:  "status 503 <bad>",
		Regions: []model.RegionState{
			{Region: "us-east", Ok: false, LatencyMs: 120},
			{Region: "eu-west", Ok: false, LatencyMs: 250, TLSExpiry: &expiry},
			{Region: "ap-south", Ok: true, LatencyMs: 80},
		},
	}
	text, markup := FormatTelegramMessage(ev)
	for _, want := range []string{
		"DOWN",
		"API &lt;prod&gt; &amp; edge",
		"https://api.example.com/health?a=1&amp;b=2",
		"2/3 failing (us-east, eu-west)",
		"Latency: 250ms",
		"TLS expiry: 2026-01-02",
		"status 503 &lt;bad&gt;",
	} {
		if !strings.Contains(text, want) {
			t.Errorf("message missing %q:\n%s", want, text)
		}
	}
	if strings.Contains(text, "<prod>") {
		t.Errorf("message not HTML escaped:\n%s", text)
	}
	if markup == nil || len(markup.InlineKeyboard) < 2 || len(markup.InlineKeyboard[0]) != 2 {
		t.Fatalf("expected ack/mute row plus update row, got %+v", markup)
	}
	ack := markup.InlineKeyboard[0][0]
	mute := markup.InlineKeyboard[0][1]
	if ack.CallbackData != "ack:"+incidentID.String() {
		t.Fatalf("ack callback=%q", ack.CallbackData)
	}
	if mute.CallbackData != "mute:"+monitorID.String() {
		t.Fatalf("mute callback=%q", mute.CallbackData)
	}
	if len(markup.InlineKeyboard[1]) != 3 {
		t.Fatalf("expected investigating/identified/monitoring buttons, got %+v", markup.InlineKeyboard[1])
	}
	if markup.InlineKeyboard[1][0].CallbackData != "upd:"+incidentID.String()+":investigating" {
		t.Fatalf("investigating callback=%q", markup.InlineKeyboard[1][0].CallbackData)
	}
}

func TestFormatTelegramRecoveredMessage(t *testing.T) {
	monitorID := uuid.New()
	ev := model.AlertEvent{
		MonitorID:     &monitorID,
		MonitorName:   "API",
		MonitorTarget: "https://api.example.com",
		Event:         "recovered",
		DurationSec:   312,
		Regions:       []model.RegionState{{Region: "default", Ok: true, LatencyMs: 45}},
	}
	text, markup := FormatTelegramMessage(ev)
	if !strings.Contains(text, "RECOVERED") {
		t.Fatalf("missing badge: %s", text)
	}
	if !strings.Contains(text, "Downtime: 5m12s") {
		t.Fatalf("missing downtime: %s", text)
	}
	if !strings.Contains(text, "1/1 healthy") {
		t.Fatalf("missing healthy summary: %s", text)
	}
	if markup != nil {
		t.Fatalf("recovered should not have inline keyboard: %+v", markup)
	}
}

func TestChatRateLimiterPerChat(t *testing.T) {
	limiter := NewChatRateLimiter(100 * time.Millisecond)
	ctx := context.Background()
	start := time.Now()
	if err := limiter.Wait(ctx, "chat-a"); err != nil {
		t.Fatal(err)
	}
	if err := limiter.Wait(ctx, "chat-a"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(start); elapsed < 70*time.Millisecond {
		t.Fatalf("second wait for same chat returned too early: %v", elapsed)
	}
	// A different chat must not wait for chat-a's slot.
	startOther := time.Now()
	if err := limiter.Wait(ctx, "chat-b"); err != nil {
		t.Fatal(err)
	}
	if elapsed := time.Since(startOther); elapsed > 70*time.Millisecond {
		t.Fatalf("different chat was rate limited: %v", elapsed)
	}

	// Context cancellation aborts waiting on chat-a's next reserved slot.
	cctx, cancel := context.WithTimeout(ctx, 20*time.Millisecond)
	defer cancel()
	if err := limiter.Wait(cctx, "chat-a"); !errors.Is(err, context.DeadlineExceeded) {
		t.Fatalf("expected deadline error, got %v", err)
	}
}

func TestSendTestWebhookSigned(t *testing.T) {
	var gotSig, gotEvent string
	var gotBody []byte
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotSig = r.Header.Get("X-Upzo-Signature")
		gotEvent = r.Header.Get("X-Upzo-Event")
		gotBody, _ = io.ReadAll(r.Body)
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	t.Setenv("UPZO_ALLOW_PRIVATE_WEBHOOKS", "true")
	cfg, _ := json.Marshal(map[string]any{"url": srv.URL, "secret": "whsec"})
	ch := model.NotificationChannel{
		ID:      uuid.New(),
		Name:    "hook",
		Type:    model.ChannelWebhook,
		Config:  cfg,
		Events:  []string{"test"},
		Enabled: true,
	}
	if err := SendTest(context.Background(), ch); err != nil {
		t.Fatalf("SendTest webhook: %v", err)
	}
	if gotEvent != "test" {
		t.Fatalf("X-Upzo-Event=%q want test", gotEvent)
	}
	if want := SignWebhook("whsec", gotBody); gotSig != want {
		t.Fatalf("signature header=%q want %q", gotSig, want)
	}
	var payload map[string]any
	if err := json.Unmarshal(gotBody, &payload); err != nil {
		t.Fatalf("webhook body not JSON: %v", err)
	}
	if payload["event"] != "test" {
		t.Fatalf("payload event=%v", payload["event"])
	}
}

func TestSendTestTelegramUsesHTMLAndMockAPI(t *testing.T) {
	var path string
	var got map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		path = r.URL.Path
		body, _ := io.ReadAll(r.Body)
		_ = json.Unmarshal(body, &got)
		w.Header().Set("Content-Type", "application/json")
		_, _ = w.Write([]byte(`{"ok":true,"result":{"message_id":1}}`))
	}))
	defer srv.Close()

	t.Setenv("UPZO_ALLOW_PRIVATE_WEBHOOKS", "true")
	cfg, _ := json.Marshal(map[string]any{
		"bot_token": "TOKEN",
		"chat_id":   float64(-1001234),
		"api_base":  srv.URL,
	})
	ch := model.NotificationChannel{
		ID:      uuid.New(),
		Name:    "tg",
		Type:    model.ChannelTelegram,
		Config:  cfg,
		Events:  []string{"test"},
		Enabled: true,
	}
	if err := SendTest(context.Background(), ch); err != nil {
		t.Fatalf("SendTest telegram: %v", err)
	}
	if path != "/botTOKEN/sendMessage" {
		t.Fatalf("path=%q", path)
	}
	if got["chat_id"] != "-1001234" {
		t.Fatalf("chat_id=%v", got["chat_id"])
	}
	if got["parse_mode"] != "HTML" {
		t.Fatalf("parse_mode=%v", got["parse_mode"])
	}
	text, _ := got["text"].(string)
	if !strings.Contains(text, "TEST") || !strings.Contains(text, "Upzo Test") {
		t.Fatalf("unexpected telegram text: %q", text)
	}
}
