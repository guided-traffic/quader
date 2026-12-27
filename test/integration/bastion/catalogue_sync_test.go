//go:build integration

package bastion

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/metrics"
	"github.com/guided-traffic/quader/internal/statusbadge"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// The public catalogue at the Bastion (R-BAS-109 to R-BAS-112; W-35's package P7) against the main installation of the suite with
// the role all, which builds the catalogue (P6): two Bastions, one on a bucket and one on a volume, mirror it; a publish reaches
// both within the builder's debounce and a poll; with the link cut they serve on with their last confirmation, a replica of the
// bucket restarted during the cut serves the stored state, one whose volume was removed answers not ready; a level lowered at the
// main installation is hidden at the Bastion soon after the builder's run. Two npm packages of bytes.

// listed reports whether the replica's catalogue lists a package of the name.
func listed(t *testing.T, r *replica, name string) bool {
	t.Helper()
	page, err := r.srv.Catalogue().Search(catalogue.Query{Q: name})
	if err != nil {
		return false
	}
	for _, e := range page.Items {
		if e.Name == name {
			return true
		}
	}
	return false
}

// TestR_BAS_109_TheBastionMirrorsTheCatalogueAndServesOnWhileTheLinkIsCut: the scenario of the package P7 in one world.
func TestR_BAS_109_TheBastionMirrorsTheCatalogueAndServesOnWhileTheLinkIsCut(t *testing.T) {
	w := newWorld(t, worldOptions{
		Role:     "all",
		Switches: func(string) iface.Switches { return iface.Switches{GUI: true, Docs: true} },
	})
	w.anonymousPolicy()
	// A poll of 1 s, the least (the default is 10 s), so the case waits for the builder's debounce more than for the poll.
	gui := "  gui:\n    poll_interval: 1s\n"
	bucket := w.newBastion(t, bastionOptions{Backend: "bucket", CutsLink: true, Settings: gui}).wait()
	volume := w.newBastion(t, bastionOptions{CutsLink: true, Settings: gui}).wait()
	b, v := bucket.reps[0], volume.reps[0]

	// What checkOfAVersion moves: the check of the version for vulnerabilities at its publish. The repository claims the names it holds,
	// which are internal and matched with no advisory unless its settings say otherwise (R-VULN-010).
	synced := time.Now().UTC().Truncate(time.Second).Add(-3 * time.Hour)
	syncedNPM(w, synced)
	w.mustAPI("PATCH", "/api/v1/projects/"+strings.Replace(npmLocal, "/", "/repositories/", 1), http.StatusOK,
		map[string]any{"vulnerabilities": map[string]any{"matchPublicAdvisories": "always"}},
		"If-Match", "*", "Content-Type", "application/merge-patch+json")

	// A publish reaches both within the builder's debounce (5 s), its run and a poll.
	start := time.Now()
	w.publishNPM("plain-lib", "1.0.0")
	testenv.WaitFor(t, "plain-lib at both Bastions", 30*time.Second, func() bool { return listed(t, b, "plain-lib") && listed(t, v, "plain-lib") })
	t.Logf("the publish reached both Bastions after %s", time.Since(start).Round(100*time.Millisecond))
	entry, ok, err := b.srv.Catalogue().Package(mustFind(t, b, "plain-lib"))
	if err != nil || !ok {
		t.Fatalf("the package: %v %v", ok, err)
	}
	if d, ok, err := b.srv.Catalogue().Document(context.Background(), iface.CataloguePath{Kind: iface.CatalogueVersion, Package: entry.ID, Version: "1.0.0"}.String()); err != nil || !ok || d.Size == 0 {
		t.Fatalf("the version's document: %v %v", ok, err)
	}
	if st := b.srv.Catalogue().State(); !st.Ready || !st.Kept || v.srv.Catalogue().State().Kept {
		t.Fatalf("the states: bucket %+v, volume %+v", st, v.srv.Catalogue().State())
	}
	t.Run("R-BAS-118 R-BAS-120 the web interface answers its addresses and names nothing of the main installation", func(t *testing.T) {
		walkWebInterface(t, b, entry.ID)
	})
	markOfAVersion(t, w, b, entry.ID)
	checkOfAVersion(t, w, b, entry.ID, synced)
	crawlWebInterface(t, w, b)
	t.Run("R-BAS-125 a provider is found by a resource of its documentation", func(t *testing.T) {
		w := w.at(t)
		terraformDocumentation(t, w, b)
	})
	t.Run("R-BAS-124 a module's submodule and example are read at the Bastion", func(t *testing.T) { terraformModuleViews(t, b) })

	// The link cut: both serve on with the time of their last confirmation.
	w.front.SetDown(true)
	failed := func(r *replica) bool {
		return sumMetric(r.metrics(t), metrics.CatalogueSyncTotal, `outcome="failed"`) > 0
	}
	testenv.WaitFor(t, "a failed round at both Bastions", 20*time.Second, func() bool { return failed(b) && failed(v) })
	confirmed := b.srv.Catalogue().ConfirmedAt()
	time.Sleep(1500 * time.Millisecond) // more than a poll
	if got := b.srv.Catalogue().ConfirmedAt(); !got.Equal(confirmed) || !listed(t, b, "plain-lib") || !listed(t, v, "plain-lib") {
		t.Fatalf("with the link cut: confirmedAt %s (was %s), listed %v %v", got, confirmed, listed(t, b, "plain-lib"), listed(t, v, "plain-lib"))
	}

	// A replica of the bucket restarted during the cut serves the stored state; one whose volume was removed is not ready.
	b.stop(t)
	nb := bucket.start(t, bucket.dir, bucket.o, 1)
	if st := nb.srv.Catalogue().State(); !st.Ready || st.ConfirmedAt.IsZero() || st.ConfirmedAt.After(confirmed) || !listed(t, nb, "plain-lib") {
		t.Fatalf("the bucket's replica restarted during the cut: %+v", st)
	}
	v.stop(t)
	if err := os.RemoveAll(volume.sh.volume); err != nil {
		t.Fatal(err)
	}
	nv := volume.start(t, volume.dir, volume.o, 1)
	if _, _, err := nv.srv.Catalogue().Document(context.Background(), "state"); !errors.Is(err, catalogue.ErrNotReady) {
		t.Fatalf("the volume's replica restarted without its volume: %v", err)
	}

	// The link back: the new replicas confirm; a level lowered to private is hidden soon after the builder's run.
	w.front.SetDown(false)
	testenv.WaitFor(t, "the restarted replicas confirmed", 30*time.Second, func() bool {
		return nb.srv.Catalogue().ConfirmedAt().After(confirmed) && nv.srv.Catalogue().State().Ready && listed(t, nv, "plain-lib")
	})
	start = time.Now()
	w.mustAPI("PUT", "/api/v1/projects/"+testenv.DefaultProject+"/visibility", 200, map[string]any{"level": "private"}, "If-Match", "*")
	testenv.WaitFor(t, "plain-lib hidden at both Bastions", 30*time.Second, func() bool { return !listed(t, nb, "plain-lib") && !listed(t, nv, "plain-lib") })
	t.Logf("the lowered level was hidden at both Bastions after %s", time.Since(start).Round(100*time.Millisecond))
}

