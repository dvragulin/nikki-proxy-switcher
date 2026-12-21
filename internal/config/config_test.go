package config

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestConfig(t *testing.T) {
	home := t.TempDir()
	t.Setenv("HOME", home)
	p, e := Expand("~/test")
	if e != nil || p != filepath.Join(home, "test") {
		t.Fatal(p, e)
	}
	data, e := Template()
	example, readErr := os.ReadFile("../../examples/config.example.yaml")
	if e != nil || readErr != nil || !bytes.Equal(data, example) {
		t.Fatal("init template and example differ")
	}
	base := "subscription:\n  url: https://sub.lastdep.net/synthetic\n"
	for _, extra := range []string{"", "  timeout: 1s\n  device: {hwid: TestDevice123}", "  timeout: -1s", "  bad: secret", "  timeout: secret", "---\n{}", "  provider: other"} {
		if err := os.WriteFile(p, []byte(base+extra), 0600); err != nil {
			t.Fatal(err)
		}
		c, err := Load(p)
		switch {
		case extra == "":
			if err != nil || c.Subscription.Device.HWID != "auto" || c.Subscription.Timeout != 40*time.Second {
				t.Fatal(c, err)
			}
		case strings.Contains(extra, "TestDevice"):
			if err != nil || c.Subscription.Timeout != time.Second || c.Subscription.Device.OS != "macOS" {
				t.Fatal(c, err)
			}
		default:
			if err == nil || strings.Contains(err.Error(), "secret") {
				t.Fatalf("invalid config: %v", err)
			}
		}
	}
}
