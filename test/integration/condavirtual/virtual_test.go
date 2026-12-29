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
)

// The packages: what the stub's channel serves, and what the test publishes into the local member through the virtual repository.
var (
	upHello10 = condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	upHello11 = condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"}
	upTool    = condatest.Spec{Name: "acme-tool", Version: "2.0", Build: "h0_0", Subdir: "linux-64"}
	upBin     = condatest.Spec{Name: "acme-bin", Version: "1.0", Build: "h0_0", Subdir: "linux-64"}
	upOther   = condatest.Spec{Name: "acme-other", Version: "1.0", Build: "py_0", Noarch: "python"}
	upClaimed = condatest.Spec{Name: claimed, Version: "1.0", Build: "py_0", Noarch: "python"}
	upWin     = condatest.Spec{Name: "acme-win", Version: "1.0", Build: "h0_0", Subdir: "win-64"}

	// hello is the local member's acme-hello 1.0.0, other bytes than the stub's; tool its noarch acme-tool.
	hello     = condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python", Data: "the local acme-hello"}
	tool      = condatest.Spec{Name: "acme-tool", Version: "2.1", Build: "py_0", Noarch: "generic"}
	fresh     = condatest.Spec{Name: "acme-fresh", Version: "0.1", Build: "py_0", Noarch: "python"}
	shadowing = condatest.Spec{Name: "acme-other", Version: "2.0", Build: "py_0", Noarch: "python"}
)

// path is the path of a spec's package file.
func path(s condatest.Spec) string {
	sub := s.Subdir
	if sub == "" {
		sub = "noarch"
	}
	return sub + "/" + condatest.FileName(s)
}