// walkWebInterface reads what a visitor's browser reads of the package plain-lib through the web interface's own addresses
// (R-BAS-118, W-35's P9): its page, the search, the lookup, its versions, its version, the state, its repository's facts, the
// search of its repository and the repository's page (R-BAS-132), the formats and their clients (R-BAS-129), each answered 200, then the version's file through the download
// link its page carries (R-BAS-107), and scans every status line, header and body for the main installation (W-35's B.13): its
// host, the address the Bastion reaches it at, and a path of its management API. The web interface's own `/ui/` paths are the
// Bastion's and are not scanned for.
func walkWebInterface(t *testing.T, r *replica, id string) {
	t.Helper()
	var names []string
	for _, n := range r.mainNames {
		if !strings.Contains(n, "/ui/") {
			names = append(names, n)
		}
	}
	version := "/ui/data/v1/packages/" + id + "/versions/1.0.0"
	var versionBody []byte
	for _, p := range []string{
		"/ui/en/projects/" + testenv.DefaultProject + "/packages/npm/plain-lib",
		"/ui/data/v1/state", "/ui/data/v1/legal?locale=de",
		"/ui/data/v1/packages?q=plain-lib", "/ui/data/v1/packages/lookup?format=npm&name=plain-lib",
		"/ui/data/v1/packages/" + id, "/ui/data/v1/packages/" + id + "/versions", version,
		// The project view (R-BAS-132): a repository's own facts and the search of its own index, and the crawler's repository page.
		"/ui/data/v1/repositories/" + npmLocal, "/ui/data/v1/packages?repository=" + npmLocal, "/ui/en/projects/" + strings.Replace(npmLocal, "/", "/repositories/", 1),
		// The formats Set up client offers (R-BAS-129): the main installation's own, through the catalogue.
		"/ui/data/v1/formats",
	} {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.client+p, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = baseHost
		res, err := clientHTTP.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d %s", p, res.StatusCode, body)
		}
		if p == version {
			versionBody = body
		}
		if p == "/ui/data/v1/formats" && !bytes.Contains(body, []byte(`{"id":"npm","displayName":"npm"}`)) {
			t.Errorf("GET %s does not name npm's client: %s", p, body)
		}
		if strings.Contains(p, "repository=") && !bytes.Contains(body, []byte(`"plain-lib"`)) {
			t.Errorf("GET %s does not list plain-lib: %s", p, body)
		}
		var head strings.Builder
		for k, vs := range res.Header {
			head.WriteString(k + ": " + strings.Join(vs, ", ") + "\n")
		}
		for _, n := range names {
			if strings.Contains(head.String(), n) || bytes.Contains(body, []byte(n)) {
				t.Errorf("GET %s: the answer of the web interface names the main installation (%q)", p, n)
			}
		}
	}
	downloadFromVersionPage(t, r, versionBody)
}

