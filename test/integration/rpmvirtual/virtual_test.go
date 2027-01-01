//go:build integration

package rpmvirtual

import (
	"bytes"
	"encoding/json"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/membertag"
	"github.com/guided-traffic/quader/internal/openpgp"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/rpmstub"
)

// below is the folder of a member's packages below a root of the virtual repository (Q-RPM-66): members/<member tag>/.
func (e *env) below(member string) string {
	return "members/" + membertag.Of(e.st.Number(`SELECT id FROM repositories WHERE key = $1`, member)) + "/"
}

// The member paths of the merged primary: below the root, the member's folder and the member's href.
func (e *env) viaLocal(p rpmstub.Package) string {
	return e.below(rLocal) + strings.TrimPrefix(p.File(), shared+"/")
}

func (e *env) viaRemote(p rpmstub.Package) string {
	return e.below(rRemote) + strings.TrimPrefix(p.File(), shared+"/")
}

// sorted are hrefs in the order hrefs and listed give them.
func sorted(want ...string) []string {
	slices.Sort(want)
	return want
}

// hello is a package of the local member's own root.
func hello(n string) (rpmstub.Package, string) {
	p := rpmstub.Package{Name: n, Version: "1.0", Release: "1.el10", Arch: "x86_64"}
	return p, own + "/Packages/" + n + "-1.0-1.el10.x86_64.rpm"
}

const localUpdates = `<?xml version="1.0" encoding="UTF-8"?>
<updates><update from="local" status="final" type="security" version="2"><id>` + rpmstub.Advisory + `</id><title>local</title></update>` +
	`<update from="local" status="final" type="bugfix" version="2"><id>QUADER-LOCAL:0001</id><title>hello</title></update></updates>
`

// signedRepoMD reads a root's repomd.xml and its signature as one generation: a change of a member's settings enqueues the virtual
// repository's build (R-RPM-021), whose new generation can land between the two reads, so the pair is read again until repomd.xml
// is the same before and after its signature.
func signedRepoMD(t *testing.T, get func(string) testenv.Answer, root string) (md, sig []byte) {
	t.Helper()
	for range 5 {
		before, asc, after := get(root+"/repodata/repomd.xml"), get(root+"/repodata/repomd.xml.asc"), get(root+"/repodata/repomd.xml")
		if before.Status == http.StatusOK && asc.Status == http.StatusOK && bytes.Equal(before.Body, after.Body) {
			return before.Body, asc.Body
		}
		time.Sleep(200 * time.Millisecond)
	}
	t.Fatalf("%s/repodata/repomd.xml changed at every read of its signature", root)
	return nil, nil
}

