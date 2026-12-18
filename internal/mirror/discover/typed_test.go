package discover

import (
	"regexp"
	"testing"
)

// TestR_CUR_029_ALookupReadsACopiedCommandOrPageAsTheNameItHolds: the shared part of a lookup's reading, over a made-up tool: a shell's
// prompt, sudo, a notebook's !, quotes, commands joined by && or ;, a global flag between the command's words, flags with and without a
// value, the version flag, the last argument, "--" and a page's address with its name's parts and its version; any other text is read
// as itself, without the quotes around it.
func TestR_CUR_029_ALookupReadsACopiedCommandOrPageAsTheNameItHolds(t *testing.T) {
	c := Copied{
		Commands: []Command{
			{Words: "tool get", Valued: []string{"-o", "--out"}, VersionFlag: "--version"},
			{Words: "tool deploy", Valued: []string{"-n"}, Last: true},
			{Words: "python -m tool install"},
		},
		Pages: []SitePage{
			{Pattern: regexp.MustCompile(`^tools\.example/pkg/(?P<name>[^/]+)/(?P<name>[^/]+)(?:/v/(?P<version>[^/]+))?`), Join: ":"},
		},
	}
	for _, tc := range []struct{ in, name, version string }{
		{"acme", "acme", ""},
		{` "acme" `, "acme", ""},
		{"`tool get acme`", "acme", ""},
		{"$ sudo tool get acme", "acme", ""},
		{"PS> tool get acme", "acme", ""},
		{"!tool get acme", "acme", ""},
		{"tool get -o out.txt --force acme", "acme", ""},
		{"tool get --out=out.txt acme --version 1.2", "acme", "1.2"},
		{"tool get --version=1.2 acme", "acme", "1.2"},
		{"tool --verbose get acme", "acme", ""},
		{`tool get "acme widgets"`, "acme widgets", ""},
		{"cd x && tool get acme", "acme", ""},
		{"tool get acme; echo done", "acme", ""},
		{"tool get -- -acme", "-acme", ""},
		{"tool deploy -n prod my-release acme/widget", "acme/widget", ""},
		{"python -m tool install acme", "acme", ""},
		{"TOOL GET acme", "acme", ""},
		{"tool get", "", ""},
		{"tool get https://tools.example/pkg/acme/widget/v/2.0", "acme:widget", "2.0"},
		{"https://Tools.Example/pkg/acme/widget", "acme:widget", ""},
		{"https://tools.example/pkg/acme/widget/v/2.0?tab=files#top", "acme:widget", "2.0"},
		{"https://elsewhere.example/pkg/acme/widget", "https://elsewhere.example/pkg/acme/widget", ""},
		{"tool fetch acme", "tool fetch acme", ""},
	} {
		if got := c.Read(tc.in); got != (Typed{Name: tc.name, Version: tc.version}) {
			t.Errorf("Read(%q) = %+v, want %q %q", tc.in, got, tc.name, tc.version)
		}
	}
	for in, want := range map[string]string{"1.2.3": "1.2.3", "==1.2.3": "1.2.3", "latest": "latest", "^1.2": "", ">=1, <2": "", "1.*": ""} {
		if got := Pinned(in); got != want {
			t.Errorf("Pinned(%q) = %q, want %q", in, got, want)
		}
	}
}
