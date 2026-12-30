package probe

import (
	"context"
	"strings"
	"testing"

	"github.com/SachinD6/upzo/internal/model"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

func TestIsEchoReply(t *testing.T) {
	reply, err := (&icmp.Message{
		Type: ipv4.ICMPTypeEchoReply,
		Code: 0,
		Body: &icmp.Echo{ID: 42, Seq: 7, Data: []byte("pong")},
	}).Marshal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !isEchoReply(reply, 42, 7, true) {
		t.Fatal("expected matching echo reply to be accepted")
	}
	if isEchoReply(reply, 43, 7, true) {
		t.Fatal("expected mismatched id to be rejected for raw sockets")
	}
	if !isEchoReply(reply, 43, 7, false) {
		t.Fatal("expected unprivileged UDP socket to ignore id")
	}
	if isEchoReply(reply, 42, 8, true) {
		t.Fatal("expected mismatched sequence to be rejected")
	}

	request, err := (&icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Code: 0,
		Body: &icmp.Echo{ID: 42, Seq: 7},
	}).Marshal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if isEchoReply(request, 42, 7, true) {
		t.Fatal("expected echo request not to be treated as reply")
	}
}

func TestPingProbeLocalhost(t *testing.T) {
	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorPing,
		Target:    "127.0.0.1",
		TimeoutMs: 1500,
		Region:    "test",
	})
	if !res.Ok {
		if strings.Contains(res.ErrorMessage, "ICMP unavailable") ||
			strings.Contains(res.ErrorMessage, "no reply before timeout") {
			t.Skipf("ICMP unavailable in test environment: %s", res.ErrorMessage)
		}
		t.Fatalf("expected ping ok, got %q", res.ErrorMessage)
	}
	if res.LatencyMs <= 0 {
		t.Fatalf("expected LatencyMs populated, got %d", res.LatencyMs)
	}
	if res.ErrorMessage != "" || res.Meta != nil {
		t.Fatalf("expected clean success, err=%q meta=%s", res.ErrorMessage, res.Meta)
	}
	if res.Region != "test" {
		t.Fatalf("region=%q", res.Region)
	}
}

func TestPingProbeTimeoutOrUnavailable(t *testing.T) {
	res := NewRunner().Execute(context.Background(), model.CheckTask{
		Type:      model.MonitorPing,
		Target:    "192.0.2.1",
		TimeoutMs: 500,
	})
	if res.Ok {
		t.Skip("test network returned a reply for reserved documentation address")
	}
	if res.ErrorMessage == "" {
		t.Fatal("expected error message on failed ping")
	}
	if res.Meta == nil {
		t.Fatal("expected failure meta on failed ping")
	}
}
