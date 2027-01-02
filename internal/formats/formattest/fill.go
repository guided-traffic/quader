package formattest

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/json"
	"errors"
	"fmt"
	"net/url"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// FillUpstream fills the document at the canonical path p of the Host's fake upstream as the remote engine fills it: the format's
// PrepareFill reads it and its OnFill runs in a transaction of the Host. The fake counts no request for it (MemRemote.Asked), so a seed
// of a format that renders its documents from the rows its fill writes (a Helm remote's index, formats/helm.md R-HELM-013) stores those
// rows before a check's request, over whichever upstream the check built the Host with. The Host's upstream is HostOptions.Remote: a
// *MemRemote, or one of the kit's engines over one.
func (h *Host) FillUpstream(ctx context.Context, p string) error {
	return h.FillUpstreamVariant(ctx, p, "")
}

// FillUpstreamVariant is FillUpstream for a document a format stores in variants (npm's package document, variant full).
func (h *Host) FillUpstreamVariant(ctx context.Context, p, variant string) error {
	up := upstreamOf(h.opts.Remote)
	ra := h.f.Remote()
	if up == nil || ra == nil {
		return errors.New("formattest: FillUpstream needs a Host over a fake upstream and a format with a remote adapter")
	}
	b, ok := up.Docs[p]
	if !ok {
		return fmt.Errorf("formattest: the fake upstream has no document %s", p)
	}
	if lr, ok := h.opts.Remote.(*listedRemote); ok {
		lr.note(p, variant)
	}
	base := "https://upstream.kit.test/"
	if rs, ok := h.Repo().Remote(); ok && rs.URL != "" {
		base = rs.URL
	}
	bu, err := url.Parse(base)
	if err != nil {
		return err
	}
	rc := formats.RemoteContext{Repo: h.Repo(), Upstream: bu, Settings: h.settings(), Data: h.opts.Data}
	prep, err := ra.PrepareFill(ctx, rc, formats.Path{Path: p}, variant, bytes.NewReader(b), int64(len(b)))
	if err != nil {
		return fmt.Errorf("formattest: PrepareFill refuses the upstream's document %s: %w", p, err)
	}
	return h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
		_, err := ra.OnFill(ctx, tx, formats.FillEvent{
			Repo: h.Ref(), Path: formats.Path{Path: p}, Variant: variant, Digest: sha256.Sum256(b), Prepared: prep, FetchedAt: time.Now(), Packages: w,
			Data: h.opts.Data,
		})
		return err
	})
}

// settings is the format's member of the repository's document, as the remote engine hands it to a fill: the member of HostOptions.Document
// that carries the format's name; nil for none.
func (h *Host) settings() json.RawMessage {
	m, ok := h.opts.Document[string(h.f.Descriptor().ID)]
	if !ok {
		return nil
	}
	b, err := json.Marshal(m)
	if err != nil {
		panic("formattest: " + err.Error())
	}
	return b
}

// upstreamOf is the fake upstream behind a remote engine of the kit, nil for none.
func upstreamOf(r formats.RemoteFetcher) *MemRemote {
	switch r := r.(type) {
	case *MemRemote:
		return r
	case *goneRemote:
		return r.MemRemote
	case *planRemote:
		return r.MemRemote
	case *passRemote:
		return r.MemRemote
	case *listedRemote:
		return r.MemRemote
	case *neverStoredRemote:
		return r.MemRemote
	case rulesRemote:
		return upstreamOf(r.RemoteFetcher)
	case lostRemote:
		return upstreamOf(r.RemoteFetcher)
	}
	return nil
}
