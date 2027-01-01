//go:build integration

package rpmlocal

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5"
	"github.com/klauspost/compress/zstd"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/rpm/rpmtest"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const root = "el10/x86_64"

func (e *env) api(path string) string {
	return "/api/v1/projects/" + project + "/repositories/" + repo + path
}

// unit is a root as the shared index state answers it (R-API-090).
type unit struct {
	Unit         string   `json:"unit"`
	ChangeSeq    int64    `json:"changeSeq"`
	PublishedSeq int64    `json:"publishedSeq"`
	Generation   int64    `json:"generation"`
	State        string   `json:"state"`
	Reason       string   `json:"reason"`
	SignedBy     []string `json:"signedBy"`
}

// units reads the index state, waiting for the root r to reach seq when r is set. A read the handler's bound cut is asked again.
func (e *env) units(r string, seq int64) []unit {
	e.t.Helper()
	p := "/index"
	if r != "" {
		p += "?waitFor=" + url.QueryEscape(r+":"+strconv.FormatInt(seq, 10))
	}
	a, _ := e.st.DoSetup(e.r, http.MethodGet, e.api(p), e.tokC, nil)
	if a.Status != http.StatusOK {
		e.t.Fatalf("index state = %d %s", a.Status, a.Body)
	}
	var body struct{ Units []unit }
	if err := json.Unmarshal(a.Body, &body); err != nil {
		e.t.Fatal(err)
	}
	return body.Units
}

// waitRoot waits until the root has published its current change_seq and returns its unit; a failed build ends the test.
func (e *env) waitRoot(r string) unit {
	e.t.Helper()
	seq := e.changeSeq(r)
	for range 10 {
		for _, u := range e.units(r, seq) {
			if u.Unit == r && u.PublishedSeq >= seq {
				return u
			}
			if u.Unit == r && u.State == "failed" {
				e.t.Fatalf("%s failed: %+v", r, u)
			}
		}
	}
	e.t.Fatalf("%s did not publish change %d", r, seq)
	return unit{}
}

// waitNoBuild waits until no build of the repository runs or waits: a root reads failed before the job of its build has ended.
func (e *env) waitNoBuild() {
	e.t.Helper()
	for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(50 * time.Millisecond) {
		if e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON j.dedup_key = 'index:' || r.id
			WHERE r.key = $1 AND j.state IN ('queued', 'running', 'cancelling')`, repo) == 0 {
			return
		}
	}
	e.t.Fatal("a build of the repository still runs or waits after 30 s")
}

// holdRow changes the row of the package at path in a transaction of its own that stays open, as a write that has stored a row of the
// folder does: whatever writes the row waits until release, which takes the change back.
func (e *env) holdRow(path string) (release func()) {
	e.t.Helper()
	conn, err := pgx.Connect(e.t.Context(), testenv.PgDSN(e.t, e.st.Database()))
	if err != nil {
		e.t.Fatal(err)
	}
	release = sync.OnceFunc(func() { _ = conn.Close(context.Background()) })
	e.t.Cleanup(release)
	for _, sql := range []string{"BEGIN", "UPDATE quader.rpm_packages SET primary_bytes = primary_bytes + 1 WHERE path = '" + path + "'"} {
		if _, err := conn.Exec(e.t.Context(), sql); err != nil {
			e.t.Fatal(err)
		}
	}
	return release
}

// moveWaits waits until the job that moves the packages after a change of the folder depth stands at a row holdRow locked.
func (e *env) moveWaits() {
	e.t.Helper()
	testenv.WaitFor(e.t, "the move at the held row", 20*time.Second, func() bool {
		return e.st.Number(`SELECT count(*) FROM pg_stat_activity WHERE datname = current_database() AND wait_event_type = 'Lock'
			AND query LIKE '%UPDATE rpm_packages%'`) > 0
	})
}

// waitRetried is waitRoot after a build a test made fail: until the job's retry has published, the unit may read failed.
func (e *env) waitRetried(r string) {
	e.t.Helper()
	seq := e.changeSeq(r)
	for deadline := time.Now().Add(time.Minute); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
		for _, u := range e.units(r, seq) {
			if u.Unit == r && u.PublishedSeq >= seq {
				return
			}
		}
	}
	e.t.Fatalf("%s did not publish change %d within a minute", r, seq)
}

// repomd is a root's repomd.xml as a client reads it.
type repomd struct {
	Revision int64 `xml:"revision"`
	Data     []struct {
		Type     string `xml:"type,attr"`
		Checksum string `xml:"checksum"`
		Location struct {
			Href string `xml:"href,attr"`
		} `xml:"location"`
	} `xml:"data"`
}

func (m repomd) href(typ string) string {
	for _, d := range m.Data {
		if d.Type == typ {
			return d.Location.Href
		}
	}
	return ""
}

// metadata reads a root's repomd.xml, checks its signature against signing-key.asc and every file it names against its checksum.
func (e *env) metadata(r string) (repomd, []byte) {
	e.t.Helper()
	a := e.get(e.tokC, r+"/repodata/repomd.xml")
	if a.Status != http.StatusOK || a.Header.Get("Cache-Control") != "private, no-cache" || a.Header.Get("Last-Modified") == "" {
		e.t.Fatalf("%s/repodata/repomd.xml = %d %v", r, a.Status, a.Header)
	}
	var m repomd
	if err := xml.Unmarshal(a.Body, &m); err != nil {
		e.t.Fatal(err)
	}
	sig := e.get(e.tokC, r+"/repodata/repomd.xml.asc")
	if _, err := openpgp.VerifyDetached(a.Body, sig.Body, e.certs(), e.dbNow(), openpgp.DefaultLimits()); err != nil {
		e.t.Fatalf("repomd.xml.asc of %s: %v", r, err)
	}
	for _, d := range m.Data {
		f := e.get(e.tokC, r+"/"+d.Location.Href)
		sum := sha256.Sum256(f.Body)
		if f.Status != http.StatusOK || hex.EncodeToString(sum[:]) != d.Checksum || f.Header.Get("Cache-Control") != "private, max-age=31536000, immutable" {
			e.t.Fatalf("%s/%s = %d, checksum %x, %q", r, d.Location.Href, f.Status, sum, f.Header.Get("Cache-Control"))
		}
	}
	return m, a.Body
}

var locationRE = regexp.MustCompile(`<location href="([^"]+)"/>`)

