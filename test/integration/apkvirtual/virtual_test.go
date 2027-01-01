//go:build integration

package apkvirtual

import (
	"bytes"
	"crypto"
	"crypto/rsa"
	"crypto/x509"
	"encoding/json"
	"encoding/pem"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
	"github.com/guided-traffic/quader/internal/formats/apk/apkfile"
	"github.com/guided-traffic/quader/internal/formats/apk/apkindex"
	"github.com/guided-traffic/quader/internal/formats/apk/apktest"
	"github.com/guided-traffic/quader/test/apkstub"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// indexes reads both indexes of a directory of a repository; verify reports whether the key verifies both.
func (e *env) indexes(repo, dir string) (*apkindex.Index, *adb.Index) {
	e.t.Helper()
	a2, a3 := e.get(repo, dir+"/APKINDEX.tar.gz"), e.get(repo, dir+"/Packages.adb")
	if a2.Status != http.StatusOK || a3.Status != http.StatusOK {
		e.t.Fatalf("the indexes of %s/%s = %d %s, %d %s", repo, dir, a2.Status, a2.Body, a3.Status, a3.Body)
	}
	v2, err := apktest.ReadIndexV2(a2.Body)
	if err != nil {
		e.t.Fatalf("APKINDEX.tar.gz: %v", err)
	}
	v3, err := apktest.ReadIndexV3(a3.Body)
	if err != nil {
		e.t.Fatalf("Packages.adb: %v", err)
	}
	return v2, v3
}

func verifies(v2 *apkindex.Index, v3 *adb.Index, k *rsa.PublicKey) bool {
	_, _, err2 := v2.Verify([]*rsa.PublicKey{k})
	_, err3 := v3.Verify([]crypto.PublicKey{k})
	return err2 == nil && err3 == nil
}

// listed are an index's entries as name-version.
func listed(es []apkfile.Info) []string {
	out := make([]string, len(es))
	for i, p := range es {
		out[i] = p.Name + "-" + p.Version
	}
	slices.Sort(out)
	return out
}

func entry(es []apkfile.Info, name string) apkfile.Info {
	for _, p := range es {
		if p.Name == name {
			return p
		}
	}
	return apkfile.Info{}
}

// stubKey is the stub's public key a.
func (e *env) stubKey() *rsa.PublicKey {
	e.t.Helper()
	block, _ := pem.Decode([]byte(e.stub.KeyPEM("a")))
	pub, err := x509.ParsePKIXPublicKey(block.Bytes)
	if err != nil {
		e.t.Fatal(err)
	}
	return pub.(*rsa.PublicKey)
}

// TestR_APK_018_R_APK_019_AVirtualRepositoryMergesSignsAndServesItsMembers: three packages published through the virtual repository
// reach the local member; both indexes of v3.25/main/x86_64 list the local's packages and the remote's, verify with the virtual
// repository's key and with no member's, list libfoo 1.0-r0 of both members once with the local's identity, and leave out the remote's
// libbar 1.0-r0, whose name the local claims, though it is higher than the local's 0.9-r0; each package is served from the member whose
// entry won, to a caller whose grants name packages from a member they may read it in, without a request for an index; the remote's directory
// the local lacks is its index signed again, its index member byte for byte; on an endpoint whose rule exposes libfoo, tool and tool-doc and that fills no cache, the merge lists libfoo 1.0-r0 and the remote's stored tool 2.0-r0, not
// tool-doc 2.0-r0, which its index lists but it never stored, signed with the virtual repository's key (R-APK-025); the virtual
// repository's index state and reindex answer 422 not_applicable (Q-REPO-682); a second replica serves the merge with the first's bytes
// and date (Q-APK-45390). A first upload and a restore from the trash can are compared with the upstream's indexes (R-REPO-048, Q-STOR-8240).
// One installation, the stub's four packages and those of about 600 bytes built here, two keys of 2048 bits.
func TestR_APK_018_R_APK_019_AVirtualRepositoryMergesSignsAndServesItsMembers(t *testing.T) {
	e := newEnv(t)
	dir := apkstub.MainDir
	ours := map[string][]byte{
		"libfoo-1.0-r0": apktest.Build(apktest.Spec{Name: "libfoo", Version: "1.0-r0", Arch: "x86_64", Origin: "acme", Data: "acme's libfoo\n"}),
		"libbar-0.9-r0": apktest.Package("libbar", "0.9-r0", "x86_64"),
		"mine-1.0-r0":   apktest.Package("mine", "1.0-r0", "x86_64"),
	}

	t.Run("R-APK-019 an upload through the virtual repository reaches its deploy target", func(t *testing.T) {
		e := e.at(t)
		for name, body := range ours {
			if a := e.put(virtual, dir+"/"+name+".apk", body); a.Status != http.StatusCreated {
				t.Fatalf("PUT %s = %d %s", name, a.Status, a.Body)
			}
		}
		e.waitDir(dir)
		v2, _ := e.indexes(local, dir)
		if got := listed(v2.Packages); !slices.Equal(got, []string{"libbar-0.9-r0", "libfoo-1.0-r0", "mine-1.0-r0"}) {
			t.Fatalf("the local member lists %v", got)
		}
	})

	t.Run("R-APK-018 both indexes merge the members, signed with the virtual repository's key", func(t *testing.T) {
		e := e.at(t)
		mine, _ := e.indexes(local, dir)
		v2, v3 := e.indexes(virtual, dir)
		want := []string{"libbar-0.9-r0", "libfoo-1.0-r0", "mine-1.0-r0"}
		if got2, got3 := listed(v2.Packages), listed(v3.Packages); !slices.Equal(got2, want) || !slices.Equal(got3, want) {
			t.Errorf("the virtual repository lists %v and %v, want %v: libfoo once, the remote's claimed libbar 1.0-r0 left out", got2, got3, want)
		}
		if !bytes.Equal(entry(v2.Packages, "libfoo").Hash, entry(mine.Packages, "libfoo").Hash) {
			t.Error("libfoo is listed with the remote's identity, not the first member's")
		}
		if !verifies(v2, v3, &e.virtualKey.PublicKey) || verifies(v2, v3, &e.localKey.PublicKey) || verifies(v2, v3, e.stubKey()) {
			t.Error("the merged indexes verify with a member's key or not with the virtual repository's")
		}
		if v2.Description != project+"/"+virtual+" v3.25/main" {
			t.Errorf("APKINDEX.tar.gz describes itself as %q", v2.Description)
		}
		keys := e.get(virtual, "-/keys/")
		if keys.Status != http.StatusOK || !strings.HasPrefix(string(keys.Body), virtual+"-") {
			t.Errorf("-/keys/ of the virtual repository = %d %s", keys.Status, keys.Body)
		}
		a := e.get(virtual, dir+"/APKINDEX.tar.gz")
		if again := e.get(virtual, dir+"/APKINDEX.tar.gz", "If-None-Match", a.Header.Get("ETag")); again.Status != http.StatusNotModified {
			t.Errorf("a client holding the merge got %d", again.Status)
		}
		// The merge is made at each request: the virtual repository keeps no index of its own, so its index state and its reindex
		// answer 422 not_applicable, and its settings show no section Indexes (Q-REPO-682, R-REPO-016).
		for _, op := range []string{"index", "reindex"} {
			a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+virtual+"/"+op, e.admin, nil)
			if a.Status != http.StatusUnprocessableEntity || !strings.Contains(string(a.Body), "not_applicable") {
				t.Errorf("GET …/%s of the virtual repository = %d %s, want 422 not_applicable", op, a.Status, a.Body)
			}
		}
	})

	t.Run("R-APK-019 a package is served from the member whose entry won", func(t *testing.T) {
		e := e.at(t)
		for file, from := range map[string]string{"libfoo-1.0-r0": local, "mine-1.0-r0": local, "libbar-0.9-r0": local} {
			a := e.get(virtual, dir+"/"+file+".apk")
			if a.Status != http.StatusOK || !bytes.Equal(a.Body, ours[file]) || a.Header.Get("Quader-Resolved-From") != project+"/"+from {
				t.Errorf("%s = %d from %q, want the bytes of %s", file, a.Status, a.Header.Get("Quader-Resolved-From"), from)
			}
		}
		if a := e.get(virtual, dir+"/libbar-1.0-r0.apk"); a.Status != http.StatusNotFound {
			t.Errorf("the remote's claimed libbar-1.0-r0 = %d, want 404", a.Status)
		}
	})

	t.Run("R-APK-019 a caller whose grants name packages reads those packages' files", func(t *testing.T) {
		e := e.at(t)
		read := func(token, repo, p string) testenv.Answer {
			return e.st.Do(e.r, http.MethodGet, "/api/apk/"+project+"/"+repo+"/"+p, token, nil)
		}
		for p, want := range map[string]int{dir + "/libfoo-1.0-r0.apk": http.StatusOK, dir + "/APKINDEX.tar.gz": http.StatusNotFound} {
			if a := read(e.packages, virtual, p); a.Status != want {
				t.Errorf("%s = %d %s, want %d", p, a.Status, a.Body, want)
			}
		}
		// A package the caller may not read answers as one no member holds (R-AUTHZ-009 rule 8).
		sentence := func(version string) (int, string) {
			t.Helper()
			a := read(e.packages, virtual, dir+"/mine-"+version+".apk")
			var body struct{ Code, Detail string }
			if err := json.Unmarshal(a.Body, &body); err != nil {
				t.Fatalf("%s: %v", a.Body, err)
			}
			return a.Status, body.Code + ": " + body.Detail
		}
		held, heldSays := sentence("1.0-r0")
		if missing, says := sentence("9.0-r0"); held != http.StatusNotFound || missing != held || says != heldSays {
			t.Errorf("a held package = %d %q, a missing one = %d %q, want one 404", held, heldSays, missing, says)
		}
		// Both members hold libfoo; the caller may read it in the second alone (R-REPO-019 step 4).
		if a := read(e.perMember, virtual, dir+"/libfoo-1.0-r0.apk"); a.Status != http.StatusOK || a.Header.Get("Quader-Resolved-From") != project+"/"+remote {
			t.Errorf("libfoo for a caller who reads it in the remote alone = %d from %q", a.Status, a.Header.Get("Quader-Resolved-From"))
		}
		// The directory's index is not stored yet: this caller makes the remote fetch it neither directly nor through the virtual repository
		// (Q-APK-29940). Once a caller who reads the index did, the package is fetched alone.
		tool, index := apkstub.CommunityDir+"/tool-2.0-r0.apk", apkstub.CommunityDir+"/APKINDEX.tar.gz"
		e.stub.ResetCounts()
		direct, through := read(e.packages, remote, tool), read(e.packages, virtual, tool)
		if n := e.stub.Counts().Total(); n != 0 || direct.Status == http.StatusOK || through.Status != http.StatusNotFound {
			t.Errorf("with no stored index: %d at the remote, %d through the virtual repository after %d requests to the upstream, want 404 after none",
				direct.Status, through.Status, n)
		}
		if a := e.get(virtual, index); a.Status != http.StatusOK {
			t.Fatalf("%s = %d %s", index, a.Status, a.Body)
		}
		e.stub.ResetCounts()
		a := read(e.packages, virtual, tool)
		if n := e.stub.Counts(); a.Status != http.StatusOK || n.Total() != 1 || n.Requests(http.MethodGet, "/"+tool) != 1 {
			t.Errorf("with the index stored: %d after %+v, want the package after one request for it", a.Status, n.Entries)
		}
	})

	t.Run("R-APK-021 the setup names the directories of the local members its reader may read", func(t *testing.T) {
		e := e.at(t)
		const own = "platform/tools"
		if a := e.put(virtual, own+"/x86_64/acme-tool-1.0-r0.apk", apktest.Package("acme-tool", "1.0-r0", "x86_64")); a.Status != http.StatusCreated {
			t.Fatalf("PUT acme-tool = %d %s", a.Status, a.Body)
		}
		for who, c := range map[string]struct {
			token string
			names bool
		}{"a reader of the member": {e.carol, true}, "a reader of the virtual repository alone": {e.virtualAlone, false}} {
			a := e.st.Do(e.r, http.MethodGet, "/api/v1/projects/"+project+"/repositories/"+virtual+"/client-setup?client=apk&credentials=none", c.token, nil)
			if a.Status != http.StatusOK || !strings.Contains(string(a.Body), "/etc/alpine-release)/main") || strings.Contains(string(a.Body), own) != c.names {
				t.Errorf("%s: %d %s", who, a.Status, a.Body)
			}
		}
	})

	t.Run("R-APK-018 a directory one member holds is its index signed again", func(t *testing.T) {
		e := e.at(t)
		community := apkstub.CommunityDir
		v2, v3 := e.indexes(virtual, community)
		upstream, err := apktest.ReadIndexV2(e.stub.File(community + "/APKINDEX.tar.gz"))
		if err != nil {
			t.Fatal(err)
		}
		if !bytes.Equal(v2.Signed.SHA256, upstream.Signed.SHA256) || v2.Description != upstream.Description {
			t.Errorf("the index member is not the upstream's: %q", v2.Description)
		}
		if !verifies(v2, v3, &e.virtualKey.PublicKey) || verifies(v2, v3, e.stubKey()) {
			t.Error("the remote's index is not signed with the virtual repository's key alone")
		}
		a := e.get(virtual, community+"/tool-2.0-r0.apk")
		if a.Status != http.StatusOK || !bytes.Equal(a.Body, e.stub.File(community+"/tool-2.0-r0.apk")) ||
			a.Header.Get("Quader-Resolved-From") != project+"/"+remote {
			t.Errorf("tool-2.0-r0 = %d from %q, want the remote's", a.Status, a.Header.Get("Quader-Resolved-From"))
		}
	})

	t.Run("R-APK-018 another replica dates the merge alike", func(t *testing.T) {
		e := e.at(t)
		index := "/api/apk/" + project + "/" + virtual + "/" + apkstub.CommunityDir + "/APKINDEX.tar.gz"
		here := e.st.Do(e.r, http.MethodGet, index, e.carol, nil)
		dated, err := http.ParseTime(here.Header.Get("Last-Modified"))
		if err != nil || here.Status != http.StatusOK {
			t.Fatalf("the merge = %d dated %q", here.Status, here.Header.Get("Last-Modified"))
		}
		// An hour ago in the table: neither replica's clock gives that date.
		e.st.Exec(`UPDATE document_stamps SET dated_at = dated_at - interval '1 hour'`)
		want := dated.Add(-time.Hour).Format(http.TimeFormat)
		other := e.st.Start(t, testenv.ReplicaOptions{Name: "web-2", Role: "web", Endpoints: customersEndpoint})
		for name, r := range map[string]*testenv.Replica{"the other replica": other, "the first replica": e.r} {
			a := e.st.Do(r, http.MethodGet, index, e.carol, nil)
			if got := a.Header.Get("Last-Modified"); a.Status != http.StatusOK || got != want || !bytes.Equal(a.Body, here.Body) {
				t.Errorf("%s: %d dated %q, the same bytes %t, want them dated %q", name, a.Status, got, bytes.Equal(a.Body, here.Body), want)
			}
			if a := e.st.Do(r, http.MethodGet, index, e.carol, nil, "If-Modified-Since", want); a.Status != http.StatusNotModified {
				t.Errorf("%s answers %d to a client that holds the merge, want 304", name, a.Status)
			}
		}
	})

	t.Run("R-APK-019 R-REPO-048 a first upload is compared with the upstream's indexes of its directory and of those the remote names", func(t *testing.T) {
		e := e.at(t)
		const unread, named, absent = "edge/testing/x86_64", "edge/community/x86_64", "acme/tools/x86_64"
		if err := e.stub.Add(apkstub.Package{Dir: unread, Name: "rare", Version: "1.0-r0"}, apktest.Package("rare", "1.0-r0", "x86_64"), false); err != nil {
			t.Fatal(err)
		}
		index := func(dir, file string) int { return e.stub.Counts().Requests(http.MethodGet, "/"+dir+"/"+file) }
		upload := func(dir, name string) testenv.Answer {
			return e.st.Do(e.r, http.MethodPut, "/api/apk/"+project+"/"+local+"/"+dir+"/"+name+"-2.0-r0.apk", e.publisher,
				apktest.Package(name, "2.0-r0", "x86_64"), "Content-Type", "application/octet-stream")
		}
		e.stub.ResetCounts()
		if a := upload(unread, "rare"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a name the upstream lists in a directory nobody read: %d %s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if a := upload(unread, "house"); a.Status != http.StatusCreated {
			t.Errorf("a name the directory's index does not list: %d %s, want 201", a.Status, a.Body)
		}
		if n := index(unread, "APKINDEX.tar.gz"); n != 2 || e.stub.Counts().Total() != 2 {
			t.Errorf("%d requests for the index of %d in all, want its probe and its fetch, once for both uploads", n, e.stub.Counts().Total())
		}
		// The remote names a directory nobody read; an upload into one the upstream lacks is compared with it.
		if err := e.stub.Add(apkstub.Package{Dir: named, Name: "gem", Version: "1.0-r0"}, apktest.Package("gem", "1.0-r0", "x86_64"), false); err != nil {
			t.Fatal(err)
		}
		names := func(directories any) {
			t.Helper()
			if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+remote, e.admin, map[string]any{"apk": map[string]any{"directories": directories}},
				"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
				t.Fatalf("set the remote's directories to %v: %d %s", directories, a.Status, a.Body)
			}
		}
		names([]string{named})
		defer names(nil)
		e.stub.ResetCounts()
		if a := upload(absent, "gem"); a.Status != http.StatusForbidden || !strings.Contains(string(a.Body), "shadows_remote_package") {
			t.Errorf("a name a directory the remote names lists: %d %s, want 403 shadows_remote_package", a.Status, a.Body)
		}
		if n := e.stub.Counts(); n.Total() != 5 || index(absent, "APKINDEX.tar.gz") != 1 || index(absent, "Packages.adb") != 1 ||
			index(absent, "packages.adb") != 1 || index(named, "APKINDEX.tar.gz") != 2 {
			t.Errorf("%+v, want one probe of each of the own directory's indexes, and the probe and the fetch of the named directory's", n.Entries)
		}
		e.stub.ResetCounts()
		if a := upload(absent, "house-tools"); a.Status != http.StatusCreated {
			t.Errorf("a name neither directory lists: %d %s, want 201", a.Status, a.Body)
		}
		if n := e.stub.Counts(); n.Total() != 0 {
			t.Errorf("%+v, want no request once the directories are settled", n.Entries)
		}
	})

	t.Run("R-STOR-023 R-REPO-048 a restore is compared with the upstream's index of its first file's directory", func(t *testing.T) {
		e := e.at(t)
		const first, second = "kept/a/x86_64", "kept/b/x86_64"
		// No directory the upstream lacks is remembered: the stub gains one between the upload and the restore.
		absence := func(seconds int) {
			t.Helper()
			if a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+remote, e.admin,
				map[string]any{"remote": map[string]any{"cache": map[string]any{"notFoundTtlSeconds": seconds}}},
				"Content-Type", "application/merge-patch+json", "If-Match", "*"); a.Status != http.StatusOK {
				t.Fatalf("remember an absence for %d s: %d %s", seconds, a.Status, a.Body)
			}
		}
		absence(0)
		defer absence(300)
		for _, dir := range []string{second, first} {
			if a := e.put(local, dir+"/spare-2.0-r0.apk", apktest.Package("spare", "2.0-r0", "x86_64")); a.Status != http.StatusCreated {
				t.Fatalf("the upload into %s: %d %s", dir, a.Status, a.Body)
			}
		}
		if a := e.st.Do(e.r, http.MethodDelete, "/files/"+project+"/"+local+"/kept", e.keeper, nil); a.Status != http.StatusNoContent {
			t.Fatalf("the deletion of both files: %d %s", a.Status, a.Body)
		}
		if err := e.stub.Add(apkstub.Package{Dir: first, Name: "spare", Version: "1.0-r0"}, apktest.Package("spare", "1.0-r0", "x86_64"), false); err != nil {
			t.Fatal(err)
		}
		op := e.st.Text(`SELECT min(trash_operation::text) FROM items WHERE path LIKE 'kept/%.apk' AND trashed_at IS NOT NULL`)
		e.stub.ResetCounts()
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/trash-can/restorations", e.keeper, map[string]any{"operationId": op})
		var res struct {
			Restored, Skipped int
			Messages          []struct{ Path, Code string }
		}
		if err := json.Unmarshal(a.Body, &res); err != nil || a.Status != http.StatusOK || res.Restored != 0 || res.Skipped != 2 || len(res.Messages) != 2 ||
			res.Messages[0].Path != first+"/spare-2.0-r0.apk" || res.Messages[0].Code != "shadows_remote_package" {
			t.Errorf("the restore: %d %s, want both files skipped with shadows_remote_package", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM items WHERE path LIKE 'kept/%.apk' AND trashed_at IS NOT NULL`); n != 2 {
			t.Errorf("%d files lie in the trash can, want both", n)
		}
		asked := func(dir string) int { return e.stub.Counts().Requests(http.MethodGet, "/"+dir+"/APKINDEX.tar.gz") }
		if asked(first) != 2 || asked(second) != 0 {
			t.Errorf("%d requests for the first file's directory and %d for the second's, want a probe and a fetch, and none", asked(first), asked(second))
		}
	})

	t.Run("R-REPO-048 enabling a remote member has the directories of the held names read", func(t *testing.T) {
		e := e.at(t)
		const extra = "v3.25/extra/x86_64"
		if err := e.stub.Add(apkstub.Package{Dir: extra, Name: "lamp", Version: "1.0-r0"}, apktest.Package("lamp", "1.0-r0", "x86_64"), false); err != nil {
			t.Fatal(err)
		}
		type doc = map[string]any
		patch := func(repo, confirmation string, change doc) testenv.Answer {
			t.Helper()
			return e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+repo+"?confirmShadowing="+confirmation, e.admin,
				change, "Content-Type", "application/merge-patch+json", "If-Match", "*")
		}
		set := func(disabled bool, confirmation string) testenv.Answer {
			t.Helper()
			return patch(remote, confirmation, doc{"disabled": disabled})
		}
		var refused struct {
			Code, Confirmation, Detail string
			Shadowed, Unchecked        []string
		}
		refuses := func(a testenv.Answer) bool {
			refused.Shadowed, refused.Unchecked = nil, nil
			return json.Unmarshal(a.Body, &refused) == nil && a.Status == http.StatusConflict && refused.Code == "shadowing_unconfirmed"
		}
		e.stub.ResetCounts()
		if a := set(true, ""); a.Status != http.StatusOK {
			t.Fatalf("disable the remote: %d %s", a.Status, a.Body)
		}
		for _, name := range []string{"lamp", "lantern"} {
			if a := e.put(local, extra+"/"+name+"-2.0-r0.apk", apktest.Package(name, "2.0-r0", "x86_64")); a.Status != http.StatusCreated {
				t.Fatalf("the upload of %s: %d %s", name, a.Status, a.Body)
			}
		}
		if n := e.stub.Counts(); n.Total() != 0 {
			t.Errorf("%+v, want no request to the upstream of a disabled remote", n.Entries)
		}

		// The address the stub has under another path: a change that brings it is asked nothing with it, and says so.
		elsewhere := doc{"url": e.st.Text(`SELECT config->'remote'->>'url' FROM repositories WHERE key = $1`, remote) + "elsewhere/"}
		unasked := func(what string, a testenv.Answer) {
			t.Helper()
			if !refuses(a) || !slices.Contains(refused.Unchecked, "lamp") || !slices.Contains(refused.Unchecked, "lantern") ||
				!strings.Contains(refused.Detail, "asked with stored settings alone") {
				t.Errorf("%s: %d %s, want 409 with lamp and lantern unchecked and what to store first", what, a.Status, a.Body)
			}
			if n := e.stub.Counts(); n.Total() != 0 {
				t.Errorf("%s: %+v, want no request to the upstream", what, n.Entries)
			}
		}
		unasked("enable the remote with another address", patch(remote, "", doc{"disabled": false, "remote": elsewhere}))
		// In a batch the entry before the asking one brings the address, or a new password for the account the remote has: it is as little stored.
		members := func(keys ...string) doc { return doc{"virtual": doc{"members": keys}} }
		account := func(password string) doc {
			return doc{"authMode": "basic", "username": "reader", "password": doc{"value": password}}
		}
		steps := func(what string, answers ...testenv.Answer) {
			t.Helper()
			for _, a := range answers {
				if a.Status != http.StatusOK {
					t.Fatalf("%s: %d %s", what, a.Status, a.Body)
				}
			}
		}
		batch := func(change doc) testenv.Answer {
			t.Helper()
			return e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/batch-update", e.admin, doc{"updates": []doc{
				{"key": remote, "ifMatch": "*", "patch": change}, {"key": virtual, "ifMatch": "*", "patch": members(local, remote)},
			}})
		}
		steps("take the remote out of the virtual repository and enable it", patch(virtual, "", members(local)), set(false, ""))
		unasked("another address and the member in one batch", batch(doc{"remote": elsewhere}))
		steps("give the remote an account", patch(remote, "", doc{"remote": account("stored")}))
		unasked("another password and the member in one batch", batch(doc{"remote": account("another")}))
		steps("disable the remote and make it a member again", set(true, ""), patch(virtual, "", members(local, remote)))
		unasked("enable the remote with another password", patch(remote, "", doc{"disabled": false, "remote": account("another")}))
		steps("take the account away", patch(remote, "", doc{"remote": doc{"authMode": "none", "username": nil, "password": nil}}))

		a := set(false, "")
		if !refuses(a) || !slices.Contains(refused.Shadowed, "lamp") || slices.Contains(refused.Shadowed, "lantern") || len(refused.Unchecked) != 0 {
			t.Fatalf("enable the remote: %d %s, want 409 shadowing_unconfirmed with lamp shadowed, lantern in neither list and nothing unchecked", a.Status, a.Body)
		}
		if n := e.stub.Counts().Requests(http.MethodGet, "/"+extra+"/APKINDEX.tar.gz"); n != 2 {
			t.Errorf("%d requests for the directory's index, want one probe and one fetch for both names", n)
		}
		// The index stays though the change is not confirmed, and its event names who asked with the request it came from (R-AUTHZ-008).
		if got, want := e.st.Text(`SELECT coalesce(string_agg(concat_ws(' ', actor_type, actor_name, reason, details->>'askedBy', trace_id), '; '), '')
			FROM audit_event WHERE action = 'authz.write.allowed' AND path = $1`, extra+"/APKINDEX.tar.gz"),
			"system mirror shadow-check user:ops "+a.Header.Get("X-Request-Id"); got != want {
			t.Errorf("the fills of the directory's index are %q, want %q", got, want)
		}
		if a := set(false, refused.Confirmation); a.Status != http.StatusOK {
			t.Fatalf("enable the remote, confirmed: %d %s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'repository.remote_package_shadowed' AND details->>'package' = 'lamp'`); n != 1 {
			t.Errorf("%d events of lamp, want one", n)
		}

		// Enabled by the entry before the asking one, the remote is asked as well: of a directory it has stored nothing of.
		const more = "v3.25/more/x86_64"
		if err := e.stub.Add(apkstub.Package{Dir: more, Name: "torch", Version: "1.0-r0"}, apktest.Package("torch", "1.0-r0", "x86_64"), false); err != nil {
			t.Fatal(err)
		}
		steps("disable the remote and take it out of the virtual repository", set(true, ""), patch(virtual, "", members(local)))
		if a := e.put(local, more+"/torch-2.0-r0.apk", apktest.Package("torch", "2.0-r0", "x86_64")); a.Status != http.StatusCreated {
			t.Fatalf("the upload of torch: %d %s", a.Status, a.Body)
		}
		if a := batch(doc{"disabled": false}); !refuses(a) || !slices.Contains(refused.Shadowed, "torch") || len(refused.Unchecked) != 0 {
			t.Errorf("the remote enabled and the member in one batch: %d %s, want 409 with torch shadowed and nothing unchecked", a.Status, a.Body)
		}
		steps("enable the remote and make it a member again", set(false, ""), patch(virtual, refused.Confirmation, members(local, remote)))
	})

	t.Run("R-APK-025 an endpoint with rules that does not fill lists what it exposes of what the members hold", func(t *testing.T) {
		e := e.at(t)
		sa := e.st.ServiceAccount("customer-acme")
		e.st.Policy("apk-customer", []string{"read"}, []string{local, remote, virtual}, sa)
		tok := e.st.Token(sa, scope.Scope{Inherit: true, Endpoints: []string{"customers"}})
		// The remote stores tool-2.0-r0 by a fetch through the default endpoint, which fills; tool-doc-2.0-r0 of the same index it never
		// fetches. customers fills no cache, so of the remote it lists only what the remote stored (Q-APK-49).
		community := apkstub.CommunityDir
		if a := e.get(virtual, community+"/tool-2.0-r0.apk"); a.Status != http.StatusOK {
			t.Fatalf("tool-2.0-r0 through the default endpoint = %d %s", a.Status, a.Body)
		}
		rule := `{"name":"libfoo-and-tools","repository":"` + project + "/" + virtual + `","packages":{"include":["libfoo","tool","tool-doc"]}}`
		a := e.st.Do(e.r, http.MethodPost, "/api/v1/endpoints/customers/exposure-rules", e.admin, rule)
		if a.Status != http.StatusCreated {
			t.Fatalf("create the rule: %d %s", a.Status, a.Body)
		}
		epoch := a.Header.Get("Quader-Authz-Epoch")
		read := func(dir string) (*apkindex.Index, *adb.Index) {
			t.Helper()
			a2 := e.customers(tok, virtual, dir+"/APKINDEX.tar.gz", "Quader-Authz-Min-Epoch", epoch)
			a3 := e.customers(tok, virtual, dir+"/Packages.adb", "Quader-Authz-Min-Epoch", epoch)
			if a2.Status != http.StatusOK || a3.Status != http.StatusOK {
				t.Fatalf("the indexes of %s on customers = %d %s, %d %s", dir, a2.Status, a2.Body, a3.Status, a3.Body)
			}
			v2, err := apktest.ReadIndexV2(a2.Body)
			if err != nil {
				t.Fatal(err)
			}
			v3, err := apktest.ReadIndexV3(a3.Body)
			if err != nil {
				t.Fatal(err)
			}
			if !verifies(v2, v3, &e.virtualKey.PublicKey) {
				t.Errorf("the indexes of %s on customers do not verify with the virtual repository's key", dir)
			}
			return v2, v3
		}
		v2, v3 := read(dir)
		if got2, got3 := listed(v2.Packages), listed(v3.Packages); !slices.Equal(got2, []string{"libfoo-1.0-r0"}) || !slices.Equal(got3, got2) {
			t.Errorf("%s on customers lists %v and %v, want libfoo-1.0-r0 alone", dir, got2, got3)
		}
		if v2, v3 := read(community); !slices.Equal(listed(v2.Packages), []string{"tool-2.0-r0"}) || !slices.Equal(listed(v3.Packages), []string{"tool-2.0-r0"}) {
			t.Errorf("%s on customers lists %v and %v, want the remote's stored tool-2.0-r0 alone, not tool-doc-2.0-r0 of its index",
				community, listed(v2.Packages), listed(v3.Packages))
		}
		if a := e.customers(tok, virtual, community+"/tool-doc-2.0-r0.apk", "Quader-Authz-Min-Epoch", epoch); a.Status != http.StatusNotFound {
			t.Errorf("tool-doc-2.0-r0, which the remote did not store, on customers = %d, want 404", a.Status)
		}
		if a := e.customers(tok, virtual, dir+"/mine-1.0-r0.apk", "Quader-Authz-Min-Epoch", epoch); a.Status != http.StatusNotFound {
			t.Errorf("mine-1.0-r0, which no rule exposes, on customers = %d, want 404", a.Status)
		}
	})
}
