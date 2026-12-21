package nikki

import (
	"bytes"
	"context"
	"errors"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"nikki-proxy-switcher/internal/config"
	"nikki-proxy-switcher/internal/proxy"
	"nikki-proxy-switcher/internal/router"
)

const original = `# keep
proxies:
  - name: PROXY
    type: ss
    server: old.example.org
    port: 443
    obsolete: true
  - {name: other, type: http}
rules: [MATCH]
`

func target() proxy.Proxy {
	p, _ := proxy.FromMap(map[string]any{"name": "new", "type": "ss", "server": "new.example.org", "port": 8443, "nested": map[string]any{"feature": true}})
	return p
}
func TestProfile(t *testing.T) {
	p, e := parse([]byte(original), "PROXY")
	if e != nil {
		t.Fatal(e)
	}
	b, e := p.replace(target())
	if e != nil || bytes.Contains(b, []byte("obsolete")) {
		t.Fatal(e)
	}
	for _, part := range []string{"# keep", "rules:", "other", "PROXY", "feature"} {
		if !bytes.Contains(b, []byte(part)) {
			t.Fatal(part)
		}
	}
	for _, bad := range []string{strings.Replace(original, "PROXY", "x", 1), strings.Replace(original, "other", "PROXY", 1), original + "---\n{}"} {
		if _, e := parse([]byte(bad), "PROXY"); e == nil {
			t.Fatal("unsafe profile")
		}
	}
}

// Run the exact remote commands in a disposable directory with a fake init
// script. No SSH, real service, /etc or actual profile is used.
type local struct {
	dir    string
	before func()
	drop   bool
	writes int
}

