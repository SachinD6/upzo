package main

import (
	"context"
	"crypto/tls"
	"flag"
	"fmt"
	"io"
	"math"
	"math/rand"
	"net/http"
	"net/http/httptrace"
	"os"
	"runtime"
	"sort"
	"sync"
	"sync/atomic"
	"time"
)

func main() {
	mode := flag.String("mode", "load", "mode: target | load")

	// Target flags
	listenAddr := flag.String("listen", ":18080", "target server listen address")
	targetLatency := flag.Duration("latency", 20*time.Millisecond, "mock target base latency")
	targetJitter := flag.Duration("jitter", 5*time.Millisecond, "mock target random latency jitter (+/-)")
	failRate := flag.Float64("fail-rate", 0.01, "mock target HTTP 503 failure ratio [0..1]")

	// Load flags
	targetURL := flag.String("target", "http://127.0.0.1:18080/health", "target URL for load test")
	monitors := flag.Int("monitors", 10000, "number of virtual monitors to simulate")
	concurrency := flag.Int("concurrency", 256, "number of concurrent probe workers")
	duration := flag.Duration("duration", 10*time.Second, "load test duration")
	timeout := flag.Duration("timeout", 3*time.Second, "per-request timeout")
	markdown := flag.Bool("markdown", true, "print README-ready markdown table")
	flag.Parse()

	switch *mode {
	case "target":
		runTarget(*listenAddr, *targetLatency, *targetJitter, *failRate)
	case "load":
		runLoad(*targetURL, *monitors, *concurrency, *duration, *timeout, *markdown)
	default:
		fmt.Fprintf(os.Stderr, "unknown --mode %q (expected target or load)\n", *mode)
		os.Exit(2)
	}
}

func runTarget(addr string, baseLat, jitter time.Duration, failRate float64) {
	mux := http.NewServeMux()
	var total atomic.Int64

	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		n := total.Add(1)
		sleep := baseLat
		if jitter > 0 {
			delta := time.Duration(rand.Int63n(int64(jitter)*2)) - jitter
			sleep += delta
		}
		if sleep > 0 {
			timer := time.NewTimer(sleep)
			select {
			case <-timer.C:
			case <-r.Context().Done():
				timer.Stop()
				return
			}
		}
		if failRate > 0 && rand.Float64() < failRate {
			w.WriteHeader(http.StatusServiceUnavailable)
			_, _ = fmt.Fprintf(w, `{"ok":false,"seq":%d}`, n)
			return
		}
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusOK)
		_, _ = fmt.Fprintf(w, `{"ok":true,"seq":%d}`, n)
	})

	srv := &http.Server{
		Addr:              addr,
		Handler:           mux,
		ReadHeaderTimeout: 5 * time.Second,
	}
	fmt.Printf("upzo-bench target listening on %s (latency=%s jitter=%s fail-rate=%.4f)\n",
		addr, baseLat, jitter, failRate)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		fmt.Fprintf(os.Stderr, "target server error: %v\n", err)
		os.Exit(1)
	}
}

type sample struct {
	totalMs float64
	dnsMs   float64
	tcpMs   float64
	tlsMs   float64
	ttfbMs  float64
	ok      bool
}

