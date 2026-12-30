package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net"
	"net/http"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/SachinD6/upzo/internal/alerter"
	"github.com/SachinD6/upzo/internal/auth"
	"github.com/SachinD6/upzo/internal/config"
	"github.com/SachinD6/upzo/internal/events"
	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/store"
	"github.com/SachinD6/upzo/internal/yamlconfig"
	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"
	"github.com/go-chi/cors"
	"github.com/google/uuid"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

const AppVersion = "0.1.0"

// Checker executes an immediate out-of-band check for a monitor ("Check Now").
type Checker interface {
	ExecuteCheck(ctx context.Context, task model.CheckTask) model.CheckResult
}

// ChannelTester dispatches a synthetic test alert through a notification channel.
type ChannelTester interface {
	TestChannel(ctx context.Context, ch model.NotificationChannel) error
}

// ReadinessChecker verifies that dependent subsystems (e.g. queue) are ready.
type ReadinessChecker interface {
	Ready(ctx context.Context) error
}

// ResultProcessor evaluates a check result through the consensus engine.
type ResultProcessor func(ctx context.Context, r model.CheckResult) error

// ResultPublisher enqueues a check result for the writer/consensus pipeline.
type ResultPublisher interface {
	PublishResult(ctx context.Context, r model.CheckResult) error
}

type contextKey string

const userContextKey contextKey = "upzo_user"

// Options configures the HTTP API server dependencies.
type Options struct {
	Config          config.Config
	Store           *store.Store
	Hub             *events.Hub
	Checker         Checker
	ChannelTester   ChannelTester
	Readiness       ReadinessChecker
	ResultProcessor ResultProcessor
	ResultPublisher ResultPublisher
	Logger          *slog.Logger
}

// Server serves the Upzo REST API, SSE event stream, public status pages, and metrics.
type Server struct {
	cfg             config.Config
	store           *store.Store
	hub             *events.Hub
	checker         Checker
	channelTester   ChannelTester
	readiness       ReadinessChecker
	resultProcessor ResultProcessor
	resultPublisher ResultPublisher
	statusCache     *StatusCache
	badgeCache      *BadgeCache
	logger          *slog.Logger
	router          chi.Router
}

// NewServer constructs a configured Server with all routes and middleware mounted.
func NewServer(opts Options) *Server {
	logger := opts.Logger
	if logger == nil {
		logger = slog.Default()
	}
	hub := opts.Hub
	if hub == nil {
		hub = events.NewHub()
	}
	cacheTTL := opts.Config.PublicStatusCacheTTL
	if cacheTTL <= 0 {
		cacheTTL = 15 * time.Second
	}

	s := &Server{
		cfg:             opts.Config,
		store:           opts.Store,
		hub:             hub,
		checker:         opts.Checker,
		channelTester:   opts.ChannelTester,
		readiness:       opts.Readiness,
		resultProcessor: opts.ResultProcessor,
		resultPublisher: opts.ResultPublisher,
		statusCache:     NewStatusCache(cacheTTL),
		badgeCache:      NewBadgeCache(),
		logger:          logger,
	}
	s.router = s.buildRouter()
	return s
}

// Handler returns the root http.Handler.
func (s *Server) Handler() http.Handler {
	return s.router
}

// StatusCache exposes the cache instance so background workers can invalidate it on transitions.
func (s *Server) StatusCache() *StatusCache {
	return s.statusCache
}

// BadgeCache exposes the badge cache so background workers can invalidate it.
func (s *Server) BadgeCache() *BadgeCache {
	return s.badgeCache
}

// invalidateBadge drops cached badges; empty slug clears the whole cache
// (used when only a monitor ID, not its slug, is known).
func (s *Server) invalidateBadge(slug string) {
	if s.badgeCache != nil {
		s.badgeCache.Invalidate(slug)
	}
}

func (s *Server) buildRouter() chi.Router {
	r := chi.NewRouter()

	r.Use(middleware.RequestID)
	r.Use(middleware.Recoverer)
	r.Use(s.requestLogger)
	r.Use(compressUnlessSSE())
	r.Use(cors.Handler(cors.Options{
		AllowedOrigins:   s.cfg.CORSOrigins,
		AllowedMethods:   []string{"GET", "POST", "PUT", "PATCH", "DELETE", "OPTIONS"},
		AllowedHeaders:   []string{"Accept", "Authorization", "Content-Type", "If-None-Match"},
		ExposedHeaders:   []string{"ETag", "X-Upzo-Cache"},
		AllowCredentials: true,
		MaxAge:           300,
	}))

	// Observability & health endpoints (unauthenticated)
	r.Get("/healthz", s.handleHealthz)
	r.Get("/readyz", s.handleReadyz)
	r.Handle("/metrics", promhttp.Handler())

	r.Route("/api/v1", func(r chi.Router) {
		// Unauthenticated auth endpoints
		r.Route("/auth", func(r chi.Router) {
			r.Get("/setup", s.handleAuthSetupStatus)
			r.Post("/setup", s.handleAuthSetup)
			r.Post("/login", s.handleAuthLogin)
			r.Post("/logout", s.handleAuthLogout)
			r.Get("/me", s.handleAuthMe)
			r.Post("/2fa/verify", s.handleTOTPVerify)
		})

		// Inbound heartbeat / cron pings (unauthenticated)
		r.Get("/heartbeat/{token}", s.handleHeartbeat)
		r.Post("/heartbeat/{token}", s.handleHeartbeat)

		// Public status page & SVG badges (unauthenticated, cached)
		r.Route("/public", func(r chi.Router) {
			r.Get("/status/confirm", s.handleConfirmSubscriber)
			r.Get("/status/unsubscribe", s.handleUnsubscribeSubscriber)
			r.Get("/status/{slug}", s.handlePublicStatus)
			r.Post("/status/{slug}/unlock", s.handlePublicUnlock)
			r.Post("/status/{slug}/subscribe", s.handlePublicSubscribe)
			r.Get("/status/{slug}/rss.xml", s.handlePublicRSS)
			r.Get("/badge/{monitorSlug}", s.handlePublicBadge)
			r.Get("/custom-domain", s.handlePublicCustomDomain)
		})

		// Remote private probe agent endpoints (probe-token authenticated)
		r.Route("/probe-agent", func(r chi.Router) {
			r.Use(s.requireProbeToken)
			r.Get("/monitors", s.handleProbeAgentMonitors)
			r.Post("/results", s.handleProbeAgentResults)
		})

		// Protected admin/dashboard API
		r.Group(func(r chi.Router) {
			r.Use(s.requireAuth)
			r.Use(requireRole)

			r.Post("/auth/2fa/setup", s.handleTOTPSetup)
			r.Post("/auth/2fa/enable", s.handleTOTPEnable)
			r.Post("/auth/2fa/disable", s.handleTOTPDisable)

			r.Route("/users", func(r chi.Router) {
				r.Get("/", s.handleListUsers)
				r.Post("/", s.handleCreateUser)
				r.Delete("/{id}", s.handleDeleteUser)
			})

			r.Get("/overview", s.handleOverview)
			r.Get("/events", s.handleSSE)

			r.Route("/monitors", func(r chi.Router) {
				r.Get("/", s.handleListMonitors)
				r.Post("/", s.handleCreateMonitor)
				r.Post("/import", s.handleImportMonitors)
				r.Get("/{id}", s.handleGetMonitor)
				r.Put("/{id}", s.handleUpdateMonitor)
				r.Delete("/{id}", s.handleDeleteMonitor)
				r.Post("/{id}/pause", s.handlePauseMonitor)
				r.Post("/{id}/check", s.handleCheckMonitorNow)
			})

			r.Route("/incidents", func(r chi.Router) {
				r.Get("/", s.handleListIncidents)
				r.Post("/", s.handleCreateIncident)
				r.Get("/{id}", s.handleGetIncident)
				r.Post("/{id}/updates", s.handleAddIncidentUpdate)
				r.Post("/{id}/ack", s.handleAckIncident)
			})

			r.Route("/maintenance", func(r chi.Router) {
				r.Get("/", s.handleListMaintenance)
				r.Post("/", s.handleCreateMaintenance)
				r.Delete("/{id}", s.handleDeleteMaintenance)
			})

			r.Route("/channels", func(r chi.Router) {
				r.Get("/", s.handleListChannels)
				r.Post("/", s.handleCreateChannel)
				r.Put("/{id}", s.handleUpdateChannel)
				r.Delete("/{id}", s.handleDeleteChannel)
				r.Post("/{id}/test", s.handleTestChannel)
			})

			r.Route("/status-pages", func(r chi.Router) {
				r.Get("/", s.handleListStatusPages)
				r.Post("/", s.handleCreateStatusPage)
				r.Put("/{id}", s.handleUpdateStatusPage)
				r.Delete("/{id}", s.handleDeleteStatusPage)
			})

			r.Route("/probes", func(r chi.Router) {
				r.Get("/", s.handleListProbes)
				r.Post("/", s.handleCreateProbe)
				r.Delete("/{id}", s.handleDeleteProbe)
			})

			r.Route("/api-keys", func(r chi.Router) {
				r.Get("/", s.handleListAPIKeys)
				r.Post("/", s.handleCreateAPIKey)
				r.Delete("/{id}", s.handleDeleteAPIKey)
			})

			r.Route("/config/yaml", func(r chi.Router) {
				r.Get("/", s.handleExportYAML)
				r.Post("/", s.handleSyncYAML)
			})
		})
	})

	return r
}

