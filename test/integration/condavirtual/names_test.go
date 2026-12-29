//go:build integration

package condavirtual

import (
	"bytes"
	"encoding/hex"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/test/condastub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// TestR_CONDA_017_ACallerWhoReadsSomeNamesIsServedThoseNamesOfEveryMember: a virtual repository serves a caller whose read of its members
// depends on the name what each member serves that caller directly (R-CONDA-017, R-CONDA-015, R-CONDA-010), on its own stack, whose remote
// member has stored nothing yet: the local member claims its two names before their upload, as the upload would, so that the shadowing check
// asks the remote member for no index (R-REPO-048).
//
//   - loner, who reads the local member whole and nothing of the remote member, is served the local member's names; the remote member takes
//     no part and asks its upstream nothing.
//   - narrow, who reads acme-hello and acme-other in both members: the classic index and the shard index list acme-hello from the local
//     member and acme-other from the remote member, which fetches its upstream's indexes for narrow (Q-CONDA-68); their shards come from
//     those members; acme-tool, which narrow may not read, is listed nowhere and its shard and file are 404. Each index
//     has a validator of its own, and a revalidation is 304 and asks the upstream nothing.
//
// Integration, area condavirtual, eight packages of 600 to 900 bytes, about two seconds with the stack's start.
func TestR_CONDA_017_ACallerWhoReadsSomeNamesIsServedThoseNamesOfEveryMember(t *testing.T) {
	e := newEnv(t, func(e *tenv) {
		for _, s := range []condatest.Spec{hello, tool} {
			e.st.Exec(`INSERT INTO namespace_claims (repo_id, pattern, source, scope) SELECT id, $2, 'manual', 'members' FROM repositories WHERE key = $1`,
				local, s.Name)
		}
	})
	e.stub.SetChannel(channel, condastub.Options{CDN: true}, upHello10, upHello11, upTool, upBin, upOther, upClaimed)
	up := e.stub.Channel(channel)
	for _, s := range []condatest.Spec{hello, tool} {
		if a := e.send(http.MethodPut, local, path(s), e.admin, condatest.Build(s)); a.Status != http.StatusCreated {
			t.Fatalf("the upload of %s: %d %.300s", path(s), a.Status, a.Body)
		}
	}
	own := shardIndex(t, e.get(local, "noarch/repodata_shards.msgpack.zst"))
	as := func(token, p string) testenv.Answer { return e.send(http.MethodGet, all, p, token, nil) }

	t.Run("a caller who reads nothing of the remote member gets nothing of it and makes it ask nothing", func(t *testing.T) {
		e := e.at(t)
		e.stub.Reset()
		if got, want := names(shardIndex(t, as(e.loner, "noarch/repodata_shards.msgpack.zst"))), []string{"acme-hello", "acme-tool"}; !slices.Equal(got, want) {
			t.Errorf("loner's noarch shard index lists %v, want %v", got, want)
		}
		if a := as(e.loner, up.ShardPath("noarch", "acme-other")); a.Status != http.StatusNotFound {
			t.Errorf("the remote's shard of acme-other for loner: %d, want 404", a.Status)
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("a caller who reads nothing of the remote member made it ask its upstream %d times", n)
		}
	})

	t.Run("a caller who reads some names is served those names of both members", func(t *testing.T) {
		e := e.at(t)
		e.stub.Reset()
		want := []string{condatest.FileName(hello), condatest.FileName(upOther)}
		slices.Sort(want)
		if got := classicFiles(t, as(e.narrow, "noarch/repodata.json")); !slices.Equal(got, want) {
			t.Errorf("narrow's noarch classic index lists %v, want %v", got, want)
		}
		ix := shardIndex(t, as(e.narrow, "noarch/repodata_shards.msgpack.zst"))
		if got := names(ix); !slices.Equal(got, narrowNames) {
			t.Errorf("narrow's noarch shard index lists %v, want %v", got, narrowNames)
		}
		if ix.Shards["acme-hello"] != own.Shards["acme-hello"] {
			t.Errorf("acme-hello's shard is not the local member's")
		}
		if h := ix.Shards["acme-other"]; hex.EncodeToString(h[:]) != up.Hashes["noarch/acme-other"] {
			t.Errorf("acme-other's shard is not the remote's")
		}
		for _, kind := range []string{condastub.KindShardIndex, condastub.KindRepodata} {
			if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Kind == kind && strings.Contains(en.Path, "/noarch/") }); n != 1 {
				t.Errorf("the remote asked its upstream's noarch %s %d times, want once", kind, n)
			}
		}
		for name, member := range map[string]string{"acme-hello": local, "acme-other": remote} {
			h := ix.Shards[name]
			a := as(e.narrow, "noarch/"+hex.EncodeToString(h[:])+".msgpack.zst")
			if a.Status != http.StatusOK || !strings.HasSuffix(a.Header.Get("Quader-Resolved-From"), "/"+member) {
				t.Errorf("%s's shard: %d from %q, want 200 from %s", name, a.Status, a.Header.Get("Quader-Resolved-From"), member)
			}
		}
		if a := as(e.narrow, path(hello)); a.Status != http.StatusOK || !bytes.Equal(a.Body, condatest.Build(hello)) {
			t.Errorf("acme-hello 1.0.0 for narrow: %d, want the local member's file", a.Status)
		}
		h := own.Shards["acme-tool"]
		for _, p := range []string{"noarch/" + hex.EncodeToString(h[:]) + ".msgpack.zst", path(tool)} {
			if a := as(e.narrow, p); a.Status != http.StatusNotFound {
				t.Errorf("%s of acme-tool, which narrow may not read: %d, want 404", p, a.Status)
			}
		}
		// The indexes are kept under narrow's read sets of the members: a revalidation is 304 and asks no upstream.
		e.stub.Reset()
		for _, name := range []string{"repodata_shards.msgpack.zst", "repodata.json", "repodata.json.zst"} {
			a := as(e.narrow, "noarch/"+name)
			etag := a.Header.Get("ETag")
			if a.Status != http.StatusOK || etag == "" || etag == e.get(all, "noarch/"+name).Header.Get("ETag") {
				t.Errorf("%s: %d with the ETag %q, want one that is not the whole index's", name, a.Status, etag)
			}
			if a := e.do(http.MethodGet, all, "noarch/"+name, e.narrow, nil, http.Header{"If-None-Match": {etag}}); a.Status != http.StatusNotModified {
				t.Errorf("%s revalidated: %d, want 304", name, a.Status)
			}
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the kept indexes asked the upstream %d times", n)
		}
	})
}
