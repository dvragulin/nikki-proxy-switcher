package healthcheck

import (
	"context"
	"fmt"
	"net"
	"net/http"
	"net/http/httptest"
	"sync/atomic"
	"testing"
	"time"

	"nikki-proxy-switcher/internal/config"
	"nikki-proxy-switcher/internal/proxy"
)

// The synthetic CONNECT peer serves the target itself. No traffic leaves loopback.
func TestUnifiedDelay(t *testing.T) {
	for _, unified := range []bool{false, true} {
		var requests atomic.Int32
		server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			if r.Method != "CONNECT" {
				t.Error("expected CONNECT")
				return
			}
			conn, rw, err := w.(http.Hijacker).Hijack()
			if err != nil {
				t.Error(err)
				return
			}
			defer conn.Close()
			conn.SetDeadline(time.Now().Add(3 * time.Second))
			fmt.Fprint(rw, "HTTP/1.1 200 Connection established\r\n\r\n")
			rw.Flush()
			for {
				req, err := http.ReadRequest(rw.Reader)
				if err != nil {
					return
				}
				req.Body.Close()
				if req.Method != "HEAD" {
					t.Error("unexpected method")
				}
				requests.Add(1)
				fmt.Fprint(rw, "HTTP/1.1 204 No Content\r\n\r\n")
				rw.Flush()
			}
		}))
		addr := server.Listener.Addr().(*net.TCPAddr)
		p, e := proxy.FromMap(map[string]any{"name": "synthetic", "type": "http", "server": "127.0.0.1", "port": addr.Port})
		if e != nil {
			t.Fatal(e)
		}
		h := config.Defaults().Healthcheck
		h.URL = "http://example.invalid/generate_204"
		var final TestResult
		err := Run(context.Background(), h, unified, []proxy.Proxy{p}, func(r TestResult) {
			if r.Final() {
				final = r
			}
		})
		server.Close()
		want := int32(1)
		if unified {
			want++
		}
		if err != nil || final.Status != StatusSuccess || requests.Load() != want {
			t.Fatalf("unified=%v got %d calls, result %s, error %v", unified, requests.Load(), final.String(), err)
		}
	}
}
