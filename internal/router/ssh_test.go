package router

import (
	"context"
	"os"
	"strings"
	"testing"

	"nikki-proxy-switcher/internal/config"
)

func TestSSH(t *testing.T) {
	dir := t.TempDir()
	if err := os.WriteFile(dir+"/ssh", []byte("#!/bin/sh\nprintf '%s\\n' \"$@\"\n"), 0700); err != nil {
		t.Fatal(err)
	}
	t.Setenv("PATH", dir)
	s := SSH{Config: config.Defaults().Router}
	s.Config.Host = "test.invalid"
	out, e := s.Run(context.Background(), "true", nil, 0)
	if e != nil || !strings.Contains(string(out), "StrictHostKeyChecking=yes") {
		t.Fatal(e)
	}
	if e = os.WriteFile(dir+"/ssh", []byte("#!/bin/sh\necho secret >&2; exit 255\n"), 0700); e != nil {
		t.Fatal(e)
	}
	if _, e = s.Run(context.Background(), "true", nil, 0); e == nil || strings.Contains(e.Error(), "secret") {
		t.Fatal(e)
	}
	s.Config.Host = "-oProxyCommand=bad"
	if _, e = s.Run(context.Background(), "true", nil, 0); e == nil {
		t.Fatal("invalid host")
	}
}
