package yamlconfig

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/store"
	"github.com/google/uuid"
	"gopkg.in/yaml.v3"
)

// Document is the top-level upzo.yaml config-as-code schema.
type Document struct {
	Version     int              `yaml:"version"`
	Monitors    []MonitorSpec    `yaml:"monitors"`
	Channels    []ChannelSpec    `yaml:"channels,omitempty"`
	StatusPages []StatusPageSpec `yaml:"status_pages,omitempty"`
}

// MonitorSpec represents a single monitor in upzo.yaml.
type MonitorSpec struct {
	Slug                  string            `yaml:"slug"`
	Name                  string            `yaml:"name"`
	Type                  model.MonitorType `yaml:"type"`
	Target                string            `yaml:"target"`
	Method                string            `yaml:"method,omitempty"`
	Headers               map[string]string `yaml:"headers,omitempty"`
	Body                  string            `yaml:"body,omitempty"`
	IntervalSeconds       int               `yaml:"interval_seconds,omitempty"`
	TimeoutMs             int               `yaml:"timeout_ms,omitempty"`
	Assertions            model.Assertions  `yaml:"assertions,omitempty"`
	Regions               []string          `yaml:"regions,omitempty"`
	QuorumThreshold       int               `yaml:"quorum_threshold,omitempty"`
	FailureThreshold      int               `yaml:"failure_threshold,omitempty"`
	RecoveryThreshold     int               `yaml:"recovery_threshold,omitempty"`
	FollowRedirects       *bool             `yaml:"follow_redirects,omitempty"`
	VerifyTLS             *bool             `yaml:"verify_tls,omitempty"`
	DNSRecordType         string            `yaml:"dns_record_type,omitempty"`
	DNSExpected           string            `yaml:"dns_expected,omitempty"`
	TLSWarnDays           int               `yaml:"tls_warn_days,omitempty"`
	HeartbeatGraceSeconds int               `yaml:"heartbeat_grace_seconds,omitempty"`
	Tags                  []string          `yaml:"tags,omitempty"`
	Paused                bool              `yaml:"paused,omitempty"`
}

// ChannelSpec is a redacted export representation of a notification channel.
type ChannelSpec struct {
	Name    string            `yaml:"name"`
	Type    model.ChannelType `yaml:"type"`
	Enabled bool              `yaml:"enabled"`
	Events  []string          `yaml:"events,omitempty"`
	Config  map[string]any    `yaml:"config,omitempty"`
}

// StatusPageSpec represents a status page in upzo.yaml.
type StatusPageSpec struct {
	Slug         string                `yaml:"slug"`
	Title        string                `yaml:"title"`
	Description  string                `yaml:"description,omitempty"`
	CustomDomain *string               `yaml:"custom_domain,omitempty"`
	LogoURL      string                `yaml:"logo_url,omitempty"`
	AccentColor  string                `yaml:"accent_color,omitempty"`
	Theme        string                `yaml:"theme,omitempty"`
	IsPublic     *bool                 `yaml:"is_public,omitempty"`
	ShowLatency  *bool                 `yaml:"show_latency,omitempty"`
	Groups       []StatusPageGroupSpec `yaml:"groups,omitempty"`
}

// StatusPageGroupSpec represents a named monitor group on a status page.
type StatusPageGroupSpec struct {
	Name  string                    `yaml:"name"`
	Items []StatusPageGroupItemSpec `yaml:"items,omitempty"`
}

// StatusPageGroupItemSpec references a monitor by slug for portable YAML configs.
type StatusPageGroupItemSpec struct {
	MonitorSlug string `yaml:"monitor_slug"`
	DisplayName string `yaml:"display_name,omitempty"`
}

// SyncResult summarizes what Sync applied and any non-fatal warnings.
type SyncResult struct {
	MonitorsSynced    int      `json:"monitors_synced"`
	StatusPagesSynced int      `json:"status_pages_synced"`
	Warnings          []string `json:"warnings"`
}

// Repository is the minimal persistence interface required by Export and Sync.
// *store.Store implements this interface.
type Repository interface {
	ListMonitors(ctx context.Context, f store.MonitorFilter) ([]model.Monitor, error)
	ListChannels(ctx context.Context, redact bool) ([]model.NotificationChannel, error)
	ListStatusPages(ctx context.Context) ([]model.StatusPage, error)
	UpsertMonitorBySlug(ctx context.Context, input model.Monitor) (model.Monitor, error)
	UpsertStatusPageBySlug(ctx context.Context, in store.StatusPageInput) (model.StatusPage, error)
}

