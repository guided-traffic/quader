//go:build integration

package pubvirtual

import (
	"bytes"
	"encoding/json"
	"fmt"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/pub/pubtest"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pubstub"
)

// Integration, area pubvirtual: one installation, two local members and a remote member of the stub in two virtual repositories, one with
// the first local member as its deployment target, and a third over the first member and a remote whose upstream does not answer (R-PUB-018,
// R-PUB-019, R-PUB-020, R-PUB-022). Four package versions of about a kilobyte on the stub and four uploaded in the test. The subtests run in
// order: the restricted caller reads what the first stored.
func TestR_PUB_018_R_PUB_019_AVirtualRepositoryMergesItsMembers(t *testing.T) {
	e := newEnv(t)
	// demo 1.0.0 in both local members and the stub, with different bytes, and 1.5.0 in the second member. The administrator manages the
	// members, so the shadowing check lets these first publishes pass.
	first100 := spec(demo, "1.0.0", "the first member's")
	for _, u := range []struct {
		repo string
		s    pubtest.Spec
	}{{first, first100}, {second, spec(demo, "1.0.0", "the second member's")}, {second, spec(demo, "1.5.0", "")}} {
		if a := e.upload(u.repo, e.admin, u.s); a.Status != http.StatusNoContent {
			t.Fatalf("the upload of %s %s to %s: %d %.300s", u.s.Name, u.s.Version, u.repo, a.Status, a.Body)
		}
	}
	path := "api/packages/" + demo

	t.Run("R-PUB-018 each version comes from the first member that has it, its archive from that member", func(t *testing.T) {
		e := e.at(t)
		l := read(t, e.get(all, path, e.admin), demo)
		if l.versions() != "1.0.0 1.5.0 2.0.0 3.0.0" || l.Latest.Version != "3.0.0" {
			t.Fatalf("the virtual lists %s, latest %s; want 1.0.0 1.5.0 2.0.0 3.0.0, latest 3.0.0", l.versions(), l.Latest.Version)
		}
		for i, want := range map[int][]byte{0: pubtest.Archive(first100), 2: stubVersion(demo, "2.0.0").Body} {
			v := l.Versions[i]
			p := pubtest.Path(spec(demo, v.Version, ""))
			if !strings.HasSuffix(v.ArchiveURL, at(all, p)) || v.ArchiveSHA256 != pubtest.SHA256(want) {
				t.Errorf("%+v, want the address on the virtual repository and the SHA-256 %s", v, pubtest.SHA256(want))
			}
			if a := e.get(all, p, e.admin); a.Status != http.StatusOK || !bytes.Equal(a.Body, want) {
				t.Errorf("the archive of %s: %d, %d bytes, want the member's that lists it", v.Version, a.Status, len(a.Body))
			}
		}
		if n := e.requests(pubstub.KindArchive, demo+"-1.0.0.tar.gz"); n != 0 {
			t.Errorf("the stub was asked %d times for 1.0.0's archive, which a local member holds", n)
		}
	})

	t.Run("R-PUB-018 a caller sees what the members let them read", func(t *testing.T) {
		e := e.at(t)
		if l := read(t, e.get(all, path, e.carol), demo); l.versions() != "1.0.0 1.5.0 2.0.0" || l.Latest.Version != "2.0.0" {
			t.Errorf("who may not fill the remote reads %s, latest %s; want the locals' versions and the stored 2.0.0", l.versions(), l.Latest.Version)
		}
		if l := read(t, e.get(all, path, e.erin), demo); l.versions() != "1.0.0 2.0.0" {
			t.Errorf("who may not read 1.5.0 in the second member reads %s, want 1.0.0 2.0.0", l.versions())
		}
		if a := e.get(all, pubtest.Path(spec(demo, "1.5.0", "")), e.erin); a.Status != http.StatusNotFound {
			t.Errorf("the archive the listing leaves out: %d, want 404", a.Status)
		}
		if l := read(t, e.get(all, path, e.dave), demo); l.versions() != "1.0.0" {
			t.Errorf("who reads the first member alone reads %s, want 1.0.0", l.versions())
		}
	})

	t.Run("R-PUB-019 a publish through the virtual repository lands in its deployment target", func(t *testing.T) {
		e := e.at(t)
		var where struct {
			URL string `json:"url"`
		}
		a := e.get(all, "api/packages/versions/new", e.dave)
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &where) != nil || !strings.HasSuffix(where.URL, at(all, "api/packages/versions/upload")) {
			t.Fatalf("versions/new: %d %.300s, want the upload's address on the virtual repository", a.Status, a.Body)
		}
		finalize := "api/packages/versions/finalize/" + claimed + "/1.0.0"
		a = e.upload(all, e.dave, spec(claimed, "1.0.0", ""))
		if a.Status != http.StatusNoContent || !strings.HasSuffix(a.Header.Get("Location"), at(all, finalize)) {
			t.Fatalf("the upload: %d %q %.300s, want 204 with the finalize on the virtual repository", a.Status, a.Header.Get("Location"), a.Body)
		}
		if a := e.get(all, finalize, e.dave); a.Status != http.StatusOK || !strings.Contains(string(a.Body), claimed+" 1.0.0 is published in "+project+"/"+all+".") {
			t.Errorf("the finalize: %d %.300s", a.Status, a.Body)
		}
		if l := read(t, e.get(first, "api/packages/"+claimed, e.dave), claimed); l.versions() != "1.0.0" {
			t.Errorf("the deployment target lists %s, want 1.0.0", l.versions())
		}
		if a := e.upload(all, e.carol, spec(claimed, "1.1.0", "")); a.Status != http.StatusForbidden {
			t.Errorf("the upload of who may not deploy to the target: %d %.300s, want 403", a.Status, a.Body)
		}
	})

	t.Run("R-PUB-018 R-PUB-020 a claimed package is served from the member that claims it, its public advisories withheld", func(t *testing.T) {
		e := e.at(t)
		l := read(t, e.get(all, "api/packages/"+claimed, e.admin), claimed)
		if l.versions() != "1.0.0" || l.AdvisoriesUpdated != nil {
			t.Errorf("the virtual lists %s, advisories %v; want the published 1.0.0 alone and none", l.versions(), l.AdvisoriesUpdated)
		}
		if n := e.requests(pubstub.KindListing, "/"+claimed); n != 0 {
			t.Errorf("the stub was asked %d times for the claimed package", n)
		}
		if a := e.get(all, "api/packages/"+claimed+"/advisories", e.admin); a.Status != http.StatusNotFound {
			t.Errorf("the claimed package's advisories: %d %.300s, want 404", a.Status, a.Body)
		}
	})

	t.Run("R-PUB-020 the virtual repository answers the advisories over the union", func(t *testing.T) {
		e := e.at(t)
		asked := time.Now()
		if l := read(t, e.get(all, path, e.admin), demo); l.AdvisoriesUpdated == nil || !pubstub.QuadersAdvisoriesTime(*l.AdvisoriesUpdated, asked) {
			t.Errorf("the listing's advisoriesUpdated %v, want Quader's", l.AdvisoriesUpdated)
		}
		var got struct {
			Advisories []struct {
				Affected []struct {
					Versions []string `json:"versions"`
				} `json:"affected"`
			} `json:"advisories"`
		}
		a := e.get(all, path+"/advisories", e.admin)
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &got) != nil || len(got.Advisories) != 1 || len(got.Advisories[0].Affected) != 1 ||
			!slices.Equal(got.Advisories[0].Affected[0].Versions, []string{"1.0.0", "1.5.0"}) {
			t.Errorf("the advisories: %d %.600s, want one affecting 1.0.0 and 1.5.0", a.Status, a.Body)
		}
	})

	t.Run("R-PUB-019 a virtual repository without a deployment target refuses a publish", func(t *testing.T) {
		e := e.at(t)
		want := project + "/" + readOnly + " has no deployment target; publish to a local repository."
		for what, a := range map[string]testenv.Answer{
			"versions/new": e.get(readOnly, "api/packages/versions/new", e.admin),
			"the upload":   e.upload(readOnly, e.admin, spec(claimed, "1.1.0", "")),
		} {
			if a.Status != http.StatusMethodNotAllowed || !strings.Contains(string(a.Body), want) || a.Header.Get("Allow") != "GET, HEAD" {
				t.Errorf("%s: %d, Allow %q, %.300s, want 405 and %q", what, a.Status, a.Header.Get("Allow"), a.Body, want)
			}
		}
	})

	t.Run("R-PUB-018 a member whose upstream does not answer leaves a partial listing", func(t *testing.T) {
		e := e.at(t)
		a := e.get(broken, path, e.admin)
		if l := read(t, a, demo); l.versions() != "1.0.0" || !strings.Contains(a.Header.Get("Cache-Status"), "detail=partial") {
			t.Errorf("the listing holds %s, Cache-Status %q; want 1.0.0 marked partial", l.versions(), a.Header.Get("Cache-Status"))
		}
		if a := e.get(broken, "api/packages/demo_absent", e.admin); a.Status != http.StatusBadGateway {
			t.Errorf("a package only the failed member could hold: %d %.300s, want 502", a.Status, a.Body)
		}
	})

	t.Run("R-PUB-022 an endpoint lists the versions of the union its range admits", func(t *testing.T) {
		e := e.at(t)
		acme := e.st.ServiceAccount("customer-acme")
		e.st.Policy("pub-customer", []string{"read"}, []string{first, second, remote, all}, acme)
		tok := e.st.Token(acme, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		rule := fmt.Sprintf(`{"name":"demo-1","repository":%q,"packages":{"include":[%q],"exclude":[]},`+
			`"versions":{"include":[],"exclude":[],"range":">=1.1.0 <3.0.0"},"prereleases":false}`, project+"/"+all, demo)
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		a = e.onCustomers(tok, at(all, path), epoch)
		if l := read(t, a, demo); l.versions() != "1.5.0 2.0.0" || l.Latest.Version != "2.0.0" || a.Header.Get("Quader-Resolved-From") != "" {
			t.Errorf("customers lists %s, latest %s, headers %v; want 1.5.0 2.0.0 and no member named", l.versions(), l.Latest.Version, a.Header)
		}
		for v, want := range map[string]int{"1.5.0": http.StatusOK, "3.0.0": http.StatusNotFound} {
			if a := e.onCustomers(tok, at(all, pubtest.Path(spec(demo, v, ""))), epoch); a.Status != want {
				t.Errorf("the archive of %s on customers: %d %.200s, want %d", v, a.Status, a.Body, want)
			}
		}
		if n := e.requests(pubstub.KindArchive, demo+"-3.0.0.tar.gz"); n != 0 {
			t.Errorf("the stub was asked %d times for the archive the endpoint hides", n)
		}
	})
}
