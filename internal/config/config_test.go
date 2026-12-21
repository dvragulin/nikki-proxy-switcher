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
	t.Setenv(SubscriptionURLEnv, "")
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
	base := "subscription:\n  url: https://sub.example.com/synthetic\n"
	for _, extra := range []string{"", "  timeout: 1s\n  device: {hwid: TestDevice123}", "  timeout: -1s", "  bad: secret", "  timeout: secret", "---\n{}", "  provider: example"} {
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

func TestSubscriptionURLFromEnvironment(t *testing.T) {
	const fileURL = "https://sub.example.com/file-token"
	const envURL = "https://sub.example.com/env-token"
	p := filepath.Join(t.TempDir(), "config.yaml")
	for _, tc := range []struct{ name, field, env, want string }{
		{"braced", "${NIKKI_SWITCHER_SUB_URL}", envURL, envURL},
		{"short", "$NIKKI_SWITCHER_SUB_URL", envURL, envURL},
		{"name", "NIKKI_SWITCHER_SUB_URL", envURL, envURL},
		{"empty field", "", envURL, envURL},
		{"override", fileURL, " " + envURL + "\n", envURL},
		{"fallback", fileURL, "", fileURL},
		{"missing variable", "${NIKKI_SWITCHER_SUB_URL}", "", ""},
		{"missing short", "$NIKKI_SWITCHER_SUB_URL", "", ""},
		{"missing bare", "NIKKI_SWITCHER_SUB_URL", "", ""},
		{"unrelated variable", "${OTHER_VALUE}", "", "${OTHER_VALUE}"},
	} {
		t.Run(tc.name, func(t *testing.T) {
			t.Setenv(SubscriptionURLEnv, tc.env)
			t.Setenv("OTHER_VALUE", "synthetic")
			data := []byte("subscription:\n  url: \"" + tc.field + "\"\n")
			if err := os.WriteFile(p, data, 0600); err != nil {
				t.Fatal(err)
			}
			c, err := Load(p)
			if err != nil || c.Subscription.URL != tc.want {
				t.Fatal("unexpected subscription URL resolution", err)
			}
			template, err := Template()
			if err != nil || bytes.Contains(template, []byte(envURL)) {
				t.Fatal("URL leaked into init template")
			}
			got, err := os.ReadFile(p)
			if err != nil || !bytes.Equal(got, data) {
				t.Fatal("configuration changed")
			}
		})
	}
}
