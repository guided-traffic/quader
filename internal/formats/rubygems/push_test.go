package rubygems

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemfile"
	"github.com/guided-traffic/quader/internal/formats/rubygems/gemtest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/names"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// readIncoming reads a gem the test built as a push would.
func readIncoming(t *testing.T, s gemtest.Spec) *incoming {
	t.Helper()
	return incomingOf(t, gemtest.Gem(s))
}

func incomingOf(t *testing.T, gem []byte) *incoming {
	t.Helper()
	g, err := gemfile.Read(context.Background(), bytes.NewReader(gem), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	in := &incoming{gem: g, spec: g.Spec, fold: names.Fold(g.Spec.Name)}
	in.place(nil)
	return in
}

func codeOf(err error) string {
	if e, ok := errs.As(err); ok {
		return e.Code
	}
	if err != nil {
		return err.Error()
	}
	return ""
}

// TestR_GEMS_010_AFileOnce holds the rules a push meets before it stores a file (R-GEMS-003, R-GEMS-010): the same bytes again are a
// repeat, other bytes under a held, trashed or recently deleted file and a version equal in RubyGems' order are 409, a tombstone older
// than 90 days or of the same bytes lets the file in, and a name the repository holds in another spelling is 409 of its own.
func TestR_GEMS_010_AFileOnce(t *testing.T) {
	now := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	in := readIncoming(t, gemtest.Spec{Name: "acme", Version: "1.0.0"})
	other := readIncoming(t, gemtest.Spec{Name: "acme", Version: "1.0.0", Summary: "Other bytes."}).gem.SHA256
	row := func(version, platform string, sha [32]byte, state string, removed time.Time) rows.File {
		return rows.File{RepoID: 1, Fold: "acme", Name: "acme", Version: version, Platform: platform, SHA256: sha, State: state, RemovedAt: removed}
	}
	day := 24 * time.Hour
	cases := []struct {
		name   string
		held   string // the spelling of the gem the repository holds, "" for none
		files  []rows.File
		repeat bool
		code   string
	}{
		{name: "nothing held"},
		{name: "the same bytes live", held: "acme", files: []rows.File{row("1.0.0", "ruby", in.gem.SHA256, rows.StateLive, time.Time{})}, repeat: true},
		{
			name: "other bytes live", held: "acme", files: []rows.File{row("1.0.0", "ruby", other, rows.StateLive, time.Time{})},
			code: errs.CodeRubyGemsVersionExists,
		},
		{
			name: "the same bytes in the trash", held: "acme", files: []rows.File{row("1.0.0", "ruby", in.gem.SHA256, rows.StateTrashed, now)},
			code: errs.CodeRubyGemsVersionExists,
		},
		{
			name: "other bytes deleted 89 days ago", held: "acme",
			files: []rows.File{row("1.0.0", "ruby", other, rows.StateDeleted, now.Add(-89*day))}, code: errs.CodeRubyGemsVersionExists,
		},
		{name: "other bytes deleted 91 days ago", held: "acme", files: []rows.File{row("1.0.0", "ruby", other, rows.StateDeleted, now.Add(-91*day))}},
		{
			name: "the same bytes deleted a day ago", held: "acme",
			files: []rows.File{row("1.0.0", "ruby", in.gem.SHA256, rows.StateDeleted, now.Add(-day))},
		},
		{name: "another platform of the version", held: "acme", files: []rows.File{row("1.0.0", "x86_64-linux", other, rows.StateLive, time.Time{})}},
		{
			name: "1.0 held beside 1.0.0", held: "acme", files: []rows.File{row("1.0", "ruby", other, rows.StateLive, time.Time{})},
			code: errs.CodeRubyGemsVersionExists,
		},
		{
			name: "1.0 in the trash beside 1.0.0", held: "acme", files: []rows.File{row("1.0", "ruby", other, rows.StateTrashed, now)},
			code: errs.CodeRubyGemsVersionExists,
		},
		{name: "1.0 deleted beside 1.0.0", held: "acme", files: []rows.File{row("1.0", "ruby", other, rows.StateDeleted, now.Add(-day))}},
		{name: "the name held as Acme", held: "Acme", code: errs.CodeRubyGemsNameTaken},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			st := newTwin()
			if c.held != "" {
				st.gems = []rows.Gem{{RepoID: 1, Fold: "acme", Name: c.held}}
			}
			st.files = c.files
			repeat, _, err := admissible(context.Background(), st, nil, 1, in.key(), now)
			if (repeat != nil) != c.repeat || codeOf(err) != c.code {
				t.Fatalf("admissible = %v, %q; want %v, %q", repeat, codeOf(err), c.repeat, c.code)
			}
		})
	}
}

