package vsx

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsxtest"
)

// The minimum release age (R-VSX-022): unit, in memory, the bound at a fixed clock and one remote of two versions of under a kilobyte.

// TestR_VSX_022_TheReleaseAgeHoldsBackAYoungVersionAtAFixedClock holds the bound at a fixed clock: a version younger than the setting's
// days is held back, counted from the upstream's timestamp, else from when the repository first saw it (Q-VSX-61), else from now.
func TestR_VSX_022_TheReleaseAgeHoldsBackAYoungVersionAtAFixedClock(t *testing.T) {
	now := time.Date(2026, 12, 21, 12, 0, 0, 0, time.UTC)
	week := DefaultMinimumReleaseAge * day
	for _, c := range []struct {
		name string
		age  time.Duration
		v    rows.Version
		want bool
	}{
		{"published a day ago", week, rows.Version{PublishedAt: now.Add(-day)}, true},
		{"published a second short of the age", week, rows.Version{PublishedAt: now.Add(-week + time.Second)}, true},
		{"published the age ago", week, rows.Version{PublishedAt: now.Add(-week)}, false},
		{"published a month ago and first seen a minute ago", week, rows.Version{PublishedAt: now.Add(-30 * day), SeenAt: now.Add(-time.Minute)}, false},
		{"published a day ahead of the clock", week, rows.Version{PublishedAt: now.Add(day)}, true},
		{"no timestamp, first seen eight days ago", week, rows.Version{SeenAt: now.Add(-8 * day)}, false},
		{"no timestamp, first seen an hour ago", week, rows.Version{SeenAt: now.Add(-time.Hour)}, true},
		{"no timestamp and never seen", week, rows.Version{}, true},
		{"the setting 0", 0, rows.Version{PublishedAt: now}, false},
	} {
		if got := heldBack(c.age, c.v, now); got != c.want {
			t.Errorf("%s: held back %v, want %v", c.name, got, c.want)
		}
	}
	for doc, want := range map[string]int{
		`{}`: 7, `{"vsx":{}}`: 7, `{"vsx":{"minimumReleaseAge":0}}`: 0, `{"vsx":{"minimumReleaseAge":30}}`: 30,
		`{"vsx":{"minimumReleaseAge":366}}`: 7, `{"vsx":{"minimumReleaseAge":"3"}}`: 7, `not json`: 7,
	} {
		if got := settingsOf([]byte(doc)).MinimumReleaseAge; got != want {
			t.Errorf("settingsOf(%s) = %d, want %d", doc, got, want)
		}
	}
}

// TestR_VSX_022_AYoungVersionIsNotListedNotFetchedAndAnswers404: a remote whose upstream published its newest version an hour ago names
// the version before in the gallery's latest and in Open VSX's document, and answers 404 for the young .vsix without fetching it; with
// the setting 0, and where vsx.minimumReleaseAgeExceptions names the extension in any case, it names the young version.
func TestR_VSX_022_AYoungVersionIsNotListedNotFetchedAndAnswers404(t *testing.T) {
	old := time.Now().Add(-30 * day).UTC().Format(time.RFC3339Nano)
	young := time.Now().Add(-time.Hour).UTC().Format(time.RFC3339Nano)
	up := kitRemote(kitKept, kitRefused)
	e := extension{ns: kitNamespace, name: kitName}
	var objects []map[string]any
	for _, s := range []vsxtest.Spec{kitSpec(kitKept, ""), kitSpec(kitRefused, "")} {
		at := old
		if s.Version == kitRefused {
			at = young
		}
		objects = append(objects, vsxtest.Object(kitUpstream, s, signer(s), at))
	}
	up.Docs[e.document()] = vsxtest.Document(objects[1])
	up.Docs[e.page(0)] = vsxtest.Page(0, len(objects), objects...)
	for p := range up.Docs { // the kit's fake upstream counts its documents as stored: the young version's are not
		if strings.Contains(p, "/"+kitRefused+"/") {
			delete(up.Docs, p)
		}
	}

	for _, c := range []struct {
		setting int
		except  []string
		want    string
	}{
		{DefaultMinimumReleaseAge, nil, kitKept},
		{0, nil, kitRefused},
		{DefaultMinimumReleaseAge, []string{"kit.other", "kit.core-tools"}, kitKept},
		{DefaultMinimumReleaseAge, []string{"Kit.Core"}, kitRefused},
	} {
		o := remoteOptions()
		o.Remote, o.Document = up, map[string]any{"vsx": map[string]any{"minimumReleaseAge": c.setting, "minimumReleaseAgeExceptions": c.except}}
		h := formattest.NewHost(New(), o)
		if err := listedUpstream(h, up); err != nil {
			t.Fatal(err)
		}
		get := func(p string) *formattest.Response {
			t.Helper()
			rq, err := h.NewRequest(context.Background(), http.MethodGet, p, nil)
			if err != nil {
				t.Fatal(err)
			}
			return h.ServeRequest(rq, false)
		}
		var latest galleryExtension
		if resp := get("vscode/gallery/kit/core/latest"); resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &latest) != nil ||
			!slices.Equal(versionsOf(latest), []string{c.want + "@universal"}) {
			t.Errorf("setting %d but %v: latest %d %s, want %s", c.setting, c.except, resp.Code, resp.Body, c.want)
		}
		var doc struct{ Version string }
		if resp := get(e.document()); resp.Code != http.StatusOK || json.Unmarshal(resp.Body.Bytes(), &doc) != nil || doc.Version != c.want {
			t.Errorf("setting %d but %v: the document %d %s, want %s", c.setting, c.except, resp.Code, resp.Body, c.want)
		}
		if c.want == kitRefused {
			continue
		}
		young := kitSpec(kitRefused, "")
		if resp := get(young.VSIXPath()); resp.Code != http.StatusNotFound {
			t.Errorf("the young .vsix answered %d %s", resp.Code, resp.Body)
		}
		if resp := get(assetPath(young, assetManifest)); resp.Code != http.StatusNotFound {
			t.Errorf("the young version's manifest answered %d %s", resp.Code, resp.Body)
		}
		for _, a := range up.Asked() {
			if strings.Contains(a, kitRefused) {
				t.Errorf("the young version's %q was fetched", a)
			}
		}
	}
}

// listedUpstream stores what a remote holds once the engine fetched the extension's document and its page, and nothing of a version.
func listedUpstream(h *formattest.Host, up *formattest.MemRemote) error {
	tw, ok := h.FormatData(ID).(*twin)
	if !ok {
		return errors.New("the host's data port is no twin")
	}
	for p, doc := range kitDocuments(up) {
		tw.storeDocument(h.Ref().ID, p, doc)
		if err := h.FillUpstream(context.Background(), p); err != nil {
			return err
		}
	}
	return nil
}
