package healthcheck

import (
	"context"
	"errors"
	"net"
	"sync"
	"time"

	"github.com/metacubex/mihomo/adapter"
	"github.com/metacubex/mihomo/log"

	"nikki-proxy-switcher/internal/config"
	"nikki-proxy-switcher/internal/proxy"
)

type TestStatus string

const (
	StatusUntested TestStatus = "untested"
	StatusPending  TestStatus = "pending"
	StatusTesting  TestStatus = "testing"
	StatusSuccess  TestStatus = "success"
	StatusTimeout  TestStatus = "timeout"
	StatusError    TestStatus = "error"
	StatusCanceled TestStatus = "canceled"
)

type TestResult struct {
	Fingerprint string
	ProxyName   string
	Status      TestStatus
	Delay       time.Duration
	Error       string
	TestedAt    time.Time
}

func (r TestResult) Final() bool {
	return r.Status == StatusSuccess || r.Status == StatusTimeout || r.Status == StatusError || r.Status == StatusCanceled
}
func (r TestResult) String() string {
	if r.Status == StatusSuccess {
		return r.Delay.String()
	}
	if r.Error != "" {
		return string(r.Status) + ": " + r.Error
	}
	return string(r.Status)
}

func init() { log.SetLevel(log.SILENT) }

var unsupported = errors.New("requires an unsupported adapter or dependency")

func probe(ctx context.Context, p proxy.Proxy, url string) (uint16, error) {
	// Only standalone outbound adapters; do not load chains, files or network devices.
	switch p.Type {
	case "vless", "vmess", "ss", "ssr", "trojan", "socks5", "http", "hysteria2", "tuic", "anytls":
	default:
		return 0, unsupported
	}
	for _, key := range []string{"dialer-proxy", "proxy-provider", "private-key-path", "certificate", "private-key", "plugin", "interface-name", "routing-mark"} {
		if _, ok := p.Params[key]; ok {
			return 0, unsupported
		}
	}
	a, err := adapter.ParseProxy(p.Params)
	if err != nil {
		return 0, errors.New("invalid adapter")
	}
	defer a.Close()
	return a.URLTest(ctx, url, nil)
}

type probeFunc func(context.Context, proxy.Proxy, string) (uint16, error)

func measure(parent context.Context, h config.Healthcheck, p proxy.Proxy, fn probeFunc) (r TestResult) {
	r = TestResult{ProxyName: p.Name, Fingerprint: p.Fingerprint, Status: StatusError}
	defer func() {
		r.TestedAt = time.Now()
		if recover() != nil {
			r.Error = "adapter rejected proxy"
		}
	}()
	if parent.Err() != nil {
		r.Status = StatusCanceled
		return
	}
	ctx, cancel := context.WithTimeout(parent, h.Timeout)
	defer cancel()
	delay, err := fn(ctx, p, h.URL)
	var ne net.Error
	switch {
	case parent.Err() != nil || errors.Is(err, context.Canceled):
		r.Status = StatusCanceled
	case ctx.Err() != nil || errors.Is(err, context.DeadlineExceeded) || (errors.As(err, &ne) && ne.Timeout()):
		r.Status = StatusTimeout
	case errors.Is(err, unsupported):
		r.Error = unsupported.Error()
	case err != nil || delay == 0:
		r.Error = "adapter or connection failed"
	default:
		r.Status = StatusSuccess
		r.Delay = time.Duration(delay) * time.Millisecond
	}
	return
}

// Mihomo exposes unified-delay as a process-wide atomic setting. Keep it
// stable for the entire batch, even when two callers request different modes.
var batch = make(chan struct{}, 1)

func Run(ctx context.Context, h config.Healthcheck, unified bool, items []proxy.Proxy, emit func(TestResult)) error {
	select {
	case batch <- struct{}{}:
	case <-ctx.Done():
		return ctx.Err()
	}
	previous := adapter.UnifiedDelay.Load()
	adapter.UnifiedDelay.Store(unified)
	defer func() { adapter.UnifiedDelay.Store(previous); <-batch }()
	pool(ctx, h, items, probe, emit)
	return ctx.Err()
}
func pool(ctx context.Context, h config.Healthcheck, items []proxy.Proxy, fn probeFunc, emit func(TestResult)) {
	jobs := make(chan proxy.Proxy, len(items))
	events := make(chan TestResult, h.Concurrency)
	for _, p := range items {
		emit(TestResult{ProxyName: p.Name, Fingerprint: p.Fingerprint, Status: StatusPending})
		jobs <- p
	}
	close(jobs)
	var wg sync.WaitGroup
	for range min(h.Concurrency, len(items)) {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for p := range jobs {
				if ctx.Err() == nil {
					events <- TestResult{ProxyName: p.Name, Fingerprint: p.Fingerprint, Status: StatusTesting}
				}
				events <- measure(ctx, h, p, fn)
			}
		}()
	}
	go func() { wg.Wait(); close(events) }()
	for r := range events {
		emit(r)
	}
}
