package composer

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"net/http"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// workCharges stands in for a request's ticket of the memory guard: what was charged, what of it was not given back, and a refusal as the
// guard's.
type workCharges struct {
	charged, held int64
	refuse        bool
}

func (w *workCharges) ChargeWork(_ context.Context, n int64) (func(), error) {
	if w.refuse {
		return nil, errs.E(errs.Unavailable, errs.CodeServerBusy, "The replica is at the limit of what its memory holds; retry.")
	}
	w.charged, w.held = w.charged+n, w.held+n
	return func() { w.held -= n }, nil
}

// unfolding is an upstream's document of the kit's package whose first entry has members of its own and each further one names its
// version alone, so that every version has them all; text pads the first entry.
func unfolding(members, versions int, text string) []byte {
	first := strings.TrimSuffix(kitEntry("1.0.0"), "}")
	var b strings.Builder
	b.WriteString(`{"minified":"composer/2.0","packages":{"` + kitPackage + `":[` + first + `,"description":"` + text + `"`)
	for i := range members {
		fmt.Fprintf(&b, `,"k%d":0`, i)
	}
	b.WriteString("}")
	for i := 1; i < versions; i++ {
		fmt.Fprintf(&b, `,{"version":"1.0.%d"}`, i)
	}
	b.WriteString("]}}")
	return []byte(b.String())
}

// prepareFill reads a document of the kit's package as its fill does.
func prepareFill(ctx context.Context, doc []byte) error {
	_, err := New().Remote().PrepareFill(ctx, formats.RemoteContext{}, formats.Path{Path: documentPath(kitPackage, false)}, "", bytes.NewReader(doc), int64(len(doc)))
	return err
}

// TestR_COMPOSER_015_ASmallDocumentThatUnfoldsPastTheBoundIsRefused: a minified document of kilobytes whose versions together have more
// than 1,000,000 members, or more than 64 MiB of text, is a 502 that names Quader's bound, not the upstream, and a virtual repository
// leaves the member out (Q-COMPOSER-56). Unit, about 60 ms; documents of 29 and 80 KB.
func TestR_COMPOSER_015_ASmallDocumentThatUnfoldsPastTheBoundIsRefused(t *testing.T) {
	ctx := context.Background()
	for _, c := range []struct {
		name  string
		doc   []byte
		key   errs.BoundKey
		limit int64
	}{
		{"members", unfolding(1500, 670, ""), errs.BoundUpstreamDocumentValues, 1_000_000},
		{"text", unfolding(0, 2000, strings.Repeat("x", 35_000)), errs.BoundUpstreamDocumentBytes, 64 << 20},
	} {
		err := prepareFill(ctx, c.doc)
		b, over := errs.BoundOf(err)
		if !isKind(err, errs.UpstreamFailed) || !over || b.Key != c.key || b.Limit != c.limit || b.Value <= c.limit {
			t.Errorf("%s: %d bytes gave %v with the bound %+v, want 502 with %s", c.name, len(c.doc), err, b, c.key)
			continue
		}
		if e, _ := errs.As(err); !strings.HasPrefix(e.Detail, "Quader refused the upstream's document of "+kitPackage) {
			t.Errorf("%s: %q does not say that Quader refused the document", c.name, e.Detail)
		}
		res, err := mergeOf(ctx, t, c.doc)
		if err != nil || len(res.LeftOut) != 1 {
			t.Errorf("%s: the merge gave %v and left out %v, want the member left out", c.name, err, res.LeftOut)
		}
	}
}

// mergeOf merges a virtual repository's one remote member whose stored document is doc.
func mergeOf(ctx context.Context, t *testing.T, doc []byte) (formats.MergeResult, error) {
	t.Helper()
	p := documentPath(kitPackage, false)
	rq, err := formattest.NewHost(New(), hostOptions()).NewRequest(ctx, http.MethodGet, p, nil)
	if err != nil {
		t.Fatal(err)
	}
	return New().Virtual().Merge(ctx, rq, formats.Path{Path: p}, []formats.MemberDocument{{Member: vRemote, Tier: formats.TierRemote, Doc: doc}})
}

