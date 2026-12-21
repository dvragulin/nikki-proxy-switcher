package config

import (
	"bytes"
	"errors"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"gopkg.in/yaml.v3"
)

const (
	DefaultPath        = "~/.config/nikki-proxy-switcher/config.yaml"
	SubscriptionURLEnv = "NIKKI_SWITCHER_SUB_URL"
)

type Storage struct {
	CacheDir string `yaml:"cache_dir"`
	DataDir  string `yaml:"data_dir"`
}
type Healthcheck struct {
	URL         string        `yaml:"url"`
	Timeout     time.Duration `yaml:"timeout"`
	Concurrency int           `yaml:"concurrency"`
}
type Router struct {
	Host         string        `yaml:"host"`
	Port         int           `yaml:"port"`
	User         string        `yaml:"user"`
	IdentityFile string        `yaml:"identity_file"`
	Timeout      time.Duration `yaml:"timeout"`
}
type Backup struct {
	Directory string `yaml:"directory"`
	Retention int    `yaml:"retention"`
}
type Rollback struct {
	Enabled bool          `yaml:"enabled"`
	Timeout time.Duration `yaml:"timeout"`
}
type Nikki struct {
	RunDir         string   `yaml:"run_dir,omitempty"`
	ConfigPath     string   `yaml:"config_path"`
	ProxyName      string   `yaml:"proxy_name"`
	RestartCommand string   `yaml:"restart_command"`
	Backup         Backup   `yaml:"backup"`
	Rollback       Rollback `yaml:"rollback"`
}
type Config struct {
	Subscription Subscription `yaml:"subscription"`
	Router       Router       `yaml:"router"`
	Nikki        Nikki        `yaml:"nikki"`
	Healthcheck  Healthcheck  `yaml:"healthcheck"`
	Storage      Storage      `yaml:"storage"`
}
type Subscription struct {
	URL       string        `yaml:"url"`
	UserAgent string        `yaml:"user_agent"`
	Device    Device        `yaml:"device"`
	Timeout   time.Duration `yaml:"timeout"`
}
type Device struct {
	HWID      string `yaml:"hwid"`
	OS        string `yaml:"os"`
	OSVersion string `yaml:"os_version"`
	Model     string `yaml:"model"`
}

func Defaults() Config {
	return Config{
		Router: Router{User: "root", Port: 22, Timeout: 10 * time.Second},
		Nikki: Nikki{ConfigPath: "/etc/nikki/profiles/custom.yaml", ProxyName: "PROXY", RestartCommand: "/etc/init.d/nikki restart",
			Backup:   Backup{Directory: "/etc/nikki/backups/nikki-proxy-switcher", Retention: 10},
			Rollback: Rollback{Enabled: true, Timeout: 60 * time.Second}},
		Healthcheck: Healthcheck{URL: "https://www.gstatic.com/generate_204", Timeout: 5 * time.Second, Concurrency: 8},
		Storage:     Storage{CacheDir: "~/.cache/nikki-proxy-switcher", DataDir: "~/.local/share/nikki-proxy-switcher"},
		Subscription: Subscription{
			UserAgent: "FlClashX/v0.5.12 Platform/macos",
			Device:    Device{HWID: "auto", OS: "macOS"}, Timeout: 40 * time.Second,
		},
	}
}

func Template() ([]byte, error) {
	var b bytes.Buffer
	enc := yaml.NewEncoder(&b)
	enc.SetIndent(2)
	if err := enc.Encode(Defaults()); err != nil {
		return nil, err
	}
	return b.Bytes(), enc.Close()
}

func Expand(path string) (string, error) {
	if path == "" {
		return "", errors.New("empty file path")
	}
	if !strings.HasPrefix(path, "~") {
		return path, nil
	}
	if path != "~" && !strings.HasPrefix(path, "~/") {
		return "", errors.New("use ~/ for the current home directory")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return "", err
	}
	return filepath.Join(home, strings.TrimPrefix(path, "~")), nil
}

// Resolve only the subscription URL. Never expand arbitrary environment
// variables into a request or write the resolved value into the init template.
func subscriptionURL(value string) string {
	env := strings.TrimSpace(os.Getenv(SubscriptionURLEnv))
	if env != "" {
		return env
	}
	switch strings.TrimSpace(value) {
	case SubscriptionURLEnv, "$" + SubscriptionURLEnv, "${" + SubscriptionURLEnv + "}":
		return ""
	}
	return value
}

func Load(path string) (Config, error) {
	f, err := os.Open(path)
	if err != nil {
		return Config{}, fmt.Errorf("open config (run init to create it): %w", err)
	}
	defer f.Close()
	cfg := Defaults()
	dec := yaml.NewDecoder(f)
	dec.KnownFields(true)
	// Parser errors may include fragments of credentials.
	if dec.Decode(&cfg) != nil || dec.Decode(new(any)) != io.EOF {
		return Config{}, errors.New("invalid config: check YAML, field names and types (one document expected)")
	}
	cfg.Subscription.URL = subscriptionURL(cfg.Subscription.URL)
	s := cfg.Subscription
	switch {
	case s.Timeout <= 0:
		return Config{}, errors.New("subscription.timeout must be positive, e.g. 40s")
	case strings.TrimSpace(s.UserAgent) == "" || strings.TrimSpace(s.Device.OS) == "":
		return Config{}, errors.New("subscription.user_agent and device.os are required")
	case strings.TrimSpace(s.Device.HWID) == "":
		return Config{}, errors.New("set device.hwid to auto or a registered device ID")
	}
	for _, dir := range []*string{&cfg.Storage.CacheDir, &cfg.Storage.DataDir} {
		*dir, err = Expand(*dir)
		if err != nil {
			return Config{}, err
		}
	}
	if cfg.Router.IdentityFile != "" {
		cfg.Router.IdentityFile, err = Expand(cfg.Router.IdentityFile)
		if err != nil {
			return Config{}, err
		}
	}
	h := cfg.Healthcheck
	u, e := url.Parse(h.URL)
	if e != nil || u.Hostname() == "" || u.User != nil || (u.Scheme != "https" && u.Scheme != "http") || h.Timeout <= 0 || h.Concurrency < 1 || h.Concurrency > 256 {
		return Config{}, errors.New("invalid healthcheck URL, timeout or concurrency (1–256)")
	}
	return cfg, nil
}
