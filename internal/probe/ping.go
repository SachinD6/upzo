package probe

import (
	"context"
	"fmt"
	"net"
	"os"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/model"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
)

const (
	icmpProtocolIPv4 = 1
	pingSeq          = 1
)

func (r *Runner) runPing(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	host := stripScheme(strings.TrimSpace(task.Target))
	dst, err := resolveIPv4(pingCtx, host)
	if err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("ping resolve %s: %v", host, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}

	conn, unprivileged, err := openPingConn()
	if err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = err.Error()
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	defer conn.Close()

	id := os.Getpid() & 0xffff
	msg := icmp.Message{
		Type: ipv4.ICMPTypeEcho,
		Code: 0,
		Body: &icmp.Echo{ID: id, Seq: pingSeq, Data: []byte("upzo-ping")},
	}
	msgBytes, err := msg.Marshal(nil)
	if err != nil {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("ping marshal echo request: %v", err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}

	deadline, ok := pingCtx.Deadline()
	if !ok {
		deadline = time.Now().Add(timeout)
	}
	_ = conn.SetDeadline(deadline)
	stop := context.AfterFunc(pingCtx, func() { _ = conn.SetDeadline(time.Now()) })
	defer stop()

	start = time.Now()
	if _, err := conn.WriteTo(msgBytes, pingAddr(dst, unprivileged)); err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("ping %s: send echo request: %v", host, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}

	buf := make([]byte, 1500)
	for {
		n, _, err := conn.ReadFrom(buf)
		if err != nil {
			res.LatencyMs = durationMs(time.Since(start))
			res.Ok = false
			if pingCtx.Err() != nil {
				res.ErrorMessage = fmt.Sprintf("ping %s: no reply before timeout", host)
				res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage, Timeout: true})
			} else {
				res.ErrorMessage = fmt.Sprintf("ping %s: %v", host, err)
				res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
			}
			return
		}
		if !isEchoReply(buf[:n], id, pingSeq, !unprivileged) {
			continue
		}
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = true
		res.ErrorMessage = ""
		res.Meta = nil
		return
	}
}

// openPingConn prefers a raw ICMP socket and falls back to the unprivileged
// UDP ping socket only when the raw socket cannot be opened.
func openPingConn() (*icmp.PacketConn, bool, error) {
	raw, rawErr := icmp.ListenPacket("ip4:icmp", "0.0.0.0")
	if rawErr == nil {
		return raw, false, nil
	}
	udp, udpErr := icmp.ListenPacket("udp4", "0.0.0.0")
	if udpErr == nil {
		return udp, true, nil
	}
	return nil, false, fmt.Errorf("ping: ICMP unavailable (raw socket: %v; unprivileged udp ping: %v); grant NET_RAW capability or enable net.ipv4.ping_group_range", rawErr, udpErr)
}

func pingAddr(ip net.IP, unprivileged bool) net.Addr {
	if unprivileged {
		return &net.UDPAddr{IP: ip}
	}
	return &net.IPAddr{IP: ip}
}

func resolveIPv4(ctx context.Context, host string) (net.IP, error) {
	if host == "" {
		return nil, fmt.Errorf("empty host")
	}
	if ip := net.ParseIP(host); ip != nil {
		v4 := ip.To4()
		if v4 == nil {
			return nil, fmt.Errorf("no IPv4 address for %s", host)
		}
		return v4, nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip4", host)
	if err != nil {
		return nil, err
	}
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4, nil
		}
	}
	return nil, fmt.Errorf("no IPv4 address for %s", host)
}

func isEchoReply(packet []byte, id, seq int, matchID bool) bool {
	msg, err := icmp.ParseMessage(icmpProtocolIPv4, packet)
	if err != nil || msg.Type != ipv4.ICMPTypeEchoReply {
		return false
	}
	echo, ok := msg.Body.(*icmp.Echo)
	if !ok || echo.Seq != seq {
		return false
	}
	return !matchID || echo.ID == id
}
