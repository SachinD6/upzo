package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/SachinD6/upzo/internal/alerter"
	"github.com/SachinD6/upzo/internal/api"
	"github.com/SachinD6/upzo/internal/config"
	"github.com/SachinD6/upzo/internal/consensus"
	"github.com/SachinD6/upzo/internal/events"
	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/probe"
	"github.com/SachinD6/upzo/internal/queue"
	"github.com/SachinD6/upzo/internal/scheduler"
	"github.com/SachinD6/upzo/internal/store"
	"github.com/SachinD6/upzo/internal/telemetry"
	"github.com/SachinD6/upzo/internal/writer"
	"github.com/SachinD6/upzo/internal/yamlconfig"
	"github.com/google/uuid"
	"github.com/jackc/pgx/v5/pgxpool"
	"github.com/prometheus/client_golang/prometheus/promhttp"
)

type queueReadiness struct {
	q queue.Queue
}

func (qr queueReadiness) Ready(_ context.Context) error {
	if qr.q == nil {
		return fmt.Errorf("queue not initialized")
	}
	return nil
}

type probeCheckerAdapter struct {
	exec func(context.Context, model.CheckTask) model.CheckResult
}

func (p probeCheckerAdapter) ExecuteCheck(ctx context.Context, task model.CheckTask) model.CheckResult {
	return p.exec(ctx, task)
}