// markOfAVersion reads what the malware mark of a public version says at the Bastion (malware-scanning.md R-MAL-042, api-and-ui.md
// R-UI-258): with a set in use and the version's tarball checked with it (both written by SQL, as the job and the import write them; the
// job is not part of this suite), the next run of the builder carries today's set into the catalogue's state, the Bastion answers it in
// the main installation's shape without the time of its import and the engine, and the version's page reads Checked with the
// signatures then from the version's state: the set in use, so under today's signatures. Bytes.
func markOfAVersion(t *testing.T, w *world, r *replica, id string) {
	t.Helper()
	start := time.Now()
	defer func() {
		t.Logf("the malware mark at the Bastion took %s", time.Since(start).Round(100*time.Millisecond))
	}()
	const set = "main-63.daily-28201.bytecode-339"
	w.st.Exec(`UPDATE malware_database SET version = $1, built_at = date_trunc('second', now()) - interval '6 hours',
		imported_at = now() - interval '5 hours', updated_at = now()`, set)
	sha := w.st.Text(`SELECT encode(i.blob_sha256, 'hex') FROM items i WHERE i.kind = 'file' AND i.path LIKE '%plain-lib-1.0.0.tgz' AND i.trashed_at IS NULL`)
	w.st.Exec(`INSERT INTO malware_scan (sha256, state, db_version, db_built_at, holder_repo_id, size, due, scanned_at, scanner, engine_version,
		                          scanner_instance, rank_base)
		VALUES (decode($1, 'hex'), 'clean', $2, (SELECT built_at FROM malware_database), 0, 1, false, now(), 'malware-scanner-clamav', '1.5.5',
		        'quader-malware-scanner-clamav-0', (SELECT built_at FROM malware_database))
		ON CONFLICT (sha256) DO UPDATE SET state = 'clean', db_version = EXCLUDED.db_version, db_built_at = EXCLUDED.db_built_at, due = false,
		        scanned_at = EXCLUDED.scanned_at, scanner = EXCLUDED.scanner, engine_version = EXCLUDED.engine_version,
		        scanner_instance = EXCLUDED.scanner_instance, rank_base = EXCLUDED.rank_base`, sha, set)
	w.runBuilder()

	var today struct {
		Version    *string `json:"version"`
		BuiltAt    *string `json:"builtAt"`
		ImportedAt *string `json:"importedAt"`
		Engine     *string `json:"engine"`
		Scanner    string  `json:"scanner"`
		Cycle      float64 `json:"cycleDays"`
	}
	testenv.WaitFor(t, "today's signatures at the Bastion", 30*time.Second, func() bool {
		a := r.get(t, "/ui/data/v1/malware/signatures", "")
		return a.Status == http.StatusOK && json.Unmarshal(a.Body, &today) == nil && today.Version != nil && *today.Version == set
	})
	if today.BuiltAt == nil || today.ImportedAt != nil || today.Engine != nil || today.Scanner != "malware-scanner-clamav" || today.Cycle != 30 {
		t.Errorf("today's signatures at the Bastion: %+v", today)
	}
	version := "/ui/data/v1/packages/" + id + "/versions/1.0.0"
	var state struct {
		Times map[string]map[string]any `json:"times"`
	}
	testenv.WaitFor(t, "the version's check at the Bastion", 30*time.Second, func() bool {
		a := r.get(t, version+"/state", "")
		return a.Status == http.StatusOK && json.Unmarshal(a.Body, &state) == nil && state.Times["version"]["/malware/database"] == set
	})
	if state.Times["version"]["/malware/databaseBuiltAt"] != *today.BuiltAt || state.Times["version"]["/malware/scannedAt"] == nil {
		t.Errorf("the version's check: %v, today's set built at %s", state.Times["version"], *today.BuiltAt)
	}
	v := r.get(t, version, "")
	if v.Status != http.StatusOK || !bytes.Contains(v.Body, []byte(`"malware":{`)) || !bytes.Contains(v.Body, []byte(`"state":"clean"`)) ||
		bytes.Contains(v.Body, []byte(`"engine"`)) || bytes.Contains(v.Body, []byte("quader-malware-scanner-clamav-0")) {
		t.Errorf("the version at the Bastion: %d %.400s", v.Status, v.Body)
	}

	// The version's row of the package's versions carries its check (malware-scanning.md Q-MAL-133 as revised), so its mark is classed;
	// a rescan that finds the same moves the row's time at the builder's next run, and the version's state with it, so the version's page
	// says the check its row says.
	rowCheck := func() (scannedAt, database string) {
		var page struct {
			Items []struct {
				Malware struct {
					ScannedAt string `json:"scannedAt"`
					Database  string `json:"database"`
				} `json:"malware"`
			} `json:"items"`
		}
		if a := r.get(t, "/ui/data/v1/packages/"+id+"/versions", ""); a.Status != http.StatusOK || json.Unmarshal(a.Body, &page) != nil || len(page.Items) == 0 {
			return "", ""
		}
		return page.Items[0].Malware.ScannedAt, page.Items[0].Malware.Database
	}
	var before string
	testenv.WaitFor(t, "the version's row with its check at the Bastion", 30*time.Second, func() bool {
		at, database := rowCheck()
		before = at
		return at != "" && database == set
	})
	stateBefore := state.Times["version"]["/malware/scannedAt"]
	w.st.Exec(`UPDATE malware_scan SET scanned_at = scanned_at + interval '1 minute' WHERE sha256 = decode($1, 'hex')`, sha)
	w.runBuilder()
	var after string
	testenv.WaitFor(t, "the rescan in the version's row", 30*time.Second, func() bool {
		at, _ := rowCheck()
		after = at
		return at != "" && at != before
	})
	testenv.WaitFor(t, "the rescan in the version's state, as its row says it", 30*time.Second, func() bool {
		a := r.get(t, version+"/state", "")
		return a.Status == http.StatusOK && json.Unmarshal(a.Body, &state) == nil && state.Times["version"]["/malware/scannedAt"] == after
	})
	if state.Times["version"]["/malware/scannedAt"] == stateBefore {
		t.Errorf("the version's state kept the check before the rescan: %v", stateBefore)
	}

	// The package's malware badge at the Bastion (api-and-ui.md R-API-087): its newest version's check under today's set, the main
	// installation's picture of that state, loadable by another site; read from the catalogue at the round after the builder's run.
	badge := "/ui/data/v1/projects/" + strings.Replace(npmLocal, "/", "/repositories/", 1) + "/badges/malware.svg?package=plain-lib"
	want := statusbadge.Render(statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeCurrent}))
	var got reply
	testenv.WaitFor(t, "the malware badge at the Bastion", 30*time.Second, func() bool {
		got = r.get(t, badge, "")
		return got.Status == http.StatusOK && bytes.Equal(got.Body, want.SVG)
	})
	if got.Header.Get("Cross-Origin-Resource-Policy") != "cross-origin" || got.Header.Get("Cache-Control") != "public, max-age=300" {
		t.Errorf("the badge's headers at the Bastion: %v", got.Header)
	}
}

