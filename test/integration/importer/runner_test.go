//go:build integration

package importer

import (
	"bytes"
	"context"
	"strings"
	"testing"

	imp "github.com/guided-traffic/quader/internal/importer"
)

// importRow is a format's row of the importer's runner cases: how an import from the format's test source into its target repository
// is built, how the cases put a package into the source, and what only this format does. The runner's cases (runnerCases) are the
// same for every row, each under a package name of its own in one installation; a new format adds a row.
type importRow struct {
	format string
	// opts builds an import of names from the format's source into its target repository with a token.
	opts func(token string, names ...string) imp.Options
	// name is a package name of the format for a case.
	name func(what string) string
	// seed puts the format's versions of a package into the source and returns how many there are.
	seed func(t *testing.T, name string) int
	// wrongDigest makes the source announce a digest the file of a package does not have.
	wrongDigest func(t *testing.T, name string)
	// other is a second source of the format whose version name@1.0.0 holds other bytes than seedOne puts into the source; nil where
	// the conflict is held below this tier (the format's importer unit test).
	other func(t *testing.T, name string) imp.Options
	// seedOne puts name@version into the source with the bytes of the format's plain package.
	seedOne func(t *testing.T, name, version string)
	// stored counts the versions of a package the target holds.
	stored func(name string) int64
	// imported checks what only this format's import of the package carries (dist-tags, the listing, what is not kept).
	imported func(t *testing.T, rep *imp.Report, name string)
	// own are the cases only this format has.
	own func(t *testing.T)
}

// TestR_IMP_004_EveryFormatIsImportedThroughItsPublishRoad runs the importer against one installation: the runner's cases for every
// format's row, then the cases only one format has. The sources are the counting test upstreams behind TLS, the targets local
// repositories of one replica; every case counts what it changed, so the cases share the installation.
func TestR_IMP_004_EveryFormatIsImportedThroughItsPublishRoad(t *testing.T) {
	e := newEnv(t)
	for _, row := range []importRow{e.npmRow(), e.nugetRow(), e.ansibleRow(e.startAnsible())} {
		t.Run(row.format, func(t *testing.T) {
			e := e.at(t)
			e.runnerCases(t, row)
			if row.own != nil {
				row.own(t)
			}
		})
	}
}

// runnerCases are the importer's cases that are the same for every format: the target writes every version through its publish road
// with the source's digests, a second run skips, a file that is not its announced digest and a token without the publish right
// store nothing, and a version the target holds with other bytes is a conflict that writes nothing.
func (e *env) runnerCases(t *testing.T, row importRow) {
	full := row.name("full")
	t.Run("R-IMP-004 a full import takes the road of a publish with the source's digests", func(t *testing.T) {
		e := e.at(t)
		n := row.seed(t, full)
		before, beforeBy := e.published(), e.publishedBy(e.writerID)
		rep, err := imp.Run(context.Background(), row.opts(e.writer, full))
		if err != nil || !rep.OK() {
			t.Fatalf("run: %v %+v", err, rep)
		}
		if got := row.stored(full); got != int64(n) {
			t.Errorf("%d versions stored, the source holds %d", got, n)
		}
		// The audit event of a publish, written by the target, for every version and by the token's principal (R-IMP-004).
		if got, by := e.published()-before, e.publishedBy(e.writerID)-beforeBy; got != int64(n) || by != int64(n) {
			t.Errorf("%d publish events, %d by the importing user, want %d", got, by, n)
		}
		e.sameDigests(t, row.opts(e.writer, full), full)
		if row.imported != nil {
			row.imported(t, rep, full)
		}
	})
	t.Run("R-IMP-006 a second run skips what is there and writes nothing", func(t *testing.T) {
		e := e.at(t)
		before := e.published()
		rep, err := imp.Run(context.Background(), row.opts(e.writer, full))
		if err != nil || !rep.OK() {
			t.Fatalf("second run: %v %+v", err, rep)
		}
		for _, v := range pkgOf(t, rep, full).Versions {
			if v.Outcome != imp.OutcomeSkipped {
				t.Errorf("%s: %+v, want skipped", v.Version, v)
			}
		}
		if got := e.published() - before; got != 0 {
			t.Errorf("a second run wrote %d publish events", got)
		}
	})
	t.Run("R-IMP-004 a file that is not its announced digest is refused and nothing is sent", func(t *testing.T) {
		e := e.at(t)
		bad := row.name("digest")
		row.seedOne(t, bad, "1.0.0")
		row.wrongDigest(t, bad)
		before := e.published()
		rep, err := imp.Run(context.Background(), row.opts(e.writer, bad))
		if err != nil {
			t.Fatal(err)
		}
		e.nothingStored(t, row, rep, bad, before, imp.CodeDigestMismatch)
	})
	t.Run("R-IMP-004 a token without the publish right is refused per package and nothing is stored", func(t *testing.T) {
		e := e.at(t)
		refused := row.name("forbidden")
		row.seedOne(t, refused, "1.0.0")
		before := e.published()
		rep, err := imp.Run(context.Background(), row.opts(e.reader, refused))
		if err != nil {
			t.Fatalf("a refused package does not stop the run: %v", err)
		}
		e.nothingStored(t, row, rep, refused, before, imp.CodeForbidden)
	})
	if row.other == nil {
		return
	}
	t.Run("R-IMP-006 a version with other content is a conflict and nothing is overwritten", func(t *testing.T) {
		e := e.at(t)
		clash := row.name("conflict")
		// The target holds clash@1.0.0 as another registry published it ...
		if rep, err := imp.Run(context.Background(), row.other(t, clash)); err != nil || !rep.OK() {
			t.Fatalf("seeding: %v %+v", err, rep)
		}
		o := row.opts(e.writer, clash)
		stored := e.heldDigests(t, o, clash)["1.0.0"]
		// ... and the source holds the same number with other bytes, and a second version.
		row.seedOne(t, clash, "1.0.0")
		row.seedOne(t, clash, "1.1.0")
		before := e.published()
		rep, err := imp.Run(context.Background(), o)
		if err != nil {
			t.Fatal(err)
		}
		if p := pkgOf(t, rep, clash); p.Count(imp.OutcomeConflict) != 1 || p.Count(imp.OutcomeImported) != 1 || rep.OK() {
			t.Fatalf("outcomes %+v, want one conflict and one import, and a report that is not clean", p.Versions)
		}
		if got := e.heldDigests(t, o, clash)["1.0.0"]; !sameSums(got, stored) {
			t.Errorf("the stored version changed: %x, was %x", got, stored)
		}
		if got := e.published() - before; got != 1 {
			t.Errorf("%d publish events, want 1 (the second version; the conflict wrote nothing)", got)
		}
	})
}

