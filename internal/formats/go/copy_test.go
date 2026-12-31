package gomod

import (
	"bytes"
	"context"
	"errors"
	"io"
	"net/http"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/go/modpath"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
)

// copyPair is a source and a target repository over one data port, as the platform's two repositories share it.
func copyPair() (src, dst *formattest.Host) {
	o := hostOptions()
	src = formattest.NewHost(New(), o)
	o.RepoKey, o.RepoID, o.FirstID = "go-release", 2, 1<<20
	return src, formattest.NewHost(New(), o)
}

// remotePair is a remote repository and a local one over one data port.
func remotePair() (src, dst *formattest.Host) {
	src = remoteHost(kitRemote())
	return src, formattest.NewHost(New(), formattest.HostOptions{Data: twinOf(src), Resolver: proceedResolver{}, RepoKey: "go-release", RepoID: 2, FirstID: 1 << 20})
}

// fillModule stores the zip and the .mod of a module version in the remote h as a download through it does, looked up in no database.
func fillModule(t *testing.T, h *formattest.Host, module, v string, zip []byte) {
	t.Helper()
	zp, _ := ZipPath(module, v)
	mp, _ := ModPath(module, v)
	for p, b := range map[string][]byte{zp: zip, mp: []byte("module " + module + "\n\ngo 1.24\n")} {
		ins, err := inspectFill(h, p, b)
		if err != nil {
			t.Fatal(err)
		}
		if _, err := h.Fill(t.Context(), formats.Path{Path: p}, mediaZip, b, ins); err != nil {
			t.Fatal(err)
		}
	}
}

// copyModule copies the version v of module from src into dst as the platform does: the zip and, unless zipOnly, the .mod are linked at
// their own paths in dst on the same bytes (Unchanged where dst holds those bytes there, Replaced where it held others), then
// OnItemsCopied runs in dst's transaction for the copy's caller.
func copyModule(t *testing.T, src, dst *formattest.Host, module, v string, zipOnly bool) error {
	t.Helper()
	_, err := copyNoted(t, src, dst, module, v, zipOnly, false)
	return err
}

// copyNoted is copyModule with the note the copier said, zero for none; upstream marks the source's version as one a copy brought there
// out of a remote repository.
func copyNoted(t *testing.T, src, dst *formattest.Host, module, v string, zipOnly, upstream bool) (said formats.CopyNote, err error) {
	t.Helper()
	ctx := context.Background()
	sp, sv, ok := src.VersionRows(module, v)
	if !ok {
		t.Fatalf("the source holds no %s %s", module, v)
	}
	sv.Upstream = upstream
	ev := formats.CopyEvent{
		Source: src.Ref(), Target: dst.Ref(), Package: module, Version: v, TargetPackage: module, TargetVersion: v,
		SourcePackage: sp, SourceVersion: sv, Actor: "alice", Data: dst.FormatData(ID),
		Note: func(n formats.CopyNote) { said = n },
	}
	zp, _ := ZipPath(module, v)
	mp, _ := ModPath(module, v)
	paths := []string{zp, mp}
	if zipOnly {
		paths = paths[:1]
	}
	for _, p := range paths {
		it, ok, err := src.Items().Stat(ctx, src.Ref(), formats.Path{Path: p})
		if err != nil || !ok {
			t.Fatalf("the source's %s: %v %v", p, ok, err)
		}
		rc, err := src.Items().Open(ctx, it)
		if err != nil {
			t.Fatal(err)
		}
		data, err := io.ReadAll(rc)
		_ = rc.Close()
		if err != nil {
			t.Fatal(err)
		}
		ci := formats.CopiedItem{Source: it.Ref, Version: it.Version, SHA256: it.Digests.SHA256, Size: it.Size}
		held, ok, err := dst.Items().Stat(ctx, dst.Ref(), formats.Path{Path: p})
		switch {
		case err != nil:
			t.Fatal(err)
		case ok && bytes.Equal(held.Digests.SHA256, it.Digests.SHA256):
			ci.Target, ci.Unchanged = held.Ref, true
		case ok:
			ci.Replaced, ci.Target = held.Digests.SHA256, dst.PutItem(p, it.MediaType, data)
		default:
			ci.Target = dst.PutItem(p, it.MediaType, data)
		}
		ev.Items = append(ev.Items, ci)
	}
	rq, err := dst.NewRequest(ctx, http.MethodPut, zp, nil)
	if err != nil {
		t.Fatal(err)
	}
	err = dst.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		ev.Packages = w
		return New().OnItemsCopied(ctx, tx, ev)
	})
	return said, err
}

