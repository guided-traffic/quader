//go:build integration

package nuget

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"fmt"
	"os/exec"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/google/uuid"
	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// past is one package of the restore test. before and after are its steps around the restore point: P<n> pushes 1.<n>.0, Y<n> its
// symbol package, Z<n> that of another build, S<n> deletes the symbol package alone, L<n> unlists the version, K<n> relists it, W<n>
// deprecates it, C<n> clears that, D<n> deletes its .nupkg,
// R restores the package's last deletion, O also where that replaces what is there now. forged are entries somebody else wrote into the
// journal, with the time of the restore point, so before every genuine one of the same number: a letter, the number and the bytes named,
// a the package's own, b another build: A package.published, X package.deleted, U package.metadata_changed that unlists, D
// artifact.deleted, S artifact.deployed with a stored file, R artifact.restored of the last deletion. source is what a client sees at the end, restored what it sees after the restore, ""
// for the same.
type past struct{ name, before, after, forged, source, restored string }

// TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid: `quader admin post-restore` replays the journal into the database of a
// restore point, and every version is there what it was at the source: listed or not, deprecated or not, and served with its own bytes and
// its symbol package, or gone with its number refused; also a version the backup held in the trash can and the source restored. A version pushed after the
// backup is lost with it, its number reserved for its bytes. No forged entry gives a number to bytes the source did not serve under it,
// whichever comes first (Q-NUGET-112, Q-NUGET-259). The restore point is a copy of the installation's database, the command the binary,
// the view a replica's on the copy. One installation, 34 versions of a few hundred bytes, with symbols of 8 KB.
func TestR_NUGET_033_APostRestoreShowsEveryVersionAsTheSourceDid(t *testing.T) {
	e := &pastEnv{wenv: newWriteEnv(t), builds: map[string][]byte{}, deletions: map[string]*string{}}
	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-a", Role: "all", Env: []string{
		"QUADER_BACKUP_REVOCATION_JOURNAL_SHIP_INTERVAL=1s", "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	packages := []past{
		{"deleted", "P1 P2 Y2", "D2", "", "1.1.0 1.2.0=refused", ""},
		{"restored", "P1 P2 L2", "D2 R", "", "1.1.0 1.2.0(unlisted)", ""},
		{"back-from-trash", "P1 P2 Y2 D2", "R", "", "1.1.0 1.2.0+symbols", ""},
		{"back-from-nothing", "P1 D1", "R", "", "1.1.0", ""},
		{"back-and-deleted", "P1 P2 D2", "R D2", "", "1.1.0 1.2.0=refused", ""},
		{"before-the-backup", "P1 P2 D2 R", "", "", "1.1.0 1.2.0", ""},
		{"never-in-the-backup", "", "P1 D1", "", "1.1.0=refused", ""},
		{"lost", "P1", "P2", "", "1.1.0 1.2.0", "1.1.0 1.2.0=reserved"},
		{"lost-after-the-trash", "", "P1 D1 R", "", "1.1.0", "1.1.0=refused"}, // Q-NUGET-260, H-4725

		{"unlisted", "P1 P2", "L2", "", "1.1.0 1.2.0(unlisted)", ""},
		{"relisted", "P1 L1", "K1", "", "1.1.0", ""},
		{"unlisted-before-the-backup", "P1 L1 K1", "", "", "1.1.0", ""},
		{"deprecated", "P1", "W1", "", "1.1.0(deprecated)", ""},
		{"deprecation-cleared", "P1 W1", "C1", "", "1.1.0", ""},
		{"back-and-unlisted", "P1 D1", "R L1", "", "1.1.0(unlisted)", ""},

		{"symbols-back", "P1 Y1", "S1 R", "", "1.1.0+symbols", ""},
		{"symbols-replaced", "P1 Y1", "S1 Z1", "", "1.1.0+symbols(other)", "1.1.0"}, // H-4725
		{"symbols-exchanged", "P1 Y1 S1 Z1", "O", "", "1.1.0+symbols", ""},
		{"symbols-replaced-and-back", "P1 Y1", "S1 Z1 O", "", "1.1.0+symbols", ""},

		{"forged-addition", "P1", "P2", "A2b", "1.1.0 1.2.0", "1.1.0 1.2.0=refused"},
		{"forged-unused", "P1", "", "X2b", "1.1.0", "1.1.0 1.2.0=refused"},
		{"forged-on-live", "P1", "", "A1b X1b X1a D1b S1b U1b", "1.1.0", ""},
		{"forged-on-deleted", "P1", "D1", "A1b S1b S1a R1a", "1.1.0=refused", ""},
		{"forged-on-trashed", "P1 D1", "R", "A1b X1b X1a D1b", "1.1.0", ""},
		{"forged-removal", "P1", "", "D1a", "1.1.0", "1.1.0=refused"},
		{"forged-restore", "P1 D1", "", "R1a", "1.1.0=refused", "1.1.0"},
	}
	for _, p := range packages {
		e.steps(p.name, p.before)
	}
	e.indexed()
	database, at := e.st.RestorePoint(t)
	for _, p := range packages {
		e.steps(p.name, p.after)
	}
	e.indexed()
	for _, p := range packages {
		if got := e.shown(p.name, p.before+" "+p.after); got != p.source {
			t.Fatalf("%s: the source shows %q, want %q", p.name, got, p.source)
		}
		e.forge(p, at)
	}
	e.write(at, "package.published", map[string]any{"repository": 987654, "id": "elsewhere", "version": "1.1.0", "sha512": strings.Repeat("ab", 64)})
	for deadline := time.Now().Add(30 * time.Second); e.st.Number(`SELECT count(*) FROM revocation_outbox`) != 0; time.Sleep(100 * time.Millisecond) {
		if time.Now().After(deadline) {
			t.Fatal("the journal was not shipped within 30 s")
		}
	}
	if err := e.r.Stop(); err != nil {
		t.Fatal(err)
	}

	cmd := exec.Command(testenv.QuaderBinary(t), "admin", "post-restore", "--restored-to", at.Format(time.RFC3339)) //nolint:gosec // G204: the binary of this tree
	cmd.Env = testenv.ChildEnv(append(e.st.Environ(), "QUADER_DATABASE_NAME="+database, "QUADER_POD_NAME=post-restore")...)
	out, err := cmd.CombinedOutput()
	if err != nil {
		t.Fatalf("quader admin post-restore: %v\n%s", err, out)
	}
	conn, err := pgx.Connect(context.Background(), testenv.PgDSN(t, database))
	if err != nil {
		t.Fatal(err)
	}
	defer conn.Close(context.Background()) //nolint:errcheck // the test is over
	e.reported(string(out), conn)

	e.r = e.st.Start(t, testenv.ReplicaOptions{Name: "web-restored", Role: "all", Env: []string{
		"QUADER_DATABASE_NAME=" + database, "QUADER_JOBS_POLL_INTERVAL=200ms",
	}})
	indexed := func() {
		t.Helper()
		testenv.WaitFor(t, "the restored installation's indexing jobs", 60*time.Second, func() bool {
			var left int
			if err := conn.QueryRow(context.Background(), `SELECT count(*) FROM quader.job WHERE kind = 'nuget-symbol-index' AND state <> 'succeeded'`).Scan(&left); err != nil {
				t.Fatal(err)
			}
			return left == 0
		})
	}
	indexed()
	for _, p := range packages {
		want := p.restored
		if want == "" {
			want = p.source
		}
		if got := e.shown(p.name, p.before+" "+p.after+" "+p.forged); got != want {
			t.Errorf("%s: the restored installation shows %q, want %q", p.name, got, want)
		}
	}
	// The lost version comes back by a push of its own bytes, the lost symbols too, and the one a forged entry withheld from the trash can.
	e.steps("lost", "P2")
	e.steps("symbols-replaced", "Z1")
	if err := conn.QueryRow(context.Background(), lastDeletion, "forged-removal/%").Scan(e.last("forged-removal")); err != nil {
		t.Fatal(err)
	}
	e.steps("forged-removal", "R")
	indexed()
	for _, back := range []past{{name: "lost", before: "P1 P2", source: "1.1.0 1.2.0"}, {name: "symbols-replaced", before: "P1", source: "1.1.0+symbols(other)"}, {name: "forged-removal", before: "P1", source: "1.1.0"}} {
		if got := e.shown(back.name, back.before); got != back.source {
			t.Errorf("%s, brought back: %q, want %q", back.name, got, back.source)
		}
	}
}

