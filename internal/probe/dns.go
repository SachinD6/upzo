package probe

import (
	"context"
	"fmt"
	"net"
	"strings"
	"time"

	"github.com/SachinD6/upzo/internal/model"
)

func (r *Runner) runDNS(ctx context.Context, task model.CheckTask, res *model.CheckResult) {
	timeout := checkTimeout(task)
	lookupCtx, cancel := context.WithTimeout(ctx, timeout)
	defer cancel()

	recordType := strings.ToUpper(strings.TrimSpace(task.DNSRecordType))
	if recordType == "" {
		recordType = "A"
	}
	host := stripScheme(task.Target)
	resolver := net.DefaultResolver

	start := time.Now()
	var (
		records []string
		err     error
	)
	switch recordType {
	case "A", "AAAA":
		var ips []net.IP
		ips, err = resolver.LookupIP(lookupCtx, "ip", host)
		if err == nil {
			for _, ip := range ips {
				if recordType == "A" && ip.To4() == nil {
					continue
				}
				if recordType == "AAAA" && ip.To4() != nil {
					continue
				}
				records = append(records, ip.String())
			}
			if len(records) == 0 {
				err = fmt.Errorf("no %s records for %s", recordType, host)
			}
		}
	case "CNAME":
		var cname string
		cname, err = resolver.LookupCNAME(lookupCtx, host)
		if err == nil {
			records = append(records, cname)
		}
	case "TXT":
		records, err = resolver.LookupTXT(lookupCtx, host)
	case "MX":
		var mxs []*net.MX
		mxs, err = resolver.LookupMX(lookupCtx, host)
		if err == nil {
			for _, mx := range mxs {
				records = append(records, mx.Host)
			}
			if len(records) == 0 {
				err = fmt.Errorf("no MX records for %s", host)
			}
		}
	default:
		err = fmt.Errorf("unsupported dns record type %q", recordType)
	}
	elapsed := time.Since(start)
	res.LatencyMs = durationMs(elapsed)
	res.DNSMs = durationMs(elapsed)

	if err != nil {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("dns %s lookup %s: %v", recordType, host, err)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage})
		return
	}
	if task.DNSExpected != "" && !dnsRecordsMatch(records, task.DNSExpected) {
		res.Ok = false
		res.ErrorMessage = fmt.Sprintf("dns %s records %v did not match expected %q", recordType, records, task.DNSExpected)
		res.Meta = failureMetaJSON(failureMeta{Error: res.ErrorMessage, Records: records})
		return
	}
	res.Ok = true
	res.ErrorMessage = ""
	res.Meta = nil
}

func dnsRecordsMatch(records []string, expected string) bool {
	exp := normalizeDNSValue(expected)
	if exp == "" {
		return true
	}
	for _, rec := range records {
		norm := normalizeDNSValue(rec)
		if norm == exp || strings.Contains(norm, exp) {
			return true
		}
	}
	return false
}

func normalizeDNSValue(s string) string {
	s = strings.ToLower(strings.TrimSpace(s))
	s = strings.TrimSuffix(s, ".")
	return s
}

func stripSchemeHostPort(target string) string {
	if i := strings.Index(target, "://"); i >= 0 {
		target = target[i+3:]
	}
	if i := strings.IndexAny(target, "/?#"); i >= 0 {
		target = target[:i]
	}
	return target
}

func stripScheme(target string) string {
	target = stripSchemeHostPort(target)
	if host, _, err := net.SplitHostPort(target); err == nil {
		return host
	}
	if strings.HasPrefix(target, "[") && strings.HasSuffix(target, "]") {
		return strings.TrimSuffix(strings.TrimPrefix(target, "["), "]")
	}
	return target
}
