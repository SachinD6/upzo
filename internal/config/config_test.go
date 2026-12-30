package config

import (
	"testing"
	"time"
)

func validConfig() Config {
	return Config{
		DatabaseURL:           "postgres://upzo:upzo@localhost:5432/upzo?sslmode=disable",
		HTTPAddr:              ":8080",
		Role:                  "all",
		QueueDriver:           "postgres",
		ProbeConcurrency:      64,
		SchedulerInterval:     time.Second,
		SchedulerBatchSize:    200,
		SchedulerLeaseTTL:     15 * time.Second,
		WriterBatchSize:       500,
		WriterFlushInterval:   time.Second,
		WriterEvalConcurrency: 16,
		DBMaxConns:            40,
		DBMinConns:            4,
		PublicStatusCacheTTL:  15 * time.Second,
		SMTPPort:              587,
	}
}

func TestValidatePoolAndWriterEvalDefaults(t *testing.T) {
	cfg := validConfig()
	if err := cfg.Validate(); err != nil {
		t.Fatalf("valid config rejected: %v", err)
	}

	bad := validConfig()
	bad.DBMinConns = bad.DBMaxConns + 1
	if err := bad.Validate(); err == nil {
		t.Fatal("DB_MIN_CONNS > DB_MAX_CONNS must fail")
	}

	bad = validConfig()
	bad.DBMaxConns = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("DB_MAX_CONNS=0 must fail")
	}

	bad = validConfig()
	bad.WriterEvalConcurrency = 0
	if err := bad.Validate(); err == nil {
		t.Fatal("WRITER_EVAL_CONCURRENCY=0 must fail")
	}
}

func TestLoadPoolDefaultsFromEnv(t *testing.T) {
	t.Setenv("DB_MAX_CONNS", "12")
	t.Setenv("DB_MIN_CONNS", "2")
	t.Setenv("WRITER_EVAL_CONCURRENCY", "8")
	t.Setenv("ROLE", "all")
	t.Setenv("QUEUE_DRIVER", "postgres")
	cfg, err := Load()
	if err != nil {
		t.Fatal(err)
	}
	if cfg.DBMaxConns != 12 || cfg.DBMinConns != 2 || cfg.WriterEvalConcurrency != 8 {
		t.Fatalf("env pool settings not loaded: %+v", cfg)
	}
}
