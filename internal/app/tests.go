package app

import (
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	hc "nikki-proxy-switcher/internal/healthcheck"
	"nikki-proxy-switcher/internal/proxy"
	"nikki-proxy-switcher/internal/storage"
)

type Results map[string]hc.TestResult
type testCache struct {
	Settings string
	Results  Results
}

func (a *App) settings(c proxy.Catalog) string {
	return fmt.Sprintf("%x", sha256.Sum256([]byte(fmt.Sprintf("%#v/%t", a.Cfg.Healthcheck, c.UnifiedDelay))))
}
func (a *App) testsPath() string { return filepath.Join(a.Cfg.Storage.CacheDir, "healthchecks.json") }
func (a *App) Results(c proxy.Catalog) Results {
	var cache testCache
	data, err := os.ReadFile(a.testsPath())
	results := Results{}
	if err != nil || json.Unmarshal(data, &cache) != nil || cache.Settings != a.settings(c) {
		return results
	}
	for _, p := range c.Items {
		if r, ok := cache.Results[p.Name]; ok && r.Fingerprint == p.Fingerprint {
			results[p.Name] = r
		}
	}
	return results
}
func (a *App) Test(ctx context.Context, c proxy.Catalog, name string, emit func(hc.TestResult)) error {
	items := c.Items
	if name != "" {
		p, err := c.Find(name)
		if err != nil {
			return err
		}
		items = []proxy.Proxy{p}
	}
	results := a.Results(c)
	err := hc.Run(ctx, a.Cfg.Healthcheck, c.UnifiedDelay, items, func(r hc.TestResult) {
		if r.Final() && r.Status != hc.StatusCanceled {
			results[r.ProxyName] = r
		}
		emit(r)
	})
	data, e := json.Marshal(testCache{a.settings(c), results})
	if e != nil {
		return e
	}
	if e = storage.Replace(a.testsPath(), data); e != nil {
		return e
	}
	return err
}
