package healthcheck

import (
	"context"
	"errors"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"nikki-proxy-switcher/internal/config"
	"nikki-proxy-switcher/internal/proxy"
)

func TestPool(t *testing.T) {
	h := config.Defaults().Healthcheck
	h.Concurrency = 2
	h.Timeout = 100 * time.Millisecond
	var active, peak atomic.Int32
	count := 0
	pool(context.Background(), h, make([]proxy.Proxy, 12), func(ctx context.Context, _ proxy.Proxy, _ string) (uint16, error) {
		n := active.Add(1)
		defer active.Add(-1)
		if n > peak.Load() {
			peak.Store(n)
		}
		select {
		case <-ctx.Done():
			return 0, ctx.Err()
		case <-time.After(22 * time.Millisecond):
			return 42, nil
		}
	}, func(r TestResult) {
		if r.Final() {
			count++
			if r.Delay != 42*time.Millisecond {
				t.Error(r)
			}
		}
	})
	if count != 12 || peak.Load() != 2 {
		t.Fatal(count, peak.Load())
	}
}
func TestClassification(t *testing.T) {
	h := config.Defaults().Healthcheck
	h.Timeout = time.Millisecond
	for _, s := range []TestStatus{StatusCanceled, StatusTimeout, StatusError} {
		ctx, cancel := context.WithCancel(context.Background())
		if s == StatusCanceled {
			cancel()
		}
		r := measure(ctx, h, proxy.Proxy{}, func(ctx context.Context, _ proxy.Proxy, _ string) (uint16, error) {
			if s == StatusTimeout {
				<-ctx.Done()
			}
			return 0, errors.New("secret")
		})
		cancel()
		if r.Status != s || strings.Contains(r.Error, "secret") {
			t.Fatal(r)
		}
	}
}
func TestAdapter(t *testing.T) {
	p, _ := proxy.FromMap(map[string]any{"name": "synthetic", "type": "vless", "server": "127.0.0.1", "port": 1, "uuid": "00000000-0000-4000-8000-000000000001"})
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	if _, err := probe(ctx, p, "https://example.invalid"); err == nil || err.Error() == "invalid adapter" {
		t.Fatal("expected local connection failure", err)
	}
	p.Params["dialer-proxy"] = "other"
	if _, err := probe(ctx, p, "https://example.invalid"); !errors.Is(err, unsupported) {
		t.Fatal(err)
	}
}