func main() {
	roleFlag := flag.String("role", "", "override ROLE env (all|api|scheduler|probe|writer|alerter)")
	configFlag := flag.String("config", "", "optional path to upzo.yaml to sync on startup")
	seedFlag := flag.Bool("seed-demo", false, "seed demo monitors, rollups, incidents, and default status page if DB is empty")
	checkHealth := flag.Bool("check-health", false, "probe local /healthz endpoint and exit 0 if healthy")
	probeAgent := flag.Bool("probe-agent", false, "run as a remote private probe agent using UPZO_CONTROL_PLANE_URL and UPZO_PROBE_TOKEN")
	flag.Parse()

	if *probeAgent || strings.TrimSpace(os.Getenv("UPZO_PROBE_TOKEN")) != "" {
		agentLogger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
		slog.SetDefault(agentLogger)
		agentCtx, agentStop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer agentStop()
		if err := runProbeAgent(
			agentCtx,
			os.Getenv("UPZO_CONTROL_PLANE_URL"),
			os.Getenv("UPZO_PROBE_TOKEN"),
			agentLogger,
		); err != nil {
			agentLogger.Error("probe agent exited", "err", err)
			os.Exit(1)
		}
		return
	}

	cfg, err := config.Load()
	if err != nil {
		fmt.Fprintf(os.Stderr, "config error: %v\n", err)
		os.Exit(1)
	}
	if *roleFlag != "" {
		cfg.Role = strings.ToLower(strings.TrimSpace(*roleFlag))
		if err := cfg.Validate(); err != nil {
			fmt.Fprintf(os.Stderr, "config error: %v\n", err)
			os.Exit(1)
		}
	}
	if *configFlag != "" {
		cfg.ConfigFile = *configFlag
	}
	if *seedFlag {
		cfg.SeedDemo = true
	}

	if *checkHealth {
		os.Exit(runHealthCheck(cfg.HTTPAddr))
	}

	logger := slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slog.LevelInfo}))
	slog.SetDefault(logger)

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	shutdownTrace, err := telemetry.InitTracing(ctx, "upzo-"+cfg.Role, cfg.OTELExporterEndpoint)
	if err != nil {
		logger.Error("init tracing failed", "err", err)
		os.Exit(1)
	}
	defer func() {
		sCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = shutdownTrace(sCtx)
	}()

	pool, err := connectPool(ctx, cfg)
	if err != nil {
		logger.Error("database connection failed", "err", err)
		os.Exit(1)
	}
	defer pool.Close()

	if err := store.Migrate(ctx, pool); err != nil {
		logger.Error("database migration failed", "err", err)
		os.Exit(1)
	}
	st := store.New(pool)

	if cfg.SeedDemo {
		seedRegions := []string{cfg.Region}
		if cfg.QueueDriver == "nats" {
			seedRegions = []string{"us-east-1", "eu-central-1", "ap-south-1"}
		}
		if err := store.SeedDemo(ctx, st, seedRegions); err != nil {
			logger.Error("demo seed failed", "err", err)
			os.Exit(1)
		}
		logger.Info("demo seed verified")
	}

	if cfg.ConfigFile != "" {
		data, err := os.ReadFile(cfg.ConfigFile)
		if err != nil {
			logger.Error("read config file failed", "path", cfg.ConfigFile, "err", err)
			os.Exit(1)
		}
		res, err := yamlconfig.Sync(ctx, st, data)
		if err != nil {
			logger.Error("yaml config sync failed", "path", cfg.ConfigFile, "err", err)
			os.Exit(1)
		}
		logger.Info("yaml config synced",
			"monitors", res.MonitorsSynced,
			"status_pages", res.StatusPagesSynced,
			"warnings", res.Warnings,
		)
	}

	q, err := initQueue(cfg, pool)
	if err != nil {
		logger.Error("queue init failed", "driver", cfg.QueueDriver, "err", err)
		os.Exit(1)
	}
	defer func() { _ = q.Close() }()

	hub := events.NewHub()
	defer hub.Close()

	var evalEngine *consensus.Engine
	if cfg.HasRole("writer") || cfg.HasRole("api") {
		evalEngine = consensus.NewEngine(pool, q)
		evalEngine.AppBaseURL = cfg.AppBaseURL
		evalEngine.Logger = logger
		evalEngine.SetContext(ctx)
	}
	var apiSrvPtr atomic.Pointer[api.Server]

	var fatalErrCh = make(chan error, 8)
	// roleWG tracks every background role goroutine so shutdown can wait
	// for probe/writer/scheduler/alerter workers to flush in-flight work
	// before the deferred queue and pool closes run.
	var roleWG sync.WaitGroup
	runRole := func(name string, fn func() error) {
		roleWG.Add(1)
		go func() {
			defer roleWG.Done()
			if err := fn(); err != nil && ctx.Err() == nil {
				logger.Error("role exited with error", "role", name, "err", err)
				fatalErrCh <- fmt.Errorf("%s: %w", name, err)
				stop()
			}
		}()
	}
	runBackground := func(fn func()) {
		roleWG.Add(1)
		go func() {
			defer roleWG.Done()
			fn()
		}()
	}

	var checker api.Checker
	var tester api.ChannelTester

	// --- Role Wiring ---
	if cfg.HasRole("probe") || cfg.HasRole("api") {
		runner := probe.NewRunner()
		checker = probeCheckerAdapter{exec: runner.Execute}
		if cfg.HasRole("probe") {
			w := probe.NewWorker(q, cfg.Region)
			w.Runner = runner
			w.Concurrency = cfg.ProbeConcurrency
			w.Logger = logger
			runRole("probe", func() error { return w.Run(ctx) })
			probeName := cfg.NodeID
			if strings.TrimSpace(os.Getenv("NODE_ID")) == "" {
				probeName = "embedded-" + cfg.Region
			}
			runBackground(func() { runProbeHeartbeat(ctx, st, probeName, cfg.Region) })
		}
	}

	if cfg.HasRole("scheduler") {
		sched := scheduler.NewScheduler(pool, q, scheduler.Config{
			NodeID:        cfg.NodeID,
			Interval:      cfg.SchedulerInterval,
			BatchSize:     cfg.SchedulerBatchSize,
			LeaseTTL:      cfg.SchedulerLeaseTTL,
			DefaultRegion: cfg.Region,
		})
		sched.Logger = logger
		runRole("scheduler", func() error { return sched.Run(ctx) })
	}

	if cfg.HasRole("writer") {
		eval := evalEngine
		broadcastEvent := func(evCtx context.Context, eventType string, payload any) {
			if cfg.Role == "all" {
				hub.Publish(eventType, payload)
				return
			}
			notifyEvent(evCtx, pool, eventType, payload)
		}
		w := writer.NewWriter(pool, q, writer.Config{
			BatchSize:       cfg.WriterBatchSize,
			FlushInterval:   cfg.WriterFlushInterval,
			EvalConcurrency: cfg.WriterEvalConcurrency,
			OnResult: func(rCtx context.Context, r model.CheckResult) {
				broadcastEvent(rCtx, "check_result", r)
				tr, err := eval.ProcessResult(rCtx, r)
				if err != nil {
					logger.Warn("consensus eval failed", "monitor_id", r.MonitorID, "err", err)
					return
				}
				if tr.Changed {
					if s := apiSrvPtr.Load(); s != nil {
						s.BadgeCache().Invalidate("")
						s.StatusCache().Invalidate("")
					}
					broadcastEvent(rCtx, "monitor_status", tr)
				}
				if tr.IncidentID != uuid.Nil {
					broadcastEvent(rCtx, "incident_updated", tr)
				}
			},
		})
		runRole("writer", func() error { return w.Run(ctx) })
	}

	if cfg.HasRole("alerter") || cfg.HasRole("api") {
		al := alerter.New(pool, q)
		al.Logger = logger
		tester = al
		if cfg.HasRole("alerter") {
			runRole("alerter", func() error { return al.Run(ctx) })
			if cfg.TelegramPollEnabled {
				onInc := func(inc model.Incident) {
					if s := apiSrvPtr.Load(); s != nil {
						s.StatusCache().Invalidate("")
					}
					if cfg.Role == "all" {
						hub.Publish("incident_updated", inc)
					} else {
						notifyEvent(ctx, pool, "incident_updated", inc)
					}
				}
				runBackground(func() { runTelegramPollers(ctx, pool, st, cfg.AppBaseURL, logger, onInc) })
			}
		}
	}

	var handler http.Handler
	if cfg.HasRole("api") {
		if cfg.Role != "all" {
			runBackground(func() { listenEvents(ctx, cfg.DatabaseURL, hub, logger) })
		}
		srv := api.NewServer(api.Options{
			Config:        cfg,
			Store:         st,
			Hub:           hub,
			Checker:       checker,
			ChannelTester: tester,
			Readiness:     queueReadiness{q: q},
			ResultProcessor: func(rctx context.Context, r model.CheckResult) error {
				if evalEngine == nil {
					return nil
				}
				_, err := evalEngine.ProcessResult(rctx, r)
				return err
			},
			ResultPublisher: q,
			Logger:          logger,
		})
		apiSrvPtr.Store(srv)
		handler = srv.Handler()
	} else {
		// Lightweight health + Prometheus metrics server so Docker healthchecks
		// and Prometheus scraping work on every worker role in scale mode.
		mux := http.NewServeMux()
		mux.HandleFunc("/healthz", func(w http.ResponseWriter, _ *http.Request) {
			w.Header().Set("Content-Type", "application/json")
			_, _ = fmt.Fprintf(w, `{"status":"ok","role":%q,"queue":%q,"version":%q}`, cfg.Role, cfg.QueueDriver, api.AppVersion)
		})
		mux.HandleFunc("/readyz", func(w http.ResponseWriter, r *http.Request) {
			if err := pool.Ping(r.Context()); err != nil {
				http.Error(w, "db unreachable", http.StatusServiceUnavailable)
				return
			}
			w.WriteHeader(http.StatusOK)
			_, _ = w.Write([]byte("ok"))
		})
		mux.Handle("/metrics", promhttp.Handler())
		handler = mux
	}

	httpSrv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	roleWG.Add(1)
	go func() {
		defer roleWG.Done()
		logger.Info("upzo listening", "addr", cfg.HTTPAddr, "role", cfg.Role, "queue", cfg.QueueDriver, "region", cfg.Region, "node_id", cfg.NodeID)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			logger.Error("http server error", "err", err)
			fatalErrCh <- fmt.Errorf("http: %w", err)
			stop()
		}
	}()

	<-ctx.Done()
	logger.Info("shutting down gracefully")
	// Ordered shutdown within Docker's 30s stop_grace_period: stop accepting
	// HTTP first (up to 10s), wait for tracked role goroutines to drain
	// in-flight batches (up to 12s), then drain consensus subscriber fan-out
	// (up to 5s). Only after that do deferred closes run (hub, queue, pool).
	sCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	_ = httpSrv.Shutdown(sCtx)
	cancel()

	rolesDone := make(chan struct{})
	go func() {
		roleWG.Wait()
		close(rolesDone)
	}()
	select {
	case <-rolesDone:
		logger.Info("all background roles stopped")
	case <-time.After(12 * time.Second):
		logger.Error("timed out waiting for background roles to stop; closing queue and pool anyway")
	}

	if evalEngine != nil {
		engCtx, engCancel := context.WithTimeout(context.Background(), 5*time.Second)
		if err := evalEngine.Shutdown(engCtx); err != nil {
			logger.Warn("consensus subscriber shutdown timed out", "err", err)
		}
		engCancel()
	}

	select {
	case err := <-fatalErrCh:
		logger.Error("exiting non-zero after fatal role failure", "err", err)
		os.Exit(1)
	default:
	}
}

