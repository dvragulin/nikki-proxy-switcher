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
func TestCommands(t *testing.T) {
	p := filepath.Join(t.TempDir(), "config")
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
	out := p + ".yaml"
	if _, e := run("fetch", "--config", p, "-o", out); e == nil {
		t.Fatal("empty URL")
	}
	if _, e := os.Stat(out); !os.IsNotExist(e) {
		t.Fatal("unexpected output")
	}
}
