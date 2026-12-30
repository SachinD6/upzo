package alerter

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/store"
)

// ChatRateLimiter enforces a minimum interval between messages per chat key.
type ChatRateLimiter struct {
	mu   sync.Mutex
	min  time.Duration
	next map[string]time.Time
}

// NewChatRateLimiter creates a per-chat limiter with the given minimum
// interval between sends (typically 1s for Telegram).
func NewChatRateLimiter(min time.Duration) *ChatRateLimiter {
	return &ChatRateLimiter{
		min:  min,
		next: make(map[string]time.Time),
	}
}

// Wait blocks until the chat is allowed to receive the next message or ctx is
// canceled.
func (l *ChatRateLimiter) Wait(ctx context.Context, chatID string) error {
	if l == nil || l.min <= 0 {
		return nil
	}
	now := time.Now()
	l.mu.Lock()
	allowed := l.next[chatID]
	if allowed.Before(now) {
		allowed = now
	}
	wait := allowed.Sub(now)
	l.next[chatID] = allowed.Add(l.min)
	l.mu.Unlock()

	if wait <= 0 {
		return nil
	}
	t := time.NewTimer(wait)
	defer t.Stop()
	select {
	case <-ctx.Done():
		return ctx.Err()
	case <-t.C:
		return nil
	}
}

// InlineKeyboardMarkup is a Telegram reply_markup payload.
type InlineKeyboardMarkup struct {
	InlineKeyboard [][]InlineKeyboardButton `json:"inline_keyboard"`
}

// InlineKeyboardButton is one Telegram inline button.
type InlineKeyboardButton struct {
	Text         string `json:"text"`
	CallbackData string `json:"callback_data,omitempty"`
	URL          string `json:"url,omitempty"`
}

// FormatTelegramMessage renders an HTML Telegram message and inline keyboard
// for an alert event.
func FormatTelegramMessage(ev model.AlertEvent) (string, *InlineKeyboardMarkup) {
	var b strings.Builder
	badge := eventBadge(ev.Event)
	name := ev.MonitorName
	if name == "" {
		name = ev.Title
	}
	b.WriteString("<b>")
	b.WriteString(badge)
	b.WriteString("</b>")
	if name != "" {
		b.WriteString(" · <b>")
		b.WriteString(escapeTelegramHTML(name))
		b.WriteString("</b>")
	}
	if ev.Title != "" && ev.Title != name && ev.Event != "test" {
		b.WriteString("\n")
		b.WriteString(escapeTelegramHTML(ev.Title))
	}
	if ev.MonitorTarget != "" {
		b.WriteString("\nTarget: <code>")
		b.WriteString(escapeTelegramHTML(ev.MonitorTarget))
		b.WriteString("</code>")
	}
	appendTelegramRegionSummary(&b, ev.Regions)
	if ev.ErrorMessage != "" {
		b.WriteString("\nReason: ")
		b.WriteString(escapeTelegramHTML(ev.ErrorMessage))
	}
	if ev.Event == "recovered" && ev.DurationSec > 0 {
		b.WriteString("\nDowntime: ")
		b.WriteString(formatAlerterDuration(time.Duration(ev.DurationSec) * time.Second))
	}
	if ev.Message != "" && ev.Message != ev.ErrorMessage && ev.DurationSec == 0 {
		b.WriteString("\n")
		b.WriteString(escapeTelegramHTML(ev.Message))
	}
	return b.String(), telegramDownMarkup(ev)
}

func appendTelegramRegionSummary(b *strings.Builder, regions []model.RegionState) {
	if len(regions) == 0 {
		return
	}
	failing := 0
	var failingNames []string
	maxLatency := 0
	var earliestExpiry *time.Time
	for _, rs := range regions {
		if !rs.Ok {
			failing++
			if rs.Region != "" {
				failingNames = append(failingNames, rs.Region)
			}
		}
		if rs.LatencyMs > maxLatency {
			maxLatency = rs.LatencyMs
		}
		if rs.TLSExpiry != nil && (earliestExpiry == nil || rs.TLSExpiry.Before(*earliestExpiry)) {
			t := *rs.TLSExpiry
			earliestExpiry = &t
		}
	}
	if failing > 0 {
		b.WriteString(fmt.Sprintf("\nRegions: %d/%d failing", failing, len(regions)))
		if len(failingNames) > 0 {
			b.WriteString(" (")
			b.WriteString(escapeTelegramHTML(strings.Join(failingNames, ", ")))
			b.WriteString(")")
		}
	} else {
		b.WriteString(fmt.Sprintf("\nRegions: %d/%d healthy", len(regions), len(regions)))
	}
	if maxLatency > 0 {
		b.WriteString(fmt.Sprintf("\nLatency: %dms", maxLatency))
	}
	if earliestExpiry != nil {
		b.WriteString("\nTLS expiry: ")
		b.WriteString(earliestExpiry.UTC().Format("2006-01-02"))
	}
}

