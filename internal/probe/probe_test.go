package probe

import (
	"context"
	"encoding/json"
	"net"
	"net/http"
	"net/http/httptest"
	"runtime"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/queue"
)

func TestHTTPProbeSuccessAndMetaNil(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		w.Header().Set("X-Upzo-Test", "ok-value")
		_, _ = w.Write([]byte(`{"data":{"status":"ok","services":[{"ok":true}]},"message":"all good"}`))
	}))
	defer srv.Close()

	runner := NewRunner()
	res := runner.Execute(context.Background(), model.CheckTask{
		MonitorID: uuid.Nil,
		Type:      model.MonitorHTTP,
		Target:    srv.URL,
		TimeoutMs: 2000,
		VerifyTLS: true,
		Region:    "test",
		Assertions: model.Assertions{
			StatusCodes:    []int{200},
			BodyContains:   "all good",
			BodyNotContain: "error",
			JSONPath:       "data.services.0.ok",
			JSONEquals:     true,
			HeadersContain: map[string]string{"Content-Type": "application/json", "X-Upzo-Test": "ok-value"},
		},
	})
	if !res.Ok {
		t.Fatalf("expected ok, got error=%q meta=%s", res.ErrorMessage, res.Meta)
	}
	if res.StatusCode != 200 {
		t.Fatalf("status=%d want 200", res.StatusCode)
	}
	if res.Meta != nil {
		t.Fatalf("expected nil meta on healthy check, got %s", res.Meta)
	}
	if res.TCPMs <= 0 {
		t.Fatalf("expected TCPMs populated, got %d", res.TCPMs)
	}
	if res.LatencyMs <= 0 {
		t.Fatalf("expected LatencyMs populated, got %d", res.LatencyMs)
	}
	if res.Region != "test" {
		t.Fatalf("region=%q", res.Region)
	}
}

func TestHTTPProbeDefaultStatusRange(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusCreated)
	}))
	defer srv.Close()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorHTTP,
		Target:    srv.URL,
		TimeoutMs: 2000,
	})
	if !res.Ok {
		t.Fatalf("expected 201 accepted by default 2xx range, got %q", res.ErrorMessage)
	}
}

func TestHTTPProbeStatusMismatchHasCompactMeta(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "text/plain")
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(strings.Repeat("boom ", 200)))
	}))
	defer srv.Close()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:       model.MonitorHTTP,
		Target:     srv.URL,
		TimeoutMs:  2000,
		Assertions: model.Assertions{StatusCodes: []int{200}},
	})
	if res.Ok {
		t.Fatal("expected failure for 500 status")
	}
	if !strings.Contains(res.ErrorMessage, "500") {
		t.Fatalf("error message should mention status, got %q", res.ErrorMessage)
	}
	if len(res.Meta) == 0 {
		t.Fatal("expected failure meta")
	}
	var meta failureMeta
	if err := json.Unmarshal(res.Meta, &meta); err != nil {
		t.Fatalf("invalid meta json: %v", err)
	}
	if meta.StatusCode != 500 || meta.ContentType != "text/plain" {
		t.Fatalf("unexpected meta: %+v", meta)
	}
	if len(meta.Snippet) > metaSnippetMaxBytes {
		t.Fatalf("snippet too large: %d", len(meta.Snippet))
	}
	if !strings.Contains(meta.Snippet, "boom") {
		t.Fatalf("snippet missing body: %q", meta.Snippet)
	}
}