// listed are the hrefs a root's current primary lists, sorted.
func (e *env) listed(r string) []string {
	e.t.Helper()
	m, _ := e.metadata(r)
	a := e.get(e.tokC, r+"/"+m.href("primary"))
	zr, err := zstd.NewReader(bytes.NewReader(a.Body))
	if err != nil {
		e.t.Fatal(err)
	}
	defer zr.Close()
	doc, err := io.ReadAll(zr)
	if err != nil {
		e.t.Fatal(err)
	}
	var out []string
	for _, s := range locationRE.FindAllSubmatch(doc, -1) {
		out = append(out, string(s[1]))
	}
	slices.Sort(out)
	return out
}

func (e *env) dbNow() time.Time {
	e.t.Helper()
	return time.Unix(e.st.Number(`SELECT extract(epoch from now())::bigint`), 0).UTC()
}

// certs are the certificates signing-key.asc serves.
func (e *env) certs() []openpgp.Certificate {
	e.t.Helper()
	a := e.get(e.tokC, "signing-key.asc")
	cs, err := openpgp.ParseCertificates(a.Body, e.dbNow(), openpgp.DefaultLimits())
	if a.Status != http.StatusOK || err != nil {
		e.t.Fatalf("signing-key.asc = %d: %v", a.Status, err)
	}
	return cs
}

// verifiesWith reports whether a root's repomd.xml.asc verifies with the certificate c alone.
func (e *env) verifiesWith(r string, c openpgp.Certificate) bool {
	e.t.Helper()
	md, sig := e.get(e.tokC, r+"/repodata/repomd.xml"), e.get(e.tokC, r+"/repodata/repomd.xml.asc")
	_, err := openpgp.VerifyDetached(md.Body, sig.Body, []openpgp.Certificate{c}, e.dbNow(), openpgp.DefaultLimits())
	return err == nil
}

func small(name string) []byte {
	return rpmtest.Build(rpmtest.Spec{Name: name, Version: "1.0", Release: "1", Arch: "noarch", Summary: name})
}

// TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot: without a primary key an upload publishes nothing and the root
// says no_signing_key, at once also to a wait (R-API-090); with it a build lists the packages of the root at any depth below it in files named by their SHA-256, signs
// repomd.xml by the primary key, dated at least 30 s before the database's time and later than the previous revision; repomd.xml.key is
// signing-key.asc; HEAD answers the length; a reader of one package reads its file but neither repomd.xml nor its signature; a group file is listed as group and group_zst, an advisory file until it is deleted, a
// module file of another kind is refused; a deleted package leaves the next primary and a restore lists it again; a superseded primary
// stays readable; a next key is served beside the primary while the primary alone signs, and after its promotion the new primary signs
// (R-RPM-005, R-RPM-006, R-RPM-008, R-RPM-011, R-RPM-012, R-RPM-013, R-RPM-014); on an endpoint whose rule exposes quader-hello below
// 2.0 a root's metadata list 1.0 and not 2.0, signed by the repository's key, and serve no attached document (R-RPM-029). One
// installation, packages of a few hundred bytes.
func TestR_RPM_005_R_RPM_006_R_RPM_008_R_RPM_011_TheMetadataOfALocalRoot(t *testing.T) {
	e := newEnv(t)
	const hello, world = root + "/hello-1.0-1.noarch.rpm", root + "/sub/dir/world-1.0-1.noarch.rpm"

	t.Run("without a primary key nothing is published", func(t *testing.T) {
		e := e.at(t)
		status(t, e.put(e.tokA, world, small("world")), http.StatusCreated, "")
		a := e.put(e.tokA, hello, small("hello"))
		status(t, a, http.StatusCreated, "")
		var ans struct{ ChangeSeq int64 }
		if err := json.Unmarshal(a.Body, &ans); err != nil || ans.ChangeSeq != e.changeSeq(root) {
			t.Fatalf("the answer %s, want the root's change_seq %d", a.Body, e.changeSeq(root))
		}
		var u unit
		for range 40 {
			if us := e.units("", 0); len(us) == 1 && us[0].State == "failed" {
				u = us[0]
				break
			}
			time.Sleep(100 * time.Millisecond)
		}
		if u.Reason != "no_signing_key" {
			t.Fatalf("the root's state %+v, want failed with no_signing_key", u)
		}
		status(t, e.get(e.tokC, root+"/repodata/repomd.xml"), http.StatusNotFound, "not_found")
	})

	t.Run("a wait for the failed root ends at once while no build is due", func(t *testing.T) {
		e := e.at(t)
		// The job that ends a retired root waits under the repository's key for rpm.metadata_keep (Q-RPM-46): it is no build this wait can
		// see. The next step's key moves it to now, and its wait goes on to the publish.
		e.waitNoBuild()
		e.st.Exec(`INSERT INTO job (id, kind, queue, run_at, max_attempts, dedup_key, dedup_mode, target_kind, target_key)
			SELECT gen_random_uuid(), 'rpm-index', 'index', now() + interval '1 hour', 5, 'index:' || id, 'coalesce', 'repository', id::text
			  FROM repositories WHERE key = $1`, repo)
		seq := e.changeSeq(root)
		start := time.Now() // a wait that is held ends at nine tenths of the stack's handler bound of 5 s
		us := e.units(root, seq)
		if took := time.Since(start); len(us) != 1 || us[0].State != "failed" || us[0].Reason != "no_signing_key" || took > 3*time.Second {
			t.Fatalf("the wait answered %+v after %s, want failed with no_signing_key at once", us, took)
		}
	})

	var first repomd
	t.Run("a build lists the root's packages and signs repomd.xml by the primary key", func(t *testing.T) {
		e := e.at(t)
		e.primaryKey()
		u := e.waitRoot(root)
		if u.State != "current" || len(u.SignedBy) != 1 {
			t.Fatalf("the root's state %+v", u)
		}
		if got := e.listed(root); !slices.Equal(got, []string{"hello-1.0-1.noarch.rpm", "sub/dir/world-1.0-1.noarch.rpm"}) {
			t.Fatalf("primary lists %v", got)
		}
		var body []byte
		first, body = e.metadata(root)
		if now := e.dbNow().Unix(); first.Revision > now-30 {
			t.Errorf("the revision %d is not 30 s before the database's time %d", first.Revision, now)
		}
		key, asc := e.get(e.tokC, root+"/repodata/repomd.xml.key"), e.get(e.tokC, "signing-key.asc")
		if !bytes.Equal(key.Body, asc.Body) {
			t.Error("repomd.xml.key is not signing-key.asc")
		}
		head := e.send(http.MethodHead, base+root+"/repodata/repomd.xml", e.tokC, nil)
		if head.Status != http.StatusOK || head.Header.Get("Content-Length") != strconv.Itoa(len(body)) {
			t.Errorf("HEAD repomd.xml = %d, Content-Length %q, want %d", head.Status, head.Header.Get("Content-Length"), len(body))
		}
		// A signed index is refused whole to a caller whose read depends on the package, its signature with it, and the refusal names
		// no package (authorization.md Q-AUTHZ-457); the package the caller reads is served.
		for _, p := range []string{root + "/repodata/repomd.xml", root + "/repodata/repomd.xml.asc"} {
			a := e.get(e.tokN, p)
			if a.Status != http.StatusNotFound || bytes.Contains(a.Body, []byte("hello")) || bytes.Contains(a.Body, []byte("world")) {
				t.Errorf("%s for a reader of hello alone: %d %s, want 404 naming no package", p, a.Status, a.Body)
			}
		}
		status(t, e.get(e.tokN, hello), http.StatusOK, "")
		status(t, e.get(e.tokN, world), http.StatusNotFound, "")
	})

	comps := []byte("<?xml version=\"1.0\"?>\n<comps><group><id>core</id><packagelist><packagereq>hello</packagereq></packagelist></group></comps>\n")
	t.Run("documents and a delete are listed in the next generation", func(t *testing.T) {
		e := e.at(t)
		updates := []byte("<?xml version=\"1.0\"?>\n<updates><update type=\"bugfix\"><id>Q-1</id></update></updates>\n")
		status(t, e.put(e.tokA, root+"/comps.xml", comps), http.StatusCreated, "")
		status(t, e.put(e.tokA, root+"/updateinfo.xml", updates), http.StatusCreated, "")
		status(t, e.put(e.tokA, root+"/modules.yaml", []byte("---\ndocument: other\nversion: 1\n")), http.StatusUnprocessableEntity, "rpm_document_invalid")
		status(t, e.send(http.MethodDelete, base+hello, e.tokA, nil), http.StatusNoContent, "")
		e.waitRoot(root)
		m, _ := e.metadata(root)
		if m.href("group") == "" || m.href("group_zst") == "" || m.href("updateinfo") == "" || m.Revision <= first.Revision {
			t.Fatalf("repomd.xml names %+v at revision %d after %d", m.Data, m.Revision, first.Revision)
		}
		if g := e.get(e.tokC, root+"/"+m.href("group")); !bytes.Equal(g.Body, comps) {
			t.Error("the group file is not the uploaded comps.xml")
		}
		if got := e.listed(root); !slices.Equal(got, []string{"sub/dir/world-1.0-1.noarch.rpm"}) {
			t.Fatalf("after the delete primary lists %v", got)
		}
	})

	t.Run("a restore lists the package again, a deleted document goes", func(t *testing.T) {
		e := e.at(t)
		status(t, e.send(http.MethodDelete, base+root+"/updateinfo.xml", e.tokA, nil), http.StatusNoContent, "")
		if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		e.waitRoot(root)
		if m, _ := e.metadata(root); m.href("updateinfo") != "" || m.href("group") == "" {
			t.Fatalf("repomd.xml names %+v", m.Data)
		}
		if got := e.listed(root); len(got) != 2 {
			t.Fatalf("after the restore primary lists %v", got)
		}
		status(t, e.get(e.tokC, root+"/"+first.href("primary")), http.StatusOK, "")
	})

	t.Run("a next key is announced, then promoted", func(t *testing.T) {
		e := e.at(t)
		old := e.certs()
		if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys, e.admin, map[string]any{"generate": true}); !testenv.SetupDone(t, a, cut, "signing_key_state") {
			t.Fatalf("create the next key: %d %s", a.Status, a.Body)
		}
		e.waitRoot(root)
		both := e.certs()
		if len(old) != 1 || len(both) != 2 {
			t.Fatalf("signing-key.asc holds %d keys before and %d after the next key, want 1 and 2", len(old), len(both))
		}
		next := both[slices.IndexFunc(both, func(c openpgp.Certificate) bool { return c.Fingerprint != old[0].Fingerprint })]
		if !e.verifiesWith(root, old[0]) || e.verifiesWith(root, next) {
			t.Fatal("while the next key is announced the primary alone signs")
		}
		if key := e.get(e.tokC, root+"/repodata/repomd.xml.key"); !bytes.Equal(key.Body, e.get(e.tokC, "signing-key.asc").Body) {
			t.Error("repomd.xml.key is not signing-key.asc")
		}
		if a, cut := e.st.DoSetup(e.r, http.MethodPost, keys+"/promote", e.admin, nil); !testenv.SetupDone(t, a, cut, "signing_key_state") {
			t.Fatalf("promote: %d %s", a.Status, a.Body)
		}
		e.waitRoot(root)
		if !e.verifiesWith(root, next) || e.verifiesWith(root, old[0]) {
			t.Fatal("after the promotion the new primary alone signs")
		}
	})

	t.Run("R-RPM-029 an endpoint with rules lists and serves what it exposes, signed by the repository's key", func(t *testing.T) {
		e := e.at(t)
		const other = "el10/aarch64"
		for _, v := range []string{"1.0", "2.0"} {
			body := rpmtest.Build(rpmtest.Spec{Name: "quader-hello", Version: v, Release: "1", Arch: "noarch", Summary: "hello"})
			status(t, e.put(e.tokA, other+"/quader-hello-"+v+"-1.noarch.rpm", body), http.StatusCreated, "")
		}
		// 1:1.5-1, above 2.0 in rpm's order, under a file name that carries no epoch.
		later := rpmtest.Build(rpmtest.Spec{Name: "quader-hello", Version: "1.5", Release: "1", Arch: "noarch", Summary: "hello", Epoch: 1, HasEpoch: true})
		status(t, e.put(e.tokA, other+"/quader-hello-1.5-1.noarch.rpm", later), http.StatusCreated, "")
		e.waitRoot(other)
		sa := e.st.ServiceAccount("customer-acme")
		e.st.Policy("rpm-customer", []string{"read"}, []string{repo}, sa)
		tok := e.st.Token(sa, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := `{"name":"hello-below-2","repository":"` + project + "/" + repo + `","packages":{"include":["quader-hello"]},"versions":{"range":"<2.0"}}`
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		customers := func(p string) testenv.Answer {
			t.Helper()
			return e.customers(tok, p, "Quader-Authz-Min-Epoch", epoch)
		}
		md := customers(other + "/repodata/repomd.xml")
		if md.Status != http.StatusOK || md.Header.Get("Cache-Control") != "private, no-cache" {
			t.Fatalf("repomd.xml on customers: %d %v %s", md.Status, md.Header, md.Body)
		}
		sig := customers(other + "/repodata/repomd.xml.asc")
		if _, err := openpgp.VerifyDetached(md.Body, sig.Body, e.certs(), e.dbNow(), openpgp.DefaultLimits()); err != nil {
			t.Fatalf("the endpoint's repomd.xml.asc does not verify with the repository's key: %v", err)
		}
		if key := customers("signing-key.asc"); !bytes.Equal(key.Body, e.get(e.tokC, "signing-key.asc").Body) {
			t.Fatal("signing-key.asc on customers is not the repository's key the setup's gpgkey names")
		}
		var m repomd
		if err := xml.Unmarshal(md.Body, &m); err != nil {
			t.Fatal(err)
		}
		if m.href("group") != "" || len(m.Data) != 3 {
			t.Fatalf("the endpoint's repomd.xml names %+v, want primary, filelists and other", m.Data)
		}
		var listed []string
		for _, d := range m.Data {
			f := customers(other + "/" + d.Location.Href)
			sum := sha256.Sum256(f.Body)
			if f.Status != http.StatusOK || hex.EncodeToString(sum[:]) != d.Checksum {
				t.Fatalf("%s on customers: %d, checksum %x, want %s", d.Location.Href, f.Status, sum, d.Checksum)
			}
			if d.Type == "primary" {
				zr, err := zstd.NewReader(bytes.NewReader(f.Body))
				if err != nil {
					t.Fatal(err)
				}
				doc, err := io.ReadAll(zr)
				zr.Close()
				if err != nil {
					t.Fatal(err)
				}
				for _, s := range locationRE.FindAllSubmatch(doc, -1) {
					listed = append(listed, string(s[1]))
				}
			}
		}
		if !slices.Equal(listed, []string{"quader-hello-1.0-1.noarch.rpm"}) {
			t.Fatalf("the endpoint's primary lists %v, want quader-hello 1.0 alone", listed)
		}
		if got := e.listed(other); len(got) != 3 {
			t.Fatalf("the default endpoint's primary lists %v, want every version", got)
		}
		status(t, customers(other+"/quader-hello-1.0-1.noarch.rpm"), http.StatusOK, "")
		for _, p := range []string{other + "/quader-hello-2.0-1.noarch.rpm", other + "/quader-hello-1.5-1.noarch.rpm", root + "/comps.xml"} {
			if a := customers(p); a.Status != http.StatusNotFound {
				t.Errorf("%s on customers: %d, want 404", p, a.Status)
			}
		}
		// The raw files and their listing hold the same packages (R-EP-014).
		raw := func(p string) testenv.Answer {
			t.Helper()
			return e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, p, tok, nil, "Quader-Authz-Min-Epoch", epoch)
		}
		status(t, raw(files+other+"/quader-hello-1.0-1.noarch.rpm"), http.StatusOK, "")
		if a := raw(files + other + "/quader-hello-1.5-1.noarch.rpm"); a.Status != http.StatusNotFound {
			t.Errorf("1:1.5-1 under /files/: %d, want the 404 of a missing file", a.Status)
		}
		list := raw("/api/v1/projects/" + project + "/repositories/" + repo + "/children?recursive=true&folders=false")
		if list.Status != http.StatusOK || !bytes.Contains(list.Body, []byte("quader-hello-1.0-1.noarch.rpm")) ||
			bytes.Contains(list.Body, []byte("quader-hello-1.5-1")) || bytes.Contains(list.Body, []byte("quader-hello-2.0-1")) {
			t.Errorf("the listing on customers: %d %s, want quader-hello 1.0 alone", list.Status, list.Body)
		}
	})
}

