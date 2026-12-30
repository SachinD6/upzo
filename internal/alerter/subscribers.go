package alerter

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/store"
)

// SubscriberNotification describes a status update delivered to subscribers of
// public status pages that include the affected monitors.
type SubscriberNotification struct {
	Event      string
	IncidentID string
	MonitorID  string
	Title      string
	Summary    string
	Status     string
	Severity   string
	Message    string
	OccurredAt time.Time
}

func allowPrivateSubscribers() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("UPZO_ALLOW_PRIVATE_SUBSCRIBERS"))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func allowPrivateWebhooks() bool {
	switch strings.ToLower(strings.TrimSpace(os.Getenv("UPZO_ALLOW_PRIVATE_WEBHOOKS"))) {
	case "1", "true", "yes":
		return true
	default:
		return false
	}
}

func isPublicIP(ip net.IP) bool {
	if ip == nil {
		return false
	}
	if ip.IsLoopback() || ip.IsPrivate() || ip.IsLinkLocalUnicast() ||
		ip.IsLinkLocalMulticast() || ip.IsInterfaceLocalMulticast() ||
		ip.IsMulticast() || ip.IsUnspecified() {
		return false
	}
	if v4 := ip.To4(); v4 != nil {
		// Carrier-grade NAT and 0.0.0.0/8 are not publicly reachable targets.
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return false
		}
		if v4[0] == 0 {
			return false
		}
	}
	return true
}

func safeHTTPClient(allowPrivate bool, timeout time.Duration, errLabel string) *http.Client {
	dialer := &net.Dialer{
		Timeout:   10 * time.Second,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			if allowPrivate {
				return nil
			}
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("%s: invalid address %q", errLabel, address)
			}
			if !isPublicIP(net.ParseIP(host)) {
				return fmt.Errorf("%s target resolves to a non-public address", errLabel)
			}
			return nil
		},
	}
	return &http.Client{
		Timeout: timeout,
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			TLSHandshakeTimeout:   8 * time.Second,
			ResponseHeaderTimeout: 10 * time.Second,
			IdleConnTimeout:       30 * time.Second,
		},
		CheckRedirect: func(*http.Request, []*http.Request) error {
			return http.ErrUseLastResponse
		},
	}
}

func safeWebhookClient() *http.Client {
	return safeHTTPClient(allowPrivateSubscribers(), 12*time.Second, "subscriber webhook")
}

func safeAlertHTTPClient() *http.Client {
	return safeHTTPClient(allowPrivateWebhooks(), 20*time.Second, "alert channel")
}

func postSubscriberWebhook(ctx context.Context, target string, payload any, event string) error {
	raw, err := json.Marshal(payload)
	if err != nil {
		return fmt.Errorf("subscriber webhook: marshal payload: %w", err)
	}
	if ctx == nil {
		ctx = context.Background()
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, target, bytes.NewReader(raw))
	if err != nil {
		return fmt.Errorf("subscriber webhook: build request: %w", err)
	}
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("User-Agent", "Upzo-Subscriber/1.0")
	if event != "" {
		req.Header.Set("X-Upzo-Event", event)
	}
	resp, err := safeWebhookClient().Do(req)
	if err != nil {
		return fmt.Errorf("subscriber webhook: send: %w", err)
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 2048))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("subscriber webhook: http %d: %s", resp.StatusCode, strings.TrimSpace(truncate(string(respBody), 200)))
	}
	return nil
}

// VerifyWebhookSubscriber sends a verification challenge to a webhook endpoint.
// A 2xx response confirms that the endpoint is reachable and controlled by the
// subscriber.
func VerifyWebhookSubscriber(ctx context.Context, target, confirmURL, pageURL string) error {
	return postSubscriberWebhook(ctx, target, map[string]any{
		"event":       "upzo.subscription.verification",
		"confirm_url": confirmURL,
		"page_url":    pageURL,
		"message":     "Respond with a 2xx status to confirm this Upzo status page subscription.",
		"sent_at":     time.Now().UTC().Format(time.RFC3339),
	}, "upzo.subscription.verification")
}

func sendSubscriberEmail(ctx context.Context, target, subject, body string) error {
	cfg, err := json.Marshal(map[string]any{"to": []string{target}})
	if err != nil {
		return err
	}
	ev := model.AlertEvent{
		Event:   "status_update",
		Title:   subject,
		Message: body,
	}
	return sendEmail(ctx, cfg, ev)
}

