package cli

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func run(args ...string) (string, error) {
	var out bytes.Buffer
	c := New("test")
	c.SetArgs(args)
	c.SetOut(&out)
	c.SetErr(&out)
	err := c.ExecuteContext(context.Background())
	return out.String(), err
}

func TestDefaultConfigPath(t *testing.T) {
	t.Setenv("NIKKI_SWITCHER_SUB_URL", "")
	home := t.TempDir()
	t.Setenv("HOME", home)
	path := filepath.Join(home, ".config", "nikki-proxy-switcher", "config.yaml")
	if out, err := run("init"); err != nil || !strings.Contains(out, path) {
		t.Fatal(out, err)
	}
	if info, err := os.Stat(path); err != nil || info.Mode().Perm() != 0600 {
		t.Fatal("missing or unprotected config.yaml", err)
	}
	if _, err := run("init"); err == nil {
		t.Fatal("overwrote config.yaml")
	}
	if _, err := run("fetch"); err == nil || !strings.Contains(err.Error(), "subscription.url") {
		t.Fatal("fetch did not load config.yaml", err)
	}
	if out, err := run("help"); err != nil || !strings.Contains(out, "~/.config/nikki-proxy-switcher/config.yaml") {
		t.Fatal(out, err)
	}
}

func TestCommands(t *testing.T) {
	t.Setenv("NIKKI_SWITCHER_SUB_URL", "")
	p := filepath.Join(t.TempDir(), "custom.yaml")
	if _, e := run("init", "--config", p); e != nil {
		t.Fatal(e)
	}
	if _, e := run("--config", p, "init"); e == nil {
		t.Fatal("overwritten config")
	}
	if out, e := run("version"); e != nil || !strings.Contains(out, "test") {
		t.Fatal(out, e)
	}
	if out, e := run("help"); e != nil || !strings.Contains(out, "fetch") {
		t.Fatal(out, e)
	}
	out := filepath.Join(filepath.Dir(p), "subscription.yaml")
	if _, e := run("fetch", "--config", p, "-o", out); e == nil {
		t.Fatal("empty URL")
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("unexpected output")
	}
}

func TestSubscriptionURLPlaceholder(t *testing.T) {
	dir := t.TempDir()
	path := filepath.Join(dir, "config.yaml")
	data := []byte("subscription:\n  url: \"${NIKKI_SWITCHER_SUB_URL}\"\n  device: {hwid: TestDevice123}\n")
	if err := os.WriteFile(path, data, 0600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("NIKKI_SWITCHER_SUB_URL", "")
	args := []string{"fetch", "--config", path, "--output", filepath.Join(dir, "profile.yaml")}
	if _, err := run(args...); err == nil || !strings.Contains(err.Error(), "NIKKI_SWITCHER_SUB_URL") {
		t.Fatal("missing variable not reported")
	}
	const secret = "http://example.invalid/private-token"
	t.Setenv("NIKKI_SWITCHER_SUB_URL", secret)
	if out, err := run(args...); err == nil || strings.Contains(out+err.Error(), "private-token") {
		t.Fatal("invalid environment URL leaked or accepted")
	}
}
