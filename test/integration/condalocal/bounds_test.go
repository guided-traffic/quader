//go:build integration

package condalocal

import (
	"context"
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/audit"
	condadata "github.com/guided-traffic/quader/internal/formatdata/conda"
	"github.com/guided-traffic/quader/internal/formats/conda"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/journal"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_CONDA_007_R_CONDA_010_AnIndexPastWhatARequestHolds: with a lowered bound of what a request holds, the classic index of linux-64 is
// sent whole while it is written, `.json` and `.zst` alike, a HEAD of it has no length, and it still answers 304 to a caller who reads
// the whole repository. PostgreSQL's pages of its records give every file once and in order, whether a page ends by its number of records or by
// their bytes, and so do the pages the caller's filter reads, of one file each. One installation, four packages below 1 KB.
func TestR_CONDA_007_R_CONDA_010_AnIndexPastWhatARequestHolds(t *testing.T) {
	e := newEnvWithin(t, conda.Bounds{HeldIndex: 64})
	var want []string
	for _, n := range []string{"acme-a", "acme-b", "acme-c", "zlib-extra"} {
		s := condatest.Spec{Name: n, Version: "1.0", Build: "h0_0", Subdir: "linux-64"}
		status(t, e.put(e.tokA, "linux-64/"+condatest.FileName(s), condatest.Build(s)), http.StatusCreated, "")
		want = append(want, condatest.FileName(s))
	}
	listed := func(t *testing.T, body []byte) []string {
		t.Helper()
		var out []string
		for f := range readClassic(t, body).Conda {
			out = append(out, f)
		}
		slices.Sort(out)
		return out
	}

	a := e.get(e.tokC, "linux-64/repodata.json")
	status(t, a, http.StatusOK, "")
	if got := listed(t, a.Body); !slices.Equal(got, want) || a.Header.Get("ETag") == "" {
		t.Errorf("the index lists %v, want %v, its ETag is %q", got, want, a.Header.Get("ETag"))
	}
	head := e.send(http.MethodHead, base+"linux-64/repodata.json", e.tokC, false, nil)
	if head.Status != http.StatusOK || head.Header.Get("Content-Length") != "" || head.Header.Get("ETag") != a.Header.Get("ETag") {
		t.Errorf("HEAD: %d %v", head.Status, head.Header)
	}
	status(t, e.get(e.tokC, "linux-64/repodata.json", "If-None-Match", a.Header.Get("ETag")), http.StatusNotModified, "")
	z := e.get(e.tokC, "linux-64/repodata.json.zst")
	status(t, z, http.StatusOK, "")
	dec, err := zstd.NewReader(nil)
	if err != nil {
		t.Fatal(err)
	}
	defer dec.Close()
	if plain, err := dec.DecodeAll(z.Body, nil); err != nil || string(plain) != string(a.Body) {
		t.Errorf("the compressed index holds, %v\n%s\nthe plain one\n%s", err, plain, a.Body)
	}
	scoped := e.get(e.tokD, "linux-64/repodata.json")
	status(t, scoped, http.StatusOK, "")
	if got := listed(t, scoped.Body); !slices.Equal(got, want[:3]) || scoped.Header.Get("ETag") != "" {
		t.Errorf("a caller who reads acme-* gets %v with the ETag %q, want %v and none", got, scoped.Header.Get("ETag"), want[:3])
	}

	db, err := postgres.Open(t.Context(), e.st.DatabaseConfig(), "condalocal-pages", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	id := e.st.Number(`SELECT id FROM repositories WHERE key = $1`, repo)
	for _, c := range []struct {
		name  string
		o     condadata.Options
		pages int
	}{
		{"two records a page", condadata.Options{DB: db, PageRows: 2}, 3}, // the last is empty: a full page may have one after it
		{"one byte a page", condadata.Options{DB: db, PageBytes: 1}, 4},
		{"the defaults", condadata.Options{DB: db}, 1},
	} {
		st, err := condadata.New(c.o)
		if err != nil {
			t.Fatal(err)
		}
		var got []string
		after, pages := "", 0
		for more := true; more && pages < 10; pages++ {
			p, err := st.ClassicPage(context.Background(), id, "linux-64", true, after)
			if err != nil || p.Revision.Revision != 4 || p.Revision.ChangedAt.IsZero() {
				t.Fatalf("%s: page %d after %q: %+v, %v", c.name, pages, after, p.Revision, err)
			}
			for _, r := range p.Records {
				got, after = append(got, r.File), r.File
			}
			more = p.More
		}
		if !slices.Equal(got, want) || pages != c.pages {
			t.Errorf("%s: %d pages of %v, want %d of %v", c.name, pages, got, c.pages, want)
		}
		if p, err := st.ClassicPage(context.Background(), id, "linux-64", false, ""); err != nil || len(p.Records) != 0 || p.More || p.Revision.Revision != 4 {
			t.Errorf("%s: the section without a file: %+v, %v", c.name, p, err)
		}
	}
	// The caller's filter reads the same files by name, one a page.
	one, err := condadata.New(condadata.Options{DB: db, PageRows: 1})
	if err != nil {
		t.Fatal(err)
	}
	var got []string
	name, file, pages := "", "", 0
	for more := true; more && pages < 10; pages++ {
		p, err := one.ListingPage(context.Background(), id, "linux-64", name, file, 512)
		if err != nil || len(p.Files) > 1 {
			t.Fatalf("page %d of the listing after %q: %+v, %v", pages, file, p.Files, err)
		}
		for _, l := range p.Files {
			if !strings.HasPrefix(l.File, l.Name+"-1.0-") || l.WrittenAt.IsZero() {
				t.Errorf("the listing holds %+v", l)
			}
			got, name, file = append(got, l.File), l.Name, l.File
		}
		more = p.More
	}
	if !slices.Equal(got, want) || pages != 5 { // the last is empty: a full page may have one after it
		t.Errorf("%d pages of the files %v, want 5 of %v", pages, got, want)
	}
	// What the commit of a name is charged for is what it reads: one record of acme-a, and none of a name the subdir lacks.
	st, err := condadata.New(condadata.Options{DB: db})
	if err != nil {
		t.Fatal(err)
	}
	for name, n := range map[string]int{"acme-a": 1, "acme-none": 0} {
		recs, err := st.NameRecords(context.Background(), nil, id, "linux-64", name)
		if err != nil || len(recs) != n {
			t.Fatalf("%d records of %s, %v", len(recs), name, err)
		}
		var size int64
		for _, r := range recs {
			size += int64(len(r.JSON))
		}
		if files, b, err := st.NameSize(context.Background(), nil, id, "linux-64", name); err != nil || files != int64(n) || b != size {
			t.Errorf("%s has %d files of %d bytes, %v; want %d of %d", name, files, b, err, n, size)
		}
	}
}

// TestR_CONDA_008_R_CONDA_011_AFullName: a name whose shard would pass what Quader reads of one refuses an upload, by the channel's route
// and by /files/, and a restore: 409 conda_name_full with the name, the subdir and the limit, and PostgreSQL holds nothing of the file and
// the revision and the shard of before. A deletion makes room, and a restore a backup's replay repeats is not refused. One installation
// whose bound is lowered to one build, four uploads below 1 KB.
func TestR_CONDA_008_R_CONDA_011_AFullName(t *testing.T) {
	const limit = 450
	e := newEnvWithin(t, conda.Bounds{HeldIndex: 32 << 20, Shard: untrusted.Limits{DocumentBytes: limit}})
	first := condatest.Spec{Name: "acme-a", Version: "1.0", Build: "h0_0", Subdir: "linux-64"}
	second := condatest.Spec{Name: "acme-a", Version: "1.1", Build: "h0_0", Subdir: "linux-64"}
	path := func(s condatest.Spec) string { return s.Subdir + "/" + condatest.FileName(s) }
	remove := func() {
		t.Helper()
		if a := e.st.Do(e.r, http.MethodDelete, "/api/v1/projects/"+project+"/repositories/"+repo+"/items?path="+url.QueryEscape(path(first)), e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the delete: %d %s", a.Status, a.Body)
		}
	}
	restore := func() testenv.Answer {
		return e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()})
	}
	// stored is what a refused write could have changed.
	stored := func() string {
		return e.st.Text(`SELECT (SELECT count(*) FROM items i WHERE i.repo_id = r.id) || ' files, ' || (SELECT count(*) FROM conda_records c WHERE c.repo_id = r.id) ||
			' records, ' || (SELECT string_agg(encode(s.sha256, 'hex') || coalesce(' replaced', ''), ',' ORDER BY s.sha256) FROM conda_shards s
			WHERE s.repo_id = r.id AND s.replaced_at IS NULL) || ', revision ' || (SELECT v.revision FROM conda_index_revisions v WHERE v.repo_id = r.id)
			FROM repositories r WHERE r.key = $1`, repo)
	}

	status(t, e.put(e.tokA, path(first), condatest.Build(first)), http.StatusCreated, "")
	before := stored()
	for _, at := range []string{base, files} {
		a := e.send(http.MethodPut, at+path(second), e.tokA, false, condatest.Build(second))
		status(t, a, http.StatusConflict, "conda_name_full")
		var p struct {
			Detail, Name, Subdir string
			Limit                int64
		}
		if err := json.Unmarshal(a.Body, &p); err != nil || p.Name != "acme-a" || p.Subdir != "linux-64" || p.Limit != limit ||
			!strings.Contains(p.Detail, "acme-a in linux-64 of this repository is full") {
			t.Errorf("PUT %s is refused with %s", at, a.Body)
		}
	}
	if after := stored(); after != before {
		t.Errorf("the refused uploads left\n%s\nof\n%s", after, before)
	}

	remove()
	source := e.operation()
	if a := restore(); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"restored":1`) {
		t.Fatalf("the restore of a name with room: %d %s", a.Status, a.Body)
	}
	var entry string
	for _, j := range e.st.Journal(t, audit.EventArtifactRestored) {
		if strings.Contains(string(j.Raw), path(first)) {
			entry = string(j.Raw)
		}
	}
	remove()
	status(t, e.put(e.tokA, path(second), condatest.Build(second)), http.StatusCreated, "")
	before = stored()
	if a := restore(); !strings.Contains(string(a.Body), "conda_name_full") || !strings.Contains(string(a.Body), `"restored":0`) {
		t.Errorf("a restore into the full name: %d %s", a.Status, a.Body)
	}
	if after := stored(); after != before || e.records("c.state = 'trashed'") != 1 {
		t.Errorf("the refused restore left\n%s\nof\n%s", after, before)
	}
	if res := e.st.Replay(audit.EventArtifactRestored, strings.ReplaceAll(entry, source, e.operation())); res.Outcome != journal.Applied {
		t.Errorf("the replay of the restore into the full name: %q %s", res.Outcome, res.Detail)
	}
	if n := e.records("c.state = 'live'"); n != 2 {
		t.Errorf("%d live files after the replay, want 2", n)
	}
}