func (l *local) Run(ctx context.Context, command string, input []byte, _ time.Duration) ([]byte, error) {
	if strings.Contains(command, "'confirm'") && l.drop {
		return nil, context.Canceled
	}
	if input != nil {
		l.writes++
		if l.before != nil {
			l.before()
		}
	}
	cmd := exec.CommandContext(ctx, "/bin/sh", "-c", command)
	cmd.Dir = l.dir
	cmd.Env = append(os.Environ(), "PATH="+l.dir+":/usr/bin:/bin:/sbin")
	cmd.Stdin = bytes.NewReader(input)
	out, err := cmd.Output()
	var x *exec.ExitError
	if errors.As(err, &x) {
		return nil, router.RemoteError(x.ExitCode())
	}
	return out, err
}
func setup(t *testing.T) (Service, *local) {
	t.Helper()
	l := &local{dir: t.TempDir()}
	write := func(name, text string) {
		if err := os.WriteFile(filepath.Join(l.dir, name), []byte(text), 0700); err != nil {
			t.Fatal(err)
		}
	}
	write("setsid", "#!/bin/sh\nexec \"$@\"\n")
	write("timeout", "#!/bin/sh\nshift; exec \"$@\"\n")
	write("mihomo", `#!/bin/sh
[ "$1" = -d ] && [ "$2" -ef "./runtime dir" ] && [ "$3" = -t ] && [ "$4" = -f ] && [ -f "$5" ] || exit 1
if [ -f unsafe ]; then echo "path is not subpath of home directory or SAFE_PATHS: private" >&2; exit 1; fi
test ! -f reject
`)
	write("sha256sum", "#!/bin/sh\nexec shasum -a 256\n")
	write("service", `#!/bin/sh
if [ "$1" = status ]; then echo running; exit 0; fi
echo restart >> restarts
if [ -f fail ]; then exit 1; fi
if [ -f once ]; then rm once; exit 1; fi
exit 0
`)
	write("profile 'test", original)
	n := config.Defaults().Nikki
	n.RunDir = l.dir + "/runtime dir"
	if err := os.Mkdir(n.RunDir, 0700); err != nil {
		t.Fatal(err)
	}
	n.ConfigPath = l.dir + "/profile 'test"
	n.RestartCommand = l.dir + "/service restart"
	n.Backup.Directory = l.dir + "/backups"
	n.Rollback.Timeout = 5 * time.Second
	return Service{Remote: l, Config: n}, l
}
func TestTransaction(t *testing.T) {
	ctx := context.Background()
	s, l := setup(t)
	if _, e := s.Apply(ctx, target(), true); e != nil || l.writes != 0 {
		t.Fatal(e)
	}
	if _, e := s.Apply(ctx, target(), false); e != nil {
		t.Fatal(e)
	}
	if _, e := s.Apply(ctx, target(), false); e != nil || l.writes != 1 {
		t.Fatal("no-op", e)
	}
	status, e := s.Status(ctx, proxy.Catalog{Items: []proxy.Proxy{target(), target()}})
	if e != nil || !status.Running || status.State != "ambiguous" {
		t.Fatal(status, e)
	}
	names, e := s.Backups(ctx)
	if e != nil || len(names) != 1 {
		t.Fatal(names, e)
	}
	data, e := os.ReadFile(s.Config.Backup.Directory + "/" + names[0])
	if e != nil || string(data) != original {
		t.Fatal("backup", e)
	}
	s.Config.Backup.Retention = 1
	foreign := s.Config.Backup.Directory + "/unrelated.yaml"
	if err := os.WriteFile(foreign, []byte("keep"), 0600); err != nil {
		t.Fatal(err)
	}
	if _, e = s.Rollback(ctx, names[0]); e != nil {
		t.Fatal(e)
	}
	left, e := s.Backups(ctx)
	if e != nil || len(left) != 1 || left[0] == names[0] {
		t.Fatal("rotation", e)
	}
	if _, err := os.Stat(foreign); err != nil {
		t.Fatal("unrelated file lost")
	}
	data, e = os.ReadFile(s.Config.ConfigPath)
	if e != nil || string(data) != original {
		t.Fatal("restore", e)
	}
}
func TestFailures(t *testing.T) {
	for _, test := range []struct{ name, want string }{
		{"race", "changed concurrently"}, {"reject", "Mihomo rejected"}, {"unsafe", "outside nikki.run_dir"}, {"no-dir", "working directory missing"}, {"once", "original restored"}, {"fail", "rollback failed"}, {"locked", "locked"},
	} {
		t.Run(test.name, func(t *testing.T) {
			t.Parallel()
			s, l := setup(t)
			switch test.name {
			case "race":
				l.before = func() { os.WriteFile(s.Config.ConfigPath, []byte("edited"), 0600) }
			case "no-dir":
				s.Config.RunDir = l.dir + "/absent"
			case "locked":
				os.Mkdir(s.Config.ConfigPath+".nps-lock", 0700)
			default:
				os.WriteFile(l.dir+"/"+test.name, nil, 0600)
			}
			_, err := s.Apply(context.Background(), target(), false)
			if err == nil || !strings.Contains(err.Error(), test.want) || strings.Contains(err.Error(), "private") {
				t.Fatal(err)
			}
			if test.name == "unsafe" || test.name == "reject" || test.name == "no-dir" {
				if _, e := os.Stat(l.dir + "/restarts"); !os.IsNotExist(e) {
					t.Fatal("validation failure caused restart")
				}
			}
			data, _ := os.ReadFile(s.Config.ConfigPath)
			if test.name == "race" {
				if string(data) != "edited" {
					t.Fatal("overwritten edit")
				}
			} else if string(data) != original {
				t.Fatal("original lost")
			}
		})
	}
}
func TestLostConfirmation(t *testing.T) {
	t.Parallel()
	s, l := setup(t)
	l.drop = true
	if _, e := s.Apply(context.Background(), target(), false); !errors.Is(e, context.Canceled) {
		t.Fatal(e)
	}
	deadline := time.Now().Add(10 * time.Second)
	for time.Now().Before(deadline) {
		if _, e := os.Stat(s.Config.ConfigPath + ".nps-lock"); os.IsNotExist(e) {
			data, _ := os.ReadFile(s.Config.ConfigPath)
			if string(data) == original {
				return
			}
		}
		time.Sleep(100 * time.Millisecond)
	}
	t.Fatal("independent watchdog did not restore backup")
}
