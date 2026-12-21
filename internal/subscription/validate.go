package subscription

import (
	"bytes"
	"errors"
	"io"
	"net/netip"
	"regexp"
	"strconv"
	"strings"

	"gopkg.in/yaml.v3"
)

var uuidPattern = regexp.MustCompile(`^[[:xdigit:]]{8}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{4}-[[:xdigit:]]{12}$`)

func validate(body []byte) error {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
		Groups  []map[string]any `yaml:"proxy-groups"`
	}
	dec := yaml.NewDecoder(bytes.NewReader(body))
	if dec.Decode(&doc) != nil || dec.Decode(new(any)) != io.EOF {
		return errors.New("expected a single Clash YAML subscription document")
	}
	if len(doc.Proxies) == 0 || len(doc.Groups) == 0 {
		return errors.New("subscription needs non-empty proxies and proxy-groups")
	}
	names := make(map[string]bool, len(doc.Proxies))
	hasVLESS := false
	for _, p := range doc.Proxies {
		name, _ := p["name"].(string)
		if strings.TrimSpace(name) == "" {
			return errors.New("missing proxy name")
		}
		if names[name] {
			return errors.New("duplicate proxy name")
		}
		names[name] = true
		server, _ := p["server"].(string)
		kind, _ := p["type"].(string)
		lower := strings.ToLower(name)
		if strings.Contains(lower, "приложение не поддерживается") || strings.Contains(lower, "unsupported application") || isPlaceholder(server) {
			return errors.New("subscription contains a placeholder: check device support and subscription limits")
		}
		if strings.EqualFold(kind, "vless") && validVLESS(p, server) {
			hasVLESS = true
		}
	}
	if !hasVLESS {
		return errors.New("subscription has no valid VLESS proxy (server, port and UUID required)")
	}
	return nil
}

func isPlaceholder(server string) bool {
	if strings.EqualFold(strings.TrimSuffix(server, "."), "localhost") {
		return true
	}
	ip, err := netip.ParseAddr(strings.Trim(server, "[]"))
	return err == nil && (ip.Unmap().IsLoopback() || ip.Unmap().IsUnspecified())
}

func validVLESS(p map[string]any, server string) bool {
	id, _ := p["uuid"].(string)
	if !uuidPattern.MatchString(id) || id == "00000000-0000-0000-0000-000000000000" {
		return false
	}
	if _, err := netip.ParseAddr(strings.Trim(server, "[]")); err != nil && !validHost(server) {
		return false
	}
	var port int
	switch v := p["port"].(type) {
	case int:
		port = v
	case string:
		port, _ = strconv.Atoi(v)
	}
	return port >= 1 && port <= 65535
}

var label = regexp.MustCompile(`^[A-Za-z0-9]([A-Za-z0-9-]{0,61}[A-Za-z0-9])?$`)

func validHost(host string) bool {
	host = strings.TrimSuffix(host, ".")
	if len(host) > 253 || strings.Trim(host, ".0123456789") == "" {
		return false
	}
	for _, part := range strings.Split(host, ".") {
		if !label.MatchString(part) {
			return false
		}
	}
	return true
}
