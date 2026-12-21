package app

import (
	"context"

	"nikki-proxy-switcher/internal/nikki"
	"nikki-proxy-switcher/internal/router"
)

func (a *App) Nikki() nikki.Service {
	return nikki.Service{Config: a.Cfg.Nikki, Remote: router.SSH{Config: a.Cfg.Router}}
}
func (a *App) Apply(ctx context.Context, name string, dry bool) (string, error) {
	c, e := a.Catalog()
	if e != nil {
		return "", e
	}
	p, e := c.Find(name)
	if e != nil {
		return "", e
	}
	return a.Nikki().Apply(ctx, p, dry)
}
