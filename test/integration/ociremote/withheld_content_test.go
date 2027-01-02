//go:build integration

package ociremote

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ocistub"
)

// TestR_CUR_015_WhatOnlyAWaitingTagHoldsIsTheDecidersAlone: of library/busybox the tag 1.35 is allowed and 1.36, an index of two
// platforms with a signature, waits for a decision. The reader who asked sees in the files the manifests and layers 1.35 holds, also the
// layer 1.36 shares with it, and nothing only 1.36 holds: no manifest, no platform's manifest, no layer, no signature, neither in a
// listing nor by its path, by a download or in the malware view of the blob (remote-curation.md Q-CUR-283, Q-MAL-178). The decider sees
// all of it throughout, and the reader after the allow. Once no tag is delivered and the reader asked again, the image's list by content
// is a missing package's to the reader, behind a cursor too (Q-CUR-123680). The stub's corpus: a dozen blobs of at most 8 KiB, one replica. About 3 s.
func TestR_CUR_015_WhatOnlyAWaitingTagHoldsIsTheDecidersAlone(t *testing.T) {
	const only, image = "oci-only", "library/busybox"
	e := newEnv(t, options{env: []string{"QUADER_JOBS_POLL_INTERVAL=200ms", "QUADER_MALWARE_ENABLED=true"}})
	e.repo(only, e.run.URL, "none", 300,
		map[string]any{"pattern": ocistub.LoopbackRealmHost, "sendCredentials": false}, map[string]any{"pattern": ocistub.LoopbackCDNHost, "sendCredentials": false})
	e.st.Exec(`UPDATE repositories SET config = jsonb_set(config, '{remote,delivery}', '{"mode":"onlyAllowed"}') WHERE key = $1`, only)
	e.st.DeliveryRule(only, testenv.VersionRule(image, "1.35", "allow"))
	reader := testenv.Person{ID: e.st.Text(`SELECT id::text FROM principal WHERE kind = 'user' AND name = 'reader'`), Name: "reader", Kind: "user"}
	e.st.Policy("only-readers", []string{"read"}, []string{only}, reader)
	rep := e.st.Start(t, testenv.ReplicaOptions{Name: "all-1", Role: "all", DialOverride: e.dial, Env: []string{"QUADER_STORAGE_STATS_FLUSH_INTERVAL=1s"}})

	index, _ := ocistub.Default().Digest(image, "1.36")
	signature, signed := e.stub.PutReferrer(image, index, "application/vnd.dev.sigstore.bundle.v0.3+json",
		ocistub.Layer{MediaType: "application/vnd.dev.sigstore.bundle.v0.3+json", Data: []byte(`{"mediaType":"application/vnd.dev.sigstore.bundle.v0.3+json"}`)})
	e.pull(rep, only, image, "1.35")

	api := "/api/v1/projects/" + testenv.DefaultProject + "/repositories/" + only
	files := func(t *testing.T, tok string) []string {
		t.Helper()
		a := e.st.For(t).Do(rep, http.MethodGet, api+"/children?recursive=true&folders=false&limit=200", tok, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("the listing: %d %s", a.Status, a.Body)
		}
		var out []string
		items, _ := a.JSON(t)["items"].([]any)
		for _, it := range items {
			out = append(out, it.(map[string]any)["path"].(string))
		}
		slices.Sort(out)
		return out
	}
	before := files(t, e.reader)
	if len(before) == 0 {
		t.Fatal("the allowed tag's files are not listed")
	}

	ask := e.st.Do(rep, http.MethodPost, api+"/delivery-requests", e.reader, map[string]any{"name": image, "version": "1.36"})
	if ask.Status != http.StatusCreated {
		t.Fatalf("the ask: %d %s", ask.Status, ask.Body)
	}
	id := ask.JSON(t)["id"].(string)
	testenv.WaitFor(t, "the examination done", 60*time.Second, func() bool {
		if e.st.Number(`SELECT count(*) FROM remote_download WHERE request_id = $1::uuid AND state = 'done'`, id) == 1 {
			return true
		}
		e.st.Exec(`UPDATE remote_download SET not_before = now() WHERE state = 'waiting'`)
		_ = e.st.Do(rep, http.MethodPost, "/api/v1/system/tasks/remote-downloads-dispatch/run", e.admin, nil)
		return false
	})
	all := files(t, e.admin)
	var own []string
	for _, p := range all {
		if !slices.Contains(before, p) {
			own = append(own, p)
		}
	}
	// The index, its two platforms' manifests and the signature's; the platforms' configurations, their own layers, the second platform's
	// base layer and the signature's.
	for _, d := range append([]string{image + "/_manifests/" + index, image + "/_manifests/" + signature}, image+"/_blobs/"+signed[0]) {
		if !slices.Contains(own, d) {
			t.Fatalf("the examination did not store %s: %v", d, own)
		}
	}
	shared := ""
	for _, r := range strings.Fields(e.st.Text(`SELECT string_agg(DISTINCT encode(a.target, 'hex'), ' ') FROM oci_references a
		JOIN oci_references b ON b.repo_id = a.repo_id AND b.name = a.name AND b.target = a.target AND b.manifest <> a.manifest
		WHERE a.name = $1 AND a.kind = 'blob' AND a.repo_id = (SELECT id FROM repositories WHERE key = $2)`, image, only)) {
		if p := image + "/_blobs/sha256:" + r; slices.Contains(before, p) {
			shared = p
		}
	}
	if shared == "" || len(own) < 8 {
		t.Fatalf("no layer is shared by the two tags, or too little is the waiting tag's own: %v", own)
	}

	item := func(t *testing.T, tok, path string) int {
		t.Helper()
		return e.st.For(t).Do(rep, http.MethodGet, api+"/items?path="+url.QueryEscape(path), tok, nil).Status
	}
	content := func(t *testing.T, tok, path string) int {
		t.Helper()
		return e.st.For(t).Do(rep, http.MethodGet, api+"/content/"+path, tok, nil).Status
	}
	malware := func(t *testing.T, tok, path string) int {
		t.Helper()
		_, hex, _ := strings.Cut(path, "sha256:")
		return e.st.For(t).Do(rep, http.MethodGet, "/api/v1/malware/blobs/"+hex, tok, nil).Status
	}

	t.Run("R-CUR-015 the listing shows the reader what the allowed tag holds and nothing else", func(t *testing.T) {
		if got := files(t, e.reader); !slices.Equal(got, before) {
			t.Errorf("the reader's listing:\n%s\nwant what it was before the ask:\n%s", strings.Join(got, "\n"), strings.Join(before, "\n"))
		}
	})
	t.Run("R-CUR-015 a path only the waiting tag holds is a missing one to the reader, and the decider's", func(t *testing.T) {
		for _, p := range own {
			if s := item(t, e.reader, p); s != http.StatusNotFound {
				t.Errorf("the reader's page of %s: %d, want 404", p, s)
			}
			if s := item(t, e.admin, p); s != http.StatusOK {
				t.Errorf("the decider's page of %s: %d", p, s)
			}
		}
		if s := item(t, e.reader, shared); s != http.StatusOK {
			t.Errorf("the reader's page of the shared layer: %d", s)
		}
		if s := content(t, e.reader, own[0]); s != http.StatusNotFound {
			t.Errorf("the reader's download of %s: %d, want 404", own[0], s)
		}
	})
	t.Run("R-CUR-015 R-MAL-022 a blob only the waiting tag holds has no malware view for the reader", func(t *testing.T) {
		for _, p := range own {
			if s := malware(t, e.reader, p); s != http.StatusNotFound {
				t.Errorf("the reader's status of %s: %d, want 404", p, s)
			}
		}
		if r, d := malware(t, e.reader, shared), malware(t, e.admin, own[0]); r != http.StatusOK || d != http.StatusOK {
			t.Errorf("the shared layer's status to the reader %d, the own one's to the decider %d", r, d)
		}
	})
	t.Run("R-CUR-015 after the allow the reader sees all of it", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(rep, http.MethodPost, api+"/delivery-requests/"+id+"/allow", e.admin, map[string]any{}); a.Status != http.StatusOK {
			t.Fatalf("the allow: %d %s", a.Status, a.Body)
		}
		e.st.WaitDelivered(t, rep, e.admin, testenv.DefaultProject+"/"+only, image, "1.36", true)
		testenv.WaitFor(t, "the allowed tag's files listed", 10*time.Second, func() bool { return slices.Equal(files(t, e.reader), all) })
	})
	t.Run("R-CUR-015 the images of an image none of whose tags is delivered are a missing one's to the reader, behind a cursor too", func(t *testing.T) {
		e := e.at(t)
		list := "/api/v1/packages/" + view.ID("oci", image) + "/versions?group=content&limit=1"
		next, _ := e.st.Do(rep, http.MethodGet, list, e.reader, nil).JSON(t)["nextCursor"].(string)
		if next == "" {
			t.Fatal("the reader's list of the two allowed images has no second page")
		}
		rules, _ := e.st.Do(rep, http.MethodGet, api+"/delivery-rules", e.admin, nil).JSON(t)["items"].([]any)
		for _, r := range rules {
			if a := e.st.Do(rep, http.MethodDelete, api+"/delivery-rules/"+r.(map[string]any)["id"].(string), e.admin, nil); a.Status != http.StatusNoContent {
				t.Fatalf("the rule's deletion: %d %s", a.Status, a.Body)
			}
		}
		for _, tag := range []string{"1.35", "1.36"} {
			e.st.WaitDelivered(t, rep, e.admin, testenv.DefaultProject+"/"+only, image, tag, false)
		}
		if a := e.st.Do(rep, http.MethodPost, api+"/delivery-requests", e.reader, map[string]any{"name": image, "version": "1.35"}); a.Status != http.StatusCreated {
			t.Fatalf("the ask: %d %s", a.Status, a.Body)
		}
		for _, path := range []string{list, list + "&cursor=" + url.QueryEscape(next)} {
			if a := e.st.Do(rep, http.MethodGet, path, e.reader, nil); a.Status != http.StatusNotFound {
				t.Errorf("the reader's GET %s: %d %.300s, want the 404 of a missing package", path, a.Status, a.Body)
			}
			if a := e.st.Do(rep, http.MethodGet, path, e.admin, nil); a.Status != http.StatusOK {
				t.Errorf("the decider's GET %s: %d %.300s", path, a.Status, a.Body)
			}
		}
	})
}
