package yamlconfig

import (
	"context"
	"encoding/json"
	"strings"
	"testing"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/store"
	"github.com/google/uuid"
)

type fakeRepo struct {
	monitors map[string]model.Monitor
	channels []model.NotificationChannel
	pages    map[string]model.StatusPage
}

func newFakeRepo() *fakeRepo {
	return &fakeRepo{
		monitors: make(map[string]model.Monitor),
		pages:    make(map[string]model.StatusPage),
	}
}

func (f *fakeRepo) ListMonitors(_ context.Context, _ store.MonitorFilter) ([]model.Monitor, error) {
	out := make([]model.Monitor, 0, len(f.monitors))
	for _, m := range f.monitors {
		out = append(out, m)
	}
	return out, nil
}

func (f *fakeRepo) ListChannels(_ context.Context, redact bool) ([]model.NotificationChannel, error) {
	out := make([]model.NotificationChannel, len(f.channels))
	for i, c := range f.channels {
		if redact {
			c.Config = store.RedactChannelConfig(c.Config)
		}
		out[i] = c
	}
	return out, nil
}

func (f *fakeRepo) ListStatusPages(_ context.Context) ([]model.StatusPage, error) {
	out := make([]model.StatusPage, 0, len(f.pages))
	for _, p := range f.pages {
		out = append(out, p)
	}
	return out, nil
}

func (f *fakeRepo) UpsertMonitorBySlug(_ context.Context, input model.Monitor) (model.Monitor, error) {
	slug := store.Slugify(input.Slug)
	if existing, ok := f.monitors[slug]; ok {
		input.ID = existing.ID
	} else {
		input.ID = uuid.New()
	}
	input.Slug = slug
	f.monitors[slug] = input
	return input, nil
}

func (f *fakeRepo) UpsertStatusPageBySlug(_ context.Context, in store.StatusPageInput) (model.StatusPage, error) {
	slug := store.Slugify(in.Slug)
	id := uuid.New()
	if existing, ok := f.pages[slug]; ok {
		id = existing.ID
	}
	page := model.StatusPage{
		ID:          id,
		Slug:        slug,
		Title:       in.Title,
		Description: in.Description,
		AccentColor: in.AccentColor,
		Theme:       in.Theme,
		IsPublic:    true,
		ShowLatency: true,
	}
	if in.IsPublic != nil {
		page.IsPublic = *in.IsPublic
	}
	if in.ShowLatency != nil {
		page.ShowLatency = *in.ShowLatency
	}
	for _, g := range in.Groups {
		sg := model.StatusPageGroup{ID: uuid.New(), Name: g.Name, Position: g.Position}
		for _, item := range g.Items {
			sg.Items = append(sg.Items, model.StatusPageMonitor{
				MonitorID:   item.MonitorID,
				DisplayName: item.DisplayName,
				Position:    item.Position,
			})
		}
		page.Groups = append(page.Groups, sg)
	}
	f.pages[slug] = page
	return page, nil
}

func TestSyncAndExportRoundTrip(t *testing.T) {
	repo := newFakeRepo()
	repo.channels = []model.NotificationChannel{
		{
			ID:      uuid.New(),
			Name:    "Ops Telegram",
			Type:    model.ChannelTelegram,
			Enabled: true,
			Events:  []string{"down", "recovered"},
			Config:  json.RawMessage(`{"bot_token":"123456:super-secret","chat_id":"-100999"}`),
		},
	}

	inputYAML := `
version: 1
monitors:
  - slug: core-api
    name: Core API
    type: http
    target: https://api.upzo.dev/healthz
    interval_seconds: 30
    regions: [us-east-1, eu-central-1]
    assertions:
      status_codes: [200]
    tags: [prod]
channels:
  - name: Ignored Redacted Channel
    type: telegram
    enabled: false
status_pages:
  - slug: default
    title: Upzo Cloud Status
    groups:
      - name: Core Platform
        items:
          - monitor_slug: core-api
            display_name: API Gateway
          - monitor_slug: does-not-exist
            display_name: Missing
`

	res, err := Sync(context.Background(), repo, []byte(inputYAML))
	if err != nil {
		t.Fatalf("Sync failed: %v", err)
	}
	if res.MonitorsSynced != 1 || res.StatusPagesSynced != 1 {
		t.Fatalf("unexpected sync counts: %+v", res)
	}
	if len(res.Warnings) != 2 {
		t.Fatalf("expected 2 warnings (channels + unknown slug), got %v", res.Warnings)
	}

	exported, err := Export(context.Background(), repo)
	if err != nil {
		t.Fatalf("Export failed: %v", err)
	}
	out := string(exported)
	if strings.Contains(out, "super-secret") {
		t.Fatalf("expected channel bot_token to be redacted in export:\n%s", out)
	}
	if !strings.Contains(out, "monitor_slug: core-api") {
		t.Fatalf("expected status page to export monitor_slug reference:\n%s", out)
	}
	if !strings.Contains(out, "Core API") {
		t.Fatalf("expected exported YAML to contain monitor name:\n%s", out)
	}
}

func TestSyncValidationErrors(t *testing.T) {
	repo := newFakeRepo()
	if _, err := Sync(context.Background(), repo, []byte("   ")); err == nil {
		t.Fatalf("expected error on empty yaml")
	}
	if _, err := Sync(context.Background(), repo, []byte("monitors:\n  - target: https://example.com\n")); err == nil {
		t.Fatalf("expected error when monitor name is missing")
	}
}
