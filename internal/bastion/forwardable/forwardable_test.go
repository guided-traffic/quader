package forwardable_test

import (
	"flag"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/bastion/forwardable"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastion/maintest"
)

// The guard of R-BAS-009 for what this package refuses: testdata/refused.txt holds one case per line under the interface version of its
// first line. The main installation refuses what a Bastion of its version has refused itself, so another verdict is another version:
//
//	go test ./internal/bastion/forwardable -run TestR_BAS_009 -update-forwardable
//
// rewrites the verdicts and refuses to while a verdict changed and the version did not. A new case gets the verdict "?".
var update = flag.Bool("update-forwardable", false, "rewrite the verdicts of testdata/refused.txt; refused while a verdict changed and the interface version did not")

const casesFile = "testdata/refused.txt"

// verdict is what the package says of a case.
func verdict(c maintest.ForwardCase) string {
	class, ok := forwardable.Path(c.Path, true, maintest.Formats(), c.Binding())
	if !ok {
		return string(forwardable.ReasonPath)
	}
	if r := forwardable.Refused(c.Method, c.Path, c.Header(), class); r != "" {
		return string(r)
	}
	return maintest.ForwardServed
}

// changed lists the cases whose recorded verdict is not the package's.
func changed(cases []maintest.ForwardCase) (out []string) {
	for _, c := range cases {
		if got := verdict(c); got != c.Verdict && c.Verdict != "?" {
			out = append(out, fmt.Sprintf("%s: %s, recorded %s", c.Name(), got, c.Verdict))
		}
	}
	return out
}

// TestR_BAS_009_WhatIsRefusedChangesOnlyWithTheInterfaceVersion: every recorded case has the recorded verdict under the current version.
func TestR_BAS_009_WhatIsRefusedChangesOnlyWithTheInterfaceVersion(t *testing.T) {
	version, cases := maintest.ForwardCases(t, casesFile)
	diff := changed(cases)
	if *update {
		if len(diff) > 0 && version == iface.InterfaceVersion {
			t.Fatalf("refused to write %s: raise iface.InterfaceVersion first (R-BAS-009):\n  %s", casesFile, strings.Join(diff, "\n  "))
		}
		var b strings.Builder
		fmt.Fprintf(&b, "interface version %d\n", iface.InterfaceVersion)
		for _, c := range cases {
			fmt.Fprintf(&b, "%s %s\n", c.Name(), verdict(c))
		}
		if err := os.WriteFile(casesFile, []byte(b.String()), 0o600); err != nil {
			t.Fatal(err)
		}
		return
	}
	if version != iface.InterfaceVersion {
		t.Fatalf("%s records version %d, the code says %d: regenerate it with -update-forwardable in the change that raises the version", casesFile, version, iface.InterfaceVersion)
	}
	if len(diff) > 0 {
		t.Fatalf("what a forward is refused for changed and InterfaceVersion is still %d (R-BAS-009):\n  %s", version, strings.Join(diff, "\n  "))
	}
	for _, c := range cases {
		if c.Verdict == "?" {
			t.Errorf("%s has no verdict: regenerate with -update-forwardable", c.Name())
		}
	}
}