func telegramDownMarkup(ev model.AlertEvent) *InlineKeyboardMarkup {
	if ev.Event != "down" {
		return nil
	}
	var row []InlineKeyboardButton
	if ev.IncidentID != nil {
		row = append(row, InlineKeyboardButton{
			Text:         "Acknowledge",
			CallbackData: "ack:" + ev.IncidentID.String(),
		})
	}
	if ev.MonitorID != nil {
		row = append(row, InlineKeyboardButton{
			Text:         "Mute 1h",
			CallbackData: "mute:" + ev.MonitorID.String(),
		})
	}
	var keyboard [][]InlineKeyboardButton
	if len(row) > 0 {
		keyboard = append(keyboard, row)
	}
	if ev.IncidentID != nil {
		keyboard = append(keyboard, incidentUpdateButtons(ev.IncidentID.String()))
	}
	if len(keyboard) == 0 {
		return nil
	}
	return &InlineKeyboardMarkup{InlineKeyboard: keyboard}
}

func incidentUpdateButtons(incidentID string) []InlineKeyboardButton {
	return []InlineKeyboardButton{
		{Text: "Investigating", CallbackData: "upd:" + incidentID + ":investigating"},
		{Text: "Identified", CallbackData: "upd:" + incidentID + ":identified"},
		{Text: "Monitoring", CallbackData: "upd:" + incidentID + ":monitoring"},
	}
}

func eventBadge(event string) string {
	switch event {
	case "down":
		return "🔴 DOWN"
	case "recovered":
		return "🟢 RECOVERED"
	case "degraded":
		return "🟠 DEGRADED"
	case "tls_expiring":
		return "🟡 TLS EXPIRING"
	case "domain_expiring":
		return "🟡 DOMAIN EXPIRING"
	case "test":
		return "🔵 TEST"
	default:
		if event == "" {
			return "⚪ ALERT"
		}
		return "⚪ " + strings.ToUpper(event)
	}
}

func escapeTelegramHTML(s string) string {
	replacer := strings.NewReplacer("&", "&amp;", "<", "&lt;", ">", "&gt;")
	return replacer.Replace(s)
}

func formatAlerterDuration(d time.Duration) string {
	if d < 0 {
		d = 0
	}
	if d < time.Minute {
		return fmt.Sprintf("%ds", int(d.Seconds()))
	}
	if d < time.Hour {
		return fmt.Sprintf("%dm%02ds", int(d.Minutes()), int(d.Seconds())%60)
	}
	if d < 24*time.Hour {
		return fmt.Sprintf("%dh%02dm", int(d.Hours()), int(d.Minutes())%60)
	}
	return fmt.Sprintf("%dd%02dh", int(d.Hours())/24, int(d.Hours())%24)
}

func (a *Alerter) sendTelegram(ctx context.Context, raw json.RawMessage, ev model.AlertEvent) error {
	m := decodeConfig(raw)
	token := cfgString(m, "bot_token", "token")
	if token == "" {
		return errors.New("telegram: missing bot_token")
	}
	chatID := cfgString(m, "chat_id", "chat")
	if chatID == "" {
		return errors.New("telegram: missing chat_id")
	}
	base := cfgString(m, "api_base")
	if base == "" {
		base = a.TelegramBaseURL
	}
	if base == "" {
		base = "https://api.telegram.org"
	}
	if a.TelegramLimiter != nil {
		if err := a.TelegramLimiter.Wait(ctx, chatID); err != nil {
			return err
		}
	}
	text, markup := FormatTelegramMessage(ev)
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"parse_mode":               "HTML",
		"disable_web_page_preview": true,
	}
	if markup != nil {
		payload["reply_markup"] = markup
	}
	_, err := telegramAPI(ctx, a.HTTPClient, base, token, "sendMessage", payload)
	return err
}

