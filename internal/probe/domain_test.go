package probe

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

func TestParseRDAPExpiryFixture(t *testing.T) {
	t.Parallel()
	body, err := os.ReadFile("testdata/rdap_domain.json")
	if err != nil {
		t.Fatal(err)
	}
	expiry, err := parseRDAPExpiry(body)
	if err != nil {
		t.Fatalf("parse fixture: %v", err)
	}
	want := time.Date(2030, 8, 13, 4, 0, 0, 0, time.UTC)
	if !expiry.Equal(want) {
		t.Fatalf("expiry=%s want %s", expiry, want)
	}
}

func TestParseRDAPExpiryPrefersExactExpiration(t *testing.T) {
	t.Parallel()
	body := []byte(`{"events":[
		{"eventAction":"redemption expiration","eventDate":"2030-09-13T04:00:00Z"},
		{"eventAction":"expiration","eventDate":"2030-08-13T04:00:00Z"}
	]}`)
	expiry, err := parseRDAPExpiry(body)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	want := time.Date(2030, 8, 13, 4, 0, 0, 0, time.UTC)
	if !expiry.Equal(want) {
		t.Fatalf("expiry=%s want exact expiration %s", expiry, want)
	}

	fallbackBody := []byte(`{"events":[
		{"eventAction":"redemption expiration","eventDate":"2030-09-13T04:00:00Z"}
	]}`)
	fb, err := parseRDAPExpiry(fallbackBody)
	if err != nil {
		t.Fatalf("expected fallback expiration match, got error: %v", err)
	}
	wantFB := time.Date(2030, 9, 13, 4, 0, 0, 0, time.UTC)
	if !fb.Equal(wantFB) {
		t.Fatalf("fallback expiry=%s want %s", fb, wantFB)
	}
}

func TestParseRDAPExpiryMissing(t *testing.T) {
	t.Parallel()
	if _, err := parseRDAPExpiry([]byte(`{"events":[{"eventAction":"registration","eventDate":"2020-01-01T00:00:00Z"}]}`)); err == nil {
		t.Fatal("expected error for response without expiration event")
	}
}

