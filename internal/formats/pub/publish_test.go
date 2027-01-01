package pub

import (
	"bytes"
	"context"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/internal/formats/pub/pubver"
	"github.com/guided-traffic/quader/internal/formats/pub/rows"
)

// removed is a row of the twin in the state given, of bytes no test publishes: a tombstone or a version in the trash, removed at the time
// given, or a live one.
func removed(t *testing.T, tw *twin, version, state string, at time.Time) {
	t.Helper()
	v, err := pubver.Parse(version)
	if err != nil {
		t.Fatal(err)
	}
	tw.mu.Lock()
	defer tw.mu.Unlock()
	if tw.pkg(1, "acme_core") < 0 {
		tw.packages = append(tw.packages, rows.Package{RepoID: 1, Fold: "acme_core", Name: "acme_core"})
	}
	tw.versions = append(tw.versions, rows.Version{
		RepoID: 1, Fold: "acme_core", Name: "acme_core", Version: version, Canonical: v.Canonical(), SortKey: pubver.Key(version),
		SHA256: [32]byte{1}, State: state, RemovedAt: at,
	})
}

// TestR_PUB_010_AVersionIsPublishedOnce holds the once-rule of an upload: the same bytes again are a repeat (204, nothing written); other
// bytes under a held version, a version equal in pub's order, a version in the trash and a tombstone younger than 90 days are 409
// pub_version_exists in the upload's XML; an older tombstone lets the version return. Through the test host over the twin, archives of
// about a kilobyte.
func TestR_PUB_010_AVersionIsPublishedOnce(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: tw, Resolver: proceedResolver{}})
	first := pubtest.Spec{Name: "acme_core", Version: "1.0.0-1"}
	if err := published(first)(h); err != nil {
		t.Fatal(err)
	}
	if err := published(first)(h); err != nil {
		t.Fatalf("a repeat of the same bytes: %v", err)
	}
	if n := len(tw.published); n != 1 {
		t.Errorf("a repeat recorded %d publishes, want 1", n)
	}
	now := time.Now()
	removed(t, tw, "2.0.0", rows.StateDeleted, now.Add(-10*24*time.Hour))
	removed(t, tw, "3.0.0", rows.StateTrashed, now.Add(-time.Hour))
	removed(t, tw, "4.0.0", rows.StateDeleted, now.Add(-91*24*time.Hour))
	for _, c := range []struct {
		spec pubtest.Spec
		want string
	}{
		{pubtest.Spec{Name: "acme_core", Version: "1.0.0-1", Readme: "other bytes\n"}, "is already published in it/main with other content"},
		{pubtest.Spec{Name: "acme_core", Version: "1.0.0-01"}, "equals the version 1.0.0-1 published in it/main"},
		{pubtest.Spec{Name: "acme_core", Version: "2.0.0"}, "is already published in it/main with other content"},
		{pubtest.Spec{Name: "acme_core", Version: "3.0.0"}, "is in the trash"},
	} {
		r, err := uploadArchive(h, pubtest.Archive(c.spec))
		if err != nil {
			t.Fatal(err)
		}
		if body := r.Body.String(); r.Code != http.StatusConflict || !strings.Contains(body, "<Code>pub_version_exists</Code>") ||
			!strings.Contains(body, c.want) {
			t.Errorf("%s: %d %s", c.spec.Version, r.Code, body)
		}
	}
	if err := published(pubtest.Spec{Name: "acme_core", Version: "4.0.0"})(h); err != nil {
		t.Errorf("a tombstone older than 90 days: %v", err)
	}
}

