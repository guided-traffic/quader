//go:build integration

package condalocal

import (
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// classic is what a test reads of a classic index.
type classic struct {
	Info     struct{ Subdir string }
	Packages map[string]struct {
		Name, SHA256 string
	}
	Conda map[string]struct {
		Name, Version, SHA256 string
		RunExports            json.RawMessage `json:"run_exports"`
	} `json:"packages.conda"`
}

func readClassic(t *testing.T, body []byte) classic {
	t.Helper()
	var c classic
	if err := json.Unmarshal(body, &c); err != nil {
		t.Fatalf("the classic index does not read: %v: %s", err, body)
	}
	return c
}

// shards reads a shard index's names and hashes.
func shards(t *testing.T, body []byte) map[string]string {
	t.Helper()
	ix, err := repodata.ReadShardIndex(t.Context(), body, untrusted.DefaultLimits())
	if err != nil {
		t.Fatalf("the shard index does not read: %v", err)
	}
	out := map[string]string{}
	for n, h := range ix.Shards {
		out[n] = hex.EncodeToString(h[:])
	}
	return out
}

// TestR_CONDA_002_R_CONDA_008_To_R_CONDA_011_AChannelOfOneRepository: the routes of an empty channel and the refusals of the dispatcher;
// a publish by PUT and through /files/ with Basic credentials, listed by the next index at once; the same bytes 200, other bytes 409
// conda_file_exists, a file in the wrong subdir 400 conda_invalid_package with nothing stored; Basic and Bearer read the private channel
// and the anonymous caller is challenged; a shard's name is its SHA-256 and the index revalidates with 304; a name's old shard stays
// served after the name changed; a caller who reads acme-* sees that name and not the other; a delete drops the file from the indexes and
// the restore brings it back (R-CONDA-002, R-CONDA-006 to R-CONDA-011, R-CONDA-020). One installation, about forty requests of
// packages below 1 KB.
func TestR_CONDA_002_R_CONDA_008_To_R_CONDA_011_AChannelOfOneRepository(t *testing.T) {
	e := newEnv(t)
	hello := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "python"}
	hello2 := condatest.Spec{Name: "acme-hello", Version: "1.1.0", Build: "py_0", Noarch: "python"}
	tool := condatest.Spec{Name: "acme-tool", Version: "2.0", Build: "h0_0", Subdir: "linux-64"}
	other := condatest.Spec{Name: "zlib-extra", Version: "1.3.1", Build: "h0_0", Noarch: "generic"}
	helloPath := "noarch/" + condatest.FileName(hello)

	t.Run("an empty channel and the paths that are no route", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.tokC, "noarch/repodata.json")
		status(t, a, http.StatusOK, "")
		if c := readClassic(t, a.Body); c.Info.Subdir != "noarch" || len(c.Packages)+len(c.Conda) != 0 || a.Header.Get("Content-Type") != "application/json" {
			t.Fatalf("the empty noarch index: %s %s", a.Header.Get("Content-Type"), a.Body)
		}
		status(t, e.get(e.tokC, "noarch/repodata_shards.msgpack.zst"), http.StatusOK, "")
		status(t, e.get(e.tokC, "linux-64/repodata.json"), http.StatusNotFound, "")
		status(t, e.get(e.tokC, "linux-64/repodata_shards.msgpack.zst"), http.StatusNotFound, "")
		for _, p := range []string{"noarch/current_repodata.json", "noarch/repodata.jlap", "noarch/repodata.json.bz2", "t/abc/noarch/repodata.json"} {
			status(t, e.get(e.tokC, p), http.StatusNotFound, "")
		}
		status(t, e.put(e.tokA, "noarch/x.json", []byte("{}")), http.StatusNotFound, "")
		a = e.send(http.MethodDelete, base+helloPath, e.tokA, false, nil)
		if a.Status != http.StatusMethodNotAllowed || a.Header.Get("Allow") != "GET, HEAD, PUT" {
			t.Fatalf("DELETE of a file: %d, Allow %q", a.Status, a.Header.Get("Allow"))
		}
		a = e.get("", "noarch/repodata.json")
		if a.Status != http.StatusUnauthorized || a.Header.Get("WWW-Authenticate") == "" {
			t.Fatalf("the anonymous read: %d, challenge %q", a.Status, a.Header.Get("WWW-Authenticate"))
		}
	})

	t.Run("a publish is listed by the next index at once", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put("", helloPath, condatest.Build(hello)), http.StatusUnauthorized, "")
		status(t, e.put(e.tokC, helloPath, condatest.Build(hello)), http.StatusForbidden, "")
		a := e.put(e.tokA, helloPath, condatest.Build(hello))
		status(t, a, http.StatusCreated, "")
		if len(a.Body) != 0 {
			t.Fatalf("the publish answered a body: %s", a.Body)
		}
		c := readClassic(t, e.get(e.tokC, "noarch/repodata.json").Body)
		rec, ok := c.Conda[condatest.FileName(hello)]
		sum := sha256.Sum256(condatest.Build(hello))
		if !ok || rec.Name != "acme-hello" || rec.SHA256 != hex.EncodeToString(sum[:]) || rec.RunExports != nil {
			t.Fatalf("the index lists %+v", c.Conda)
		}
		props := e.st.Text(`SELECT string_agg(p.key || '=' || p.value, ',' ORDER BY p.key) FROM item_properties p JOIN items i ON i.id = p.item_id
			JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, helloPath)
		if props != "conda.build=py_0,conda.buildNumber=0,conda.license=MIT,conda.name=acme-hello,conda.noarch=python,conda.subdir=noarch,conda.version=1.0.0" {
			t.Fatalf("the properties are %s", props)
		}
		a = e.send(http.MethodPut, files+"linux-64/"+condatest.FileName(tool), e.tokA, false, condatest.Build(tool))
		status(t, a, http.StatusCreated, "")
		a = e.get(e.tokC, "linux-64/repodata.json.zst")
		if a.Status != http.StatusOK || a.Header.Get("Content-Type") != "application/zstd" {
			t.Fatalf("the compressed index: %d %s", a.Status, a.Header.Get("Content-Type"))
		}
		dec, _ := zstd.NewReader(nil)
		plain, err := dec.DecodeAll(a.Body, nil)
		dec.Close()
		if err != nil || len(readClassic(t, plain).Conda) != 1 {
			t.Fatalf("the compressed index: %v %s", err, plain)
		}
	})

	t.Run("a file is published once", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, helloPath, condatest.Build(hello)), http.StatusOK, "")
		changed := hello
		changed.Data = "other bytes\n"
		status(t, e.put(e.tokA, helloPath, condatest.Build(changed)), http.StatusConflict, "conda_file_exists")
		wrong := "linux-64/" + condatest.FileName(hello)
		status(t, e.put(e.tokA, wrong, condatest.Build(hello)), http.StatusBadRequest, "conda_invalid_package")
		if n := e.st.Number(`SELECT count(*) FROM items i JOIN repositories r ON r.id = i.repo_id WHERE r.key = $1 AND i.path = $2`, repo, wrong); n != 0 {
			t.Fatalf("a refused file left %d items", n)
		}
	})

	var oldShard string
	t.Run("Basic and Bearer read the shards; the index revalidates", func(t *testing.T) {
		e := e.at(t)
		a := e.get(e.tokC, "noarch/repodata_shards.msgpack.zst")
		status(t, a, http.StatusOK, "")
		oldShard = shards(t, a.Body)["acme-hello"]
		if oldShard == "" {
			t.Fatalf("the shard index lists no acme-hello")
		}
		a304 := e.get(e.tokC, "noarch/repodata_shards.msgpack.zst", "If-None-Match", a.Header.Get("ETag"))
		status(t, a304, http.StatusNotModified, "")
		s := e.send(http.MethodGet, base+"noarch/"+oldShard+".msgpack.zst", e.tokC, true, nil)
		sum := sha256.Sum256(s.Body)
		if s.Status != http.StatusOK || hex.EncodeToString(sum[:]) != oldShard || s.Header.Get("ETag") != `"`+oldShard+`"` {
			t.Fatalf("the shard by Bearer: %d, ETag %q", s.Status, s.Header.Get("ETag"))
		}
	})

	t.Run("a name's old shard stays served after the name changed", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, "noarch/"+condatest.FileName(hello2), condatest.Build(hello2)), http.StatusCreated, "")
		now := shards(t, e.get(e.tokC, "noarch/repodata_shards.msgpack.zst").Body)["acme-hello"]
		if now == "" || now == oldShard {
			t.Fatalf("the shard of acme-hello is %q after a second version, %q before", now, oldShard)
		}
		status(t, e.get(e.tokC, "noarch/"+oldShard+".msgpack.zst"), http.StatusOK, "")
	})

	t.Run("a caller who reads one name of two sees one", func(t *testing.T) {
		e := e.at(t)
		before := e.get(e.tokD, "noarch/repodata_shards.msgpack.zst")
		status(t, e.put(e.tokA, "noarch/"+condatest.FileName(other), condatest.Build(other)), http.StatusCreated, "")
		// dave's index is named and dated by what it lists, the date being that of the current shard of the one name.
		same := e.get(e.tokD, "noarch/repodata_shards.msgpack.zst", "If-None-Match", before.Header.Get("ETag"))
		status(t, same, http.StatusNotModified, "")
		written := e.st.Text(`SELECT to_char(s.written_at AT TIME ZONE 'UTC', 'YYYY-MM-DD"T"HH24:MI:SS"Z"') FROM conda_shards s JOIN repositories r ON r.id = s.repo_id
			WHERE r.key = $1 AND s.subdir = 'noarch' AND s.name = 'acme-hello' AND s.replaced_at IS NULL`, repo)
		if at, err := http.ParseTime(same.Header.Get("Last-Modified")); err != nil || at.Format(time.RFC3339) != written {
			t.Fatalf("dave's index is of %q, the shard of its name of %s", same.Header.Get("Last-Modified"), written)
		}
		names := shards(t, e.get(e.tokC, "noarch/repodata_shards.msgpack.zst").Body)
		if len(names) != 2 {
			t.Fatalf("carol sees %v", names)
		}
		mine := shards(t, e.get(e.tokD, "noarch/repodata_shards.msgpack.zst").Body)
		if len(mine) != 1 || mine["acme-hello"] == "" {
			t.Fatalf("dave sees %v", mine)
		}
		c := readClassic(t, e.get(e.tokD, "noarch/repodata.json").Body)
		if _, ok := c.Conda[condatest.FileName(other)]; ok || len(c.Conda) != 2 {
			t.Fatalf("dave's classic index lists %v", c.Conda)
		}
		status(t, e.get(e.tokD, "noarch/"+names["zlib-extra"]+".msgpack.zst"), http.StatusNotFound, "")
		status(t, e.get(e.tokD, "noarch/"+names["acme-hello"]+".msgpack.zst"), http.StatusOK, "")
	})

	items := "/api/v1/projects/" + project + "/repositories/" + repo + "/items?path="

	t.Run("a delete drops the file from the indexes, the restore brings it back", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(helloPath), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		if _, ok := readClassic(t, e.get(e.tokC, "noarch/repodata.json").Body).Conda[condatest.FileName(hello)]; ok {
			t.Fatal("the index still lists the deleted file")
		}
		if n := e.records("c.state = 'trashed'"); n != 1 {
			t.Fatalf("%d trashed records", n)
		}
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK ||
			!strings.Contains(string(a.Body), `"restored":1`) {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		if _, ok := readClassic(t, e.get(e.tokC, "noarch/repodata.json").Body).Conda[condatest.FileName(hello)]; !ok {
			t.Fatal("the index does not list the restored file")
		}
	})

	t.Run("R_CONDA_023_AVersionIsReadForItsViewItsRuntimeAndItsDependencies", func(t *testing.T) {
		e := e.at(t)
		for py, spec := range map[string]string{"310": ">=3.10,<3.11.0a0", "311": ">=3.11,<3.12.0a0"} {
			lib := condatest.Spec{
				Name: "acme-lib", Version: "2.0", Build: "py" + py + "_0", Subdir: "linux-64",
				Depends: []string{"python " + spec, "zlib-extra 1.3.*", "__glibc >=2.17"},
			}
			status(t, e.put(e.tokA, "linux-64/"+condatest.FileName(lib), condatest.Build(lib)), http.StatusCreated, "")
		}
		of := `FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = $1 AND p.name = 'acme-lib' AND pv.version = '2.0'`
		if got := e.st.Text(`SELECT string_agg(pr.declared, ' | ' ORDER BY pr.declared) FROM package_runtimes pr WHERE pr.version_id = (SELECT pv.id `+of+`)`, repo); got != ">=3.10,<3.11.0a0 | >=3.11,<3.12.0a0" {
			t.Fatalf("the runtimes of acme-lib 2.0: %q", got)
		}
		if got := e.st.Text(`SELECT string_agg(pd.name || ' ' || pd.range, ' | ' ORDER BY pd.name, pd.range) FROM package_dependencies pd WHERE pd.version_id = (SELECT pv.id `+of+`)`, repo); !strings.Contains(got, "zlib-extra 1.3.*") || strings.Contains(got, "__glibc") {
			t.Fatalf("the dependencies of acme-lib 2.0: %q", got)
		}
		v := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("conda", "acme-lib")+"/versions/2.0", e.tokC, nil)
		if v.Status != http.StatusOK || !strings.Contains(string(v.Body), `"path":"linux-64/acme-lib-2.0-py311_0.conda"`) || !strings.Contains(string(v.Body), `{"name":"zlib-extra","spec":"1.3.*"}`) {
			t.Fatalf("version 2.0: %d %s", v.Status, v.Body)
		}
		if got := e.st.Text(`SELECT pv.attributes ->> 'summary' `+of, repo); got != "acme-lib for the tests." {
			t.Fatalf("the summary of acme-lib 2.0: %q", got)
		}
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/packages?format=conda&q=lib+for+the", e.tokC, nil)
		if !strings.Contains(string(l.Body), `"name":"acme-lib"`) || !strings.Contains(string(l.Body), `"description":"acme-lib for the tests."`) {
			t.Errorf("the search by summary: %d %s", l.Status, l.Body)
		}
		d := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("conda", "zlib-extra")+"/versions/1.3.1/dependents", e.tokC, nil)
		if d.Status != http.StatusOK || !strings.Contains(string(d.Body), `"name":"acme-lib"`) || !strings.Contains(string(d.Body), `"holds":"yes"`) {
			t.Fatalf("the dependents of zlib-extra 1.3.1: %d %s", d.Status, d.Body)
		}
	})
	t.Run("R_CONDA_023 a version's facts are those of its newest live file, after a removal and a restore too", func(t *testing.T) {
		e := e.at(t)
		summary := func(when, want string) {
			t.Helper()
			if got := e.st.Text(`SELECT COALESCE(pv.attributes ->> 'summary', '') FROM package_versions pv JOIN packages p ON p.id = pv.package_id
				JOIN repositories r ON r.id = p.repo_id WHERE r.key = $1 AND p.name = 'acme-facts'`, repo); got != want {
				t.Errorf("%s: the summary is %q, want %q", when, got, want)
			}
		}
		var last string
		for i, text := range []string{"Built first.", "Built last."} {
			s := condatest.Spec{Name: "acme-facts", Version: "1.0", Build: fmt.Sprintf("h%d_0", 1-i), Noarch: "generic", About: `{"summary":"` + text + `"}`}
			last = "noarch/" + condatest.FileName(s)
			status(t, e.put(e.tokA, last, condatest.Build(s)), http.StatusCreated, "")
		}
		summary("both files", "Built last.")
		if a := e.st.Do(e.r, http.MethodDelete, items+url.QueryEscape(last), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
		summary("the last file in the trash", "Built first.")
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		summary("the last file restored", "Built last.")
	})
	t.Run("R_CONDA_001 a version is copied and moved into another channel", func(t *testing.T) {
		e := e.at(t)
		copyAndMove(t, e)
	})
	t.Run("R_CONDA_11570 the page of a package names its link scripts and shows their text", func(t *testing.T) {
		e := e.at(t)
		linkScripts(t, e)
	})
	t.Run("R_CONDA_010 a copy takes the package rows of its names first and the revision row last", func(t *testing.T) {
		e := e.at(t)
		copyTakesTheRevisionLast(t, e)
	})
	t.Run("R_REPO_002 the format list names the subdirs a key cannot be, and a create of one is refused with the same reason", func(t *testing.T) {
		e := e.at(t)
		l := e.st.Do(e.r, http.MethodGet, "/api/v1/formats", e.tokC, nil)
		var list struct {
			Formats []struct {
				Name              string
				RefusedKeys       []string
				RefusedKeysReason *string
			}
		}
		if l.Status != http.StatusOK || json.Unmarshal(l.Body, &list) != nil {
			t.Fatalf("the format list: %d %s", l.Status, l.Body)
		}
		var reason string
		for _, f := range list.Formats {
			if f.Name == "conda" && slices.Contains(f.RefusedKeys, "linux-64") && f.RefusedKeysReason != nil {
				reason = *f.RefusedKeysReason
			}
		}
		if reason == "" {
			t.Fatalf("conda's refused keys: %s", l.Body)
		}
		c := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories", e.admin,
			map[string]any{"key": "linux-64", "class": "local", "format": "conda"})
		var refusal struct {
			Errors []map[string]any
		}
		if c.Status != http.StatusUnprocessableEntity || json.Unmarshal(c.Body, &refusal) != nil || len(refusal.Errors) != 1 ||
			refusal.Errors[0]["pointer"] != "/key" || testenv.FieldRule(refusal.Errors[0]) != "reserved" || !strings.HasSuffix(fmt.Sprint(refusal.Errors[0]["detail"]), reason) {
			t.Errorf("the create of linux-64: %d %s, want 422 reserved_name at /key with the list's reason", c.Status, c.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM repositories WHERE key = 'linux-64'`); n != 0 {
			t.Errorf("a refused create left %d repositories", n)
		}
	})
}