// dummyArgon2Hash is verified on login attempts for unknown emails to avoid
// account-existence timing side channels.
var dummyArgon2Hash, _ = auth.HashPassword("upzo-dummy-timing-guard-password")

// ipLimiter bounds tracked IPs so a scan/DDoS cannot grow the map forever.
// Expired buckets are evicted lazily at most once per cleanupInterval (and
// whenever the map exceeds maxIPs); if still full, the stalest IP is evicted
// to make room for the new one.
const (
	defaultIPLimiterMaxIPs       = 4096
	defaultIPLimiterCleanupEvery = time.Minute
)

type ipLimiter struct {
	mu              sync.Mutex
	buckets         map[string][]time.Time
	limit           int
	window          time.Duration
	maxIPs          int
	cleanupInterval time.Duration
	lastCleanup     time.Time
	nowFn           func() time.Time
}

func newIPLimiter(limit int, window time.Duration) *ipLimiter {
	return &ipLimiter{
		buckets:         make(map[string][]time.Time),
		limit:           limit,
		window:          window,
		maxIPs:          defaultIPLimiterMaxIPs,
		cleanupInterval: defaultIPLimiterCleanupEvery,
		lastCleanup:     time.Now(),
		nowFn:           time.Now,
	}
}

// cleanupLocked evicts IPs whose hits have all expired. Caller holds mu.
func (l *ipLimiter) cleanupLocked(now time.Time) {
	cutoff := now.Add(-l.window)
	for ip, hits := range l.buckets {
		kept := hits[:0]
		for _, t := range hits {
			if t.After(cutoff) {
				kept = append(kept, t)
			}
		}
		if len(kept) == 0 {
			delete(l.buckets, ip)
		} else {
			l.buckets[ip] = kept
		}
	}
	l.lastCleanup = now
}

// evictStalestLocked removes the IP whose most recent hit is oldest. Caller holds mu.
func (l *ipLimiter) evictStalestLocked() {
	var stalestIP string
	var stalest time.Time
	for ip, hits := range l.buckets {
		if len(hits) == 0 {
			stalestIP = ip
			break
		}
		last := hits[len(hits)-1]
		if stalestIP == "" || last.Before(stalest) {
			stalestIP, stalest = ip, last
		}
	}
	if stalestIP != "" {
		delete(l.buckets, stalestIP)
	}
}

var trustedProxyCIDRs = loadTrustedProxyCIDRs()

func loadTrustedProxyCIDRs() []*net.IPNet {
	raw := strings.TrimSpace(os.Getenv("UPZO_TRUSTED_PROXIES"))
	if raw == "" {
		return nil
	}
	var out []*net.IPNet
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if part == "" {
			continue
		}
		if !strings.Contains(part, "/") {
			if ip := net.ParseIP(part); ip != nil {
				bits := 128
				if ip.To4() != nil {
					bits = 32
				}
				part = fmt.Sprintf("%s/%d", ip.String(), bits)
			}
		}
		if _, ipNet, err := net.ParseCIDR(part); err == nil {
			out = append(out, ipNet)
		}
	}
	return out
}

func isTrustedProxy(ipStr string, cidrs []*net.IPNet) bool {
	if len(cidrs) == 0 {
		return false
	}
	ip := net.ParseIP(strings.TrimSpace(ipStr))
	if ip == nil {
		return false
	}
	for _, n := range cidrs {
		if n.Contains(ip) {
			return true
		}
	}
	return false
}

// clientIP returns r.RemoteAddr's host, consulting X-Forwarded-For right-to-left
// ONLY when the immediate peer is inside UPZO_TRUSTED_PROXIES.
func clientIP(r *http.Request) string {
	remote := r.RemoteAddr
	if host, _, err := net.SplitHostPort(remote); err == nil {
		remote = host
	}
	if !isTrustedProxy(remote, trustedProxyCIDRs) {
		return remote
	}
	xff := r.Header.Get("X-Forwarded-For")
	if xff == "" {
		return remote
	}
	parts := strings.Split(xff, ",")
	for i := len(parts) - 1; i >= 0; i-- {
		ip := strings.TrimSpace(parts[i])
		if ip == "" {
			continue
		}
		if !isTrustedProxy(ip, trustedProxyCIDRs) {
			return ip
		}
	}
	return remote
}

func (l *ipLimiter) allow(r *http.Request) bool {
	return l.allowKey(clientIP(r))
}

func (l *ipLimiter) allowKey(ip string) bool {
	nowFn := l.nowFn
	if nowFn == nil {
		nowFn = time.Now
	}
	now := nowFn()
	cutoff := now.Add(-l.window)

	l.mu.Lock()
	defer l.mu.Unlock()
	if l.maxIPs <= 0 {
		l.maxIPs = defaultIPLimiterMaxIPs
	}
	if l.cleanupInterval <= 0 {
		l.cleanupInterval = defaultIPLimiterCleanupEvery
	}
	// Lazy periodic cleanup, or immediately when over the cap.
	if len(l.buckets) > l.maxIPs || now.Sub(l.lastCleanup) >= l.cleanupInterval {
		l.cleanupLocked(now)
	}
	if _, tracked := l.buckets[ip]; !tracked {
		for len(l.buckets) >= l.maxIPs {
			l.evictStalestLocked()
		}
	}
	hits := l.buckets[ip]
	kept := hits[:0]
	for _, t := range hits {
		if t.After(cutoff) {
			kept = append(kept, t)
		}
	}
	if len(kept) >= l.limit {
		if len(kept) == 0 {
			delete(l.buckets, ip)
		} else {
			l.buckets[ip] = kept
		}
		return false
	}
	l.buckets[ip] = append(kept, now)
	return true
}

var (
	authLimiter      = newIPLimiter(20, time.Minute)
	subscribeLimiter = newIPLimiter(10, time.Minute)
	unlockLimiter    = newIPLimiter(10, time.Minute)
)

