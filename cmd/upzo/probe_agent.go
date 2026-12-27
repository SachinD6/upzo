package main

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"strings"
	"time"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/api"
	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/probe"
)

type probeAgentJob struct {
	cancel    context.CancelFunc
	signature string
}

type probeAgentConfigResponse struct {
	Region   string          `json:"region"`
	Monitors []model.Monitor `json:"monitors"`
}

func runProbeAgent(ctx context.Context, controlURL, token string, logger *slog.Logger) error {
	controlURL = strings.TrimRight(strings.TrimSpace(controlURL), "/")
	token = strings.TrimSpace(token)
	if controlURL == "" || token == "" {
		return fmt.Errorf("probe agent requires UPZO_CONTROL_PLANE_URL and UPZO_PROBE_TOKEN")
	}
	if logger == nil {
		logger = slog.Default()
	}
	client := &http.Client{Timeout: 25 * time.Second}
	runner := probe.NewRunner()
	jobs := make(map[uuid.UUID]*probeAgentJob)
	defer func() {
		for _, job := range jobs {
			job.cancel()
		}
	}()

	syncJobs := func() {
		cfg, err := fetchProbeAgentConfig(ctx, client, controlURL, token)
		if err != nil {
			if ctx.Err() == nil {
				logger.Warn("probe agent config fetch failed", "err", err)
			}
			return
		}
		desired := make(map[uuid.UUID]model.Monitor, len(cfg.Monitors))
		for _, m := range cfg.Monitors {
			desired[m.ID] = m
		}
		for id, job := range jobs {
			if _, keep := desired[id]; !keep {
				job.cancel()
				delete(jobs, id)
			}
		}
		for id, m := range desired {
			sig := probeAgentMonitorSignature(m)
			if job, ok := jobs[id]; ok {
				if job.signature == sig {
					continue
				}
				job.cancel()
				delete(jobs, id)
			}
			jobCtx, cancel := context.WithCancel(ctx)
			jobs[id] = &probeAgentJob{cancel: cancel, signature: sig}
			go runProbeAgentMonitor(jobCtx, runner, client, controlURL, token, cfg.Region, m, logger)
		}
		logger.Info("probe agent synced", "region", cfg.Region, "monitors", len(desired))
	}

	syncJobs()
	ticker := time.NewTicker(10 * time.Second)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return nil
		case <-ticker.C:
			syncJobs()
		}
	}
}

func fetchProbeAgentConfig(ctx context.Context, client *http.Client, controlURL, token string) (probeAgentConfigResponse, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, controlURL+"/api/v1/probe-agent/monitors", nil)
	if err != nil {
		return probeAgentConfigResponse{}, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("X-Upzo-Version", api.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return probeAgentConfigResponse{}, err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return probeAgentConfigResponse{}, fmt.Errorf("config http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	var out probeAgentConfigResponse
	if err := json.Unmarshal(body, &out); err != nil {
		return probeAgentConfigResponse{}, fmt.Errorf("decode config: %w", err)
	}
	return out, nil
}

func probeAgentMonitorSignature(m model.Monitor) string {
	raw, _ := json.Marshal(struct {
		Name            string
		Slug            string
		Type            model.MonitorType
		Target          string
		Method          string
		Headers         map[string]string
		Body            string
		IntervalSeconds int
		TimeoutMs       int
		Assertions      model.Assertions
		Regions         []string
		FollowRedirects bool
		VerifyTLS       bool
		DNSRecordType   string
		DNSExpected     string
		TLSWarnDays     int
		Paused          bool
	}{
		m.Name, m.Slug, m.Type, m.Target, m.Method, m.Headers, m.Body,
		m.IntervalSeconds, m.TimeoutMs, m.Assertions, m.Regions,
		m.FollowRedirects, m.VerifyTLS, m.DNSRecordType, m.DNSExpected,
		m.TLSWarnDays, m.Paused,
	})
	return string(raw)
}

func runProbeAgentMonitor(ctx context.Context, runner *probe.Runner, client *http.Client, controlURL, token, region string, m model.Monitor, logger *slog.Logger) {
	interval := time.Duration(m.IntervalSeconds) * time.Second
	if interval < 5*time.Second {
		interval = 5 * time.Second
	}
	for {
		task := model.CheckTask{
			TaskID:          "agent-" + uuid.NewString(),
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
		res := runner.Execute(ctx, task)
		if res.MonitorID == uuid.Nil {
			res.MonitorID = m.ID
		}
		res.Region = region
		if err := postProbeAgentResult(ctx, client, controlURL, token, res); err != nil && ctx.Err() == nil {
			logger.Warn("probe agent result upload failed", "monitor", m.Name, "err", err)
		}
		timer := time.NewTimer(interval)
		select {
		case <-ctx.Done():
			timer.Stop()
			return
		case <-timer.C:
		}
	}
}

func postProbeAgentResult(ctx context.Context, client *http.Client, controlURL, token string, result model.CheckResult) error {
	raw, err := json.Marshal(result)
	if err != nil {
		return err
	}
	reqCtx, cancel := context.WithTimeout(ctx, 20*time.Second)
	defer cancel()
	req, err := http.NewRequestWithContext(reqCtx, http.MethodPost, controlURL+"/api/v1/probe-agent/results", bytes.NewReader(raw))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")
	req.Header.Set("X-Upzo-Version", api.AppVersion)
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 4096))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return fmt.Errorf("result http %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}
