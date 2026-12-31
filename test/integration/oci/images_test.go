//go:build integration

package oci

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/packages/view"
)

// TestR_API_029_AMovedTagMovesBetweenImagesOfTheListByContent: a local image's tags are version rows that store the digest of their
// manifest (package_versions.document_sha256, written by the host's package writer, ADR-280), so the list by content (group=content,
// Q-API-432) groups them: `1.0` and `sha-a` pushed on one manifest are one entry led by `1.0`; when `1.0` is pushed again on another
// manifest its version row stays and its item's content changes in place, and the digest follows (the trigger items_document_follow):
// `1.0` leads the new image, `sha-a` the old. One replica, three tiny pushes; about 2 s.
func TestR_API_029_AMovedTagMovesBetweenImagesOfTheListByContent(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	a, b := newImage("grouped-a"), newImage("grouped-b")
	for _, push := range []struct {
		tag string
		img image
	}{{"1.0", a}, {"sha-a", a}} {
		want(t, p.pushImage(p.as("admin"), repoLocal, "app", push.tag, push.img), http.StatusCreated, "")
	}
	type entry struct {
		Version string   `json:"version"`
		Digest  string   `json:"digest"`
		Aliases []string `json:"aliases"`
	}
	list := func() []entry {
		t.Helper()
		var page struct {
			Items []entry `json:"items"`
		}
		ans := p.st.Do(p.reps[0], http.MethodGet, "/api/v1/packages/"+view.ID("oci", "app")+"/versions?group=content", p.admin, nil)
		if ans.Status != http.StatusOK || json.Unmarshal(ans.Body, &page) != nil {
			t.Fatalf("the list by content: %d %s", ans.Status, ans.Body)
		}
		return page.Items
	}
	if got := list(); len(got) != 1 || got[0].Version != "1.0" || got[0].Digest != a.digest() || !slices.Equal(got[0].Aliases, []string{"sha-a"}) {
		t.Fatalf("after two tags of one image: %+v", got)
	}
	want(t, p.pushImage(p.as("admin"), repoLocal, "app", "1.0", b), http.StatusCreated, "")
	got := list()
	if len(got) != 2 || got[0].Version != "1.0" || got[0].Digest != b.digest() || len(got[0].Aliases) != 0 ||
		got[1].Version != "sha-a" || got[1].Digest != a.digest() || len(got[1].Aliases) != 0 {
		t.Fatalf("after 1.0 moved: %+v", got)
	}
	if n := p.st.Number(`SELECT count(*) FROM package_versions WHERE document_sha256 IS NULL`); n != 0 {
		t.Errorf("%d version rows of the image store no digest", n)
	}
}