// syncedNPM makes at the time of the last sync of npm's advisory data, which holds no advisory (written by SQL, as the sync writes it; the
// sync is not part of this suite).
func syncedNPM(w *world, at time.Time) {
	w.st.Exec(`INSERT INTO vuln_source_state (source, ecosystem, state, synced_at) VALUES ('osv', 'npm', 'complete', $1)
		ON CONFLICT (source, ecosystem) DO UPDATE SET state = 'complete', synced_at = EXCLUDED.synced_at`, at)
}

// checkOfAVersion moves the last sync of npm's advisory data, which found the same, by two hours: the next run of the builder writes the
// public version's state with the time of the newer check, though it read the report it now reads again a moment ago, the Bastion answers
// it, and its open findings are the document they were (R-BAS-105, Q-BAS-44950). Bytes.
func checkOfAVersion(t *testing.T, w *world, r *replica, id string, synced time.Time) {
	t.Helper()
	start := time.Now()
	defer func() {
		t.Logf("the check for vulnerabilities at the Bastion took %s", time.Since(start).Round(100*time.Millisecond))
	}()
	path := func(k iface.CatalogueKind) string {
		return iface.CataloguePath{Kind: k, Package: id, Version: "1.0.0"}.String()
	}
	checked := func(at time.Time) {
		want := at.UTC().Format(time.RFC3339)
		// The wait reads the replica's catalogue, since the web interface limits a visitor's requests; one request then reads the answer.
		says := func(body []byte) bool {
			var state struct {
				Times map[string]map[string]any `json:"times"`
			}
			return json.Unmarshal(body, &state) == nil && state.Times["vulnerabilities"]["/repositories/0/grade/checkedAt"] == want
		}
		var last []byte
		defer func() {
			if t.Failed() {
				t.Logf("the version's state at the Bastion: %s", last)
			}
		}()
		testenv.WaitFor(t, "the check of "+want+" in the version's state", 30*time.Second, func() bool {
			d, ok, err := r.srv.Catalogue().Document(context.Background(), path(iface.CatalogueVersionState))
			last = d.Raw
			return err == nil && ok && says(d.Raw)
		})
		if a := r.get(t, "/ui/data/v1/"+path(iface.CatalogueVersionState), ""); a.Status != http.StatusOK || !says(a.Body) {
			t.Errorf("the version's state at the Bastion: %d %s, want the check of %s", a.Status, a.Body, want)
		}
	}
	findings := func() string {
		d, ok, err := r.srv.Catalogue().Document(context.Background(), path(iface.CatalogueVulnerabilities))
		if err != nil || !ok {
			t.Fatalf("the version's open findings: %v %v", ok, err)
		}
		return d.SHA256
	}
	checked(synced)
	was := findings()
	syncedNPM(w, synced.Add(2*time.Hour))
	w.runBuilder()
	checked(synced.Add(2 * time.Hour))
	if got := findings(); got != was {
		t.Errorf("a check that found the same wrote the version's open findings again: %s, was %s", got, was)
	}
}

