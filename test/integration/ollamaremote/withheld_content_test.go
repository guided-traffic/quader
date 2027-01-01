//go:build integration

package ollamaremote

import (
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/ollamastub"
)

// TestR_CUR_015_WhatOnlyAWaitingTagHoldsIsTheDecidersAlone: of a model the tag 135m is allowed and latest, which shares every file with it
// but its manifest, its config and its parameters, waits for a decision. The reader who asked sees 135m's files and none that only latest
// holds, in the listing and by path (remote-curation.md Q-CUR-283); the decider sees all, and the reader after the allow. The stub's model
// of about 1 KiB, one replica. About 4 s.
func TestR_CUR_015_WhatOnlyAWaitingTagHoldsIsTheDecidersAlone(t *testing.T) {
	e := newEnvWith(t, []string{"QUADER_JOBS_POLL_INTERVAL=200ms"})
	const waiting = "latest"
	e.remote("asked", e.registry(), map[string]any{"delivery": testenv.OnlyAllowed()})
	rhea := e.st.User("rhea")
	e.st.Policy("asked-readers", []string{"read"}, []string{"asked"}, rhea)
	reader := e.st.Token(rhea, scope.Default())
	key, api := project+"/asked", "/api/v1/projects/"+project+"/repositories/asked"
	e.st.MustPutDeliveryRule(e.r, e.admin, key, testenv.VersionRule(ollamastub.ModelSmol, ollamastub.TagSmol, "allow"))
	e.st.WaitDelivered(t, e.r, e.admin, key, ollamastub.ModelSmol, ollamastub.TagSmol, true)

	pulled := e.manifest(ollamastub.ModelSmol, ollamastub.TagSmol)
	if a := e.get("asked", manifestPath(ollamastub.ModelSmol, ollamastub.TagSmol)); a.Status != http.StatusOK {
		t.Fatalf("pull: %d %s", a.Status, a.Body)
	}
	for _, d := range append([]ollamastub.Descriptor{pulled.Config}, pulled.Layers...) {
		if a := e.get("asked", blobPath(ollamastub.ModelSmol, d.Digest)); a.Status != http.StatusOK {
			t.Fatalf("blob %s: %d", d.Digest, a.Status)
		}
	}
	// The upstream moves both tags to a new generation; the remote holds the allowed tag as it was pulled.
	if _, err := e.stub.MoveTag(ollamastub.ModelSmol, waiting); err != nil {
		t.Fatal(err)
	}
	files := func(tok string) []string {
		t.Helper()
		a := e.st.Do(e.r, http.MethodGet, api+"/children?recursive=true&folders=false&limit=200", tok, nil)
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
	before := files(reader)
	ask := e.st.Do(e.r, http.MethodPost, api+"/delivery-requests", reader, map[string]any{"name": ollamastub.ModelSmol, "version": waiting})
	if ask.Status != http.StatusCreated {
		t.Fatalf("the ask: %d %s", ask.Status, ask.Body)
	}
	id := ask.JSON(t)["id"].(string)
	testenv.WaitFor(t, "the examination done", 60*time.Second, func() bool {
		if e.st.Number(`SELECT count(*) FROM remote_download WHERE request_id = $1::uuid AND state = 'done'`, id) == 1 {
			return true
		}
		e.st.Exec(`UPDATE remote_download SET not_before = now() WHERE state = 'waiting'`)
		_ = e.st.Do(e.r, http.MethodPost, "/api/v1/system/tasks/remote-downloads-dispatch/run", e.admin, nil)
		return false
	})
	m := e.manifest(ollamastub.ModelSmol, waiting)
	all, own := files(e.admin), []string{}
	for _, p := range all {
		if !slices.Contains(before, p) {
			own = append(own, p)
		}
	}
	// The manifest, the config and the parameters.
	if len(before) == 0 || len(own) != 3 || !slices.Contains(own, ollamastub.ModelSmol+"/_manifests/"+m.Digest) {
		t.Fatalf("the waiting tag's own files: %v, beside %v", own, before)
	}
	hidden := func(when string) {
		t.Helper()
		if got := files(reader); !slices.Equal(got, before) {
			t.Errorf("the reader's listing %s:\n%s\nwant what it was before the ask:\n%s", when, strings.Join(got, "\n"), strings.Join(before, "\n"))
		}
	}
	hidden("while latest waits")
	// The waiting tag's stored document names another manifest: what it named before is held by no tag.
	held := e.st.Text(`SELECT encode(blob_sha256, 'hex') FROM remote_cache_entries WHERE path = $1`, ollamastub.ModelSmol+"/_tags/"+waiting)
	point := func(hex string) {
		e.st.Exec(`UPDATE remote_cache_entries SET blob_sha256 = decode($2, 'hex') WHERE path = $1`, ollamastub.ModelSmol+"/_tags/"+waiting, hex)
	}
	point(strings.TrimPrefix(pulled.Digest, "sha256:"))
	hidden("once latest names another manifest")
	for _, p := range own {
		for tok, want := range map[string]int{reader: http.StatusNotFound, e.admin: http.StatusOK} {
			if s := e.st.Do(e.r, http.MethodGet, api+"/items?path="+url.QueryEscape(p), tok, nil).Status; s != want {
				t.Errorf("the page of %s: %d, want %d", p, s, want)
			}
		}
	}
	point(held)
	if a := e.st.Do(e.r, http.MethodPost, api+"/delivery-requests/"+id+"/allow", e.admin, map[string]any{}); a.Status != http.StatusOK {
		t.Fatalf("the allow: %d %s", a.Status, a.Body)
	}
	e.st.WaitDelivered(t, e.r, e.admin, key, ollamastub.ModelSmol, waiting, true)
	testenv.WaitFor(t, "the allowed tag's files listed", 10*time.Second, func() bool { return slices.Equal(files(reader), all) })
}
