//go:build integration

package govirtual

import (
	"bytes"
	"encoding/json"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/stubkit"
)

// Integration, area govirtual: one installation, a virtual repository over a local member and a remote of the stub with its checksum
// database, a second one without a deploy target, two readers (R-GO-014 to R-GO-016). The stub's counts show what the members asked; the
// rows show where a publish and a fill landed. Modules of one file, zips of about 200 bytes; nothing reaches proxy.golang.org or
// sum.golang.org.
func TestR_GO_015_R_GO_016_R_GO_014_AVirtualRepositoryMergesItsMembersTakesPublishesAndRelaysTheDatabase(t *testing.T) {
	e := newEnv(t)
	sumdb := "sumdb/" + gostub.SumHost + "/"

	t.Run("R_GO_016 a publish through the virtual repository lands in its deploy target", func(t *testing.T) {
		e := e.at(t)
		for _, m := range []struct{ module, v string }{{lib, "v1.0.0"}, {gostub.Hello, "v0.9.0"}} {
			a := e.do(http.MethodPut, all, m.module+"/@v/"+m.v+".zip", e.admin, gostub.Zip(m.module, m.v))
			if a.Status != http.StatusCreated {
				t.Fatalf("the publish of %s %s: %d %q", m.module, m.v, a.Status, a.Body)
			}
			if got := e.versions(local, m.module); got != m.v {
				t.Errorf("the deploy target holds %q of %s, want %s", got, m.module, m.v)
			}
		}
		want(t, e.do(http.MethodPut, readOnly, lib+"/@v/v1.1.0.zip", e.admin, gostub.Zip(lib, "v1.1.0")), http.StatusMethodNotAllowed, "")
		if got := e.versions(local, lib); got != "v1.0.0" {
			t.Errorf("a publish without a deploy target changed the local member: %q", got)
		}
	})

	// The shadowing check of a first publish to the member itself reads the virtual repository's remote member: dave may deploy and not
	// manage, so a module the remote serves is refused after one list, and one nobody serves lands.
	t.Run("R_GO_013 R_REPO_048 a first publish to a local whose virtual's remote serves the module is refused", func(t *testing.T) {
		e := e.at(t)
		before := e.requests(gostub.KindList, gostub.Summed+"/@v/list")
		want(t, e.do(http.MethodPut, local, gostub.Summed+"/@v/v1.2.0.zip", e.dave, gostub.Zip(gostub.Summed, "v1.2.0")),
			http.StatusForbidden, "shadows_remote_package")
		if n := e.requests(gostub.KindList, gostub.Summed+"/@v/list") - before; n != 1 {
			t.Errorf("the remote member's list of %s was asked %d times, want once", gostub.Summed, n)
		}
		if got := e.versions(local, gostub.Summed); got != "" {
			t.Errorf("the local member holds %q of %s, want nothing", got, gostub.Summed)
		}
		const own = "gostub.example/pub/own"
		if a := e.do(http.MethodPut, local, own+"/@v/v1.0.0.zip", e.dave, gostub.Zip(own, "v1.0.0")); a.Status != http.StatusCreated {
			t.Errorf("a first publish of a module no member serves: %d %q, want 201", a.Status, a.Body)
		}
	})

	t.Run("R_GO_015 the list is the union of the members' lists after claims", func(t *testing.T) {
		e := e.at(t)
		before := e.requests(gostub.KindList, lib+"/@v/list")
		if a := e.get(all, gostub.Hello+"/@v/list"); a.Status != http.StatusOK || string(a.Body) != "v0.9.0\nv1.0.0\nv1.1.0\n" {
			t.Errorf("the list of a module in both members: %d %q", a.Status, a.Body)
		}
		if a := e.get(all, lib+"/@v/list"); a.Status != http.StatusOK || string(a.Body) != "v1.0.0\n" {
			t.Errorf("the list of a claimed module: %d %q, want the local member's v1.0.0 alone", a.Status, a.Body)
		}
		if n := e.requests(gostub.KindList, lib+"/@v/list") - before; n != 0 {
			t.Errorf("the remote member asked the stub %d times for a module the local member claims", n)
		}
		want(t, e.get(all, "gostub.example/pub/@v/list"), http.StatusNotFound, "")
		// A module the remote member knows without a release lists nothing with 200, so that the go command asks @latest.
		if a := e.get(all, untagged+"/@v/list"); a.Status != http.StatusOK || len(a.Body) != 0 {
			t.Errorf("the list of a module without a release: %d %q, want 200 and empty", a.Status, a.Body)
		}
	})

	t.Run("R_GO_015 @latest and a version come from the first member that has them", func(t *testing.T) {
		e := e.at(t)
		var latest struct{ Version string }
		a := e.get(all, gostub.Hello+"/@latest")
		if a.Status != http.StatusOK || json.Unmarshal(a.Body, &latest) != nil || latest.Version != "v1.1.0" {
			t.Errorf("@latest of the merge: %d %q, want v1.1.0", a.Status, a.Body)
		}
		if a := e.get(all, lib+"/@latest"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"Version":"v1.0.0"`) {
			t.Errorf("@latest of the claimed module: %d %q, want v1.0.0", a.Status, a.Body)
		}
		if a := e.get(all, untagged+"/@latest"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"Version":"`+pseudo+`"`) {
			t.Errorf("@latest of a module without a release: %d %q, want the remote member's pseudo-version", a.Status, a.Body)
		}
		if a := e.get(all, gostub.Hello+"/@v/v0.9.0.info"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"Version":"v0.9.0"`) {
			t.Errorf("the local member's .info: %d %q", a.Status, a.Body)
		}
		if a := e.get(all, gostub.Hello+"/@v/master.info"); a.Status != http.StatusOK || !strings.Contains(string(a.Body), `"Version":"v1.0.0"`) {
			t.Errorf("a query answered by the remote member: %d %q", a.Status, a.Body)
		}
		if a := e.get(all, gostub.Hello+"/@v/v0.9.0.zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.Zip(gostub.Hello, "v0.9.0")) {
			t.Errorf("the local member's zip: %d %.100q", a.Status, a.Body)
		}
		if a := e.get(all, gostub.Hello+"/@v/v1.0.0.zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.Zip(gostub.Hello, "v1.0.0")) {
			t.Errorf("the remote member's zip: %d %.100q", a.Status, a.Body)
		}
		zipHash, modHash := gostub.SumHashes(gostub.Hello, "v1.0.0")
		if got, want := e.record(remote, gostub.Hello, "v1.0.0"), "verified "+zipHash+" "+modHash; got != want {
			t.Errorf("the remote member's record of a fill through the virtual repository is %q, want %q", got, want)
		}
		want(t, e.get(all, lib+"/@v/v9.9.9.zip"), http.StatusNotFound, "")
		if n := e.requests(gostub.KindZip, lib+"/@v/v9.9.9.zip"); n != 0 {
			t.Errorf("the stub was asked %d times for a version of a claimed module", n)
		}
	})

	t.Run("R_GO_015 a caller who may not fill the remote member sees what it stored", func(t *testing.T) {
		e := e.at(t)
		a := e.do(http.MethodGet, all, gostub.Hello+"/@v/list", e.carol, nil)
		if a.Status != http.StatusOK || string(a.Body) != "v0.9.0\nv1.0.0\n" {
			t.Errorf("carol's list: %d %q, want the local version and the one the remote stored", a.Status, a.Body)
		}
		want(t, e.do(http.MethodGet, all, gostub.Hello+"/@v/v1.1.0.info", e.carol, nil), http.StatusNotFound, "")
	})

	t.Run("R_GO_014 the checksum database is relayed through the remote member", func(t *testing.T) {
		e := e.at(t)
		if a := e.get(all, sumdb+"supported"); a.Status != http.StatusOK || len(a.Body) != 0 {
			t.Fatalf("supported: %d %q", a.Status, a.Body)
		}
		// 403, never 404, which would send the go command to the database itself (Q-GO-44).
		want(t, e.get(local, sumdb+"supported"), http.StatusForbidden, "go_sumdb_not_relayed")
		before := e.requests(gostub.KindSumLatest, "/latest")
		want(t, e.do(http.MethodGet, all, sumdb+"supported", e.carol, nil), http.StatusForbidden, "go_sumdb_not_relayed")
		if n := e.requests(gostub.KindSumLatest, "/latest") - before; n != 0 {
			t.Errorf("a caller who may not fill made the remote member ask the database %d times", n)
		}
		lookup := sumdb + "lookup/" + gostub.Summed + "@v1.1.0"
		zipHash, _ := gostub.SumHashes(gostub.Summed, "v1.1.0")
		for range 2 {
			if a := e.get(all, lookup); a.Status != http.StatusOK || !strings.Contains(string(a.Body), gostub.Summed+" v1.1.0 "+zipHash) {
				t.Fatalf("the lookup: %d %q", a.Status, a.Body)
			}
		}
		if n := e.requests(gostub.KindSumLookup, "/lookup/"+gostub.Summed+"@v1.1.0"); n != 1 {
			t.Errorf("the lookup twice asked the database %d times, want once", n)
		}
	})

	t.Run("R_GO_014 a lookup of the local member's module never reaches the database", func(t *testing.T) {
		e := e.at(t)
		for _, v := range []string{"v1.0.0", "v9.9.9"} {
			want(t, e.get(all, sumdb+"lookup/"+lib+"@"+v), http.StatusNotFound, lib+" is private to this repository")
		}
		want(t, e.get(all, sumdb+"lookup/gostub.example/acme/tool@v1.0.0"), http.StatusNotFound, "is private to this repository")
		// Hello's v0.9.0 is the local member's: a version of the remote member is not looked up either.
		want(t, e.get(all, sumdb+"lookup/"+gostub.Hello+"@v1.1.0"), http.StatusNotFound, gostub.Hello+" is private to this repository")
		if n := e.stub.Counts().Sum(func(en stubkit.Entry) bool {
			return en.Kind == gostub.KindSumLookup && (strings.Contains(en.Path, "/lookup/gostub.example/acme/") ||
				strings.HasSuffix(en.Path, "/lookup/"+gostub.Hello+"@v1.1.0"))
		}); n != 0 {
			t.Errorf("the database was asked %d times for the local member's modules", n)
		}
	})

	// A public version copied from the remote member into the local one carries the remote's verified record, so the database's log
	// holds its path already and the relay still sends its lookup (Q-GO-42); Hello, of which the local member holds a published
	// version, stays private above.
	t.Run("R_GO_014 a public version copied into the local member is still looked up", func(t *testing.T) {
		e := e.at(t)
		for _, f := range []string{".mod", ".zip"} {
			if a := e.get(remote, gostub.Summed+"/@v/v1.0.0"+f); a.Status != http.StatusOK {
				t.Fatalf("the fill of %s: %d %q", f, a.Status, a.Body)
			}
		}
		e.copy(remote, gostub.Summed, "v1.0.0", local)
		zipHash, modHash := gostub.SumHashes(gostub.Summed, "v1.0.0")
		if got, want := e.record(local, gostub.Summed, "v1.0.0"), "verified "+zipHash+" "+modHash; got != want {
			t.Fatalf("the local member's record of the copy is %q, want %q", got, want)
		}
		if a := e.get(all, sumdb+"lookup/"+gostub.Summed+"@v1.0.0"); a.Status != http.StatusOK ||
			!strings.Contains(string(a.Body), gostub.Summed+" v1.0.0 "+zipHash) {
			t.Errorf("the lookup of the copied version: %d %q, want the database's record", a.Status, a.Body)
		}
	})

	// A version its remote never checked is copied with a note, in the dry run as in the copy, and the relay takes its module for a private
	// one, as the note says; once the source has a database and verified it, the same copy by an owner brings the record alone (Q-GO-16940,
	// Q-GO-16941, Q-GO-23372). A record of a database of the relayed one's name under another key is brought and moves no lookup; the
	// relayed database's replaces it (Q-GO-23370, Q-GO-23371).
	t.Run("R_GO_009 R_GO_014 a copy says what no database verified and the same copy again brings the verification", func(t *testing.T) {
		e := e.at(t)
		fill := func(from string) {
			t.Helper()
			for _, f := range []string{".mod", ".zip"} {
				if a := e.get(from, checkedLate+"/@v/v1.0.0"+f); a.Status != http.StatusOK {
					t.Fatalf("the download of %s through %s: %d %q", f, from, a.Status, a.Body)
				}
			}
		}
		outcome := func(token, from string, dryRun bool, want string) {
			t.Helper()
			if got := e.copied(token, from, checkedLate, "v1.0.0", local, dryRun); got != want {
				t.Errorf("the copy from %s (dry run %t) answers %q, want %q", from, dryRun, got, want)
			}
		}
		recorded := func(want string) {
			t.Helper()
			if got := e.record(local, checkedLate, "v1.0.0"); got != want {
				t.Errorf("the target's record is %q, want %q", got, want)
			}
		}
		lookup := sumdb + "lookup/" + checkedLate + "@v1.0.0"
		private := func() {
			t.Helper()
			want(t, e.get(all, lookup), http.StatusNotFound, checkedLate+" is private to this repository")
		}
		zipHash, modHash := gostub.SumHashes(checkedLate, "v1.0.0")
		verified := "verified " + zipHash + " " + modHash
		fill(late)
		outcome(e.admin, late, true, "done go_copied_unverified")
		if got := e.versions(local, checkedLate); got != "" {
			t.Errorf("the dry run left %q in the target", got)
		}
		outcome(e.admin, late, false, "done go_copied_unverified")
		private()

		// dave may deploy to the target and is no owner of the module.
		fill(second)
		for _, dryRun := range []bool{true, false} {
			outcome(e.dave, second, dryRun, "unchanged go_copied_unverified_not_owner")
		}
		recorded("")
		outcome(e.admin, second, false, "unchanged")
		recorded(verified)
		private()

		a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/"+late, e.admin,
			map[string]any{"go": map[string]any{"checksumDatabase": e.database}}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
		if a.Status != http.StatusOK {
			t.Fatalf("the change of the database: %d %s", a.Status, a.Body)
		}
		fill(late)
		outcome(e.admin, late, true, "unchanged")
		private()
		outcome(e.admin, late, false, "unchanged")
		recorded(verified)
		if a := e.get(all, lookup); a.Status != http.StatusOK || !strings.Contains(string(a.Body), checkedLate+" v1.0.0 "+zipHash) {
			t.Errorf("the lookup after the copy from %s: %d %q, want the database's record", late, a.Status, a.Body)
		}

		// The note and the relay read a record alike: only a verified one of the version's own two hashes counts. A copy brings no other.
		e.setRecord(late, checkedLate, "v1.0.0", "", "")
		for _, c := range []struct{ name, zipHash, modHash string }{
			{"no record", "", ""}, {"another zip's hash", "h1:other", modHash}, {"another go.mod's hash", zipHash, "h1:other"},
		} {
			e.setRecord(local, checkedLate, "v1.0.0", c.zipHash, c.modHash)
			if got := e.copied(e.admin, late, checkedLate, "v1.0.0", local, true); got != "unchanged go_copied_unverified" {
				t.Errorf("%s: the copy answers %q, want the note", c.name, got)
			}
			private()
		}
		e.setRecord(late, checkedLate, "v1.0.0", "h1:other", modHash)
		if got := e.copied(e.admin, late, checkedLate, "v1.0.0", kept, false); got != "done go_copied_unverified" {
			t.Errorf("the first copy of a version whose record is of another zip answers %q, want the note", got)
		}
		if got := e.record(kept, checkedLate, "v1.0.0"); got != "" {
			t.Errorf("the first copy brought the record %q of another zip", got)
		}
	})

	// The members claim by themselves here, as a repository does at its defaults: a Go toolchain the remote member fetched and verified is
	// copied into the first and from there into the second, and neither claims its name, so the virtual repository still answers its other
	// versions and every lookup from the remote member.
	t.Run("R_REPO_023 R_GO_014 a copy of a fetched version leaves its module's other versions and lookups to the remote member", func(t *testing.T) {
		e := e.at(t)
		served := func(when string) {
			t.Helper()
			for _, v := range []string{toolchainCopied, toolchainOther} {
				if a := e.get(keptAll, toolchain+"/@v/"+v+".zip"); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.Zip(toolchain, v)) {
					t.Errorf("%s, the zip of %s: %d %.100q", when, v, a.Status, a.Body)
				}
				zipHash, _ := gostub.SumHashes(toolchain, v)
				if a := e.get(keptAll, sumdb+"lookup/"+toolchain+"@"+v); a.Status != http.StatusOK || !strings.Contains(string(a.Body), " "+v+" "+zipHash) {
					t.Errorf("%s, the lookup of %s: %d %q", when, v, a.Status, a.Body)
				}
			}
			if got := e.claims(kept) + e.claims(release); got != "" {
				t.Errorf("%s, the local members claim %q", when, got)
			}
		}
		for _, f := range []string{".mod", ".zip"} {
			if a := e.get(remote, toolchain+"/@v/"+toolchainCopied+f); a.Status != http.StatusOK {
				t.Fatalf("the fill of %s: %d %q", f, a.Status, a.Body)
			}
		}
		e.get(remote, sumdb+"lookup/"+toolchain+"@"+toolchainCopied)
		e.copy(remote, toolchain, toolchainCopied, kept)
		served("copied from the remote member")
		e.copy(kept, toolchain, toolchainCopied, release)
		served("copied on")
	})

	// The hint reaches a caller who may read the module; erin, who reads the remote member and not the local one, reads the answer of a
	// module no member has, and the database still never sees the path (Q-GO-39).
	t.Run("R_GO_014 a caller who may not read the local member learns nothing of its module", func(t *testing.T) {
		e := e.at(t)
		want(t, e.do(http.MethodGet, all, sumdb+"lookup/"+lib+"@v1.0.0", e.carol, nil), http.StatusNotFound, lib+" is private to this repository")
		missing := e.do(http.MethodGet, all, sumdb+"lookup/gostub.example/pub/none@v1.0.0", e.erin, nil)
		hidden := e.do(http.MethodGet, all, sumdb+"lookup/"+lib+"@v1.0.0", e.erin, nil)
		want(t, hidden, http.StatusNotFound, "")
		if missing.Status != hidden.Status || string(missing.Body) != string(hidden.Body) {
			t.Errorf("a hidden module answers %d %q, a missing one %d %q", hidden.Status, hidden.Body, missing.Status, missing.Body)
		}
		if n := e.requests(gostub.KindSumLookup, "/lookup/"+lib+"@v1.0.0"); n != 0 {
			t.Errorf("the database was asked %d times for the local member's module", n)
		}
	})
}
