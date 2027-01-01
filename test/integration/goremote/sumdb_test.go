//go:build integration

package goremote

import (
	"bytes"
	"crypto/mldsa"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/auth/scope"
	gomoddata "github.com/guided-traffic/quader/internal/formatdata/go"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/meta/postgres"
	"github.com/guided-traffic/quader/internal/packages/view"
	"github.com/guided-traffic/quader/test/gostub"
	"github.com/guided-traffic/quader/test/integration/testenv"
	"github.com/guided-traffic/quader/test/stubkit"
)

// sumRemote is the edit of a remote that checks against a checksum database: the database's verifier key and URL, its host in
// extraHosts, the policy and the private paths.
func sumRemote(vkey, url, policy, private, fill string) func(remote, doc map[string]any) {
	return func(remote, doc map[string]any) {
		remote["extraHosts"] = []any{map[string]any{"pattern": gostub.SumHost, "sendCredentials": false}}
		remote["integrity"].(map[string]any)["checksumPolicy"] = policy
		remote["cacheFillAction"] = fill
		doc["go"] = map[string]any{"checksumDatabase": vkey + " " + url, "privatePaths": private}
	}
}

// record is a remote's record of a version against its database: "<state> <zip hash> <mod hash>", "" for none.
func (e *tenv) record(repo, module, v string) string {
	e.t.Helper()
	return e.st.Text(`SELECT coalesce((SELECT s.state || ' ' || s.zip_hash || ' ' || s.mod_hash FROM gomod_sumdb_records s
		JOIN repositories r ON r.id = s.repo_id WHERE r.key = $1 AND s.module = $2 AND s.version = $3), '')`, repo, module, v)
}

// lookups counts the database's lookups of a version.
func (e *tenv) lookups(module, v string) int {
	return e.requests(gostub.KindSumLookup, "/lookup/"+module+"@"+v)
}

// postQuantumKey makes the signer and the verifier of an ML-DSA-44 key of a database's name in x/mod's encoding, which has no generator
// for the algorithm: the key's hash is the first four bytes of SHA-256 over the name, a newline, the algorithm's byte 6 and the public key.
func postQuantumKey(t *testing.T, name string) (signer, verifier string) {
	t.Helper()
	k, err := mldsa.GenerateKey(mldsa.MLDSA44())
	if err != nil {
		t.Fatal(err)
	}
	pub := append([]byte{6}, k.PublicKey().Bytes()...)
	hash := sha256.Sum256(append([]byte(name+"\n"), pub...))
	id := fmt.Sprintf("%s+%08x+", name, hash[:4])
	return "PRIVATE+KEY+" + id + base64.StdEncoding.EncodeToString(append([]byte{6}, k.Bytes()...)), id + base64.StdEncoding.EncodeToString(pub)
}

// sumStore is the format's data port over the installation's database.
func (e *tenv) sumStore() *gomoddata.Store {
	e.t.Helper()
	db, err := postgres.Open(e.t.Context(), e.st.DatabaseConfig(), "goremote", meta.RoleWeb, testenv.Quiet())
	if err != nil {
		e.t.Fatal(err)
	}
	e.t.Cleanup(db.Close)
	st, err := gomoddata.New(gomoddata.Options{DB: db})
	if err != nil {
		e.t.Fatal(err)
	}
	return st
}

