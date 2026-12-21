package nikki

import (
	"context"
	"crypto/rand"
	"crypto/sha256"
	_ "embed"
	"errors"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"nikki-proxy-switcher/internal/config"
	"nikki-proxy-switcher/internal/proxy"
	"nikki-proxy-switcher/internal/router"
)

//go:embed transaction.sh
var transaction string

//go:embed watch.sh
var watchdog string

type Runner interface {
	Run(context.Context, string, []byte, time.Duration) ([]byte, error)
}
type Service struct {
	Remote Runner
	Config config.Nikki
}
type Status struct {
	Online      bool
	Running     bool
	Fingerprint string
	Matches     []string
	State       string
}

func (s Status) String() string {
	if !s.Online {
		return "Router offline"
	}
	service := "stopped"
	if s.Running {
		service = "running"
	}
	return fmt.Sprintf("Nikki %s · %s %s", service, s.State, strings.Join(s.Matches, ", "))
}
func (s Service) restart() ([]string, error) {
	parts := strings.Fields(s.Config.RestartCommand)
	if len(parts) != 2 || !path.IsAbs(parts[0]) || parts[1] != "restart" {
		return nil, errors.New("expected an absolute service script path followed by restart")
	}
	return parts, nil
}
func (s Service) read(ctx context.Context, file string) ([]byte, error) {
	if !path.IsAbs(file) || path.Clean(file) != file || strings.ContainsAny(file, "\n\r\x00") {
		return nil, errors.New("invalid remote path")
	}
	return s.Remote.Run(ctx, router.Command("cat", file), nil, 0)
}
func (s Service) Status(ctx context.Context, c proxy.Catalog) (Status, error) {
	var st Status
	args, err := s.restart()
	if err != nil {
		return st, err
	}
	out, err := s.Remote.Run(ctx, router.Command(args[0], "status"), nil, 0)
	var remote router.RemoteError
	if err != nil && !errors.As(err, &remote) {
		return st, err
	}
	st.Online = true
	st.Running = err == nil && strings.TrimSpace(string(out)) == "running"
	data, err := s.read(ctx, s.Config.ConfigPath)
	if err != nil {
		return st, err
	}
	p, err := parse(data, s.Config.ProxyName)
	if errors.Is(err, missing) {
		st.State = "managed proxy missing"
		return st, nil
	}
	if err != nil {
		return st, err
	}
	st.Fingerprint = p.current.Fingerprint
	st.Matches = c.Matches(st.Fingerprint)
	switch len(st.Matches) {
	case 0:
		st.State = "not in catalog"
		if len(c.Items) == 0 {
			st.State = "catalog unavailable"
		}
	case 1:
		st.State = "active"
	default:
		st.State = "ambiguous"
	}
	return st, nil
}
func (s Service) Apply(ctx context.Context, next proxy.Proxy, dry bool) (string, error) {
	data, err := s.read(ctx, s.Config.ConfigPath)
	if err != nil {
		return "", err
	}
	p, err := parse(data, s.Config.ProxyName)
	if err != nil {
		return "", err
	}
	if p.current.Fingerprint == next.Fingerprint {
		return "Already active", nil
	}
	updated, err := p.replace(next)
	if err != nil {
		return "", err
	}
	if dry {
		return fmt.Sprintf("Dry run: %.12s → %.12s · restart required", p.current.Fingerprint, next.Fingerprint), nil
	}
	return s.install(ctx, data, updated)
}
func (s Service) prefix() string {
	return fmt.Sprintf("nps-%.12x-", sha256.Sum256([]byte(s.Config.ConfigPath)))
}
func (s Service) Backups(ctx context.Context) ([]string, error) {
	dir := s.Config.Backup.Directory
	if !path.IsAbs(dir) || path.Clean(dir) != dir || dir == "/" {
		return nil, errors.New("invalid backup directory")
	}
	out, err := s.Remote.Run(ctx, "if [ -d "+router.Quote(dir)+" ]; then "+router.Command("ls", "-1", dir)+"; fi", nil, 0)
	if err != nil {
		return nil, err
	}
	valid := regexp.MustCompile("^" + s.prefix() + "[0-9]{8}-[0-9]{6}-[0-9a-f]{16}[.]yaml$")
	var names []string
	for _, n := range strings.Split(string(out), "\n") {
		if valid.MatchString(n) {
			names = append(names, n)
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	return names, nil
}
func (s Service) Rollback(ctx context.Context, id string) (string, error) {
	names, err := s.Backups(ctx)
	if err != nil {
		return "", err
	}
	for _, name := range names {
		if id != "" && name != id {
			continue
		}
		current, err := s.read(ctx, s.Config.ConfigPath)
		if err != nil {
			return "", err
		}
		data, err := s.read(ctx, path.Join(s.Config.Backup.Directory, name))
		if err != nil {
			return "", err
		}
		if _, err = parse(data, s.Config.ProxyName); err != nil {
			return "", err
		}
		if string(data) == string(current) {
			if id != "" {
				return "Already restored", nil
			}
			continue
		}
		return s.install(ctx, current, data)
	}
	return "", errors.New("no matching backup")
}

const defaultRunDir = "/etc/nikki/run"

func (s Service) install(ctx context.Context, before, after []byte) (string, error) {
	cfg := s.Config
	restart, err := s.restart()
	if err != nil {
		return "", err
	}
	runDir := cfg.RunDir
	if runDir == "" {
		runDir = defaultRunDir
	}
	if !path.IsAbs(runDir) || path.Clean(runDir) != runDir || runDir == "/" || strings.ContainsAny(runDir, "\n\r\x00") {
		return "", errors.New("invalid nikki.run_dir: use the absolute Mihomo working directory")
	}
	b := cfg.Backup
	if !path.IsAbs(b.Directory) || b.Directory == "/" || path.Clean(b.Directory) != b.Directory || b.Retention < 1 {
		return "", errors.New("invalid backup settings")
	}
	seconds := 0
	if cfg.Rollback.Enabled {
		seconds = int(cfg.Rollback.Timeout / time.Second)
		if seconds < 5 {
			return "", errors.New("rollback timeout must be at least 5s")
		}
	}
	var suffix [8]byte
	if _, err = rand.Read(suffix[:]); err != nil {
		return "", err
	}
	id := fmt.Sprintf("%s%s-%x.yaml", s.prefix(), time.Now().UTC().Format("20060102-150405"), suffix)
	run := func(action string, input []byte) error {
		args := []string{"sh", "-c", transaction, "nikki", action, cfg.ConfigPath, b.Directory, s.prefix(), id, fmt.Sprintf("%x", sha256.Sum256(before)), fmt.Sprintf("%x", sha256.Sum256(after)), strconv.Itoa(b.Retention), strconv.Itoa(seconds), watchdog, runDir}
		_, err := s.Remote.Run(ctx, router.Command(append(args, restart...)...), input, cfg.Rollback.Timeout+45*time.Second)
		return err
	}
	if err = run("install", after); err != nil {
		return "", describe(err)
	}
	if seconds > 0 {
		if err = run("confirm", nil); err != nil {
			return "", fmt.Errorf("confirmation failed, check status after rollback timeout: %w", describe(err))
		}
	}
	return "Applied · backup " + id, nil
}
func describe(err error) error {
	var code router.RemoteError
	if errors.As(err, &code) {
		if text, ok := map[router.RemoteError]string{
			40: "unsafe remote path",
			41: "profile locked by another operation",
			42: "profile changed concurrently",
			43: "checksum or backup failed",
			44: "Mihomo rejected profile before activation; check rules and adapter settings",
			45: "watchdog unavailable",
			46: "confirmation expired or profile changed",
			47: "applied, backup rotation failed",
			48: "restart failed, original restored and running",
			49: "rollback failed, inspect router manually",
			50: "Mihomo blocked a path outside nikki.run_dir",
			51: "Nikki working directory missing; check nikki.run_dir",
			52: "Mihomo could not load geodata; check files in nikki.run_dir",
			53: "Mihomo rejected proxy parameters",
			54: "Mihomo could not load a rule provider",
			55: "Mihomo rejected YAML syntax",
		}[code]; ok {
			return errors.New(text)
		}
	}
	return err
}
