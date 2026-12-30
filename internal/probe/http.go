package probe

import (
	"bytes"
	"context"
	"crypto/tls"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"net/http/httptrace"
	"net/url"
	"strings"
	"sync"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

type redirectCustomHeadersKey struct{}

type failureMeta struct {
	Error       string     `json:"error,omitempty"`
	ContentType string     `json:"content_type,omitempty"`
	StatusCode  int        `json:"status_code,omitempty"`
	Snippet     string     `json:"snippet,omitempty"`
	TLSIssuer   string     `json:"tls_issuer,omitempty"`
	TLSCN       string     `json:"tls_cn,omitempty"`
	TLSExpiry   *time.Time `json:"tls_expiry,omitempty"`
	Timeout     bool       `json:"timeout,omitempty"`
	Truncated   bool       `json:"truncated,omitempty"`
	Records     []string   `json:"records,omitempty"`
}

type clientKey struct {
	verifyTLS       bool
	followRedirects bool
}

type transportPool struct {
	m       sync.Map // map[bool]*http.Transport
	clients sync.Map // map[clientKey]*http.Client
}

func noRedirectPolicy(*http.Request, []*http.Request) error {
	return http.ErrUseLastResponse
}

func followRedirectPolicy(req *http.Request, via []*http.Request) error {
	if len(via) >= 10 {
		return errors.New("stopped after 10 redirects")
	}
	if len(via) == 0 {
		return nil
	}
	if !sameOrigin(via[0].URL, req.URL) || !sameOrigin(via[len(via)-1].URL, req.URL) {
		for _, h := range []string{"Authorization", "Proxy-Authorization", "Cookie", "X-Api-Key"} {
			req.Header.Del(h)
		}
		if custom, ok := req.Context().Value(redirectCustomHeadersKey{}).([]string); ok {
			for _, h := range custom {
				req.Header.Del(h)
			}
		}
	}
	return nil
}

func sameOrigin(a, b *url.URL) bool {
	if a == nil || b == nil {
		return false
	}
	return strings.EqualFold(a.Scheme, b.Scheme) &&
		strings.EqualFold(originHostPort(a), originHostPort(b))
}

func originHostPort(u *url.URL) string {
	host := u.Hostname()
	port := u.Port()
	if port == "" {
		switch strings.ToLower(u.Scheme) {
		case "http":
			port = "80"
		case "https":
			port = "443"
		}
	}
	if port != "" {
		return net.JoinHostPort(strings.ToLower(host), port)
	}
	return strings.ToLower(host)
}

func (p *transportPool) get(verifyTLS bool) *http.Transport {
	if v, ok := p.m.Load(verifyTLS); ok {
		return v.(*http.Transport)
	}
	tr := &http.Transport{
		Proxy: http.ProxyFromEnvironment,
		DialContext: (&net.Dialer{
			Timeout:   checkTimeoutDefault,
			KeepAlive: 30 * time.Second,
		}).DialContext,
		ForceAttemptHTTP2:     true,
		MaxIdleConns:          2048,
		MaxIdleConnsPerHost:   64,
		MaxConnsPerHost:       128,
		IdleConnTimeout:       90 * time.Second,
		TLSHandshakeTimeout:   checkTimeoutDefault,
		ExpectContinueTimeout: time.Second,
		TLSClientConfig: &tls.Config{
			InsecureSkipVerify: !verifyTLS, //nolint:gosec // explicit monitor option
			MinVersion:         tls.VersionTLS12,
		},
	}
	actual, _ := p.m.LoadOrStore(verifyTLS, tr)
	if actual != tr {
		tr.CloseIdleConnections()
	}
	return actual.(*http.Transport)
}

func (p *transportPool) client(verifyTLS, followRedirects bool) *http.Client {
	key := clientKey{verifyTLS: verifyTLS, followRedirects: followRedirects}
	if v, ok := p.clients.Load(key); ok {
		return v.(*http.Client)
	}
	redirectFn := noRedirectPolicy
	if followRedirects {
		redirectFn = followRedirectPolicy
	}
	c := &http.Client{
		Transport:     p.get(verifyTLS),
		CheckRedirect: redirectFn,
	}
	actual, _ := p.clients.LoadOrStore(key, c)
	return actual.(*http.Client)
}

func (p *transportPool) closeIdle() {
	p.m.Range(func(_, v any) bool {
		if tr, ok := v.(*http.Transport); ok {
			tr.CloseIdleConnections()
		}
		return true
	})
}

const checkTimeoutDefault = defaultTimeout

func (r *Runner) runHTTP(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	reqCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	var (
		traceMu                          sync.Mutex
		dnsStart, connectStart, tlsStart time.Time
		dnsDur, connectDur, tlsDur       time.Duration
		firstByte                        time.Time
		requestWritten                   time.Time
		gotTLSState                      *tls.ConnectionState
	)
	trace := &httptrace.ClientTrace{
		DNSStart: func(httptrace.DNSStartInfo) {
			traceMu.Lock()
			dnsStart = time.Now()
			traceMu.Unlock()
		},
		DNSDone: func(httptrace.DNSDoneInfo) {
			traceMu.Lock()
			if !dnsStart.IsZero() {
				dnsDur += time.Since(dnsStart)
				dnsStart = time.Time{}
			}
			traceMu.Unlock()
		},
		ConnectStart: func(_, _ string) {
			traceMu.Lock()
			connectStart = time.Now()
			traceMu.Unlock()
		},
		ConnectDone: func(_, _ string, _ error) {
			traceMu.Lock()
			if !connectStart.IsZero() {
				connectDur += time.Since(connectStart)
				connectStart = time.Time{}
			}
			traceMu.Unlock()
		},
		TLSHandshakeStart: func() {
			traceMu.Lock()
			tlsStart = time.Now()
			traceMu.Unlock()
		},
		TLSHandshakeDone: func(state tls.ConnectionState, _ error) {
			traceMu.Lock()
			if !tlsStart.IsZero() {
				tlsDur += time.Since(tlsStart)
				tlsStart = time.Time{}
			}
			s := state
			gotTLSState = &s
			traceMu.Unlock()
		},
		WroteRequest: func(httptrace.WroteRequestInfo) {
			traceMu.Lock()
			if requestWritten.IsZero() {
				requestWritten = time.Now()
			}
			traceMu.Unlock()
		},
		GotFirstResponseByte: func() {
			traceMu.Lock()
			if firstByte.IsZero() {
				firstByte = time.Now()
			}
			traceMu.Unlock()
		},
	}
	tracedCtx := httptrace.WithClientTrace(reqCtx, trace)
	if len(task.Headers) > 0 {
		customHeaders := make([]string, 0, len(task.Headers))
		for k := range task.Headers {
			customHeaders = append(customHeaders, k)
		}
		tracedCtx = context.WithValue(tracedCtx, redirectCustomHeadersKey{}, customHeaders)
	}

	method := task.Method
	if method == "" {
		method = http.MethodGet
	}
	var bodyReader io.Reader
	if task.Body != "" {
		bodyReader = strings.NewReader(task.Body)
	}
	req, err := http.NewRequestWithContext(tracedCtx, method, task.Target, bodyReader)
	if err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("build request: %v", err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	for k, v := range task.Headers {
		req.Header.Set(k, v)
	}
	if req.Header.Get("User-Agent") == "" {
		req.Header.Set("User-Agent", "Upzo-Probe/1.0")
	}

	client := r.transports.client(task.VerifyTLS, task.FollowRedirects)

	resp, err := client.Do(req)
	headersAt := time.Now()
	traceMu.Lock()
	snapDNSDur := dnsDur
	snapConnectDur := connectDur
	snapTLSDur := tlsDur
	snapFirstByte := firstByte
	snapRequestWritten := requestWritten
	snapTLSState := gotTLSState
	traceMu.Unlock()

	if err != nil {
		elapsed := time.Since(start)
		res.Ok = false
		res.LatencyMs = durationMs(elapsed)
		res.DNSMs = durationMs(snapDNSDur)
		res.TCPMs = durationMs(snapConnectDur)
		res.TLSMs = durationMs(snapTLSDur)
		res.TTFBMs = durationMs(elapsed)
		isTimeout := errors.Is(err, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) || isNetTimeout(err)
		if isTimeout {
			res.ErrorMessage = fmt.Sprintf("request timed out after %s", timeout)
		} else {
			res.ErrorMessage = err.Error()
		}
		meta := failureMeta{Error: res.ErrorMessage, Timeout: isTimeout}
		if snapTLSState != nil && len(snapTLSState.PeerCertificates) > 0 {
			leaf := snapTLSState.PeerCertificates[0]
			meta.TLSCN = leaf.Subject.CommonName
			meta.TLSIssuer = leaf.Issuer.String()
			exp := leaf.NotAfter.UTC()
			meta.TLSExpiry = &exp
			res.TLSExpiry = &exp
		}
		res.Meta = failureMetaJSON(meta)
		return
	}
	defer resp.Body.Close()

	if resp.TLS != nil {
		if len(resp.TLS.PeerCertificates) > 0 {
			exp := resp.TLS.PeerCertificates[0].NotAfter.UTC()
			res.TLSExpiry = &exp
		}
	}
	if !snapFirstByte.IsZero() {
		ttfbStart := snapRequestWritten
		if ttfbStart.IsZero() || ttfbStart.After(snapFirstByte) {
			ttfbStart = start
		}
		res.TTFBMs = durationMs(snapFirstByte.Sub(ttfbStart))
	} else {
		res.TTFBMs = durationMs(headersAt.Sub(start))
	}

	body, truncated, readErr := readLimited(resp.Body, maxHTTPBodyBytes)
	if readErr == nil && truncated {
		// Drain a bounded tail so the keep-alive connection can be reused.
		_, _ = io.Copy(io.Discard, io.LimitReader(resp.Body, maxDrainBytes))
	}
	doneAt := time.Now()
	transferRef := headersAt
	if !snapFirstByte.IsZero() {
		transferRef = snapFirstByte
	}
	res.LatencyMs = durationMs(doneAt.Sub(start))
	res.DNSMs = durationMs(snapDNSDur)
	res.TCPMs = durationMs(snapConnectDur)
	res.TLSMs = durationMs(snapTLSDur)
	res.TransferMs = durationMs(doneAt.Sub(transferRef))
	res.StatusCode = resp.StatusCode

	if readErr != nil {
		res.Ok = false
		if errors.Is(readErr, context.DeadlineExceeded) || errors.Is(reqCtx.Err(), context.DeadlineExceeded) {
			res.ErrorMessage = fmt.Sprintf("response body timed out after %s", timeout)
		} else {
			res.ErrorMessage = fmt.Sprintf("read response body: %v", readErr)
		}
		meta := buildHTTPMeta(resp, body, truncated)
		meta.Error = res.ErrorMessage
		res.Meta = failureMetaJSON(meta)
		return
	}

	assertionErr := evaluateHTTPAssertions(resp, body, *res, task.Assertions)
	if assertionErr != "" {
		res.Ok = false
		res.ErrorMessage = assertionErr
		meta := buildHTTPMeta(resp, body, truncated)
		meta.Error = assertionErr
		res.Meta = failureMetaJSON(meta)
		return
	}

	res.Ok = true
	res.ErrorMessage = ""
	res.Meta = nil
}

func isNetTimeout(err error) bool {
	var ne net.Error
	return errors.As(err, &ne) && ne.Timeout()
}

func buildHTTPMeta(resp *http.Response, body []byte, truncated bool) failureMeta {
	meta := failureMeta{
		ContentType: resp.Header.Get("Content-Type"),
		StatusCode:  resp.StatusCode,
		Snippet:     snippet(body),
		Truncated:   truncated,
	}
	if resp.TLS != nil && len(resp.TLS.PeerCertificates) > 0 {
		leaf := resp.TLS.PeerCertificates[0]
		meta.TLSCN = leaf.Subject.CommonName
		meta.TLSIssuer = leaf.Issuer.String()
		exp := leaf.NotAfter.UTC()
		meta.TLSExpiry = &exp
	}
	return meta
}

func evaluateHTTPAssertions(resp *http.Response, body []byte, res model.CheckResult, a model.Assertions) string {
	if len(a.StatusCodes) == 0 {
		if resp.StatusCode < 200 || resp.StatusCode > 299 {
			return fmt.Sprintf("unexpected status code %d (expected 2xx)", resp.StatusCode)
		}
	} else {
		ok := false
		for _, code := range a.StatusCodes {
			if resp.StatusCode == code {
				ok = true
				break
			}
		}
		if !ok {
			return fmt.Sprintf("unexpected status code %d (expected %v)", resp.StatusCode, a.StatusCodes)
		}
	}

	// MaxLatencyMs is evaluated by the consensus engine as a degraded state
	// rather than an availability failure, so the probe itself stays ok.

	bodyStr := string(body)
	if a.BodyContains != "" && !strings.Contains(bodyStr, a.BodyContains) {
		return fmt.Sprintf("body does not contain %q", a.BodyContains)
	}
	if a.BodyNotContain != "" && strings.Contains(bodyStr, a.BodyNotContain) {
		return fmt.Sprintf("body unexpectedly contains %q", a.BodyNotContain)
	}

	if a.JSONPath != "" {
		var doc any
		dec := json.NewDecoder(bytes.NewReader(body))
		dec.UseNumber()
		if err := dec.Decode(&doc); err != nil {
			return fmt.Sprintf("json_path %q: invalid JSON body: %v", a.JSONPath, err)
		}
		val, err := jsonPathLookup(doc, a.JSONPath)
		if err != nil {
			return err.Error()
		}
		if a.JSONEquals != nil && !jsonEqual(val, a.JSONEquals) {
			return fmt.Sprintf("json_path %q value %v does not equal expected %v", a.JSONPath, val, a.JSONEquals)
		}
	}

	for name, want := range a.HeadersContain {
		vals := resp.Header.Values(name)
		if len(vals) == 0 {
			return fmt.Sprintf("response header %q missing", name)
		}
		got := strings.Join(vals, ", ")
		if want != "" && !strings.Contains(strings.ToLower(got), strings.ToLower(want)) {
			return fmt.Sprintf("response header %q value %q does not contain %q", name, got, want)
		}
	}
	return ""
}
