package probe

import (
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

// rdapBaseURL is a package variable so tests can point it at an httptest server.
var rdapBaseURL = "https://rdap.org/domain/"

type rdapDomain struct {
	Events []rdapEvent `json:"events"`
}

type rdapEvent struct {
	Action string `json:"eventAction"`
	Date   string `json:"eventDate"`
}

func parseRDAPExpiry(body []byte) (time.Time, error) {
	var doc rdapDomain
	if err := json.Unmarshal(body, &doc); err != nil {
		return time.Time{}, fmt.Errorf("decode rdap response: %w", err)
	}
	for _, ev := range doc.Events {
		if !strings.Contains(strings.ToLower(strings.TrimSpace(ev.Action)), "expir") {
			continue
		}
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(ev.Date))
		if err != nil {
			continue
		}
		return t.UTC(), nil
	}
	return time.Time{}, fmt.Errorf("rdap response has no expiration event")
}

func (r *Runner) runDomain(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	domain := normalizeDomainTarget(task.Target)
	start := time.Now()
	expiry, err := fetchRDAPExpiry(reqCtx, domain)
	res.LatencyMs = durationMs(time.Since(start))
	if err != nil {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("domain %s: %v", domain, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	res.TLSExpiry = &expiry

	warnDays := task.TLSWarnDays
	if warnDays <= 0 {
		warnDays = 14
	}
	meta := failureMeta{TLSExpiry: &expiry}
	now := time.Now()
	if now.After(expiry) {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("domain %s expired %s ago", domain, now.Sub(expiry).Round(time.Hour))
		meta.Error = res.ErrorMessage
		res.Meta = failureMetaJSON(meta)
		return
	}
	daysRemaining := expiry.Sub(now).Hours() / 24
	if daysRemaining < float64(warnDays) {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("domain %s expires in %.1f days (warn threshold %d days)", domain, daysRemaining, warnDays)
		meta.Error = res.ErrorMessage
		res.Meta = failureMetaJSON(meta)
		return
	}
	res.Ok = true
	res.ErrorMessage = ""
	res.Meta = nil
}

func fetchRDAPExpiry(ctx context.Context, domain string) (time.Time, error) {
	endpoint := rdapBaseURL + url.PathEscape(normalizeDomainTarget(domain))
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("rdap request: %w", err)
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "upzo-domain-monitor")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return time.Time{}, fmt.Errorf("rdap lookup: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return time.Time{}, fmt.Errorf("rdap lookup http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return time.Time{}, fmt.Errorf("read rdap response: %w", err)
	}
	return parseRDAPExpiry(body)
}

func normalizeDomainTarget(raw string) string {
	d := stripScheme(strings.TrimSpace(raw))
	return strings.TrimSuffix(strings.ToLower(d), ".")
}