// TestR_GEMS_009_TheAttestationsOfAPush holds the part attestations of gem push --attestation to its frame (R-GEMS-009): a JSON array of
// Sigstore bundles, kept compact; an empty array keeps nothing; anything else is 422 rubygems_invalid_push.
func TestR_GEMS_009_TheAttestationsOfAPush(t *testing.T) {
	bundle := gemtest.Bundle("acme-1.0.0.gem")
	many := "[" + strings.Repeat(bundle+",", maxBundles) + bundle + "]"
	cases := []struct {
		name, body string
		kept       bool
		code       string
	}{
		{name: "one bundle", body: "[ " + bundle + " ]", kept: true},
		{name: "an empty array", body: "[]"},
		{name: "no JSON", body: "attestations", code: errs.CodeRubyGemsInvalidPush},
		{name: "an object", body: bundle, code: errs.CodeRubyGemsInvalidPush},
		{name: "17 bundles", body: many, code: errs.CodeRubyGemsInvalidPush},
		{
			name: "another media type", body: `[{"mediaType":"application/json","verificationMaterial":{},"messageSignature":{}}]`,
			code: errs.CodeRubyGemsInvalidPush,
		},
		{
			name: "no verification material", body: `[{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","dsseEnvelope":{}}]`,
			code: errs.CodeRubyGemsInvalidPush,
		},
		{
			name: "no signature", body: `[{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{}}]`,
			code: errs.CodeRubyGemsInvalidPush,
		},
		{name: "a bundle beyond 64 KiB", body: `[{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json","verificationMaterial":{},` +
			`"messageSignature":{},"pad":"` + strings.Repeat("a", maxBundleBytes) + `"}]`, code: errs.CodeRubyGemsInvalidPush},
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			got, err := readAttestations(strings.NewReader(c.body))
			if codeOf(err) != c.code || (got != nil) != c.kept {
				t.Fatalf("readAttestations = %d bytes, %q; want kept %v, %q", len(got), codeOf(err), c.kept, c.code)
			}
			if c.kept && !json.Valid(got) {
				t.Fatalf("kept attestations are no JSON: %s", got)
			}
		})
	}
}