// TestR_PUB_009_AVersionIsRecordedInItsCanonicalForm: a version whose pubspec writes a leading zero is recorded, addressed, listed and
// announced in its canonical form, with the pubspec as published beside it (Q-PUB-61). The same bytes again are a repeat; other bytes are
// 409 with the sentence of the spelling they came in; the written spelling's archive, document and finalize are 404. Through the test
// host over the twin, archives of about 400 bytes, milliseconds.
func TestR_PUB_009_AVersionIsRecordedInItsCanonicalForm(t *testing.T) {
	tw := newTwin()
	h := formattest.NewHost(New(), formattest.HostOptions{Data: tw, Resolver: proceedResolver{}})
	status := func(p string) int {
		t.Helper()
		r, err := send(h, http.MethodGet, p, nil)
		if err != nil {
			t.Fatal(err)
		}
		return r.Code
	}
	// In pub's order, as the listing names them.
	cases := []struct{ written, recorded string }{
		{"0.0.01", "0.0.1"},
		{"1.0.0--01", "1.0.0--01"},
		{"1.0.0-beta.01", "1.0.0-beta.1"},
		{"1.0.0+01", "1.0.0+1"},
		{"2026.01.05", "2026.1.5"},
	}
	for i, c := range cases {
		spec := pubtest.Spec{Name: "acme_core", Version: c.written}
		for _, what := range []string{"a publish", "the same bytes again"} {
			r, err := uploadArchive(h, pubtest.Archive(spec))
			if err != nil {
				t.Fatal(err)
			}
			if l := r.Header().Get("Location"); r.Code != http.StatusNoContent || !strings.HasSuffix(l, "/"+finalizePath("acme_core", c.recorded)) {
				t.Fatalf("%s of %s: %d, Location %q, want the finalize of %s: %s", what, c.written, r.Code, l, c.recorded, r.Body)
			}
		}
		if _, v, ok := h.VersionRows("acme_core", c.recorded); !ok || v.DisplayVersion != c.recorded ||
			h.ItemProperties(v.LeadItem)["pub.version"] != c.recorded {
			t.Errorf("%s: the platform's version %+v %t, want %s with its property", c.written, v, ok, c.recorded)
		}
		if len(tw.published) != i+1 || len(tw.versions) != i+1 {
			t.Fatalf("%s: %d rows and %d publishes recorded, want %d of each", c.written, len(tw.versions), len(tw.published), i+1)
		}
		if row := tw.versions[i]; row.Version != c.recorded || !bytes.Equal(row.SortKey, pubver.Key(c.recorded)) || string(row.Pubspec) != pubtest.JSON(spec) {
			t.Errorf("%s: the row %+v, want %s with the pubspec as published", c.written, row, c.recorded)
		}
		if e := tw.published[i]; e.Version != c.recorded || e.Path != archivePath("acme_core", c.recorded) {
			t.Errorf("%s: the event %+v", c.written, e)
		}
		for _, p := range []func(v string) string{
			func(v string) string { return archivePath("acme_core", v) },
			func(v string) string { return listingPath("acme_core") + "/versions/" + v },
			func(v string) string { return finalizePath("acme_core", v) },
		} {
			if got := status(p(c.recorded)); got != http.StatusOK {
				t.Errorf("%s: %d, want 200", p(c.recorded), got)
			}
			if got := status(p(c.written)); c.written != c.recorded && got != http.StatusNotFound {
				t.Errorf("%s: %d, want 404", p(c.written), got)
			}
		}
	}
	_, body := readListing(t, h, "acme_core")
	listed := readServed(t, []byte(body)).Versions
	if len(listed) != len(cases) {
		t.Fatalf("the listing names %d versions, want %d: %s", len(listed), len(cases), body)
	}
	for i, c := range cases {
		if v := listed[i]; v.Version != c.recorded || !strings.HasSuffix(v.ArchiveURL, "/"+archivePath("acme_core", c.recorded)) ||
			string(v.Pubspec) != pubtest.JSON(pubtest.Spec{Name: "acme_core", Version: c.written}) {
			t.Errorf("the listing names %s at %s with %s, want %s with the pubspec as published", v.Version, v.ArchiveURL, v.Pubspec, c.recorded)
		}
	}
	for written, want := range map[string]string{
		"0.0.1":  "acme_core 0.0.1 is already published in it/main with other content",
		"0.0.01": "acme_core 0.0.01 equals the version 0.0.1 published in it/main",
	} {
		r, err := uploadArchive(h, pubtest.Archive(pubtest.Spec{Name: "acme_core", Version: written, Readme: "other bytes\n"}))
		if err != nil {
			t.Fatal(err)
		}
		if body := r.Body.String(); r.Code != http.StatusConflict || !strings.Contains(body, want) {
			t.Errorf("other bytes of %s: %d %s, want %q", written, r.Code, body, want)
		}
	}
}