// compressUnlessSSE applies gzip compression everywhere except the SSE
// stream (which must flush immediately), HEAD/204/304 responses (which must
// not carry a gzip trailer per RFC 9110), and weakens strong ETags when gzipped.
func compressUnlessSSE() func(http.Handler) http.Handler {
	compress := middleware.Compress(5,
		"application/json",
		"application/rss+xml",
		"application/atom+xml",
		"application/xml",
		"image/svg+xml",
		"text/html",
		"text/plain",
		"text/css",
		"text/javascript",
		"application/javascript",
		"text/xml",
		"text/yaml",
		"application/yaml",
	)
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method == http.MethodHead ||
				r.URL.Path == "/api/v1/events" ||
				strings.Contains(r.Header.Get("Accept"), "text/event-stream") ||
				r.Header.Get("If-None-Match") != "" {
				next.ServeHTTP(w, r)
				return
			}
			ww := &weakETagResponseWriter{ResponseWriter: w}
			compress(next).ServeHTTP(ww, r)
		})
	}
}

type weakETagResponseWriter struct {
	http.ResponseWriter
	wroteHeader bool
}

func (w *weakETagResponseWriter) WriteHeader(code int) {
	if !w.wroteHeader {
		w.wroteHeader = true
		if w.Header().Get("Content-Encoding") == "gzip" {
			if etag := w.Header().Get("ETag"); etag != "" && !strings.HasPrefix(etag, "W/") {
				w.Header().Set("ETag", "W/"+etag)
			}
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *weakETagResponseWriter) Write(p []byte) (int, error) {
	if !w.wroteHeader {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *weakETagResponseWriter) Unwrap() http.ResponseWriter {
	return w.ResponseWriter
}

func (s *Server) requestLogger(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/healthz" || r.URL.Path == "/metrics" {
			next.ServeHTTP(w, r)
			return
		}
		start := time.Now()
		ww := middleware.NewWrapResponseWriter(w, r.ProtoMajor)
		next.ServeHTTP(ww, r)
		logPath := r.URL.Path
		if strings.HasPrefix(logPath, "/api/v1/heartbeat/") {
			logPath = "/api/v1/heartbeat/***"
		}
		s.logger.Info("http",
			"method", r.Method,
			"path", logPath,
			"status", ww.Status(),
			"duration_ms", time.Since(start).Milliseconds(),
			"req_id", middleware.GetReqID(r.Context()),
		)
	})
}

// ---------------------------------------------------------------------------
// Auth Middleware & Helpers
// ---------------------------------------------------------------------------

const authMethodContextKey contextKey = "upzo_auth_method"

func (s *Server) authenticateWithMethod(r *http.Request) (model.User, string, bool) {
	if tok, ok := auth.ExtractBearerToken(r); ok {
		u, err := s.store.VerifyAPIKey(r.Context(), auth.HashToken(tok))
		if err == nil {
			return u, "api_key", true
		}
	}
	if tok, ok := auth.ExtractSessionToken(r); ok {
		u, err := s.store.GetUserBySessionHash(r.Context(), auth.HashToken(tok))
		if err == nil {
			return u, "session", true
		}
	}
	return model.User{}, "", false
}

func (s *Server) authenticate(r *http.Request) (model.User, bool) {
	u, _, ok := s.authenticateWithMethod(r)
	return u, ok
}

func currentAuthMethod(r *http.Request) string {
	if m, ok := r.Context().Value(authMethodContextKey).(string); ok {
		return m
	}
	return ""
}

func (s *Server) requireAuth(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		u, method, ok := s.authenticateWithMethod(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "authentication required")
			return
		}
		ctx := context.WithValue(r.Context(), userContextKey, u)
		ctx = context.WithValue(ctx, authMethodContextKey, method)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

// roleAllows is the single role rule enforced after requireAuth: admins may do
// everything, members may do everything except user management and writes to
// API keys or probe tokens, and viewers (or unknown roles) are read-only apart
// from logout and their own 2FA endpoints.
func pathIs(path, prefix string) bool {
	return path == prefix || strings.HasPrefix(path, prefix+"/")
}

func roleAllows(u model.User, method, path string) bool {
	path = strings.TrimSuffix(path, "/")
	readOnly := method == http.MethodGet || method == http.MethodHead || method == http.MethodOptions
	switch u.Role {
	case "admin":
		return true
	case "member":
		return memberAllows(path, readOnly)
	default:
		return viewerAllows(path, readOnly)
	}
}

func memberAllows(path string, readOnly bool) bool {
	if pathIs(path, "/api/v1/users") {
		return false
	}
	if (pathIs(path, "/api/v1/api-keys") || pathIs(path, "/api/v1/probes")) && !readOnly {
		return false
	}
	return true
}

func viewerAllows(path string, readOnly bool) bool {
	if pathIs(path, "/api/v1/users") {
		return false
	}
	if readOnly {
		return true
	}
	switch path {
	case "/api/v1/auth/2fa/setup", "/api/v1/auth/2fa/enable", "/api/v1/auth/2fa/disable", "/api/v1/auth/logout":
		return true
	default:
		return false
	}
}

func requireRole(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if !roleAllows(currentUser(r), r.Method, r.URL.Path) {
			writeError(w, http.StatusForbidden, "insufficient permissions")
			return
		}
		next.ServeHTTP(w, r)
	})
}

const probeNodeContextKey contextKey = "upzo_probe_node"

func (s *Server) requireProbeToken(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		tok, ok := auth.ExtractBearerToken(r)
		if !ok {
			writeError(w, http.StatusUnauthorized, "probe token required")
			return
		}
		probe, err := s.store.GetProbeByTokenHash(r.Context(), auth.HashToken(tok))
		if err != nil {
			writeError(w, http.StatusUnauthorized, "invalid probe token")
			return
		}
		_ = s.store.TouchProbeByID(r.Context(), probe.ID, r.Header.Get("X-Upzo-Version"))
		ctx := context.WithValue(r.Context(), probeNodeContextKey, probe)
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}

func currentProbe(r *http.Request) model.ProbeNode {
	if p, ok := r.Context().Value(probeNodeContextKey).(model.ProbeNode); ok {
		return p
	}
	return model.ProbeNode{}
}

func (s *Server) handleProbeAgentMonitors(w http.ResponseWriter, r *http.Request) {
	probe := currentProbe(r)
	all, err := s.store.ListMonitors(r.Context(), store.MonitorFilter{})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	monitors := make([]model.Monitor, 0, len(all))
	for _, m := range all {
		if m.Paused || m.Type == model.MonitorHeartbeat {
			continue
		}
		for _, region := range m.Regions {
			if region == probe.Region {
				monitors = append(monitors, m)
				break
			}
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"region":   probe.Region,
		"probe_id": probe.ID,
		"monitors": monitors,
	})
}

func (s *Server) handleProbeAgentResults(w http.ResponseWriter, r *http.Request) {
	probe := currentProbe(r)
	var result model.CheckResult
	if err := decodeJSON(r, &result); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if result.MonitorID == uuid.Nil {
		writeError(w, http.StatusBadRequest, "monitor_id is required")
		return
	}
	mon, err := s.store.GetMonitor(r.Context(), result.MonitorID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if mon.Type == model.MonitorHeartbeat {
		writeError(w, http.StatusBadRequest, "heartbeat monitors do not accept probe agent results")
		return
	}
	allowed := false
	for _, region := range mon.Regions {
		if region == probe.Region {
			allowed = true
			break
		}
	}
	if !allowed {
		writeError(w, http.StatusForbidden, "probe region is not configured for this monitor")
		return
	}
	if mon.Paused {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "skipped": "paused"})
		return
	}
	if result.Time.IsZero() {
		result.Time = time.Now().UTC()
	}
	result.Region = probe.Region
	if s.resultPublisher != nil {
		if err := s.resultPublisher.PublishResult(r.Context(), result); err != nil {
			s.logger.Warn("probe agent result publish failed", "monitor_id", result.MonitorID, "err", err)
			writeError(w, http.StatusServiceUnavailable, "failed to enqueue check result")
			return
		}
	} else if err := s.store.RecordCheckResult(r.Context(), result); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func currentUser(r *http.Request) model.User {
	if u, ok := r.Context().Value(userContextKey).(model.User); ok {
		return u
	}
	return model.User{}
}