func TestNormalizeDomainTarget(t *testing.T) {
	t.Parallel()
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"Example.COM.", "example.com", false},
		{"https://Example.COM:443/path?x=1", "example.com", false},
		{"sub.xn--bcher-kva.example", "sub.xn--bcher-kva.example", false},
		{"", "", true},
		{"   ", "", true},
		{"https://", "", true},
		{"localhost", "", true},
		{"127.0.0.1", "", true},
		{"2001:db8::1", "", true},
		{"bad domain.com", "", true},
		{"-bad.example.com", "", true},
		{"bad..example.com", "", true},
	}
	for _, tc := range cases {
		got, err := normalizeDomainTarget(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("normalizeDomainTarget(%q) = %q, want error", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("normalizeDomainTarget(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("normalizeDomainTarget(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestRDAPClientBlocksPrivateAndRedirectTargets(t *testing.T) {
	t.Parallel()
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	}))
	defer srv.Close()

	client := newRDAPClient()
	defer client.CloseIdleConnections()

	if _, err := fetchRDAPExpiry(context.Background(), client, srv.URL+"/domain/", "example.com"); err == nil {
		t.Fatal("expected rdap client to block loopback server")
	}

	req, err := http.NewRequest(http.MethodGet, "https://127.0.0.1/domain/example.com", nil)
	if err != nil {
		t.Fatal(err)
	}
	prev, _ := http.NewRequest(http.MethodGet, "https://rdap.org/domain/example.com", nil)
	if err := client.CheckRedirect(req, []*http.Request{prev}); err == nil {
		t.Fatal("expected rdap client CheckRedirect to block loopback redirect")
	}

	for _, ipStr := range []string{"127.0.0.1", "10.0.0.1", "172.16.0.1", "192.168.1.1", "169.254.169.254", "100.64.0.1", "0.0.0.0", "::1", "fc00::1"} {
		if isPublicIP(net.ParseIP(ipStr)) {
			t.Errorf("isPublicIP(%s) = true, want false", ipStr)
		}
	}
	if !isPublicIP(net.ParseIP("93.184.216.34")) {
		t.Error("expected 93.184.216.34 to be considered public")
	}
}

func TestRDAPTTLCacheAndBounds(t *testing.T) {
	t.Parallel()
	cache := newRDAPTTLCache(time.Hour, 2)
	now := time.Now().UTC()
	exp1 := now.Add(30 * 24 * time.Hour)

	cache.set("a.example", exp1, now)
	cache.set("b.example", exp1, now.Add(time.Minute))
	if got, ok := cache.get("a.example", now.Add(30*time.Minute)); !ok || !got.Equal(exp1) {
		t.Fatalf("expected cache hit for a.example, got ok=%v exp=%v", ok, got)
	}
	if _, ok := cache.get("a.example", now.Add(time.Hour)); ok {
		t.Fatal("expected cache entry to expire at TTL")
	}

	cache.set("a.example", exp1, now)
	cache.set("b.example", exp1, now.Add(time.Second))
	cache.set("c.example", exp1, now.Add(2*time.Second))
	if len(cache.entries) > 2 {
		t.Fatalf("expected bounded cache size <= 2, got %d", len(cache.entries))
	}
}

func TestDomainProbeStates(t *testing.T) {
	t.Parallel()
	serve := func(expiry time.Time) *httptest.Server {
		return httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if !strings.HasSuffix(r.URL.Path, "/example.com") {
				http.NotFound(w, r)
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{
				"events": []map[string]string{
					{"eventAction": "registration", "eventDate": "2000-01-01T00:00:00Z"},
					{"eventAction": "expiration", "eventDate": expiry.UTC().Format(time.RFC3339)},
				},
			})
		}))
	}

	newTestRunner := func(srv *httptest.Server, cache *rdapTTLCache) *Runner {
		r := NewRunner()
		r.rdapClient = srv.Client()
		r.rdapBaseURL = srv.URL + "/domain/"
		r.rdapCache = cache
		return r
	}

	t.Run("healthy", func(t *testing.T) {
		t.Parallel()
		expiry := time.Now().UTC().Add(90 * 24 * time.Hour)
		srv := serve(expiry)
		defer srv.Close()

		res := newTestRunner(srv, nil).Execute(context.Background(), model.CheckTask{
			Type:        model.MonitorDomain,
			Target:      "Example.COM.",
			TimeoutMs:   2000,
			TLSWarnDays: 14,
		})
		if !res.Ok {
			t.Fatalf("expected ok, got %q", res.ErrorMessage)
		}
		if res.TLSExpiry == nil || !res.TLSExpiry.Equal(expiry.Truncate(time.Second)) {
			t.Fatalf("expected expiry %s stored, got %v", expiry.Truncate(time.Second), res.TLSExpiry)
		}
		if res.LatencyMs <= 0 {
			t.Fatalf("expected LatencyMs populated, got %d", res.LatencyMs)
		}
	})

	t.Run("warning", func(t *testing.T) {
		t.Parallel()
		expiry := time.Now().UTC().Add(5 * 24 * time.Hour)
		srv := serve(expiry)
		defer srv.Close()

		res := newTestRunner(srv, nil).Execute(context.Background(), model.CheckTask{
			Type:        model.MonitorDomain,
			Target:      "example.com",
			TimeoutMs:   2000,
			TLSWarnDays: 14,
		})
		if res.Ok {
			t.Fatal("expected warning failure inside warn window")
		}
		if !strings.Contains(res.ErrorMessage, "expires in") {
			t.Fatalf("unexpected warning message: %q", res.ErrorMessage)
		}
		if res.TLSExpiry == nil {
			t.Fatal("expected expiry stored on warning")
		}
	})

	t.Run("expired", func(t *testing.T) {
		t.Parallel()
		expiry := time.Now().UTC().Add(-2 * 24 * time.Hour)
		srv := serve(expiry)
		defer srv.Close()

		res := newTestRunner(srv, nil).Execute(context.Background(), model.CheckTask{
			Type:        model.MonitorDomain,
			Target:      "example.com",
			TimeoutMs:   2000,
			TLSWarnDays: 14,
		})
		if res.Ok {
			t.Fatal("expected expired domain failure")
		}
		if !strings.Contains(res.ErrorMessage, "expired") {
			t.Fatalf("unexpected expiry error: %q", res.ErrorMessage)
		}
	})

	t.Run("rdap error", func(t *testing.T) {
		t.Parallel()
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
			_, _ = w.Write([]byte("not found"))
		}))
		defer srv.Close()

		res := newTestRunner(srv, nil).Execute(context.Background(), model.CheckTask{
			Type:      model.MonitorDomain,
			Target:    "example.com",
			TimeoutMs: 2000,
		})
		if res.Ok || !strings.Contains(res.ErrorMessage, "http 404") {
			t.Fatalf("expected rdap error, got ok=%v err=%q", res.Ok, res.ErrorMessage)
		}
	})

	t.Run("empty target rejected", func(t *testing.T) {
		t.Parallel()
		res := NewRunner().Execute(context.Background(), model.CheckTask{
			Type:      model.MonitorDomain,
			Target:    "   ",
			TimeoutMs: 2000,
		})
		if res.Ok || !strings.Contains(res.ErrorMessage, "empty domain") {
			t.Fatalf("expected empty domain error, got ok=%v err=%q", res.Ok, res.ErrorMessage)
		}
	})

	t.Run("cache hit avoids repeat lookup", func(t *testing.T) {
		t.Parallel()
		var hits atomic.Int32
		expiry := time.Now().UTC().Add(60 * 24 * time.Hour)
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			hits.Add(1)
			_ = json.NewEncoder(w).Encode(map[string]any{
				"events": []map[string]string{
					{"eventAction": "expiration", "eventDate": expiry.UTC().Format(time.RFC3339)},
				},
			})
		}))
		defer srv.Close()

		runner := newTestRunner(srv, newRDAPTTLCache(time.Hour, 16))
		task := model.CheckTask{Type: model.MonitorDomain, Target: "example.com", TimeoutMs: 2000}
		if res := runner.Execute(context.Background(), task); !res.Ok {
			t.Fatalf("first check failed: %s", res.ErrorMessage)
		}
		if res := runner.Execute(context.Background(), task); !res.Ok {
			t.Fatalf("second check failed: %s", res.ErrorMessage)
		}
		if got := hits.Load(); got != 1 {
			t.Fatalf("expected 1 RDAP lookup with TTL cache, got %d", got)
		}
	})
}
