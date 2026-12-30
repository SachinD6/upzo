package alerter

import (
	"testing"

	"github.com/google/uuid"

	"github.com/SachinD6/upzo/internal/model"
)

func TestBuildPagerDutyPayloadTriggerAndResolve(t *testing.T) {
	incidentID := uuid.MustParse("11111111-1111-1111-1111-111111111111")
	down := model.AlertEvent{
		IncidentID:    &incidentID,
		MonitorName:   "API",
		MonitorTarget: "https://api.example.com",
		Event:         "down",
		Title:         "API is down",
		ErrorMessage:  "status 503",
	}
	got := BuildPagerDutyPayload("rk-test", down)
	if got["event_action"] != "trigger" {
		t.Fatalf("event_action=%v", got["event_action"])
	}
	if got["routing_key"] != "rk-test" {
		t.Fatalf("routing_key=%v", got["routing_key"])
	}
	if got["dedup_key"] != "incident:"+incidentID.String() {
		t.Fatalf("dedup_key=%v", got["dedup_key"])
	}
	payload, _ := got["payload"].(map[string]any)
	if payload["severity"] != "critical" {
		t.Fatalf("severity=%v", payload["severity"])
	}
	if payload["summary"] != "API is down" {
		t.Fatalf("summary=%v", payload["summary"])
	}

	recovered := down
	recovered.Event = "recovered"
	got = BuildPagerDutyPayload("rk-test", recovered)
	if got["event_action"] != "resolve" {
		t.Fatalf("resolve event_action=%v", got["event_action"])
	}
	if _, ok := got["payload"]; ok {
		t.Fatal("resolve payload should omit nested payload")
	}
	if got["dedup_key"] != "incident:"+incidentID.String() {
		t.Fatalf("resolve dedup_key=%v", got["dedup_key"])
	}
}

func TestBuildOpsgenieCreatePayload(t *testing.T) {
	monitorID := uuid.MustParse("22222222-2222-2222-2222-222222222222")
	ev := model.AlertEvent{
		MonitorID:     &monitorID,
		MonitorName:   "DB",
		MonitorTarget: "db.internal:5432",
		Event:         "down",
		ErrorMessage:  "connection refused",
	}
	got := BuildOpsgenieCreatePayload(ev)
	if got["alias"] != "monitor:"+monitorID.String() {
		t.Fatalf("alias=%v", got["alias"])
	}
	if got["priority"] != "P1" {
		t.Fatalf("priority=%v", got["priority"])
	}
	if got["message"] != "DB: DOWN" {
		t.Fatalf("message=%v", got["message"])
	}
	if got["description"] != "connection refused" {
		t.Fatalf("description=%v", got["description"])
	}
}