// TestR_API_029_AnImageIsFoundByATagPastTheHundredItsEntryNames: an entry of the list by content names at most 100 other tags, the names
// before the tags that are a commit's hash, and q finds an image by any of its tags (Q-API-51940): one manifest with 150 tags is found by
// the last of them, in any case, and its entry names that tag first; a text no tag holds is an empty page, a cursor belongs to its text.
// tags=named and tags=commit part the list: every image is in one of them, led and found as in the whole list.
// One replica, four pushes of about 1 KiB; the 150 tags are written as version rows, since what a push does to them is another test's.
// About 1 s.
func TestR_API_029_AnImageIsFoundByATagPastTheHundredItsEntryNames(t *testing.T) {
	p := newProto(t, protoOptions{replicas: 1})
	many, other := newImage("many-tags"), newImage("other")
	want(t, p.pushImage(p.as("admin"), repoLocal, "app", "1.0", many), http.StatusCreated, "")
	want(t, p.pushImage(p.as("admin"), repoLocal, "app", "2.0", other), http.StatusCreated, "")
	// 120 commit tags newer than 30 names, all on the first image, each as the push of a tag leaves its version row.
	p.st.Exec(`INSERT INTO package_versions (package_id, version, display_version, sort_key, prerelease, document_sha256, created_at)
		SELECT v.package_id, t.tag, t.tag, oci_tag_sort_key(t.tag), false, v.document_sha256, now() + t.at * interval '1 second'
		  FROM package_versions v
		 CROSS JOIN (SELECT 'sha-' || lpad(to_hex(i), 7, '0') AS tag, 1000 + i AS at FROM generate_series(1, 120) i
		             UNION ALL SELECT 'Nightly-' || lpad(i::text, 3, '0'), i FROM generate_series(1, 30) i) t
		 WHERE v.version = '1.0'`)
	type entry struct {
		Version string   `json:"version"`
		Aliases []string `json:"aliases"`
		More    bool     `json:"aliasesMore"`
	}
	type page struct {
		Items []entry `json:"items"`
		Next  *string `json:"nextCursor"`
	}
	path := "/api/v1/packages/" + view.ID("oci", "app") + "/versions?group=content"
	list := func(query string) page {
		t.Helper()
		var got page
		ans := p.st.Do(p.reps[0], http.MethodGet, path+query, p.admin, nil)
		if ans.Status != http.StatusOK || json.Unmarshal(ans.Body, &got) != nil {
			t.Fatalf("%s: %d %s", query, ans.Status, ans.Body)
		}
		return got
	}
	whole := list("").Items
	if len(whole) != 2 || whole[0].Version != "2.0" || whole[1].Version != "1.0" || len(whole[1].Aliases) != 100 || !whole[1].More {
		t.Fatalf("the whole list: %+v", whole)
	}
	if a := whole[1].Aliases; a[0] != "Nightly-030" || a[29] != "Nightly-001" || a[30] != "sha-0000078" {
		t.Errorf("the names stand before the commit tags: %v", a)
	}
	// The oldest commit tag is none of the hundred named above.
	for q, first := range map[string]string{"sha-0000001": "sha-0000001", "%20nightly-00%20": "Nightly-009", "NIGHTLY-017": "Nightly-017"} {
		got := list("&q=" + q).Items
		if len(got) != 1 || got[0].Version != "1.0" || len(got[0].Aliases) != 100 || got[0].Aliases[0] != first || !got[0].More {
			t.Errorf("q=%s: %+v, want the image led by 1.0 with %s first", q, got, first)
		}
	}
	if got := list("&q=2.0").Items; len(got) != 1 || got[0].Version != "2.0" || len(got[0].Aliases) != 0 {
		t.Errorf("q=2.0 finds the image by its leading tag: %+v", got)
	}
	if got := list("&q=nothing"); len(got.Items) != 0 || got.Next != nil {
		t.Errorf("a text no tag holds: %+v", got)
	}
	if got := list("&q=%20"); len(got.Items) != 2 {
		t.Errorf("a text of white space filters nothing: %+v", got)
	}
	first := list("&limit=1&q=0")
	if len(first.Items) != 1 || first.Next == nil {
		t.Fatalf("a page of one: %+v", first)
	}
	if second := list("&limit=1&q=0&cursor=" + url.QueryEscape(*first.Next)); len(second.Items) != 1 || second.Items[0].Version != "1.0" {
		t.Errorf("the second page: %+v", second)
	}
	if a := p.st.Do(p.reps[0], http.MethodGet, path+"&limit=1&q=1&cursor="+url.QueryEscape(*first.Next), p.admin, nil); a.Status != http.StatusBadRequest {
		t.Errorf("a cursor of another text: %d %s", a.Status, a.Body)
	}
	// The two parts of the list (Q-UI-115200): the images a name names, and those only commit tags name, which share no entry.
	want(t, p.pushImage(p.as("admin"), repoLocal, "app", "main", newImage("branch")), http.StatusCreated, "")
	want(t, p.pushImage(p.as("admin"), repoLocal, "app", "9c1e4a7b0d", newImage("commit")), http.StatusCreated, "")
	leads := func(query string) string {
		t.Helper()
		var out []string
		for _, e := range list(query).Items {
			out = append(out, e.Version)
		}
		return strings.Join(out, " ")
	}
	for query, wanted := range map[string]string{
		"": "2.0 1.0 9c1e4a7b0d main", "&tags=named": "2.0 1.0 main", "&tags=commit": "9c1e4a7b0d",
		"&tags=named&q=sha-0000001": "1.0", "&tags=commit&q=sha-0000001": "",
	} {
		if got := leads(query); got != wanted {
			t.Errorf("%s: %q, want %q", query, got, wanted)
		}
	}
	if got := list("&tags=named&q=sha-0000001").Items; len(got) == 1 && (got[0].Aliases[0] != "sha-0000001" || got[0].Aliases[1] != "Nightly-030") {
		t.Errorf("the tag that holds the text stands before the names: %v", got[0].Aliases)
	}
	first = list("&limit=1&tags=named")
	if first.Next == nil {
		t.Fatalf("a page of one of the named: %+v", first)
	}
	if a := p.st.Do(p.reps[0], http.MethodGet, path+"&limit=1&tags=commit&cursor="+url.QueryEscape(*first.Next), p.admin, nil); a.Status != http.StatusBadRequest {
		t.Errorf("a cursor of the other part: %d %s", a.Status, a.Body)
	}
}
