//go:build integration

package condaremote

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"io"
	"maps"
	"net/http"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/condastub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// The packages of the stub's channels.
var (
	hello10 = condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	hello11 = condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"}
	tool    = condatest.Spec{Name: "acme-tool", Version: "2.0", Build: "h0_0", Subdir: "linux-64"}
	badsh   = condatest.Spec{Name: "acme-badshard", Version: "1.0", Build: "py_0", Noarch: "python"}
	foreign = condatest.Spec{Name: "acme-foreign", Version: "1.0", Build: "py_0", Noarch: "python"}
	other   = condatest.Spec{Name: "acme-other", Version: "9.0", Build: "py_0", Noarch: "python"}
	tamper  = condatest.Spec{Name: "acme-tamper", Version: "1.0", Build: "py_0", Noarch: "python"}
	written = condatest.Spec{Name: "acme-written", Version: "1.0", Build: "py_0", Noarch: "Python"} // an upload of it is refused
	loose   = condatest.Spec{
		Name: "acme-unlisted", Version: "1.0", Build: "py_0", Noarch: "python", Paths: true,
		Files: map[string]string{"bin/.acme-unlisted-post-link.sh": "echo linked\n"},
	}
)

// file is the path of a spec's package file.
func file(s condatest.Spec) string {
	sub := s.Subdir
	if sub == "" {
		sub = "noarch"
	}
	return sub + "/" + condatest.FileName(s)
}

// shardIndex reads an answer as a shard index.
func shardIndex(t *testing.T, a testenv.Answer) repodata.ShardIndex {
	t.Helper()
	if a.Status != http.StatusOK {
		t.Fatalf("the shard index: %d %s", a.Status, snippet(a.Body))
	}
	ix, err := repodata.ReadShardIndex(t.Context(), a.Body, untrusted.DefaultLimits())
	if err != nil {
		t.Fatalf("the shard index does not read: %v", err)
	}
	return ix
}

// shardFiles are the file names a shard lists.
func shardFiles(t *testing.T, body []byte) []string {
	t.Helper()
	s, err := repodata.ReadShard(t.Context(), body, untrusted.DefaultLimits())
	if err != nil {
		t.Fatalf("the shard does not read: %v", err)
	}
	var out []string
	for _, r := range append(s.Packages, s.Conda...) {
		out = append(out, r.File)
	}
	slices.Sort(out)
	return out
}