func connectPool(ctx context.Context, cfg config.Config) (*pgxpool.Pool, error) {
	poolCfg, err := pgxpool.ParseConfig(cfg.DatabaseURL)
	if err != nil {
		return nil, fmt.Errorf("parse database url: %w", err)
	}
	poolCfg.MaxConns = int32(cfg.DBMaxConns)
	if poolCfg.MaxConns <= 0 {
		poolCfg.MaxConns = 40
	}
	poolCfg.MinConns = int32(cfg.DBMinConns)
	if poolCfg.MinConns < 0 {
		poolCfg.MinConns = 0
	}
	if poolCfg.MinConns > poolCfg.MaxConns {
		poolCfg.MinConns = poolCfg.MaxConns
	}
	poolCfg.MaxConnLifetime = 30 * time.Minute

	var lastErr error
	for attempt := 1; attempt <= 10; attempt++ {
		pool, err := pgxpool.NewWithConfig(ctx, poolCfg)
		if err == nil {
			if pingErr := pool.Ping(ctx); pingErr == nil {
				return pool, nil
			} else {
				lastErr = pingErr
				pool.Close()
			}
		} else {
			lastErr = err
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(time.Duration(attempt) * 500 * time.Millisecond):
		}
	}
	return nil, fmt.Errorf("connect postgres after retries: %w", lastErr)
}