// TestR_GO_009_ACopyIsDecidedAsAPublishOfTheSameFiles: a module version copied into another repository is listed and served there with
// the source's h1: hashes, so a go.sum line made against the source holds, and package.published names the source; the same copy again
// changes nothing; a version the target holds with other files is refused (go_version_exists); a remote's version whose .mod is not
// cached is refused (go_not_cached); and after a move the version comes back into the source by its tombstone (R-GO-007, Q-GO-40,
// Q-GO-41). Milliseconds; module zips of a few hundred bytes.
func TestR_GO_009_ACopyIsDecidedAsAPublishOfTheSameFiles(t *testing.T) {
	const mod = "git.example.com/acme/lib"
	ctx := context.Background()
	src, dst := copyPair()
	for _, v := range []string{"v1.0.0", "v1.1.0", "v1.2.0"} {
		if err := publish(mod, v)(src); err != nil {
			t.Fatal(err)
		}
	}
	tw := twinOf(dst)
	published := len(tw.published)
	if err := copyModule(t, src, dst, mod, "v1.0.0", false); err != nil {
		t.Fatalf("the copy into an empty repository: %v", err)
	}
	from, _, _ := tw.Version(ctx, nil, 1, mod, "v1.0.0")
	to, found, _ := tw.Version(ctx, nil, 2, mod, "v1.0.0")
	if !found || to.State != rows.StateLive || to.ZipHash != from.ZipHash || to.ModHash != from.ModHash {
		t.Fatalf("the target's row %+v, want live with the source's hashes %s %s", to, from.ZipHash, from.ModHash)
	}
	if r, err := dst.Serve(ctx, http.MethodGet, mod+"/@v/list", nil, false); err != nil || r.Code != http.StatusOK || r.Body.String() != "v1.0.0\n" {
		t.Fatalf("the target's list: %v %d %q", err, r.Code, r.Body.String())
	}
	mp, _ := ModPath(mod, "v1.0.0")
	if r, err := dst.Serve(ctx, http.MethodGet, mp, nil, false); err != nil || r.Code != http.StatusOK {
		t.Fatalf("the target's .mod: %v %d", err, r.Code)
	}
	if got := tw.published[published:]; len(got) != 1 || got[0].CopiedFrom != src.Ref().Name.String() || got[0].ZipHash != from.ZipHash {
		t.Fatalf("package.published of the copy: %+v", got)
	}
	if err := copyModule(t, src, dst, mod, "v1.0.0", false); err != nil || len(tw.published) != published+1 {
		t.Fatalf("the same copy again: %v, %d events", err, len(tw.published)-published)
	}

	if r, err := put(dst, mod, "v1.1.0", moduleZip(mod, "v1.1.0", "other files", nil)); err != nil || r.Code != http.StatusCreated {
		t.Fatalf("the target's own v1.1.0: %v %d", err, r.Code)
	}
	if err := copyModule(t, src, dst, mod, "v1.1.0", false); !hasCode(err, errs.CodeGoVersionExists) {
		t.Fatalf("a version the target holds with other files: %v", err)
	}
	if err := copyModule(t, src, dst, mod, "v1.2.0", true); !hasCode(err, errs.CodeGoNotCached) {
		t.Fatalf("a version without its .mod: %v", err)
	}

	// A move: the source's removal (reason move) leaves the tombstone, which takes the same files back.
	zp, _ := ZipPath(mod, "v1.0.0")
	rq, err := src.NewRequest(ctx, http.MethodGet, zp, nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := src.Remove(ctx, rq, "move", zp); err != nil {
		t.Fatal(err)
	}
	if row, _, _ := tw.Version(ctx, nil, 1, mod, "v1.0.0"); row.State != rows.StateDeleted {
		t.Fatalf("the moved version's row in the source is %q, want its tombstone", row.State)
	}
	if err := copyModule(t, dst, src, mod, "v1.0.0", false); err != nil {
		t.Fatalf("the move back: %v", err)
	}
	if _, _, ok := src.VersionRows(mod, "v1.0.0"); !ok {
		t.Fatal("the move back stored no version")
	}
}

func hasCode(err error, code string) bool {
	e, ok := errs.As(err)
	return ok && e.Code == code
}

// TestR_STOR_019_ACopyKeepsAHeldZipOfTheSameHash: a module zip of the same files with other bytes has the same h1: hash; a publish of it
// is a repeat that keeps the stored zip, and a copy with overwrite that replaced the stored zip is refused with go_version_exists
// (Q-STOR-862). Milliseconds; module zips of a few hundred bytes.
func TestR_STOR_019_ACopyKeepsAHeldZipOfTheSameHash(t *testing.T) {
	const mod, v = "git.example.com/acme/lib", "v1.0.0"
	src, dst := copyPair()
	for h, at := range map[*formattest.Host]time.Time{src: {}, dst: time.Date(2024, 5, 1, 12, 0, 0, 0, time.UTC)} {
		if r, err := put(h, mod, v, zipOfModule(mod, v, "same files", at)); err != nil || r.Code != http.StatusCreated {
			t.Fatalf("the publish: %v %d", err, r.Code)
		}
	}
	if err := copyModule(t, src, dst, mod, v, false); !hasCode(err, errs.CodeGoVersionExists) {
		t.Fatalf("a zip of the same files with other bytes: %v, want go_version_exists", err)
	}
}

// TestR_GO_009_AToolchainIsCopiedOnlyWithItsVerifiedRecord: a version of golang.org/toolchain a remote fetched is copied only where the
// remote's verified record of a checksum database names the version's own two hashes; the target then holds the remote's zip byte for
// byte, vendored package included, and the record, and the same copy again changes nothing. Another module's version is copied without a
// record. Milliseconds; module zips of a few hundred bytes.
func TestR_GO_009_AToolchainIsCopiedOnlyWithItsVerifiedRecord(t *testing.T) {
	const v, lib = "v0.0.1-go1.27.4.linux-amd64", "git.example.com/acme/lib"
	ctx := t.Context()
	src, dst := remotePair()
	tw := twinOf(src)
	zp, _ := ZipPath(modpath.Toolchain, v)
	tool := moduleZip(modpath.Toolchain, v, "go", map[string]string{"src/vendor/example.org/dep/dep.go": "package dep\n"})
	fillModule(t, src, modpath.Toolchain, v, tool)
	fillModule(t, src, lib, "v1.0.0", moduleZip(lib, "v1.0.0", "lib", nil))
	row, _, _ := tw.Version(ctx, nil, 1, modpath.Toolchain, v)
	record := func(state, zipHash, modHash string) rows.SumRecord {
		return rows.SumRecord{State: state, ZipHash: zipHash, ModHash: modHash, Database: "sum.golang.org"}
	}
	for _, c := range []struct {
		name string
		r    rows.SumRecord
	}{
		{"a version the remote did not check", rows.SumRecord{State: rows.SumUnchecked}},
		{"a version the database does not hold", record(rows.SumAbsent, "", "")},
		{"a record of another zip", record(rows.SumVerified, "h1:other", row.ModHash)},
		{"a record of another go.mod", record(rows.SumVerified, row.ZipHash, "h1:other")},
	} {
		if err := tw.PutSumRecord(ctx, nil, 1, modpath.Toolchain, v, c.r); err != nil {
			t.Fatal(err)
		}
		if err := copyModule(t, src, dst, modpath.Toolchain, v, false); !hasCode(err, errs.CodeConflict) {
			t.Errorf("%s: the copy answers %v, want conflict", c.name, err)
		}
		if _, _, ok := dst.VersionRows(modpath.Toolchain, v); ok {
			t.Fatalf("%s: the target holds the version", c.name)
		}
	}
	if err := tw.PutSumRecord(ctx, nil, 1, modpath.Toolchain, v, record(rows.SumVerified, row.ZipHash, row.ModHash)); err != nil {
		t.Fatal(err)
	}
	for range 2 {
		if err := copyModule(t, src, dst, modpath.Toolchain, v, false); err != nil {
			t.Fatalf("the copy of a verified version: %v", err)
		}
	}
	if r, _, _ := tw.SumRecord(ctx, nil, 2, modpath.Toolchain, v); r.State != rows.SumVerified || r.ZipHash != row.ZipHash || r.ModHash != row.ModHash {
		t.Errorf("the target's record is %+v, want the source's", r)
	}
	if r, err := dst.Serve(ctx, http.MethodGet, zp, nil, false); err != nil || r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), tool) {
		t.Errorf("the target's zip: %v %d, want the remote's bytes", err, r.Code)
	}
	if err := copyModule(t, src, dst, lib, "v1.0.0", false); err != nil {
		t.Errorf("another module's version the remote did not check: %v", err)
	}
}

