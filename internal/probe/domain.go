package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"syscall"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

const (
	defaultRDAPBaseURL         = "https://rdap.org/domain/"
	defaultRDAPCacheTTL        = time.Hour
	defaultRDAPCacheMaxEntries = 4096
	maxRDAPRedirects           = 5
)

type rdapDomain struct {
	Events []rdapEvent `json:"events"`
}

type rdapEvent struct {
	Action string `json:"eventAction"`
	Date   string `json:"eventDate"`
}

type rdapCacheEntry struct {
	expiry    time.Time
	expiresAt time.Time
}

type rdapTTLCache struct {
	mu         sync.Mutex
	ttl        time.Duration
	maxEntries int
	entries    map[string]rdapCacheEntry
}

func newRDAPTTLCache(ttl time.Duration, maxEntries int) *rdapTTLCache {
	if ttl <= 0 {
		ttl = defaultRDAPCacheTTL
	}
	if maxEntries <= 0 {
		maxEntries = defaultRDAPCacheMaxEntries
	}
	return &rdapTTLCache{
		ttl:        ttl,
		maxEntries: maxEntries,
		entries:    make(map[string]rdapCacheEntry),
	}
}

func (c *rdapTTLCache) get(domain string, now time.Time) (time.Time, bool) {
	if c == nil {
		return time.Time{}, false
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	entry, ok := c.entries[domain]
	if !ok {
		return time.Time{}, false
	}
	if !now.Before(entry.expiresAt) {
		delete(c.entries, domain)
		return time.Time{}, false
	}
	return entry.expiry, true
}

func (c *rdapTTLCache) set(domain string, expiry, now time.Time) {
	if c == nil {
		return
	}
	c.mu.Lock()
	defer c.mu.Unlock()
	if _, exists := c.entries[domain]; !exists && len(c.entries) >= c.maxEntries {
		var (
			oldestKey  string
			oldestTime time.Time
		)
		for k, v := range c.entries {
			if !now.Before(v.expiresAt) {
				delete(c.entries, k)
				continue
			}
			if oldestKey == "" || v.expiresAt.Before(oldestTime) {
				oldestKey = k
				oldestTime = v.expiresAt
			}
		}
		if len(c.entries) >= c.maxEntries && oldestKey != "" {
			delete(c.entries, oldestKey)
		}
	}
	c.entries[domain] = rdapCacheEntry{
		expiry:    expiry,
		expiresAt: now.Add(c.ttl),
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
		// Carrier-grade NAT (100.64.0.0/10) and 0.0.0.0/8 are not public targets.
		if v4[0] == 100 && v4[1] >= 64 && v4[1] <= 127 {
			return false
		}
		if v4[0] == 0 {
			return false
		}
	}
	return true
}

func newRDAPClient() *http.Client {
	dialer := &net.Dialer{
		Timeout:   checkTimeoutDefault,
		KeepAlive: 30 * time.Second,
		Control: func(_, address string, _ syscall.RawConn) error {
			host, _, err := net.SplitHostPort(address)
			if err != nil {
				return fmt.Errorf("rdap: invalid address %q", address)
			}
			if !isPublicIP(net.ParseIP(host)) {
				return errors.New("rdap target resolves to a non-public address")
			}
			return nil
		},
	}
	return &http.Client{
		Transport: &http.Transport{
			Proxy:                 nil,
			DialContext:           dialer.DialContext,
			MaxIdleConns:          64,
			MaxIdleConnsPerHost:   16,
			IdleConnTimeout:       90 * time.Second,
			TLSHandshakeTimeout:   8 * time.Second,
			ResponseHeaderTimeout: 8 * time.Second,
		},
		CheckRedirect: func(req *http.Request, via []*http.Request) error {
			if len(via) >= maxRDAPRedirects {
				return fmt.Errorf("rdap: stopped after %d redirects", maxRDAPRedirects)
			}
			if req.URL.Scheme != "http" && req.URL.Scheme != "https" {
				return fmt.Errorf("rdap: unsupported redirect scheme %q", req.URL.Scheme)
			}
			if ip := net.ParseIP(req.URL.Hostname()); ip != nil && !isPublicIP(ip) {
				return errors.New("rdap redirect targets a non-public address")
			}
			return nil
		},
	}
}

func parseRDAPExpiry(body []byte) (time.Time, error) {
	var doc rdapDomain
	if err := json.Unmarshal(body, &doc); err != nil {
		return time.Time{}, fmt.Errorf("decode rdap response: %w", err)
	}
	var (
		fallback    time.Time
		hasFallback bool
	)
	for _, ev := range doc.Events {
		action := strings.ToLower(strings.TrimSpace(ev.Action))
		if action != "expiration" && !strings.Contains(action, "expir") {
			continue
		}
		t, err := time.Parse(time.RFC3339, strings.TrimSpace(ev.Date))
		if err != nil {
			continue
		}
		if action == "expiration" {
			return t.UTC(), nil
		}
		if !hasFallback {
			fallback = t.UTC()
			hasFallback = true
		}
	}
	if hasFallback {
		return fallback, nil
	}
	return time.Time{}, fmt.Errorf("rdap response has no expiration event")
}

func (r *Runner) runDomain(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	domain, err := normalizeDomainTarget(task.Target)
	if err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("domain %q: %v", strings.TrimSpace(task.Target), err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}

	now := time.Now()
	var expiry time.Time
	cached := false
	if r.rdapCache != nil {
		expiry, cached = r.rdapCache.get(domain, now)
	}
	if !cached {
		client := r.rdapClient
		if client == nil {
			client = newRDAPClient()
		}
		baseURL := r.rdapBaseURL
		if baseURL == "" {
			baseURL = defaultRDAPBaseURL
		}
		expiry, err = fetchRDAPExpiry(reqCtx, client, baseURL, domain)
		res.LatencyMs = durationMs(time.Since(start))
		if err != nil {
			res.Ok = false
			res.ErrorMessage = fmt.Sprintf("domain %s: %v", domain, err)
			res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
			return
		}
		if r.rdapCache != nil {
			r.rdapCache.set(domain, expiry, time.Now())
		}
	} else {
		res.LatencyMs = durationMs(time.Since(start))
	}
	res.TLSExpiry = &expiry

	warnDays := task.TLSWarnDays
	if warnDays <= 0 {
		warnDays = 14
	}
	meta := failureMeta{TLSExpiry: &expiry}
	now = time.Now()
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

func fetchRDAPExpiry(ctx context.Context, client *http.Client, baseURL, domain string) (time.Time, error) {
	normalized, err := normalizeDomainTarget(domain)
	if err != nil {
		return time.Time{}, err
	}
	if client == nil {
		client = newRDAPClient()
	}
	if baseURL == "" {
		baseURL = defaultRDAPBaseURL
	}
	endpoint := baseURL + url.PathEscape(normalized)
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, endpoint, nil)
	if err != nil {
		return time.Time{}, fmt.Errorf("rdap request: %w", err)
	}
	req.Header.Set("Accept", "application/rdap+json, application/json")
	req.Header.Set("User-Agent", "upzo-domain-monitor")
	resp, err := client.Do(req)
	if err != nil {
		return time.Time{}, fmt.Errorf("rdap lookup: %w", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
		return time.Time{}, fmt.Errorf("rdap lookup http %d", resp.StatusCode)
	}
	body, err := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	if err != nil {
		return time.Time{}, fmt.Errorf("read rdap response: %w", err)
	}
	return parseRDAPExpiry(body)
}

func normalizeDomainTarget(raw string) (string, error) {
	d := stripScheme(strings.TrimSpace(raw))
	d = strings.TrimSuffix(strings.ToLower(d), ".")
	if d == "" {
		return "", errors.New("empty domain target")
	}
	if len(d) > 253 {
		return "", errors.New("domain target too long")
	}
	if net.ParseIP(d) != nil {
		return "", errors.New("domain target must be a hostname, not an IP address")
	}
	labels := strings.Split(d, ".")
	if len(labels) < 2 {
		return "", errors.New("invalid domain target")
	}
	for _, label := range labels {
		if len(label) == 0 || len(label) > 63 {
			return "", errors.New("invalid domain target")
		}
		if label[0] == '-' || label[len(label)-1] == '-' {
			return "", errors.New("invalid domain target")
		}
		for i := 0; i < len(label); i++ {
			c := label[i]
			if !((c >= 'a' && c <= 'z') || (c >= '0' && c <= '9') || c == '-') {
				return "", errors.New("invalid domain target")
			}
		}
	}
	return d, nil
}
