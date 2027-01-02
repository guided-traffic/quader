package conda

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"maps"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/meta"
	"github.com/guided-traffic/quader/internal/workmem"
)

// begun forgets what the twin counted, so that a test counts one act.
func (t *twin) begun() { t.raised, t.puts = nil, nil }

// TestR_CONDA_010_ACopyWritesEachShardOnce: three versions of a name in two subdirs, copied in one transaction, raise the target's revision
// once and write the shard of each subdir once, in the transaction's last step: none is replaced, and each is the source's, which three
// uploads wrote. Unit tier, the twin, six packages of under a kilobyte, milliseconds.
func TestR_CONDA_010_ACopyWritesEachShardOnce(t *testing.T) {
	versions := []string{"1.0", "2.0", "3.0"}
	src, dst, _, tw := copyHosts(t)
	for _, v := range versions {
		for _, sub := range []string{"linux-64", "osx-arm64"} {
			if err := uploaded(lib(v, "h0_0", sub))(src); err != nil {
				t.Fatal(err)
			}
		}
	}
	tw.begun()
	refused, err := copyVersions(t.Context(), t, src, dst, tw, versions, func(formats.Tx) error {
		if len(tw.raised) != 0 || len(tw.puts) != 0 {
			t.Errorf("before the last step the copy raised %v and wrote %v", tw.raised, tw.puts)
		}
		return nil
	})
	if err != nil || errors.Join(refused...) != nil {
		t.Fatal(err, refused)
	}
	want := []rows.IndexedName{{Subdir: "linux-64", Name: "acme-lib"}, {Subdir: "osx-arm64", Name: "acme-lib"}}
	if !slices.Equal(tw.raised, []int64{2}) || !slices.Equal(tw.puts, want) {
		t.Errorf("the copy raised %v and wrote %v, want the target once and %v", tw.raised, tw.puts, want)
	}
	for _, s := range tw.shards {
		if s.RepoID == 2 && !s.replacedAt.IsZero() {
			t.Errorf("the copy left a replaced shard of %s", s.Subdir)
		}
	}
	for _, sub := range []string{"linux-64", "osx-arm64"} {
		if got, want := shardIndex(t, dst, sub).Shards, shardIndex(t, src, sub).Shards; len(got) != 1 || !maps.Equal(got, want) {
			t.Errorf("the target's shards of %s are %x, the source's %x", sub, got, want)
		}
	}
}

// TestR_CONDA_010_AnUploadRaisesTheRevisionLast: an upload of a new name has raised no revision and written no shard when it asks for the
// automatic claim, whose locks come before the revision row; the transaction's last step raises the revision once and writes the shard
// once. Unit tier, the twin, one package of under a kilobyte, milliseconds.
func TestR_CONDA_010_AnUploadRaisesTheRevisionLast(t *testing.T) {
	o := hostOptions()
	tw := o.Data.(*twin)
	asked := 0
	o.AutoClaim = func(string) (formats.AutoClaimResult, error) {
		asked++
		if len(tw.raised) != 0 || len(tw.puts) != 0 {
			t.Errorf("before the claim the upload raised %v and wrote %v", tw.raised, tw.puts)
		}
		return formats.AutoClaimResult{Reason: "disabled"}, nil
	}
	h := formattest.NewHost(New(), o)
	if err := uploaded(lib("1.0", "h0_0", "linux-64"))(h); err != nil {
		t.Fatal(err)
	}
	if want := []rows.IndexedName{{Subdir: "linux-64", Name: "acme-lib"}}; asked != 1 || !slices.Equal(tw.raised, []int64{h.Ref().ID}) || !slices.Equal(tw.puts, want) {
		t.Errorf("the upload asked for %d claims, raised %v and wrote %v; want one, the repository once and %v", asked, tw.raised, tw.puts, want)
	}
}

