package config

import (
	"crypto/rand"
	"encoding/hex"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

// Config holds all runtime configuration loaded from environment variables.
type Config struct {
	DatabaseURL           string
	HTTPAddr              string
	Role                  string
	Region                string
	NodeID                string
	QueueDriver           string
	NATSURL               string
	ProbeConcurrency      int
	SchedulerInterval     time.Duration
	SchedulerBatchSize    int
	SchedulerLeaseTTL     time.Duration
	WriterBatchSize       int
	WriterFlushInterval   time.Duration
	WriterEvalConcurrency int
	DBMaxConns            int
	DBMinConns            int
	OTELExporterEndpoint  string
	CORSOrigins           []string
	CookieSecure          bool
	SeedDemo              bool
	ConfigFile            string
	PublicStatusCacheTTL  time.Duration
	TelegramPollEnabled   bool
	SMTPHost              string
	SMTPPort              int
	SMTPUser              string
	SMTPPass              string
	SMTPFrom              string
	AppBaseURL            string
}

// ValidRoles lists all supported runtime role modes.
var ValidRoles = map[string]bool{
	"all":       true,
	"api":       true,
	"scheduler": true,
	"probe":     true,
	"writer":    true,
	"alerter":   true,
}

// ValidQueueDrivers lists all supported queue backends.
var ValidQueueDrivers = map[string]bool{
	"postgres": true,
	"nats":     true,
	"memory":   true,
}

// Load reads configuration from environment variables with Docker-friendly defaults.
func Load() (Config, error) {
	cfg := Config{
		DatabaseURL:           envString("DATABASE_URL", "postgres://upzo:upzo@localhost:5432/upzo?sslmode=disable"),
		HTTPAddr:              envString("HTTP_ADDR", ":8080"),
		Role:                  strings.ToLower(envString("ROLE", "all")),
		Region:                envString("REGION", "default"),
		NodeID:                envString("NODE_ID", defaultNodeID()),
		QueueDriver:           strings.ToLower(envString("QUEUE_DRIVER", "postgres")),
		NATSURL:               envString("NATS_URL", ""),
		ProbeConcurrency:      envInt("PROBE_CONCURRENCY", 64),
		SchedulerInterval:     envDuration("SCHEDULER_INTERVAL", time.Second),
		SchedulerBatchSize:    envInt("SCHEDULER_BATCH_SIZE", 200),
		SchedulerLeaseTTL:     envDuration("SCHEDULER_LEASE_TTL", 15*time.Second),
		WriterBatchSize:       envInt("WRITER_BATCH_SIZE", 500),
		WriterFlushInterval:   envDuration("WRITER_FLUSH_INTERVAL", time.Second),
		WriterEvalConcurrency: envInt("WRITER_EVAL_CONCURRENCY", 16),
		DBMaxConns:            envInt("DB_MAX_CONNS", 40),
		DBMinConns:            envInt("DB_MIN_CONNS", 4),
		OTELExporterEndpoint:  envString("OTEL_EXPORTER_OTLP_ENDPOINT", ""),
		CORSOrigins:           envCSV("CORS_ORIGINS", []string{"http://localhost:3000"}),
		CookieSecure:          envBool("COOKIE_SECURE", false),
		SeedDemo:              envBool("SEED_DEMO", false),
		ConfigFile:            envString("CONFIG_FILE", ""),
		PublicStatusCacheTTL:  envDuration("PUBLIC_STATUS_CACHE_TTL", 15*time.Second),
		TelegramPollEnabled:   envBool("TELEGRAM_POLL_ENABLED", true),
		SMTPHost:              envString("SMTP_HOST", ""),
		SMTPPort:              envInt("SMTP_PORT", 587),
		SMTPUser:              envString("SMTP_USER", ""),
		SMTPPass:              envString("SMTP_PASS", ""),
		SMTPFrom:              envString("SMTP_FROM", ""),
	}
	cfg.AppBaseURL = strings.TrimRight(strings.TrimSpace(os.Getenv("APP_BASE_URL")), "/")
	if cfg.AppBaseURL == "" {
		cfg.AppBaseURL = "http://localhost:3000"
	}

	if err := cfg.Validate(); err != nil {
		return Config{}, err
	}
	return cfg, nil
}

// Validate checks configuration values for validity.
func (c Config) Validate() error {
	if !ValidRoles[c.Role] {
		return fmt.Errorf("invalid ROLE %q: must be one of all, api, scheduler, probe, writer, alerter", c.Role)
	}
	if !ValidQueueDrivers[c.QueueDriver] {
		return fmt.Errorf("invalid QUEUE_DRIVER %q: must be one of postgres, nats, memory", c.QueueDriver)
	}
	if c.QueueDriver == "nats" && c.NATSURL == "" {
		return fmt.Errorf("NATS_URL is required when QUEUE_DRIVER=nats")
	}
	if c.ProbeConcurrency < 1 {
		return fmt.Errorf("PROBE_CONCURRENCY must be >= 1")
	}
	if c.SchedulerInterval < 100*time.Millisecond {
		return fmt.Errorf("SCHEDULER_INTERVAL must be >= 100ms")
	}
	if c.SchedulerBatchSize < 1 {
		return fmt.Errorf("SCHEDULER_BATCH_SIZE must be >= 1")
	}
	if c.SchedulerLeaseTTL < time.Second {
		return fmt.Errorf("SCHEDULER_LEASE_TTL must be >= 1s")
	}
	if c.WriterBatchSize < 1 {
		return fmt.Errorf("WRITER_BATCH_SIZE must be >= 1")
	}
	if c.WriterFlushInterval < 50*time.Millisecond {
		return fmt.Errorf("WRITER_FLUSH_INTERVAL must be >= 50ms")
	}
	if c.WriterEvalConcurrency < 1 {
		return fmt.Errorf("WRITER_EVAL_CONCURRENCY must be >= 1")
	}
	if c.DBMaxConns < 1 {
		return fmt.Errorf("DB_MAX_CONNS must be >= 1")
	}
	if c.DBMinConns < 0 {
		return fmt.Errorf("DB_MIN_CONNS must be >= 0")
	}
	if c.DBMinConns > c.DBMaxConns {
		return fmt.Errorf("DB_MIN_CONNS must be <= DB_MAX_CONNS")
	}
	if c.PublicStatusCacheTTL < 0 {
		return fmt.Errorf("PUBLIC_STATUS_CACHE_TTL must be >= 0")
	}
	if c.SMTPPort < 1 || c.SMTPPort > 65535 {
		return fmt.Errorf("SMTP_PORT must be between 1 and 65535")
	}
	return nil
}

// HasRole returns true if the configured role runs the given component.
func (c Config) HasRole(target string) bool {
	return c.Role == "all" || c.Role == target
}

func defaultNodeID() string {
	host, err := os.Hostname()
	if err != nil || host == "" {
		host = "node"
	}
	var b [4]byte
	_, _ = rand.Read(b[:])
	return fmt.Sprintf("%s-%s", host, hex.EncodeToString(b[:]))
}

func envString(key, fallback string) string {
	if v, ok := os.LookupEnv(key); ok {
		return strings.TrimSpace(v)
	}
	return fallback
}

func envInt(key string, fallback int) int {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := strconv.Atoi(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return v
}

func envBool(key string, fallback bool) bool {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	v, err := strconv.ParseBool(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return v
}

func envDuration(key string, fallback time.Duration) time.Duration {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	d, err := time.ParseDuration(strings.TrimSpace(raw))
	if err != nil {
		return fallback
	}
	return d
}

func envCSV(key string, fallback []string) []string {
	raw, ok := os.LookupEnv(key)
	if !ok || strings.TrimSpace(raw) == "" {
		return fallback
	}
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		if trimmed := strings.TrimSpace(p); trimmed != "" {
			out = append(out, trimmed)
		}
	}
	if len(out) == 0 {
		return fallback
	}
	return out
}
