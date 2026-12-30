package probe

import (
	"context"
	"crypto/tls"
	"fmt"
	"net"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

func (r *Runner) runTLS(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	dialCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	host, port := splitHostPortDefault(stripSchemeHostPort(task.Target), "443")
	addr := net.JoinHostPort(host, port)

	start := time.Now()
	d := net.Dialer{Timeout: timeout}
	rawConn, err := d.DialContext(dialCtx, "tcp", addr)
	if err != nil {
		elapsed := time.Since(start)
		res.LatencyMs = durationMs(elapsed)
		res.TCPMs = durationMs(elapsed)
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("tcp dial %s: %v", addr, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	defer rawConn.Close()
	res.TCPMs = durationMs(time.Since(start))

	tlsStart := time.Now()
	tlsConn := tls.Client(rawConn, &tls.Config{
		ServerName:         host,
		InsecureSkipVerify: !task.VerifyTLS, //nolint:gosec // explicit monitor option
		MinVersion:         tls.VersionTLS12,
	})
	err = tlsConn.HandshakeContext(dialCtx)
	res.TLSMs = durationMs(time.Since(tlsStart))
	res.LatencyMs = durationMs(time.Since(start))
	if err != nil {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("tls handshake %s: %v", addr, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}

	state := tlsConn.ConnectionState()
	res.TTFBMs = res.TLSMs
	if len(state.PeerCertificates) == 0 {
		res.Ok = false
		res.ErrorMessage = "tls server presented no certificate"
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	leaf := state.PeerCertificates[0]
	expiry := leaf.NotAfter.UTC()
	res.TLSExpiry = &expiry

	meta := failureMeta{
		TLSCN:     leaf.Subject.CommonName,
		TLSIssuer: leaf.Issuer.String(),
		TLSExpiry: &expiry,
	}
	daysRemaining := time.Until(leaf.NotAfter).Hours() / 24
	warnDays := task.TLSWarnDays
	if warnDays <= 0 {
		warnDays = 14
	}
	if time.Now().After(leaf.NotAfter) {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("tls certificate for %s expired %s ago", host, time.Since(leaf.NotAfter).Round(time.Hour))
		meta.Error = res.ErrorMessage
		res.Meta = failureMetaJSON(meta)
		return
	}
	if daysRemaining < float64(warnDays) {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("tls certificate for %s expires in %.1f days (warn threshold %d days)", host, daysRemaining, warnDays)
		meta.Error = res.ErrorMessage
		res.Meta = failureMetaJSON(meta)
		return
	}
	res.Ok = true
	res.ErrorMessage = ""
	res.Meta = nil
}

func splitHostPortDefault(target, defaultPort string) (string, string) {
	if host, port, err := net.SplitHostPort(target); err == nil {
		return host, port
	}
	return target, defaultPort
}