// SendEmailConfirmation asks an email subscriber to confirm the subscription.
func SendEmailConfirmation(ctx context.Context, target, pageTitle, confirmURL, unsubscribeURL string) error {
	subject := fmt.Sprintf("Confirm subscription to %s", pageTitle)
	body := fmt.Sprintf(
		"Confirm your subscription to %s status updates by opening this link:\n\n%s\n\n"+
			"If you did not request this, ignore this message or unsubscribe:\n%s",
		pageTitle, confirmURL, unsubscribeURL,
	)
	return sendSubscriberEmail(ctx, target, subject, body)
}

func pageURLFor(baseURL, slug string) string {
	baseURL = strings.TrimRight(strings.TrimSpace(baseURL), "/")
	path := "/status/" + slug
	if baseURL == "" {
		return path
	}
	return baseURL + path
}

func deliverSubscriberNotification(ctx context.Context, target store.StatusSubscriberTarget, baseURL string, n SubscriberNotification) error {
	pageURL := pageURLFor(baseURL, target.PageSlug)
	unsubscribeURL := "/api/v1/public/status/unsubscribe?token=" + target.Token
	if base := strings.TrimRight(strings.TrimSpace(baseURL), "/"); base != "" {
		unsubscribeURL = base + unsubscribeURL
	}
	occurred := n.OccurredAt
	if occurred.IsZero() {
		occurred = time.Now().UTC()
	}
	switch target.Type {
	case "webhook":
		payload := map[string]any{
			"event":           n.Event,
			"incident_id":     n.IncidentID,
			"monitor_id":      n.MonitorID,
			"title":           n.Title,
			"summary":         n.Summary,
			"status":          n.Status,
			"severity":        n.Severity,
			"message":         n.Message,
			"occurred_at":     occurred.UTC().Format(time.RFC3339),
			"page":            map[string]any{"slug": target.PageSlug, "title": target.PageTitle, "url": pageURL},
			"unsubscribe_url": unsubscribeURL,
		}
		return postSubscriberWebhook(ctx, target.Target, payload, n.Event)
	case "email":
		subject := fmt.Sprintf("[%s] %s", target.PageTitle, n.Title)
		var b strings.Builder
		fmt.Fprintf(&b, "%s\n\n", n.Title)
		if n.Status != "" {
			fmt.Fprintf(&b, "Status: %s\n", strings.ToUpper(n.Status))
		}
		if n.Severity != "" {
			fmt.Fprintf(&b, "Severity: %s\n", strings.ToUpper(n.Severity))
		}
		if n.Summary != "" {
			fmt.Fprintf(&b, "\n%s\n", n.Summary)
		}
		if n.Message != "" && n.Message != n.Summary {
			fmt.Fprintf(&b, "\n%s\n", n.Message)
		}
		fmt.Fprintf(&b, "\nView status page: %s\nUnsubscribe: %s\n", pageURL, unsubscribeURL)
		return sendSubscriberEmail(ctx, target.Target, subject, b.String())
	default:
		return fmt.Errorf("unsupported subscriber type %q", target.Type)
	}
}

// NotifyStatusSubscribers delivers a status update to every verified subscriber
// on public status pages that include any of monitorIDs (or all pages when
// monitorIDs is empty). Delivery failures are logged and do not affect alerts.
func NotifyStatusSubscribers(ctx context.Context, pool *pgxpool.Pool, baseURL string, monitorIDs []uuid.UUID, n SubscriberNotification) {
	if pool == nil {
		return
	}
	targets, err := store.New(pool).ListVerifiedSubscribers(ctx, monitorIDs)
	if err != nil {
		slog.Warn("subscriber lookup failed", "err", err)
		return
	}
	if len(targets) == 0 {
		return
	}
	sem := make(chan struct{}, 8)
	var wg sync.WaitGroup
	for _, target := range targets {
		wg.Add(1)
		go func(t store.StatusSubscriberTarget) {
			defer wg.Done()
			select {
			case sem <- struct{}{}:
			case <-ctx.Done():
				return
			}
			defer func() { <-sem }()
			dctx, cancel := context.WithTimeout(ctx, 15*time.Second)
			defer cancel()
			if err := deliverSubscriberNotification(dctx, t, baseURL, n); err != nil {
				slog.Warn("subscriber notification failed", "type", t.Type, "page", t.PageSlug, "event", n.Event, "err", err)
			}
		}(target)
	}
	wg.Wait()
}