// TestR_GO_009_ACopySaysWhatNoDatabaseVerifiedAndASecondOneBringsTheRecord: an upstream's version, out of a remote or out of a local
// repository that holds it with the upstream mark, that arrives without a verified record is taken and noted (go_copied_unverified), the
// copy again as well; once the source's record proves the version's two hashes, the copy again brings it and says nothing. A verified
// version and one the source's own team published are copied without a note (Q-GO-16940, Q-GO-16941). Milliseconds; module zips of a few
// hundred bytes.
func TestR_GO_009_ACopySaysWhatNoDatabaseVerifiedAndASecondOneBringsTheRecord(t *testing.T) {
	const mod, v, db = "git.example.com/acme/lib", "v1.0.0", "sum.golang.org"
	ctx := t.Context()
	remote := func(t *testing.T) (src, dst *formattest.Host) {
		src, dst = remotePair()
		fillModule(t, src, mod, v, moduleZip(mod, v, "lib", nil))
		return src, dst
	}
	local := func(t *testing.T) (src, dst *formattest.Host) {
		src, dst = copyPair()
		if err := publish(mod, v)(src); err != nil {
			t.Fatal(err)
		}
		return src, dst
	}
	for _, c := range []struct {
		name     string
		pair     func(*testing.T) (src, dst *formattest.Host)
		upstream bool
		record   string
		noted    bool
		remedy   string
	}{
		{"a remote's, looked up in no database", remote, false, rows.SumUnchecked, true, "through it/main, with a checksum database"},
		{"a remote's, absent from the database", remote, false, rows.SumAbsent, true, "copy it again"},
		{"a remote's, verified", remote, false, rows.SumVerified, false, ""},
		{"an upstream's out of a local repository", local, true, "", true, "through a remote repository"},
		{"an upstream's out of a local repository, verified", local, true, rows.SumVerified, false, ""},
		{"a version the source published", local, false, "", false, ""},
	} {
		t.Run(c.name, func(t *testing.T) {
			src, dst := c.pair(t)
			tw := twinOf(src)
			row, _, _ := tw.Version(ctx, nil, 1, mod, v)
			verified := rows.SumRecord{State: rows.SumVerified, ZipHash: row.ZipHash, ModHash: row.ModHash, Database: db}
			record := rows.SumRecord{State: c.record}
			if c.record == rows.SumVerified {
				record = verified
			}
			if c.record != "" {
				_ = tw.PutSumRecord(ctx, nil, 1, mod, v, record)
			}
			for _, when := range []string{"the copy", "the copy again"} {
				said, err := copyNoted(t, src, dst, mod, v, false, c.upstream)
				if err != nil {
					t.Fatalf("%s: %v", when, err)
				}
				if noted := said.Code == "go_copied_unverified"; noted != c.noted || (said.Text != "") != c.noted || !strings.Contains(said.Text, c.remedy) {
					t.Errorf("%s says %+v, want a note: %v with %q", when, said, c.noted, c.remedy)
				}
			}
			if !c.noted {
				return
			}
			_ = tw.PutSumRecord(ctx, nil, 1, mod, v, verified)
			if said, err := copyNoted(t, src, dst, mod, v, false, c.upstream); err != nil || said.Code != "" {
				t.Errorf("the copy after the source verified the version: %v, %+v", err, said)
			}
			if private, _ := tw.HoldsUnverified(ctx, 2, mod, db); private {
				t.Error("the target still holds the version without the verified record")
			}
		})
	}
}