// TestR_CONDA_017_AVirtualRepositoryTakesEachNameFromOneMember: one stack, a local member and a remote member of the stub, in steps that
// build on each other (R-CONDA-017, R-CONDA-019, R-CONDA-016).
//
//   - Before anybody read the remote member: dave's first upload of a name its upstream lists in another subdir than the upload's is
//     refused, the index of every subdir of the catalogue fetched for the check; a further first upload asks nothing, but for a subdir
//     outside the catalogue, once.
//   - Uploads through the virtual repository land in its deploy target, the local member: acme-hello, which the remote serves too, past
//     the shadowing check of a holder of manage, and a noarch acme-tool, of which the remote serves a linux-64 build (R-CONDA-019).
//   - The noarch shard index lists acme-hello with the local member's shard and not the remote's, the remote's acme-other, and not
//     acme-claimed, which the local member claims and does not hold; the linux-64 shard index lists acme-bin and not acme-tool, whose
//     noarch build in the local member keeps the remote's linux-64 build out (Q-CONDA-14).
//   - acme-hello's shard and file come from the local member, and the stub is not asked; the remote's acme-hello 1.1.0 and its shard
//     are 404; acme-other's shard and file come from the remote.
//   - The classic index lists the files of the same choice.
//   - dave, who may deploy and holds no manage: his first publish of acme-other through the virtual repository is refused, the remote
//     serves the name (R-REPO-048, R-CONDA-016); his first publish of a name no member serves is taken and listed by the next index.
//
// Integration, area condavirtual, thirteen packages of 600 to 900 bytes, about three seconds with the stack's start.
func TestR_CONDA_017_AVirtualRepositoryTakesEachNameFromOneMember(t *testing.T) {
	e := newEnv(t)
	e.stub.SetChannel(channel, condastub.Options{CDN: true}, upHello10, upHello11, upTool, upBin, upOther, upClaimed, upWin)
	up := e.stub.Channel(channel)

	t.Run("R-CONDA-016 R-REPO-048 a first upload is compared with the upstream's indexes of every platform", func(t *testing.T) {
		e := e.at(t)
		indexes := []string{"repodata_shards.msgpack.zst", "repodata.json.zst", "repodata.json"}
		for _, c := range []struct {
			what, subdir, name string
			status             int
			// asked are the requests for the three indexes of each subdir the upload makes the remote ask for.
			asked map[string][3]int
		}{
			{"a name the upstream lists in noarch, into a subdir it lacks", "linux-aarch64", upOther.Name, http.StatusForbidden, map[string][3]int{
				"noarch": {2, 0, 0}, "linux-64": {2, 0, 0}, "win-64": {2, 0, 0}, // a probe and a fetch
				"linux-aarch64": {1, 1, 1}, "linux-ppc64le": {1, 1, 1}, "osx-64": {1, 1, 1}, "osx-arm64": {1, 1, 1},
			}},
			{"a name the upstream lists for another platform", "osx-64", upWin.Name, http.StatusForbidden, nil},
			{"a name the upstream lists nowhere, into a subdir outside the catalogue", "freebsd-64", "acme-house", http.StatusCreated, map[string][3]int{
				"freebsd-64": {1, 1, 1},
			}},
			{"the next name into that subdir", "freebsd-64", "acme-house-tools", http.StatusCreated, nil},
		} {
			e.stub.Reset()
			s := condatest.Spec{Name: c.name, Version: "2.0", Build: "h1_0", Subdir: c.subdir}
			a := e.send(http.MethodPut, all, path(s), e.dave, condatest.Build(s))
			if a.Status != c.status || c.status == http.StatusForbidden && a.Code(t) != "shadows_remote_package" {
				t.Errorf("%s: %d %.300s, want %d", c.what, a.Status, a.Body, c.status)
			}
			total := 0
			for subdir, want := range c.asked {
				for i, file := range indexes {
					total += want[i]
					if n := e.stub.Counts().Requests(http.MethodGet, "/"+channel+"/"+subdir+"/"+file); n != want[i] {
						t.Errorf("%s: %d requests for %s/%s, want %d", c.what, n, subdir, file, want[i])
					}
				}
			}
			if n := e.stub.Counts().Total(); n != total {
				t.Errorf("%s: %d requests in all, want %d", c.what, n, total)
			}
		}
	})

	t.Run("R-CONDA-019 an upload through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		for _, s := range []condatest.Spec{hello, tool} {
			if a := e.send(http.MethodPut, all, path(s), e.admin, condatest.Build(s)); a.Status != http.StatusCreated {
				t.Fatalf("the upload of %s through the virtual repository: %d %.300s, want 201", path(s), a.Status, a.Body)
			}
			if n := e.items(local, path(s)); n != 1 {
				t.Errorf("the deploy target holds %d items of %s, want 1", n, path(s))
			}
			if n := e.items(all, path(s)); n != 0 {
				t.Errorf("the virtual repository holds %d items of its own, want none", n)
			}
		}
	})

	t.Run("the shard indexes list each name from the first member that holds it", func(t *testing.T) {
		e := e.at(t)
		ix := shardIndex(t, e.get(all, "noarch/repodata_shards.msgpack.zst"))
		if got, want := names(ix), []string{"acme-hello", "acme-other", "acme-tool"}; !slices.Equal(got, want) {
			t.Fatalf("the noarch shard index lists %v, want %v", got, want)
		}
		own := shardIndex(t, e.get(local, "noarch/repodata_shards.msgpack.zst"))
		if ix.Shards["acme-hello"] != own.Shards["acme-hello"] {
			t.Errorf("acme-hello's shard is not the local member's")
		}
		if h := ix.Shards["acme-other"]; hex.EncodeToString(h[:]) != up.Hashes["noarch/acme-other"] {
			t.Errorf("acme-other's shard is not the remote's")
		}
		if ix.Info.BaseURL != "" || ix.Info.ShardsBaseURL != "" {
			t.Errorf("the bases are %q and %q, want both empty", ix.Info.BaseURL, ix.Info.ShardsBaseURL)
		}
		lx := shardIndex(t, e.get(all, "linux-64/repodata_shards.msgpack.zst"))
		if got := names(lx); !slices.Equal(got, []string{"acme-bin"}) {
			t.Errorf("the linux-64 shard index lists %v, want [acme-bin]: the local noarch acme-tool keeps the remote's out", got)
		}
	})

	t.Run("a shard and a file come from the member the name is chosen from", func(t *testing.T) {
		e := e.at(t)
		e.stub.Reset()
		ix := shardIndex(t, e.get(all, "noarch/repodata_shards.msgpack.zst"))
		h := ix.Shards["acme-hello"]
		a := e.get(all, "noarch/"+hex.EncodeToString(h[:])+".msgpack.zst")
		if a.Status != http.StatusOK || !strings.HasSuffix(a.Header.Get("Quader-Resolved-From"), "/"+local) {
			t.Fatalf("acme-hello's shard: %d from %q %.200s, want 200 from the local member", a.Status, a.Header.Get("Quader-Resolved-From"), a.Body)
		}
		a = e.get(all, path(hello))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, condatest.Build(hello)) {
			t.Fatalf("acme-hello 1.0.0: %d %.200s, want the local member's file", a.Status, a.Body)
		}
		for _, p := range []string{
			path(upHello11), up.ShardPath("noarch", "acme-hello"), path(upClaimed), up.ShardPath("noarch", claimed),
			path(upTool),
		} {
			if a := e.get(all, p); a.Status != http.StatusNotFound {
				t.Errorf("%s: %d, want 404: the name is not taken from the remote", p, a.Status)
			}
		}
		if n := e.stub.Counts().Total(); n != 0 {
			t.Errorf("the stub was asked %d times for names the local member holds or claims", n)
		}
		a = e.get(all, up.ShardPath("noarch", "acme-other"))
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, up.Shards[up.ShardPath("noarch", "acme-other")]) ||
			!strings.HasSuffix(a.Header.Get("Quader-Resolved-From"), "/"+remote) {
			t.Errorf("acme-other's shard: %d from %q, want the remote's", a.Status, a.Header.Get("Quader-Resolved-From"))
		}
		if a := e.get(all, path(upOther)); a.Status != http.StatusOK || !bytes.Equal(a.Body, up.Files[path(upOther)]) {
			t.Errorf("acme-other 1.0: %d %.200s, want the remote's file", a.Status, a.Body)
		}
		if n := e.requests(condastub.KindFile, "/pkgs/"+path(upOther)); n != 1 {
			t.Errorf("acme-other's file was asked %d times, want once", n)
		}
	})

	t.Run("the classic index lists the files of the same choice", func(t *testing.T) {
		e := e.at(t)
		want := []string{condatest.FileName(hello), condatest.FileName(upOther), condatest.FileName(tool)}
		slices.Sort(want)
		if got := classicFiles(t, e.get(all, "noarch/repodata.json")); !slices.Equal(got, want) {
			t.Errorf("the noarch classic index lists %v, want %v", got, want)
		}
		if got := classicFiles(t, e.get(all, "linux-64/repodata.json")); !slices.Equal(got, []string{condatest.FileName(upBin)}) {
			t.Errorf("the linux-64 classic index lists %v, want [%s]", got, condatest.FileName(upBin))
		}
	})

	t.Run("R-CONDA-016 a deployer's first publish of a name the remote serves is refused, of a new name taken", func(t *testing.T) {
		e := e.at(t)
		a := e.send(http.MethodPut, all, path(shadowing), e.dave, condatest.Build(shadowing))
		if a.Status != http.StatusForbidden || a.Code(t) != "shadows_remote_package" {
			t.Fatalf("dave's first acme-other: %d %.300s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.items(local, path(shadowing)); n != 0 {
			t.Errorf("the refused upload was stored")
		}
		if a := e.send(http.MethodPut, all, path(fresh), e.dave, condatest.Build(fresh)); a.Status != http.StatusCreated {
			t.Fatalf("dave's first acme-fresh: %d %.300s, want 201", a.Status, a.Body)
		}
		ix := shardIndex(t, e.send(http.MethodGet, all, "noarch/repodata_shards.msgpack.zst", e.dave, nil))
		if _, ok := ix.Shards["acme-fresh"]; !ok {
			t.Errorf("the next shard index lists %v, without acme-fresh", names(ix))
		}
	})
}