// Export serializes current monitors, redacted channels, and status pages to YAML.
func Export(ctx context.Context, repo Repository) ([]byte, error) {
	monitors, err := repo.ListMonitors(ctx, store.MonitorFilter{})
	if err != nil {
		return nil, fmt.Errorf("list monitors: %w", err)
	}
	channels, err := repo.ListChannels(ctx, true)
	if err != nil {
		return nil, fmt.Errorf("list channels: %w", err)
	}
	pages, err := repo.ListStatusPages(ctx)
	if err != nil {
		return nil, fmt.Errorf("list status pages: %w", err)
	}

	slugByID := make(map[uuid.UUID]string, len(monitors))
	doc := Document{
		Version:     1,
		Monitors:    make([]MonitorSpec, 0, len(monitors)),
		Channels:    make([]ChannelSpec, 0, len(channels)),
		StatusPages: make([]StatusPageSpec, 0, len(pages)),
	}

	for _, m := range monitors {
		slugByID[m.ID] = m.Slug
		follow := m.FollowRedirects
		verify := m.VerifyTLS
		doc.Monitors = append(doc.Monitors, MonitorSpec{
			Slug:                  m.Slug,
			Name:                  m.Name,
			Type:                  m.Type,
			Target:                m.Target,
			Method:                m.Method,
			Headers:               m.Headers,
			Body:                  m.Body,
			IntervalSeconds:       m.IntervalSeconds,
			TimeoutMs:             m.TimeoutMs,
			Assertions:            m.Assertions,
			Regions:               m.Regions,
			QuorumThreshold:       m.QuorumThreshold,
			FailureThreshold:      m.FailureThreshold,
			RecoveryThreshold:     m.RecoveryThreshold,
			FollowRedirects:       &follow,
			VerifyTLS:             &verify,
			DNSRecordType:         m.DNSRecordType,
			DNSExpected:           m.DNSExpected,
			TLSWarnDays:           m.TLSWarnDays,
			HeartbeatGraceSeconds: m.HeartbeatGraceSeconds,
			Tags:                  m.Tags,
			Paused:                m.Paused,
		})
	}

	for _, ch := range channels {
		var cfg map[string]any
		if len(ch.Config) > 0 {
			_ = json.Unmarshal(ch.Config, &cfg)
		}
		doc.Channels = append(doc.Channels, ChannelSpec{
			Name:    ch.Name,
			Type:    ch.Type,
			Enabled: ch.Enabled,
			Events:  ch.Events,
			Config:  cfg,
		})
	}

	for _, p := range pages {
		isPub := p.IsPublic
		showLat := p.ShowLatency
		ps := StatusPageSpec{
			Slug:         p.Slug,
			Title:        p.Title,
			Description:  p.Description,
			CustomDomain: p.CustomDomain,
			LogoURL:      p.LogoURL,
			AccentColor:  p.AccentColor,
			Theme:        p.Theme,
			IsPublic:     &isPub,
			ShowLatency:  &showLat,
		}
		for _, g := range p.Groups {
			gs := StatusPageGroupSpec{Name: g.Name}
			for _, item := range g.Items {
				slug := slugByID[item.MonitorID]
				if slug == "" {
					continue
				}
				gs.Items = append(gs.Items, StatusPageGroupItemSpec{
					MonitorSlug: slug,
					DisplayName: item.DisplayName,
				})
			}
			ps.Groups = append(ps.Groups, gs)
		}
		doc.StatusPages = append(doc.StatusPages, ps)
	}

	return yaml.Marshal(doc)
}

