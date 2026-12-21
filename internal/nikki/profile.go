package nikki

import (
	"bytes"
	"errors"
	"io"
	"reflect"

	"gopkg.in/yaml.v3"

	"nikki-proxy-switcher/internal/proxy"
)

var missing = errors.New("managed proxy missing")

type profile struct {
	doc     yaml.Node
	target  *yaml.Node
	current proxy.Proxy
}

func field(n *yaml.Node, key string) *yaml.Node {
	if n.Kind != yaml.MappingNode {
		return nil
	}
	for i := 0; i < len(n.Content); i += 2 {
		if n.Content[i].Value == key {
			return n.Content[i+1]
		}
	}
	return nil
}
func parse(data []byte, name string) (*profile, error) {
	p := new(profile)
	dec := yaml.NewDecoder(bytes.NewReader(data))
	var check map[string]any
	if dec.Decode(&p.doc) != nil || dec.Decode(new(any)) != io.EOF || len(p.doc.Content) != 1 || p.doc.Decode(&check) != nil {
		return nil, errors.New("invalid Nikki YAML")
	}
	nodes := field(p.doc.Content[0], "proxies")
	if nodes == nil || nodes.Kind != yaml.SequenceNode {
		return nil, missing
	}
	for _, node := range nodes.Content {
		var m map[string]any
		if node.Decode(&m) != nil {
			return nil, errors.New("invalid proxy entry")
		}
		if m["name"] != name {
			continue
		}
		if p.target != nil {
			return nil, errors.New("duplicate managed proxy")
		}
		if node.Kind != yaml.MappingNode || node.Anchor != "" {
			return nil, errors.New("managed proxy cannot be an alias or shared anchor")
		}
		var err error
		p.current, err = proxy.FromMap(m)
		if err != nil {
			return nil, err
		}
		p.target = node
	}
	if p.target == nil {
		return nil, missing
	}
	return p, nil
}
func (p *profile) replace(next proxy.Proxy) ([]byte, error) {
	var replacement yaml.Node
	if replacement.Encode(next.Params) != nil {
		return nil, errors.New("cannot encode proxy")
	}
	n := field(&replacement, "name")
	if n == nil {
		return nil, errors.New("proxy name missing")
	}
	n.Value = p.current.Name
	replacement.HeadComment = p.target.HeadComment
	replacement.FootComment = p.target.FootComment
	*p.target = replacement
	var out bytes.Buffer
	enc := yaml.NewEncoder(&out)
	enc.SetIndent(2)
	if enc.Encode(&p.doc) != nil || enc.Close() != nil {
		return nil, errors.New("cannot encode Nikki YAML")
	}
	updated, err := parse(out.Bytes(), p.current.Name)
	if err != nil || updated.current.Fingerprint != next.Fingerprint {
		return nil, errors.New("replacement did not round-trip")
	}
	var want, got map[string]any
	if p.doc.Decode(&want) != nil || updated.doc.Decode(&got) != nil || !reflect.DeepEqual(want, got) {
		return nil, errors.New("profile changed during serialization")
	}
	return out.Bytes(), nil
}
