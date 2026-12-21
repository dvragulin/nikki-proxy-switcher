package proxy

import (
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"strconv"
	"strings"
	"time"
	"unicode"

	"gopkg.in/yaml.v3"
)

type Proxy struct {
	Name, Type, Server string
	Port               int
	Params             map[string]any
	Fingerprint        string
}
type Catalog struct {
	Items        []Proxy
	UnifiedDelay bool
	Updated      time.Time
}

func Parse(data []byte) (Catalog, error) {
	var doc struct {
		Proxies []map[string]any `yaml:"proxies"`
		Unified bool             `yaml:"unified-delay"`
	}
	if yaml.Unmarshal(data, &doc) != nil || len(doc.Proxies) == 0 {
		return Catalog{}, errors.New("invalid or empty catalog")
	}
	c := Catalog{UnifiedDelay: doc.Unified}
	seen := map[string]bool{}
	for _, m := range doc.Proxies {
		p, err := FromMap(m)
		if err != nil {
			return Catalog{}, err
		}
		if seen[p.Name] {
			return Catalog{}, errors.New("duplicate proxy name")
		}
		seen[p.Name] = true
		c.Items = append(c.Items, p)
	}
	return c, nil
}

func FromMap(m map[string]any) (Proxy, error) {
	name, _ := m["name"].(string)
	kind, _ := m["type"].(string)
	server, _ := m["server"].(string)
	port, _ := strconv.Atoi(fmt.Sprint(m["port"]))
	for _, v := range []string{name, kind, server} {
		if strings.IndexFunc(v, unicode.IsControl) >= 0 {
			return Proxy{}, errors.New("invalid control character in proxy")
		}
	}
	if name == "" || kind == "" {
		return Proxy{}, errors.New("proxy name and type are required")
	}
	// encoding/json sorts string keys recursively. Preserve array order and nested names.
	fields := make(map[string]any, len(m))
	for k, v := range m {
		if k != "name" {
			fields[k] = v
		}
	}
	canonical, err := json.Marshal(fields)
	if err != nil {
		return Proxy{}, errors.New("unsupported proxy parameter")
	}
	return Proxy{Name: name, Type: kind, Server: server, Port: port, Params: m, Fingerprint: fmt.Sprintf("%x", sha256.Sum256(canonical))}, nil
}

func (c Catalog) Find(name string) (Proxy, error) {
	for _, p := range c.Items {
		if p.Name == name {
			return p, nil
		}
	}
	return Proxy{}, errors.New("proxy not found in cached subscription")
}
func (c Catalog) Matches(id string) []string {
	var names []string
	for _, p := range c.Items {
		if p.Fingerprint == id {
			names = append(names, p.Name)
		}
	}
	return names
}

type Changes struct{ Added, Changed, Removed int }

func Compare(old, next Catalog) Changes {
	before := map[string]string{}
	for _, p := range old.Items {
		before[p.Name] = p.Fingerprint
	}
	var d Changes
	for _, p := range next.Items {
		if id, ok := before[p.Name]; !ok {
			d.Added++
		} else if p.Fingerprint != id {
			d.Changed++
		}
		delete(before, p.Name)
	}
	d.Removed = len(before)
	return d
}