// lastDeletion is the trash operation that holds the files of a package deleted last.
const lastDeletion = `SELECT trash_operation::text FROM quader.items WHERE path LIKE $1 AND trashed_at IS NOT NULL ORDER BY trashed_at DESC, id DESC LIMIT 1`

// pastEnv is the installation of the restore test: r is the replica the steps and the views go to.
type pastEnv struct {
	*wenv
	r         *testenv.Replica
	builds    map[string][]byte
	deletions map[string]*string
}

// last is the last deletion of a package.
func (e *pastEnv) last(name string) *string {
	if e.deletions[name] == nil {
		e.deletions[name] = new(string)
	}
	return e.deletions[name]
}

// build is a package archive, built once: a is the one a step pushes, any other name another build of the same version, sym the symbol
// package and sym2 that of another build; the package's assembly names the PDBs of both.
func (e *pastEnv) build(name, version, which string) []byte {
	key := name + version + which
	switch {
	case e.builds[key] != nil:
	case which == "sym":
		e.builds[key] = snupkg(e.t, name, version, "", map[string]string{"lib/" + name + ".pdb": string(pdbIn(e.t, symbolTestdata(e.t, "Acme.Symbols.1.0.0.snupkg")))})
	case which == "sym2":
		e.builds[key] = snupkg(e.t, name, version, "", map[string]string{"lib/" + name + ".pdb": string(rebuiltPDB(e.t))})
	default:
		e.builds[key] = nupkg(e.t, pkgSpec{id: name, version: version, description: "build " + which, entries: map[string]string{
			"lib/" + name + ".dll": assemblyOf(e.t, pdbIn(e.t, symbolTestdata(e.t, "Acme.Symbols.1.0.0.snupkg")), rebuiltPDB(e.t)),
		}})
	}
	return e.builds[key]
}