type telegramAPIResponse struct {
	OK          bool            `json:"ok"`
	Result      json.RawMessage `json:"result"`
	Description string          `json:"description"`
}

func telegramAPI(ctx context.Context, client *http.Client, baseURL, token, method string, payload any) (json.RawMessage, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	if client == nil {
		client = &http.Client{Timeout: 20 * time.Second}
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return nil, err
	}
	url := strings.TrimRight(baseURL, "/") + "/bot" + token + "/" + method
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return nil, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return nil, err
	}
	defer resp.Body.Close()
	respBody, _ := io.ReadAll(io.LimitReader(resp.Body, 128*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return nil, fmt.Errorf("telegram %s: http %d: %s", method, resp.StatusCode, truncate(string(respBody), 300))
	}
	var parsed telegramAPIResponse
	if err := json.Unmarshal(respBody, &parsed); err != nil {
		return nil, fmt.Errorf("telegram %s: decode response: %w", method, err)
	}
	if !parsed.OK {
		return nil, fmt.Errorf("telegram %s: %s", method, truncate(parsed.Description, 300))
	}
	return parsed.Result, nil
}

// TelegramPoller long-polls Telegram getUpdates and handles inline button
// callbacks (ack/mute/upd) without requiring any public HTTPS endpoint.
type TelegramPoller struct {
	Pool             *pgxpool.Pool
	BotToken         string
	BaseURL          string
	AppBaseURL       string
	HTTPClient       *http.Client
	Logger           *slog.Logger
	AllowedChatIDs   map[int64]bool
	OnIncidentUpdate func(model.Incident)

	notifyWG sync.WaitGroup
}

// NewTelegramPoller creates a callback poller for the given bot token.
func NewTelegramPoller(pool *pgxpool.Pool, botToken string) *TelegramPoller {
	return &TelegramPoller{
		Pool:       pool,
		BotToken:   botToken,
		BaseURL:    "https://api.telegram.org",
		HTTPClient: &http.Client{Timeout: 40 * time.Second},
		Logger:     slog.Default(),
	}
}

type telegramUpdate struct {
	UpdateID      int64                  `json:"update_id"`
	CallbackQuery *telegramCallbackQuery `json:"callback_query"`
}

type telegramCallbackQuery struct {
	ID      string           `json:"id"`
	From    *telegramUser    `json:"from"`
	Data    string           `json:"data"`
	Message *telegramMessage `json:"message"`
}

type telegramUser struct {
	ID       int64  `json:"id"`
	Username string `json:"username"`
}

type telegramMessage struct {
	MessageID int    `json:"message_id"`
	Text      string `json:"text"`
	Chat      struct {
		ID int64 `json:"id"`
	} `json:"chat"`
}

// Run long-polls getUpdates until ctx is canceled.
func (p *TelegramPoller) Run(ctx context.Context) error {
	if p.BotToken == "" {
		return errors.New("telegram poller: empty bot token")
	}
	if ctx == nil {
		ctx = context.Background()
	}
	log := p.Logger
	if log == nil {
		log = slog.Default()
	}
	base := p.BaseURL
	if base == "" {
		base = "https://api.telegram.org"
	}
	client := p.HTTPClient
	if client == nil {
		client = &http.Client{Timeout: 40 * time.Second}
	}
	var offset int64
	log.Info("telegram poller started")
	for {
		if ctx.Err() != nil {
			p.notifyWG.Wait()
			log.Info("telegram poller stopped")
			return nil
		}
		res, err := telegramAPI(ctx, client, base, p.BotToken, "getUpdates", map[string]any{
			"offset":          offset,
			"timeout":         25,
			"allowed_updates": []string{"callback_query"},
		})
		if err != nil {
			if ctx.Err() != nil {
				p.notifyWG.Wait()
				log.Info("telegram poller stopped")
				return nil
			}
			log.Warn("telegram getUpdates failed", "err", err)
			pollSleep(ctx, 2*time.Second)
			continue
		}
		var updates []telegramUpdate
		if err := json.Unmarshal(res, &updates); err != nil {
			log.Warn("telegram updates decode failed", "err", err)
			pollSleep(ctx, 2*time.Second)
			continue
		}
		for _, up := range updates {
			if up.UpdateID >= offset {
				offset = up.UpdateID + 1
			}
			if up.CallbackQuery == nil {
				continue
			}
			if err := p.handleCallback(ctx, client, base, up.CallbackQuery); err != nil {
				log.Warn("telegram callback failed", "err", err)
			}
		}
	}
}

