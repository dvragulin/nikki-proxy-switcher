// Package router runs noninteractive OpenSSH commands. Profiles travel on stdin.
package router

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"nikki-proxy-switcher/internal/config"
)

type SSH struct{ Config config.Router }

var host = regexp.MustCompile(`^[a-zA-Z0-9:][a-zA-Z0-9:._-]*$`)
var user = regexp.MustCompile(`^[a-zA-Z0-9_][a-zA-Z0-9_-]*$`)

func Quote(s string) string { return "'" + strings.ReplaceAll(s, "'", "'\\''") + "'" }
func Command(parts ...string) string {
	q := make([]string, len(parts))
	for i, p := range parts {
		q[i] = Quote(p)
	}
	return strings.Join(q, " ")
}

type limitedBuffer struct{ data bytes.Buffer }

func (b *limitedBuffer) Write(p []byte) (int, error) {
	if b.data.Len()+len(p) > 16<<20 {
		return 0, errors.New("remote output too large")
	}
	return b.data.Write(p)
}

func (s SSH) Run(ctx context.Context, command string, input []byte, extra time.Duration) ([]byte, error) {
	c := s.Config
	if !host.MatchString(c.Host) || !user.MatchString(c.User) || c.Port < 1 || c.Port > 65535 || c.Timeout <= 0 {
		return nil, errors.New("configure router.host, user, port and timeout")
	}
	ctx, cancel := context.WithTimeout(ctx, c.Timeout+extra)
	defer cancel()
	args := []string{"-T", "-o", "BatchMode=yes", "-o", "StrictHostKeyChecking=yes", "-o", "ClearAllForwardings=yes", "-o", "UpdateHostKeys=no", "-o", "ConnectTimeout=" + strconv.Itoa(max(1, int(c.Timeout.Seconds()))), "-p", strconv.Itoa(c.Port), "-l", c.User}
	if c.IdentityFile != "" {
		args = append(args, "-i", c.IdentityFile)
	}
	args = append(args, "--", c.Host, command)
	cmd := exec.CommandContext(ctx, "ssh", args...)
	// Keep the subscription token out of SSH and any configured SendEnv rules.
	cmd.Env = slices.DeleteFunc(cmd.Environ(), func(entry string) bool {
		return strings.HasPrefix(entry, config.SubscriptionURLEnv+"=")
	})
	cmd.Stdin = bytes.NewReader(input)
	var out limitedBuffer
	cmd.Stdout = &out
	err := cmd.Run()
	if ctx.Err() != nil {
		return nil, ctx.Err()
	}
	if err != nil {
		var exit *exec.ExitError
		if errors.As(err, &exit) && exit.ExitCode() != 255 {
			return nil, RemoteError(exit.ExitCode())
		}
		return nil, errors.New("SSH unavailable: check host, host key and authentication")
	}
	return out.data.Bytes(), nil
}

type RemoteError int

func (e RemoteError) Error() string { return fmt.Sprintf("remote command failed (exit %d)", e) }
