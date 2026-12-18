//go:build integration

package nuget

import (
	"crypto/sha512"
	"encoding/base64"
	"net/http"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/nugetstub"
)

// TestR_NUGET_047_AVirtualsV2Feed: a virtual repository over a local member that claims nothing, its deploy target, and a remote of
// the stub's v2 feed.
// A push through the virtual's v2 feed lands in the local member; an ID both members hold merges with the local's version winning its
// number and the remote's other version beside it, each downloaded through the virtual from the member that served its entry; a search
// asks both members and pages the merge by the virtual's own $skip; a delete through the v2 feed unlists in the deploy target. One
// replica, three packages of a few hundred bytes; a few seconds.
func TestR_NUGET_047_AVirtualsV2Feed(t *testing.T) {
	e := newRemoteEnv(t, remoteOptions{V2: true})
	// The local member claims nothing it receives, so that an ID both members hold is merged (R-NUGET-017).
	const virt, target = "nuget-v2-virtual", "nuget-v2-local"
	e.st.Repository(target, "local", "nuget", `{"local":{"autoClaim":false}}`)
	e.mixedVirtual(virt, `{}`, target, rRemote)
	dev := e.st.User("dev")
	e.st.Policy("nuget-v2-devs", []string{"read", "deploy", "delete"}, []string{target, rRemote, virt}, dev)
	tokDev := e.st.Token(dev, scope.Default())
	rep := e.start(1)[0]
	v2 := func(method, path, tok string, body []byte, hdr ...string) testenv.Answer {
		t.Helper()
		var b any
		if body != nil {
			b = body
		}
		return e.st.Do(rep, method, "/api/nuget/it/"+virt+"/v2"+path, tok, b, hdr...)
	}
	push := func(tok string, pkg []byte) {
		t.Helper()
		body, ct := form(t, pkg)
		if a := v2(http.MethodPut, "/package", "", body, "Content-Type", ct, "X-NuGet-ApiKey", tok); a.Status != http.StatusCreated {
			t.Fatalf("push through the virtual: %d %s", a.Status, a.Body)
		}
	}
	read := func(path string) v2Doc {
		t.Helper()
		a := v2(http.MethodGet, path, tokDev, nil)
		if a.Status != http.StatusOK {
			t.Fatalf("GET %s: %d %s", path, a.Status, a.Body)
		}
		return readV2(t, a.Body)
	}

	// The administrator may shadow the upstream's ID (R-REPO-048); the developer pushes one the upstream does not have.
	local := nupkg(t, pkgSpec{id: nugetstub.NewtonsoftID, version: "13.0.3", description: "The local build"})
	push(e.tokAdmin, local)
	push(tokDev, nupkg(t, pkgSpec{id: "Acme.Widgets", version: "1.0.0"}))
	listed := func(id, version string) string {
		return e.st.Text(`SELECT COALESCE((SELECT nv.listed::text FROM nuget_version nv JOIN repositories r ON r.id = nv.repository_id
			JOIN package_versions pv ON pv.id = nv.version_id WHERE r.key = $1 AND nv.lower_id = $2 AND pv.version = $3 AND pv.trashed_at IS NULL), 'none')`,
			target, id, version)
	}
	if listed("acme.widgets", "1.0.0") != "true" || listed("newtonsoft.json", "13.0.3") != "true" {
		t.Fatalf("the pushes did not land in the deploy target")
	}

	d := read("/FindPackagesById()?id='" + nugetstub.NewtonsoftID + "'&semVerLevel=2.0.0")
	if got := strings.Join(entriesOf(d), ","); got != nugetstub.NewtonsoftID+" 13.0.3,"+nugetstub.NewtonsoftID+" "+nugetstub.DeprecatedVersion {
		t.Fatalf("the merged versions: %s", got)
	}
	localSum := sha512.Sum512(local)
	pkg, _ := nugetstub.Default().Get(nugetstub.NewtonsoftID)
	upstream := nugetstub.Nupkg(pkg, pkg.Versions[0])
	upSum := sha512.Sum512(upstream)
	if d.entries[0]["PackageHash"] != base64.StdEncoding.EncodeToString(localSum[:]) || d.entries[0]["Description"] != "The local build" ||
		d.entries[1]["PackageHash"] != base64.StdEncoding.EncodeToString(upSum[:]) || d.entries[0]["IsLatestVersion"] != "true" {
		t.Errorf("the merged entries: %v", d.entries)
	}
	for i, want := range [][]byte{local, upstream} {
		src := d.entries[i]["@src"]
		if !strings.HasPrefix(src, feedBase+"/api/nuget/it/"+virt+"/v2/package/") {
			t.Fatalf("an entry's package is not the virtual's: %s", src)
		}
		if a := v2(http.MethodGet, strings.TrimPrefix(src, feedBase+"/api/nuget/it/"+virt+"/v2"), tokDev, nil); a.Status != http.StatusOK || sha512.Sum512(a.Body) != sha512.Sum512(want) {
			t.Errorf("the package of %s: %d, %d bytes", src, a.Status, len(a.Body))
		}
	}

	first := read("/Search()?$filter=IsLatestVersion&$top=3&$inlinecount=allpages")
	second := read("/Search()?$filter=IsLatestVersion&$skip=3&$top=3")
	ids := map[string]bool{}
	for _, en := range append(first.entries, second.entries...) {
		ids[en["Id"]] = true
	}
	if got := entriesOf(first); len(got) != 3 || got[0] != "Acme.Widgets 1.0.0" || got[1] != nugetstub.NewtonsoftID+" 13.0.3" || len(ids) != 6 {
		t.Errorf("the merged pages: %v then %v", got, entriesOf(second))
	}
	// The count is both members' less the duplicates the merge saw: Newtonsoft.Json lies beyond the remote's first entries.
	if count, _ := strconv.Atoi(first.count); count != 2+nugetstub.Default().Len() || e.stub.Counts().V2Searches() != 2 {
		t.Errorf("count %q, %d upstream searches, want two", first.count, e.stub.Counts().V2Searches())
	}

	if a := v2(http.MethodDelete, "/Acme.Widgets/1.0.0", "", nil, "X-NuGet-ApiKey", tokDev); a.Status != http.StatusNoContent {
		t.Fatalf("delete through the virtual: %d %s", a.Status, a.Body)
	}
	if got := listed("acme.widgets", "1.0.0"); got != "false" {
		t.Errorf("the delete through the virtual left the version listed %s", got)
	}
}