// TestR_BAS_003_R_BAS_018_APathIsClassifiedAsTheMainInstallationsRouterWillRouteIt: the router of the main
// installation decodes every segment before it compares it, so /api/%761/users reaches the management API there.
// The Bastion classifies by the same reading or refuses what it cannot read the same way: for every spelling,
// a path the Bastion serves is a path the router sends to the package families (Q-BAS-121). Over the recorded cases and a few formats
// whose names the router reads apart.
func TestR_BAS_003_R_BAS_018_APathIsClassifiedAsTheMainInstallationsRouterWillRouteIt(t *testing.T) {
	mux := http.NewServeMux()
	routed := func(name string) http.HandlerFunc {
		return func(w http.ResponseWriter, _ *http.Request) { _, _ = w.Write([]byte(name)) }
	}
	// The shape of the main installation's routes that matter: the management API under /api/v1/, the package
	// families under /api/<format>/<project>/<key>/ and /files/<project>/<key>/.
	mux.HandleFunc("/api/v1/{rest...}", routed("management"))
	for _, f := range append(maintest.Formats(), iface.HandshakeFormat{ID: "np"}, iface.HandshakeFormat{ID: "np%m"}) {
		mux.HandleFunc("/api/"+f.ID+"/{project}/{key}", routed("package"))
		mux.HandleFunc("/api/"+f.ID+"/{project}/{key}/{rest...}", routed("package"))
	}
	mux.HandleFunc("/files/{project}/{key}/{rest...}", routed("package"))
	mux.HandleFunc("/", routed("other"))
	_, cases := maintest.ForwardCases(t, casesFile)
	served := 0
	for _, c := range cases {
		class, ok := forwardable.Path(c.Path, true, maintest.Formats(), c.Binding())
		if !ok || (class.Family != forwardable.FamilyAPI && class.Family != forwardable.FamilyFiles) {
			continue
		}
		served++
		// The dispatcher takes its paths uncleaned and drops the one "./" itself; this router would redirect.
		path := strings.Replace(c.Path, "/./", "/", 1)
		rec := httptest.NewRecorder()
		mux.ServeHTTP(rec, httptest.NewRequest(http.MethodGet, path, nil))
		if rec.Code != http.StatusOK || rec.Body.String() != "package" {
			t.Errorf("the Bastion serves %q, the router answers %d %q", c.Path, rec.Code, rec.Body.String())
		}
	}
	if served < 10 {
		t.Fatalf("only %d served paths among the cases", served)
	}
}

// TestR_BAS_018_TheAddressedRepositoryIsTheQualifiedName: a protocol path names format, project and key, a raw path project and key;
// the same key in two projects is two repositories (Q-REPO-212). On a bound host the bound repository is the one named.
func TestR_BAS_018_TheAddressedRepositoryIsTheQualifiedName(t *testing.T) {
	for _, row := range []struct {
		path, bound, format, repo string
		family                    forwardable.Family
	}{
		{"/api/npm/web/npm-all/lodash", "-", "npm", "web/npm-all", forwardable.FamilyAPI},
		{"/api/npm/data/npm-all/lodash", "-", "npm", "data/npm-all", forwardable.FamilyAPI},
		{"/api/nuget/web/nuget-all/v3/index.json", "-", "nuget", "web/nuget-all", forwardable.FamilyAPI},
		{"/api/deb/web/apt/./InRelease", "-", "deb", "web/apt", forwardable.FamilyAPI},
		{"/files/web/raw-all/a/b.txt", "-", "files", "web/raw-all", forwardable.FamilyFiles},
		{"/files/data/raw-all", "-", "files", "data/raw-all", forwardable.FamilyFiles},
		{"/v2/web/docker/app/manifests/1", "-", "oci", "web/docker", forwardable.FamilyRegistry},
		{"/v2/web/docker/app/manifests/1", "ollama", "ollama", maintest.BoundRepository, forwardable.FamilyRegistry},
		{"/v2/_token", "ollama", "oci", "", forwardable.FamilyRegistry},
		{"/.well-known/terraform.json", "terraform", "terraform", maintest.BoundRepository, forwardable.FamilyBound},
	} {
		c, ok := forwardable.Path(row.path, true, maintest.Formats(), maintest.ForwardCase{Bound: row.bound}.Binding())
		if !ok || c.Format != row.format || c.Repo != row.repo || c.Family != row.family || c.Facts.ID != row.format {
			t.Errorf("%s on a host bound to %s: %+v %v", row.path, row.bound, c, ok)
		}
	}
}

// TestR_BAS_051_BeforeTheFirstHandshakeTheRegistryRootIsReadByItsForm: without a table a path below /v2/ is classified; with a table
// that names no registry root the family is not served.
func TestR_BAS_051_BeforeTheFirstHandshakeTheRegistryRootIsReadByItsForm(t *testing.T) {
	for _, p := range []string{"/v2/", "/v2/web/docker/app/manifests/1"} {
		if _, ok := forwardable.Path(p, false, nil, forwardable.Binding{}); !ok {
			t.Errorf("%s before the handshake: not served", p)
		}
		if _, ok := forwardable.Path(p, true, nil, forwardable.Binding{}); ok {
			t.Errorf("%s without a registry root: served", p)
		}
	}
}
