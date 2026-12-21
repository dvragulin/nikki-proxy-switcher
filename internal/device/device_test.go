package device

import (
	"context"
	"strings"
	"testing"
)

func TestFromIOReg(t *testing.T) {
	for raw, want := range map[string]string{
		"ABCDEF12-3456-7890-ABCD-EF1234567890": "FEFD848C7D6909C0",
		"abcdef12-3456-7890-abcd-ef1234567890": "B0A45058C4B94C71",
	} {
		got, e := fromIOReg([]byte(`  "IOPlatformUUID" = "` + raw + `"`))
		if e != nil || got != want {
			t.Fatal(got, e)
		}
	}
	if _, e := fromIOReg([]byte("invalid")); e == nil {
		t.Fatal("missing UUID accepted")
	}
}
func TestManual(t *testing.T) {
	id := "TestDevice123"
	if v, e := Resolve(context.Background(), id); e != nil || v != id {
		t.Fatal(v, e)
	}
	if _, e := Resolve(context.Background(), id+"\n"); e == nil || strings.Contains(e.Error(), id) {
		t.Fatal("unsafe HWID")
	}
}
