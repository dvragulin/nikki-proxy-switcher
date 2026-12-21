package proxy

import (
	"strings"
	"testing"
)

func TestFingerprint(t *testing.T) {
	base := "proxies:\n - {name: a, type: ss, custom: {name: inner, options: [2, 1]}}"
	parse := func(s string) Catalog {
		c, err := Parse([]byte(s))
		if err != nil {
			t.Fatal(err)
		}
		return c
	}
	a := parse(base)
	b := parse("proxies: # note\n - custom: {options: [2, 1], name: inner}\n   type: ss\n   name: b")
	id := a.Items[0].Fingerprint
	if id != b.Items[0].Fingerprint || len(id) != 64 || a.Items[0].Params["custom"] == nil {
		t.Fatal("canonicalization")
	}
	both := Catalog{Items: append(a.Items, b.Items...)}
	if len(both.Matches(id)) != 2 {
		t.Fatal("ambiguous match")
	}
	for _, s := range []string{strings.Replace(base, "inner", "other", 1), strings.Replace(base, "2, 1", "1, 2", 1)} {
		if Compare(a, parse(s)).Changed != 1 {
			t.Fatal("missed change")
		}
	}
	if d := Compare(a, b); d.Added != 1 || d.Removed != 1 {
		t.Fatal(d)
	}
}
