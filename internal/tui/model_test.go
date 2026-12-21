package tui

import (
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	tea "github.com/charmbracelet/bubbletea"
	"github.com/charmbracelet/lipgloss"

	"nikki-proxy-switcher/internal/app"
	"nikki-proxy-switcher/internal/config"
	hc "nikki-proxy-switcher/internal/healthcheck"
	"nikki-proxy-switcher/internal/proxy"
)

func TestUI(t *testing.T) {
	a := &app.App{Cfg: config.Defaults()}
	a.Cfg.Storage.CacheDir = t.TempDir()
	m := newModel(context.Background(), a, "test")
	m.notice = ""
	m.catalog.Items = []proxy.Proxy{{Name: "Zulu", Type: "ss", Server: "example.org", Fingerprint: "a"}, {Name: "Alpha", Type: "http", Server: "example.com", Fingerprint: "b"}}
	m.results = app.Results{"Zulu": {Status: hc.StatusSuccess, Delay: time.Millisecond}}
	m.status.Fingerprint = "a"
	key := func(s string) { m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(s)}) }
	if m.rows()[0].Name != "Zulu" {
		t.Fatal("initial subscription order")
	}
	key("s")
	if m.rows()[0].Name != "Zulu" {
		t.Fatal("delay sort")
	}
	key("s")
	if m.rows()[0].Name != "Alpha" {
		t.Fatal("name sort")
	}
	key("/")
	key("example.com")
	m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if len(m.rows()) != 1 || m.rows()[0].Name != "Alpha" {
		t.Fatal("search")
	}
	m.Update(tea.KeyMsg{Type: tea.KeyEsc})
	a.Cfg.Router.Host = "router.invalid"
	_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.confirm != "apply" {
		t.Fatal("no confirmation")
	}
	key("n")
	if m.busy != "" || m.confirm != "" {
		t.Fatal("cancel")
	}
	for _, width := range []int{38, 56, 95} {
		m.Update(tea.WindowSizeMsg{Width: width, Height: 16})
		lines := strings.Split(m.View(), "\n")
		if len(lines) != 16 || !strings.Contains(m.View(), "●") {
			t.Fatal(m.View())
		}
		for _, line := range lines {
			if lipgloss.Width(line) > width {
				t.Fatal("overflow", line)
			}
		}
	}
	m.backups = []string{"backup.yaml"}
	_, cmd = m.Update(tea.KeyMsg{Type: tea.KeyEnter})
	if cmd != nil || m.confirm != "restore" {
		t.Fatal("restore confirmation")
	}
}

func TestRefreshRestoresProviderOrder(t *testing.T) {
	a := &app.App{Cfg: config.Defaults()}
	a.Cfg.Storage.CacheDir = t.TempDir()
	m := newModel(context.Background(), a, "test")
	m.catalog.Items = []proxy.Proxy{{Name: "Zulu"}, {Name: "Alpha"}, {Name: "Bravo"}}
	m.results = app.Results{"Bravo": {Status: hc.StatusSuccess, Delay: 10 * time.Millisecond}}
	press := func(key string) tea.Cmd {
		_, cmd := m.Update(tea.KeyMsg{Type: tea.KeyRunes, Runes: []rune(key)})
		return cmd
	}
	for _, order := range []sortOrder{delayOrder, nameOrder} {
		press("s")
		if order == nameOrder {
			press("s")
		}
		if m.rows()[0].Name == "Zulu" {
			t.Fatal("sort not active")
		}
		m.cursor = 2
		cmd := press("r")
		if cmd == nil || m.busy != "fetch" || m.cursor != 0 || m.rows()[0].Name != "Zulu" {
			t.Fatal("refresh must show original order")
		}
		// Missing URL simulates a failed update without making a network request.
		m.Update(cmd())
		if m.rows()[0].Name != "Zulu" || m.busy != "" {
			t.Fatal("lost order on failed refresh")
		}
	}
}

func TestRefreshUsesNewSubscriptionOrder(t *testing.T) {
	a := &app.App{Cfg: config.Defaults()}
	a.Cfg.Storage.CacheDir = t.TempDir()
	m := newModel(context.Background(), a, "test")
	dir := filepath.Join(a.Cfg.Storage.CacheDir, "subscriptions")
	if err := os.Mkdir(dir, 0700); err != nil {
		t.Fatal(err)
	}
	data := []byte("proxies: [{name: node-z, type: ss}, {name: other, type: ss}, {name: node-a, type: ss}]")
	if err := os.WriteFile(filepath.Join(dir, "current.yaml"), data, 0600); err != nil {
		t.Fatal(err)
	}
	m.order = nameOrder
	m.busy = "fetch"
	m.search.SetValue("node")
	m.Update(complete{})
	rows := m.rows()
	if len(rows) != 2 || rows[0].Name != "node-z" || rows[1].Name != "node-a" {
		t.Fatal("failed to restore filtered subscription order")
	}
}
