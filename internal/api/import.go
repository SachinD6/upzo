package api

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strings"

	"github.com/SachinD6/upzo/internal/model"
	"github.com/SachinD6/upzo/internal/store"
	"github.com/SachinD6/upzo/internal/yamlconfig"
	"gopkg.in/yaml.v3"
)

type importError struct {
	Index int    `json:"index"`
	Slug  string `json:"slug,omitempty"`
	Error string `json:"error"`
}

const maxImportMonitors = 200

func (s *Server) handleImportMonitors(w http.ResponseWriter, r *http.Request) {
	role := currentUser(r).Role
	if role != "admin" && role != "member" {
		writeError(w, http.StatusForbidden, "admin or member role required")
		return
	}
	raw, err := io.ReadAll(io.LimitReader(r.Body, 2<<20))
	_ = r.Body.Close()
	if err != nil {
		writeError(w, http.StatusBadRequest, "failed to read body")
		return
	}
	monitors, err := parseImportMonitors(r.Header.Get("Content-Type"), r.URL.Query().Get("format"), raw)
	if err != nil {
		writeError(w, http.StatusBadRequest, err.Error())
		return
	}
	if len(monitors) > maxImportMonitors {
		writeError(w, http.StatusBadRequest, fmt.Sprintf("too many monitors in one import (max %d)", maxImportMonitors))
		return
	}

	created := make([]model.Monitor, 0, len(monitors))
	itemErrors := make([]importError, 0)
	for i, input := range monitors {
		mon, slug, errMsg := s.importOneMonitor(r, input)
		if errMsg != "" {
			itemErrors = append(itemErrors, importError{Index: i, Slug: slug, Error: errMsg})
			continue
		}
		created = append(created, mon)
		s.hub.Publish("monitor_status", mon)
	}
	if len(created) > 0 {
		s.statusCache.Invalidate("")
		s.invalidateBadge("")
	}
	writeJSON(w, http.StatusOK, map[string]any{"created": created, "errors": itemErrors})
}

func (s *Server) importOneMonitor(r *http.Request, input model.Monitor) (model.Monitor, string, string) {
	slug := input.Slug
	if slug == "" {
		slug = store.Slugify(input.Name)
	} else {
		slug = store.Slugify(slug)
	}
	if _, err := s.store.GetMonitorBySlug(r.Context(), slug); err == nil {
		return model.Monitor{}, slug, "slug already exists"
	} else if !errors.Is(err, store.ErrNotFound) {
		return model.Monitor{}, slug, err.Error()
	}
	mon, err := s.store.CreateMonitor(r.Context(), input)
	if err != nil {
		return model.Monitor{}, slug, importCreateError(err)
	}
	return mon, slug, ""
}

func importCreateError(err error) string {
	if errors.Is(err, store.ErrConflict) {
		return "slug already exists"
	}
	if errors.Is(err, store.ErrValidation) {
		return strings.TrimPrefix(err.Error(), store.ErrValidation.Error()+": ")
	}
	return err.Error()
}

func parseImportMonitors(contentType, format string, raw []byte) ([]model.Monitor, error) {
	if len(strings.TrimSpace(string(raw))) == 0 {
		return nil, fmt.Errorf("import payload is empty")
	}
	if wantsYAMLImport(contentType, format, raw) {
		return monitorsFromYAML(raw)
	}
	var body struct {
		Format   string          `json:"format"`
		YAML     string          `json:"yaml"`
		Monitors []model.Monitor `json:"monitors"`
	}
	if err := json.Unmarshal(raw, &body); err != nil {
		return nil, fmt.Errorf("invalid JSON body: %w", err)
	}
	if strings.EqualFold(body.Format, "yaml") {
		if strings.TrimSpace(body.YAML) == "" {
			return nil, fmt.Errorf("yaml field is required when format=yaml")
		}
		return monitorsFromYAML([]byte(body.YAML))
	}
	if body.Monitors == nil {
		return nil, fmt.Errorf("monitors array is required")
	}
	return body.Monitors, nil
}

func wantsYAMLImport(contentType, format string, raw []byte) bool {
	if strings.EqualFold(strings.TrimSpace(format), "yaml") {
		return true
	}
	ct := strings.ToLower(contentType)
	if strings.Contains(ct, "yaml") {
		return true
	}
	trim := strings.TrimSpace(string(raw))
	return strings.HasPrefix(trim, "version:") || strings.HasPrefix(trim, "monitors:")
}

func monitorsFromYAML(raw []byte) ([]model.Monitor, error) {
	var doc yamlconfig.Document
	if err := yaml.Unmarshal(raw, &doc); err != nil {
		return nil, fmt.Errorf("parse yaml: %w", err)
	}
	out := make([]model.Monitor, 0, len(doc.Monitors))
	for _, ms := range doc.Monitors {
		out = append(out, monitorFromYAMLSpec(ms))
	}
	return out, nil
}

func monitorFromYAMLSpec(ms yamlconfig.MonitorSpec) model.Monitor {
	follow := true
	if ms.FollowRedirects != nil {
		follow = *ms.FollowRedirects
	}
	verify := true
	if ms.VerifyTLS != nil {
		verify = *ms.VerifyTLS
	}
	return model.Monitor{
		Slug:                  ms.Slug,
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
	}
}