func (e *pastEnv) steps(name, steps string) {
	e.t.Helper()
	deprecation := "/api/v1/projects/it/repositories/nuget-local/packages/" + name + "/deprecation"
	for _, s := range strings.Fields(steps) {
		version := "1." + s[1:] + ".0"
		var a testenv.Answer
		switch s[0] {
		case 'P':
			a = e.push(e.r, "nuget-local", e.tokDev, e.build(name, version, "a"))
		case 'Y':
			a = e.pushSymbols(e.r, "nuget-local", e.tokDev, e.build(name, version, "sym"))
		case 'Z':
			a = e.pushSymbols(e.r, "nuget-local", e.tokDev, e.build(name, version, "sym2"))
		case 'S':
			a = e.st.Do(e.r, "DELETE", "/files/it/nuget-local/"+storedSymbols(name, version), e.tokDev, nil)
			*e.last(name) = e.st.Text(lastDeletion, name+"/%")
		case 'L':
			a = e.send(e.r, "DELETE", "nuget-local", name+"/"+version, e.tokDev)
		case 'K':
			a = e.send(e.r, "POST", "nuget-local", name+"/"+version, e.tokDev)
		case 'W':
			a = e.st.Do(e.r, "PUT", deprecation, e.tokDev, map[string]any{
				"version": version, "reasons": []string{"Legacy"}, "message": "do not use", "alternatePackage": map[string]any{"name": "Acme.New"},
			})
		case 'C':
			a = e.st.Do(e.r, "DELETE", deprecation+"?version="+version, e.tokDev, nil)
		case 'D':
			a = e.st.Do(e.r, "DELETE", "/files/it/nuget-local/"+storedPath(name, version), e.tokDev, nil)
			*e.last(name) = e.st.Text(lastDeletion, name+"/%")
		case 'R', 'O':
			a = e.st.Do(e.r, "POST", "/api/v1/trash-can/restorations", e.tokDev, map[string]any{"operationId": *e.last(name), "overwrite": s == "O"})
		}
		if a.Status/100 != 2 {
			e.t.Fatalf("%s: %s of %q: %d %s", name, s, steps, a.Status, a.Body)
		}
	}
}