// Sync parses, validates, and upserts monitors and status pages from YAML bytes.
func Sync(ctx context.Context, repo Repository, data []byte) (SyncResult, error) {
	result := SyncResult{Warnings: []string{}}
	if len(strings.TrimSpace(string(data))) == 0 {
		return result, fmt.Errorf("yaml payload is empty")
	}

	var doc Document
	if err := yaml.Unmarshal(data, &doc); err != nil {
		return result, fmt.Errorf("parse yaml: %w", err)
	}

	if len(doc.Channels) > 0 {
		result.Warnings = append(result.Warnings, "channels section is exported redacted and is not overwritten by YAML sync; manage secrets via the UI or API")
	}

	// Build slug -> ID map from existing monitors first so status pages can reference them.
	existing, err := repo.ListMonitors(ctx, store.MonitorFilter{})
	if err != nil {
		return result, fmt.Errorf("load existing monitors: %w", err)
	}
	slugToID := make(map[string]uuid.UUID, len(existing)+len(doc.Monitors))
	for _, m := range existing {
		slugToID[m.Slug] = m.ID
	}

	for i, ms := range doc.Monitors {
		mon, slug, err := monitorFromSpec(i, ms)
		if err != nil {
			return result, err
		}
		upserted, err := repo.UpsertMonitorBySlug(ctx, mon)
		if err != nil {
			return result, fmt.Errorf("monitors[%d] (%s): %w", i, slug, err)
		}
		slugToID[upserted.Slug] = upserted.ID
		result.MonitorsSynced++
	}

	for i, ps := range doc.StatusPages {
		if err := syncStatusPage(ctx, repo, i, ps, slugToID, &result); err != nil {
			return result, err
		}
	}

	return result, nil
}

func monitorFromSpec(i int, ms MonitorSpec) (model.Monitor, string, error) {
	if strings.TrimSpace(ms.Name) == "" {
		return model.Monitor{}, "", fmt.Errorf("monitors[%d]: name is required", i)
	}
	slug := ms.Slug
	if slug == "" {
		slug = store.Slugify(ms.Name)
	}
	follow := true
	if ms.FollowRedirects != nil {
		follow = *ms.FollowRedirects
	}
	verify := true
	if ms.VerifyTLS != nil {
		verify = *ms.VerifyTLS
	}
	return model.Monitor{
		Slug:                  slug,
		Name:                  ms.Name,
		Type:                  ms.Type,
		Target:                ms.Target,
		Method:                ms.Method,
		Headers:               ms.Headers,
		Body:                  ms.Body,
		IntervalSeconds:       ms.IntervalSeconds,
		TimeoutMs:             ms.TimeoutMs,
		Assertions:            ms.Assertions,
		Regions:               ms.Regions,
		QuorumThreshold:       ms.QuorumThreshold,
		FailureThreshold:      ms.FailureThreshold,
		RecoveryThreshold:     ms.RecoveryThreshold,
		FollowRedirects:       follow,
		VerifyTLS:             verify,
		DNSRecordType:         ms.DNSRecordType,
		DNSExpected:           ms.DNSExpected,
		TLSWarnDays:           ms.TLSWarnDays,
		HeartbeatGraceSeconds: ms.HeartbeatGraceSeconds,
		Tags:                  ms.Tags,
		Paused:                ms.Paused,
	}, slug, nil
}

func syncStatusPage(ctx context.Context, repo Repository, i int, ps StatusPageSpec, slugToID map[string]uuid.UUID, result *SyncResult) error {
	if strings.TrimSpace(ps.Title) == "" {
		return fmt.Errorf("status_pages[%d]: title is required", i)
	}
	slug := ps.Slug
	if slug == "" {
		slug = store.Slugify(ps.Title)
	}

	groups := make([]store.StatusPageGroupInput, 0, len(ps.Groups))
	for gi, gs := range ps.Groups {
		groupIn := store.StatusPageGroupInput{
			Name:     gs.Name,
			Position: gi,
			Items:    make([]store.StatusPageMonitorInput, 0, len(gs.Items)),
		}
		for mi, item := range gs.Items {
			targetSlug := store.Slugify(item.MonitorSlug)
			mid, ok := slugToID[targetSlug]
			if !ok {
				result.Warnings = append(result.Warnings, fmt.Sprintf("status_pages[%s].groups[%s]: unknown monitor_slug %q skipped", slug, gs.Name, item.MonitorSlug))
				continue
			}
			groupIn.Items = append(groupIn.Items, store.StatusPageMonitorInput{
				MonitorID:   mid,
				DisplayName: item.DisplayName,
				Position:    mi,
			})
		}
		groups = append(groups, groupIn)
	}

	in := store.StatusPageInput{
		Slug:         slug,
		Title:        ps.Title,
		Description:  ps.Description,
		CustomDomain: ps.CustomDomain,
		LogoURL:      ps.LogoURL,
		AccentColor:  ps.AccentColor,
		Theme:        ps.Theme,
		IsPublic:     ps.IsPublic,
		ShowLatency:  ps.ShowLatency,
		Groups:       groups,
	}
	if _, err := repo.UpsertStatusPageBySlug(ctx, in); err != nil {
		return fmt.Errorf("status_pages[%d] (%s): %w", i, slug, err)
	}
	result.StatusPagesSynced++
	return nil
}
