//go:build integration

package bastion

import (
	"bufio"
	"bytes"
	"compress/gzip"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"reflect"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The public catalogue's builder at the main installation (R-BAS-104 to R-BAS-108; W-35's package P6), against the role all of the
// integration stack, which runs the job bastion-catalogue: a publish reaches the change list within the debounce, every document
// names nothing of the main installation, a lowered level deletes what fell out, and the web interface switched off answers 404
// and deletes the catalogue. Two npm packages and a NuGet package of bytes; about 5 s beside the world's set-up.

// mirrorURL is a second entry of server.additional_base_urls: another Bastion's host, which no document of partners may name.
const mirrorURL = "https://mirror.example.com"

// catalogueAnswer is one call of a catalogue route with the Bastion token.
func (w *world) catalogue(method, path string, body any) testenv.Answer {
	w.t.Helper()
	return w.api(method, path, w.bst, body, iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
}

// changes reads the whole change list after the cursor.
func (w *world) changes(after int64) iface.CatalogueChanges {
	w.t.Helper()
	all := iface.CatalogueChanges{Cursor: after}
	for {
		a := w.catalogue("GET", iface.PathCatalogue+"?after="+strconv.FormatInt(all.Cursor, 10), nil)
		var c iface.CatalogueChanges
		if a.Status != http.StatusOK || iface.DecodeStrict(bytes.NewReader(a.Body), &c) != nil || c.Validate(all.Cursor) != nil {
			w.t.Fatalf("the change list after %d: %d %s", all.Cursor, a.Status, a.Body)
		}
		all.Entries, all.Cursor, all.Reset = append(all.Entries, c.Entries...), c.Cursor, all.Reset || c.Reset
		if !c.More {
			return all
		}
	}
}

// documents reads every live document of the list through the batch read and answers its raw bytes by path, verified.
func (w *world) documents(list iface.CatalogueChanges) map[string][]byte {
	w.t.Helper()
	var paths []string
	for _, e := range list.Entries {
		if !e.Deleted {
			paths = append(paths, e.Path)
		}
	}
	out := map[string][]byte{}
	for len(paths) > 0 {
		n := min(len(paths), 500)
		a := w.catalogue("POST", iface.PathCatalogueDocuments, iface.CatalogueBatch{Paths: paths[:n]})
		if a.Status != http.StatusOK {
			w.t.Fatalf("the batch: %d %s", a.Status, a.Body)
		}
		r := bufio.NewReader(bytes.NewReader(a.Body))
		read := 0
		for {
			f, gz, err := iface.ReadCatalogueFrame(r, 16<<20)
			if errors.Is(err, io.EOF) {
				break
			}
			if err != nil {
				w.t.Fatal(err)
			}
			read++
			if f.Missing {
				continue
			}
			zr, err := gzip.NewReader(bytes.NewReader(gz))
			if err != nil {
				w.t.Fatal(err)
			}
			raw, err := io.ReadAll(zr)
			sum := sha256.Sum256(raw)
			if err != nil || hex.EncodeToString(sum[:]) != f.SHA256 || int64(len(raw)) != f.Size {
				w.t.Fatalf("%s does not verify: %v", f.Path, err)
			}
			out[f.Path] = raw
		}
		paths = paths[read:]
	}
	return out
}

// readmes counts the README documents of the catalogue's live list and the versions that announce one (R-BAS-124).
func (w *world) readmes() (docs, announced int) {
	w.t.Helper()
	list := w.changes(0)
	held := w.documents(list)
	for p, raw := range held {
		switch {
		case strings.HasSuffix(p, "/readme"):
			docs++
		case strings.HasPrefix(p, "packages/") && strings.Count(p, "/") == 3 && bytes.Contains(raw, []byte(`"hasReadme":true`)):
			announced++
		}
	}
	return docs, announced
}

// runBuilder starts a run of the public catalogue's builder that begins after this call and waits until it succeeded: a start
// answered 409 (a run already runs, which may have begun before) is tried again.
func (w *world) runBuilder() {
	w.t.Helper()
	var id string
	testenv.WaitFor(w.t, "a run of the builder started", 30*time.Second, func() bool {
		a := w.api("POST", "/api/v1/system/tasks/bastion-catalogue/run", w.admin, nil)
		if a.Status != http.StatusAccepted {
			return false
		}
		job, _ := a.JSON(w.t)["job"].(map[string]any)
		id, _ = job["id"].(string)
		return id != ""
	})
	testenv.WaitFor(w.t, "the run of the builder", 60*time.Second, func() bool {
		state, _ := w.mustAPI("GET", "/api/v1/system/jobs/"+id, 200, nil).JSON(w.t)["state"].(string)
		if state == "failed" || state == "cancelled" {
			w.t.Fatalf("the run of the builder ended %s", state)
		}
		return state == "succeeded"
	})
}

// builderIdle waits until no run of the public catalogue's builder runs. A run keeps each unit's documents as it renders it and the
// documents of the registration as a whole (the indexes, the set-ups of the repositories, the state) last, so a change list that
// already holds a run's versions may still hold the indexes and the state of the run before; a list read once the run is done holds
// what it left.
func (w *world) builderIdle() {
	w.t.Helper()
	testenv.WaitFor(w.t, "the run of the builder done", 30*time.Second, func() bool {
		a := w.mustAPI("GET", "/api/v1/system/jobs?kind=bastion-catalogue&state=running&state=cancelling", 200, nil)
		items, ok := a.JSON(w.t)["items"].([]any)
		return ok && len(items) == 0
	})
}

// documentationFollowsTheWikiAndTheSwitch (R-BAS-124): with docs on and a public wiki the READMEs are in the catalogue and their
// versions announce them; docs off takes every one out at the next run, and docs on with the npm repositories' wiki internal brings
// back none while the npm repositories' wiki is internal (the NuGet packages of the case carry no README). Two runs of the builder;
// the npm wiki stays internal for the rest of the case.
func (w *world) documentationFollowsTheWikiAndTheSwitch(docs *atomic.Bool) {
	w.t.Helper()
	start := time.Now()
	before, announced := w.readmes()
	if before < 2 || announced < 2 {
		w.t.Fatalf("docs on: %d READMEs, %d versions announce one", before, announced)
	}
	wiki := func(level string) {
		for _, repo := range []string{npmAll, npmLocal, npmRemote} {
			w.mustAPI("PATCH", "/api/v1/projects/"+testenv.DefaultProject+"/repositories/"+repo[len(testenv.DefaultProject)+1:], 200,
				map[string]any{"visibility": map[string]any{"wiki": level}}, "If-Match", "*", "Content-Type", "application/merge-patch+json")
		}
	}
	docs.Store(false)
	w.runBuilder()
	if n, a := w.readmes(); n != 0 || a != 0 {
		w.t.Fatalf("docs off: %d READMEs, %d versions announce one", n, a)
	}
	// docs on again with the npm repositories' wiki internal: a run that started after both builds no README and no version announces
	// one.
	docs.Store(true)
	wiki("internal")
	w.runBuilder()
	if n, a := w.readmes(); n != 0 || a != 0 {
		w.t.Fatalf("docs on with an internal wiki: %d READMEs, %d versions announce one", n, a)
	}
	w.t.Logf("the documentation followed the wiki and the switch in %s", time.Since(start).Round(100*time.Millisecond))
}

// namesGradesAndTheFormOfATime (R-BAS-128): every package of the catalogue has its open findings per version as a document of its
// own, read from the anonymous answer of the main installation; the public set names the project with its display name; and the
// handshake's configuration carries the installation's default form of a time and its theme, the factory ones first and the ones an
// administrator sets after them, without a change of the registration's revision. No world of its own; a few handshakes and two settings.
func (w *world) namesGradesAndTheFormOfATime(docs map[string][]byte) {
	w.t.Helper()
	packages, graded := 0, 0
	for p, raw := range docs {
		switch {
		case strings.HasPrefix(p, "packages/") && strings.Count(p, "/") == 1:
			packages++
		case strings.HasPrefix(p, "packages/") && strings.HasSuffix(p, "/vulnerabilities") && strings.Count(p, "/") == 2:
			if !bytes.Contains(raw, []byte(`"versions":[{"grade":`)) || bytes.Contains(raw, []byte(`"checkedAt"`)) {
				w.t.Errorf("%s: %.300s", p, raw)
			}
			graded++
		}
	}
	if packages != 3 || graded != 3 {
		w.t.Errorf("%d packages, %d with their findings per version", packages, graded)
	}

	// The run records the public set when it finishes, a moment after it wrote the catalogue's state document the caller waited for.
	var a testenv.Answer
	var pub iface.CataloguePublic
	testenv.WaitFor(w.t, "the public set of the run", 10*time.Second, func() bool {
		a = w.catalogue("GET", iface.PathCataloguePublic, nil)
		pub = iface.CataloguePublic{}
		return a.Status == http.StatusOK && iface.DecodeStrict(bytes.NewReader(a.Body), &pub) == nil && len(pub.Projects) > 0
	})
	if len(pub.Projects) != 1 || pub.Projects[0].Key != testenv.DefaultProject || pub.Projects[0].DisplayName == "" {
		w.t.Fatalf("the public set: %d %s", a.Status, a.Body)
	}

	display := func() (iface.Display, int64) {
		a := w.api("GET", iface.PathHandshake, w.bst, nil, iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion),
			"X-Forwarded-Proto", "https", "X-Forwarded-Host", baseHost)
		var h iface.Handshake
		if a.Status != http.StatusOK || iface.DecodeStrict(bytes.NewReader(a.Body), &h) != nil {
			w.t.Fatalf("handshake: %d %s", a.Status, a.Body)
		}
		return h.Configuration.Display, h.Configuration.Revision
	}
	d, revision := display()
	if d.TimeFormat != iface.FactoryTimeFormat || d.Theme != iface.FactoryTheme || d.DefaultLocale != iface.FactoryLocale {
		w.t.Fatalf("the handshake's display is %+v, want the factory form, theme and language", d)
	}
	// The installation's form of a time, then its theme (api-and-ui.md R-UI-294): each reaches the handshake without the revision.
	for _, c := range []struct {
		path string
		body map[string]any
		set  func(iface.Display) bool
	}{
		{"/api/v1/system/time-format", map[string]any{"timeFormat": "iso"}, func(d iface.Display) bool { return d.TimeFormat == "iso" }},
		{"/api/v1/system/theme", map[string]any{"theme": "cold"}, func(d iface.Display) bool { return d.Theme == "cold" }},
	} {
		w.mustAPI("PUT", c.path, 200, c.body)
		testenv.WaitFor(w.t, "the installation's "+c.path+" in the handshake", 10*time.Second, func() bool {
			d, r := display()
			if r != revision {
				w.t.Fatalf("the registration's revision moved from %d to %d with %s", revision, r, c.path)
			}
			return c.set(d)
		})
	}
	w.mustAPI("PUT", "/api/v1/system/time-format", 200, map[string]any{"timeFormat": iface.FactoryTimeFormat})
	w.mustAPI("PUT", "/api/v1/system/theme", 200, map[string]any{"theme": iface.FactoryTheme})
}