func pollSleep(ctx context.Context, d time.Duration) {
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}

func (p *TelegramPoller) isChatAuthorized(ctx context.Context, chatID int64) (bool, error) {
	if len(p.AllowedChatIDs) > 0 {
		return p.AllowedChatIDs[chatID], nil
	}
	if p.Pool == nil {
		return true, nil
	}
	// Verify that chatID matches an enabled Telegram channel configured for this bot token.
	rows, err := p.Pool.Query(ctx, `
		SELECT config FROM notification_channels
		WHERE type = 'telegram' AND enabled = true`)
	if err != nil {
		return false, err
	}
	defer rows.Close()
	wantChat := fmt.Sprintf("%d", chatID)
	for rows.Next() {
		var raw json.RawMessage
		if err := rows.Scan(&raw); err != nil {
			return false, err
		}
		m := decodeConfig(raw)
		if cfgString(m, "bot_token", "token") != p.BotToken {
			continue
		}
		if strings.TrimSpace(cfgString(m, "chat_id", "chat")) == wantChat {
			return true, nil
		}
	}
	return false, rows.Err()
}

func (p *TelegramPoller) handleCallback(ctx context.Context, client *http.Client, base string, cq *telegramCallbackQuery) error {
	base = strings.TrimRight(base, "/")
	answer := func(text string) error {
		_, err := telegramAPI(ctx, client, base, p.BotToken, "answerCallbackQuery", map[string]any{
			"callback_query_id": cq.ID,
			"text":              text,
		})
		return err
	}
	if cq.Message == nil {
		_ = answer("Unauthorized")
		return errors.New("telegram callback missing message context")
	}
	ok, err := p.isChatAuthorized(ctx, cq.Message.Chat.ID)
	if err != nil {
		_ = answer("Authorization check failed")
		return fmt.Errorf("telegram callback auth: %w", err)
	}
	if !ok {
		_ = answer("Unauthorized chat")
		return fmt.Errorf("telegram callback rejected from unauthorized chat %d", cq.Message.Chat.ID)
	}
	switch {
	case strings.HasPrefix(cq.Data, "ack:"):
		idText := strings.TrimPrefix(cq.Data, "ack:")
		id, err := uuid.Parse(idText)
		if err != nil {
			_ = answer("Invalid incident")
			return fmt.Errorf("ack callback: %w", err)
		}
		if p.Pool != nil {
			if _, err := p.Pool.Exec(ctx, `
				UPDATE incidents
				SET acknowledged_at = COALESCE(acknowledged_at, now()), acknowledged_by = 'telegram', updated_at = now()
				WHERE id = $1`, id); err != nil {
				_ = answer("Failed to acknowledge")
				return fmt.Errorf("ack incident: %w", err)
			}
		}
		_ = answer("✅ Acknowledged")
		if cq.Message != nil {
			newText := escapeTelegramHTML(cq.Message.Text) + "\n\n✅ <i>Acknowledged via Telegram</i>"
			payload := map[string]any{
				"chat_id":                  cq.Message.Chat.ID,
				"message_id":               cq.Message.MessageID,
				"text":                     newText,
				"parse_mode":               "HTML",
				"disable_web_page_preview": true,
				"reply_markup": InlineKeyboardMarkup{InlineKeyboard: [][]InlineKeyboardButton{
					incidentUpdateButtons(id.String()),
				}},
			}
			if _, err := telegramAPI(ctx, client, base, p.BotToken, "editMessageText", payload); err != nil {
				return fmt.Errorf("edit acknowledged message: %w", err)
			}
		}
		return nil

	case strings.HasPrefix(cq.Data, "upd:"):
		return p.handleIncidentUpdateCallback(ctx, cq, answer)

	case strings.HasPrefix(cq.Data, "mute:"):
		idText := strings.TrimPrefix(cq.Data, "mute:")
		id, err := uuid.Parse(idText)
		if err != nil {
			_ = answer("Invalid monitor")
			return fmt.Errorf("mute callback: %w", err)
		}
		if p.Pool != nil {
			if err := p.muteMonitor(ctx, id.String(), time.Hour); err != nil {
				_ = answer("Failed to mute")
				return fmt.Errorf("mute monitor: %w", err)
			}
		}
		return answer("🔕 Muted for 1 hour")

	default:
		return answer("Unknown action")
	}
}