// TestR_GO_009_ACopyBringsARecordOnlyWhereItIsTheTargetVersionsAndTheCallerMayChangeTheModule: a copy brings the source's verified record
// only where its two hashes are the target version's own, the first copy as the copy again; it replaces a record the target holds of
// another database or of other hashes. The copy again brings one only for a caller who may change the module, asked as a write that
// claims nothing: for any other the version stays as it is, and the note, of a code of its own, says who brings the record; a failure of the question ends the
// copy, and a copy with nothing to bring asks nothing (Q-GO-23371, Q-GO-23372). Milliseconds; one module zip of a few hundred bytes.
func TestR_GO_009_ACopyBringsARecordOnlyWhereItIsTheTargetVersionsAndTheCallerMayChangeTheModule(t *testing.T) {
	const mod, v, db, otherDB = "git.example.com/acme/lib", "v1.0.0", "sum.golang.org", "sum.example.com"
	ctx := t.Context()
	owned := errs.E(errs.Forbidden, errs.CodePackageOwnedByOtherOwner, "owned")
	down := errs.E(errs.Unavailable, errs.CodeDatabaseUnavailable, "down")
	src := remoteHost(kitRemote())
	fillModule(t, src, mod, v, moduleZip(mod, v, "lib", nil))
	tw := twinOf(src)
	row, _, _ := tw.Version(ctx, nil, 1, mod, v)
	verified := func(database string) *rows.SumRecord {
		return &rows.SumRecord{State: rows.SumVerified, ZipHash: row.ZipHash, ModHash: row.ModHash, Database: database}
	}
	untrue := &rows.SumRecord{State: rows.SumVerified, ZipHash: "h1:other", ModHash: row.ModHash, Database: db}
	const bringer = "To change that, an owner of the module in it/go-release, or who manages it/go-release, copies the version again from it/main."
	for i, c := range []struct {
		name  string
		first bool // the target does not hold the version yet
		src   rows.SumRecord
		held  *rows.SumRecord // the target's record before the copy
		claim error
		err   error
		asked bool
		after *rows.SumRecord // the target's record after it
		note  string          // words of the note, "" for none
	}{
		{name: "the first copy of a verified version", first: true, src: *verified(db), asked: true, after: verified(db)},
		{name: "the first copy of a record of other hashes", first: true, src: *untrue, asked: true, note: "download the version"},
		{name: "again, by an owner", src: *verified(db), asked: true, after: verified(db)},
		{name: "again, by a caller who is none", src: *verified(db), claim: owned, asked: true, note: bringer},
		{name: "again, by a caller who is none, over a record of another database", src: *verified(db), held: verified(otherDB), claim: owned, asked: true, after: verified(otherDB)},
		{name: "again, over a record of another database", src: *verified(db), held: verified(otherDB), asked: true, after: verified(db)},
		{name: "again, over a record of other hashes", src: *verified(db), held: untrue, asked: true, after: verified(db)},
		{name: "again, the record it holds", src: *verified(db), held: verified(db), claim: owned, after: verified(db)},
		{name: "again, a record of other hashes", src: *untrue, claim: owned, note: "download the version"},
		{name: "again, a version the source did not check", src: rows.SumRecord{State: rows.SumUnchecked}, held: verified(otherDB), claim: owned, after: verified(otherDB)},
		{name: "again, while ownership cannot be read", src: *verified(db), claim: down, err: down, asked: true},
	} {
		t.Run(c.name, func(t *testing.T) {
			// A target of its own per case, all over the source's data port.
			var refused error
			o := formattest.HostOptions{Data: tw, Resolver: proceedResolver{}, RepoKey: "go-release", RepoID: int64(100 + i), FirstID: 1 << 20}
			o.Claim = func(formats.Target, formats.OwnershipWrite) error { return refused }
			dst := formattest.NewHost(New(), o)
			if !c.first {
				_ = tw.PutSumRecord(ctx, nil, 1, mod, v, rows.SumRecord{State: rows.SumUnchecked})
				if err := copyModule(t, src, dst, mod, v, false); err != nil {
					t.Fatal(err)
				}
			}
			if c.held != nil {
				_ = tw.PutSumRecord(ctx, nil, o.RepoID, mod, v, *c.held)
			}
			_ = tw.PutSumRecord(ctx, nil, 1, mod, v, c.src)
			before := len(dst.Claims())
			refused = c.claim
			said, err := copyNoted(t, src, dst, mod, v, false, false)
			if !errors.Is(err, c.err) {
				t.Fatalf("the copy: %v, want %v", err, c.err)
			}
			claims := dst.Claims()[before:]
			if len(claims) > 0 != c.asked || !c.first && c.asked && (len(claims) != 1 || claims[0].Write != (formats.OwnershipWrite{}) || claims[0].Target.Package != mod) {
				t.Errorf("the copy asked the ownership %+v, want asked: %v", claims, c.asked)
			}
			got, found, _ := tw.SumRecord(ctx, nil, o.RepoID, mod, v)
			got.RecordedAt = time.Time{}
			if found != (c.after != nil) || found && got != *c.after {
				t.Errorf("the target's record is %+v (held: %v), want %+v", got, found, c.after)
			}
			code := map[string]string{"": "", bringer: "go_copied_unverified_not_owner"}
			want, ok := code[c.note]
			if !ok {
				want = "go_copied_unverified"
			}
			if said.Code != want || (said.Text != "") != (c.note != "") || !strings.Contains(said.Text, c.note) {
				t.Errorf("the copy says %q, %q, want %q, %q", said.Code, said.Text, want, c.note)
			}
		})
	}
}
