package cran

import (
	"bytes"
	"context"
	"fmt"
	"slices"
	"strconv"
	"testing"

	"github.com/ulikunitz/xz"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/dcf"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// busy reports the memory guard's refusal.
func busy(err error) bool {
	e, ok := errs.As(err)
	return ok && e.Code == errs.CodeServerBusy
}

// TestR_CRAN_015_EveryReadOfAnUpstreamsListIsCharged: whoever has an upstream's index or archive.rds read (a fill, a client's list, the
// catalogue, the mirror) charges the memory guard for it and gives it back, a fill of the index all but what its commit keeps, and a guard without room is the guard's 503, never a
// refusal of the upstream's document, which would drop the member of a virtual repository (Q-CRAN-122). Milliseconds; lists of under 1 KB.
func TestR_CRAN_015_EveryReadOfAnUpstreamsListIsCharged(t *testing.T) {
	up := kitRemote(kitKept)
	index := dirSources + "/" + FilePackagesGz
	fill := func(path string) func(context.Context) error {
		return func(ctx context.Context) error {
			p, b := formats.Path{Path: path}, up.Docs[path]
			_, err := New().Remote().PrepareFill(ctx, formats.RemoteContext{}, p, "", bytes.NewReader(b), int64(len(b)))
			return err
		}
	}
	request := func() (*Format, *formats.Request) {
		h := remoteHost(kitRemote(kitKept))
		return h.Format().(*Format), &formats.Request{Host: h, Repo: h.Repo()}
	}
	for name, read := range map[string]func(context.Context) error{
		"a fill of the index":   fill(index),
		"a fill of archive.rds": fill(archivePath),
		"the catalogue's index": func(ctx context.Context) error {
			_, err := New().catalogueIndex(ctx, mirrorUpstream{docs: up.Docs})
			return err
		},
		"the catalogue's archive": func(ctx context.Context) error {
			_, err := New().catalogueFiles(ctx, mirrorUpstream{docs: map[string][]byte{archivePath: up.Docs[archivePath]}}, kitPackage)
			return err
		},
		"a mirror's plan": func(ctx context.Context) error {
			_, err := New().Remote().(remoteAdapter).MirrorPlan(ctx, mirrorUpstream{docs: up.Docs}, kitPackage)
			return err
		},
		"a served index": func(ctx context.Context) error {
			f, rq := request()
			_, _, err := f.upstreamIndexOf(ctx, rq, contribDir{kind: dirSource})
			return err
		},
		"a served archive.rds": func(ctx context.Context) error {
			f, rq := request()
			_, _, err := f.upstreamArchiveOf(ctx, rq)
			return err
		},
	} {
		var room formattest.WorkLedger
		if err := read(room.In(t.Context())); err != nil || room.Charged == 0 || (room.Held > 0) != (name == "a fill of the index") {
			t.Errorf("%s: %v, %d bytes charged and %d not given back", name, err, room.Charged, room.Held)
		}
		full := formattest.WorkLedger{Refuse: true}
		if err := read(full.In(t.Context())); !busy(err) {
			t.Errorf("%s without room: %v, want the guard's refusal", name, err)
		}
	}
}

// TestR_CRAN_020_AUnionPastTheMatrixsBoundIsRefusedInItsRDSAlone: a virtual repository whose members together name more fields, or have
// more cells, than Quader writes into PACKAGES.rds answers that form with a 502 that names the members and the bound; PACKAGES and
// PACKAGES.gz hold every entry with every field, and an index at the bound has all three (Q-CRAN-123). A local's columns are Quader's
// own and have no bound. Milliseconds; two members of two entries.
func TestR_CRAN_020_AUnionPastTheMatrixsBoundIsRefusedInItsRDSAlone(t *testing.T) {
	member := func(m int) *vpart {
		x := newIndex(false)
		for i := range 2 {
			name := fmt.Sprintf("m%dp%d", m, i)
			x.names = append(x.names, name)
			x.records = append(x.records, dcf.Record{Fields: []dcf.Field{
				{Name: "Package", Value: name}, {Name: "Version", Value: "1.0"}, {Name: "X-" + strconv.Itoa(m), Value: "kept"},
			}})
		}
		return partOf(x, false)
	}
	parts := []*vpart{member(1), member(2)}
	x := mergedIndex(parts, choose(parts, func(int, string) bool { return false }), nil, contribDir{kind: dirSource})
	cells := int64(4 * (len(entryFields(false)) + 2)) // four entries by the standard fields and one of each member
	for what, c := range map[string]struct {
		most         indexBounds
		limit, value int64
	}{"field names": {indexBounds{fields: 3, cells: cells}, 3, 4}, "cells": {indexBounds{fields: 4, cells: cells - 1}, cells - 1, cells}} {
		x.max = c.most
		_, err := x.form(t.Context(), FilePackagesRDS)
		wantBound(t, what, err, c.limit, c.value)
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || !bytes.HasPrefix([]byte(e.Detail), []byte("The members of this virtual repository together have more than ")) {
			t.Errorf("%s: %v, want a sentence of the members", what, err)
		}
		plain, err := x.form(t.Context(), FilePackages)
		if err != nil {
			t.Fatal(err)
		}
		gz, err := x.form(t.Context(), FilePackagesGz)
		if err != nil || !bytes.Equal(inflate(t, gz), plain) {
			t.Errorf("%s: PACKAGES.gz is not PACKAGES: %v", what, err)
		}
		recs := readRecords(t, plain)
		if len(recs) != 4 || slices.ContainsFunc(recs, func(r dcf.Record) bool { return len(r.Fields) != 3 }) {
			t.Errorf("%s: PACKAGES holds %+v, want four entries of three fields", what, recs)
		}
	}
	x.max = indexBounds{fields: 4, cells: cells}
	if _, err := x.form(t.Context(), FilePackagesRDS); err != nil {
		t.Errorf("an index at its bounds: %v", err)
	}
	x.union, x.max = "", indexBounds{}
	if _, err := x.form(t.Context(), FilePackagesRDS); err != nil {
		t.Errorf("a local's index: %v", err)
	}
	var room formattest.WorkLedger
	if _, err := x.form(room.In(t.Context()), FilePackagesRDS); err != nil || room.Charged < cells*cellBytes || room.Held != 0 {
		t.Errorf("%v: %d bytes charged for %d cells and %d not given back", err, room.Charged, cells, room.Held)
	}
}

// TestR_ARCH_028_AGuardWithoutRoomIsNoRefusalOfAnArchiveRDS: a memory guard without room for the decoder of an archive.rds compressed with xz
// is the guard's 503 and not the 502 of a document that does not read (architecture.md Q-ARCH-219300). Milliseconds; under 1 KB.
func TestR_ARCH_028_AGuardWithoutRoomIsNoRefusalOfAnArchiveRDS(t *testing.T) {
	var b bytes.Buffer
	xw, err := xz.NewWriter(&b)
	if err != nil {
		t.Fatal(err)
	}
	if _, err := xw.Write([]byte("X\n")); err != nil {
		t.Fatal(err)
	}
	if err := xw.Close(); err != nil {
		t.Fatal(err)
	}
	full := formattest.WorkLedger{Refuse: true}
	if _, err := readArchiveWithin(full.In(t.Context()), &b, rds.DefaultLimits()); !busy(err) {
		t.Errorf("without room: %v, want the guard's refusal", err)
	}
}