func initQueue(cfg config.Config, pool *pgxpool.Pool) (queue.Queue, error) {
	switch cfg.QueueDriver {
	case "memory":
		return queue.NewMemoryQueue(10000), nil
	case "postgres":
		return queue.NewPostgresQueue(pool, cfg.NodeID, 500*time.Millisecond), nil
	case "nats":
		// Use a shared consumer group name so horizontal replicas load-balance
		// work instead of broadcasting duplicate tasks/results/alerts.
		return queue.NewNATSQueue(cfg.NATSURL, "upzo")
	default:
		return nil, fmt.Errorf("unsupported queue driver %q", cfg.QueueDriver)
	}
}

func runProbeHeartbeat(ctx context.Context, st *store.Store, nodeID, region string) {
	_ = st.TouchProbe(ctx, nodeID, region, api.AppVersion)
	t := time.NewTicker(30 * time.Second)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			_ = st.TouchProbe(ctx, nodeID, region, api.AppVersion)
		}
	}
}

const eventsNotifyChannel = "upzo_events"

type eventEnvelope struct {
	Type string          `json:"type"`
	Data json.RawMessage `json:"data"`
}

func notifyEvent(ctx context.Context, pool *pgxpool.Pool, eventType string, payload any) {
	data, err := json.Marshal(payload)
	if err != nil {
		return
	}
	env, err := json.Marshal(eventEnvelope{Type: eventType, Data: data})
	if err != nil || len(env) > 7500 {
		return
	}
	_, _ = pool.Exec(ctx, `SELECT pg_notify($1, $2)`, eventsNotifyChannel, string(env))
}