// TestR_RPM_012_BuildsUnderLoadAndAStoppedBuild: fifty uploads in parallel into one root are all listed after fewer builds than
// uploads; a build stopped before its commit leaves the previous generation served byte for byte and its retry publishes (R-RPM-012).
// One installation, fifty-one packages of a few hundred bytes.
func TestR_RPM_012_BuildsUnderLoadAndAStoppedBuild(t *testing.T) {
	e := newEnv(t)
	e.primaryKey()

	t.Run("fifty uploads in parallel are fewer builds", func(t *testing.T) {
		e := e.at(t)
		var wg sync.WaitGroup
		errs := make(chan error, 50)
		for i := range 50 {
			wg.Add(1)
			go func() {
				defer wg.Done()
				name := fmt.Sprintf("p%02d", i)
				if a := e.send(http.MethodPut, base+root+"/"+name+"-1.0-1.noarch.rpm", e.tokA, small(name)); a.Status != http.StatusCreated {
					errs <- fmt.Errorf("%s: %d %s", name, a.Status, a.Body)
				}
			}()
		}
		wg.Wait()
		close(errs)
		for err := range errs {
			t.Fatal(err)
		}
		u := e.waitRoot(root)
		if got := e.listed(root); len(got) != 50 {
			t.Fatalf("primary lists %d packages, want 50", len(got))
		}
		if u.Generation >= 50 {
			t.Errorf("%d generations for fifty uploads", u.Generation)
		}
	})

	t.Run("a stopped build leaves the previous generation", func(t *testing.T) {
		e := e.at(t)
		_, before := e.metadata(root)
		x := e.r.App.RPMIndexer()
		if x == nil {
			t.Fatal("no index builder is bound")
		}
		var mu sync.Mutex
		stopped := 0
		read := make(chan struct{})
		var once sync.Once
		x.BeforeCommit = func(string) error {
			mu.Lock()
			first := stopped == 0
			stopped++
			mu.Unlock()
			if first {
				return errors.New("injected fault")
			}
			<-read
			return nil
		}
		t.Cleanup(func() {
			once.Do(func() { close(read) })
			x.BeforeCommit = nil
		})
		status(t, e.put(e.tokA, root+"/late-1.0-1.noarch.rpm", small("late")), http.StatusCreated, "")
		for deadline := time.Now().Add(30 * time.Second); time.Now().Before(deadline); time.Sleep(200 * time.Millisecond) {
			mu.Lock()
			n := stopped
			mu.Unlock()
			if n > 0 {
				break
			}
		}
		if now := e.get(e.tokC, root+"/repodata/repomd.xml"); !bytes.Equal(now.Body, before) {
			t.Error("repomd.xml changed although the build stopped before its commit")
		}
		once.Do(func() { close(read) })
		e.waitRetried(root)
		if got := e.listed(root); len(got) != 51 {
			t.Errorf("after the retry primary lists %d packages", len(got))
		}
	})
}

