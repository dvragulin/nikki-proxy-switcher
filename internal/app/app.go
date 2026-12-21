// Package app coordinates configuration, device identity and file publication.
package app

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"

	"gopkg.in/yaml.v3"

	"nikki-proxy-switcher/internal/proxy"

	"nikki-proxy-switcher/internal/config"
	"nikki-proxy-switcher/internal/device"
	"nikki-proxy-switcher/internal/storage"
	"nikki-proxy-switcher/internal/subscription"
)

func Init(path string) (string, error) {
	path, err := config.Expand(path)
	if err != nil {
		return "", err
	}
	data, err := config.Template()
	if err != nil {
		return "", err
	}
	return save(path, data)
}

type App struct{ Cfg config.Config }

func Open(path string) (*App, error) {
	p, err := config.Expand(path)
	if err != nil {
		return nil, err
	}
	c, err := config.Load(p)
	if err != nil {
		return nil, err
	}
	return &App{Cfg: c}, nil
}

func (a *App) cachePath() string {
	return filepath.Join(a.Cfg.Storage.CacheDir, "subscriptions", "current.yaml")
}

func (a *App) Catalog() (proxy.Catalog, error) {
	path := a.cachePath()
	data, err := os.ReadFile(path)
	if err != nil {
		return proxy.Catalog{}, fmt.Errorf("read cached subscription (run fetch): %w", err)
	}
	cat, err := proxy.Parse(data)
	if info, e := os.Stat(path); e == nil {
		cat.Updated = info.ModTime()
	}
	return cat, err
}

func (a *App) Refresh(ctx context.Context, output string) (proxy.Changes, error) {
	var diff proxy.Changes
	s := a.Cfg.Subscription
	if s.URL == "" {
		return diff, errors.New("set subscription.url or export " + config.SubscriptionURLEnv + " before fetching")
	}
	hwid, err := device.Resolve(ctx, s.Device.HWID)
	if err != nil {
		return diff, err
	}
	data, err := subscription.Fetch(ctx, s, hwid)
	if err != nil {
		return diff, err
	}
	next, err := proxy.Parse(data)
	if err != nil {
		return diff, err
	}
	old, _ := a.Catalog()
	diff = proxy.Compare(old, next)
	if err := ctx.Err(); err != nil {
		return diff, err
	}
	if output != "" {
		if _, err := save(output, data); err != nil {
			return diff, err
		}
	}
	if err := storage.Replace(a.cachePath(), data); err != nil {
		return diff, fmt.Errorf("update cache: %w", err)
	}
	state, _ := yaml.Marshal(struct {
		Updated time.Time
		Changes proxy.Changes
	}{time.Now(), diff})
	return diff, storage.Replace(filepath.Join(a.Cfg.Storage.DataDir, "state.yaml"), state)
}

func Fetch(ctx context.Context, path, output string) (string, error) {
	path, err := config.Expand(path)
	if err != nil {
		return "", err
	}
	if output == "" {
		output = time.Now().Format("subscription-20060102-150405.yaml")
	}
	output, err = config.Expand(output)
	if err != nil {
		return "", err
	}
	// Fail early for known collisions. storage.Create also checks atomically.
	if _, err := os.Lstat(output); err == nil {
		return "", fmt.Errorf("%s: %w", output, os.ErrExist)
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", err
	}
	a, err := Open(path)
	if err != nil {
		return "", err
	}
	diff, err := a.Refresh(ctx, output)
	if err != nil {
		return "", err
	}
	return fmt.Sprintf("%s  (+%d ~%d -%d)", output, diff.Added, diff.Changed, diff.Removed), nil
}

func save(path string, data []byte) (string, error) {
	if err := storage.Create(path, data); err != nil {
		if errors.Is(err, os.ErrExist) {
			return "", fmt.Errorf("%s: %w", path, os.ErrExist)
		}
		return "", err
	}
	return path, nil
}