// ---------------------------------------------------------------------------
// Health & Observability
// ---------------------------------------------------------------------------

func (s *Server) handleHealthz(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, map[string]any{
		"status":  "ok",
		"queue":   s.cfg.QueueDriver,
		"role":    s.cfg.Role,
		"version": AppVersion,
	})
}

func (s *Server) handleReadyz(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 3*time.Second)
	defer cancel()

	if err := s.store.Ping(ctx); err != nil {
		writeError(w, http.StatusServiceUnavailable, "database unavailable: "+err.Error())
		return
	}
	if s.readiness != nil {
		if err := s.readiness.Ready(ctx); err != nil {
			writeError(w, http.StatusServiceUnavailable, "dependency unavailable: "+err.Error())
			return
		}
	}
	writeJSON(w, http.StatusOK, map[string]any{"status": "ready"})
}

// ---------------------------------------------------------------------------
// Auth Handlers
// ---------------------------------------------------------------------------

func (s *Server) issueSession(ctx context.Context, w http.ResponseWriter, userID uuid.UUID) error {
	token, tokHash, err := auth.GenerateSessionToken()
	if err != nil {
		return err
	}
	expiresAt := time.Now().UTC().Add(auth.DefaultSessionTTL)
	if err := s.store.CreateSession(ctx, tokHash, userID, expiresAt); err != nil {
		return err
	}
	auth.SetSessionCookie(w, token, expiresAt, s.cfg.CookieSecure)
	return nil
}

func (s *Server) handleAuthSetupStatus(w http.ResponseWriter, r *http.Request) {
	count, err := s.store.CountUsers(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"needs_setup": count == 0})
}

func (s *Server) handleAuthSetup(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.allow(r) {
		writeError(w, http.StatusTooManyRequests, "too many setup attempts, please wait")
		return
	}

	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(body.Email) == "" || strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "email and name are required")
		return
	}

	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	user, err := s.store.SetupAdmin(r.Context(), body.Email, body.Name, hash)
	if err != nil {
		if errors.Is(err, store.ErrConflict) {
			writeError(w, http.StatusConflict, "setup already completed")
			return
		}
		writeStoreError(w, err)
		return
	}

	if err := s.issueSession(r.Context(), w, user.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	writeJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (s *Server) handleAuthLogin(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.allow(r) {
		writeError(w, http.StatusTooManyRequests, "too many login attempts, please wait")
		return
	}
	var body struct {
		Email    string `json:"email"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}

	u, err := s.store.GetUserByEmail(r.Context(), body.Email)
	if err != nil {
		_, _ = auth.VerifyPassword(body.Password, dummyArgon2Hash)
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}
	ok, err := auth.VerifyPassword(body.Password, u.PasswordHash)
	if err != nil || !ok {
		writeError(w, http.StatusUnauthorized, "invalid email or password")
		return
	}

	if u.TOTPEnabled && u.TOTPSecret != "" {
		pendingToken, pendingHash, err := auth.GeneratePendingLoginToken()
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to create session")
			return
		}
		expiresAt := time.Now().UTC().Add(auth.PendingLoginTTL)
		if err := s.store.CreatePendingLogin(r.Context(), pendingHash, u.ID, expiresAt); err != nil {
			writeError(w, http.StatusInternalServerError, "failed to persist session")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"needs_2fa": true, "pending_token": pendingToken})
		return
	}

	if err := s.issueSession(r.Context(), w, u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}

	writeJSON(w, http.StatusOK, map[string]any{"user": u.User})
}

func (s *Server) handleAuthLogout(w http.ResponseWriter, r *http.Request) {
	if tok, ok := auth.ExtractSessionToken(r); ok {
		_ = s.store.DeleteSession(r.Context(), auth.HashToken(tok))
	}
	auth.ClearSessionCookie(w, s.cfg.CookieSecure)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

func (s *Server) handleAuthMe(w http.ResponseWriter, r *http.Request) {
	u, ok := s.authenticate(r)
	if !ok {
		writeError(w, http.StatusUnauthorized, "not authenticated")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u})
}

func (s *Server) handleListUsers(w http.ResponseWriter, r *http.Request) {
	users, err := s.store.ListUsers(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"users": users})
}

func (s *Server) handleCreateUser(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Email    string `json:"email"`
		Name     string `json:"name"`
		Password string `json:"password"`
		Role     string `json:"role"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	email := strings.TrimSpace(body.Email)
	name := strings.TrimSpace(body.Name)
	if !strings.Contains(email, "@") || name == "" {
		writeError(w, http.StatusBadRequest, "valid email and name are required")
		return
	}
	role := strings.TrimSpace(body.Role)
	if role == "" {
		role = "member"
	}
	switch role {
	case "admin", "member", "viewer":
	default:
		writeError(w, http.StatusBadRequest, "role must be admin, member, or viewer")
		return
	}
	hash, err := auth.HashPassword(body.Password)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	user, err := s.store.CreateUser(r.Context(), email, name, hash, role)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"user": user})
}

func (s *Server) handleDeleteUser(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteUser(r.Context(), id); err != nil {
		if errors.Is(err, store.ErrLastAdmin) {
			writeError(w, http.StatusConflict, "cannot delete the last admin")
			return
		}
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTOTPSetup(w http.ResponseWriter, r *http.Request) {
	if currentAuthMethod(r) == "api_key" {
		writeError(w, http.StatusForbidden, "2FA cannot be managed with an API key")
		return
	}
	u := currentUser(r)
	if !authLimiter.allowKey("totp-user:" + u.ID.String()) {
		writeError(w, http.StatusTooManyRequests, "too many 2FA requests, please wait")
		return
	}
	full, err := s.store.GetUserAuthByID(r.Context(), u.ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if full.TOTPEnabled {
		var body struct {
			Password string `json:"password"`
			Code     string `json:"code"`
		}
		if r.Body != nil {
			_ = json.NewDecoder(io.LimitReader(r.Body, 4096)).Decode(&body)
		}
		pwOK, _ := auth.VerifyPassword(body.Password, full.PasswordHash)
		curSecret, decErr := auth.DecryptTOTPSecret(full.TOTPSecret)
		step, codeOK := int64(0), false
		if decErr == nil {
			step, codeOK = auth.VerifyTOTPStep(curSecret, body.Code, time.Now().UTC())
		}
		if !pwOK || !codeOK {
			writeError(w, http.StatusUnauthorized, "password and current 2FA code required to replace 2FA")
			return
		}
		if consumed, err := s.store.ConsumeTOTPStep(r.Context(), u.ID, step); err != nil {
			writeStoreError(w, err)
			return
		} else if !consumed {
			writeError(w, http.StatusUnauthorized, "code already used, wait for the next code")
			return
		}
	}
	secret, err := auth.GenerateTOTPSecret()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate totp secret")
		return
	}
	stored, err := auth.EncryptTOTPSecret(secret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to encrypt totp secret")
		return
	}
	if err := s.store.SetTOTPPendingSecret(r.Context(), u.ID, stored); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"secret":      secret,
		"otpauth_url": auth.OTPAuthURL(u.Email, secret),
	})
}

