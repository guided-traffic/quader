//go:build integration

package publocal

import (
	"bytes"
	"context"
	"encoding/json"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// listing is what a test reads of a package's listing.
type listing struct {
	IsDiscontinued bool   `json:"isDiscontinued"`
	ReplacedBy     string `json:"replacedBy"`
	Latest         entry  `json:"latest"`
	Versions       []entry
}

type entry struct {
	Version   string `json:"version"`
	Retracted bool   `json:"retracted"`
	SHA256    string `json:"archive_sha256"`
	Published string `json:"published"`
}

// listingOf reads a package's listing in the repository key as carol, who may read every repository but the public one.
func (e *env) listingOf(key, name string) (int, listing) {
	e.t.Helper()
	a := e.send(http.MethodGet, "/api/pub/"+project+"/"+key+"/api/packages/"+name, e.tokC, nil)
	var l listing
	if a.Status == http.StatusOK {
		if err := json.Unmarshal(a.Body, &l); err != nil {
			e.t.Fatalf("the listing of %s: %v %s", name, err, a.Body)
		}
	}
	return a.Status, l
}

// versionsOf lists a listing's versions as written, each with "!" when it is retracted.
func versionsOf(l listing) string {
	var out []string
	for _, v := range l.Versions {
		s := v.Version
		if v.Retracted {
			s += "!"
		}
		out = append(out, s)
	}
	return strings.Join(out, " ")
}

// upload sends an archive to the private repository's upload as dart pub publish does.
func (e *env) upload(token string, archive []byte) testenv.Answer {
	e.t.Helper()
	body, ct := pubtest.Form(archive)
	return e.send(http.MethodPost, base+"api/packages/versions/upload", token, body, "Content-Type", ct)
}

// declared sends an upload that declares size bytes and waits for 100 Continue before it sends one: a refusal by the declared size
// answers before the body is sent.
func (e *env) declared(token string, size int64) testenv.Answer {
	e.t.Helper()
	origin := e.st.Origin(e.r.Addr("default"))
	req, err := http.NewRequestWithContext(context.Background(), http.MethodPost, origin+base+"api/packages/versions/upload",
		io.LimitReader(zeros{}, size))
	if err != nil {
		e.t.Fatal(err)
	}
	req.Host, req.ContentLength = testenv.DefaultHost, size
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "multipart/form-data; boundary=x")
	req.Header.Set("Expect", "100-continue")
	tr := &http.Transport{DisableKeepAlives: true, ExpectContinueTimeout: 5 * time.Second}
	if strings.HasPrefix(origin, "https:") {
		tr.TLSClientConfig = testenv.TLSConfig(e.t)
	}
	defer tr.CloseIdleConnections()
	res, err := (&http.Client{Timeout: 10 * time.Second, Transport: tr}).Do(req)
	if err != nil {
		e.t.Fatal(err)
	}
	defer res.Body.Close()
	b, _ := io.ReadAll(res.Body)
	return testenv.Answer{Status: res.StatusCode, Header: res.Header, Body: b}
}

type zeros struct{}

func (zeros) Read(p []byte) (int, error) {
	clear(p)
	return len(p), nil
}

// TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue: dart pub publish's repeat and every refusal of its upload as the XML
// the client prints (a bad name, a missing pubspec, other bytes, 413 by a declared size, another owner's package) and the finalize of an
// unknown version; a deploy by path at the archive's own path, listed at once, and refused at another version's path naming its own; a
// retraction through the platform's operation, the listing's retracted and latest, and its undoing; a discontinuation with and without a
// replacement, the package list's filter, and its clearing (R-PUB-009 to R-PUB-012). One installation, about forty requests with archives
// of about a kilobyte; the declared 101 MiB are never sent.
func TestR_PUB_009_To_R_PUB_012_PublishDeployRetractAndDiscontinue(t *testing.T) {
	e := newEnv(t)
	core10, core20 := pubtest.Spec{Name: "acme_core", Version: "1.0.0"}, pubtest.Spec{Name: "acme_core", Version: "2.0.0"}
	e.mustPublish(repo, e.tokA, core10)
	e.mustPublish(repo, e.tokA, core20)

	t.Run("a repeat and every refusal of a publish", func(t *testing.T) {
		e := e.at(t)
		e.mustPublish(repo, e.tokA, core20)
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.published' AND repository = $1 AND details->>'version' = '2.0.0'`,
			project+"/"+repo); n != 1 {
			t.Errorf("a repeat recorded %d publishes of 2.0.0, want 1", n)
		}
		refused(t, e.upload(e.tokA, pubtest.Archive(pubtest.Spec{Name: "Acme-Core", Version: "1.0.0"})), http.StatusBadRequest, "pub_invalid_name")
		refused(t, e.upload(e.tokA, pubtest.Tar(map[string]string{"README.md": "# acme_core\n"})), http.StatusUnprocessableEntity,
			"pub_invalid_archive")
		other, _ := e.publish(repo, e.tokA, pubtest.Spec{Name: "acme_core", Version: "2.0.0", Readme: "other bytes\n"})
		refused(t, other, http.StatusConflict, "pub_version_exists")
		refused(t, e.declared(e.tokA, 101<<20+2<<20), http.StatusRequestEntityTooLarge, "payload_too_large")
		owned, _ := e.publish(repo, e.sat, pubtest.Spec{Name: "acme_core", Version: "3.0.0"})
		refused(t, owned, http.StatusForbidden, "package_owned_by_other_owner")
		refused(t, e.get(e.tokA, "api/packages/versions/finalize/acme_core/9.9.9"), http.StatusNotFound, "not_found")
		if _, l := e.listingOf(repo, "acme_core"); versionsOf(l) != "1.0.0 2.0.0" {
			t.Errorf("after the refusals the listing names %q", versionsOf(l))
		}
	})

	t.Run("a reserved name in another spelling", func(t *testing.T) {
		e := e.at(t)
		e.st.Reserve(e.r, e.admin, repo, "Acme_Kit", "user:carol")
		a, _ := e.publish(repo, e.tokA, pubtest.Spec{Name: "acme_kit", Version: "1.0.0"})
		refused(t, a, http.StatusForbidden, "name_reserved")
	})

	t.Run("a deploy by path", func(t *testing.T) {
		e := e.at(t)
		files := "/files/" + project + "/" + repo + "/"
		dep := pubtest.Spec{Name: "acme_deploy", Version: "1.0.0"}
		if a := e.send(http.MethodPut, files+pubtest.Path(dep), e.tokA, pubtest.Archive(dep)); a.Status != http.StatusCreated {
			t.Fatalf("a deploy at the archive's path: %d %s", a.Status, a.Body)
		}
		if code, l := e.listingOf(repo, "acme_deploy"); code != http.StatusOK || versionsOf(l) != "1.0.0" || l.Latest.Version != "1.0.0" {
			t.Fatalf("the listing after the deploy: %d %+v", code, l)
		}
		for _, p := range []string{"packages/acme_deploy/versions/2.0.0.tar.gz", "other/acme_deploy.tar.gz"} {
			a := e.send(http.MethodPut, files+p, e.tokA, pubtest.Archive(dep))
			var prob struct {
				Code          string `json:"code"`
				CanonicalPath string `json:"canonicalPath"`
			}
			if err := json.Unmarshal(a.Body, &prob); err != nil || a.Status != http.StatusUnprocessableEntity || prob.Code != "content_refused" ||
				prob.CanonicalPath != pubtest.Path(dep) {
				t.Fatalf("a deploy at %s: %d %s", p, a.Status, a.Body)
			}
		}
		if code, l := e.listingOf(repo, "acme_deploy"); code != http.StatusOK || versionsOf(l) != "1.0.0" {
			t.Fatalf("the refused deploys changed the listing: %d %+v", code, l)
		}
	})

	t.Run("retract and undo", func(t *testing.T) {
		e := e.at(t)
		op := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme_core/yank"
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokC, map[string]any{"version": "2.0.0"}); a.Status != http.StatusForbidden {
			t.Fatalf("a retraction by a reader: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"version": "9.9.9"}); a.Status != http.StatusNotFound {
			t.Fatalf("a retraction of a version the repository does not hold: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"version": "2.0.0", "reason": "breaks the build"}); a.Status != http.StatusOK ||
			!bytes.Contains(a.Body, []byte(`"breaks the build"`)) {
			t.Fatalf("the retraction: %d %s", a.Status, a.Body)
		}
		if _, l := e.listingOf(repo, "acme_core"); versionsOf(l) != "1.0.0 2.0.0!" || l.Latest.Version != "1.0.0" {
			t.Fatalf("after the retraction the listing names %q, latest %s", versionsOf(l), l.Latest.Version)
		}
		if a := e.get(e.tokC, pubtest.Path(core20)); a.Status != http.StatusOK || !bytes.Equal(a.Body, pubtest.Archive(core20)) {
			t.Fatalf("the archive of a retracted version: %d", a.Status)
		}
		if a := e.st.Do(e.r, http.MethodDelete, op+"?version=2.0.0", e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the undoing: %d %s", a.Status, a.Body)
		}
		if _, l := e.listingOf(repo, "acme_core"); versionsOf(l) != "1.0.0 2.0.0" || l.Latest.Version != "2.0.0" {
			t.Fatalf("after the undoing the listing names %q, latest %s", versionsOf(l), l.Latest.Version)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'package.metadata_changed' AND repository = $1
			AND details->>'change' IN ('yank', 'unyank')`, project+"/"+repo); n != 2 {
			t.Errorf("%d events of the retraction and its undoing, want 2", n)
		}
	})

	t.Run("discontinue with and without a replacement", func(t *testing.T) {
		e := e.at(t)
		op := "/api/v1/projects/" + project + "/repositories/" + repo + "/packages/acme_core/deprecation"
		filter := "/api/v1/packages?format=pub&deprecated=true"
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"version": "1.0.0"}); a.Status != http.StatusUnprocessableEntity {
			t.Fatalf("a version: %d %s", a.Status, a.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{"alternatePackage": map[string]any{"name": "acme_next"}}); a.Status != http.StatusOK ||
			!bytes.Contains(a.Body, []byte(`"scope":"package"`)) || !bytes.Contains(a.Body, []byte(`"acme_next"`)) {
			t.Fatalf("the discontinuation: %d %s", a.Status, a.Body)
		}
		if _, l := e.listingOf(repo, "acme_core"); !l.IsDiscontinued || l.ReplacedBy != "acme_next" {
			t.Fatalf("the listing after the discontinuation: %+v", l)
		}
		if l := e.st.Do(e.r, http.MethodGet, filter, e.tokC, nil); !bytes.Contains(l.Body, []byte(`"name":"acme_core"`)) {
			t.Errorf("the filter: %d %s", l.Status, l.Body)
		}
		if a := e.st.Do(e.r, http.MethodPut, op, e.tokA, map[string]any{}); a.Status != http.StatusOK {
			t.Fatalf("the discontinuation without a replacement: %d %s", a.Status, a.Body)
		}
		if _, l := e.listingOf(repo, "acme_core"); !l.IsDiscontinued || l.ReplacedBy != "" {
			t.Fatalf("the listing without a replacement: %+v", l)
		}
		if a := e.st.Do(e.r, http.MethodDelete, op, e.tokA, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the clearing: %d %s", a.Status, a.Body)
		}
		if _, l := e.listingOf(repo, "acme_core"); l.IsDiscontinued {
			t.Fatalf("the listing after the clearing: %+v", l)
		}
		if l := e.st.Do(e.r, http.MethodGet, filter, e.tokC, nil); bytes.Contains(l.Body, []byte("acme_core")) {
			t.Errorf("the filter after the clearing: %s", l.Body)
		}
	})
}