// classicFiles are the file names a classic index lists.
func classicFiles(t *testing.T, a testenv.Answer) []string {
	t.Helper()
	var doc struct {
		Packages      map[string]json.RawMessage `json:"packages"`
		PackagesConda map[string]json.RawMessage `json:"packages.conda"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &doc) != nil {
		t.Fatalf("the classic index: %d %s", a.Status, snippet(a.Body))
	}
	var out []string
	for f := range doc.Packages {
		out = append(out, f)
	}
	for f := range doc.PackagesConda {
		out = append(out, f)
	}
	slices.Sort(out)
	return out
}

// plainDoc is an index as a client reads it: decompressed where its name ends in .zst.
func plainDoc(t *testing.T, name string, body []byte) []byte {
	t.Helper()
	if !strings.HasSuffix(name, ".zst") {
		return body
	}
	r, err := untrusted.NewZstdReaderMax(t.Context(), bytes.NewReader(body), 64<<20)
	if err != nil {
		t.Fatal(err)
	}
	out, err := io.ReadAll(r)
	if err != nil {
		t.Fatalf("%s does not decompress: %v", name, err)
	}
	return out
}

// Integration, area condaremote: one installation, eight remotes over the stub (a channel with shards and its bases on a CDN host, the same
// again under delivery rules and once unread, once for its counts, one without shards, one that refuses what it does not have, one without a .zst, one that names
// another channel) and a local channel for a copy, thirteen packages of 600 to 900 bytes (R-CONDA-012 to R-CONDA-015). The stub's counts show each document and shard asked
// once, a revalidation with the stored ETag, and nothing asked for a refused file; the items show what a refusal leaves unstored. A caller
// who may read one name gets that name's indexes and shards only (R-CONDA-015), and the shadowing check reads the stored indexes without
// asking the upstream (R-CONDA-016). The link scripts of a cached package are named at once and read by a job (R-CONDA-11570).
func TestR_CONDA_012_ARemoteServesAnUpstreamChannel(t *testing.T) {
	e := newEnv(t)
	e.stub.SetChannel("main", condastub.Options{
		CDN: true, BadShards: []string{badsh.Name}, Foreign: map[string]condatest.Spec{"noarch/" + foreign.Name: other},
		Tampered: []string{file(tamper)}, Unlisted: []string{file(loose)}, Terms: []byte(`{"name":"Acme terms"}`),
	}, hello10, hello11, tool, badsh, foreign, tamper, written, loose)
	e.stub.SetChannel("classic", condastub.Options{NoShards: true}, hello10, hello11)
	e.stub.SetChannel("forbids", condastub.Options{NoShards: true, NoZst: true, ForbidMissing: true}, hello10, hello11)
	e.stub.SetChannel("plain", condastub.Options{NoZst: true}, hello10)
	e.stub.SetChannel("related", condastub.Options{Relations: json.RawMessage(`{"base":"../conda-plain"}`)}, hello10)
	e.repo("conda-remote", "main", nil)
	e.repo("conda-classic", "classic", nil)
	e.repo("conda-forbids", "forbids", nil)
	e.repo("conda-plain", "plain", nil)
	e.repo("conda-related", "related", nil)
	e.repo("conda-rules", "main", nil)
	e.repo("conda-fresh", "main", nil)
	e.repo("conda-counted", "main", nil)
	e.st.Repository("conda-kept", "local", "conda", "")
	e.st.DeliveryRule("conda-rules", testenv.VersionRule(hello10.Name, hello10.Version, "block"))
	e.st.DeliveryRule("conda-rules", testenv.PackageRule(tool.Name, "block"))
	narrow, sameGrant := e.narrowed(hello10.Name, "conda-remote", "conda-fresh", "conda-related")
	nobody := e.st.Token(e.st.User("nobody"), scope.Default())
	e.start()
	up := e.stub.Channel("main")

	t.Run("the shard index of two clients is asked once and served with its bases empty", func(t *testing.T) {
		e := e.at(t)
		var wg sync.WaitGroup
		answers := make([]testenv.Answer, 2)
		for i := range answers {
			wg.Go(func() { answers[i] = e.get("conda-remote", "noarch/repodata_shards.msgpack.zst") })
		}
		wg.Wait()
		for _, a := range answers {
			ix := shardIndex(t, a)
			if ix.Info.BaseURL != "" || ix.Info.ShardsBaseURL != "" {
				t.Errorf("the bases are %q and %q, want both empty", ix.Info.BaseURL, ix.Info.ShardsBaseURL)
			}
			if hex.EncodeToString(sum(ix, hello10.Name)) != up.Hashes["noarch/"+hello10.Name] {
				t.Errorf("the index names another hash of %s than the upstream's", hello10.Name)
			}
		}
		if n := e.requests(condastub.KindShardIndex, "/main/noarch/repodata_shards.msgpack.zst"); n != 1 {
			t.Errorf("the upstream's shard index was asked %d times, want once", n)
		}
	})

	t.Run("a shard is fetched once from its shards base on the CDN host and kept", func(t *testing.T) {
		e := e.at(t)
		p := up.ShardPath("noarch", hello10.Name)
		for range 2 {
			a := e.get("conda-remote", p)
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, up.Shards[p]) {
				t.Fatalf("the shard: %d %s", a.Status, snippet(a.Body))
			}
			if !strings.Contains(a.Header.Get("Cache-Control"), "immutable") {
				t.Errorf("the shard's Cache-Control is %q, want immutable", a.Header.Get("Cache-Control"))
			}
		}
		if n := e.requests(condastub.KindShard, "/main/shards/"+p); n != 1 {
			t.Errorf("the shard was asked %d times on the CDN host, want once", n)
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return en.Kind == condastub.KindShard && stubkit.HostName(en.Host) == condastub.Host
		}); n != 0 {
			t.Errorf("the channel's own host was asked %d times for a shard", n)
		}
	})

	t.Run("a shard whose bytes miss their hash and one that lists another name are 502 and not stored", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct{ name, code string }{
			{badsh.Name, "upstream_integrity_mismatch"},
			{foreign.Name, "upstream_package_mismatch"},
		} {
			p := up.ShardPath("noarch", c.name)
			a := e.get("conda-remote", p)
			if a.Status != http.StatusBadGateway || a.Code(t) != c.code {
				t.Errorf("the shard of %s: %d %s, want 502 %s", c.name, a.Status, snippet(a.Body), c.code)
			}
			if n := e.stored("conda-remote", p); n != 0 {
				t.Errorf("the shard of %s was stored", c.name)
			}
		}
		if a := e.get("conda-remote", "noarch/"+strings.Repeat("0", 64)+".msgpack.zst"); a.Status != http.StatusNotFound {
			t.Errorf("a hash the index does not name: %d, want 404", a.Status)
		}
	})

	t.Run("a file is fetched once from its base, held to its record and recorded", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("conda-remote", file(hello11)); a.Status != http.StatusOK || !bytes.Equal(a.Body, up.Files[file(hello11)]) {
				t.Fatalf("the file: %d %s", a.Status, snippet(a.Body))
			}
		}
		if n := e.requests(condastub.KindFile, "/main/pkgs/"+file(hello11)); n != 1 {
			t.Errorf("the file was asked %d times on the CDN host, want once", n)
		}
		if n := e.st.Number(`SELECT count(*) FROM conda_records WHERE repo_id = $1 AND name = $2 AND version = $3`,
			e.repoID("conda-remote"), hello11.Name, hello11.Version); n != 1 {
			t.Errorf("%d records of the stored file, want 1", n)
		}
		a := e.get("conda-remote", file(tamper))
		if a.Status != http.StatusBadGateway || a.Code(t) != "upstream_integrity_mismatch" || e.stored("conda-remote", file(tamper)) != 0 {
			t.Errorf("a tampered file: %d %s, stored %d; want 502 upstream_integrity_mismatch and nothing stored", a.Status, snippet(a.Body),
				e.stored("conda-remote", file(tamper)))
		}
	})

	t.Run("a file no record names is stored and marked", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("conda-remote", file(loose)); a.Status != http.StatusOK {
			t.Fatalf("the unlisted file: %d %s", a.Status, snippet(a.Body))
		}
		if v := e.st.Text(`SELECT p.value FROM item_properties p JOIN items i ON i.id = p.item_id
			WHERE i.repo_id = $1 AND i.path = $2 AND p.key = 'conda.unverified'`, e.repoID("conda-remote"), file(loose)); v != "true" {
			t.Errorf("the unlisted file's mark is %q, want true", v)
		}
	})

	t.Run("R-CONDA-11570 the page of a cached package names its link scripts and shows their text", func(t *testing.T) {
		e := e.at(t)
		page := "/api/v1/packages/" + view.ID("conda", loose.Name) + "/versions/" + loose.Version
		runs, err := json.Marshal(e.st.Do(e.r, http.MethodGet, page, e.admin, nil).JSON(t)["runs"])
		if err != nil || string(runs) != `[{"kind":"link-scripts","names":["bin/.acme-unlisted-post-link.sh"]}]` {
			t.Errorf("the version runs %s, %v", runs, err)
		}
		testenv.WaitFor(t, "the text of the link script", 20*time.Second, func() bool {
			a := e.st.Do(e.r, http.MethodGet, page+"/scripts", e.admin, nil)
			return a.Status == http.StatusOK && strings.Contains(string(a.Body), `"text":"echo linked\n"`)
		})
	})

	t.Run("R_CONDA_001 a copy into a local channel keeps the mark and claims no name", func(t *testing.T) {
		e := e.at(t)
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/conda-remote/packages/"+loose.Name+"/versions/"+loose.Version+"/copy",
			e.admin, map[string]any{"target": project + "/conda-kept"})
		if a.Status != http.StatusOK {
			t.Fatalf("the copy: %d %s", a.Status, snippet(a.Body))
		}
		if got := classicFiles(t, e.get("conda-kept", strings.Split(file(loose), "/")[0]+"/repodata.json")); !slices.Equal(got, []string{condatest.FileName(loose)}) {
			t.Errorf("the local channel lists %v", got)
		}
		if n := e.st.Number(`SELECT count(*) FROM item_properties p JOIN items i ON i.id = p.item_id
			WHERE i.repo_id = $1 AND i.path = $2 AND p.key = 'conda.unverified' AND p.value = 'true'`, e.repoID("conda-kept"), file(loose)); n != 1 {
			t.Errorf("%d marks on the copied file, want 1", n)
		}
		if n := e.st.Number(`SELECT claims_version FROM repositories WHERE id = $1`, e.repoID("conda-kept")); n != 1 {
			t.Errorf("the copy of an upstream's version changed the target's claims: version %d, want a new repository's 1", n)
		}
	})

	t.Run("R_CONDA_001 a stored file an upload is refused for is not copied into a local channel", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("conda-remote", file(written)); a.Status != http.StatusOK {
			t.Fatalf("the remote's file: %d %s", a.Status, snippet(a.Body))
		}
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/conda-remote/packages/"+written.Name+"/versions/"+written.Version+"/copy",
			e.admin, map[string]any{"target": project + "/conda-kept"})
		if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"upload_would_be_refused"`) || e.stored("conda-kept", file(written)) != 0 {
			t.Errorf("the copy: %d %s, stored %d; want the version refused and nothing stored", a.Status, snippet(a.Body), e.stored("conda-kept", file(written)))
		}
	})

	t.Run("the classic index is fetched once as .zst and served in both forms", func(t *testing.T) {
		e := e.at(t)
		plain := e.get("conda-remote", "noarch/repodata.json")
		if got := classicFiles(t, plain); !slices.Contains(got, condatest.FileName(hello10)) {
			t.Errorf("the classic index lists %v", got)
		}
		zst := e.get("conda-remote", "noarch/repodata.json.zst")
		if zst.Status != http.StatusOK || !bytes.Equal(zst.Body, up.Docs["noarch/repodata.json.zst"]) {
			t.Errorf("the .zst: %d, %d bytes, want the upstream's %d", zst.Status, len(zst.Body), len(up.Docs["noarch/repodata.json.zst"]))
		}
		if n := e.requests(condastub.KindRepodata, "/main/noarch/repodata.json.zst"); n != 1 {
			t.Errorf("the .zst was asked %d times, want once", n)
		}
		if n := e.requests(condastub.KindRepodata, "/main/noarch/repodata.json"); n != 0 {
			t.Errorf("the plain document was asked %d times, want never", n)
		}
	})

	t.Run("a channel without a .zst is served its plain document, and its .zst is 404", func(t *testing.T) {
		e := e.at(t)
		if got := classicFiles(t, e.get("conda-plain", "noarch/repodata.json")); !slices.Equal(got, []string{condatest.FileName(hello10)}) {
			t.Errorf("the classic index lists %v", got)
		}
		if a := e.get("conda-plain", "noarch/repodata.json.zst"); a.Status != http.StatusNotFound {
			t.Errorf("the .zst: %d, want 404", a.Status)
		}
	})

	t.Run("R-CONDA-006 no index names another channel, whatever the upstream's info does", func(t *testing.T) {
		e := e.at(t)
		docs := e.stub.Channel("related").Docs
		for _, name := range []string{"noarch/repodata_shards.msgpack.zst", "noarch/repodata.json", "noarch/repodata.json.zst"} {
			upstream := plainDoc(t, name, docs[name])
			if !bytes.Contains(upstream, []byte("channel_relations")) {
				t.Fatalf("the upstream's %s names no relation", name)
			}
			a := e.get("conda-related", name)
			got := plainDoc(t, name, a.Body)
			if a.Status != http.StatusOK || bytes.Contains(got, []byte("channel_relations")) || !bytes.Contains(got, []byte(hello10.Name)) {
				t.Errorf("%s: %d %s", name, a.Status, snippet(got))
			}
			etag := a.Header.Get("ETag")
			if again := e.get("conda-related", name, "If-None-Match", etag); etag == "" || again.Status != http.StatusNotModified {
				t.Errorf("%s with its ETag %q: %d, want 304", name, etag, again.Status)
			}
			n := e.st.Do(e.r, http.MethodGet, "/api/conda/"+project+"/conda-related/"+name, narrow, nil)
			if got := plainDoc(t, name, n.Body); n.Status != http.StatusOK || bytes.Contains(got, []byte("channel_relations")) {
				t.Errorf("%s of a caller who may read one name: %d %s", name, n.Status, snippet(got))
			}
		}
	})

	t.Run("a channel without shards answers 404 for its shard index and holds a file to its classic record", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("conda-classic", "noarch/repodata_shards.msgpack.zst"); a.Status != http.StatusNotFound {
			t.Errorf("the shard index: %d, want 404", a.Status)
		}
		if a := e.get("conda-classic", "noarch/repodata_shards.msgpack.zst"); a.Status != http.StatusNotFound {
			t.Errorf("the shard index again: %d, want 404", a.Status)
		}
		if n := e.requests(condastub.KindShardIndex, "/classic/noarch/repodata_shards.msgpack.zst"); n != 1 {
			t.Errorf("the absent shard index was asked %d times, want once", n)
		}
		if a := e.get("conda-classic", file(hello10)); a.Status != http.StatusOK {
			t.Errorf("the file: %d %s", a.Status, snippet(a.Body))
		}
		if v := e.st.Text(`SELECT coalesce(max(p.value), '') FROM item_properties p JOIN items i ON i.id = p.item_id
			WHERE i.repo_id = $1 AND i.path = $2 AND p.key = 'conda.unverified'`, e.repoID("conda-classic"), file(hello10)); v != "" {
			t.Errorf("a file its classic record names is marked unverified")
		}
	})

	t.Run("a channel that answers 403 for the indexes it does not have is read from the one it has", func(t *testing.T) {
		e := e.at(t)
		for _, f := range []string{file(hello10), file(hello11)} {
			if a := e.get("conda-forbids", f); a.Status != http.StatusOK {
				t.Fatalf("%s: %d %s", f, a.Status, snippet(a.Body))
			}
		}
		for _, ix := range []string{conda.FileShardIndex, conda.FileRepodataZst} {
			if a := e.get("conda-forbids", "noarch/"+ix); a.Status != http.StatusNotFound {
				t.Errorf("a client's %s: %d %s, want 404", ix, a.Status, snippet(a.Body))
			}
		}
		for kind, suffix := range map[string]string{
			condastub.KindShardIndex: "forbids/noarch/" + conda.FileShardIndex, condastub.KindRepodata: "forbids/noarch/" + conda.FileRepodataZst,
		} {
			if n := e.requests(kind, suffix); n != 1 {
				t.Errorf("the refused %s was asked for %d times, want once", suffix, n)
			}
		}
		if a := e.get("conda-forbids", file(other)); a.Status != http.StatusBadGateway {
			t.Errorf("a file the channel refuses: %d %s, want 502", a.Status, snippet(a.Body))
		}
	})

	t.Run("R_CONDA_016 a search beside refused platforms asks once for the stale index the remote stored and renews nothing", func(t *testing.T) {
		e := e.at(t)
		e.expire("conda-forbids")
		e.stub.Reset()
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/conda-forbids/upstream/search?q="+hello10.Name, e.admin, nil)
		if a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"`+hello10.Name+`"`) {
			t.Errorf("the search: %d %s", a.Status, snippet(a.Body))
		}
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return strings.HasSuffix(en.Path, "/noarch/"+conda.FileRepodata) && en.Statuses["304"] == en.Count
		}); n != 1 {
			t.Errorf("the stored index was asked for with its ETag %d times, want once: %+v", n, e.stub.Counts().Entries)
		}
		if n := e.st.Number(`SELECT count(*) FROM remote_cache_entries WHERE repo_id = $1 AND kind = 'metadata' AND expires_at > now()
			AND path = $2`, e.repoID("conda-forbids"), "noarch/"+conda.FileRepodata); n != 0 {
			t.Error("the search renewed the stored index")
		}
		refused := func() int {
			return e.stub.Counts().Sum(func(en stubkit.Entry) bool { return en.Statuses["403"] > 0 && !strings.Contains(en.Path, "/noarch/") })
		}
		if n := refused(); n == 0 {
			t.Fatalf("the search asked for no refused platform: %+v", e.stub.Counts().Entries)
		}
		// Another word, so that the catalogue's page does not answer: the platforms are noted.
		e.stub.Reset()
		a = e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/conda-forbids/upstream/search?q="+hello10.Name[:3], e.admin, nil)
		if n := refused(); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"`+hello10.Name+`"`) || n != 0 {
			t.Errorf("a second search: %d %s, %d requests for refused platforms: %+v", a.Status, snippet(a.Body), n, e.stub.Counts().Entries)
		}
	})

	t.Run("a stale shard index is revalidated with its ETag", func(t *testing.T) {
		e := e.at(t)
		e.expire("conda-remote")
		e.stub.Reset()
		shardIndex(t, e.get("conda-remote", "noarch/repodata_shards.msgpack.zst"))
		got := e.stub.Counts()
		if n := got.Sum(func(en stubkit.Entry) bool { return en.Kind == condastub.KindShardIndex && en.Statuses["304"] == 1 }); n != 1 {
			t.Errorf("the revalidation was answered 304 %d times, want once: %+v", n, got.Entries)
		}
	})

	t.Run("terms.json is the upstream's", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("conda-remote", "terms.json"); a.Status != http.StatusOK || string(a.Body) != `{"name":"Acme terms"}` {
			t.Errorf("terms.json: %d %s", a.Status, snippet(a.Body))
		}
		if a := e.get("conda-plain", "terms.json"); a.Status != http.StatusNotFound {
			t.Errorf("terms.json of a channel without: %d, want 404", a.Status)
		}
	})

	t.Run("the purge of a restore empties a remote's cache, and the next request fetches again", func(t *testing.T) {
		e := e.at(t)
		purgeAndRefetch(t, e, "conda-classic", "classic", file(hello10))
	})

	t.Run("R-CONDA-015 the rules filter the shard index, the shards, the classic index and the files", func(t *testing.T) {
		e := e.at(t)
		ix := shardIndex(t, e.get("conda-rules", "noarch/repodata_shards.msgpack.zst"))
		filtered := hex.EncodeToString(sum(ix, hello10.Name))
		if filtered == up.Hashes["noarch/"+hello10.Name] || filtered == strings.Repeat("0", 64) {
			t.Fatalf("the index names %s by the upstream's hash or not at all", hello10.Name)
		}
		a := e.get("conda-rules", "noarch/"+filtered+".msgpack.zst")
		if a.Status != http.StatusOK || !slices.Equal(shardFiles(t, a.Body), []string{condatest.FileName(hello11)}) {
			t.Errorf("the filtered shard: %d, lists %v", a.Status, shardFiles(t, a.Body))
		}
		if a := e.get("conda-rules", up.ShardPath("noarch", hello10.Name)); a.Status != http.StatusNotFound {
			t.Errorf("the upstream's shard of a filtered name: %d, want 404", a.Status)
		}
		lx := shardIndex(t, e.get("conda-rules", "linux-64/repodata_shards.msgpack.zst"))
		if _, ok := lx.Shards[tool.Name]; ok {
			t.Errorf("the index lists %s, which a rule refuses whole", tool.Name)
		}
		if a := e.get("conda-rules", up.ShardPath("linux-64", tool.Name)); a.Status != http.StatusForbidden {
			t.Errorf("the shard of a name refused whole: %d, want 403", a.Status)
		}
		if got := classicFiles(t, e.get("conda-rules", "noarch/repodata.json")); slices.Contains(got, condatest.FileName(hello10)) ||
			!slices.Contains(got, condatest.FileName(hello11)) {
			t.Errorf("the classic index under the rules lists %v", got)
		}
		e.stub.Reset()
		if a := e.get("conda-rules", file(hello10)); a.Status != http.StatusForbidden || a.Code(t) != "not_allowed_in_repository" {
			t.Errorf("the refused file: %d %s", a.Status, snippet(a.Body))
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the refused file asked the upstream %d times", n)
		}
	})

	t.Run("R-CONDA-015 a caller who may read one name gets that name's indexes and shards and no other", func(t *testing.T) {
		e := e.at(t)
		as := func(p string) testenv.Answer {
			return e.st.Do(e.r, http.MethodGet, "/api/conda/"+project+"/conda-remote/"+p, narrow, nil)
		}
		// The administrator's reads store the indexes and the shard first, so that its classic index below is the whole channel's.
		for _, p := range []string{"noarch/repodata_shards.msgpack.zst", "noarch/repodata.json", up.ShardPath("noarch", hello10.Name)} {
			if a := e.get("conda-remote", p); a.Status != http.StatusOK {
				t.Fatalf("the administrator's %s: %d", p, a.Status)
			}
		}
		ix := shardIndex(t, as("noarch/repodata_shards.msgpack.zst"))
		if names := slices.Sorted(maps.Keys(ix.Shards)); !slices.Equal(names, []string{hello10.Name}) {
			t.Errorf("the caller's shard index lists %v, want only %s", names, hello10.Name)
		}
		if a := as(up.ShardPath("noarch", hello10.Name)); a.Status != http.StatusOK {
			t.Errorf("the shard of the name the caller reads: %d", a.Status)
		}
		if a := as(up.ShardPath("noarch", tamper.Name)); a.Status != http.StatusNotFound {
			t.Errorf("the shard of a name the caller may not read: %d, want 404", a.Status)
		}
		want := []string{condatest.FileName(hello10), condatest.FileName(hello11)}
		if a := as("noarch/repodata.json"); !slices.Equal(classicFiles(t, a), want) {
			t.Errorf("the caller's classic index lists %v, want %v", classicFiles(t, a), want)
		}
		// The filtered index is kept under the caller's read set: a revalidation is 304, and another user of the grant has its validator.
		e.stub.Reset()
		for _, name := range []string{"repodata_shards.msgpack.zst", "repodata.json", "repodata.json.zst"} {
			p := "/api/conda/" + project + "/conda-remote/noarch/" + name
			a := e.st.Do(e.r, http.MethodGet, p, narrow, nil)
			etag := a.Header.Get("ETag")
			if a.Status != http.StatusOK || etag == "" || etag == e.get("conda-remote", "noarch/"+name).Header.Get("ETag") {
				t.Errorf("%s: %d with the ETag %q, want one that is not the whole index's", name, a.Status, etag)
			}
			if a := e.st.Do(e.r, http.MethodGet, p, narrow, nil, "If-None-Match", etag); a.Status != http.StatusNotModified {
				t.Errorf("%s revalidated: %d, want 304", name, a.Status)
			}
			if b := e.st.Do(e.r, http.MethodGet, p, sameGrant, nil); b.Header.Get("ETag") != etag || !bytes.Equal(a.Body, b.Body) {
				t.Errorf("%s: another user of the same grant got the ETag %q, want %q and the same index", name, b.Header.Get("ETag"), etag)
			}
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the callers' indexes asked the upstream %d times", n)
		}
		if got := classicFiles(t, e.get("conda-remote", "noarch/repodata.json")); len(got) <= len(want) {
			t.Errorf("the administrator's classic index lists %v, the whole channel", got)
		}
	})

	t.Run("R-CONDA-015 a caller who may read one name makes an empty remote fetch the indexes and the shard, one who reads none nothing", func(t *testing.T) {
		e := e.at(t)
		as := func(token, p string) testenv.Answer {
			return e.st.Do(e.r, http.MethodGet, "/api/conda/"+project+"/conda-fresh/"+p, token, nil)
		}
		paths := []string{"noarch/repodata_shards.msgpack.zst", "noarch/repodata.json", up.ShardPath("noarch", hello10.Name)}
		e.stub.Reset()
		// A caller with no read of any name is refused before the engine (R-AUTHZ-008): 404, as for a path the remote does not hold.
		for _, p := range paths {
			if a := as(nobody, p); a.Status != http.StatusNotFound {
				t.Errorf("%s for a caller who reads no name: %d, want 404", p, a.Status)
			}
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Fatalf("a caller who reads no name made the remote ask its upstream %d times", n)
		}
		// The populate check of a document of every name is decided anywhere in the repository for this caller (Q-CONDA-68).
		ix := shardIndex(t, as(narrow, paths[0]))
		if names := slices.Sorted(maps.Keys(ix.Shards)); !slices.Equal(names, []string{hello10.Name}) {
			t.Errorf("the caller's shard index lists %v, want only %s", names, hello10.Name)
		}
		want := []string{condatest.FileName(hello10), condatest.FileName(hello11)}
		if a := as(narrow, paths[1]); !slices.Equal(classicFiles(t, a), want) {
			t.Errorf("the caller's classic index lists %v, want %v", classicFiles(t, a), want)
		}
		if a := as(narrow, paths[2]); a.Status != http.StatusOK || !slices.Equal(shardFiles(t, a.Body), want) {
			t.Errorf("the shard of the name the caller reads: %d", a.Status)
		}
		if a := as(narrow, up.ShardPath("noarch", tamper.Name)); a.Status != http.StatusNotFound {
			t.Errorf("the shard of a name the caller may not read: %d, want 404", a.Status)
		}
		for kind, p := range map[string]string{
			condastub.KindShardIndex: "/main/" + paths[0], condastub.KindRepodata: "/main/noarch/" + conda.FileRepodataZst,
			condastub.KindShard: "/main/shards/" + paths[2],
		} {
			if n := e.requests(kind, p); n != 1 {
				t.Errorf("the upstream's %s was asked %d times, want once", p, n)
			}
		}
		if n := e.stored("conda-fresh", paths[2]); n != 1 {
			t.Errorf("the remote stores the shard %d times, want once", n)
		}
	})

	t.Run("R-CONDA-016 the shadowing check reads the names of the indexes a remote stores and asks the upstream nothing", func(t *testing.T) {
		e := e.at(t)
		ns := formats.RemoteCapabilities(conda.ID).Names
		if ns == nil {
			t.Fatal("conda declares no NameServer")
		}
		e.get("conda-remote", "noarch/repodata_shards.msgpack.zst")
		e.stub.Reset()
		ref := formats.RepoRef{ID: e.repoID("conda-remote"), Class: formats.Remote, Format: conda.ID}
		for name, want := range map[string]bool{hello10.Name: true, tamper.Name: true, "acme-nowhere": false} {
			served, known, err := formattest.NameFacts(ns.ServesName(t.Context(), e.r.App.FormatHost(), formats.NameQuery{Remote: ref, Name: name}))
			if err != nil || !known || served != want {
				t.Errorf("%s: served %v known %v err %v, want served %v", name, served, known, err, want)
			}
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the check asked the upstream %d times", n)
		}
	})

	t.Run("R-STOR-015 the first GET of a file is one download, of that file, and its shard is stored and counted for nobody", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("conda-counted", file(hello11)); a.Status != http.StatusOK || !bytes.Equal(a.Body, up.Files[file(hello11)]) {
			t.Fatalf("the file: %d %s", a.Status, snippet(a.Body))
		}
		// A replica writes its events in the order it recorded them and its counts together: with the file's there, all are.
		paths := map[string]string{
			"recorded": `SELECT coalesce(string_agg(path, ' '), '') FROM audit_event WHERE action = 'artifact.downloaded' AND repository = 'it/' || $1`,
			"counted": `SELECT coalesce(string_agg(i.path, ' '), '') FROM item_download_stats s JOIN items i ON i.id = s.item_id
				JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND s.downloads > 0`,
		}
		for what, q := range paths {
			testenv.WaitFor(t, "the file to be "+what, 10*time.Second, func() bool { return strings.Contains(e.st.Text(q, "conda-counted"), file(hello11)) })
			if got := e.st.Text(q, "conda-counted"); got != file(hello11) {
				t.Errorf("%s: %q, want %q alone", what, got, file(hello11))
			}
		}
		if p := up.ShardPath("noarch", hello11.Name); e.stored("conda-counted", p) != 1 {
			t.Errorf("the shard %s the gate read is not stored", p)
		}
	})

	t.Run("R-REPO-048 another upstream address drops the stored indexes with the update", func(t *testing.T) {
		e := e.at(t)
		shardIndex(t, e.get("conda-fresh", "noarch/repodata_shards.msgpack.zst"))
		e.st.NamesAfterMove(e.r, e.admin, "conda-fresh", formats.NameQuery{
			Remote: formats.RepoRef{ID: e.repoID("conda-fresh"), Format: conda.ID}, Name: hello10.Name, Path: file(hello10),
		}, testenv.NameServed, func() testenv.Answer { return e.get("conda-fresh", file(tool)) })
	})
}

// narrowed is the tokens of two users who may read only the names of the repositories that match include, by one grant (R-AUTHZ-005).
func (e *tenv) narrowed(include string, repos ...string) (one, other string) {
	e.t.Helper()
	a, b := e.st.User("narrow"), e.st.User("narrow-too")
	e.st.Policy("narrow", []string{"read"}, repos, a, b)
	e.st.Exec(`INSERT INTO authz_policy_pattern (policy_id, dimension, mode, pattern)
		SELECT id, 'package', 'include', $1 FROM authz_policy WHERE name = 'narrow'`, include)
	return e.st.Token(a, scope.Default()), e.st.Token(b, scope.Default())
}

// sum is a name's hash in an index, zeroes when it lists none.
func sum(ix repodata.ShardIndex, name string) []byte {
	h := ix.Shards[name]
	return h[:]
}
