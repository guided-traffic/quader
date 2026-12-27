package gomod

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/repository"
)

// TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord: the check every route asks before it serves a stored file (R-GO-012,
// Q-GO-10790), over the remote's settings and what it holds of a version: under require a .zip and a .mod are served only with a verified
// record of the remote's database, a .zip whose own hash is not the record's is not, and the refusal says what is missing (Q-GO-10791) and holds the version back (Q-GO-17100); a
// private module, every other policy, path and class pass. In memory, milliseconds.
func TestR_GO_012_RequireServesNoStoredFileWithoutAVerifiedRecord(t *testing.T) {
	const (
		lib   = "git.example.com/acme/lib"
		db    = "sum.golang.org"
		other = "sum.example.com"
	)
	key := knownKeys(db)[1]
	verified := rows.SumRecord{State: rows.SumVerified, ZipHash: "h1:zip", ModHash: "h1:mod", Database: db}
	zip, _ := ZipPath(lib, "v1.0.0")
	mod, _ := ModPath(lib, "v1.0.0")
	info, _ := infoPath(lib, "v1.0.0")
	const noDatabase, notYet = "its go.checksumDatabase names no checksum database", "the checksum database " + db + " has not verified it"
	for _, c := range []struct {
		name     string
		class    formats.Class
		path     string // both files when empty
		settings rows.SumServed
		record   rows.SumRecord
		zipHash  string // the row's, "" for no row
		refusal  string // words of the 403, "" serves the file
	}{
		{name: "verified", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db}, record: verified, zipHash: "h1:zip"},
		{name: "a .mod verified before its zip is stored", path: mod, settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db}, record: verified},
		{name: "no record", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db}, zipHash: "h1:zip", refusal: notYet},
		{
			name: "stored without a lookup", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db},
			record: rows.SumRecord{State: rows.SumUnchecked}, zipHash: "h1:zip", refusal: notYet,
		},
		{
			name: "not in the database", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db},
			record: rows.SumRecord{State: rows.SumAbsent, Database: db}, zipHash: "h1:zip", refusal: notYet,
		},
		{
			name: "verified by another database", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db},
			record: rows.SumRecord{State: rows.SumVerified, ZipHash: "h1:zip", Database: other}, zipHash: "h1:zip", refusal: notYet,
		},
		{
			name: "verified by the name, checked by a key", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: key},
			record: verified, zipHash: "h1:zip", refusal: notYet,
		},
		{
			name: "a stored zip of another hash", path: zip, settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db},
			record: verified, zipHash: "h1:other", refusal: notYet,
		},
		{name: "no database", settings: rows.SumServed{Policy: repository.ChecksumRequire}, record: verified, zipHash: "h1:zip", refusal: noDatabase},
		{
			name: "a setting that names no database", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: "nonsense"},
			record: verified, zipHash: "h1:zip", refusal: noDatabase,
		},
		{name: "a private module", settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db, Private: "git.example.com"}, zipHash: "h1:zip"},
		{name: "a private module without a database", settings: rows.SumServed{Policy: repository.ChecksumRequire, Private: "git.example.com"}, zipHash: "h1:zip"},
		{name: "verify-if-available", settings: rows.SumServed{Policy: repository.ChecksumVerifyIfAvailable, Database: db}, zipHash: "h1:zip"},
		{name: "ignore", settings: rows.SumServed{Policy: repository.ChecksumIgnore, Database: db}, zipHash: "h1:zip"},
		{name: "a policy that is not set", settings: rows.SumServed{Database: db}, zipHash: "h1:zip"},
		{name: "a document", path: info, settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db}},
		{name: "a local repository", class: formats.Local, settings: rows.SumServed{Policy: repository.ChecksumRequire, Database: db}, zipHash: "h1:zip"},
	} {
		t.Run(c.name, func(t *testing.T) {
			h := formattest.NewHost(New(), hostOptions())
			tw := twinOf(h)
			tw.settings = c.settings
			k := vkey{1, lib, "v1.0.0"}
			tw.sums[k] = c.record
			if c.zipHash != "" {
				tw.versions[k] = rows.Version{RepoID: 1, Module: lib, Version: "v1.0.0", ZipHash: c.zipHash}
			}
			class, paths := c.class, []string{zip, mod}
			if class == "" {
				class = formats.Remote
			}
			if c.path != "" {
				paths = []string{c.path}
			}
			for _, p := range paths {
				ref := formats.RepoRef{ID: 1, Class: class, Format: ID}
				err := New().ServeCheck(t.Context(), h, ref, formats.ItemRef{Repo: ref, Path: p}, formats.ServeStored)
				if c.refusal == "" {
					if err != nil {
						t.Errorf("%s: %v, want it served", p, err)
					}
					continue
				}
				if e, ok := errs.As(err); !ok || e.Kind != errs.Forbidden || e.Code != errs.CodeGoNotVerified || !strings.Contains(e.Detail, c.refusal) || !errs.IsHeldBack(err) {
					t.Errorf("%s: %v, want go_not_verified with %q, marked as held back", p, err, c.refusal)
				}
			}
		})
	}
}
