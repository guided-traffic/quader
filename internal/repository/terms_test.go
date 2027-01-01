package repository

import (
	"encoding/json"
	"errors"
	"maps"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_REPO_062_AWriteThatLetsARemoteUseTermsAsksForThem: the terms of a preset's provider bind every switched-on remote on its host,
// of any format, a typed URL as well as the preset's own (Q-REPO-651); a write asks for them only where it makes the remote use them,
// carries them with termsAccepted naming their version, and the reconcile asks nothing (Q-REPO-652).
func TestR_REPO_062_AWriteThatLetsARemoteUseTermsAsksForThem(t *testing.T) {
	terms := &catalog.PresetTerms{URL: "https://terms.example/tos", Note: catalog.TermsNoteAnaconda, Version: "2025-07-15"}
	r := catalog.NewRegistry()
	r.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "chan", Classes: []Class{Remote}, Layout: "chan", ProtocolBasePath: "/api/chan/{project}/{key}/", PatternSubject: SubjectName,
		UpstreamPresets: []catalog.UpstreamPreset{
			{ID: "free", DisplayName: "Free", URL: "https://free.example/a/", Default: true},
			{ID: "paid-main", DisplayName: "Paid main", URL: "https://paid.example/pkgs/main/", Terms: terms},
			{ID: "paid-r", DisplayName: "Paid R", URL: "https://paid.example/pkgs/r/", Terms: terms},
			{ID: "debian-archive", DisplayName: "Old releases", URL: "https://old.example/a/"},
		},
	}})
	s := &Service{cat: r}
	remote := func(url string, disabled bool) *Document {
		d := &Document{Class: Remote, Format: "other"}
		d.Remote, _ = json.Marshal(map[string]string{"url": url})
		d.Disabled = disabled
		return d
	}
	on, off := remote("https://paid.example/pkgs/r/", false), remote("https://paid.example/pkgs/r/", true)
	for _, tc := range []struct {
		name      string
		cur, next *Document
		c         Caller
		asks      string // the preset the refusal names; "" for a write that asks nothing
	}{
		{"a create on the preset's URL", nil, on, Caller{}, "paid-r"},
		{"a create on a typed URL of the host, of another format", nil, remote("https://PAID.example:443/pkgs/other/", false), Caller{}, "paid-main"},
		{"a create switched off", nil, off, Caller{}, ""},
		{"a switch on", off, on, Caller{}, "paid-r"},
		{"a move from another host", remote("https://free.example/a/", false), on, Caller{}, "paid-r"},
		{"a change that keeps the host and its terms", remote("https://paid.example/pkgs/main/", false), on, Caller{}, ""},
		{"a switch off", on, off, Caller{}, ""},
		{"a create on another host", nil, remote("https://free.example/a/", false), Caller{}, ""},
		{"a local repository", nil, &Document{Class: Local}, Caller{}, ""},
		{"a confirmation of another version", nil, on, Caller{TermsAccepted: "2024-01-01"}, "paid-r"},
		{"the reconcile", nil, on, productCaller(Caller{}, ReasonCatalog), ""},
	} {
		u, err := s.checkTerms(tc.c, tc.cur, tc.next)
		var ee *errs.Error
		switch {
		case tc.asks == "" && (err != nil || u != nil):
			t.Errorf("%s: asked %v, %v", tc.name, u, err)
		case tc.asks != "" && (!errors.As(err, &ee) || ee.Code != errs.CodeUpstreamTermsRequired || ee.Kind != errs.Unprocessable):
			t.Errorf("%s: %v, want 422 upstream_terms_required", tc.name, err)
		case tc.asks != "":
			raw, _ := json.Marshal(ee.Extensions)
			var p struct {
				Terms  catalog.PresetTerms `json:"terms"`
				Preset struct{ ID string } `json:"preset"`
			}
			if json.Unmarshal(raw, &p) != nil || p.Preset.ID != tc.asks || p.Terms != (catalog.PresetTerms{URL: terms.URL, Note: "anaconda", Version: "2025-07-15"}) {
				t.Errorf("%s: problem %s, want the terms and the preset %s", tc.name, raw, tc.asks)
			}
		}
	}
	u, err := s.checkTerms(Caller{TermsAccepted: "2025-07-15"}, off, on)
	if err != nil || u == nil || u.preset.ID != "paid-r" || u.url != "https://paid.example/pkgs/r/" {
		t.Fatalf("confirmed: %+v, %v", u, err)
	}
	if got := s.inBulk([]string{"free", "paid-main", "paid-r", "debian-archive"}); len(got) != 1 || got[0] != "free" {
		t.Fatalf("Switch all on keeps %v, want [free]", got)
	}
}

// TestR_OPS_016_AConfirmationNamesTheServerOfTheRemoteAndNotItsPath: the event of confirmed terms names the terms and the scheme, the
// host and the port of the remote's address. A path may hold a secret, so it is not part of the event.
func TestR_OPS_016_AConfirmationNamesTheServerOfTheRemoteAndNotItsPath(t *testing.T) {
	u := termsUse{
		terms: catalog.PresetTerms{URL: "https://terms.example/tos", Version: "2025-07-15"}, preset: catalog.UpstreamPreset{ID: "paid-main"},
		url: "https://paid.example:8443/t/path-of-it/main/",
	}
	want := map[string]string{"preset": "paid-main", "version": "2025-07-15", "url": "https://terms.example/tos", "remote": "https://paid.example:8443"}
	if got := u.details(); !maps.Equal(got, want) {
		t.Errorf("details %v, want %v", got, want)
	}
}
