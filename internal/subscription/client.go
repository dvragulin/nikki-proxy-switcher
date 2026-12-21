// Package subscription downloads and verifies Clash/Mihomo profiles.
package subscription

import (
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"regexp"
	"strings"

	"nikki-proxy-switcher/internal/config"
)

const maxSize = 8 << 20

// Use the configured HTTPS host and a single unescaped token. Disallow
// userinfo, alternate ports, query strings, and fragments.
var subscriptionURL = regexp.MustCompile(`^https://([A-Za-z0-9.-]+)/[A-Za-z0-9_-]+$`)

func validURL(raw string) bool {
	parts := subscriptionURL.FindStringSubmatch(raw)
	if parts == nil {
		return false
	}
	host := parts[1]
	return validHost(host) && strings.Contains(host, ".") && !strings.HasSuffix(host, ".") && !isPlaceholder(host)
}

func Fetch(ctx context.Context, s config.Subscription, hwid string) ([]byte, error) {
	if !validURL(s.URL) {
		return nil, errors.New("invalid subscription URL: check the HTTPS host and token path")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, s.URL, nil)
	if err != nil {
		return nil, errors.New("invalid subscription request")
	}
	for k, v := range map[string]string{
		"User-Agent": s.UserAgent, "x-hwid": hwid, "x-device-os": s.Device.OS,
		"x-ver-os": s.Device.OSVersion, "x-device-model": s.Device.Model,
	} {
		if v != "" {
			req.Header.Set(k, v)
		}
	}
	// Leave Accept-Encoding unset for net/http's transparent gzip decoding.
	client := http.Client{Timeout: s.Timeout, CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	res, err := client.Do(req)
	if err != nil {
		return nil, requestError(err)
	}
	defer res.Body.Close()
	if res.StatusCode != http.StatusOK {
		return nil, fmt.Errorf("subscription server returned HTTP %d", res.StatusCode)
	}
	if res.Header.Get("X-Hwid-Not-Supported") == "true" {
		return nil, errors.New("subscription server rejected the device ID")
	}
	if res.Header.Get("X-Hwid-Max-Devices-Reached") == "true" {
		return nil, errors.New("subscription device limit reached")
	}
	body, err := io.ReadAll(io.LimitReader(res.Body, maxSize+1))
	if err != nil {
		return nil, requestError(err)
	}
	if len(body) > maxSize {
		return nil, errors.New("subscription exceeds 8 MiB")
	}
	if err := validate(body); err != nil {
		return nil, err
	}
	return body, nil
}

// net/url errors can include the complete request URL.
func requestError(err error) error {
	switch {
	case errors.Is(err, context.DeadlineExceeded):
		return fmt.Errorf("subscription request timed out: %w", context.DeadlineExceeded)
	case errors.Is(err, context.Canceled):
		return context.Canceled
	default:
		return errors.New("subscription request failed: check network, TLS and request settings")
	}
}