// TestR_GEMS_012_AYankTakesAVersionOrOnePlatform holds the yank of gem yank (R-GEMS-012, Q-GEMS-12791): --platform takes that platform's
// file alone out of the index and leaves the version unyanked, on its page the file marked; a platform pushed beside it is listed; the
// yank without --platform takes every file; a platform pushed into a version yanked whole is yanked with it; the platform's unyank lists
// every file again; a version or platform the repository does not hold is 404. Milliseconds, four gems of 4 KB.
func TestR_GEMS_012_AYankTakesAVersionOrOnePlatform(t *testing.T) {
	o := hostOptions()
	st := o.Data.(*twin)
	h := formattest.NewHost(New(), o)
	push := func(platform string) {
		t.Helper()
		if err := pushed(gemtest.Spec{Name: "acme", Version: "1.0.0", Platform: platform})(h); err != nil {
			t.Fatal(err)
		}
	}
	yank := func(form string, code int, body string) {
		t.Helper()
		r, err := send(h, http.MethodDelete, pathYank, []byte(form), func(r *http.Request) {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		})
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != code || !strings.HasPrefix(r.Body.String(), body) {
			t.Fatalf("yank %s = %d %q; want %d %q…", form, r.Code, r.Body.String(), code, body)
		}
	}
	// state holds the files the index lists, those yanked, and what the version's page says.
	state := func(when string, listed, yanked []string, whole bool) {
		t.Helper()
		var gotListed, gotYanked []string
		for _, f := range st.files {
			if f.Yanked {
				gotYanked = append(gotYanked, f.Platform)
			}
		}
		ls, err := st.Listed(context.Background(), h.Ref().ID)
		if err != nil {
			t.Fatal(err)
		}
		for _, f := range ls {
			gotListed = append(gotListed, f.Platform)
		}
		slices.Sort(gotListed)
		slices.Sort(gotYanked)
		if !slices.Equal(gotListed, listed) || !slices.Equal(gotYanked, yanked) {
			t.Fatalf("%s: listed %q, yanked %q; want %q and %q", when, gotListed, gotYanked, listed, yanked)
		}
		var ids []int64
		for id := range st.versions {
			ids = append(ids, id)
		}
		fs, err := st.ViewFiles(context.Background(), ids, true)
		if err != nil {
			t.Fatal(err)
		}
		d := describe(fs, formats.Local, formats.ViewDetails)
		var marked []string
		for _, p := range d.Metadata[memberPlatforms].([]platformView) {
			if p.Yanked {
				marked = append(marked, p.Platform)
			}
		}
		if (d.Yanked != nil) != whole || (!whole && !slices.Equal(marked, yanked)) || (whole && marked != nil) {
			t.Fatalf("%s: the page says yanked %v and marks %q, want %v and %q", when, d.Yanked != nil, marked, whole, yanked)
		}
	}
	push("")
	push("x86_64-linux")
	yank("gem_name=acme&version=1.0.0&platform=arm64-darwin", http.StatusNotFound, "")
	yank("gem_name=acme&version=2.0.0", http.StatusNotFound, "")
	yank("gem_name=Acme&version=1.0.0", http.StatusNotFound, "")
	for range 2 { // the same yank again is the same answer
		yank("gem_name=acme&version=1.0.0&platform=x86_64-linux", http.StatusOK, "Successfully deleted gem: acme (1.0.0-x86_64-linux)")
	}
	state("one platform yanked", []string{"ruby"}, []string{"x86_64-linux"}, false)
	if info := string(served(t, h, "info/acme")); strings.Contains(info, "x86_64-linux") || !strings.Contains(info, "\n1.0.0 ") {
		t.Fatalf("info beside a yanked platform: %q", info)
	}
	push("arm64-darwin")
	state("a platform pushed beside it", []string{"arm64-darwin", "ruby"}, []string{"x86_64-linux"}, false)
	yank("gem_name=acme&version=1.0.0", http.StatusOK, "Successfully deleted gem: acme (1.0.0)")
	push("java")
	all := []string{"arm64-darwin", "java", "ruby", "x86_64-linux"}
	state("the version yanked", nil, all, true)
	if r, err := send(h, http.MethodGet, "info/acme", nil); err != nil || r.Code != http.StatusNotFound {
		t.Fatalf("info of a gem with every version yanked: %v %v", r, err)
	}
	rq, err := h.NewRequest(context.Background(), http.MethodDelete, pathYank, nil)
	if err != nil {
		t.Fatal(err)
	}
	if held, changed, err := New().Yank(context.Background(), rq, formats.YankChange{Package: "acme", Version: "1.0.0"}); held != nil || !changed || err != nil {
		t.Fatalf("the unyank: %v %v %v", held, changed, err)
	}
	state("the version unyanked", all, nil, false)
}

// TestR_GEMS_009_AFormPastTheUploadLimitIs413 sends a form of parts the push does not take, none of which holds a byte and whose length is not
// declared: wherever in a part's header the upload limit falls, the answer is 413. Through the test host, a form of 60 KB, milliseconds.
func TestR_GEMS_009_AFormPastTheUploadLimitIs413(t *testing.T) {
	part := func(name string) string {
		return "--b\r\nContent-Disposition: form-data; name=\"" + name + "\"\r\n\r\n\r\n"
	}
	for _, first := range []int{1, 16, 24} { // the length of the first part's name moves the limit within a later part's header
		form := part(strings.Repeat("x", first)) + strings.Repeat(part("x"), 1200) + "--b--\r\n"
		opts := hostOptions()
		opts.MaxUpload = 8 << 10
		r, err := formattest.NewHost(New(), opts).Serve(context.Background(), http.MethodPost, "api/v1/gems", strings.NewReader(form), false,
			func(r *http.Request) {
				r.Header.Set("Content-Type", "multipart/form-data; boundary=b")
				r.ContentLength = -1
			})
		if err != nil {
			t.Fatal(err)
		}
		if r.Code != http.StatusRequestEntityTooLarge || !strings.Contains(r.Body.String(), "larger than the limit") {
			t.Errorf("a first name of %d bytes: %d %s, want 413", first, r.Code, r.Body)
		}
	}
}