// TestR_COMPOSER_015_WhatADocumentUnfoldsToIsChargedWhereverItIsRead: every reader of an upstream's document charges the replica's memory
// guard the entries it expands and gives the charge back; a virtual repository's merge charges the text it writes of them as well. A guard
// without room is the reader's answer, 503 server_busy: no archive that is not there, no member left out (Q-COMPOSER-56). Unit, about
// 40 ms; one document of 6 KB, 200 versions of some 200 members each.
func TestR_COMPOSER_015_WhatADocumentUnfoldsToIsChargedWhereverItIsRead(t *testing.T) {
	const versions, members = 200, 200
	doc := unfolding(members, versions, "")
	path := documentPath(kitPackage, false)
	up := &formattest.MemRemote{Docs: map[string][]byte{UpstreamDiscoveryPath: kitRoot, path: doc}, Artifacts: map[string][]byte{kitDist("1.0.0"): kitArchive("1.0.0")}}
	get := func(ctx context.Context, p string) error {
		resp, err := remoteHost(up).Serve(ctx, http.MethodGet, p, nil, false)
		if err == nil && resp.Code == http.StatusServiceUnavailable {
			err = errs.E(errs.Unavailable, errs.CodeServerBusy, "")
		} else if err == nil && resp.Code != http.StatusOK {
			err = fmt.Errorf("%d %s", resp.Code, resp.Body)
		}
		return err
	}
	cat, _, err := formattest.CatalogueUpstream(formattest.CatalogueCase{Base: kitUpstream, Documents: up.Docs})
	if err != nil {
		t.Fatal(err)
	}
	const entries = versions * members * 40 // a minify.Member is 40 bytes
	for _, c := range []struct {
		name  string
		least int64
		read  func(ctx context.Context) error
	}{
		{"the fill", entries, func(ctx context.Context) error { return prepareFill(ctx, doc) }},
		{"the rewrite", entries, func(ctx context.Context) error {
			h := remoteHost(up)
			rq, err := h.NewRequest(ctx, http.MethodGet, path, nil)
			if err != nil {
				return err
			}
			_, err = New().Remote().Rewrite(ctx, formats.RemoteContext{}, formats.Path{Path: path}, doc, h.Links(rq))
			return err
		}},
		{"the remote's document", entries, func(ctx context.Context) error { return get(ctx, path) }},
		{"the remote's archive", entries, func(ctx context.Context) error { return get(ctx, kitDist("1.0.0")) }},
		{"the shasum of an archive", entries, func(ctx context.Context) error {
			h := remoteHost(up)
			rq, err := h.NewRequest(ctx, http.MethodGet, kitDist("1.0.0"), nil)
			if err != nil {
				return err
			}
			_, err = New().Remote().BeforeArtifact(ctx, h, rq, formats.Path{Path: kitDist("1.0.0")})
			return err
		}},
		{"the catalogue", entries, func(ctx context.Context) error {
			_, err := remoteAdapter{f: New()}.Package(ctx, cat, kitPackage, discover.VersionsRequest{Limit: 1})
			return err
		}},
		{"the merge of a virtual repository", entries + versions*members*8, func(ctx context.Context) error { // `"k100":0,` and shorter
			res, err := mergeOf(ctx, t, doc)
			if err == nil && len(res.LeftOut) > 0 {
				err = fmt.Errorf("left out: %w", res.LeftOut[0].Cause)
			}
			return err
		}},
	} {
		w := &workCharges{}
		if err := c.read(workmem.With(t.Context(), w)); err != nil {
			t.Errorf("%s: %v", c.name, err)
		}
		if w.charged < c.least || w.held != 0 {
			t.Errorf("%s of %d bytes charged %d bytes and gave back all but %d, want at least %d and all back", c.name, len(doc), w.charged, w.held, c.least)
		}
		err := c.read(workmem.With(t.Context(), &workCharges{refuse: true}))
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
			t.Errorf("%s without room: %v, want server_busy", c.name, err)
		}
	}
}

// TestR_COMPOSER_015_ReadingADocumentEndsWithItsRequest: a request that ended ends the expansion of its document, with the context's error
// and no word of the upstream. Unit, under a millisecond.
func TestR_COMPOSER_015_ReadingADocumentEndsWithItsRequest(t *testing.T) {
	ctx, cancel := context.WithCancel(t.Context())
	cancel()
	if err := prepareFill(ctx, unfolding(1, 3, "")); !errors.Is(err, context.Canceled) || isKind(err, errs.UpstreamFailed) {
		t.Fatalf("a read after the end of its request gave %v, want the context's error", err)
	}
}