func (s *Server) handleTOTPEnable(w http.ResponseWriter, r *http.Request) {
	if currentAuthMethod(r) == "api_key" {
		writeError(w, http.StatusForbidden, "2FA cannot be managed with an API key")
		return
	}
	if !authLimiter.allow(r) || !authLimiter.allowKey("totp-user:"+currentUser(r).ID.String()) {
		writeError(w, http.StatusTooManyRequests, "too many verification attempts, please wait")
		return
	}
	var body struct {
		Code string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := s.store.GetUserAuthByID(r.Context(), currentUser(r).ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if u.TOTPPendingSecret == "" {
		writeError(w, http.StatusBadRequest, "2FA setup has not been started")
		return
	}
	secret, err := auth.DecryptTOTPSecret(u.TOTPPendingSecret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read pending totp secret")
		return
	}
	step, ok := auth.VerifyTOTPStep(secret, body.Code, time.Now().UTC())
	if !ok {
		writeError(w, http.StatusUnauthorized, "invalid code")
		return
	}
	if err := s.store.EnableTOTP(r.Context(), u.ID, step); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "totp_enabled": true})
}

func (s *Server) handleTOTPDisable(w http.ResponseWriter, r *http.Request) {
	if currentAuthMethod(r) == "api_key" {
		writeError(w, http.StatusForbidden, "2FA cannot be managed with an API key")
		return
	}
	if !authLimiter.allow(r) || !authLimiter.allowKey("totp-user:"+currentUser(r).ID.String()) {
		writeError(w, http.StatusTooManyRequests, "too many verification attempts, please wait")
		return
	}
	var body struct {
		Code     string `json:"code"`
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	u, err := s.store.GetUserAuthByID(r.Context(), currentUser(r).ID)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if u.TOTPEnabled {
		if body.Password != "" {
			if ok, _ := auth.VerifyPassword(body.Password, u.PasswordHash); !ok {
				writeError(w, http.StatusUnauthorized, "invalid password")
				return
			}
		}
		secret, err := auth.DecryptTOTPSecret(u.TOTPSecret)
		if err != nil {
			writeError(w, http.StatusInternalServerError, "failed to read totp secret")
			return
		}
		step, ok := auth.VerifyTOTPStep(secret, body.Code, time.Now().UTC())
		if !ok {
			writeError(w, http.StatusUnauthorized, "invalid code")
			return
		}
		consumed, err := s.store.ConsumeTOTPStep(r.Context(), u.ID, step)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		if !consumed {
			writeError(w, http.StatusUnauthorized, "code already used, wait for the next code")
			return
		}
	}
	if err := s.store.DisableTOTP(r.Context(), u.ID); err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "totp_enabled": false})
}

func (s *Server) handleTOTPVerify(w http.ResponseWriter, r *http.Request) {
	if !authLimiter.allow(r) {
		writeError(w, http.StatusTooManyRequests, "too many verification attempts, please wait")
		return
	}
	var body struct {
		PendingToken string `json:"pending_token"`
		Code         string `json:"code"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	token := strings.TrimSpace(body.PendingToken)
	if token == "" {
		writeError(w, http.StatusUnauthorized, "invalid or expired token")
		return
	}
	tokenHash := auth.HashToken(token)
	u, err := s.store.GetPendingLoginUser(r.Context(), tokenHash)
	if err != nil || !u.TOTPEnabled || u.TOTPSecret == "" {
		writeError(w, http.StatusUnauthorized, "invalid or expired token")
		return
	}
	secret, err := auth.DecryptTOTPSecret(u.TOTPSecret)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to read totp secret")
		return
	}
	step, ok := auth.VerifyTOTPStep(secret, body.Code, time.Now().UTC())
	if !ok {
		_ = s.store.RecordFailedPendingLogin(r.Context(), tokenHash, 5)
		writeError(w, http.StatusUnauthorized, "invalid code")
		return
	}
	consumed, err := s.store.ConsumePendingLogin(r.Context(), tokenHash, u.ID, step)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if !consumed {
		writeError(w, http.StatusUnauthorized, "invalid, expired, or replayed code")
		return
	}
	if err := s.issueSession(r.Context(), w, u.ID); err != nil {
		writeError(w, http.StatusInternalServerError, "failed to create session")
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"user": u.User})
}

// ---------------------------------------------------------------------------
// Dashboard Overview
// ---------------------------------------------------------------------------

func (s *Server) handleOverview(w http.ResponseWriter, r *http.Request) {
	ov, err := s.store.GetOverview(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, ov)
}

// ---------------------------------------------------------------------------
// Monitors
// ---------------------------------------------------------------------------

func (s *Server) handleListMonitors(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	monitors, err := s.store.ListMonitors(r.Context(), store.MonitorFilter{
		Status: q.Get("status"),
		Tag:    q.Get("tag"),
		Query:  q.Get("q"),
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"monitors": monitors})
}

func (s *Server) handleCreateMonitor(w http.ResponseWriter, r *http.Request) {
	var input model.Monitor
	if err := decodeJSON(r, &input); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.store.CreateMonitor(r.Context(), input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	s.invalidateBadge(created.Slug)
	s.hub.Publish("monitor_status", created)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleGetMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	detail, err := s.store.GetMonitorDetail(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, detail)
}

func (s *Server) handleUpdateMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	var input model.Monitor
	if err := json.Unmarshal(raw, &input); err != nil {
		writeError(w, http.StatusBadRequest, "invalid JSON body: "+err.Error())
		return
	}
	var probe struct {
		Paused *bool `json:"paused"`
	}
	_ = json.Unmarshal(raw, &probe)
	if probe.Paused == nil {
		if existing, err := s.store.GetMonitor(r.Context(), id); err == nil {
			input.Paused = existing.Paused
		}
	}
	updated, err := s.store.UpdateMonitor(r.Context(), id, input)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	s.invalidateBadge("") // clear all: the slug itself may have changed
	s.hub.Publish("monitor_status", updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteMonitor(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	s.invalidateBadge("")
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handlePauseMonitor(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Paused *bool `json:"paused"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}

	var target bool
	if body.Paused != nil {
		target = *body.Paused
	} else {
		cur, err := s.store.GetMonitor(r.Context(), id)
		if err != nil {
			writeStoreError(w, err)
			return
		}
		target = !cur.Paused
	}

	updated, err := s.store.SetMonitorPaused(r.Context(), id, target)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	s.invalidateBadge(updated.Slug)
	s.hub.Publish("monitor_status", updated)
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleCheckMonitorNow(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.checker == nil {
		writeError(w, http.StatusServiceUnavailable, "probe checker is not enabled on this node")
		return
	}
	m, err := s.store.GetMonitor(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if m.Type == model.MonitorHeartbeat {
		writeError(w, http.StatusBadRequest, "heartbeat monitors receive inbound pings and cannot be actively probed")
		return
	}

	region := s.cfg.Region
	if len(m.Regions) > 0 && m.Regions[0] != "" {
		region = m.Regions[0]
	}
	task := model.CheckTask{
		TaskID:          "manual-" + uuid.NewString(),
		MonitorID:       m.ID,
		MonitorName:     m.Name,
		Type:            m.Type,
		Target:          m.Target,
		Method:          m.Method,
		Headers:         m.Headers,
		Body:            m.Body,
		TimeoutMs:       m.TimeoutMs,
		Assertions:      m.Assertions,
		Region:          region,
		FollowRedirects: m.FollowRedirects,
		VerifyTLS:       m.VerifyTLS,
		DNSRecordType:   m.DNSRecordType,
		DNSExpected:     m.DNSExpected,
		TLSWarnDays:     m.TLSWarnDays,
		ScheduledAt:     time.Now().UTC(),
	}

	ctx, cancel := context.WithTimeout(r.Context(), time.Duration(m.TimeoutMs)*time.Millisecond+2*time.Second)
	defer cancel()
	result := s.checker.ExecuteCheck(ctx, task)
	if result.Time.IsZero() {
		result.Time = time.Now().UTC()
	}
	if result.MonitorID == uuid.Nil {
		result.MonitorID = m.ID
	}
	if result.Region == "" {
		result.Region = region
	}

	if err := s.store.RecordCheckResult(r.Context(), result); err != nil {
		s.logger.Warn("failed to persist manual check result", "monitor_id", m.ID, "err", err)
	}
	s.hub.Publish("check_result", result)
	s.statusCache.Invalidate("")
	writeJSON(w, http.StatusOK, result)
}

func (s *Server) handleHeartbeat(w http.ResponseWriter, r *http.Request) {
	w.Header().Set("Cache-Control", "no-store")
	token := chi.URLParam(r, "token")
	now := time.Now().UTC()
	m, err := s.store.RecordHeartbeat(r.Context(), token)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if s.resultProcessor != nil {
		result := model.CheckResult{
			Time:       now,
			MonitorID:  m.ID,
			Region:     "inbound",
			Ok:         true,
			StatusCode: 200,
			LatencyMs:  0,
			Meta:       json.RawMessage(`{"heartbeat":true}`),
		}
		if err := s.resultProcessor(r.Context(), result); err != nil {
			s.logger.Warn("heartbeat consensus evaluation failed", "monitor_id", m.ID, "err", err)
		}
		if updated, err := s.store.GetMonitor(r.Context(), m.ID); err == nil {
			m = updated
		}
	}
	s.statusCache.Invalidate("")
	s.hub.Publish("monitor_status", m)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true, "monitor_id": m.ID, "status": m.Status})
}

