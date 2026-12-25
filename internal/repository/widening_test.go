package repository

import (
	"encoding/json"
	"testing"

	"github.com/guided-traffic/quader/internal/vuln"
)

// TestR_AUTHZ_033_AnUpdateThatWidensIsToldFromOneThatDoesNot: what asks a session for a recent sign-in inside the write of a repository
// (rule 4) beside a raised level: another upstream, a further host, a weaker gate, a further Bastion; and what does not.
func TestR_AUTHZ_033_AnUpdateThatWidensIsToldFromOneThatDoesNot(t *testing.T) {
	const url = `{"url":"https://registry.example.com/"}`
	remote := func(raw string) *Document { return &Document{Class: Remote, Remote: json.RawMessage(raw)} }
	bastions := func(names ...string) *Document {
		d := &Document{Class: Local}
		for _, n := range names {
			d.Bastions = append(d.Bastions, BastionRef{Name: n})
		}
		return d
	}
	vulns := func(f func(*vuln.Settings)) *Document {
		s := vuln.DefaultSettings()
		f(&s)
		return &Document{Class: Local, Vulnerabilities: &s}
	}
	signatures := func(on bool, anchors ...string) *Document {
		return &Document{Class: Local, Signatures: &SignatureSettings{OnlyVerified: &on, Anchors: anchors}}
	}
	onlyChecked := func(on bool) *Document {
		return &Document{Class: Local, Malware: &MalwareSettings{OnlyChecked: on}}
	}
	for _, c := range []struct {
		name    string
		cur, nd *Document
		want    bool
	}{
		{"another url", remote(url), remote(`{"url":"https://mirror.example.net/"}`), true},
		{"a further host", remote(url), remote(`{"url":"https://registry.example.com/","extraHosts":[{"pattern":"cdn.example.com"}]}`), true},
		{"a stored section that does not load", remote(`{"url":7}`), remote(url), true},
		{"verified signatures no longer asked for", signatures(true), signatures(false), true},
		{"any anchor in place of a list", signatures(true, "installation/a"), signatures(true), true},
		{"unchecked artifacts served", onlyChecked(true), onlyChecked(false), true},
		{"a vulnerability block off", &Document{Class: Local}, vulns(func(s *vuln.Settings) { s.BlockMalicious = false }), true},
		{"a further Bastion", bastions("partners"), bastions("partners", "edge"), true},

		{"the same remote", remote(url), remote(url), false},
		{"another cache time", remote(url), remote(`{"url":"https://registry.example.com/","metadataTtl":60}`), false},
		{"a host fewer", remote(`{"url":"https://registry.example.com/","extraHosts":[{"pattern":"cdn.example.com"}]}`), remote(url), false},
		{"a description", &Document{Class: Local}, &Document{Class: Local, Description: "Releases"}, false},
		{"a Bastion fewer", bastions("partners", "edge"), bastions("edge"), false},
		{"a Bastion in place of itself, in another order", bastions("partners", "edge"), bastions("edge", "partners"), false},
		{"the gates tightened", signatures(false), signatures(true, "installation/a"), false},
		{"unchecked artifacts held back", onlyChecked(false), onlyChecked(true), false},
		{"missing data blocks", &Document{Class: Local}, vulns(func(s *vuln.Settings) { s.OnMissingData = vuln.MissingBlock }), false},
	} {
		if got := widens(c.cur, c.nd); got != c.want {
			t.Errorf("%s: widens = %v, want %v", c.name, got, c.want)
		}
	}
}
