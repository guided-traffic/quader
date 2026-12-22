//go:build integration

package pypiremote

import (
	"bytes"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/pypistub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Integration, area pypiremote: one installation, three remotes over the stub (one of them with an account and a rule that holds back six
// 1.17, one a mirror) and a local repository a copy takes a release into, seven projects of one to five files of about 300 bytes
// (R-PYPI-013, R-PYPI-015, R-PYPI-012, R-PYPI-016). The stub's counts show the page
// asked once per freshness period, a file once, and the account only on the index host.
func TestR_PYPI_013_ARemoteServesAnUpstreamIndex(t *testing.T) {
	e := newEnv(t)
	six := files(t, "six", "1.16", "1.17")
	egg := pypistub.File{Name: "six-1.15-py2.7.egg", Body: []byte("an egg")}
	e.stub.SetProject("six", append(append([]pypistub.File{}, six...), egg)...)
	e.stub.SetProject("first", files(t, "first", "1.0")...)
	tampered := files(t, "tampered", "1.0")[1]
	tampered.Tampered = true
	e.stub.SetProject("tampered", tampered)
	faraway := files(t, "faraway", "1.0")[1]
	faraway.Host = pypistub.OtherHost
	e.stub.SetProject("faraway", faraway)
	e.stub.SetProject("seven", files(t, "seven", "2.0")...)
	eight := files(t, "eight", "1.0")
	for i := range eight {
		eight[i].Yanked, eight[i].YankReason = true, "broken build"
	}
	e.stub.SetProject("eight", eight...)
	e.repo("py-remote", false)
	e.st.Repository("py-promoted", "local", "pypi", "")
	e.repo("py-rules", true)
	e.st.DeliveryRule("py-rules", testenv.VersionRule("six", "1.17", "block"))
	mirrored := mirrorSetup(t, e)
	e.start()
	accept := []string{"Accept", pypistub.MediaJSON}
	whl16, whl17 := six[0], six[2]

	t.Run("a page twice is asked once, without what pip skips", func(t *testing.T) {
		e := e.at(t)
		got := jsonPage(t, e.get("py-remote", "simple/six/", accept...))
		jsonPage(t, e.get("py-remote", "simple/six/", accept...))
		if len(got) != 4 || got[whl16.Name] != "../../packages/six/"+whl16.Name {
			t.Errorf("the page lists %v, want the four wheels and sdists at their addresses below the repository", got)
		}
		if _, ok := got[egg.Name]; ok {
			t.Error("the page lists the egg")
		}
		if n := e.requests(pypistub.KindPage, "/simple/six/"); n != 1 {
			t.Errorf("the stub was asked for the page %d times, want once within its 600 s", n)
		}
	})

	t.Run("a file is fetched once, its core metadata beside it, and the project is listed", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("py-remote", "packages/six/"+whl16.Name); a.Status != http.StatusOK || !bytes.Equal(a.Body, whl16.Body) {
				t.Fatalf("the wheel: %d %.200s", a.Status, a.Body)
			}
		}
		if n := e.requests(pypistub.KindFile, "/"+whl16.Name); n != 1 {
			t.Errorf("the stub was asked for the wheel %d times, want once", n)
		}
		// The version's page announces a README only once a stored file holds it: the wheel's .metadata (R-PYPI-021).
		if r := e.hasReadme("six", "1.16"); r {
			t.Error("six 1.16 announces a README before its .metadata is stored")
		}
		if a := e.get("py-remote", "packages/six/"+whl16.Name+".metadata"); a.Status != http.StatusOK || !bytes.Equal(a.Body, whl16.CoreMetadata) {
			t.Errorf("the core metadata: %d %q", a.Status, a.Body)
		}
		if r := e.hasReadme("six", "1.16"); !r {
			t.Error("six 1.16 announces no README with its .metadata stored")
		}
		if a := e.get("py-remote", "simple/"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), "six") {
			t.Errorf("the project list after a fill: %d %.300s", a.Status, a.Body)
		}
		if n := e.st.Number(`SELECT count(*) FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = 'py-remote' AND p.name = 'six' AND pv.version = '1.16' AND pv.trashed_at IS NULL
			  AND pv.attributes->>'summary' = 'A test project'`); n != 1 {
			t.Errorf("the remote holds %d version rows of six 1.16 described from its core metadata, want one", n)
		}
		// The runtime and the dependency the core metadata declares, written as an upload's are (R-PYPI-023).
		if n := e.st.Number(`SELECT (SELECT count(*) FROM package_runtimes pr WHERE pr.version_id = pv.id AND pr.product = 'python')
			     + (SELECT count(*) FROM package_dependencies pd WHERE pd.version_id = pv.id AND pd.name = 'urllib3')
			FROM package_versions pv JOIN packages p ON p.id = pv.package_id JOIN repositories r ON r.id = p.repo_id
			WHERE r.key = 'py-remote' AND p.name = 'six' AND pv.version = '1.16'`); n != 2 {
			t.Errorf("six 1.16 holds %d rows of its runtime and its dependency, want one of each", n)
		}
	})

	t.Run("a file whose bytes disagree with the page, or on a host the remote may not reach, is refused and not stored", func(t *testing.T) {
		e := e.at(t)
		for _, c := range []struct{ project, name string }{{"tampered", tampered.Name}, {"faraway", faraway.Name}} {
			p := "packages/" + c.project + "/" + c.name
			if a := e.get("py-remote", p); a.Status != http.StatusBadGateway {
				t.Errorf("%s: %d %.200s, want 502", c.project, a.Status, a.Body)
			}
			if n := e.items("py-remote", p); n != 0 {
				t.Errorf("%s: %d items stored", c.project, n)
			}
		}
		if n := e.stub.Counts().OnHost(pypistub.OtherHost); n != 0 {
			t.Errorf("the host outside extraHosts was asked %d times", n)
		}
	})

	t.Run("a file asked before its page takes one page request and one file request", func(t *testing.T) {
		e := e.at(t)
		f := files(t, "first", "1.0")[0]
		if a := e.get("py-remote", "packages/first/"+f.Name); a.Status != http.StatusOK || !bytes.Equal(a.Body, f.Body) {
			t.Fatalf("the file: %d %.200s", a.Status, a.Body)
		}
		if p, n := e.requests(pypistub.KindPage, "/simple/first/"), e.requests(pypistub.KindFile, "/"+f.Name); p != 1 || n != 1 {
			t.Errorf("the stub was asked for the page %d and the file %d times, want once each", p, n)
		}
	})

	t.Run("an index that answers HTML only is served as JSON to a client that asks for it", func(t *testing.T) {
		e := e.at(t)
		e.stub.HTMLOnly(true)
		defer e.stub.HTMLOnly(false)
		if got := jsonPage(t, e.get("py-remote", "simple/seven/", accept...)); len(got) != 2 {
			t.Errorf("the page lists %v", got)
		}
	})

	t.Run("an unknown project is 404 and remembered", func(t *testing.T) {
		e := e.at(t)
		for range 2 {
			if a := e.get("py-remote", "simple/absent/", accept...); a.Status != http.StatusNotFound {
				t.Fatalf("an unknown project: %d", a.Status)
			}
		}
		if n := e.requests(pypistub.KindPage, "/simple/absent/"); n != 1 {
			t.Errorf("the stub was asked %d times, want once within the 1800 s", n)
		}
	})

	t.Run("R-PYPI-015 a held-back version is left out, and the account reaches the index only", func(t *testing.T) {
		e := e.at(t)
		got := jsonPage(t, e.get("py-rules", "simple/six/", accept...))
		if len(got) != 2 || got[whl17.Name] != "" {
			t.Errorf("the page lists %v, want 1.16's two files", got)
		}
		if a := e.get("py-rules", "packages/six/"+whl16.Name); a.Status != http.StatusOK {
			t.Errorf("a delivered file: %d", a.Status)
		}
		if a := e.get("py-rules", "packages/six/"+whl17.Name); a.Status != http.StatusForbidden {
			t.Errorf("a held-back file: %d, want 403", a.Status)
		}
		c := e.stub.Counts()
		if c.WithAuth(pypistub.IndexHost, "Basic") == 0 {
			t.Error("the index host saw no account")
		}
		if n := c.Sum(func(en stubkit.Entry) bool { return stubkit.HostName(en.Host) == pypistub.FilesHost && en.Auth != "" }); n != 0 {
			t.Errorf("the files host saw an Authorization %d times", n)
		}
	})

	t.Run("R-PYPI-012 a yank on a remote is refused", func(t *testing.T) {
		e := e.at(t)
		path := "/api/v1/projects/" + project + "/repositories/py-remote/packages/six/yank"
		if a := e.st.Do(e.r, http.MethodPut, path, e.admin, map[string]string{"version": "1.16"}); a.Status != http.StatusUnprocessableEntity {
			t.Errorf("a yank on a remote: %d %s, want 422", a.Status, a.Body)
		}
	})

	t.Run("R-PYPI-012 a copy out of the remote takes the upstream's yank and fetches the wheel's core metadata", func(t *testing.T) {
		e := e.at(t)
		copyYankedRelease(t, e, eight[0], eight[1])
	})

	t.Run("R-PYPI-012 a remote's version loses the yank its upstream lifted", func(t *testing.T) {
		e := e.at(t)
		upstreamUnyank(t, e, eight)
	})

	t.Run("R-PYPI-012 a copy out of the offline remote refuses a release whose page is past its period", func(t *testing.T) {
		e := e.at(t)
		copyOffline(t, e)
	})

	t.Run("R-BAK-008 the purger empties the remote's cache", func(t *testing.T) {
		e := e.at(t)
		purgeAndRefetch(t, e, "py-remote", "six", whl16.Name)
	})

	t.Run("R-PYPI-016 a mirror's pass stores the files and core metadata of the projects its scope admits, served without the upstream", func(t *testing.T) {
		e := e.at(t)
		mirrorPass(t, e, mirrored)
	})
}