// ---------------------------------------------------------------------------
// Incidents
// ---------------------------------------------------------------------------

func (s *Server) handleListIncidents(w http.ResponseWriter, r *http.Request) {
	incidents, err := s.store.ListIncidents(r.Context(), r.URL.Query().Get("status"))
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"incidents": incidents})
}

func (s *Server) handleCreateIncident(w http.ResponseWriter, r *http.Request) {
	var body struct {
		MonitorID *uuid.UUID             `json:"monitor_id"`
		Title     string                 `json:"title"`
		Summary   string                 `json:"summary"`
		Status    model.IncidentStatus   `json:"status"`
		Severity  model.IncidentSeverity `json:"severity"`
		Public    *bool                  `json:"public"`
		Evidence  json.RawMessage        `json:"evidence"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	isPublic := true
	if body.Public != nil {
		isPublic = *body.Public
	}
	author := currentUser(r).Name
	if author == "" {
		author = "admin"
	}
	inc, err := s.store.CreateIncident(r.Context(), model.Incident{
		MonitorID: body.MonitorID,
		Title:     body.Title,
		Summary:   body.Summary,
		Status:    body.Status,
		Severity:  body.Severity,
		Source:    "manual",
		Public:    isPublic,
		Evidence:  body.Evidence,
	}, author)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	s.hub.Publish("incident_updated", inc)
	if inc.Public {
		s.notifySubscribers(inc.MonitorID, alerter.SubscriberNotification{
			Event:      "incident.opened",
			IncidentID: inc.ID.String(),
			MonitorID:  uuidPtrString(inc.MonitorID),
			Title:      inc.Title,
			Summary:    inc.Summary,
			Status:     string(inc.Status),
			Severity:   string(inc.Severity),
			OccurredAt: inc.StartedAt,
		})
	}
	writeJSON(w, http.StatusCreated, inc)
}

func (s *Server) handleGetIncident(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	inc, err := s.store.GetIncident(r.Context(), id)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, inc)
}

func (s *Server) handleAddIncidentUpdate(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		Status  model.IncidentStatus `json:"status"`
		Message string               `json:"message"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	author := currentUser(r).Name
	if author == "" {
		author = "admin"
	}
	inc, err := s.store.AddIncidentUpdate(r.Context(), id, body.Status, body.Message, author)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	s.hub.Publish("incident_updated", inc)
	if inc.Public {
		event := "incident.updated"
		if inc.Status == model.IncidentResolved {
			event = "incident.resolved"
		}
		s.notifySubscribers(inc.MonitorID, alerter.SubscriberNotification{
			Event:      event,
			IncidentID: inc.ID.String(),
			MonitorID:  uuidPtrString(inc.MonitorID),
			Title:      inc.Title,
			Summary:    inc.Summary,
			Status:     string(inc.Status),
			Severity:   string(inc.Severity),
			Message:    strings.TrimSpace(body.Message),
			OccurredAt: time.Now().UTC(),
		})
	}
	writeJSON(w, http.StatusOK, inc)
}

func (s *Server) handleAckIncident(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body struct {
		By string `json:"by"`
	}
	if r.Body != nil {
		_ = json.NewDecoder(r.Body).Decode(&body)
	}
	by := strings.TrimSpace(body.By)
	if by == "" {
		by = currentUser(r).Name
	}
	inc, err := s.store.AcknowledgeIncident(r.Context(), id, by)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.hub.Publish("incident_updated", inc)
	writeJSON(w, http.StatusOK, inc)
}

// ---------------------------------------------------------------------------
// Maintenance Windows
// ---------------------------------------------------------------------------

func (s *Server) handleListMaintenance(w http.ResponseWriter, r *http.Request) {
	windows, err := s.store.ListMaintenanceWindows(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"windows": windows})
}

