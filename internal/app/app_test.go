package app

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"testing"

	hc "nikki-proxy-switcher/internal/healthcheck"
)

type roundtrip func(*http.Request) (*http.Response, error)

func (r roundtrip) RoundTrip(req *http.Request) (*http.Response, error) { return r(req) }
func TestFetchAndOfflineCache(t *testing.T) {
	const override = "https://sub.example.org/synthetic-override"
	t.Setenv("NIKKI_SWITCHER_SUB_URL", override)
	home := t.TempDir()
	t.Setenv("HOME", home)
	conf := filepath.Join(home, "config.yaml")
	err := os.WriteFile(conf, []byte("subscription:\n  url: https://sub.example.com/synthetic\n  device: {hwid: Synthetic1234}\n"), 0600)
	if err != nil {
		t.Fatal(err)
	}
	const good = `# comment
unified-delay: true
proxies: [{name: node, type: vless, server: example.org, port: 443, uuid: 00000000-0000-4000-8000-000000000001, unknown: [a, b]}]
proxy-groups: [{name: A, type: select, proxies: [node]}]
`
	body := good
	old := http.DefaultTransport
	defer func() { http.DefaultTransport = old }()
	http.DefaultTransport = roundtrip(func(r *http.Request) (*http.Response, error) {
		if r.URL.String() != override {
			t.Fatal("request did not use URL from environment")
		}
		if r.Header.Get("x-hwid") != "Synthetic1234" || r.Header.Values("x-device-model") != nil || r.Header.Values("x-ver-os") != nil {
			t.Fatal("headers")
		}
		return &http.Response{StatusCode: 200, Body: io.NopCloser(strings.NewReader(body)), Header: make(http.Header)}, nil
	})
	out := filepath.Join(home, "export.yaml")
	if _, err = Fetch(context.Background(), conf, out); err != nil {
		t.Fatal(err)
	}
	if _, err = Fetch(context.Background(), conf, out); !errors.Is(err, os.ErrExist) {
		t.Fatal("overwrite")
	}
	a, err := Open(conf)
	if err != nil {
		t.Fatal(err)
	}
	body = "private-invalid-yaml"
	if _, err = Fetch(context.Background(), conf, out+".bad"); err == nil || strings.Contains(err.Error(), "private") {
		t.Fatal("invalid fetch")
	}
	if _, err = os.Stat(out + ".bad"); !os.IsNotExist(err) {
		t.Fatal("invalid output")
	}
	for _, path := range []string{out, a.cachePath()} {
		got, e := os.ReadFile(path)
		if e != nil || !bytes.Equal(got, []byte(good)) {
			t.Fatal("modified original response", e)
		}
	}
	c, e := a.Catalog()
	if e != nil || !c.UnifiedDelay {
		t.Fatal(e)
	}
	data, _ := json.Marshal(testCache{a.settings(c), Results{"node": hc.TestResult{Fingerprint: c.Items[0].Fingerprint, Status: hc.StatusSuccess}}})
	if err = os.WriteFile(a.testsPath(), data, 0600); err != nil {
		t.Fatal(err)
	}
	if len(a.Results(c)) != 1 {
		t.Fatal("missing cached test")
	}
	a.Cfg.Healthcheck.Concurrency++
	if len(a.Results(c)) != 0 {
		t.Fatal("stale settings")
	}
	a.Cfg.Healthcheck.Concurrency--
	c.Items[0].Fingerprint = "changed"
	if len(a.Results(c)) != 0 {
		t.Fatal("stale proxy")
	}
}
