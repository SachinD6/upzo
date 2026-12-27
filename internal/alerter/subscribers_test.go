package alerter

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/SachinD6/upzo/internal/store"
)

func TestWebhookVerificationBlocksPrivateTargetsByDefault(t *testing.T) {
	t.Setenv("UPZO_ALLOW_PRIVATE_SUBSCRIBERS", "")
	hit := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		hit = true
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := VerifyWebhookSubscriber(context.Background(), srv.URL, "https://example.com/confirm", "https://example.com/status/x"); err == nil {
		t.Fatal("expected private webhook target to be rejected")
	}
	if hit {
		t.Fatal("private target should not receive a request when blocked")
	}
}

func TestWebhookVerificationAndDelivery(t *testing.T) {
	t.Setenv("UPZO_ALLOW_PRIVATE_SUBSCRIBERS", "true")
	var received []map[string]any
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var payload map[string]any
		if err := json.NewDecoder(r.Body).Decode(&payload); err != nil {
			t.Errorf("decode webhook payload: %v", err)
		}
		received = append(received, map[string]any{
			"event":  r.Header.Get("X-Upzo-Event"),
			"body":   payload,
			"method": r.Method,
		})
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	if err := VerifyWebhookSubscriber(context.Background(), srv.URL, "https://example.com/confirm", "https://example.com/status/x"); err != nil {
		t.Fatalf("verification failed: %v", err)
	}
	target := store.StatusSubscriberTarget{
		Type:      "webhook",
		Target:    srv.URL,
		Token:     "tok123",
		PageSlug:  "acme",
		PageTitle: "Acme Status",
	}
	err := deliverSubscriberNotification(context.Background(), target, "https://status.example.com", SubscriberNotification{
		Event:      "incident.opened",
		IncidentID: "inc-1",
		MonitorID:  "mon-1",
		Title:      "API is down",
		Summary:    "Connection refused",
		Status:     "investigating",
		Severity:   "major",
	})
	if err != nil {
		t.Fatalf("delivery failed: %v", err)
	}
	if len(received) != 2 {
		t.Fatalf("expected 2 webhook requests, got %d", len(received))
	}
	body := received[1]["body"].(map[string]any)
	if body["event"] != "incident.opened" || body["title"] != "API is down" {
		t.Fatalf("unexpected notification payload: %+v", body)
	}
	page := body["page"].(map[string]any)
	if page["slug"] != "acme" || !strings.HasSuffix(page["url"].(string), "/status/acme") {
		t.Fatalf("unexpected page payload: %+v", page)
	}
	unsub, _ := body["unsubscribe_url"].(string)
	if !strings.Contains(unsub, "token=tok123") {
		t.Fatalf("missing unsubscribe token in payload: %q", unsub)
	}
}

func TestIsPublicIP(t *testing.T) {
	cases := map[string]bool{
		"127.0.0.1":    false,
		"10.0.0.5":     false,
		"192.168.1.10": false,
		"172.16.0.4":   false,
		"100.64.0.1":   false,
		"169.254.1.1":  false,
		"8.8.8.8":      true,
		"1.1.1.1":      true,
		"::1":          false,
		"fc00::1":      false,
		"2606:4700::1": true,
	}
	for raw, want := range cases {
		ip := net.ParseIP(raw)
		if got := isPublicIP(ip); got != want {
			t.Errorf("isPublicIP(%s)=%v want %v", raw, got, want)
		}
	}
}