func (s *Server) handleCreateMaintenance(w http.ResponseWriter, r *http.Request) {
	var body model.MaintenanceWindow
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.store.CreateMaintenanceWindow(r.Context(), body)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleDeleteMaintenance(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteMaintenanceWindow(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Notification Channels
// ---------------------------------------------------------------------------

func (s *Server) handleListChannels(w http.ResponseWriter, r *http.Request) {
	channels, err := s.store.ListChannels(r.Context(), true)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"channels": channels})
}

func (s *Server) handleCreateChannel(w http.ResponseWriter, r *http.Request) {
	var body model.NotificationChannel
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.store.CreateChannel(r.Context(), body)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body model.NotificationChannel
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.store.UpdateChannel(r.Context(), id, body)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteChannel(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

func (s *Server) handleTestChannel(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if s.channelTester == nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": "alerter is not enabled on this node"})
		return
	}
	ch, err := s.store.GetChannel(r.Context(), id, false)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	if err := s.channelTester.TestChannel(ctx, ch); err != nil {
		writeJSON(w, http.StatusOK, map[string]any{"ok": false, "error": err.Error()})
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

// ---------------------------------------------------------------------------
// Status Pages (Admin)
// ---------------------------------------------------------------------------

func (s *Server) handleListStatusPages(w http.ResponseWriter, r *http.Request) {
	pages, err := s.store.ListStatusPages(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"pages": pages})
}

func (s *Server) handleCreateStatusPage(w http.ResponseWriter, r *http.Request) {
	var body store.StatusPageInput
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	created, err := s.store.CreateStatusPage(r.Context(), body)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate(created.Slug)
	writeJSON(w, http.StatusCreated, created)
}

func (s *Server) handleUpdateStatusPage(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	var body store.StatusPageInput
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	updated, err := s.store.UpdateStatusPage(r.Context(), id, body)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	writeJSON(w, http.StatusOK, updated)
}

func (s *Server) handleDeleteStatusPage(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteStatusPage(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	s.statusCache.Invalidate("")
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Public Status Page, Subscribe, RSS, SVG Badge
// ---------------------------------------------------------------------------

func (s *Server) handlePublicStatus(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !s.authorizePublicStatus(w, r, slug) {
		return
	}
	raw, etag, state, err := s.statusCache.GetOrLoad(r.Context(), slug, func(ctx context.Context) (model.PublicStatusPayload, error) {
		return s.store.BuildPublicStatusPayload(ctx, slug)
	})
	if err != nil {
		writeStoreError(w, err)
		return
	}

	w.Header().Set("X-Upzo-Cache", string(state))
	w.Header().Set("Cache-Control", "public, max-age=10, stale-while-revalidate=60")
	if etag != "" {
		w.Header().Set("ETag", etag)
		if match := strings.TrimSpace(r.Header.Get("If-None-Match")); match != "" && match == etag {
			w.WriteHeader(http.StatusNotModified)
			return
		}
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(raw)
}

func (s *Server) handlePublicSubscribe(w http.ResponseWriter, r *http.Request) {
	if !subscribeLimiter.allow(r) {
		writeError(w, http.StatusTooManyRequests, "too many subscribe attempts, please wait")
		return
	}
	slug := chi.URLParam(r, "slug")
	if !s.authorizePublicStatus(w, r, slug) {
		return
	}
	var body struct {
		Type   string `json:"type"`
		Target string `json:"target"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	token, alreadyVerified, pageTitle, err := s.store.CreatePendingSubscriber(r.Context(), slug, body.Type, body.Target)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	if alreadyVerified {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verification": "already_verified"})
		return
	}
	base := strings.TrimRight(s.cfg.AppBaseURL, "/")
	confirmURL := base + "/api/v1/public/status/confirm?token=" + token
	unsubscribeURL := base + "/api/v1/public/status/unsubscribe?token=" + token
	pageURL := base + "/status/" + slug
	ctx, cancel := context.WithTimeout(r.Context(), 15*time.Second)
	defer cancel()

	switch strings.ToLower(strings.TrimSpace(body.Type)) {
	case "email":
		if err := alerter.SendEmailConfirmation(ctx, strings.TrimSpace(body.Target), pageTitle, confirmURL, unsubscribeURL); err != nil {
			_ = s.store.DeleteStatusSubscriberByToken(r.Context(), token)
			if strings.Contains(strings.ToLower(err.Error()), "missing smtp") {
				writeError(w, http.StatusServiceUnavailable, "email subscriptions require SMTP configuration")
				return
			}
			s.logger.Warn("subscriber confirmation email failed", "slug", slug, "err", err)
			writeError(w, http.StatusBadGateway, "failed to send confirmation email")
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verification": "email_sent"})
	case "webhook":
		if err := alerter.VerifyWebhookSubscriber(ctx, strings.TrimSpace(body.Target), confirmURL, pageURL); err != nil {
			_ = s.store.DeleteStatusSubscriberByToken(r.Context(), token)
			s.logger.Warn("subscriber webhook verification failed", "slug", slug, "err", err)
			writeError(w, http.StatusBadRequest, "webhook verification failed: "+err.Error())
			return
		}
		if _, err := s.store.ConfirmStatusSubscriber(r.Context(), token); err != nil {
			writeStoreError(w, err)
			return
		}
		writeJSON(w, http.StatusOK, map[string]any{"ok": true, "verification": "webhook_verified"})
	default:
		_ = s.store.DeleteStatusSubscriberByToken(r.Context(), token)
		writeError(w, http.StatusBadRequest, "subscriber type must be email or webhook")
	}
}

func (s *Server) handleConfirmSubscriber(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	slug, err := s.store.ConfirmStatusSubscriber(r.Context(), token)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	http.Redirect(w, r, strings.TrimRight(s.cfg.AppBaseURL, "/")+"/status/"+slug+"?subscribed=1", http.StatusFound)
}

func (s *Server) handleUnsubscribeSubscriber(w http.ResponseWriter, r *http.Request) {
	token := strings.TrimSpace(r.URL.Query().Get("token"))
	slug, err := s.store.UnsubscribeStatusSubscriber(r.Context(), token)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	http.Redirect(w, r, strings.TrimRight(s.cfg.AppBaseURL, "/")+"/status/"+slug+"?unsubscribed=1", http.StatusFound)
}

func (s *Server) handlePublicUnlock(w http.ResponseWriter, r *http.Request) {
	if !unlockLimiter.allow(r) {
		writeError(w, http.StatusTooManyRequests, "too many unlock attempts, please wait")
		return
	}
	slug := chi.URLParam(r, "slug")
	isPublic, hash, err := s.store.GetPublicStatusAccess(r.Context(), slug)
	if err != nil || !isPublic {
		writeError(w, http.StatusNotFound, "resource not found")
		return
	}
	if hash == "" {
		writeJSON(w, http.StatusOK, map[string]any{"ok": true})
		return
	}
	var body struct {
		Password string `json:"password"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	ok, err := auth.VerifyPassword(body.Password, hash)
	if err != nil || !ok {
		writeError(w, http.StatusUnauthorized, "invalid password")
		return
	}
	s.setStatusAccessCookie(w, slug, hash)
	writeJSON(w, http.StatusOK, map[string]any{"ok": true})
}

const statusAccessTTL = 12 * time.Hour

func statusCookieName(slug string) string {
	sum := auth.HashToken("status-cookie:" + slug)
	return "upzo_st_" + hex.EncodeToString(sum[:8])
}

func statusAccessSignature(slug, passwordHash string, expires int64) string {
	mac := hmac.New(sha256.New, auth.HashToken(passwordHash))
	_, _ = fmt.Fprintf(mac, "%s:%d", slug, expires)
	return hex.EncodeToString(mac.Sum(nil))
}

func (s *Server) setStatusAccessCookie(w http.ResponseWriter, slug, passwordHash string) {
	expires := time.Now().Add(statusAccessTTL)
	value := strconv.FormatInt(expires.Unix(), 10) + "." + statusAccessSignature(slug, passwordHash, expires.Unix())
	http.SetCookie(w, &http.Cookie{
		Name:     statusCookieName(slug),
		Value:    value,
		Path:     "/",
		Expires:  expires,
		MaxAge:   int(statusAccessTTL.Seconds()),
		HttpOnly: true,
		Secure:   s.cfg.CookieSecure,
		SameSite: http.SameSiteLaxMode,
	})
}

func (s *Server) hasStatusAccess(r *http.Request, slug, passwordHash string) bool {
	c, err := r.Cookie(statusCookieName(slug))
	if err != nil || c.Value == "" {
		return false
	}
	parts := strings.SplitN(c.Value, ".", 2)
	if len(parts) != 2 {
		return false
	}
	expires, err := strconv.ParseInt(parts[0], 10, 64)
	if err != nil || time.Now().Unix() > expires {
		return false
	}
	expected := statusAccessSignature(slug, passwordHash, expires)
	return hmac.Equal([]byte(parts[1]), []byte(expected))
}

func (s *Server) authorizePublicStatus(w http.ResponseWriter, r *http.Request, slug string) bool {
	isPublic, hash, err := s.store.GetPublicStatusAccess(r.Context(), slug)
	if err != nil || !isPublic {
		writeError(w, http.StatusNotFound, "resource not found")
		return false
	}
	if hash != "" && !s.hasStatusAccess(r, slug, hash) {
		writeError(w, http.StatusUnauthorized, "password required")
		return false
	}
	return true
}

func (s *Server) handlePublicRSS(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "slug")
	if !s.authorizePublicStatus(w, r, slug) {
		return
	}
	payload, err := s.store.BuildPublicStatusPayload(r.Context(), slug)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	xmlBytes, err := RenderStatusRSS(payload, s.cfg.AppBaseURL)
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to render RSS feed")
		return
	}
	w.Header().Set("Content-Type", "application/rss+xml; charset=utf-8")
	w.Header().Set("Cache-Control", "public, max-age=60")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(xmlBytes)
}

func (s *Server) handlePublicCustomDomain(w http.ResponseWriter, r *http.Request) {
	domain := strings.TrimSpace(r.URL.Query().Get("domain"))
	if domain == "" {
		writeError(w, http.StatusNotFound, "status page not found")
		return
	}
	slug, err := s.store.GetPublicStatusSlugByCustomDomain(r.Context(), domain)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "public, max-age=30")
	writeJSON(w, http.StatusOK, map[string]any{"slug": slug})
}

func (s *Server) handlePublicBadge(w http.ResponseWriter, r *http.Request) {
	slug := chi.URLParam(r, "monitorSlug")
	slug = strings.TrimSuffix(slug, ".svg")

	var svg []byte
	var etag string
	state := CacheMiss
	var hit bool
	if s.badgeCache != nil {
		svg, etag, hit = s.badgeCache.Get(slug)
	}
	if hit {
		state = CacheHit
	} else {
		data, err := s.store.GetBadgeData(r.Context(), slug)
		if err != nil {
			// Errors (including not-found) are never cached.
			writeStoreError(w, err)
			return
		}
		svg = []byte(RenderStatusBadgeSVG(data.Status, data.Uptime30d))
		if s.badgeCache != nil {
			etag = s.badgeCache.Put(slug, svg)
		}
	}

	w.Header().Set("Cache-Control", "public, max-age=30")
	if etag != "" {
		w.Header().Set("ETag", etag)
	}
	w.Header().Set("X-Upzo-Cache", string(state))
	if etag != "" && etagMatches(r.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return
	}
	w.Header().Set("Content-Type", "image/svg+xml; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(svg)
}

// etagMatches implements RFC 9110 weak comparison for If-None-Match lists.
func etagMatches(header, etag string) bool {
	if header == "" || etag == "" {
		return false
	}
	target := strings.TrimPrefix(strings.TrimSpace(etag), "W/")
	for _, candidate := range strings.Split(header, ",") {
		c := strings.TrimSpace(candidate)
		if c == "*" {
			return true
		}
		if strings.TrimPrefix(c, "W/") == target {
			return true
		}
	}
	return false
}

// ---------------------------------------------------------------------------
// Probes & Tokens
// ---------------------------------------------------------------------------

func (s *Server) handleListProbes(w http.ResponseWriter, r *http.Request) {
	probes, err := s.store.ListProbes(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"probes": probes})
}

func (s *Server) handleCreateProbe(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name      string `json:"name"`
		Region    string `json:"region"`
		IsPrivate bool   `json:"is_private"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "probe name is required")
		return
	}
	token, hash, err := auth.GenerateProbeToken()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate probe token")
		return
	}
	probe, err := s.store.CreateProbe(r.Context(), body.Name, body.Region, body.IsPrivate, hash)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"probe": probe, "token": token})
}

func (s *Server) handleDeleteProbe(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteProbe(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// API Keys
// ---------------------------------------------------------------------------

func (s *Server) handleListAPIKeys(w http.ResponseWriter, r *http.Request) {
	keys, err := s.store.ListAPIKeys(r.Context())
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusOK, map[string]any{"keys": keys})
}

func (s *Server) handleCreateAPIKey(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Name string `json:"name"`
	}
	if err := decodeJSON(r, &body); err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if strings.TrimSpace(body.Name) == "" {
		writeError(w, http.StatusBadRequest, "api key name is required")
		return
	}
	token, prefix, hash, err := auth.GenerateAPIKey()
	if err != nil {
		writeError(w, http.StatusInternalServerError, "failed to generate api key")
		return
	}
	key, err := s.store.CreateAPIKey(r.Context(), currentUser(r).ID, body.Name, prefix, hash)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	writeJSON(w, http.StatusCreated, map[string]any{"key": key, "token": token})
}

func (s *Server) handleDeleteAPIKey(w http.ResponseWriter, r *http.Request) {
	id, err := parseUUIDParam(r, "id")
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.store.DeleteAPIKey(r.Context(), id); err != nil {
		writeStoreError(w, err)
		return
	}
	w.WriteHeader(http.StatusNoContent)
}

// ---------------------------------------------------------------------------
// Config-as-Code YAML Sync
// ---------------------------------------------------------------------------

func (s *Server) handleExportYAML(w http.ResponseWriter, r *http.Request) {
	data, err := yamlconfig.Export(r.Context(), s.store)
	if err != nil {
		writeStoreError(w, err)
		return
	}
	w.Header().Set("Content-Type", "text/yaml; charset=utf-8")
	w.Header().Set("Content-Disposition", `attachment; filename="upzo.yaml"`)
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}

func (s *Server) handleSyncYAML(w http.ResponseWriter, r *http.Request) {
	data, err := io.ReadAll(io.LimitReader(r.Body, 4<<20)) // 4 MiB limit
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read request body")
		return
	}
	res, err := yamlconfig.Sync(r.Context(), s.store, data)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	s.statusCache.Invalidate("")
	s.invalidateBadge("")
	writeJSON(w, http.StatusOK, res)
}

// ---------------------------------------------------------------------------
// Server-Sent Events (/api/v1/events)
// ---------------------------------------------------------------------------

func (s *Server) handleSSE(w http.ResponseWriter, r *http.Request) {
	flusher, ok := w.(http.Flusher)
	if !ok {
		writeError(w, http.StatusInternalServerError, "streaming unsupported")
		return
	}

	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-cache")
	w.Header().Set("Connection", "keep-alive")
	w.Header().Set("X-Accel-Buffering", "no")

	ch, cancel := s.hub.Subscribe()
	defer cancel()

	// Send initial comment so proxies flush headers immediately.
	_, _ = fmt.Fprintf(w, ": connected\n\n")
	flusher.Flush()

	keepalive := time.NewTicker(15 * time.Second)
	defer keepalive.Stop()

	ctx := r.Context()
	for {
		select {
		case <-ctx.Done():
			return
		case <-keepalive.C:
			if _, err := fmt.Fprintf(w, ": ping %d\n\n", time.Now().Unix()); err != nil {
				return
			}
			flusher.Flush()
		case ev, open := <-ch:
			if !open {
				return
			}
			if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", ev.Type, string(ev.Data)); err != nil {
				return
			}
			flusher.Flush()
		}
	}
}

// ---------------------------------------------------------------------------
// JSON & Error Helpers
// ---------------------------------------------------------------------------

func uuidPtrString(id *uuid.UUID) string {
	if id == nil {
		return ""
	}
	return id.String()
}

func (s *Server) notifySubscribers(monitorID *uuid.UUID, n alerter.SubscriberNotification) {
	ids := []uuid.UUID{}
	if monitorID != nil {
		ids = append(ids, *monitorID)
	}
	base := s.cfg.AppBaseURL
	pool := s.store.Pool()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 25*time.Second)
		defer cancel()
		alerter.NotifyStatusSubscribers(ctx, pool, base, ids, n)
	}()
}

func decodeJSON(r *http.Request, dst any) error {
	defer r.Body.Close()
	dec := json.NewDecoder(io.LimitReader(r.Body, 2<<20))
	if err := dec.Decode(dst); err != nil {
		return fmt.Errorf("invalid JSON body: %w", err)
	}
	return nil
}

func writeJSON(w http.ResponseWriter, status int, payload any) {
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.WriteHeader(status)
	_ = json.NewEncoder(w).Encode(payload)
}

func writeError(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func writeStoreError(w http.ResponseWriter, err error) {
	switch {
	case errors.Is(err, store.ErrNotFound):
		writeError(w, http.StatusNotFound, "resource not found")
	case errors.Is(err, store.ErrConflict):
		writeError(w, http.StatusConflict, "resource already exists")
	case errors.Is(err, store.ErrValidation):
		msg := strings.TrimPrefix(err.Error(), store.ErrValidation.Error()+": ")
		writeError(w, http.StatusBadRequest, msg)
	default:
		slog.Default().Error("internal store error", "err", err)
		writeError(w, http.StatusInternalServerError, "internal server error")
	}
}

func parseUUIDParam(r *http.Request, key string) (uuid.UUID, error) {
	raw := chi.URLParam(r, key)
	id, err := uuid.Parse(raw)
	if err != nil {
		return uuid.Nil, fmt.Errorf("invalid %s UUID %q", key, raw)
	}
	return id, nil
}
