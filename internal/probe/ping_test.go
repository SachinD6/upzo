package probe

import (
	"context"
	"net"
	"strings"
	"testing"

	"github.com/SachinD6/upzo/internal/model"

	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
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

func TestIsEchoReplyIPv6(t *testing.T) {
	reply, err := (&icmp.Message{
		Type: ipv6.ICMPTypeEchoReply,
		Code: 0,
		Body: &icmp.Echo{ID: 99, Seq: 1, Data: []byte("pong6")},
	}).Marshal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if !isEchoReplyProto(icmpProtocolIPv6, reply, 99, 1, true) {
		t.Fatal("expected matching ICMPv6 echo reply to be accepted")
	}
	if isEchoReplyProto(icmpProtocolIPv6, reply, 100, 1, true) {
		t.Fatal("expected mismatched ICMPv6 echo reply id to be rejected")
	}

	req, err := (&icmp.Message{
		Type: ipv6.ICMPTypeEchoRequest,
		Code: 0,
		Body: &icmp.Echo{ID: 99, Seq: 1},
	}).Marshal(nil)
	if err != nil {
		t.Fatal(err)
	}
	if isEchoReplyProto(icmpProtocolIPv6, req, 99, 1, true) {
		t.Fatal("expected ICMPv6 echo request not to be treated as reply")
	}
}

func TestReplyMatchesSource(t *testing.T) {
	dst4 := net.ParseIP("198.51.100.10").To4()
	other4 := net.ParseIP("198.51.100.11").To4()
	dst6 := net.ParseIP("2001:db8::1")

	if !replyMatchesSource(&net.IPAddr{IP: dst4}, dst4) {
		t.Fatal("expected matching IPAddr to pass")
	}
	if !replyMatchesSource(&net.UDPAddr{IP: dst4}, dst4) {
		t.Fatal("expected matching UDPAddr to pass")
	}
	if replyMatchesSource(&net.IPAddr{IP: other4}, dst4) {
		t.Fatal("expected mismatched IPAddr to fail")
	}
	if replyMatchesSource(&net.UDPAddr{IP: other4}, dst4) {
		t.Fatal("expected mismatched UDPAddr to fail")
	}
	if !replyMatchesSource(&net.IPAddr{IP: dst6}, dst6) {
		t.Fatal("expected matching IPv6 IPAddr to pass")
	}
	if replyMatchesSource(nil, dst4) {
		t.Fatal("expected nil addr to fail")
	}
	if replyMatchesSource(&net.TCPAddr{IP: dst4}, dst4) {
		t.Fatal("expected unexpected addr type to fail")
	}
}

func TestNextPingIDUnique(t *testing.T) {
	id1 := nextPingID()
	id2 := nextPingID()
	if id1 == id2 {
		t.Fatalf("expected distinct sequential ping IDs, got %d and %d", id1, id2)
	}
	if id1 < 0 || id1 > 0xffff || id2 < 0 || id2 > 0xffff {
		t.Fatalf("ping ID out of uint16 range: %d, %d", id1, id2)
	}
}

func TestStripSchemeAndPort(t *testing.T) {
	cases := []struct {
		in   string
		want string
	}{
		{"https://example.com:8443/health?a=1", "example.com"},
		{"example.com:9000", "example.com"},
		{"http://[::1]:8080/status", "::1"},
		{"[::1]:8080", "::1"},
		{"[2001:db8::1]", "2001:db8::1"},
		{"::1", "::1"},
		{"https://example.com/path", "example.com"},
	}
	for _, tc := range cases {
		if got := stripScheme(tc.in); got != tc.want {
			t.Errorf("stripScheme(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestResolvePingIP(t *testing.T) {
	v4, err := resolvePingIP(context.Background(), "127.0.0.1")
	if err != nil || v4.To4() == nil || !v4.Equal(net.ParseIP("127.0.0.1")) {
		t.Fatalf("unexpected v4 result: ip=%v err=%v", v4, err)
	}
	v6, err := resolvePingIP(context.Background(), "::1")
	if err != nil || v6.To4() != nil || !v6.Equal(net.ParseIP("::1")) {
		t.Fatalf("unexpected v6 result: ip=%v err=%v", v6, err)
	}
	if _, err := resolvePingIP(context.Background(), ""); err == nil {
		t.Fatal("expected error for empty host")
	}
}

// Note: raw ICMP sockets require CAP_NET_RAW (or net.ipv4.ping_group_range for
// unprivileged UDP ping fallback).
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
