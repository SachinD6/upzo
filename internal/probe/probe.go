// Package probe executes HTTP, TCP, DNS, TLS, ping, domain and heartbeat
// checks against monitor targets and produces normalized model.CheckResult values.
package probe

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"reflect"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/telemetry"
)

const (
	defaultTimeout      = 10 * time.Second
	maxHTTPBodyBytes    = 256 * 1024
	maxDrainBytes       = 64 * 1024
	metaSnippetMaxBytes = 512
)

// Runner executes probe checks. It is safe for concurrent use; HTTP transports
// are pooled per TLS verification mode.
type Runner struct {
	transports  transportPool
	rdapClient  *http.Client
	rdapBaseURL string
	rdapCache   *rdapTTLCache
}

// NewRunner constructs a probe runner.
func NewRunner() *Runner {
	return &Runner{
		rdapClient:  newRDAPClient(),
		rdapBaseURL: defaultRDAPBaseURL,
		rdapCache:   newRDAPTTLCache(defaultRDAPCacheTTL, defaultRDAPCacheMaxEntries),
	}
}

// CloseIdleConnections closes any idle pooled HTTP keep-alive connections.
func (r *Runner) CloseIdleConnections() {
	if r == nil {
		return
	}
	r.transports.closeIdle()
	if r.rdapClient != nil {
		r.rdapClient.CloseIdleConnections()
	}
}

// Execute runs a single check task and returns its normalized result. It never
// panics and always returns a result even when the probe fails.
func (r *Runner) Execute(ctx context.Context, task model.CheckTask) (res model.CheckResult) {
	if ctx == nil {
		ctx = context.Background()
	}
	if task.Region == "" {
		task.Region = "default"
	}
	res = model.CheckResult{
		Time:       time.Now().UTC(),
		MonitorID:  task.MonitorID,
		Region:     task.Region,
		FenceToken: task.FenceToken,
	}

	baseCtx := telemetry.ExtractTraceParent(ctx, task.TraceParent)
	spanCtx, span := telemetry.Tracer().Start(baseCtx, "probe."+string(task.Type))
	defer span.End()

	defer func() {
		res.TraceParent = telemetry.InjectTraceParent(spanCtx)
		if rec := recover(); rec != nil {
			res.Ok = false
			res.ErrorMessage = fmt.Sprintf("probe panic: %v", rec)
		}
	}()

	switch task.Type {
	case model.MonitorHTTP:
		r.runHTTP(spanCtx, task, &res)
	case model.MonitorTCP:
		r.runTCP(spanCtx, task, &res)
	case model.MonitorDNS:
		r.runDNS(spanCtx, task, &res)
	case model.MonitorTLS:
		r.runTLS(spanCtx, task, &res)
	case model.MonitorPing:
		r.runPing(spanCtx, task, &res)
	case model.MonitorDomain:
		r.runDomain(spanCtx, task, &res)
	default:
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("unsupported monitor type %q", task.Type)
	}
	if !res.Ok && len(res.Meta) == 0 {
		res.Meta = mustMeta(failureMeta{Error: res.ErrorMessage})
	}
	return res
}

func checkTimeout(task model.CheckTask) time.Duration {
	if task.TimeoutMs > 0 {
		return time.Duration(task.TimeoutMs) * time.Millisecond
	}
	return defaultTimeout
}

func timeoutContext(ctx context.Context, task model.CheckTask) (context.Context, context.CancelFunc) {
	return context.WithTimeout(ctx, checkTimeout(task))
}

// durationMs rounds positive sub-millisecond phase durations up to 1ms so
// phase timings remain visibly populated without skeleton timers.
func durationMs(d time.Duration) int {
	if d <= 0 {
		return 0
	}
	ms := int(d.Milliseconds())
	if ms == 0 {
		return 1
	}
	return ms
}

func failureMetaJSON(m failureMeta) json.RawMessage {
	m.Error = truncateString(m.Error, metaSnippetMaxBytes)
	m.Snippet = truncateString(m.Snippet, metaSnippetMaxBytes)
	return mustMeta(m)
}

func mustMeta(v any) json.RawMessage {
	b, err := json.Marshal(v)
	if err != nil {
		return nil
	}
	return b
}

func truncateString(s string, maxBytes int) string {
	if len(s) <= maxBytes {
		return s
	}
	s = s[:maxBytes]
	for len(s) > 0 && !utf8.ValidString(s) {
		s = s[:len(s)-1]
	}
	return s
}

func snippet(body []byte) string {
	if len(body) > metaSnippetMaxBytes {
		body = body[:metaSnippetMaxBytes]
	}
	return string(body)
}

func readLimited(r io.Reader, limit int) ([]byte, bool, error) {
	data, err := io.ReadAll(io.LimitReader(r, int64(limit)+1))
	if err != nil {
		return data, false, err
	}
	if len(data) > limit {
		return data[:limit], true, nil
	}
	return data, false, nil
}

var errNotFound = errors.New("not found")

func jsonPathLookup(v any, path string) (any, error) {
	if strings.TrimSpace(path) == "" {
		return nil, errors.New("empty json_path")
	}
	cur := v
	for _, part := range strings.Split(path, ".") {
		if part == "" {
			return nil, fmt.Errorf("invalid json_path %q", path)
		}
		switch node := cur.(type) {
		case map[string]any:
			next, ok := node[part]
			if !ok {
				return nil, fmt.Errorf("json_path %q: missing key %q", path, part)
			}
			cur = next
		case []any:
			idx, err := strconv.Atoi(part)
			if err != nil || idx < 0 || idx >= len(node) {
				return nil, fmt.Errorf("json_path %q: invalid array index %q", path, part)
			}
			cur = node[idx]
		default:
			return nil, fmt.Errorf("json_path %q: cannot traverse %q", path, part)
		}
	}
	return cur, nil
}

func jsonEqual(actual, expected any) bool {
	an, err1 := normalizeJSON(actual)
	en, err2 := normalizeJSON(expected)
	if err1 != nil || err2 != nil {
		return false
	}
	return reflect.DeepEqual(an, en)
}

func normalizeJSON(v any) (any, error) {
	raw, err := json.Marshal(v)
	if err != nil {
		return nil, err
	}
	var out any
	if err := json.Unmarshal(raw, &out); err != nil {
		return nil, err
	}
	return out, nil
}