func storedPath(name, version string) string {
	return name + "/" + version + "/" + name + "." + version + ".nupkg"
}

func storedSymbols(name, version string) string {
	return strings.TrimSuffix(storedPath(name, version), "nupkg") + "snupkg"
}

// forge writes the forged entries of a package into the outbox, which ships them as it ships the genuine ones.
func (e *pastEnv) forge(p past, at time.Time) {
	repo := e.st.Number(`SELECT id FROM repositories WHERE key = 'nuget-local'`)
	for _, s := range strings.Fields(p.forged) {
		version := "1." + s[1:2] + ".0"
		pkg := e.build(p.name, version, s[2:])
		number := map[string]any{"repository": repo, "id": p.name, "version": version, "sha512": sha512hex(pkg)}
		file := map[string]any{"repository": repo, "files": []any{
			map[string]any{"path": storedPath(p.name, version), "sha256": fmt.Sprintf("%x", sha256.Sum256(pkg))},
		}}
		switch s[0] {
		case 'A':
			e.write(at, "package.published", number)
		case 'X':
			e.write(at, "package.deleted", number)
		case 'U':
			e.write(at, "package.metadata_changed", map[string]any{
				"format": "nuget", "repository": repo, "package": p.name, "version": version, "change": "unlist",
				"files": []any{map[string]any{"sha256": fmt.Sprintf("%x", sha256.Sum256(pkg))}},
			})
		case 'D':
			e.write(at, "artifact.deleted", file)
		case 'S':
			e.write(at, "artifact.deployed", map[string]any{"stored": file})
		case 'R':
			file["operation"] = *e.last(p.name)
			e.write(at, "artifact.restored", file)
		}
	}
}

func (e *pastEnv) write(at time.Time, event string, entry map[string]any) {
	e.t.Helper()
	raw, err := json.Marshal(entry)
	if err != nil {
		e.t.Fatal(err)
	}
	e.st.Exec(`INSERT INTO revocation_outbox (id, at, event, entry) VALUES ($1, $2, $3, $4)`, uuid.NewString(), at, event, string(raw))
}

// reported checks what the replay says and records: the number two entries dispute with both digests, an entry about an unknown
// repository, and its own deletions as the restore's and in no journal, which holds the source's.
func (e *pastEnv) reported(out string, db *pgx.Conn) {
	e.t.Helper()
	disputed := []string{sha512hex(e.build("forged-addition", "1.2.0", "a")), sha512hex(e.build("forged-addition", "1.2.0", "b"))}
	warned, unknown := false, false
	for _, line := range strings.Split(out, "\n") {
		warned = warned || strings.Contains(line, "the number refuses every package") && strings.Contains(line, disputed[0]) && strings.Contains(line, disputed[1])
		unknown = unknown || strings.Contains(line, `"elsewhere 1.1.0"`) && strings.HasSuffix(line, "subject unknown")
	}
	if !warned || !unknown {
		e.t.Errorf("a warning with both digests: %t; the entry of an unknown repository: %t; in\n%s", warned, unknown, out)
	}
	var journaled, ofRestore, ofOthers int
	if err := db.QueryRow(context.Background(), `SELECT
		(SELECT count(*) FROM quader.revocation_outbox o JOIN quader.audit_event a ON a.id = o.id WHERE a.actor_name = 'restore'),
		count(*) FILTER (WHERE actor_name = 'restore'), count(*) FILTER (WHERE actor_name IS DISTINCT FROM 'restore' AND actor_name IS DISTINCT FROM 'dev')
		FROM quader.audit_event WHERE action = 'package.deleted'`).Scan(&journaled, &ofRestore, &ofOthers); err != nil {
		e.t.Fatal(err)
	}
	if journaled != 0 || ofRestore == 0 || ofOthers != 0 {
		e.t.Errorf("the replay journaled %d events, its deletions name the restore %d times and nobody %d times", journaled, ofRestore, ofOthers)
	}
}