// projectView (R-BAS-130, R-BAS-131): the catalogue holds the project's index and the index of the world's npm repository, each read
// back verified by the batch read; Hide repositories on drops every repository's index at the next run and keeps the project's, and off
// again builds them again. Two runs of the builder.
func (w *world) projectView(docs map[string][]byte, hide *atomic.Bool) {
	w.t.Helper()
	project := "projects/" + testenv.DefaultProject + "/index/0"
	repo := "repositories/" + npmLocal + "/index/0"
	for _, p := range []string{project, repo} {
		if !bytes.Contains(docs[p], []byte(`"name":"plain-lib"`)) {
			w.t.Fatalf("%s: %.300s", p, docs[p])
		}
	}
	hide.Store(true)
	w.runBuilder()
	live := w.documents(w.changes(0))
	if _, ok := live[project]; !ok {
		w.t.Fatal("hidden: the project's index is gone")
	}
	for p := range live {
		if strings.HasPrefix(p, "repositories/") {
			w.t.Errorf("hidden: %s is still in the catalogue", p)
		}
	}
	hide.Store(false)
	w.runBuilder()
	if _, ok := w.documents(w.changes(0))[repo]; !ok {
		w.t.Fatal("shown again: no repository's index")
	}
}

// aFailingPackageWaitsForItsAttempt (R-BAS-105, Q-BAS-182335): a run passes over a package whose last render failed a moment ago and asks,
// while it runs, for the run at which its next attempt is due; at an attempt that succeeds the package stands whole again. Two runs of the
// builder; the failure is written into the package's row, which a run alone would leave only for a slow or broken installation.
func (w *world) aFailingPackageWaitsForItsAttempt() {
	w.t.Helper()
	unit := w.st.Text(`SELECT min(unit) FROM bastion_catalogue WHERE path LIKE 'packages/%' AND sha256 IS NOT NULL`)
	w.st.Exec(`UPDATE bastion_catalogue_unit SET failure = 'kept', failed_at = now(), state_at = now(), tried_at = now(), attempts = 1,
		failed_print = fingerprint, reason = 'store_failed', subject = $2 WHERE unit = $1`, unit,
		`{"kind":"package","format":"npm","name":"plain-lib","key":"plain-lib","repository":"`+npmLocal+`"}`)
	w.runBuilder()
	testenv.WaitFor(w.t, "the run the next attempt is due at", 30*time.Second, func() bool {
		return w.st.Text(`SELECT count(*)::text FROM job WHERE kind = 'bastion-catalogue' AND state = 'queued'
			AND run_at BETWEEN now() + interval '10 seconds' AND now() + interval '61 seconds'`) == "1"
	})
	if got := w.st.Text(`SELECT result->>'waiting' FROM job WHERE kind = 'bastion-catalogue' AND state = 'succeeded' ORDER BY finished_at DESC LIMIT 1`); got != "1" {
		w.t.Errorf("the run passed over %s failing units, want 1", got)
	}
	if c, _ := w.mustAPI("GET", "/api/v1/bastions/partners", 200, nil).JSON(w.t)["catalogue"].(map[string]any); c["outcome"] != "built" || c["failing"] == nil {
		w.t.Errorf("the registration does not name the failing package: %v", c)
	}
	w.st.Exec(`UPDATE bastion_catalogue_unit SET tried_at = now() - interval '2 minutes' WHERE unit = $1`, unit)
	w.st.Exec(`UPDATE job SET run_at = now() WHERE kind = 'bastion-catalogue' AND state = 'queued'`)
	testenv.WaitFor(w.t, "the package whole after the attempt of that run", 30*time.Second, func() bool {
		return w.st.Text(`SELECT failure || ' ' || attempts::text FROM bastion_catalogue_unit WHERE unit = '`+unit+`'`) == " 0"
	})
	w.builderIdle()
}

