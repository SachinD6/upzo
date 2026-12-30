package probe

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

func TestParseRDAPExpiryFixture(t *testing.T) {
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

func TestParseRDAPExpiryMissing(t *testing.T) {
	if _, err := parseRDAPExpiry([]byte(`{"events":[{"eventAction":"registration","eventDate":"2020-01-01T00:00:00Z"}]}`)); err == nil {
		t.Fatal("expected error for response without expiration event")
	}
}

func TestDomainProbeStates(t *testing.T) {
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

	withServer := func(srv *httptest.Server) {
		old := rdapBaseURL
		rdapBaseURL = srv.URL + "/domain/"
		t.Cleanup(func() { rdapBaseURL = old })
	}

	t.Run("healthy", func(t *testing.T) {
		expiry := time.Now().UTC().Add(90 * 24 * time.Hour)
		srv := serve(expiry)
		defer srv.Close()
		withServer(srv)

		res := NewRunner().Execute(context.Background(), model.CheckTask{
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
		expiry := time.Now().UTC().Add(5 * 24 * time.Hour)
		srv := serve(expiry)
		defer srv.Close()
		withServer(srv)

		res := NewRunner().Execute(context.Background(), model.CheckTask{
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
		expiry := time.Now().UTC().Add(-2 * 24 * time.Hour)
		srv := serve(expiry)
		defer srv.Close()
		withServer(srv)

		res := NewRunner().Execute(context.Background(), model.CheckTask{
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
		srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(http.StatusNotFound)
		}))
		defer srv.Close()
		withServer(srv)

		res := NewRunner().Execute(context.Background(), model.CheckTask{
			Type:      model.MonitorDomain,
			Target:    "example.com",
			TimeoutMs: 2000,
		})
		if res.Ok || !strings.Contains(res.ErrorMessage, "http 404") {
			t.Fatalf("expected rdap error, got ok=%v err=%q", res.Ok, res.ErrorMessage)
		}
	})
}