func runLoad(targetURL string, monitors, concurrency int, duration, timeout time.Duration, markdown bool) {
	if monitors < 1 {
		monitors = 1
	}
	if concurrency < 1 {
		concurrency = 1
	}

	transport := &http.Transport{
		MaxIdleConns:        concurrency * 2,
		MaxIdleConnsPerHost: concurrency * 2,
		IdleConnTimeout:     60 * time.Second,
		DisableKeepAlives:   false,
		TLSClientConfig:     &tls.Config{InsecureSkipVerify: true},
	}
	client := &http.Client{
		Transport: transport,
		Timeout:   timeout,
	}

	ctx, cancel := context.WithTimeout(context.Background(), duration)
	defer cancel()

	var okCount, errCount, totalCount atomic.Int64
	var mu sync.Mutex
	samples := make([]sample, 0, min(concurrency*100, 200000))
	var monitorCursor atomic.Int64

	fmt.Printf("Running upzo-bench load: monitors=%d concurrency=%d duration=%s target=%s\n",
		monitors, concurrency, duration, targetURL)

	start := time.Now()
	var wg sync.WaitGroup
	wg.Add(concurrency)

	for i := 0; i < concurrency; i++ {
		go func() {
			defer wg.Done()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				_ = monitorCursor.Add(1) % int64(monitors)
				s := doTimedCheck(ctx, client, targetURL)
				if ctx.Err() != nil {
					return
				}
				totalCount.Add(1)
				if s.ok {
					okCount.Add(1)
				} else {
					errCount.Add(1)
				}
				mu.Lock()
				if len(samples) < 250000 {
					samples = append(samples, s)
				}
				mu.Unlock()
			}
		}()
	}

	wg.Wait()
	elapsed := time.Since(start)

	var mem runtime.MemStats
	runtime.ReadMemStats(&mem)
	heapMB := float64(mem.HeapAlloc) / (1024 * 1024)
	goroutines := runtime.NumGoroutine()

	total := totalCount.Load()
	okN := okCount.Load()
	errN := errCount.Load()
	checksPerSec := float64(total) / math.Max(0.001, elapsed.Seconds())

	totals := make([]float64, len(samples))
	var dnsSum, tcpSum, tlsSum, ttfbSum float64
	for i, s := range samples {
		totals[i] = s.totalMs
		dnsSum += s.dnsMs
		tcpSum += s.tcpMs
		tlsSum += s.tlsMs
		ttfbSum += s.ttfbMs
	}
	sort.Float64s(totals)

	p50 := percentile(totals, 50)
	p95 := percentile(totals, 95)
	p99 := percentile(totals, 99)
	nSamples := math.Max(1, float64(len(samples)))

	errRate := 0.0
	if total > 0 {
		errRate = float64(errN) / float64(total) * 100
	}

	fmt.Printf("\nCompleted %d checks (%d ok, %d fail, %.2f%% error rate) in %.2fs\n",
		total, okN, errN, errRate, elapsed.Seconds())
	fmt.Printf("Throughput: %.1f checks/sec | p50=%.2fms p95=%.2fms p99=%.2fms\n",
		checksPerSec, p50, p95, p99)
	fmt.Printf("Avg phases: dns=%.2fms tcp=%.2fms tls=%.2fms ttfb=%.2fms | heap=%.2f MB | goroutines=%d\n",
		dnsSum/nSamples, tcpSum/nSamples, tlsSum/nSamples, ttfbSum/nSamples, heapMB, goroutines)

	if markdown {
		fmt.Println("\n| Metric | Value |")
		fmt.Println("|---|---|")
		fmt.Printf("| Virtual Monitors | %d |\n", monitors)
		fmt.Printf("| Concurrency | %d |\n", concurrency)
		fmt.Printf("| Duration | %s |\n", elapsed.Round(time.Millisecond))
		fmt.Printf("| Total Checks | %d |\n", total)
		fmt.Printf("| Checks / sec | **%.1f** |\n", checksPerSec)
		fmt.Printf("| Error Rate | %.2f%% |\n", errRate)
		fmt.Printf("| Latency p50 / p95 / p99 | %.2f ms / %.2f ms / %.2f ms |\n", p50, p95, p99)
		fmt.Printf("| Avg DNS / TCP / TLS / TTFB | %.2f / %.2f / %.2f / %.2f ms |\n",
			dnsSum/nSamples, tcpSum/nSamples, tlsSum/nSamples, ttfbSum/nSamples)
		fmt.Printf("| Heap Alloc | %.2f MB |\n", heapMB)
		fmt.Printf("| Goroutines | %d |\n", goroutines)
	}
}

func doTimedCheck(parent context.Context, client *http.Client, rawURL string) sample {
	var s sample
	var dnsStart, connStart, tlsStart, reqStart time.Time

	trace := &httptrace.ClientTrace{
		DNSStart: func(_ httptrace.DNSStartInfo) {
			dnsStart = time.Now()
		},
		DNSDone: func(_ httptrace.DNSDoneInfo) {
			if !dnsStart.IsZero() {
				s.dnsMs = msSince(dnsStart)
			}
		},
		ConnectStart: func(_, _ string) {
			connStart = time.Now()
		},
		ConnectDone: func(_, _ string, _ error) {
			if !connStart.IsZero() {
				s.tcpMs = msSince(connStart)
			}
		},
		TLSHandshakeStart: func() {
			tlsStart = time.Now()
		},
		TLSHandshakeDone: func(_ tls.ConnectionState, _ error) {
			if !tlsStart.IsZero() {
				s.tlsMs = msSince(tlsStart)
			}
		},
		GotFirstResponseByte: func() {
			if !reqStart.IsZero() {
				s.ttfbMs = msSince(reqStart)
			}
		},
	}

	req, err := http.NewRequestWithContext(httptrace.WithClientTrace(parent, trace), http.MethodGet, rawURL, nil)
	if err != nil {
		return s
	}
	reqStart = time.Now()
	resp, err := client.Do(req)
	if err != nil {
		s.totalMs = msSince(reqStart)
		return s
	}
	_, _ = io.Copy(io.Discard, resp.Body)
	_ = resp.Body.Close()
	s.totalMs = msSince(reqStart)
	s.ok = resp.StatusCode >= 200 && resp.StatusCode < 400
	return s
}

func msSince(t time.Time) float64 {
	return float64(time.Since(t).Microseconds()) / 1000.0
}

func percentile(sorted []float64, pct float64) float64 {
	if len(sorted) == 0 {
		return 0
	}
	if len(sorted) == 1 {
		return sorted[0]
	}
	rank := (pct / 100.0) * float64(len(sorted)-1)
	lo := int(math.Floor(rank))
	hi := int(math.Ceil(rank))
	if lo == hi {
		return sorted[lo]
	}
	frac := rank - float64(lo)
	return sorted[lo]*(1-frac) + sorted[hi]*frac
}