// TestR_RPM_002_AChangeOfTheFolderDepth: a depth above which a package lies is refused naming how many; a depth that every package
// allows is saved beside an upload that read the old one, which is then refused and stores nothing, and beside an open write into the
// folder, behind which the move of the packages waits. Until the move has ended the old root's metadata stand and no build publishes the new root; an upload and a restore go to the new root, and a <NEVRA> that has not moved yet is refused there.
// Then the new root lists every package, and the old root's files stay until rpm.metadata_keep has passed. A move that fails publishes
// nothing and says so on the new root, and the next build goes on with it. A build that fails beside a root to retire is tried again within
// seconds (R-RPM-002, R-RPM-010, R-RPM-012, R-RPM-013). One installation, five packages of a few hundred bytes.
func TestR_RPM_002_AChangeOfTheFolderDepth(t *testing.T) {
	e := newEnv(t)
	e.primaryKey()
	status(t, e.put(e.tokA, root+"/hello-1.0-1.noarch.rpm", small("hello")), http.StatusCreated, "")
	status(t, e.put(e.tokA, root+"/sub/dir/world-1.0-1.noarch.rpm", small("world")), http.StatusCreated, "")
	status(t, e.put(e.tokA, root+"/sub/dir/back-1.0-1.noarch.rpm", small("back")), http.StatusCreated, "")
	if a := e.st.Do(e.r, http.MethodDelete, e.api("/items?path=")+url.QueryEscape(root+"/sub/dir/back-1.0-1.noarch.rpm"), e.admin, nil); a.Status != http.StatusNoContent {
		t.Fatalf("delete = %d %s", a.Status, a.Body)
	}
	e.waitRoot(root)
	e.waitNoBuild()
	built := e.waitRoot(root).Generation // one build or several took the four writes
	_, before := e.metadata(root)
	depth := func(d int) testenv.Answer {
		return e.st.Do(e.r, http.MethodPatch, e.api(""), e.admin, map[string]any{"rpm": map[string]any{"depth": d}},
			"Content-Type", "application/merge-patch+json", "If-Match", "*")
	}

	a := depth(3)
	if a.Status != http.StatusConflict || !bytes.Contains(a.Body, []byte("rpm_depth_conflict")) || !bytes.Contains(a.Body, []byte("1 package lies above the depth 3")) {
		t.Fatalf("depth 3 = %d %s", a.Status, a.Body)
	}
	release := e.holdRow(root + "/hello-1.0-1.noarch.rpm")
	late := e.st.HeldAt("package_versions", func() testenv.Answer {
		return e.put(e.tokA, root+"/late-1.0-1.noarch.rpm", small("late"))
	})
	if a := depth(1); a.Status != http.StatusOK {
		t.Fatalf("depth 1 beside an open upload = %d %s", a.Status, a.Body)
	}
	status(t, late(), http.StatusConflict, "rpm_depth_conflict")
	if n := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE '%late-1.0-1%'`); n != 0 {
		t.Errorf("the refused upload left %d files", n)
	}
	e.moveWaits()
	if now := e.get(e.tokC, root+"/repodata/repomd.xml"); now.Status != http.StatusOK || !bytes.Equal(now.Body, before) {
		t.Errorf("the old root's repomd.xml while the packages move = %d", now.Status)
	}
	status(t, e.put(e.tokA, "el10/hello-1.0-1.noarch.rpm", small("hello")), http.StatusConflict, "rpm_nevra_exists")
	status(t, e.put(e.tokA, "el10/new-1.0-1.noarch.rpm", small("new")), http.StatusCreated, "")
	if a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.admin, map[string]any{"operationId": e.operation()}); a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"restored":1`)) {
		t.Errorf("the restore while the packages move = %d %s", a.Status, a.Body)
	}
	if n := e.rows("a.root = 'el10' AND a.state = 'live'"); n != 2 {
		t.Errorf("%d packages lie in the new root while the others move, want the uploaded and the restored one", n)
	}
	if us := e.units("", 0); len(us) != 2 || us[0].Unit != "el10" || us[0].State != "pending" || us[0].Generation != 0 || us[1].Generation != built {
		t.Errorf("the roots while the packages move: %+v, want el10 pending without a generation and the old root still at its generation %d", us, built)
	}
	release()
	e.waitRoot("el10")
	e.sumsHold("the move")
	want := []string{
		"new-1.0-1.noarch.rpm", "x86_64/hello-1.0-1.noarch.rpm", "x86_64/sub/dir/back-1.0-1.noarch.rpm", "x86_64/sub/dir/world-1.0-1.noarch.rpm",
	}
	got := e.listed("el10")
	slices.Sort(got)
	if !slices.Equal(got, want) {
		t.Fatalf("el10's primary lists %v, want %v", got, want)
	}
	status(t, e.get(e.tokC, root+"/repodata/repomd.xml"), http.StatusOK, "")
	if us := e.units("", 0); len(us) != 1 || us[0].Unit != "el10" {
		t.Fatalf("the index state lists %+v, want el10 alone", us)
	}

	// A package that cannot move holds the build back: the new root says so, and the root the clients read stands.
	_, before = e.metadata("el10")
	e.st.Exec(`ALTER TABLE rpm_packages ADD COLUMN kept_xml bytea`)
	e.st.Exec(`UPDATE rpm_packages SET kept_xml = primary_xml, primary_xml = '\x00' WHERE name = 'world'`)
	if a := depth(0); a.Status != http.StatusOK {
		t.Fatalf("depth 0 = %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the root that says its build failed", 20*time.Second, func() bool {
		us := e.units("", 0)
		return len(us) > 0 && us[0].Unit == "" && us[0].State == "failed" && us[0].Reason == "build_error"
	})
	if now := e.get(e.tokC, "el10/repodata/repomd.xml"); now.Status != http.StatusOK || !bytes.Equal(now.Body, before) {
		t.Errorf("the old root's repomd.xml after a move that failed = %d", now.Status)
	}
	status(t, e.get(e.tokC, "repodata/repomd.xml"), http.StatusNotFound, "")
	e.st.Exec(`UPDATE rpm_packages SET primary_xml = kept_xml WHERE name = 'world'`)

	// rpm.metadata_keep passes for the first root; a reindex moves the packages and ends it.
	e.st.Exec(`UPDATE rpm_roots SET retired_at = now() - interval '2 hours' WHERE retired_at IS NOT NULL`)
	if a := e.st.Do(e.r, http.MethodPost, e.api("/reindex"), e.admin, nil); a.Status >= 300 {
		t.Fatalf("reindex = %d %s", a.Status, a.Body)
	}
	e.waitRetried("")
	if n := e.rows("a.root = ''"); n != 4 {
		t.Errorf("%d of the 4 packages lie at the top at the depth 0", n)
	}
	e.sumsHold("the move after a failure")
	testenv.WaitFor(t, "the end of the old root after rpm.metadata_keep", 20*time.Second, func() bool {
		return e.get(e.tokC, root+"/repodata/repomd.xml").Status == http.StatusNotFound
	})

	// A build that retires a root and fails another is tried again within seconds; the one that succeeds enqueues the retired root's end.
	jobs := func(cond string) int64 {
		return e.st.Number(`SELECT count(*) FROM job j JOIN repositories r ON j.dedup_key = 'index:' || r.id WHERE r.key = $1 AND `+cond, repo)
	}
	testenv.WaitFor(t, "the end of the builds", 20*time.Second, func() bool {
		return jobs(`(j.state IN ('running', 'cancelling') OR j.state = 'queued' AND j.run_at < now() + interval '1 minute')`) == 0
	})
	x := e.r.App.RPMIndexer()
	failed := make(chan struct{}, 1)
	failed <- struct{}{}
	x.BeforeCommit = func(string) error {
		select {
		case <-failed:
			return errors.New("injected fault")
		default:
			return nil
		}
	}
	t.Cleanup(func() { x.BeforeCommit = nil })
	if a := depth(1); a.Status != http.StatusOK {
		t.Fatalf("depth 1 = %d %s", a.Status, a.Body)
	}
	testenv.WaitFor(t, "the failed build's retry, its attempt counted and due within seconds", 10*time.Second, func() bool {
		return jobs(`j.state = 'queued' AND j.attempt = 1 AND j.run_at < now() + interval '10 seconds'`) == 1
	})
	if n := e.st.Number(`SELECT count(*) FROM rpm_roots WHERE root = '' AND retired_at IS NOT NULL`); n != 1 {
		t.Errorf("%d retired roots at the top, want the one the depth left", n)
	}
	e.st.Exec(`UPDATE job SET run_at = now() WHERE state = 'queued' AND attempt = 1 AND kind = 'rpm-index'`)
	e.waitRetried("el10")
	testenv.WaitFor(t, "the build that ends the retired root", 10*time.Second, func() bool {
		return jobs(`j.state = 'queued' AND j.attempt = 0 AND j.run_at > now() + interval '1 minute'`) == 1
	})
}
