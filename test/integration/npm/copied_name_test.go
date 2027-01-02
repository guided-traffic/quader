//go:build integration

package npm

import (
	"encoding/json"
	"net/http"
	"net/url"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/items"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// ownedByToo makes alice, who holds deploy and no manage, an owner of a package beside the manage holder who copied it.
func (r *renv) ownedByToo(rep *testenv.Replica, repo, name string) {
	r.t.Helper()
	path := "/api/v1/projects/it/repositories/" + repo + "/packages/" + escapeName(name) + "/owners"
	if a := r.st.Do(rep, http.MethodPost, path, r.tokL, map[string]any{"owner": "user:alice"}); a.Status >= 300 {
		r.t.Fatalf("alice becomes an owner of %s: %d %s", name, a.Status, a.Body)
	}
}

// inFront is what the one version of a copy says of the remote repository's package it stands in front of (Q-REPO-219780): each virtual
// repository with its remote member, and "claimed" where the target claims the name; "" without the note.
func inFront(res copyResult) string {
	if len(res.Versions) != 1 || len(res.Versions[0].Notes) != 1 || res.Versions[0].Notes[0].Code != items.NoteShadowsRemote {
		return ""
	}
	var said []string
	f := res.Versions[0].Notes[0].InFront
	for _, p := range f.Pairs {
		said = append(said, p.Virtual, p.Remote)
	}
	if f.Claimed {
		said = append(said, "claimed")
	}
	return strings.Join(said, " ")
}

// releases removes the automatic claim of a name the repository holds versions of as its settings do (R-UI-087): who manages it reads
// which remote repository the virtual one then asks, a deploy holder does not, and the removal that says the same names is confirmed once.
func (r *renv) releases(rep *testenv.Replica, repo, name, virtual, remote string) {
	r.t.Helper()
	path := "/api/v1/projects/it/repositories/" + repo + "/claims"
	var said struct {
		Released *struct {
			Holds, Asked, More bool
			Pairs              []repository.InFrontPair
		}
	}
	if a := r.st.Do(rep, http.MethodGet, path+"?release="+name, r.tokA, nil); a.Status != http.StatusOK || strings.Contains(string(a.Body), "released") {
		r.t.Errorf("a deploy holder's read: %d %s", a.Status, a.Body)
	}
	a := r.st.Do(rep, http.MethodGet, path+"?release="+name, r.tokL, nil)
	if err := json.Unmarshal(a.Body, &said); err != nil || a.Status != http.StatusOK || a.Header.Get("ETag") != "" || said.Released == nil ||
		!said.Released.Holds || !said.Released.Asked || !slices.Contains(said.Released.Pairs, repository.InFrontPair{Virtual: virtual, Remote: remote}) {
		r.t.Fatalf("the read of a holder of manage: %d %s, %v", a.Status, a.Body, err)
	}
	body := map[string]any{"claims": []any{}, "removeAuto": []string{name}}
	a = r.st.Do(rep, http.MethodPut, path, r.tokL, body, "If-Match", "*")
	var refusal struct {
		Code, Confirmation string
		Shadowed           []string
	}
	if err := json.Unmarshal(a.Body, &refusal); err != nil || a.Status != http.StatusConflict || refusal.Code != "shadowing_unconfirmed" || !slices.Equal(refusal.Shadowed, []string{name}) {
		r.t.Fatalf("the removal: %d %s, %v", a.Status, a.Body, err)
	}
	if a = r.st.Do(rep, http.MethodPut, path+"?confirmShadowing="+url.QueryEscape(refusal.Confirmation), r.tokL, body, "If-Match", "*"); a.Status != http.StatusOK || r.claims(repo, name) != 0 {
		r.t.Fatalf("the confirmed removal: %d %s, %d claims", a.Status, a.Body, r.claims(repo, name))
	}
}

// TestR_REPO_048_TheFirstOwnVersionOfACopiedNameIsAFirstPublish: a name a local repository holds only as copies of versions the remote
// beside it fetched is not its own yet, so its first version that is none runs the shadowing check and claims the name as a first publish
// does, a publish as well as the copy of a version published elsewhere, which the target's copier does not see, and the restore of an own one, where the repository claims names by itself;
// further copies and restores of fetched versions claim nothing and pass as before, and a name with an own version is not checked again (R-REPO-023). The refusal says so. A deploy
// holder copies out of the remote beside the target, where no other remote serves the name, and a virtual repository over both asks about
// own names alone; what the copy tagged latest is not that virtual repository's (Q-REPO-233980). The switch of the repository to a priority
// member asks about the copied name alone (Q-REPO-249710). One web and one worker replica, under twenty tarballs of a few hundred bytes, about 6 s past the stack.
func TestR_REPO_048_TheFirstOwnVersionOfACopiedNameIsAFirstPublish(t *testing.T) {
	r := newRemoteEnv(t, remoteOptions{})
	rep := r.start(1)[0]
	r.st.Start(t, testenv.ReplicaOptions{Name: "worker", Role: "worker"})
	const held = "only as copies of versions a remote repository fetched"
	const follows = "with the automatic claim only the versions stored here"

	t.Run("R_REPO_023 a publish", func(t *testing.T) {
		r := r.at(t)
		const name = "acme-patched"
		r.copiedBeside(rep, name, "1.0.0", "2.0.0", "3.0.0")
		r.ownedByToo(rep, rClaims, name)
		r.copyFetched(rep, r.tokA, name, "2.0.0", rClaims)

		a := r.publish(rep, rClaims, r.tokA, pkg{Name: name, Version: "1.0.1"})
		if a.Status != http.StatusForbidden || code(t, a) != "shadows_remote_package" || !strings.Contains(string(a.Body), held) || !strings.Contains(string(a.Body), follows) {
			t.Fatalf("a deploy holder: %d %s", a.Status, a.Body)
		}
		if v, c, i := r.versions(rClaims, name), r.claims(rClaims, name), r.itemCount(rClaims, name+"/-/"+name+"-1.0.1.tgz"); v != 2 || c != 0 || i != 0 {
			t.Fatalf("the refused publish left %d versions, %d claims and %d tarballs", v, c, i)
		}
		shadowed := r.events("repository.remote_package_shadowed", name, "")
		// The one who manages the repository is told where the version stands in front of the remote's package, this once; nobody is told of it
		// in a refusal (Q-REPO-219780).
		published := r.publish(rep, rClaims, r.tokL, pkg{Name: name, Version: "1.0.1"})
		if want := `repository="it/` + rClaims + `", claimed, in=("it/` + rClaimed + `";remote="it/` + rRemote + `")`; published.Status != http.StatusCreated ||
			published.Header.Get(repository.InFrontHeader) != want || a.Header.Get(repository.InFrontHeader) != "" {
			t.Errorf("the manage holder's publish: %d, %q, want %q; the refusal: %q", published.Status, published.Header.Get(repository.InFrontHeader), want, a.Header.Get(repository.InFrontHeader))
		}
		if n := r.claims(rClaims, name); n != 1 {
			t.Errorf("%d claims after the manage holder's publish, want 1", n)
		}
		if n := r.events("repository.remote_package_shadowed", name, "") - shadowed; n != 1 {
			t.Errorf("%d repository.remote_package_shadowed events of the publish", n)
		}
		if n := r.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'npm.publish' AND path = $1 AND details->>'claim' LIKE 'created %'`, name); n != 1 {
			t.Errorf("%d npm.publish events name the claim", n)
		}
		doc := r.view(rep, rClaimed, name, r.tokL)
		if vs := versionsOf(t, doc); !slices.Equal(slices.Sorted(slices.Values(vs)), []string{"1.0.0", "1.0.1", "2.0.0"}) {
			t.Errorf("the virtual repository lists %v, want what the local member holds", vs)
		}
		if tgz := r.tarball(rep, rClaimed, name, "3.0.0", r.tokL); tgz.Status != http.StatusNotFound {
			t.Errorf("the upstream's other version through the virtual repository: %d %.300s", tgz.Status, tgz.Body)
		}
		if later := r.publish(rep, rClaims, r.tokA, pkg{Name: name, Version: "1.0.2"}); later.Status != http.StatusCreated || later.Header.Get(repository.InFrontHeader) != "" {
			t.Errorf("a later version: %d, %q", later.Status, later.Header.Get(repository.InFrontHeader))
		}
		r.releases(rep, rClaims, name, "it/"+rClaimed, "it/"+rRemote)
		if vs := slices.Sorted(slices.Values(versionsOf(t, r.view(rep, rClaimed, name, r.tokL)))); !slices.Equal(vs, []string{"1.0.0", "1.0.1", "1.0.2", "2.0.0", "3.0.0"}) {
			t.Errorf("without the claim the virtual repository lists %v, want the remote's other version with them", vs)
		}
	})

	t.Run("R_STOR_019 a copy out of the remote beside", func(t *testing.T) {
		r := r.at(t)
		const name, ours = "acme-beside", "acme-ours"
		for _, p := range [][3]string{{name, "2.0.0", "next"}, {name, "1.0.0", "latest"}, {ours, "9.0.0", "latest"}} {
			if err := r.stub.Publish(p[0], p[1], nil, p[2]); err != nil {
				t.Fatal(err)
			}
		}
		// A deploy holder copies what npm-remote fetched into the repository beside it; its own next number is a first publish.
		r.copyFetched(rep, r.tokA, name, "2.0.0", rClaims)
		if v, n := r.versions(rClaims, name), r.events("repository.remote_package_shadowed", name, ""); v != 1 || n != 0 {
			t.Errorf("a deploy holder's copy left %d versions and %d repository.remote_package_shadowed events", v, n)
		}
		if a := r.publish(rep, rClaims, r.tokA, pkg{Name: name, Version: "2.0.1"}); a.Status != http.StatusForbidden || code(t, a) != "shadows_remote_package" {
			t.Errorf("a deploy holder's own version: %d %s", a.Status, a.Body)
		}
		// The copy's marks are the upstream's version's: the deprecation takes manage, which the version's details say of this repository.
		deprecate := func(tok string) testenv.Answer {
			return r.st.Do(rep, http.MethodPut, "/api/v1/projects/it/repositories/"+rClaims+"/packages/"+name+"/deprecation", tok,
				map[string]any{"version": "2.0.0", "message": "use 3"})
		}
		if a := deprecate(r.tokA); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "takes the right to manage") {
			t.Errorf("a deploy holder's deprecation of the copy: %d %s", a.Status, a.Body)
		}
		if a := deprecate(r.tokL); a.Status != http.StatusOK {
			t.Errorf("a manage holder's deprecation of the copy: %d %s", a.Status, a.Body)
		}
		if a := r.st.Do(rep, http.MethodGet, "/api/v1/packages/"+view.ID("npm", name)+"/versions/2.0.0", r.tokL, nil); strings.Count(string(a.Body), `"upstreamCopy":true`) != 1 {
			t.Errorf("the version's details: %d %s, want one repository with a copy of an upstream's version", a.Status, a.Body)
		}
		// The copy is the target's latest; through the virtual repository latest and the search's version stay the upstream's (R-NPM-031).
		for repo, want := range map[string]string{rClaims: "2.0.0", rClaimed: "1.0.0"} {
			var doc struct {
				Tags map[string]string `json:"dist-tags"`
			}
			if a := r.view(rep, repo, name, r.tokL); json.Unmarshal(a.Body, &doc) != nil || doc.Tags["latest"] != want {
				t.Errorf("latest of %s: %d %v, want %s", repo, a.Status, doc.Tags, want)
			}
			if a := r.get(rep, repo, "-/v1/search?text="+name, r.tokL); !strings.Contains(string(a.Body), `"version":"`+want+`"`) {
				t.Errorf("the search of %s: %d %s, want %s", repo, a.Status, a.Body, want)
			}
		}
		// npm-local stands beside npm-gated and npm-fast too, which serve the name.
		if _, res := r.copyVersion(rep, r.tokA, rRemote, name, "2.0.0", rLocal, false); !slices.Equal(errorCodes(res), []string{"shadows_remote_package"}) || r.versions(rLocal, name) != 0 {
			t.Errorf("a deploy holder's copy beside other remotes: %+v, %d versions", res, r.versions(rLocal, name))
		}
		// A virtual repository over the two asks about the name the local one holds as its own.
		r.publishTo(rep, rClaims, r.tokL, pkg{Name: ours, Version: "1.0.0"})
		a := r.st.Do(rep, http.MethodPost, "/api/v1/projects/it/repositories", r.opsPAT, map[string]any{
			"key": "npm-beside", "class": "virtual", "format": "npm", "virtual": map[string]any{"members": []string{rClaims, rRemote}},
		})
		var refusal struct {
			Code                string
			Shadowed, Unchecked []string
		}
		if err := json.Unmarshal(a.Body, &refusal); err != nil || a.Status != http.StatusConflict || refusal.Code != "shadowing_unconfirmed" ||
			!slices.Contains(refusal.Shadowed, ours) || slices.Contains(append(refusal.Shadowed, refusal.Unchecked...), name) {
			t.Errorf("a virtual repository over both: %d %s, %v", a.Status, a.Body, err)
		}
		// As a priority member the repository hides the remote's other versions of the copied name, so the switch asks about that one alone.
		patch := func(first bool, query string) testenv.Answer {
			return r.st.Do(rep, http.MethodPatch, "/api/v1/projects/it/repositories/"+rClaims+query, r.opsPAT, map[string]any{"priorityMember": first},
				"If-Match", "*", "Content-Type", "application/merge-patch+json")
		}
		var first struct {
			Code, Confirmation  string
			Shadowed, Unchecked []string
		}
		a = patch(true, "")
		if err := json.Unmarshal(a.Body, &first); err != nil || a.Status != http.StatusConflict || first.Code != "shadowing_unconfirmed" ||
			!slices.Equal(first.Shadowed, []string{name}) || len(first.Unchecked) != 0 {
			t.Fatalf("the switch to a priority member: %d %s, %v", a.Status, a.Body, err)
		}
		if a = patch(true, "?confirmShadowing="+url.QueryEscape(first.Confirmation)); a.Status != http.StatusOK {
			t.Errorf("the confirmed switch: %d %s", a.Status, a.Body)
		}
		if a = patch(false, ""); a.Status != http.StatusOK {
			t.Errorf("the switch back: %d %s", a.Status, a.Body)
		}
	})

	t.Run("R_STOR_019 a copy of a version published elsewhere", func(t *testing.T) {
		r := r.at(t)
		const name = "acme-promoted"
		r.copiedBeside(rep, name, "1.0.0")
		r.ownedByToo(rep, rClaims, name)
		r.publishTo(rep, rLocal3, r.tokA, pkg{Name: name, Version: "1.0.1"})
		_, res := r.copyVersion(rep, r.tokA, rLocal3, name, "1.0.1", rClaims, false)
		if codes := errorCodes(res); !slices.Equal(codes, []string{"shadows_remote_package"}) || r.versions(rClaims, name) != 1 || r.claims(rClaims, name) != 0 {
			t.Fatalf("a deploy holder's copy: %+v, %d versions, %d claims", res, r.versions(rClaims, name), r.claims(rClaims, name))
		}
		// The dry run says it as the copy does, which takes a claim with it, and the copy again says nothing more.
		if _, res = r.copyVersion(rep, r.tokL, rLocal3, name, "1.0.1", rClaims, true); inFront(res) != "it/"+rClaimed+" it/"+rRemote+" claimed" {
			t.Errorf("a manage holder's dry run: %+v", res.Versions)
		}
		_, res = r.copyVersion(rep, r.tokL, rLocal3, name, "1.0.1", rClaims, false)
		if got := inFront(res); got != "it/"+rClaimed+" it/"+rRemote+" claimed" {
			t.Errorf("a manage holder's copy says %q", got)
		}
		if len(errorCodes(res)) != 0 || r.versions(rClaims, name) != 2 || r.claims(rClaims, name) != 1 {
			t.Fatalf("a manage holder's copy: %+v, %d versions, %d claims", res, r.versions(rClaims, name), r.claims(rClaims, name))
		}
	})

	t.Run("R_REPO_023 a publish where the repository claims nothing by itself", func(t *testing.T) {
		r := r.at(t)
		const name = "acme-unclaimed"
		r.copiedInto(rep, rLocal, name, "1.0.0")
		r.ownedByToo(rep, rLocal, name)
		a := r.publish(rep, rLocal, r.tokA, pkg{Name: name, Version: "1.0.1"})
		if a.Status != http.StatusForbidden || code(t, a) != "shadows_remote_package" || !strings.Contains(string(a.Body), held) || strings.Contains(string(a.Body), follows) {
			t.Fatalf("a deploy holder: %d %s", a.Status, a.Body)
		}
		r.publishTo(rep, rLocal, r.tokL, pkg{Name: name, Version: "1.0.1"})
		if n := r.claims(rLocal, name); n != 0 {
			t.Errorf("%d claims in a repository that claims nothing by itself", n)
		}
		r.publishTo(rep, rLocal, r.tokA, pkg{Name: name, Version: "1.0.2"})
	})

	// restore brings a tarball of a repository back from the trash can as the token's holder and returns the answer.
	restore := func(t *testing.T, repo, tgz, token string) string {
		t.Helper()
		a := r.st.Do(rep, http.MethodPost, "/api/v1/trash-can/restorations", token, map[string]any{"source": map[string]any{"repository": "it/" + repo, "path": tgz}})
		if a.Status != http.StatusOK {
			t.Fatalf("the restore: %d %s", a.Status, a.Body)
		}
		return string(a.Body)
	}
	remove := func(t *testing.T, repo, tgz string) {
		t.Helper()
		if a := r.st.Do(rep, http.MethodDelete, "/files/it/"+repo+"/"+tgz, r.tokL, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the deletion: %d %s", a.Status, a.Body)
		}
	}
	for repo, want := range map[string]int64{rLocal: 0, rClaims: 1} {
		t.Run("R_STOR_023 a restore of an own version into "+repo, func(t *testing.T) {
			r := r.at(t)
			name := "acme-restored-" + repo
			for _, v := range []string{"1.0.0", "2.0.0"} {
				if err := r.stub.Publish(name, v, nil); err != nil {
					t.Fatal(err)
				}
			}
			r.publishTo(rep, repo, r.tokL, pkg{Name: name, Version: "1.0.1"})
			r.ownedByToo(rep, repo, name)
			tgz := name + "/-/" + name + "-1.0.1.tgz"
			remove(t, repo, tgz)
			r.st.Exec(`DELETE FROM namespace_claims WHERE pattern = $1`, name)
			r.copyFetched(rep, r.tokL, name, "1.0.0", repo)
			if body := restore(t, repo, tgz, r.tokA); !strings.Contains(body, "shadows_remote_package") || r.versions(repo, name) != 1 || r.claims(repo, name) != 0 {
				t.Fatalf("a deploy holder's restore: %s, %d versions, %d claims", body, r.versions(repo, name), r.claims(repo, name))
			}
			body := restore(t, repo, tgz, r.tokL)
			if strings.Contains(body, "shadows_remote_package") || r.versions(repo, name) != 2 {
				t.Fatalf("a manage holder's restore: %s, %d versions", body, r.versions(repo, name))
			}
			// The answer says it as the copy's does, with the claim the restore made (Q-REPO-219780).
			var said struct{ InFront []repository.InFront }
			if err := json.Unmarshal([]byte(body), &said); err != nil || len(said.InFront) != 1 ||
				said.InFront[0].Repository != "it/"+repo || said.InFront[0].Claimed != (want == 1) || len(said.InFront[0].Pairs) == 0 {
				t.Errorf("a manage holder's restore says %+v, %v: %s", said.InFront, err, body)
			}
			a := r.st.Do(rep, http.MethodGet, "/api/v1/projects/it/repositories/"+repo+"/claims?include=auto", r.tokL, nil)
			var got struct {
				Claims []struct{ Pattern, Source string }
			}
			if err := json.Unmarshal(a.Body, &got); err != nil || a.Status != http.StatusOK {
				t.Fatalf("the claims: %d %s", a.Status, a.Body)
			}
			var listed int64
			for _, c := range got.Claims {
				if c.Pattern == name && c.Source == "auto" {
					listed++
				}
			}
			if n := r.claims(repo, name); n != want || listed != want {
				t.Errorf("%d claims of the restored name, %d listed as automatic, want %d", n, listed, want)
			}
		})
	}

	t.Run("R_STOR_023 a restore of an upstream's version", func(t *testing.T) {
		r := r.at(t)
		const name = "acme-fetched-again"
		r.copiedBeside(rep, name, "1.0.0", "2.0.0")
		tgz := name + "/-/" + name + "-1.0.0.tgz"
		remove(t, rClaims, tgz)
		if body := restore(t, rClaims, tgz, r.tokL); r.versions(rClaims, name) != 1 || r.claims(rClaims, name) != 0 {
			t.Errorf("the restore: %s, %d versions, %d claims", body, r.versions(rClaims, name), r.claims(rClaims, name))
		}
	})
}