// shown is what a client sees of the versions the steps name: each version the package's version list names and the feed serves with its
// own bytes, unlisted and deprecated where the registration says so, with its symbol package, its PDB beside it or not; and of any other number what a push of a third build
// answers.
func (e *pastEnv) shown(name, steps string) string {
	e.t.Helper()
	get := func(path string) testenv.Answer {
		return e.st.Do(e.r, "GET", "/api/nuget/it/nuget-local/v3/"+path, e.tokReader, nil)
	}
	var list struct {
		Versions []string `json:"versions"`
	}
	if a := get("flatcontainer/" + name + "/index.json"); a.Status == 200 {
		if err := json.Unmarshal(a.Body, &list); err != nil {
			e.t.Fatal(err)
		}
	}
	unlisted, deprecated := map[string]bool{}, map[string]bool{}
	var registration struct {
		Items []struct {
			Items []struct {
				CatalogEntry struct {
					Version     string          `json:"version"`
					Listed      bool            `json:"listed"`
					Deprecation json.RawMessage `json:"deprecation"`
				} `json:"catalogEntry"`
			} `json:"items"`
		} `json:"items"`
	}
	if a := get("registration-semver2/" + name + "/index.json"); a.Status == 200 {
		if err := json.Unmarshal(a.Body, &registration); err != nil {
			e.t.Fatal(err)
		}
	}
	for _, page := range registration.Items {
		for _, leaf := range page.Items {
			c := leaf.CatalogEntry
			unlisted[c.Version] = !c.Listed
			deprecated[c.Version] = strings.Contains(string(c.Deprecation), "do not use") && strings.Contains(string(c.Deprecation), "Acme.New")
		}
	}
	var out []string
	for _, n := range []string{"1", "2"} {
		if !strings.Contains(steps, n) {
			continue
		}
		version := "1." + n + ".0"
		a := get("flatcontainer/" + storedPath(name, version))
		listed, served := slices.Contains(list.Versions, version), a.Status == 200
		what := version
		switch {
		case listed != served:
			what += fmt.Sprintf("(listed=%t served=%t)", listed, served)
		case served && !bytes.Equal(a.Body, e.build(name, version, "a")):
			what += "(other bytes)"
		case !served:
			state := code(e.t, e.push(e.r, "nuget-local", e.tokDev, e.build(name, version, "probe")))
			what += "=" + map[string]string{"nuget_version_deleted": "refused", "nuget_version_reserved": "reserved"}[state]
		case unlisted[version]:
			what += "(unlisted)"
		case deprecated[version]:
			what += "(deprecated)"
		}
		file := func(path string) testenv.Answer {
			return e.st.Do(e.r, "GET", "/files/it/nuget-local/"+path, e.tokReader, nil)
		}
		symbols, pdb := file(storedSymbols(name, version)), file(name+"/"+version+"/.symbols/lib/"+name+".pdb")
		if symbols.Status == 200 {
			what += "+symbols"
			if !bytes.Equal(symbols.Body, e.build(name, version, "sym")) {
				what += "(other)"
			}
		}
		if (pdb.Status == 200) != (symbols.Status == 200) || pdb.Status == 200 && !bytes.Equal(pdb.Body, pdbIn(e.t, symbols.Body)) {
			what += fmt.Sprintf("(symbols=%d pdb=%d)", symbols.Status, pdb.Status)
		}
		out = append(out, what)
	}
	return strings.Join(out, " ")
}