// crawlWebInterface reads the Bastion as a crawler that runs no script does (R-BAS-121, R-BAS-122, W-35's B.11): robots.txt names the
// sitemap on the Bastion's base URL, the sitemap lists the package's page, and the page's own answer carries its name, its README and
// its canonical address; none of it names the main installation, and none of it reaches the main installation: the double in front of
// it records nothing but the Bastion's own interface operations (its polling and the catalogue's sync) meanwhile.
func crawlWebInterface(t *testing.T, w *world, r *replica) {
	t.Helper()
	var names []string
	for _, n := range r.mainNames {
		if !strings.Contains(n, "/ui/") {
			names = append(names, n)
		}
	}
	page := "/ui/en/projects/" + testenv.DefaultProject + "/packages/npm/plain-lib"
	mark := w.front.Mark()
	for p, want := range map[string][]string{
		"/robots.txt":    {"Disallow: /api/\n", "Sitemap: " + baseURL + "/sitemap.xml\n"},
		"/sitemap.xml":   {"<loc>" + baseURL + "/sitemap/0.xml</loc>"},
		"/sitemap/0.xml": {"<loc>" + baseURL + page + "</loc>"},
		page: {
			`<title>plain-lib – Bastion by Quader</title>`, `<link rel="canonical" href="` + baseURL + page + `">`, `<h1>plain-lib</h1>`,
			`<article><h1`, `"@type":"SoftwareApplication"`,
		},
	} {
		req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.client+p, nil)
		if err != nil {
			t.Fatal(err)
		}
		req.Host = baseHost
		res, err := clientHTTP.Do(req)
		if err != nil {
			t.Fatalf("GET %s: %v", p, err)
		}
		body, _ := io.ReadAll(res.Body)
		_ = res.Body.Close()
		if res.StatusCode != http.StatusOK {
			t.Errorf("GET %s = %d %s", p, res.StatusCode, body)
		}
		for _, s := range want {
			if !bytes.Contains(body, []byte(s)) {
				t.Errorf("GET %s lacks %q:\n%s", p, s, body)
			}
		}
		for _, n := range names {
			if bytes.Contains(body, []byte(n)) {
				t.Errorf("GET %s: the answer names the main installation (%q)", p, n)
			}
		}
	}
	for _, rec := range w.front.Since(mark) {
		if !strings.HasPrefix(rec.Path, "/api/v1/bastion/") {
			t.Errorf("a crawler's read reached the main installation: %s %s", rec.Method, rec.Path)
		}
	}
}