// TestR_RPM_019_R_RPM_020_R_RPM_021_R_RPM_022_AVirtualMergesItsMembersUnderItsOwnKey: one installation, the subtests in order.
func TestR_RPM_019_R_RPM_020_R_RPM_021_R_RPM_022_AVirtualMergesItsMembersUnderItsOwnKey(t *testing.T) {
	e := newEnv(t)
	libfoo, libbar, tool := rpmstub.Packages[0], rpmstub.Packages[1], rpmstub.Packages[2]
	localFoo := pkg(libfoo, "the local libfoo")

	// Before any upload the virtual repository builds the roots of rpm.paths: the stub's root and the one the stub lacks, empty.
	e.waitListed(rVirtual, shared, 20*time.Second, e.viaRemote(libfoo), e.viaRemote(libbar), e.viaRemote(tool))

	t.Run("R-RPM-022 a PUT through the virtual repository is stored in its deployment target", func(t *testing.T) {
		e := e.at(t)
		status(t, e.do(http.MethodPut, rLocal, shared+"/updateinfo.xml", e.admin, []byte(localUpdates)), http.StatusCreated, "")
		// The administrator may shadow the remote member's libfoo (R-REPO-048).
		status(t, e.do(http.MethodPut, rVirtual, libfoo.File(), e.admin, localFoo), http.StatusCreated, "")
		if a := e.get(rLocal, libfoo.File(), e.admin); a.Status != http.StatusOK || !bytes.Equal(a.Body, localFoo) {
			t.Fatalf("the deployment target's libfoo: %d", a.Status)
		}
		// A virtual repository without a deployment target refuses the write (R-REPO-021).
		if a := e.do(http.MethodPut, rNoTgt, libbar.File(), e.admin, pkg(libbar, "x")); a.Status != http.StatusMethodNotAllowed {
			t.Errorf("a PUT to %s: %d %s", rNoTgt, a.Status, a.Body)
		}
	})

	t.Run("R-RPM-018 a path of rpm.paths the upstream lacks settles the shadowing check once", func(t *testing.T) {
		e := e.at(t)
		md := missing + "/repodata/repomd.xml"
		p, path := hello("hello")
		// alice may not shadow: her first publish of a name waits for the remote member's roots of rpm.paths to be known, the root the
		// stub lacks included, and then proceeds because the stub lists no hello.
		a := e.do(http.MethodPut, rLocal, path, e.alice, pkg(p, "hello"))
		for start := time.Now(); a.Status == http.StatusServiceUnavailable && time.Since(start) < 15*time.Second; {
			time.Sleep(200 * time.Millisecond)
			a = e.do(http.MethodPut, rLocal, path, e.alice, pkg(p, "hello"))
		}
		status(t, a, http.StatusCreated, "")
		if n := e.st.Number(`SELECT count(*) FROM rpm_remote_absent_roots t JOIN repositories r ON r.id = t.repo_id WHERE r.key = $1
			AND t.root = $2`, rRemote, missing); n != 1 {
			t.Fatalf("the absent root is recorded %d times", n)
		}
		asked := e.stubGets(md)
		for _, n := range []string{"hello2", "hello3"} {
			p, path := hello(n)
			status(t, e.do(http.MethodPut, rLocal, path, e.alice, pkg(p, n)), http.StatusCreated, "")
		}
		if got := e.stubGets(md); got != asked || asked == 0 {
			t.Errorf("the stub was asked for the missing repomd.xml %d times, then %d; want once more than none and no more", asked, got)
		}
	})

	t.Run("R-RPM-019 the roots of both members, the local <NEVRA> first, and the member paths", func(t *testing.T) {
		e := e.at(t)
		e.waitListed(rVirtual, shared, 20*time.Second, e.viaLocal(libfoo), e.viaRemote(libbar), e.viaRemote(tool))
		var own3 []string
		for _, n := range []string{"hello", "hello2", "hello3"} {
			p, _ := hello(n)
			own3 = append(own3, e.below(rLocal)+"Packages/"+p.Name+"-1.0-1.el10.x86_64.rpm")
		}
		e.waitListed(rVirtual, own, 20*time.Second, own3...)
		if got := e.listed(rVirtual, missing); len(got) != 0 {
			t.Errorf("the root the stub lacks lists %v", got)
		}
		a := e.get(rVirtual, shared+"/"+e.viaLocal(libfoo), e.admin)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, localFoo) || a.Header.Get("Quader-Resolved-From") != rLocal {
			t.Errorf("libfoo by its member path: %d %q", a.Status, a.Header.Get("Quader-Resolved-From"))
		}
		a = e.get(rVirtual, shared+"/"+e.viaRemote(libbar), e.admin)
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(libbar.File())) {
			t.Errorf("libbar by its member path: %d", a.Status)
		}
		status(t, e.get(rVirtual, shared+"/"+e.below(rNoTgt)+strings.TrimPrefix(libbar.File(), shared+"/"), e.admin), http.StatusNotFound, "rpm_not_found")
		if a := e.get(rVirtual, shared+"/.treeinfo", e.admin); a.Status != http.StatusOK || a.Header.Get("Content-Type") != "text/plain; charset=utf-8" {
			t.Errorf(".treeinfo of the remote member: %d %q", a.Status, a.Header.Get("Content-Type"))
		}
		status(t, e.get(rVirtual, shared+"/"+rpmstub.Image, e.admin), http.StatusNotFound, "")
		// The gate: carol reads the virtual repository and the local member, not the remote member.
		status(t, e.get(rVirtual, shared+"/repodata/repomd.xml", e.carol), http.StatusForbidden, "rpm_members_unreadable")
		status(t, e.get(rVirtual, shared+"/repodata/repomd.xml", e.alice), http.StatusOK, "")
	})

	t.Run("R-RPM-020 the advisories and the modules of both members", func(t *testing.T) {
		e := e.at(t)
		updates := string(e.file(rVirtual, shared, "updateinfo"))
		if strings.Count(updates, "<id>"+rpmstub.Advisory+"</id>") != 1 || !strings.Contains(updates, "<title>local</title>") ||
			!strings.Contains(updates, "QUADER-LOCAL:0001") {
			t.Errorf("the merged updateinfo:\n%s", updates)
		}
		if modules := string(e.file(rVirtual, shared, "modules")); !strings.Contains(modules, "name: "+rpmstub.Module) {
			t.Errorf("the merged modules:\n%s", modules)
		}
	})

	// The remote member's rules are an input of the merge, and their change starts it: the periodic look comes once a minute, later than the
	// wait allows. About 3 s, the stub's packages.
	t.Run("R-RPM-019 a package the remote member's delivery rules refuse leaves the list, and returns with the rule's end", func(t *testing.T) {
		e := e.at(t)
		id := e.st.MustPutDeliveryRule(e.r, e.admin, rRemote, testenv.Rule{Kind: "package", Name: tool.Name, Effect: "block"})
		e.waitListed(rVirtual, shared, 20*time.Second, e.viaLocal(libfoo), e.viaRemote(libbar))
		a := e.st.Do(e.r, http.MethodDelete, testenv.ManagementURL(project, rRemote)+"/delivery-rules/"+id, e.admin, nil)
		status(t, a, http.StatusNoContent, "")
		e.waitListed(rVirtual, shared, 20*time.Second, e.viaLocal(libfoo), e.viaRemote(libbar), e.viaRemote(tool))
	})

	t.Run("R-RPM-021 the virtual repository signs with its own key", func(t *testing.T) {
		e := e.at(t)
		md, sig := e.get(rVirtual, shared+"/repodata/repomd.xml", e.admin), e.get(rVirtual, shared+"/repodata/repomd.xml.asc", e.admin)
		if _, err := openpgp.VerifyDetached(md.Body, sig.Body, e.certs(rVirtual), time.Now(), openpgp.DefaultLimits()); err != nil {
			t.Errorf("repomd.xml.asc does not verify with the virtual repository's key: %v", err)
		}
		if _, err := openpgp.VerifyDetached(md.Body, sig.Body, e.certs(rLocal), time.Now(), openpgp.DefaultLimits()); err == nil {
			t.Error("repomd.xml.asc verifies with the local member's key")
		}
	})

	t.Run("R-RPM-019 a reader who may not fill the remote member reads what its cache holds", func(t *testing.T) {
		e := e.at(t)
		// libbar is cached: an earlier subtest read it by its member path; tool is not. With cacheFillAction deploy alice, who reads
		// every member and deploys to the local one alone, may not fill the remote member; the administrator may.
		fill := func(action string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+rRemote, e.admin,
				map[string]any{"remote": map[string]any{"cacheFillAction": action}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
		}
		status(t, fill("deploy"), http.StatusOK, "")
		t.Cleanup(func() { fill("read") })
		alice := func(p string) testenv.Answer { return e.get(rVirtual, p, e.alice) }
		testenv.WaitFor(t, "alice's primary to list the local libfoo and the cached libbar alone", 20*time.Second, func() bool {
			return slices.Equal(hrefs(e.fileBy(alice, shared, "primary")), sorted(e.viaLocal(libfoo), e.viaRemote(libbar)))
		})
		if got, want := e.listed(rVirtual, shared), sorted(e.viaLocal(libfoo), e.viaRemote(libbar), e.viaRemote(tool)); !slices.Equal(got, want) {
			t.Fatalf("the administrator's primary lists %v, want %v", got, want)
		}
		md, sig := signedRepoMD(t, alice, shared)
		if _, err := openpgp.VerifyDetached(md, sig, e.certs(rVirtual), time.Now(), openpgp.DefaultLimits()); err != nil {
			t.Fatalf("alice's repomd.xml.asc does not verify with the virtual repository's key: %v", err)
		}
		if updates := string(e.fileBy(alice, shared, "updateinfo")); !strings.Contains(updates, "<id>"+rpmstub.Advisory+"</id>") {
			t.Errorf("alice's repomd.xml does not lead to the merged updateinfo:\n%s", updates)
		}
		status(t, alice(shared+"/"+e.viaRemote(tool)), http.StatusNotFound, "")
	})

	t.Run("R-RPM-029 an endpoint that does not fill lists a remote member's package once its cache holds it", func(t *testing.T) {
		e := e.at(t)
		// libbar is cached: an earlier subtest read it by its member path on the default endpoint, which fills; tool is not.
		sa := e.st.ServiceAccount("customer-acme")
		e.st.Policy("rpm-customer", []string{"read"}, []string{rVirtual, rLocal, rRemote}, sa)
		tok := e.st.Token(sa, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, `{"name":"rpm-whole","repository":"`+project+"/"+rVirtual+`"}`)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		customers := func(p string) testenv.Answer { return e.customers(tok, rVirtual, p, "Quader-Authz-Min-Epoch", epoch) }
		if got, want := hrefs(e.fileBy(customers, shared, "primary")), sorted(e.viaLocal(libfoo), e.viaRemote(libbar)); !slices.Equal(got, want) {
			t.Fatalf("the endpoint's primary lists %v, want %v", got, want)
		}
		md, sig := signedRepoMD(t, customers, shared)
		if _, err := openpgp.VerifyDetached(md, sig, e.certs(rVirtual), time.Now(), openpgp.DefaultLimits()); err != nil {
			t.Fatalf("the endpoint's repomd.xml.asc does not verify with the virtual repository's key: %v", err)
		}
		status(t, customers(shared+"/"+e.viaRemote(tool)), http.StatusNotFound, "")
		// A fill through the default endpoint brings tool into the remote member's cache; the first repomd.xml after the period lists it.
		status(t, e.get(rVirtual, shared+"/"+e.viaRemote(tool), e.admin), http.StatusOK, "")
		testenv.WaitFor(t, "the endpoint's primary to list tool after the period", 10*time.Second, func() bool {
			return slices.Equal(hrefs(e.fileBy(customers, shared, "primary")), sorted(e.viaLocal(libfoo), e.viaRemote(libbar), e.viaRemote(tool)))
		})
		if a := customers(shared + "/" + e.viaRemote(tool)); a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(tool.File())) {
			t.Fatalf("tool by its member path on the endpoint: %d", a.Status)
		}
		// The raw files hold it too, by the version the remote member's lists give the path.
		raw := "/files/" + project + "/" + rVirtual + "/" + tool.File()
		if a := e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, raw, tok, nil, "Quader-Authz-Min-Epoch", epoch); a.Status != http.StatusOK {
			t.Errorf("tool under /files/ on the endpoint: %d %s", a.Status, a.Body)
		}
		// A package the remote member's lists name no longer stays stored: both routes still serve it, by the version of the stored package.
		unlist := func(from, to string) {
			e.st.Exec(`UPDATE rpm_remote_packages p SET path = $2 FROM repositories r WHERE r.id = p.repo_id AND r.key = $3 AND p.path = $1`, from, to, rRemote)
		}
		unlist(tool.File(), tool.File()+".gone")
		defer unlist(tool.File()+".gone", tool.File())
		if a := customers(shared + "/" + e.viaRemote(tool)); a.Status != http.StatusOK {
			t.Errorf("the unlisted tool by its member path on the endpoint: %d %s", a.Status, a.Body)
		}
		if a := e.st.DoAt(e.r.Addr("customers"), customersHost, http.MethodGet, raw, tok, nil, "Quader-Authz-Min-Epoch", epoch); a.Status != http.StatusOK {
			t.Errorf("the unlisted tool under /files/ on the endpoint: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R-RPM-019 a claim of the local member hides the remote member's name", func(t *testing.T) {
		e := e.at(t)
		claims := "/api/v1/projects/" + project + "/repositories/" + rLocal + "/claims"
		a := e.st.Do(e.r, http.MethodPut, claims, e.admin,
			map[string]any{"claims": []map[string]string{{"pattern": libbar.Name, "scope": "members"}}}, "If-Match", "*")
		if a.Status/100 != 2 {
			t.Fatalf("claim = %d %s", a.Status, a.Body)
		}
		e.waitListed(rVirtual, shared, 20*time.Second, e.viaLocal(libfoo), e.viaRemote(tool))
	})

	t.Run("R-RPM-021 a remote member's changed repomd.xml is merged", func(t *testing.T) {
		e := e.at(t)
		if err := e.stub.Publish(true); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { _ = e.stub.Publish(false) })
		testenv.WaitFor(t, "the remote member to serve the new repomd.xml after the period of its metadata", 30*time.Second, func() bool {
			return bytes.Equal(e.get(rRemote, shared+"/repodata/repomd.xml", e.admin).Body, e.stub.File(shared+"/repodata/repomd.xml"))
		})
		e.waitListed(rVirtual, shared, 20*time.Second, e.viaLocal(libfoo), e.viaRemote(tool), e.viaRemote(rpmstub.Added))
	})

	// R-REPO-016, Q-REPO-681: the virtual repository keeps its merged roots, which a reindex builds again. The root of rpm.paths the stub
	// lacks has no member's metadata, so nothing but a full build gives it a new generation; the remote member answers 400.
	t.Run("R-RPM-021 a reindex of the virtual repository merges its roots again", func(t *testing.T) {
		e := e.at(t)
		api := "/api/v1/projects/" + project + "/repositories/"
		status(t, e.st.Do(e.r, http.MethodPost, api+rRemote+"/reindex", e.admin, nil), http.StatusUnprocessableEntity, "")
		before := e.generation(missing)
		a := e.st.Do(e.r, http.MethodPost, api+rVirtual+"/reindex", e.admin, nil)
		var ref struct {
			Job struct{ ID, Kind string } `json:"job"`
		}
		if status(t, a, http.StatusAccepted, ""); json.Unmarshal(a.Body, &ref) != nil || ref.Job.Kind != "rpm-index" {
			t.Fatalf("the reindex's job: %s", a.Body)
		}
		testenv.WaitFor(t, "the reindex's job to succeed", 15*time.Second, func() bool {
			return e.st.Text(`SELECT state::text FROM job WHERE id = $1`, ref.Job.ID) == "succeeded"
		})
		if after := e.generation(missing); after <= before {
			t.Errorf("the generation of %s is %d after the reindex, %d before", missing, after, before)
		}
	})

	// The remote member is offline and never read a root of rpm.paths: the root is built without it, alice's first publish of a name is
	// admitted, and nothing records that the upstream lacks the root, which was not asked (Q-RPM-200, Q-RPM-202). About 1 s, one package.
	t.Run("R-RPM-018 an offline remote member that stores nothing of a root does not hold a first publish", func(t *testing.T) {
		e := e.at(t)
		const unread = "10/Unread/x86_64/os"
		patch := func(repo string, doc map[string]any) {
			t.Helper()
			a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+repo, e.admin, doc,
				"Content-Type", "application/merge-patch+json", "If-Match", "*")
			status(t, a, http.StatusOK, "")
		}
		patch(rRemote, map[string]any{"remote": map[string]any{"availability": map[string]any{"mode": "offline"}}})
		patch(rVirtual, map[string]any{"rpm": map[string]any{"paths": []string{shared, unread}}})
		p, path := hello("hello-offline")
		status(t, e.do(http.MethodPut, rLocal, path, e.alice, pkg(p, "offline")), http.StatusCreated, "")
		testenv.WaitFor(t, "the root to be built without the offline member", 20*time.Second, func() bool {
			return e.st.Number(`SELECT count(*) FROM rpm_roots t JOIN repositories r ON r.id = t.repo_id
				WHERE r.key = $1 AND t.root = $2 AND t.generation > 0`, rVirtual, unread) == 1
		})
		if n := e.st.Number(`SELECT count(*) FROM rpm_remote_absent_roots WHERE root = $1`, unread); n != 0 {
			t.Errorf("%d records say the upstream lacks %s, which was not asked", n, unread)
		}
		if n := e.stubGets(unread + "/repodata/repomd.xml"); n != 0 {
			t.Errorf("the offline remote asked the stub for the root %d times", n)
		}
	})
}

// generation is the published generation of a root of the virtual repository, as its index state reads it (R-API-090).
func (e *env) generation(root string) int64 {
	e.t.Helper()
	a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+rVirtual+"/index", e.admin, nil)
	var state struct {
		Units []struct {
			Unit       string `json:"unit"`
			Generation int64  `json:"generation"`
		} `json:"units"`
	}
	if a.Status != http.StatusOK || json.Unmarshal(a.Body, &state) != nil {
		e.t.Fatalf("the index state of %s: %d %s", rVirtual, a.Status, a.Body)
	}
	for _, u := range state.Units {
		if u.Unit == root {
			return u.Generation
		}
	}
	e.t.Fatalf("the index state of %s has no unit %s: %s", rVirtual, root, a.Body)
	return 0
}