// TestR_CONDA_008_AnUploadNearTheBoundTakesItsChargeOnce: an upload whose name may pass the bound of a shard makes it to see whether it
// fits, within the charge the upload holds already: a replica with room for that charge alone stores it. An upload the name has no room
// for is refused with 409 conda_name_full before the revision is raised or a shard written. Unit tier, the twin, three packages of under
// a kilobyte, milliseconds.
func TestR_CONDA_008_AnUploadNearTheBoundTakesItsChargeOnce(t *testing.T) {
	f := New()
	f.bounds.Shard = untrusted.Limits{DocumentBytes: 700} // two builds fit, what their records make at most does not; three do not fit
	h := formattest.NewHost(f, hostOptions())
	tw := twinOf(h)
	upload := func(build string) (*formattest.Response, *chargeLog) {
		t.Helper()
		s, l := lib("1.0", build, "linux-64"), &chargeLog{}
		body := condatest.Build(s)
		r, err := h.Serve(workmem.With(t.Context(), l), http.MethodPut, pathOf(s), bytes.NewReader(body), false,
			func(r *http.Request) { r.ContentLength = int64(len(body)) })
		if err != nil {
			t.Fatal(err)
		}
		return r, l
	}
	for _, build := range []string{"h0_0", "h1_0"} {
		r, l := upload(build)
		files, size, err := tw.NameSize(t.Context(), nil, h.Ref().ID, "linux-64", "acme-lib")
		if err != nil {
			t.Fatal(err)
		}
		shards := 0
		for _, n := range l.charges {
			if n == shardCharge(files, size) {
				shards++
			}
		}
		if r.Code != http.StatusCreated || shards != 1 || l.held != 0 {
			t.Errorf("build %s: %d, charged %v, %d held after it; want 201 and the shard's %d once", build, r.Code, l.charges, l.held, shardCharge(files, size))
		}
	}
	tw.begun()
	if r, _ := upload("h2_0"); r.Code != http.StatusConflict || !strings.Contains(r.Body.String(), string(errs.CodeCondaNameFull)) {
		t.Errorf("an upload to a full name: %d %s", r.Code, r.Body.String())
	}
	if len(tw.raised) != 0 || len(tw.puts) != 0 {
		t.Errorf("the refused upload raised %v and wrote %v", tw.raised, tw.puts)
	}
}

// TestR_CONDA_008_AFullNameRefusesItsVersionAlone: of three versions copied in one transaction, the one the name has no room for is refused
// with 409 conda_name_full, and the ones before and after it are stored and listed; a dry run says the same and stores nothing. Unit tier,
// the twin, five packages of under a kilobyte, milliseconds.
func TestR_CONDA_008_AFullNameRefusesItsVersionAlone(t *testing.T) {
	src, dst, f, tw := copyHosts(t, lib("1.0", "h0_0", "linux-64"), lib("2.0", "h0_0", "linux-64"), lib("2.0", "h1_0", "linux-64"),
		lib("2.0", "h2_0", "linux-64"), lib("3.0", "h0_0", "linux-64"))
	f.bounds.Shard = untrusted.Limits{DocumentBytes: 800} // two builds fit, four do not
	dry := errors.New("dry run")
	for _, end := range []error{dry, nil} {
		tw.begun()
		refused, err := copyVersions(t.Context(), t, src, dst, tw, []string{"1.0", "2.0", "3.0"}, func(formats.Tx) error { return end })
		if !errors.Is(err, end) {
			t.Fatalf("the copy ended with %v, want %v", err, end)
		}
		if e, ok := errs.As(refused[1]); refused[0] != nil || refused[2] != nil || !ok || e.Code != errs.CodeCondaNameFull {
			t.Fatalf("the versions were refused with %v, want the second alone with %s", refused, errs.CodeCondaNameFull)
		}
		if end != nil {
			if recordsOf(tw, 2) != 0 || len(tw.raised) != 0 || len(tw.puts) != 0 {
				t.Errorf("the dry run left %d records, raised %v and wrote %v", recordsOf(tw, 2), tw.raised, tw.puts)
			}
		}
	}
	if recs, _ := tw.NameRecords(t.Context(), nil, 2, "linux-64", "acme-lib"); len(recs) != 2 || recs[0].Version != "1.0" || recs[1].Version != "3.0" {
		t.Errorf("the target lists %+v, want the first and the third version", recs)
	}
	if len(tw.puts) != 1 || len(shardIndex(t, dst, "linux-64").Shards) != 1 {
		t.Errorf("the copy wrote %v, want the name's shard once", tw.puts)
	}
}

// claimAtCommit is a writer whose automatic claim takes the repository's row in the transaction's last step, as the platform's does.
type claimAtCommit struct {
	formats.PackageWriter
	tx    formats.Tx
	claim func()
}

func (w claimAtCommit) AutoClaim(ctx context.Context, name string) (formats.AutoClaimResult, error) {
	w.tx.BeforeAt(meta.StageRepositoryRows, func(context.Context, formats.Tx) error { w.claim(); return nil })
	return w.PackageWriter.AutoClaim(ctx, name)
}