func TestHTTPProbeJSONPathAssertion(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"data":{"status":"pending"},"services":[{"ok":false}]}`))
	}))
	defer srv.Close()

	runner := NewRunner()
	res := runner.Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorHTTP,
		Target:    srv.URL,
		TimeoutMs: 2000,
		Assertions: model.Assertions{
			JSONPath:   "data.status",
			JSONEquals: "ok",
		},
	})
	if res.Ok {
		t.Fatal("expected json assertion failure")
	}
	if !strings.Contains(res.ErrorMessage, "does not equal") {
		t.Fatalf("unexpected error: %q", res.ErrorMessage)
	}
	if len(res.Meta) == 0 {
		t.Fatal("expected meta on assertion failure")
	}

	res2 := runner.Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorHTTP,
		Target:    srv.URL,
		TimeoutMs: 2000,
		Assertions: model.Assertions{
			JSONPath:   "services.0.ok",
			JSONEquals: false,
		},
	})
	if !res2.Ok {
		t.Fatalf("expected array path match, got %q", res2.ErrorMessage)
	}
	if res2.Meta != nil {
		t.Fatalf("expected nil meta on success, got %s", res2.Meta)
	}
}

func TestHTTPProbeMaxLatencyIsNotAnAvailabilityFailure(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(40 * time.Millisecond)
		_, _ = w.Write([]byte("slow but healthy"))
	}))
	defer srv.Close()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:       model.MonitorHTTP,
		Target:     srv.URL,
		TimeoutMs:  2000,
		Assertions: model.Assertions{StatusCodes: []int{200}, MaxLatencyMs: 1},
	})
	if !res.Ok {
		t.Fatalf("latency over threshold should stay ok for consensus degradation, got %q", res.ErrorMessage)
	}
	if res.LatencyMs < 10 {
		t.Fatalf("expected latency to be recorded, got %dms", res.LatencyMs)
	}
}

func TestHTTPProbeTimeout(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		select {
		case <-time.After(500 * time.Millisecond):
		case <-r.Context().Done():
		}
	}))
	defer srv.Close()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorHTTP,
		Target:    srv.URL,
		TimeoutMs: 50,
	})
	if res.Ok {
		t.Fatal("expected timeout failure")
	}
	if res.ErrorMessage == "" || !strings.Contains(strings.ToLower(res.ErrorMessage), "timed out") {
		t.Fatalf("expected timeout message, got %q", res.ErrorMessage)
	}
	if len(res.Meta) == 0 {
		t.Fatal("expected meta on timeout")
	}
	var meta failureMeta
	_ = json.Unmarshal(res.Meta, &meta)
	if !meta.Timeout {
		t.Fatalf("expected meta.timeout=true, got %+v", meta)
	}
}

func TestHTTPProbeRedirectControl(t *testing.T) {
	mux := http.NewServeMux()
	mux.HandleFunc("/a", func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, "/b", http.StatusFound)
	})
	mux.HandleFunc("/b", func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	srv := httptest.NewServer(mux)
	defer srv.Close()

	runner := NewRunner()
	resNoFollow := runner.Execute(context.Background(), model.CheckTask{
		Type:            model.MonitorHTTP,
		Target:          srv.URL + "/a",
		TimeoutMs:       2000,
		FollowRedirects: false,
		Assertions:      model.Assertions{StatusCodes: []int{200}},
	})
	if resNoFollow.Ok {
		t.Fatalf("expected redirect not followed, got ok status=%d", resNoFollow.StatusCode)
	}
	if resNoFollow.StatusCode != http.StatusFound {
		t.Fatalf("status=%d want 302", resNoFollow.StatusCode)
	}

	resFollow := runner.Execute(context.Background(), model.CheckTask{
		Type:            model.MonitorHTTP,
		Target:          srv.URL + "/a",
		TimeoutMs:       2000,
		FollowRedirects: true,
		Assertions:      model.Assertions{StatusCodes: []int{200}},
	})
	if !resFollow.Ok || resFollow.StatusCode != 200 {
		t.Fatalf("expected redirect followed to 200, ok=%v status=%d err=%q", resFollow.Ok, resFollow.StatusCode, resFollow.ErrorMessage)
	}
}

func TestHTTPProbeTLSTimingsAndExpiry(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`ok`))
	}))
	defer srv.Close()

	runner := NewRunner()
	res := runner.Execute(context.Background(), model.CheckTask{
		Type:       model.MonitorHTTP,
		Target:     srv.URL,
		TimeoutMs:  2000,
		VerifyTLS:  false,
		Assertions: model.Assertions{StatusCodes: []int{200}},
	})
	if !res.Ok {
		t.Fatalf("expected TLS check ok with verify_tls=false, got %q", res.ErrorMessage)
	}
	if res.TLSMs <= 0 {
		t.Fatalf("expected TLSMs populated, got %d", res.TLSMs)
	}
	if res.TCPMs <= 0 {
		t.Fatalf("expected TCPMs populated, got %d", res.TCPMs)
	}
	if res.TLSExpiry == nil {
		t.Fatal("expected TLSExpiry populated")
	}
	if res.Meta != nil {
		t.Fatalf("expected nil meta on healthy check, got %s", res.Meta)
	}

	resStrict := runner.Execute(context.Background(), model.CheckTask{
		Type:       model.MonitorHTTP,
		Target:     srv.URL,
		TimeoutMs:  2000,
		VerifyTLS:  true,
		Assertions: model.Assertions{StatusCodes: []int{200}},
	})
	if resStrict.Ok {
		t.Fatal("expected self-signed certificate failure when verify_tls=true")
	}
}

func TestHTTPProbeBodyCap(t *testing.T) {
	large := strings.Repeat("a", maxHTTPBodyBytes+1024)
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(large))
	}))
	defer srv.Close()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorHTTP,
		Target:    srv.URL,
		TimeoutMs: 2000,
	})
	if !res.Ok {
		t.Fatalf("expected ok, got %q", res.ErrorMessage)
	}
}

func TestTCPProbe(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatal(err)
	}
	defer ln.Close()
	go func() {
		for {
			conn, err := ln.Accept()
			if err != nil {
				return
			}
			_ = conn.Close()
		}
	}()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorTCP,
		Target:    ln.Addr().String(),
		TimeoutMs: 1000,
	})
	if !res.Ok {
		t.Fatalf("expected tcp ok, got %q", res.ErrorMessage)
	}
	if res.TCPMs <= 0 || res.LatencyMs <= 0 {
		t.Fatalf("expected timings, tcp=%d latency=%d", res.TCPMs, res.LatencyMs)
	}
}

func TestDNSProbeLocalhostAndMatching(t *testing.T) {
	if !dnsRecordsMatch([]string{"127.0.0.1"}, "127") {
		t.Fatal("expected substring match")
	}
	if dnsRecordsMatch([]string{"10.0.0.1"}, "127.0.0.1") {
		t.Fatal("unexpected match")
	}
	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:          model.MonitorDNS,
		Target:        "localhost",
		TimeoutMs:     2000,
		DNSRecordType: "A",
	})
	if !res.Ok {
		t.Fatalf("localhost A lookup failed: %s", res.ErrorMessage)
	}
	if res.DNSMs <= 0 {
		t.Fatalf("expected DNSMs populated, got %d", res.DNSMs)
	}
}

func TestTLSProbeAndExpiryWarning(t *testing.T) {
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {}))
	defer srv.Close()

	runner := NewRunner()
	res := runner.Execute(context.Background(), model.CheckTask{
		Type:        model.MonitorTLS,
		Target:      srv.Listener.Addr().String(),
		TimeoutMs:   2000,
		VerifyTLS:   false,
		TLSWarnDays: 1,
	})
	if !res.Ok {
		t.Fatalf("expected tls ok, got %q", res.ErrorMessage)
	}
	if res.TLSMs <= 0 || res.TLSExpiry == nil {
		t.Fatalf("expected tls timing and expiry, tls=%d expiry=%v", res.TLSMs, res.TLSExpiry)
	}

	resWarn := runner.Execute(context.Background(), model.CheckTask{
		Type:        model.MonitorTLS,
		Target:      srv.Listener.Addr().String(),
		TimeoutMs:   2000,
		VerifyTLS:   false,
		TLSWarnDays: 100000,
	})
	if resWarn.Ok {
		t.Fatal("expected expiry warning failure with huge warn threshold")
	}
	if !strings.Contains(resWarn.ErrorMessage, "expires in") {
		t.Fatalf("unexpected warning message: %q", resWarn.ErrorMessage)
	}
	if len(resWarn.Meta) == 0 {
		t.Fatal("expected meta on tls warning")
	}
}

func TestHTTPProbeConcurrentKeepAliveReuse(t *testing.T) {
	var totalConns atomic.Int64
	srv := httptest.NewUnstartedServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte(`{"ok":true}`))
	}))
	srv.Config.ConnState = func(_ net.Conn, state http.ConnState) {
		if state == http.StateNew {
			totalConns.Add(1)
		}
	}
	srv.Start()
	defer srv.Close()

	runner := NewRunner()
	defer runner.CloseIdleConnections()

	const workers = 16
	const iters = 25
	var wg sync.WaitGroup
	for i := 0; i < workers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			task := model.CheckTask{
				MonitorID:  uuid.New(),
				Type:       model.MonitorHTTP,
				Target:     srv.URL,
				TimeoutMs:  2000,
				VerifyTLS:  true,
				Region:     "bench",
				Assertions: model.Assertions{StatusCodes: []int{200}},
			}
			for j := 0; j < iters; j++ {
				res := runner.Execute(context.Background(), task)
				if !res.Ok {
					t.Errorf("concurrent probe failed: %s", res.ErrorMessage)
					return
				}
			}
		}()
	}
	wg.Wait()

	// With keep-alive reuse, total TCP connections should be far fewer than total requests.
	if got := totalConns.Load(); got >= workers*iters/2 {
		t.Fatalf("expected keep-alive connection reuse, opened %d connections for %d requests", got, workers*iters)
	}
}

func TestWorkerGracefulShutdownNoLeak(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		_, _ = w.Write([]byte("ok"))
	}))
	defer srv.Close()

	q := queue.NewMemoryQueue(64)
	defer q.Close()

	w := NewWorker(q, "us-east")
	w.Concurrency = 8
	w.HostConcurrency = 4
	defer w.Runner.CloseIdleConnections()

	ctx, cancel := context.WithCancel(context.Background())
	gotResults := make(chan model.CheckResult, 16)
	resDone := make(chan error, 1)
	go func() {
		resDone <- q.SubscribeResults(ctx, func(_ context.Context, r model.CheckResult) error {
			gotResults <- r
			return nil
		})
	}()

	workerDone := make(chan error, 1)
	go func() {
		workerDone <- w.Run(ctx)
	}()

	time.Sleep(20 * time.Millisecond)
	baseGoroutines := runtime.NumGoroutine()

	const tasks = 12
	for i := 0; i < tasks; i++ {
		err := q.PublishTask(ctx, model.CheckTask{
			TaskID:    uuid.NewString(),
			MonitorID: uuid.New(),
			Type:      model.MonitorHTTP,
			Target:    srv.URL,
			TimeoutMs: 2000,
			Region:    "us-east",
		})
		if err != nil {
			t.Fatalf("publish task: %v", err)
		}
	}

	for i := 0; i < tasks; i++ {
		select {
		case res := <-gotResults:
			if !res.Ok {
				t.Fatalf("worker check failed: %s", res.ErrorMessage)
			}
		case <-time.After(2 * time.Second):
			cancel()
			t.Fatalf("timed out waiting for result %d/%d", i+1, tasks)
		}
	}

	cancel()
	select {
	case err := <-workerDone:
		if err != nil {
			t.Fatalf("worker.Run returned error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("worker.Run did not exit on cancel")
	}
	<-resDone
	w.Runner.CloseIdleConnections()

	// Give runtime a brief window to reap exited goroutines.
	deadline := time.Now().Add(time.Second)
	for time.Now().Before(deadline) {
		if runtime.NumGoroutine() <= baseGoroutines+4 {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
	if after := runtime.NumGoroutine(); after > baseGoroutines+4 {
		t.Fatalf("possible goroutine leak: before=%d after=%d", baseGoroutines, after)
	}
}

func TestHTTPProbeCrossOriginRedirectStripsSensitiveHeaders(t *testing.T) {
	var (
		gotAuth   string
		gotCookie string
		gotAPIKey string
		gotCustom string
	)
	targetSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		gotAuth = r.Header.Get("Authorization")
		gotCookie = r.Header.Get("Cookie")
		gotAPIKey = r.Header.Get("X-API-Key")
		gotCustom = r.Header.Get("X-Custom-Token")
		w.WriteHeader(http.StatusOK)
	}))
	defer targetSrv.Close()

	originSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		http.Redirect(w, r, targetSrv.URL, http.StatusFound)
	}))
	defer originSrv.Close()

	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:            model.MonitorHTTP,
		Target:          originSrv.URL,
		TimeoutMs:       2000,
		FollowRedirects: true,
		Headers: map[string]string{
			"Authorization":  "Bearer secret",
			"Cookie":         "session=secret",
			"X-API-Key":      "key-secret",
			"X-Custom-Token": "custom-secret",
		},
	})
	if !res.Ok {
		t.Fatalf("expected ok, got %q", res.ErrorMessage)
	}
	if gotAuth != "" || gotCookie != "" || gotAPIKey != "" || gotCustom != "" {
		t.Fatalf("expected sensitive/custom headers stripped on cross-origin redirect, got auth=%q cookie=%q apikey=%q custom=%q",
			gotAuth, gotCookie, gotAPIKey, gotCustom)
	}
}

func TestTaskHostTrimsTrailingDot(t *testing.T) {
	a := taskHost(model.CheckTask{Type: model.MonitorHTTP, Target: "https://Example.COM.:443/health"})
	b := taskHost(model.CheckTask{Type: model.MonitorHTTP, Target: "https://example.com/status"})
	if a != "example.com" || b != "example.com" {
		t.Fatalf("expected both hosts normalized to example.com, got %q and %q", a, b)
	}
}