// TestR_BAS_104_TheCatalogueFollowsPublishesLevelsAndTheSwitch: the catalogue of a registration whose web interface is on holds
// the public packages within the debounce of their publish, every document is free of the main installation's base URL, of
// another Bastion's and of the management API's path, a level lowered to private deletes what fell out, and the web interface
// switched off answers 404 at once and deletes the catalogue at the next run.
func TestR_BAS_104_TheCatalogueFollowsPublishesLevelsAndTheSwitch(t *testing.T) {
	var gui, docsOn, hide atomic.Bool
	gui.Store(true)
	docsOn.Store(true)
	w := newWorld(t, worldOptions{
		Role: "all",
		Env:  []string{`QUADER_SERVER_ADDITIONAL_BASE_URLS=["` + baseURL + `","` + mirrorURL + `"]`},
		Switches: func(string) iface.Switches {
			return iface.Switches{GUI: gui.Load(), Docs: docsOn.Load(), HideRepositories: hide.Load()}
		},
	})
	// The handshake of the Bastion, from its egress address with its host forwarded, reports its base URL, which the documents are
	// rendered on (R-BAS-104).
	if a := w.api("GET", iface.PathHandshake, w.bst, nil, iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion),
		"X-Forwarded-Proto", "https", "X-Forwarded-Host", baseHost); a.Status != http.StatusOK {
		t.Fatalf("handshake: %d %s", a.Status, a.Body)
	}
	if got := w.st.Text(`SELECT base_url FROM bastion_contact ORDER BY contact_at DESC LIMIT 1`); got != baseURL {
		t.Fatalf("the reported base URL is %q", got)
	}
	w.anonymousPolicy()
	w.publishNPM("@acme/sdk", "1.0.0")
	w.publishNPM("plain-lib", "1.0.0")
	w.publishNuGet("Acme.Sdk", "1.0.0")

	// A publish reaches the change list within the debounce and a run.
	start := time.Now()
	testenv.WaitFor(t, "the published packages in the catalogue", 30*time.Second, func() bool {
		n := 0
		for _, e := range w.changes(0).Entries {
			if strings.HasPrefix(e.Path, "packages/") && strings.HasSuffix(e.Path, "/versions/1.0.0") {
				n++
			}
		}
		return n == 3
	})
	t.Logf("the three versions arrived %s after the publishes", time.Since(start).Round(100*time.Millisecond))
	// The run that wrote them writes the indexes and the state after them: the documents are read once it is done.
	w.builderIdle()
	list := w.changes(0)
	// The registration says what the builder did (R-BAS-104): built, with the time of its run.
	if c, _ := w.mustAPI("GET", "/api/v1/bastions/partners", 200, nil).JSON(t)["catalogue"].(map[string]any); c["outcome"] != "built" ||
		c["reason"] != nil || c["checkedAt"] == nil {
		t.Fatalf("the registration's catalogue after a build: %v", c)
	}

	// Every document names nothing of the main installation (B.13): no base URL of it, no other Bastion's, no /api/v1/.
	docs := w.documents(list)
	if len(docs) < 20 {
		t.Fatalf("only %d documents", len(docs))
	}
	// Nor what a malware state says of the main installation's scanners, its demand or the set in use (B.15, R-MAL-039): the engine,
	// the replica, the class, the pressure, the next check, the downloads since and the parts checked with today's set.
	malwareInternal := []string{`"engine":`, `"scannerInstance":`, `"age":`, `"pressure":`, `"nextCheckInDays":`, `"downloadsSince":`, `"currentFiles":`}
	stated := 0
	for p, raw := range docs {
		for _, bad := range append([]string{"://" + mainHost, mirrorURL, "/api/v1/", "sa:publisher"}, malwareInternal...) {
			if bytes.Contains(raw, []byte(bad)) {
				t.Errorf("%s names %q: %.300s", p, bad, raw)
			}
		}
		if strings.HasSuffix(p, "/versions/1.0.0") && bytes.Contains(raw, []byte(`"malware":{"files":`)) {
			stated++
		}
	}
	if stated != 3 {
		t.Errorf("R-MAL-039 %d of the three versions carry their malware state", stated)
	}
	var setup []byte
	for p, raw := range docs {
		if strings.HasPrefix(p, "setup/"+testenv.DefaultProject+"/npm-local/npm/") {
			setup = raw
		}
	}
	if !bytes.Contains(setup, []byte(baseHost)) {
		t.Errorf("the set-up of a version does not name the Bastion: %s", setup)
	}
	w.namesGradesAndTheFormOfATime(docs)
	w.projectView(docs, &hide)
	w.aFailingPackageWaitsForItsAttempt()
	w.theRulesOfARemoteReachTheCatalogue()
	w.documentationFollowsTheWikiAndTheSwitch(&docsOn)

	// A level lowered to private: what fell out is deleted.
	cursor := list.Cursor
	w.mustAPI("PUT", "/api/v1/projects/"+testenv.DefaultProject+"/visibility", 200, map[string]any{"level": "private"}, "If-Match", "*")
	testenv.WaitFor(t, "the private packages deleted from the catalogue", 30*time.Second, func() bool {
		after := w.changes(cursor)
		live := w.changes(0)
		for _, e := range live.Entries {
			if strings.HasPrefix(e.Path, "packages/") {
				return false
			}
		}
		return len(after.Entries) > 0
	})

	// The web interface switched off: 404 at once, the catalogue deleted at the next run.
	gui.Store(false)
	if a := w.catalogue("GET", iface.PathCatalogue+"?after=0", nil); a.Status != http.StatusNotFound {
		t.Fatalf("gui off: %d %s", a.Status, a.Body)
	}
	w.runBuilder()
	if n, s := w.st.Text(`SELECT count(*)::text FROM bastion_catalogue`), w.st.Text(`SELECT count(*)::text FROM bastion_catalogue_state`); n != "0" || s != "0" {
		t.Fatalf("gui off, after a run: %s documents and %s states of the catalogue", n, s)
	}
	if c, ok := w.mustAPI("GET", "/api/v1/bastions/partners", 200, nil).JSON(t)["catalogue"]; ok && c != nil {
		t.Fatalf("the registration's catalogue after the drop: %v", c)
	}

	// Switched on again, the catalogue starts above every number of the one before: the cursor the Bastion kept answers reset
	// (R-BAS-108), as after a restore, which brings back no catalogue.
	gui.Store(true)
	w.runBuilder()
	if got := w.st.Text(`SELECT count(*)::text FROM bastion_catalogue_state WHERE checked_at IS NOT NULL`); got != "1" {
		t.Fatalf("gui on again, after a run: %s built states of the catalogue, want 1", got)
	}
	if c := w.changes(cursor); !c.Reset {
		t.Fatalf("the cursor %d of the dropped catalogue does not answer reset: %+v", cursor, c)
	}
}