// downloadFromVersionPage follows a version page's download link as a visitor's browser does (R-BAS-107, Q-BAS-398): the file's
// contentUrl is the Bastion's package route, never a path of the management API, and it answers the tarball without a credential.
func downloadFromVersionPage(t *testing.T, r *replica, versionDoc []byte) {
	t.Helper()
	var v struct {
		Files []struct {
			ContentURL *string `json:"contentUrl"`
			SHA256     string  `json:"sha256"`
		} `json:"files"`
	}
	if err := json.Unmarshal(versionDoc, &v); err != nil || len(v.Files) == 0 || v.Files[0].ContentURL == nil {
		t.Fatalf("the version page's files: %v %s", err, versionDoc)
	}
	link := *v.Files[0].ContentURL
	if !strings.HasPrefix(link, "/api/npm/"+testenv.DefaultProject+"/") {
		t.Fatalf("the version page's download link is %q, not the Bastion's npm route", link)
	}
	req, err := http.NewRequestWithContext(context.Background(), http.MethodGet, r.client+link, nil)
	if err != nil {
		t.Fatal(err)
	}
	req.Host = baseHost
	res, err := clientHTTP.Do(req)
	if err != nil {
		t.Fatalf("GET %s: %v", link, err)
	}
	body, _ := io.ReadAll(res.Body)
	_ = res.Body.Close()
	if sum := sha256.Sum256(body); res.StatusCode != http.StatusOK || hex.EncodeToString(sum[:]) != v.Files[0].SHA256 {
		t.Fatalf("GET %s = %d, %d bytes of SHA-256 %x, want the file of SHA-256 %s", link, res.StatusCode, len(body), sum, v.Files[0].SHA256)
	}
}

// mustFind is the catalogue ID of a listed package.
func mustFind(t *testing.T, r *replica, name string) string {
	t.Helper()
	page, err := r.srv.Catalogue().Search(catalogue.Query{Q: name})
	if err != nil || len(page.Items) == 0 {
		t.Fatalf("%s is not listed: %v", name, err)
	}
	return page.Items[0].ID
}