// TestR_CONDA_010_AMoveRaisesItsRepositoriesInOneOrder: a move of a version raises the revision of the target and of the source once
// each, the repository with the lower id first, and writes the shards before the automatic claim takes its rows, as an upload's commit
// does. Unit tier, the twin, two packages, milliseconds.
func TestR_CONDA_010_AMoveRaisesItsRepositoriesInOneOrder(t *testing.T) {
	src, dst, f, tw := copyHosts(t, lib("1.0", "h0_0", "linux-64"), lib("2.0", "h0_0", "linux-64"))
	ctx := t.Context()
	evs := []formats.CopyEvent{copyEvent(ctx, t, src, dst, tw, "1.0"), copyEvent(ctx, t, src, dst, tw, "2.0")}
	tw.begun()
	claimed := -1
	err := src.WriteCopy(ctx, copyRequest(ctx, t, src), func(_ formats.Tx, sw formats.PackageWriter) error {
		return dst.WriteCopy(ctx, copyRequest(ctx, t, dst), func(tx formats.Tx, w formats.PackageWriter) error {
			for _, ev := range evs {
				ev.Packages = claimAtCommit{PackageWriter: w, tx: tx, claim: func() { claimed = len(tw.puts) }}
				if err := f.OnItemsCopied(ctx, tx, ev); err != nil {
					return err
				}
				gone := formats.ItemsEvent{Repo: src.Ref(), Reason: "move", Packages: sw, Data: tw}
				for _, it := range ev.Items {
					gone.Items = append(gone.Items, formats.RemovedItem{Item: it.Source, Version: it.Version})
				}
				if err := f.OnItemsRemoved(ctx, tx, gone); err != nil {
					return err
				}
			}
			return nil
		})
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tw.raised, []int64{1, 2}) || len(tw.puts) != 1 || claimed != 1 {
		t.Errorf("the move raised %v, wrote %v and claimed after %d shards; want the source, the target, one shard and the claim last", tw.raised, tw.puts, claimed)
	}
	for _, s := range tw.shards {
		if s.RepoID == 1 && s.replacedAt.IsZero() {
			t.Errorf("the source still has a shard of %s after the move", s.Name)
		}
	}
}

// TestR_CONDA_011_ARestoreWritesTheShardOnce: two builds of a version restored in one transaction, each in its savepoint, raise the
// repository once and write the name's shard once. Unit tier, the twin, three packages, milliseconds.
func TestR_CONDA_011_ARestoreWritesTheShardOnce(t *testing.T) {
	f := New()
	h := formattest.NewHost(f, hostOptions())
	tw := twinOf(h)
	ctx := t.Context()
	var evs []formats.ItemsEvent
	var gone []string
	for _, b := range []string{"h0_0", "h1_0", "h2_0"} {
		p := pathOf(lib("1.0", b, "linux-64"))
		if err := uploaded(lib("1.0", b, "linux-64"))(h); err != nil {
			t.Fatal(err)
		}
		it, _, err := h.Items().Stat(ctx, h.Ref(), formats.Path{Path: p})
		if err != nil {
			t.Fatal(err)
		}
		_, v, _ := h.VersionRows("acme-lib", "1.0")
		evs = append(evs, formats.ItemsEvent{Repo: h.Ref(), Reason: "restore", Data: tw, Items: []formats.RemovedItem{{Item: it.Ref, Version: v.ID}}})
		gone = append(gone, p)
	}
	rq, err := h.NewRequest(ctx, http.MethodGet, gone[0], nil)
	if err != nil {
		t.Fatal(err)
	}
	if err := h.Remove(ctx, rq, "trash", gone[1:]...); err != nil {
		t.Fatal(err)
	}
	tw.begun()
	err = h.WriteCopy(ctx, rq, func(tx formats.Tx, w formats.PackageWriter) error {
		for _, ev := range evs[1:] {
			ev.Packages = w
			if err := h.Savepoint(tx, func() error { return f.OnItemsRestored(ctx, tx, ev) }); err != nil {
				return err
			}
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if !slices.Equal(tw.raised, []int64{1}) || len(tw.puts) != 1 {
		t.Errorf("the restore raised %v and wrote %v, want one of each", tw.raised, tw.puts)
	}
}

// TestR_CONDA_010_ARefusedVersionOwesNoShard: what a savepoint noted goes with it, in the transaction's value and in the step registered
// before it, and a step registered inside it goes too (meta.TxState). Unit tier, the twin, no package, microseconds.
func TestR_CONDA_010_ARefusedVersionOwesNoShard(t *testing.T) {
	tw := newTwin()
	tx := &struct{ meta.TxState }{}
	begin := tx.Mark()
	noteShards(tx, tw, 2, "acme-refused", []string{"linux-64"}, true)
	tx.Discard(begin)
	noteShards(tx, tw, 2, "acme-kept", []string{"linux-64"}, true)
	kept := tx.Mark()
	noteShards(tx, tw, 2, "acme-kept", []string{"osx-arm64"}, true)
	noteShards(tx, tw, 1, "acme-refused", []string{"linux-64"}, false)
	tx.Discard(kept)
	p, _ := tx.Value(pendingShardsKey{}).(*pendingShards)
	if p == nil || len(p.repos) != 1 || !maps.Equal(p.repos[2], map[rows.IndexedName]bool{{Subdir: "linux-64", Name: "acme-kept"}: true}) {
		t.Fatalf("the transaction owes %+v, want the kept name's shard alone", p)
	}
	if err := tx.RunBefore(t.Context(), tx); err != nil || !slices.Equal(tw.raised, []int64{2}) {
		t.Errorf("the step raised %v, %v; want the one repository once", tw.raised, err)
	}
}

// TestR_CONDA_010_ANoteAfterTheStepIsWrittenToo: a hook of the step's own stage that runs after it and notes a further shard gets it
// written before the commit, and the shards written already are not written again. Unit tier, the twin, two packages, milliseconds.
func TestR_CONDA_010_ANoteAfterTheStepIsWrittenToo(t *testing.T) {
	h := formattest.NewHost(New(), hostOptions())
	tw := twinOf(h)
	for _, sub := range []string{"linux-64", "osx-arm64"} {
		if err := uploaded(lib("1.0", "h0_0", sub))(h); err != nil {
			t.Fatal(err)
		}
	}
	tw.begun()
	id := h.Ref().ID
	tx := &struct{ meta.TxState }{}
	noteShards(tx, tw, id, "acme-lib", []string{"linux-64"}, true)
	tx.BeforeAt(meta.StageRepositoryRows, func(_ context.Context, tx formats.Tx) error {
		noteShards(tx, tw, id, "acme-lib", []string{"osx-arm64"}, true)
		return nil
	})
	if err := tx.RunBefore(t.Context(), tx); err != nil {
		t.Fatal(err)
	}
	want := []rows.IndexedName{{Subdir: "linux-64", Name: "acme-lib"}, {Subdir: "osx-arm64", Name: "acme-lib"}}
	if !slices.Equal(tw.puts, want) || !slices.Equal(tw.raised, []int64{id, id}) {
		t.Errorf("wrote %v and raised %v, want %v and the repository with each", tw.puts, tw.raised, want)
	}
}

// TestR_CONDA_008_WhatAShardHoldsAtMost: the bound fitsShard counts from the records' bytes is one of the shard's bytes and values, also
// where the shard is larger than the records. Unit tier, one record of a few hundred bytes, microseconds.
func TestR_CONDA_008_WhatAShardHoldsAtMost(t *testing.T) {
	numbers := "[" + strings.Repeat("0.5,", 200) + "0.5]"
	rec := condapkg.Record{Index: condapkg.Index{Members: map[string]json.RawMessage{
		"name": json.RawMessage(`"a"`), "version": json.RawMessage(`"1"`), "build": json.RawMessage(`"0"`), "build_number": json.RawMessage(`0`),
		"subdir":  json.RawMessage(`"linux-64"`),
		"numbers": json.RawMessage(numbers),
	}}}
	r := rows.Record{File: "a-1-0.conda", JSON: rec.JSON()}
	s, err := shardOf([]rows.Record{r})
	if err != nil {
		t.Fatal(err)
	}
	body, _, err := repodata.WriteShard(s)
	if err != nil {
		t.Fatal(err)
	}
	plain, bytes := plainOf(t, FileRepodataZst, body), int64(len(r.JSON))
	if n := int64(len(plain)); n <= bytes || n > shardAtMost(1, bytes) {
		t.Errorf("a shard of %d bytes from a record of %d, held to be at most %d", n, bytes, shardAtMost(1, bytes))
	}
	if n, err := untrusted.MsgpackValues(plain); err != nil || int64(n) > valuesAtMost(1, bytes) {
		t.Errorf("a shard of %d values, held to be at most %d: %v", n, valuesAtMost(1, bytes), err)
	}
}
