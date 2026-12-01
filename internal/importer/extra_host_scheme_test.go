package importer

import (
	"net/url"
	"testing"
)

// TestR_IMP_002_AnHTTPSSourceIsNeverLeftForHTTPOnAnExtraHost: a document of an https source that names a file on an extra host over http
// is refused like one on the origin over http, so the file never travels in cleartext; an http source keeps its http extra hosts. A
// remote repository's Client.Allowed holds the same rule. Tier: unit, no I/O; well under a millisecond.
func TestR_IMP_002_AnHTTPSSourceIsNeverLeftForHTTPOnAnExtraHost(t *testing.T) {
	origin, _ := url.Parse("https://registry.example/")
	src := &SourceClient{Origin: origin, Extra: []string{"files.example"}}
	for addr, want := range map[string]bool{
		"http://registry.example/pkg.tgz":  false,
		"http://files.example/pkg.tgz":     false,
		"https://files.example/pkg.tgz":    true,
		"https://registry.example/pkg.tgz": true,
	} {
		if got := src.Allowed(addr); got != want {
			t.Errorf("an https source: Allowed(%s) = %t, want %t", addr, got, want)
		}
	}
	plain, _ := url.Parse("http://registry.example/")
	if src := (&SourceClient{Origin: plain, Extra: []string{"files.example"}}); !src.Allowed("http://files.example/pkg.tgz") {
		t.Error("an http source: its extra host over http is refused")
	}
}