func incidentUpdateMessage(status model.IncidentStatus) string {
	switch status {
	case model.IncidentInvestigating:
		return "We are investigating this incident."
	case model.IncidentIdentified:
		return "The cause of this incident has been identified."
	case model.IncidentMonitoring:
		return "A fix is in place and we are monitoring recovery."
	default:
		return "Incident status updated."
	}
}

func (p *TelegramPoller) handleIncidentUpdateCallback(ctx context.Context, cq *telegramCallbackQuery, answer func(string) error) error {
	parts := strings.Split(cq.Data, ":")
	if len(parts) != 3 {
		_ = answer("Invalid update")
		return fmt.Errorf("upd callback: bad data %q", cq.Data)
	}
	id, err := uuid.Parse(parts[1])
	if err != nil {
		_ = answer("Invalid incident")
		return fmt.Errorf("upd callback: %w", err)
	}
	status := model.IncidentStatus(parts[2])
	switch status {
	case model.IncidentInvestigating, model.IncidentIdentified, model.IncidentMonitoring:
	default:
		_ = answer("Invalid status")
		return fmt.Errorf("upd callback: invalid status %q", parts[2])
	}
	if p.Pool == nil {
		return answer("Posted " + string(status))
	}
	st := store.New(p.Pool)
	current, err := st.GetIncident(ctx, id)
	if err != nil {
		_ = answer("Incident not found")
		return fmt.Errorf("upd incident lookup: %w", err)
	}
	if current.Status == model.IncidentResolved {
		return answer("Incident already resolved")
	}
	msg := incidentUpdateMessage(status)
	inc, err := st.AddIncidentUpdate(ctx, id, status, msg, "telegram")
	if err != nil {
		_ = answer("Failed to post update")
		return fmt.Errorf("upd incident: %w", err)
	}
	if p.OnIncidentUpdate != nil {
		p.OnIncidentUpdate(inc)
	}
	ansErr := answer("Posted " + string(status) + " update")
	if inc.Public {
		ids := []uuid.UUID{}
		if inc.MonitorID != nil {
			ids = append(ids, *inc.MonitorID)
		}
		notif := SubscriberNotification{
			Event:      "incident.updated",
			IncidentID: inc.ID.String(),
			MonitorID:  uuidPtrString(inc.MonitorID),
			Title:      inc.Title,
			Summary:    inc.Summary,
			Status:     string(inc.Status),
			Severity:   string(inc.Severity),
			Message:    msg,
			OccurredAt: time.Now().UTC(),
		}
		p.notifyWG.Add(1)
		go func() {
			defer p.notifyWG.Done()
			nCtx, cancel := context.WithTimeout(ctx, 30*time.Second)
			defer cancel()
			NotifyStatusSubscribers(nCtx, p.Pool, p.AppBaseURL, ids, notif)
		}()
	}
	return ansErr
}

func uuidPtrString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func (p *TelegramPoller) muteMonitor(ctx context.Context, monitorID string, dur time.Duration) error {
	tx, err := p.Pool.Begin(ctx)
	if err != nil {
		return err
	}
	defer func() { _ = tx.Rollback(ctx) }()

	// Ensure row exists so SELECT ... FOR UPDATE serializes concurrent mute writes.
	if _, err := tx.Exec(ctx, `
		INSERT INTO settings (key, value, updated_at)
		VALUES ('monitor_mutes', '{}'::jsonb, now())
		ON CONFLICT (key) DO NOTHING`); err != nil {
		return err
	}
	mutes := map[string]string{}
	var raw []byte
	if err := tx.QueryRow(ctx, `SELECT value FROM settings WHERE key = 'monitor_mutes' FOR UPDATE`).Scan(&raw); err != nil {
		return err
	}
	if len(strings.TrimSpace(string(raw))) > 0 {
		if err := json.Unmarshal(raw, &mutes); err != nil {
			return fmt.Errorf("parse monitor_mutes: %w", err)
		}
		if mutes == nil {
			mutes = map[string]string{}
		}
	}
	mutes[monitorID] = time.Now().UTC().Add(dur).Format(time.RFC3339)
	val, err := json.Marshal(mutes)
	if err != nil {
		return err
	}
	if _, err := tx.Exec(ctx, `
		UPDATE settings SET value = $1, updated_at = now() WHERE key = 'monitor_mutes'`, val); err != nil {
		return err
	}
	return tx.Commit(ctx)
}
