package probe

import (
	"context"
	"crypto/rand"
	"fmt"
	"net"
	"os"
	"strings"
	"sync/atomic"
	"time"

	"github.com/SachinD6/upzo/internal/model"
	"golang.org/x/net/icmp"
	"golang.org/x/net/ipv4"
	"golang.org/x/net/ipv6"
)

const (
	icmpProtocolIPv4 = 1
	icmpProtocolIPv6 = 58
	pingSeq          = 1
)

var pingIDCounter atomic.Uint32

func init() {
	var b [2]byte
	if _, err := rand.Read(b[:]); err == nil {
		pingIDCounter.Store(uint32(b[0])<<8 | uint32(b[1]))
	} else {
		pingIDCounter.Store(uint32(os.Getpid()))
	}
}

func nextPingID() int {
	return int(pingIDCounter.Add(1) & 0xffff)
}

func (r *Runner) runPing(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	pingCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	start := time.Now()
	host := stripScheme(strings.TrimSpace(task.Target))
	dst, err := resolvePingIP(pingCtx, host)
	if err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("ping resolve %s: %v", host, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}

	isIPv6 := dst.To4() == nil
	conn, unprivileged, err := openPingConn(isIPv6)
	if err != nil {
		res.LatencyMs = durationMs(time.Since(start))
		res.Ok = false
		res.ErrorMessage = err.Error()
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	defer conn.Close()

	id := nextPingID()
	var (
		echoType icmp.Type = ipv4.ICMPTypeEcho
		proto              = icmpProtocolIPv4
	)
	if isIPv6 {
		echoType = ipv6.ICMPTypeEchoRequest
		proto = icmpProtocolIPv6
	}
	msg := icmp.Message{
		Type: echoType,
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
		n, peer, err := conn.ReadFrom(buf)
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
		if !replyMatchesSource(peer, dst) {
			continue
		}
		if !isEchoReplyProto(proto, buf[:n], id, pingSeq, !unprivileged) {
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
func openPingConn(isIPv6 bool) (*icmp.PacketConn, bool, error) {
	rawNet, udpNet, listenAddr := "ip4:icmp", "udp4", "0.0.0.0"
	if isIPv6 {
		rawNet, udpNet, listenAddr = "ip6:ipv6-icmp", "udp6", "::"
	}
	raw, rawErr := icmp.ListenPacket(rawNet, listenAddr)
	if rawErr == nil {
		return raw, false, nil
	}
	udp, udpErr := icmp.ListenPacket(udpNet, listenAddr)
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

func replyMatchesSource(addr net.Addr, dst net.IP) bool {
	if addr == nil || dst == nil {
		return false
	}
	var src net.IP
	switch a := addr.(type) {
	case *net.IPAddr:
		src = a.IP
	case *net.UDPAddr:
		src = a.IP
	default:
		return false
	}
	return src != nil && src.Equal(dst)
}

func resolvePingIP(ctx context.Context, host string) (net.IP, error) {
	if host == "" {
		return nil, fmt.Errorf("empty host")
	}
	if ip := net.ParseIP(host); ip != nil {
		if v4 := ip.To4(); v4 != nil {
			return v4, nil
		}
		return ip.To16(), nil
	}
	ips, err := net.DefaultResolver.LookupIP(ctx, "ip", host)
	if err != nil {
		return nil, err
	}
	var fallbackV6 net.IP
	for _, ip := range ips {
		if v4 := ip.To4(); v4 != nil {
			return v4, nil
		}
		if fallbackV6 == nil && ip.To16() != nil {
			fallbackV6 = ip.To16()
		}
	}
	if fallbackV6 != nil {
		return fallbackV6, nil
	}
	return nil, fmt.Errorf("no IP address for %s", host)
}

func isEchoReply(packet []byte, id, seq int, matchID bool) bool {
	return isEchoReplyProto(icmpProtocolIPv4, packet, id, seq, matchID)
}

func isEchoReplyProto(proto int, packet []byte, id, seq int, matchID bool) bool {
	msg, err := icmp.ParseMessage(proto, packet)
	if err != nil {
		return false
	}
	switch proto {
	case icmpProtocolIPv4:
		if msg.Type != ipv4.ICMPTypeEchoReply {
			return false
		}
	case icmpProtocolIPv6:
		if msg.Type != ipv6.ICMPTypeEchoReply {
			return false
		}
	default:
		return false
	}
	echo, ok := msg.Body.(*icmp.Echo)
	if !ok || echo.Seq != seq {
		return false
	}
	return !matchID || echo.ID == id
}
