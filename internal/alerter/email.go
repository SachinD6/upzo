package alerter

import (
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"net/smtp"
	"os"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

func sendEmail(ctx context.Context, raw json.RawMessage, ev model.AlertEvent) error {
	if ctx == nil {
		ctx = context.Background()
	}
	m := decodeConfig(raw)
	host := cfgString(m, "host", "smtp_host")
	if host == "" {
		host = envFirst("UPZO_SMTP_HOST", "SMTP_HOST")
	}
	if host == "" {
		return errors.New("email: missing SMTP host")
	}
	port := cfgString(m, "port", "smtp_port")
	if port == "" {
		port = envFirst("UPZO_SMTP_PORT", "SMTP_PORT")
	}
	if port == "" {
		port = "587"
	}
	username := cfgString(m, "username", "user")
	if username == "" {
		username = envFirst("UPZO_SMTP_USERNAME", "UPZO_SMTP_USER", "SMTP_USER", "SMTP_USERNAME")
	}
	password := cfgString(m, "password", "pass")
	if password == "" {
		password = envFirst("UPZO_SMTP_PASSWORD", "UPZO_SMTP_PASS", "SMTP_PASS", "SMTP_PASSWORD")
	}
	from := cfgString(m, "from", "from_address")
	if from == "" {
		from = envFirst("UPZO_SMTP_FROM", "SMTP_FROM")
	}
	if from == "" {
		from = username
	}
	if from == "" {
		return errors.New("email: missing sender address")
	}
	to := cfgStrings(m, "to", "recipients")
	if len(to) == 0 {
		if envTo := envFirst("UPZO_SMTP_TO", "SMTP_TO"); envTo != "" {
			for _, part := range strings.Split(envTo, ",") {
				if p := strings.TrimSpace(part); p != "" {
					to = append(to, p)
				}
			}
		}
	}
	if len(to) == 0 {
		return errMissingEmailRecipients
	}

	addr := net.JoinHostPort(host, port)
	implicitTLS := port == "465" ||
		strings.EqualFold(cfgString(m, "tls_mode"), "implicit") ||
		strings.EqualFold(cfgString(m, "tls"), "ssl")
	disableStartTLS := strings.EqualFold(cfgString(m, "starttls"), "false")

	deadline := time.Now().Add(30 * time.Second)
	if d, ok := ctx.Deadline(); ok && d.Before(deadline) {
		deadline = d
	}
	dialer := &net.Dialer{Timeout: 10 * time.Second, Deadline: deadline}
	tlsCfg := &tls.Config{ServerName: host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	var err error
	if implicitTLS {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return fmt.Errorf("email: dial %s: %w", addr, err)
	}
	_ = conn.SetDeadline(deadline)

	c, err := smtp.NewClient(conn, host)
	if err != nil {
		_ = conn.Close()
		return fmt.Errorf("email: smtp client: %w", err)
	}
	defer c.Close()

	if !implicitTLS && !disableStartTLS {
		if ok, _ := c.Extension("STARTTLS"); ok {
			if err := c.StartTLS(tlsCfg); err != nil {
				return fmt.Errorf("email: starttls: %w", err)
			}
		} else if username != "" {
			return errors.New("email: server does not support STARTTLS")
		}
	}
	if username != "" {
		auth := smtp.PlainAuth("", username, password, host)
		if err := c.Auth(auth); err != nil {
			return fmt.Errorf("email: auth: %w", err)
		}
	}
	if err := c.Mail(sanitizeHeader(from)); err != nil {
		return fmt.Errorf("email: MAIL FROM: %w", err)
	}
	for _, rcpt := range to {
		if err := c.Rcpt(sanitizeHeader(rcpt)); err != nil {
			return fmt.Errorf("email: RCPT TO: %w", err)
		}
	}
	w, err := c.Data()
	if err != nil {
		return fmt.Errorf("email: DATA: %w", err)
	}
	subject := ev.Title
	if subject == "" {
		subject = fmt.Sprintf("Upzo %s alert: %s", strings.ToUpper(ev.Event), nonEmpty(ev.MonitorName, "monitor"))
	}
	msg := buildEmailMessage(from, to, "[Upzo] "+subject, buildEmailBody(ev))
	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return fmt.Errorf("email: write body: %w", err)
	}
	if err := w.Close(); err != nil {
		return fmt.Errorf("email: close data: %w", err)
	}
	_ = c.Quit()
	return nil
}

func envFirst(keys ...string) string {
	for _, key := range keys {
		if v := strings.TrimSpace(os.Getenv(key)); v != "" {
			return v
		}
	}
	return ""
}

func sanitizeHeader(s string) string {
	s = strings.ReplaceAll(s, "\r", "")
	s = strings.ReplaceAll(s, "\n", "")
	return s
}

func buildEmailMessage(from string, to []string, subject, body string) string {
	var b strings.Builder
	b.WriteString("From: " + sanitizeHeader(from) + "\r\n")
	b.WriteString("To: " + sanitizeHeader(strings.Join(to, ", ")) + "\r\n")
	b.WriteString("Subject: " + sanitizeHeader(subject) + "\r\n")
	b.WriteString("Date: " + time.Now().UTC().Format(time.RFC1123Z) + "\r\n")
	b.WriteString("MIME-Version: 1.0\r\n")
	b.WriteString("Content-Type: text/plain; charset=UTF-8\r\n")
	b.WriteString("Content-Transfer-Encoding: 8bit\r\n\r\n")
	body = strings.ReplaceAll(body, "\n", "\r\n")
	b.WriteString(body)
	if !strings.HasSuffix(body, "\r\n") {
		b.WriteString("\r\n")
	}
	return b.String()
}

func buildEmailBody(ev model.AlertEvent) string {
	var b strings.Builder
	b.WriteString(fmt.Sprintf("Event: %s\n", strings.ToUpper(ev.Event)))
	if ev.Title != "" {
		b.WriteString("Title: " + ev.Title + "\n")
	}
	if ev.MonitorName != "" {
		b.WriteString("Monitor: " + ev.MonitorName + "\n")
	}
	if ev.MonitorTarget != "" {
		b.WriteString("Target: " + ev.MonitorTarget + "\n")
	}
	if ev.ErrorMessage != "" {
		b.WriteString("Reason: " + ev.ErrorMessage + "\n")
	}
	if ev.Event == "recovered" && ev.DurationSec > 0 {
		b.WriteString("Downtime: " + formatAlerterDuration(time.Duration(ev.DurationSec)*time.Second) + "\n")
	}
	if len(ev.Regions) > 0 {
		b.WriteString("\nRegions:\n")
		for _, rs := range ev.Regions {
			state := "up"
			if !rs.Ok {
				state = "down"
			}
			line := fmt.Sprintf("  - %s: %s (%dms)", rs.Region, state, rs.LatencyMs)
			if rs.ErrorMessage != "" {
				line += " " + rs.ErrorMessage
			}
			b.WriteString(line + "\n")
		}
	}
	if ev.Message != "" && ev.Message != ev.ErrorMessage {
		b.WriteString("\n" + ev.Message + "\n")
	}
	b.WriteString("\n--\nSent by Upzo\n")
	return b.String()
}