// TestR_BAS_101_TheBatchReadCutsInTheDatabase: the statement of the batch read answers the documents in the order of the paths, each with
// its SHA-256 and size, and the compressed bytes only of the leading ones within the bound, the first document always; the store ends
// its answer before the first document past the bound and tells it from a path the catalogue does not hold; and the store keeps a document
// at the longest path. The store alone, no replica; six documents of some hundred bytes, one at a path of 4 KiB.
func TestR_BAS_101_TheBatchReadCutsInTheDatabase(t *testing.T) {
	st := testenv.NewStack(t, testenv.StackOptions{Name: "bastbatch"})
	db, err := postgres.Open(t.Context(), st.DatabaseConfig(), "bastbatch", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(db.Close)
	const id = "0192f1c4-0000-7000-8000-0000000000b1"
	st.Exec(`INSERT INTO principal (id, kind, name) VALUES ($1::uuid, 'bastion', 'partners')`, id)
	st.Exec(`INSERT INTO bastion (principal_id) VALUES ($1::uuid)`, id)
	store := catalogue.NewDB(db)
	if err := store.Begin(t.Context(), id, 1); err != nil {
		t.Fatal(err)
	}
	var put []catalogue.Doc
	for i, n := range []int{500, 200, 200, 200, 200} { // the compressed bytes, which the store does not look into
		put = append(put, catalogue.Doc{Path: "packages/p" + strconv.Itoa(i), SHA256: sha256.Sum256([]byte{byte(i)}), Size: 1000 + i, Gzip: bytes.Repeat([]byte{byte(i)}, n)})
	}
	if alone, err := store.Write(t.Context(), id, "", put, []string{"packages/deleted"}, 0, &catalogue.Unit{Fingerprint: []byte{1}}); err != nil || !alone {
		t.Fatalf("alone %v: %v", alone, err)
	}
	t.Run("a piece leaves the unit without a fingerprint until the rest is written", func(t *testing.T) {
		refs := []string{"5d41402abc4b2a76b9719d911017c592"}
		unit := &catalogue.Unit{Fingerprint: []byte{7}, Refs: refs}
		if alone, err := store.Write(t.Context(), id, "pkg", nil, nil, 0, unit); err != nil || !alone {
			t.Fatalf("alone %v: %v", alone, err)
		}
		piece := []catalogue.Doc{{Path: "packages/piece", SHA256: sha256.Sum256([]byte("piece")), Size: 5, Gzip: []byte("piece")}}
		own, err := store.Put(t.Context(), id, "pkg", piece, nil, 0)
		if err != nil || own == 0 {
			t.Fatalf("the piece's last number is %d: %v", own, err)
		}
		units, err := store.Units(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		rows, last, err := store.UnitRows(t.Context(), id, "pkg")
		if u, ok := units["pkg"]; err != nil || !ok || len(u.Fingerprint) != 0 || !slices.Equal(u.Refs, refs) || len(units[""].Fingerprint) != 1 || len(rows) != 1 || last != own {
			t.Errorf("after a piece the units are %+v and the unit's rows %v up to %d: %v", units, rows, last, err)
		}
		// Who read the unit before the piece writes no fingerprint over it, with a piece of its own in between as without.
		if next, err := store.Put(t.Context(), id, "pkg", piece, nil, 0); err != nil || next != 0 {
			t.Errorf("a piece beside another writer's answers the number %d, want the one it was given: %v", next, err)
		}
		if alone, err := store.Write(t.Context(), id, "pkg", nil, nil, 0, unit); err != nil || alone {
			t.Errorf("a write beside another writer's is alone %v: %v", alone, err)
		}
		if units, err = store.Units(t.Context(), id); err != nil || len(units["pkg"].Fingerprint) != 0 {
			t.Errorf("the unit two wrote has the fingerprint %x: %v", units["pkg"].Fingerprint, err)
		}
	})
	for _, c := range []struct {
		name  string
		bound int64
		paths string
		want  string // the documents answered, "-" for a path not held
		rows  int    // the live documents among the paths
	}{
		{"the order of the paths, cut after two", 450, "p3 deleted p1 gone p4 p2 p0", "p3 - p1 -", 5},
		{"a sum of exactly the bound", 400, "p3 p1 p2", "p3 p1", 3},
		{"the first document above the bound", 450, "gone p0 p1", "- p0", 2},
		{"all within the bound", 5000, "p0 p1 gone", "p0 p1 -", 2},
		{"none held", 450, "gone deleted", "- -", 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			var paths []string
			for _, p := range strings.Fields(c.paths) {
				paths = append(paths, "packages/"+p)
			}
			docs, err := store.Batch(t.Context(), id, paths, c.bound)
			if err != nil {
				t.Fatal(err)
			}
			var got []string
			sent := 0
			for i, d := range docs {
				if d.SHA256 == "" {
					got = append(got, "-")
					continue
				}
				n, _ := strconv.Atoi(paths[i][len("packages/p"):])
				if w := put[n]; d.SHA256 != hex.EncodeToString(w.SHA256[:]) || d.Size != int64(w.Size) || !bytes.Equal(d.Gzip, w.Gzip) {
					t.Errorf("%s: %s, %d, %d compressed bytes", paths[i], d.SHA256, d.Size, len(d.Gzip))
				}
				got, sent = append(got, paths[i][len("packages/"):]), sent+1
			}
			if strings.Join(got, " ") != c.want {
				t.Errorf("answered %v, want %s", got, c.want)
			}
			if err := db.Read(t.Context(), func(d q.DBTX) error {
				rows, err := q.New(d).BastionCatalogueBatch(t.Context(), q.BastionCatalogueBatchParams{BastionID: id, Paths: paths, MaxBytes: c.bound})
				if err == nil && len(rows) != c.rows {
					t.Errorf("%d rows, want one for each of the %d live documents", len(rows), c.rows)
				}
				for i, r := range rows {
					if (r.Gzip != nil) != (i < sent) || len(r.Sha256) != 32 || r.Size < 1000 {
						t.Errorf("row %d of %d answered: %d compressed bytes, the size %d", i, sent, len(r.Gzip), r.Size)
					}
				}
				return err
			}); err != nil {
				t.Fatal(err)
			}
		})
	}
	t.Run("R-BAS-105 a unit's failure", func(t *testing.T) { keepsAFailure(t, db, store, id) })
	t.Run("R-BAS-103 the longest path", func(t *testing.T) { keepsTheLongestPath(t, store, id) })
}

// keepsAFailure (R-BAS-105, Q-BAS-182335): a failure is kept whole beside a unit that stands as it was and of a unit never written; a piece
// written keeps it, and a write without one clears it. The registration names the first 20 by their first failure, with the number of all.
func keepsAFailure(t *testing.T, db *postgres.DB, store *catalogue.DB, id string) {
	t.Helper()
	at := time.Date(2026, 12, 1, 14, 5, 0, 0, time.UTC)
	f := catalogue.Failure{
		State: catalogue.StandsKept, Since: at, StateAt: at.Add(time.Minute), Until: at.Add(time.Hour), TriedAt: at.Add(2 * time.Minute), Attempts: 3,
		Reason: catalogue.ReasonDatabaseTimeout, Target: "/api/v1/packages/p9", Code: "database_timeout", Status: 503, Print: []byte{9},
		Subject: catalogue.Subject{Kind: catalogue.SubjectPackage, Format: "npm", Name: "left-pad", Key: "left-pad", Repository: "acme/npm-local"},
	}
	unit := func(name string) catalogue.Unit {
		units, err := store.Units(t.Context(), id)
		if err != nil {
			t.Fatal(err)
		}
		u := units[name]
		if u.Failure != nil {
			for _, x := range []*time.Time{&u.Failure.Since, &u.Failure.StateAt, &u.Failure.Until, &u.Failure.TriedAt} {
				*x = x.UTC()
			}
		}
		return u
	}
	write := func(u catalogue.Unit) {
		if _, err := store.Write(t.Context(), id, "p9", nil, nil, 0, &u); err != nil {
			t.Fatal(err)
		}
	}
	write(catalogue.Unit{Fingerprint: []byte{1}, Refs: []string{"aa"}})
	for _, name := range []string{"p9", "never"} {
		if err := store.Fail(t.Context(), id, name, f); err != nil {
			t.Fatal(err)
		}
		if got := unit(name); !reflect.DeepEqual(got.Failure, &f) || (len(got.Refs) == 1) != (name == "p9") || (len(got.Fingerprint) == 1) != (name == "p9") {
			t.Errorf("%s: %+v, %+v", name, got, got.Failure)
		}
	}
	f.State, f.Until = catalogue.StandsReduced, time.Time{}
	write(catalogue.Unit{Fingerprint: []byte{2}, Failure: &f})
	if _, err := store.Put(t.Context(), id, "p9", nil, nil, 0); err != nil {
		t.Fatal(err)
	}
	if got := unit("p9"); !reflect.DeepEqual(got.Failure, &f) || len(got.Fingerprint) != 0 {
		t.Errorf("after a piece: %+v, %+v", got, got.Failure)
	}
	write(catalogue.Unit{Fingerprint: []byte{3}})
	if got := unit("p9"); got.Failure != nil {
		t.Errorf("after a whole render: %+v", got.Failure)
	}

	for i := range 21 { // with the unit "never" 22, the latest failures first
		later := f
		later.Since, later.Subject.Name = at.Add(time.Duration(30-i)*time.Minute), "p"+strconv.Itoa(30-i)
		if err := store.Fail(t.Context(), id, later.Subject.Name, later); err != nil {
			t.Fatal(err)
		}
	}
	var failing map[string]*catalogue.Failing
	if err := db.Read(t.Context(), func(x q.DBTX) (err error) {
		failing, err = catalogue.FailingUnits(t.Context(), q.New(x), id, "0192f1c4-0000-7000-8000-0000000000b2")
		return err
	}); err != nil {
		t.Fatal(err)
	}
	got := failing[id]
	if len(failing) != 1 || got == nil || got.Count != 22 || !got.Since.Equal(at) || len(got.First) != 20 ||
		got.First[0].Subject.Name != "left-pad" || got.First[1].Subject.Name != "p10" || got.First[19].Subject.Name != "p28" {
		t.Errorf("the failing units of the registration: %+v", got)
	}
}

// keepsTheLongestPath (R-BAS-103): a document at a path of exactly iface.MaxCataloguePathBytes bytes that do not compress is kept, read by
// both statements that name a path, and replaced under the same row.
func keepsTheLongestPath(t *testing.T, store *catalogue.DB, id string) {
	t.Helper()
	const unit = "files/acme/files"
	path := unit + "/file"
	for i := 0; len(path) < iface.MaxCataloguePathBytes; i++ { // segments of 43 characters without a pattern
		sum := sha256.Sum256([]byte{byte(i)})
		path += "/" + base64.RawURLEncoding.EncodeToString(sum[:])
	}
	path = path[:iface.MaxCataloguePathBytes]
	if _, err := iface.ParseCataloguePath(path); err != nil {
		t.Fatal(err)
	}
	for _, body := range []string{"first", "second"} {
		doc := catalogue.Doc{Path: path, SHA256: sha256.Sum256([]byte(body)), Size: len(body), Gzip: []byte(body)}
		if _, err := store.Write(t.Context(), id, unit, []catalogue.Doc{doc}, nil, 0, &catalogue.Unit{Fingerprint: []byte{1}}); err != nil {
			t.Fatalf("the %s document: %v", body, err)
		}
		want := hex.EncodeToString(doc.SHA256[:])
		if docs, err := store.Documents(t.Context(), id, []string{path, "packages/gone"}); err != nil || len(docs) != 1 || docs[path].SHA256 != want {
			t.Errorf("the %s document by its path: %d documents, %v", body, len(docs), err)
		}
		if docs, err := store.Batch(t.Context(), id, []string{"packages/gone", path}, 1000); err != nil || len(docs) != 2 || docs[1].SHA256 != want {
			t.Errorf("the %s document in a batch: %d answers, %v", body, len(docs), err)
		}
	}
	if rows, _, err := store.UnitRows(t.Context(), id, unit); err != nil || len(rows) != 1 {
		t.Errorf("%d rows of the path, %v", len(rows), err)
	}
}
