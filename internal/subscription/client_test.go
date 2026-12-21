package subscription

import (
	"compress/gzip"
	"context"
	"errors"
	"io"
	"net"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"nikki-proxy-switcher/internal/config"
)

const sample = `# preserve comments
proxies:
  - {name: Test, type: vless, server: example.org, port: 443, uuid: 00000000-0000-4000-8000-000000000001}
proxy-groups: [{name: Group, type: select, proxies: [Test]}]
`

func TestValidation(t *testing.T) {
	for _, s := range []string{"[", "{}", "proxies: []", sample + "---\n{}", strings.Split(sample, "proxy-groups")[0],
		strings.Replace(sample, "443", "65536", 1), strings.Replace(sample, "example.org", "127.0.0.1", 1), strings.Replace(sample, "Test", "Приложение не поддерживается", 1), strings.Replace(sample, "uuid:", "id:", 1), strings.Replace(sample, "proxy-groups:", "  - {name: Test, type: ss}\nproxy-groups:", 1)} {
		if validate([]byte(s)) == nil {
			t.Errorf("accepted %q", s)
		}
	}
}
func TestHTTP(t *testing.T) {
	server := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Method != "GET" || r.Host != "sub.lastdep.net" || r.Header.Get("x-hwid") != "TestDevice123" || r.UserAgent() != "FlClashX/v0.5.12 Platform/macos" || r.Header.Get("x-device-os") != "macOS" {
			t.Error("wrong request")
		}
		switch r.URL.Path {
		case "/redirect":
			http.Redirect(w, r, "https://other.invalid/private", 302)
		case "/timeout":
			<-r.Context().Done()
		case "/bad":
			http.Error(w, "private", 403)
		case "/too-big":
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			io.WriteString(gz, strings.Repeat("a", maxSize+1))
			gz.Close()
		case "/ok":
			if r.Header.Get("x-ver-os") != "1" || r.Header.Get("x-device-model") != "Synthetic" {
				t.Error("optional headers")
			}
			w.Header().Set("Content-Encoding", "gzip")
			gz := gzip.NewWriter(w)
			io.WriteString(gz, sample)
			gz.Close()
		default:
			t.Error("unexpected request")
		}
	}))
	defer server.Close()
	tr := server.Client().Transport.(*http.Transport).Clone()
	tr.TLSClientConfig.ServerName = "example.com"
	tr.DialContext = func(ctx context.Context, network, addr string) (net.Conn, error) {
		return new(net.Dialer).DialContext(ctx, network, server.Listener.Addr().String())
	}
	old := http.DefaultTransport
	http.DefaultTransport = tr
	defer func() { http.DefaultTransport = old; tr.CloseIdleConnections() }()
	s := config.Defaults().Subscription
	s.Device.OSVersion = "1"
	s.Device.Model = "Synthetic"
	for _, path := range []string{"ok", "bad", "redirect", "too-big", "timeout"} {
		s.URL = "https://sub.lastdep.net/" + path
		if path == "timeout" {
			s.Timeout = 60 * time.Millisecond
		}
		data, e := Fetch(context.Background(), s, "TestDevice123")
		if path == "ok" {
			if e != nil || string(data) != sample {
				t.Fatal(e)
			}
			continue
		}
		if e == nil || data != nil || strings.Contains(e.Error(), s.URL) || strings.Contains(e.Error(), "private") {
			t.Fatal(path, e)
		}
		if path == "timeout" && !errors.Is(e, context.DeadlineExceeded) {
			t.Fatal(e)
		}
	}
}
func TestURL(t *testing.T) {
	for _, u := range []string{"http://sub.lastdep.net/a", "https://sub.lastdep.net.evil.example/a", "https://sub.lastdep.net@evil.example/a", "https://sub.lastdep.net/a?x", "https://sub.lastdep.net/", "https://sub.lastdep.net/a/b"} {
		if lastDepURL.MatchString(u) {
			t.Fatal(u)
		}
	}
}