// nothingStored holds a run that was refused for every version of a package: each version failed with code, the target holds none of
// them, no publish event was written, and the report is not clean.
func (e *env) nothingStored(t *testing.T, row importRow, rep *imp.Report, name string, before int64, code string) {
	t.Helper()
	for _, v := range pkgOf(t, rep, name).Versions {
		if v.Outcome != imp.OutcomeFailed || v.Code != code {
			t.Errorf("%s: %+v, want failed %s", v.Version, v, code)
		}
	}
	if got := row.stored(name); got != 0 {
		t.Errorf("%d versions stored", got)
	}
	if got := e.published() - before; got != 0 {
		t.Errorf("%d publish events", got)
	}
	if rep.OK() {
		t.Error("the report of a refused import is clean")
	}
}

// sameDigests holds that the target stores every version of a package with the digest the source announced for it: the source's plan
// and the target's registration, each read through the format's own adapter.
func (e *env) sameDigests(t *testing.T, o imp.Options, name string) {
	t.Helper()
	plan, err := o.Format.Plan(context.Background(), o.Source, name)
	if err != nil {
		t.Fatal(err)
	}
	held := e.heldDigests(t, o, name)
	for _, v := range plan.Versions {
		if got := held[strings.ToLower(v.Version)][v.Want.Alg]; len(v.Want.Sum) == 0 || !bytes.Equal(got, v.Want.Sum) {
			t.Errorf("%s@%s: %s %x in the target, %x in the source", name, v.Version, v.Want.Alg, got, v.Want.Sum)
		}
	}
}

// heldDigests reads the digests of the stored files of a package, by version, from the target.
func (e *env) heldDigests(t *testing.T, o imp.Options, name string) map[string]map[string][]byte {
	t.Helper()
	held, _, err := o.Format.Held(context.Background(), o.Target, name)
	if err != nil {
		t.Fatal(err)
	}
	out := map[string]map[string][]byte{}
	for v, h := range held {
		out[strings.ToLower(v)] = h.Digests
	}
	return out
}

func sameSums(a, b map[string][]byte) bool {
	if len(a) == 0 || len(a) != len(b) {
		return false
	}
	for alg, sum := range a {
		if !bytes.Equal(sum, b[alg]) {
			return false
		}
	}
	return true
}