func listenEvents(ctx context.Context, dsn string, hub *events.Hub, logger *slog.Logger) {
	for ctx.Err() == nil {
		conn, err := pgxpool.New(ctx, dsn)
		if err != nil {
			time.Sleep(2 * time.Second)
			continue
		}
		ac, err := conn.Acquire(ctx)
		if err != nil {
			conn.Close()
			time.Sleep(2 * time.Second)
			continue
		}
		if _, err := ac.Exec(ctx, "LISTEN "+eventsNotifyChannel); err != nil {
			ac.Release()
			conn.Close()
			time.Sleep(2 * time.Second)
			continue
		}
		logger.Info("cross-process SSE event listener active", "channel", eventsNotifyChannel)
		for ctx.Err() == nil {
			n, err := ac.Conn().WaitForNotification(ctx)
			if err != nil {
				if ctx.Err() == nil {
					logger.Warn("SSE event listener disconnected, reconnecting", "err", err)
				}
				break
			}
			var env eventEnvelope
			if err := json.Unmarshal([]byte(n.Payload), &env); err == nil && env.Type != "" {
				hub.Publish(env.Type, env.Data)
			}
		}
		ac.Release()
		conn.Close()
		time.Sleep(time.Second)
	}
}

func runTelegramPollers(ctx context.Context, pool *pgxpool.Pool, st *store.Store, appBaseURL string, logger *slog.Logger, onIncidentUpdate func(model.Incident)) {
	type pollerEntry struct {
		cancel context.CancelFunc
	}
	active := make(map[string]pollerEntry)
	stopped := make(chan string, 16)
	var pollerWG sync.WaitGroup

	syncPollers := func() {
		channels, err := st.ListChannels(ctx, false)
		if err != nil {
			return
		}
		desired := make(map[string]string)
		for _, ch := range channels {
			if ch.Type != model.ChannelTelegram || !ch.Enabled {
				continue
			}
			var cfg map[string]any
			if err := json.Unmarshal(ch.Config, &cfg); err != nil {
				continue
			}
			token, _ := cfg["bot_token"].(string)
			if token == "" || strings.Contains(token, "•") || strings.Contains(token, "***") {
				continue
			}
			desired[token] = ch.Name
		}
		for tok, entry := range active {
			if _, keep := desired[tok]; !keep {
				entry.cancel()
				delete(active, tok)
				logger.Info("telegram callback poller stopped (channel disabled/removed)")
			}
		}
		for tok, name := range desired {
			if _, ok := active[tok]; ok {
				continue
			}
			pCtx, pCancel := context.WithCancel(ctx)
			active[tok] = pollerEntry{cancel: pCancel}
			p := alerter.NewTelegramPoller(pool, tok)
			p.AppBaseURL = appBaseURL
			p.Logger = logger
			p.OnIncidentUpdate = onIncidentUpdate
			pollerWG.Add(1)
			go func(token string) {
				defer pollerWG.Done()
				defer func() { stopped <- token }()
				if err := p.Run(pCtx); err != nil && pCtx.Err() == nil {
					logger.Warn("telegram poller stopped", "err", err)
				}
			}(tok)
			logger.Info("telegram callback poller started", "channel", name)
		}
	}

	syncPollers()
	t := time.NewTicker(60 * time.Second)
	defer func() {
		t.Stop()
		for _, entry := range active {
			entry.cancel()
		}
		pollerWG.Wait()
	}()
	for {
		select {
		case <-ctx.Done():
			return
		case tok := <-stopped:
			delete(active, tok)
		case <-t.C:
			syncPollers()
		}
	}
}

func runHealthCheck(addr string) int {
	url := addr
	if strings.HasPrefix(url, ":") {
		url = "127.0.0.1" + url
	}
	if !strings.HasPrefix(url, "http://") && !strings.HasPrefix(url, "https://") {
		url = "http://" + url
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(strings.TrimRight(url, "/") + "/healthz")
	if err != nil {
		fmt.Fprintf(os.Stderr, "healthcheck failed: %v\n", err)
		return 1
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		fmt.Fprintf(os.Stderr, "healthcheck returned %d\n", resp.StatusCode)
		return 1
	}
	return 0
}
