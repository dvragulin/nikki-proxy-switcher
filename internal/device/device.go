package device

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"os/exec"
	"regexp"
	"runtime"
)

var (
	platformID = regexp.MustCompile(`"IOPlatformUUID"\s*=\s*"([[:xdigit:]]{8}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{12})"`)
	manualID   = regexp.MustCompile(`^[a-zA-Z0-9=-]{10,64}$`)
)

func Resolve(ctx context.Context, value string) (string, error) {
	if value != "auto" {
		if !manualID.MatchString(value) {
			return "", errors.New("invalid device.hwid: expected a registered HWID (10–64 letters, digits, = or -)")
		}
		return value, nil
	}
	if runtime.GOOS != "darwin" {
		return "", errors.New("automatic HWID is available only on macOS, set device.hwid explicitly")
	}
	cmd := exec.CommandContext(ctx, "/usr/sbin/ioreg", "-rd1", "-c", "IOPlatformExpertDevice")
	cmd.Env = []string{} // ioreg needs no environment, including subscription credentials.
	out, err := cmd.Output()
	if err != nil {
		return "", errors.New("cannot read device identity with ioreg")
	}
	return fromIOReg(out)
}

func fromIOReg(raw []byte) (string, error) {
	m := platformID.FindSubmatch(raw)
	if m == nil {
		return "", errors.New("IOPlatformUUID not found in ioreg output")
	}
	// FlClashX v0.5.12 hashes the original, case-sensitive UUID.
	sum := sha256.Sum256(m[1])
	return fmt.Sprintf("%X", sum[:8]), nil
}