// Integration, area goremote: one installation, a test checksum database at the stub's third host signed with an ML-DSA-44 key made here,
// by whose verifier of about 1,800 characters the remotes name it (Q-GO-36600), five
// remotes that check against it (verify-if-available with a private prefix, require, a database that is down, a copy whose notes do not
// verify, one that a reader may not fill), one that is given its database and require after it stored versions, one without a
// database, two virtual repositories with the one set later as a member, alone and before another, and a local one that takes copies (R-GO-012, R-GO-014). The stub's
// counts show each version looked up once and each tile read once; the rows show the record of each version. Modules of one file, and one of a 96 KiB zip that streams; nothing reaches sum.golang.org.
func TestR_GO_012_R_GO_014_ARemoteChecksItsModulesAgainstTheChecksumDatabaseAndRelaysIt(t *testing.T) {
	e := newEnv(t)
	skey, vkey := postQuantumKey(t, gostub.SumHost)
	e.stub.EnableSumDB(skey)
	const private = gostub.Private
	e.repoWith("go-sum", sumRemote(vkey, e.run.SumURL(), "verify-if-available", private, "read"))
	e.repoWith("go-sum-require", sumRemote(vkey, e.run.SumURL(), "require", "", "read"))
	e.repoWith("go-sum-down", sumRemote(vkey, e.run.DownSumURL(), "verify-if-available", "", "read"))
	e.repoWith("go-sum-tampered", sumRemote(vkey, e.run.TamperedSumURL(), "verify-if-available", "", "read"))
	e.repoWith("go-sum-deploy", sumRemote(vkey, e.run.SumURL(), "verify-if-available", "", "deploy"))
	e.repoWith("go-sum-later", func(remote, doc map[string]any) {
		remote["extraHosts"] = []any{map[string]any{"pattern": gostub.SumHost, "sendCredentials": false}}
		remote["cacheFillAction"] = "deploy"
		doc["go"] = map[string]any{"checksumDatabase": "", "privatePaths": ""}
	})
	e.repo("go-plain")
	e.st.Repository("go-copies", "local", "go", "")
	// go-sum-both asks go-sum-later first and go-sum after it, go-sum-alone go-sum-later alone.
	for v, members := range map[string][]string{"go-sum-both": {"go-sum-later", "go-sum"}, "go-sum-alone": {"go-sum-later"}} {
		e.st.Repository(v, "virtual", "go", "")
		for i, m := range members {
			e.st.Exec(`INSERT INTO virtual_members (virtual_id, position, member_id)
				SELECT v.id, $3, m.id FROM repositories v, repositories m WHERE v.key = $1 AND m.key = $2`, v, m, i)
		}
	}
	reader := e.st.User("sum-reader")
	e.st.Member(project, reader, "reader")
	readerToken := e.st.Token(reader, scope.Scope{Inherit: true})
	e.start()
	zip := func(m, v string) string { return m + "/@v/" + v + ".zip" }
	zipHash, modHash := gostub.SumHashes(gostub.Summed, "v1.0.0")

	t.Run("a version the database holds is stored after one lookup", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-sum", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, gostub.Zip(gostub.Summed, "v1.0.0")) {
			t.Fatalf("the zip: %d %.200q", a.Status, a.Body)
		}
		if a := e.get("go-sum", gostub.Summed+"/@v/v1.0.0.mod"); a.Status != http.StatusOK {
			t.Fatalf("the .mod: %d %q", a.Status, a.Body)
		}
		if got, want := e.record("go-sum", gostub.Summed, "v1.0.0"), "verified "+zipHash+" "+modHash; got != want {
			t.Errorf("the record is %q, want %q", got, want)
		}
		if n := e.lookups(gostub.Summed, "v1.0.0"); n != 1 {
			t.Errorf("the version was looked up %d times, want once for its zip and its .mod", n)
		}
		// The version's page names the database, not the key the remote names it by (R-GO-019).
		a := e.st.Do(e.r, http.MethodGet, "/api/v1/packages/"+view.ID("go", gostub.Summed)+"/versions/v1.0.0", e.admin, nil)
		md, _ := a.JSON(t)["metadata"].(map[string]any)
		if got, _ := md["checksumDatabase"].(map[string]any); a.Status != http.StatusOK || len(got) != 2 || got["state"] != "verified" || got["name"] != gostub.SumHost {
			t.Errorf("the version's details: %d, the checksum database %v, want it verified by %s", a.Status, md["checksumDatabase"], gostub.SumHost)
		}
	})

	t.Run("R-GO-010 a zip with a vendored package, as the Go toolchain's, is served and stored as it came", func(t *testing.T) {
		e := e.at(t)
		full := gostub.ZipOf(gostub.Vendored, gostub.Version{Version: "v1.0.0", Vendored: true})
		for range 2 {
			if a := e.get("go-sum", zip(gostub.Vendored, "v1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, full) {
				t.Fatalf("the zip: %d %.200q", a.Status, a.Body)
			}
		}
		if n := e.requests(gostub.KindZip, zip(gostub.Vendored, "v1.0.0")); n != 1 {
			t.Errorf("the stub was asked for the zip %d times, want once", n)
		}
		if got := e.record("go-sum", gostub.Vendored, "v1.0.0"); !strings.HasPrefix(got, "verified ") {
			t.Errorf("the record is %q, want the database's", got)
		}
	})

	t.Run("a second version is one more lookup, and no tile is read twice", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-sum", zip(gostub.Summed, "v1.1.0")); a.Status != http.StatusOK {
			t.Fatalf("the zip: %d %q", a.Status, a.Body)
		}
		if n := e.lookups(gostub.Summed, "v1.1.0"); n != 1 {
			t.Errorf("the second version was looked up %d times, want once", n)
		}
		for _, en := range e.stub.Counts().Entries {
			if en.Kind == gostub.KindSumTile && en.Count != 1 {
				t.Errorf("the tile %s was read %d times, want once", en.Path, en.Count)
			}
		}
	})

	t.Run("a version the database records with other hashes is not stored", func(t *testing.T) {
		e := e.at(t)
		want(t, e.get("go-sum", zip(gostub.Lie, "v1.0.0")), http.StatusBadGateway, "upstream_integrity_mismatch")
		want(t, e.get("go-sum", gostub.Lie+"/@v/v1.0.0.mod"), http.StatusBadGateway, "upstream_integrity_mismatch")
		if v := e.versions("go-sum", gostub.Lie); v != "" {
			t.Errorf("the remote holds %q of a module whose files the database contradicts", v)
		}
		// The event is written after the answer (the audit's recorder): it is awaited.
		deadline := time.Now().Add(15 * time.Second)
		for e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'proxy.integrity_mismatch' AND details->>'path' LIKE $1`, gostub.Lie+"/%") < 2 {
			if time.Now().After(deadline) {
				t.Fatal("no security event for each refused fill within 15 s")
			}
			time.Sleep(50 * time.Millisecond)
		}
	})

	t.Run("a zip the database contradicts streams all but its tail to its client and is not stored", func(t *testing.T) {
		e := e.at(t)
		full := gostub.ZipOf(gostub.Streamed, gostub.Version{Version: "v1.0.0", Pad: 96 << 10})
		a := e.get("go-sum", zip(gostub.Streamed, "v1.0.0"))
		// The status line left with the first bytes; the hook refused the spooled whole before the last 64 KiB, so the answer is cut.
		if a.Status != http.StatusOK || a.Header.Get("Content-Length") != strconv.Itoa(len(full)) || len(a.Body) > len(full)-64<<10 ||
			!bytes.Equal(a.Body, full[:len(a.Body)]) {
			t.Fatalf("got %d, %d of %s bytes, want 200 and a prefix of the %d bytes without the withheld 64 KiB", a.Status, len(a.Body),
				a.Header.Get("Content-Length"), len(full))
		}
		if v := e.versions("go-sum", gostub.Streamed); v != "" {
			t.Errorf("the remote holds %q of a module whose zip the database contradicts", v)
		}
	})

	t.Run("a database set later, with require, looks the stored versions up again", func(t *testing.T) {
		e := e.at(t)
		stored := map[string][]byte{}
		for _, m := range []string{gostub.Summed, gostub.Lie, gostub.Unsummed} {
			a := e.get("go-sum-later", zip(m, "v1.0.0"))
			if a.Status != http.StatusOK {
				t.Fatalf("%s without a database: %d %q", m, a.Status, a.Body)
			}
			stored[m] = a.Body
			if got := e.record("go-sum-later", m, "v1.0.0"); got != "notChecked  " {
				t.Fatalf("%s without a database is recorded %q, want notChecked", m, got)
			}
		}
		require := func(url string) {
			t.Helper()
			a := e.st.Do(e.r, http.MethodPatch, "/api/v1/projects/"+project+"/repositories/go-sum-later", e.admin, map[string]any{
				"go":     map[string]any{"checksumDatabase": vkey + " " + url},
				"remote": map[string]any{"integrity": map[string]any{"checksumPolicy": "require"}},
			}, "Content-Type", "application/merge-patch+json", "If-Match", "*")
			if a.Status != http.StatusOK {
				t.Fatalf("the change of the database and the policy: %d %s", a.Status, a.Body)
			}
		}
		// sum-reader may read the remote and not fill it.
		read := func(repo, p string) testenv.Answer {
			return e.st.Do(e.r, http.MethodGet, "/api/go/"+project+"/"+repo+"/"+p, readerToken, nil)
		}
		// The addresses that ask no upstream: the files address of the remote and of a virtual repository no other member of which serves
		// the version, and a copy (Q-GO-10790).
		files := func(repo, p string) testenv.Answer {
			return e.st.Do(e.r, http.MethodGet, "/files/"+project+"/"+repo+"/"+p, e.admin, nil)
		}
		notVerified := func(module, virtual string) {
			t.Helper()
			for _, repo := range []string{"go-sum-later", virtual} {
				if a := files(repo, zip(module, "v1.0.0")); a.Status != http.StatusForbidden || !bytes.Contains(a.Body, []byte(`"go_not_verified"`)) ||
					!bytes.Contains(a.Body, []byte("the checksum database "+gostub.SumHost+" has not verified it")) {
					t.Errorf("%s at the files address of %s: %d %s, want 403 go_not_verified", module, repo, a.Status, a.Body)
				}
			}
			a := e.st.Do(e.r, http.MethodPost, "/api/v1/projects/"+project+"/repositories/go-sum-later/packages/"+strings.ReplaceAll(module, "/", "%2F")+
				"/versions/v1.0.0/copy", e.admin, map[string]any{"target": project + "/go-copies"})
			if a.Status != http.StatusOK || !bytes.Contains(a.Body, []byte(`"go_not_verified"`)) || e.versions("go-copies", module) != "" {
				t.Errorf("the copy of %s: %d %s, want it refused with go_not_verified and nothing stored", module, a.Status, a.Body)
			}
		}
		// While the database cannot be asked, no stored version without a verified record is served, and nothing of it changes.
		require(e.run.DownSumURL())
		want(t, e.get("go-sum-later", zip(gostub.Summed, "v1.0.0")), http.StatusBadGateway, "The checksum database "+gostub.SumHost+" cannot be read")
		if v, r := e.versions("go-sum-later", gostub.Summed), e.record("go-sum-later", gostub.Summed, "v1.0.0"); v != "v1.0.0" || r != "notChecked  " {
			t.Errorf("after the refusal the remote holds %q with the record %q, want v1.0.0 and notChecked", v, r)
		}
		notVerified(gostub.Summed, "go-sum-alone")
		if a := files("go-sum-both", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK || a.Header.Get("Quader-Resolved-From") != "go-sum" ||
			!bytes.Equal(a.Body, stored[gostub.Summed]) {
			t.Errorf("the files address of a virtual repository whose next member serves the version (Q-GO-17100): %d from %q, want the zip from go-sum",
				a.Status, a.Header.Get("Quader-Resolved-From"))
		}
		require(e.run.SumURL())
		before := e.lookups(gostub.Summed, "v1.0.0")
		want(t, read("go-sum-later", zip(gostub.Summed, "v1.0.0")), http.StatusForbidden, "populate_not_permitted")
		want(t, read("go-sum-alone", zip(gostub.Summed, "v1.0.0")), http.StatusForbidden, "populate_not_permitted")
		if a := read("go-sum-both", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK || a.Header.Get("Quader-Resolved-From") != "go-sum" {
			t.Errorf("a virtual repository whose next member serves the version: %d from %q, want 200 from go-sum", a.Status, a.Header.Get("Quader-Resolved-From"))
		}
		if n := e.lookups(gostub.Summed, "v1.0.0") - before; n != 0 {
			t.Errorf("a caller who may not fill made the remote ask the database %d times", n)
		}
		if a := e.get("go-sum-later", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK {
			t.Errorf("a stored version the database holds: %d %q", a.Status, a.Body)
		}
		if a := read("go-sum-later", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK {
			t.Errorf("a stored version once it is verified, to a caller who may not fill: %d %q", a.Status, a.Body)
		}
		if got, want := e.record("go-sum-later", gostub.Summed, "v1.0.0"), "verified "+zipHash+" "+modHash; got != want {
			t.Errorf("a stored version the database holds is recorded %q, want %q", got, want)
		}
		for _, repo := range []string{"go-sum-later", "go-sum-both"} {
			if a := files(repo, zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK || !bytes.Equal(a.Body, stored[gostub.Summed]) {
				t.Errorf("a verified version at the files address of %s: %d %.200s, want the stored zip", repo, a.Status, a.Body)
			}
		}
		// A version is verified as a whole (Q-GO-10792): the stored zip the database contradicts refuses the version's .mod as well.
		want(t, e.get("go-sum-later", gostub.Lie+"/@v/v1.0.0.mod"), http.StatusBadGateway, "The stored zip of "+gostub.Lie+" v1.0.0 has the hash")
		want(t, e.get("go-sum-later", zip(gostub.Lie, "v1.0.0")), http.StatusBadGateway, "upstream_integrity_mismatch")
		if got := e.record("go-sum-later", gostub.Lie, "v1.0.0"); got != "notChecked  " {
			t.Errorf("a stored version the database contradicts is recorded %q, want its record kept", got)
		}
		notVerified(gostub.Lie, "go-sum-both")
		// The refusal writes the security event of a contradicted fill, with the stored bytes' SHA-256, after the answer: it is awaited.
		lie, sum := zip(gostub.Lie, "v1.0.0"), sha256.Sum256(stored[gostub.Lie])
		deadline := time.Now().Add(15 * time.Second)
		for e.st.Number(`SELECT count(*) FROM audit_event WHERE action = 'proxy.integrity_mismatch' AND repository = $1 AND path = $2
			AND details->>'computedSha256' = $3`, project+"/go-sum-later", lie, hex.EncodeToString(sum[:])) < 1 {
			if time.Now().After(deadline) {
				t.Fatal("no security event with the stored bytes' SHA-256 for the refused stored zip within 15 s")
			}
			time.Sleep(50 * time.Millisecond)
		}
		want(t, e.get("go-sum-later", zip(gostub.Unsummed, "v1.0.0")), http.StatusBadGateway, "upstream_digest_missing")
		if got := e.record("go-sum-later", gostub.Unsummed, "v1.0.0"); got != "notInDatabase  " {
			t.Errorf("a stored version the database lacks is recorded %q, want notInDatabase", got)
		}
	})

	t.Run("a version the database does not hold is stored as such, and require refuses it", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-sum", zip(gostub.Unsummed, "v1.0.0")); a.Status != http.StatusOK {
			t.Fatalf("verify-if-available: %d %q", a.Status, a.Body)
		}
		if got := e.record("go-sum", gostub.Unsummed, "v1.0.0"); got != "notInDatabase  " {
			t.Errorf("the record is %q, want notInDatabase", got)
		}
		want(t, e.get("go-sum-require", zip(gostub.Unsummed, "v1.0.0")), http.StatusBadGateway, "upstream_digest_missing")
		if v := e.versions("go-sum-require", gostub.Unsummed); v != "" {
			t.Errorf("require stored %q of a version the database does not hold", v)
		}
		if a := e.get("go-sum-require", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusOK {
			t.Errorf("require refused a version the database holds: %d %q", a.Status, a.Body)
		}
	})

	t.Run("a database that cannot be read stores nothing", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-sum-down", zip(gostub.Summed, "v1.0.0")); a.Status != http.StatusBadGateway {
			t.Fatalf("got %d %q, want 502", a.Status, a.Body)
		}
		if v, r := e.versions("go-sum-down", gostub.Summed), e.record("go-sum-down", gostub.Summed, "v1.0.0"); v != "" || r != "" {
			t.Errorf("the remote holds %q with the record %q", v, r)
		}
	})

	t.Run("a private module is stored unchecked and never looked up", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-sum", zip(gostub.Secret, "v1.0.0")); a.Status != http.StatusOK {
			t.Fatalf("the zip: %d %q", a.Status, a.Body)
		}
		if got := e.record("go-sum", gostub.Secret, "v1.0.0"); got != "notChecked  " {
			t.Errorf("the record is %q, want notChecked", got)
		}
		if n := e.lookups(gostub.Secret, "v1.0.0"); n != 0 {
			t.Errorf("the database was asked for a private module %d times", n)
		}
	})

	t.Run("a note whose signature does not verify stores nothing", func(t *testing.T) {
		e := e.at(t)
		want(t, e.get("go-sum-tampered", zip(gostub.Summed, "v1.1.0")), http.StatusBadGateway, "upstream_integrity_mismatch")
		if v := e.versions("go-sum-tampered", gostub.Summed); v != "" {
			t.Errorf("the remote holds %q after a note that does not verify", v)
		}
	})

	t.Run("the relay answers supported to a caller who may fill the remote", func(t *testing.T) {
		e := e.at(t)
		if a := e.get("go-sum", "sumdb/"+gostub.SumHost+"/supported"); a.Status != http.StatusOK || len(a.Body) != 0 {
			t.Fatalf("supported: %d %q", a.Status, a.Body)
		}
		// Where the remote does not relay, supported is 403, never 404, which would send the go command to the database itself (Q-GO-44).
		want(t, e.get("go-plain", "sumdb/"+gostub.SumHost+"/supported"), http.StatusForbidden, "go_sumdb_not_relayed")
		want(t, e.get("go-sum", "sumdb/sum.golang.org/supported"), http.StatusForbidden, "go_sumdb_not_relayed")
		before := e.requests(gostub.KindSumLatest, "/latest")
		a := e.st.Do(e.r, http.MethodGet, "/api/go/"+project+"/go-sum-deploy/sumdb/"+gostub.SumHost+"/supported", readerToken, nil)
		want(t, a, http.StatusForbidden, "go_sumdb_not_relayed")
		if n := e.requests(gostub.KindSumLatest, "/latest") - before; n != 0 {
			t.Errorf("a caller who may not fill made the remote ask the database %d times", n)
		}
	})

	t.Run("the relay passes lookups, tiles and the latest head through its cache", func(t *testing.T) {
		e := e.at(t)
		lookup := "sumdb/" + gostub.SumHost + "/lookup/" + gostub.Summed + "@v1.0.0"
		before := e.lookups(gostub.Summed, "v1.0.0")
		a := e.get("go-sum", lookup)
		if a.Status != http.StatusOK || !strings.Contains(string(a.Body), gostub.Summed+" v1.0.0 "+zipHash) {
			t.Fatalf("the lookup: %d %q", a.Status, a.Body)
		}
		if n := e.lookups(gostub.Summed, "v1.0.0") - before; n != 0 {
			t.Errorf("the database was asked %d times for a lookup the remote made before, want none", n)
		}
		var tile string
		for _, en := range e.stub.Counts().Entries {
			if en.Kind == gostub.KindSumTile && stubkit.HostName(en.Host) == gostub.SumHost && !strings.Contains(en.Path, "/tampered/") {
				tile = en.Path
				break
			}
		}
		if tile == "" {
			t.Fatal("the lookups read no tile")
		}
		if a := e.get("go-sum", "sumdb/"+gostub.SumHost+tile); a.Status != http.StatusOK || len(a.Body) == 0 {
			t.Fatalf("the tile %s: %d %q", tile, a.Status, a.Body)
		}
		if n := e.requests(gostub.KindSumTile, tile); n != 1 {
			t.Errorf("the tile %s was read %d times, want once in all", tile, n)
		}
		before = e.requests(gostub.KindSumLatest, "/latest")
		for range 2 {
			if a := e.get("go-sum", "sumdb/"+gostub.SumHost+"/latest"); a.Status != http.StatusOK || !strings.HasPrefix(string(a.Body), "go.sum database tree\n") {
				t.Fatalf("latest: %d %q", a.Status, a.Body)
			}
		}
		if n := e.requests(gostub.KindSumLatest, "/latest") - before; n != 1 {
			t.Errorf("the latest head twice was asked %d times, want once within its minute", n)
		}
	})

	t.Run("the longest identity of a database is stored and read again", func(t *testing.T) {
		e := e.at(t)
		random := make([]byte, 1950)
		_, _ = rand.Read(random)
		id := base64.StdEncoding.EncodeToString(random) // 2,600 characters that do not compress
		st, repo := e.sumStore(), e.st.Number(`SELECT id FROM repositories WHERE key = 'go-plain'`)
		put := func(id string) error {
			return st.PutSumRecord(t.Context(), nil, repo, gostub.Summed, "v9.0.0", rows.SumRecord{State: rows.SumAbsent, Database: id})
		}
		if err := put(id); err != nil {
			t.Fatalf("the record: %v", err)
		}
		if r, found, err := st.SumRecord(t.Context(), nil, repo, gostub.Summed, "v9.0.0"); err != nil || !found || r.Database != id {
			t.Errorf("the record read again: %v %v", found, err)
		}
		if ok, err := st.SwapSumHead(t.Context(), id, nil, []byte("head")); err != nil || !ok {
			t.Fatalf("the tree head: %v %v", ok, err)
		}
		if head, err := st.SumHead(t.Context(), id); err != nil || string(head) != "head" {
			t.Errorf("the tree head read again: %q %v", head, err)
		}
		if put(id+"A") == nil {
			t.Error("a record takes an identity of 2,601 bytes")
		}
	})

	t.Run("the relay refuses a private module's lookup without asking", func(t *testing.T) {
		e := e.at(t)
		want(t, e.get("go-sum", "sumdb/"+gostub.SumHost+"/lookup/"+gostub.Secret+"@v1.0.0"), http.StatusNotFound, "private")
		if n := e.lookups(gostub.Secret, "v1.0.0"); n != 0 {
			t.Errorf("the database was asked for a private module %d times", n)
		}
	})
}
