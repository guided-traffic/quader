package cran

import (
	"bytes"
	"context"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/cran/rds"
)

// wantBound fails unless err is the 502 of an item past its bound, marked with the bound limit and the count value, so that a download
// names the refusal as Quader's and does not retry it (remote-curation.md R-CUR-034).
func wantBound(t *testing.T, what string, err error, limit, value int64) {
	t.Helper()
	e, ok := errs.As(err)
	b, marked := errs.BoundOf(err)
	if !ok || e.Code != errs.CodeUpstreamItemTooLarge || !marked || b.Limit != limit || b.Value != value {
		t.Errorf("%s: %v (bound %+v, %v), want 502 upstream_item_too_large with the bound %d at %d", what, err, b, marked, limit, value)
	}
}

// An upstream's index past one of its bounds is Quader's refusal, marked with what was counted, the bound and the count; so is an index
// or an archive.rds that announces more than 64 MiB. Bounds of a few units stand for the product's; milliseconds, under 1 KB.
func TestR_CRAN_015_AnIndexPastItsBoundIsQuadersRefusal(t *testing.T) {
	loc, ok := parsePath(dirSources + "/" + FilePackages)
	if !ok {
		t.Fatal("src/contrib/PACKAGES does not parse")
	}
	read := func(body string, b indexBounds) error {
		_, err := readIndexWithin(context.Background(), strings.NewReader(body), false, loc.dir, b)
		return err
	}
	wide := indexBounds{bytes: 1 << 20, entries: 100, fields: 100, cells: 10_000}
	two := "Package: alpha\nVersion: 1.0\n\nPackage: beta\nVersion: 1.0\n"
	if x, err := readIndexWithin(context.Background(), strings.NewReader(two), false, loc.dir, wide); err != nil || len(x.entries) != 2 {
		t.Fatalf("an index within its bounds: %v", err)
	}
	b := wide
	b.bytes = 16
	wantBound(t, "bytes", read(two, b), 16, 17)
	b = wide
	b.entries = 1
	wantBound(t, "entries", read(two, b), 1, 2)
	b = wide
	b.fields = 2
	wantBound(t, "field names", read("Package: alpha\nVersion: 1.0\nLicense: MIT\n", b), 2, 3)
	b = wide
	b.cells = 3
	cells := int64(1 * (2 + len(entryFields(false))))
	wantBound(t, "cells", read(two, b), 3, cells) // where the reader stopped: at the first entry

	for _, p := range []string{dirSources + "/" + FilePackagesGz, dirSources + "/" + segMeta + "/" + FileArchiveRDS} {
		resp := &http.Response{StatusCode: http.StatusOK, ContentLength: MaxDocumentBytes + 1}
		wantBound(t, p, New().Remote().AcceptResponse(formats.Path{Path: p}, resp), MaxDocumentBytes, MaxDocumentBytes+1)
	}
}

// An archive.rds past one of the strict reader's bounds is Quader's refusal: the wrapper keeps the reader's mark. Milliseconds; the
// fixture of 1 KB.
func TestR_CRAN_018_AnArchivePastItsBoundIsQuadersRefusal(t *testing.T) {
	archive, err := os.ReadFile("rds/testdata/archive.rds")
	if err != nil {
		t.Fatal(err)
	}
	for what, c := range map[string]struct {
		lim          rds.Limits
		limit, value int64
	}{
		"nodes": {rds.Limits{Nodes: 20}, 20, 21}, "files": {rds.Limits{Files: 2}, 2, 3}, "paths and names": {rds.Limits{TextBytes: 80}, 80, 94},
	} {
		_, err = readArchiveWithin(t.Context(), bytes.NewReader(archive), c.lim)
		wantBound(t, what, err, c.limit, c.value)
	}
}