// TestR_PUB_010_AnArchiveOverACopysSpelling: a copy carries the version as its source's listing spells it (H-5018). The archive published
// over the canonical spelling is a repeat; over another spelling it is 409 that names both. Over the twin, archives of about 400 bytes.
func TestR_PUB_010_AnArchiveOverACopysSpelling(t *testing.T) {
	ctx := context.Background()
	f := New()
	h := formattest.NewHost(f, hostOptions())
	in, err := f.read(ctx, formattest.Spool(pubtest.Archive(pubtest.Spec{Name: "acme_core", Version: "0.0.01"})))
	if err != nil {
		t.Fatal(err)
	}
	for held, want := range map[string]string{"0.0.1": "", "0.0.01": "acme_core 0.0.1 equals the version 0.0.01 published in it/main"} {
		tw := newTwin()
		removed(t, tw, held, rows.StateLive, time.Time{})
		tw.versions[0].SHA256 = in.a.SHA256
		repeat, err := admissible(ctx, tw, nil, h.Ref(), in, []formats.VersionRow{{Version: held}}, time.Now())
		if want == "" {
			if err != nil || !repeat {
				t.Errorf("over %s: repeat %t, %v; want a repeat", held, repeat, err)
			}
			continue
		}
		if e, ok := errs.As(err); repeat || !ok || e.Code != errs.CodePubVersionExists || !strings.Contains(e.Detail, want) {
			t.Errorf("over %s: repeat %t, %v; want 409 %q", held, repeat, err, want)
		}
	}
}

// TestR_PUB_003_ASecondSpellingOfANameIs409: a repository holds one spelling of a name ignoring case; a publish of another is 409
// pub_name_taken that names the held one. Through the test host over the twin, archives of about a kilobyte.
func TestR_PUB_003_ASecondSpellingOfANameIs409(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	if err := published(pubtest.Spec{Name: "acme_core", Version: "1.0.0"})(h); err != nil {
		t.Fatal(err)
	}
	r, err := uploadArchive(h, pubtest.Archive(pubtest.Spec{Name: "Acme_Core", Version: "1.1.0"}))
	if err != nil {
		t.Fatal(err)
	}
	if body := r.Body.String(); r.Code != http.StatusConflict || !strings.Contains(body, "<Code>pub_name_taken</Code>") ||
		!strings.Contains(body, "publish it as acme_core") {
		t.Fatalf("%d %s", r.Code, body)
	}
}

// TestR_PUB_009_AFormPastTheUploadLimitIs413 sends a form of parts the upload does not take, none of which holds a byte and whose length is not
// declared: wherever in a part's header the upload limit falls, the answer is 413. Through the test host, a form of 60 KB, milliseconds.
func TestR_PUB_009_AFormPastTheUploadLimitIs413(t *testing.T) {
	part := func(name string) string {
		return "--b\r\nContent-Disposition: form-data; name=\"" + name + "\"\r\n\r\n\r\n"
	}
	for _, first := range []int{1, 16, 24} { // the length of the first part's name moves the limit within a later part's header
		form := part(strings.Repeat("x", first)) + strings.Repeat(part("x"), 1200) + "--b--\r\n"
		opts := hostOptions()
		opts.MaxUpload = 8 << 10
		r, err := formattest.NewHost(New(), opts).Serve(context.Background(), http.MethodPost, "api/packages/versions/upload", strings.NewReader(form), false,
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
