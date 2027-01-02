package vsx

import (
	"bytes"
	"context"
	"errors"
	"slices"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/formats/vsx/rows"
	"github.com/guided-traffic/quader/internal/formats/vsx/sigzip"
	"github.com/guided-traffic/quader/internal/formats/vsx/vsix"
)

// The .vsix a remote stores (R-VSX-014, R-VSX-015, Q-VSX-15): fetched once, held to the version's .sha256 by the engine, then read as
// untrusted input and checked against the request and the upstream's signature before it is stored.
//
//	GET <…>.vsix ─▶ BeforeArtifact ─┬▶ the extension's document (404 where the upstream has none), its pages until one lists the version
//	                                ├▶ the .sha256 it lists ─▶ the digest the engine holds the bytes to, whatever the checksum policy
//	                                └▶ the .sigzip and the key it lists, stored as documents before a byte of the .vsix is fetched
//	                                └▶ a key outside vsx.upstreamKeys: 502 vsx_upstream_key_untrusted
//	             ─▶ InspectFill: vsix.Read and Against (502 upstream_package_mismatch); the signature over the spooled bytes (502
//	                vsx_upstream_signature_invalid, vsx_upstream_key_untrusted; No signature; Key unavailable)
//	             ─▶ OnCommit: the version, the file's row with its check (hooks.go)

var (
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
)

// fetchedVSIX reads the path of a .vsix a remote stores as an artifact.
func fetchedVSIX(p formats.Path) (location, bool) {
	l, ok := parseStored(p.Path)
	return l, ok && !p.Folder && l.kind == fileVSIX
}

// BeforeArtifact makes sure the remote knows what a .vsix is held to before it is fetched: the version listed by the upstream, its
// .sha256, whose digest the engine checks, and its .sigzip and key, which the fill's check reads from the store. A stored .vsix announces
// its stored SHA-256 and asks nothing, so a version the upstream no longer lists stays served (R-REPO-079); the cache view asks nothing.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	l, ok := fetchedVSIX(p)
	if !ok || rq.CacheView {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	return prepareVSIX(ctx, h, rq, l)
}

// prepareVSIX reads what a .vsix not yet stored is held to: the version's object in the upstream's pages (404 where none lists it), its
// .sha256, whose digest it returns, and its .sigzip and key, which it leaves stored for the fill's check. The handler of a .vsix calls it
// before the fetch and hands the digest to the engine, which then asks no gate; a download ahead and a mirror pass reach it through
// BeforeArtifact.
func prepareVSIX(ctx context.Context, h formats.Host, rq *formats.Request, l location) (formats.Digests, error) {
	o, err := listedObject(ctx, h, rq, l)
	if err != nil {
		return formats.Digests{}, err
	}
	if held, err := objectHeldBack(ctx, h, rq, l, o); err != nil || held {
		if err == nil {
			err = notFound("version " + l.version + " of " + l.ext.id())
		}
		return formats.Digests{}, err
	}
	var d formats.Digests
	if o.Files["sha256"] != "" {
		doc, found, err := document(ctx, h, rq, l.as(fileSHA256).stored())
		if err != nil {
			return formats.Digests{}, err
		}
		sum, ok := readSHA256(doc)
		if !found || !ok {
			return formats.Digests{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
				"The upstream lists a .sha256 of "+l.ext.id()+" "+l.version+" and serves none Quader reads; nothing is stored.")
		}
		d.SHA256 = sum
	}
	if o.Files["signature"] == "" {
		return d, nil
	}
	if _, found, err := document(ctx, h, rq, l.as(fileSigzip).stored()); err != nil {
		return formats.Digests{}, err
	} else if !found {
		return formats.Digests{}, signatureInvalid("The upstream lists a signature of " + l.ext.id() + " " + l.version + " and serves no .sigzip; nothing is stored.")
	}
	id := o.keyID()
	if id == "" {
		return d, nil
	}
	doc, found, err := document(ctx, h, rq, keyPath(id))
	if err != nil || !found {
		// A key that cannot be fetched does not end the fill: the check goes on with the remote's upstream keys, or says that the
		// version's key is unavailable (Q-VSX-14).
		return d, nil //nolint:nilerr // see above
	}
	trusted, err := settingsOf(rq.Repo.Config).trustedKeys()
	if err != nil {
		return formats.Digests{}, err
	}
	// A key that is not trusted is known before the .vsix is asked for; the check of the fill decides the same (checkSignature).
	if key, err := sigzip.ParseKey(doc); err == nil && len(trusted) > 0 && !slices.ContainsFunc(trusted, key.Equal) {
		return formats.Digests{}, keyUntrusted(l.ext.id() + " " + l.version)
	}
	return d, nil
}

// document reads a document of the remote through the engine: found is false where the upstream has none.
func document(ctx context.Context, h formats.Host, rq *formats.Request, path string) ([]byte, bool, error) {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: path}, "")
	if err != nil {
		return nil, false, err
	}
	return bytesOf(ctx, doc)
}

// bytesOf reads a document the engine handed over: found is false for one the upstream does not have.
func bytesOf(ctx context.Context, doc *formats.RemoteDocument) ([]byte, bool, error) {
	if doc.Status.Negative {
		return nil, false, nil
	}
	b, err := doc.Bytes(ctx)
	return b, err == nil, err
}

// listedObject reads the object of a version and platform from the upstream's documents through the engine: 404 where the upstream has
// no document of the extension or no page lists the version.
func listedObject(ctx context.Context, h formats.Host, rq *formats.Request, l location) (upstreamObject, error) {
	if _, found, err := document(ctx, h, rq, l.ext.document()); err != nil || !found {
		if err == nil {
			err = notFound("extension " + l.ext.id())
		}
		return upstreamObject{}, err
	}
	var hit *upstreamObject
	err := eachPage(l.ext, func(path string) ([]byte, bool, error) { return document(ctx, h, rq, path) }, func(o upstreamObject) bool {
		if o.Version == l.version && o.target() == l.platform {
			hit = &o
		}
		return hit != nil
	})
	switch {
	case err != nil:
		return upstreamObject{}, err
	case hit != nil:
		return *hit, nil
	}
	return upstreamObject{}, notFound("version " + l.version + " of " + l.ext.id() + " for " + string(l.platform))
}

// InspectsFill declares the check of every .vsix.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	_, ok := fetchedVSIX(p)
	return ok
}

// StreamsFill lets a .vsix reach the client while it arrives, as one of a hundred megabytes would outlast the client's read timeout: the
// check runs before its last bytes go out, and a refusal cuts the answer.
func (remoteAdapter) StreamsFill(p formats.Path) bool {
	_, ok := fetchedVSIX(p)
	return ok
}

// filled travels from InspectFill to OnCommit as the inspection's payload: what the .vsix says of itself and its signature's check.
type filled struct {
	info      vsix.Info
	signature string
	keyID     string
}

// InspectFill holds a fetched .vsix to the request and to its signature (R-VSX-014, R-VSX-015). A .vsix that does not read or names
// another extension, version or platform is 502 upstream_package_mismatch; one whose listed signature does not verify it is 502
// vsx_upstream_signature_invalid, one that no key of vsx.upstreamKeys signs 502 vsx_upstream_key_untrusted; none is stored.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	l, ok := fetchedVSIX(p)
	if !ok {
		return nil, nil
	}
	info, err := a.identity(ctx, l, sp)
	if err != nil {
		return nil, err
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return nil, err
	}
	if rc.Repo == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "vsx: the fill has no repository")
	}
	fa := &filled{info: info, signature: rows.SignatureNotSigned}
	trusted, err := memberSettings(rc.Settings).trustedKeys()
	if err != nil {
		return nil, err
	}
	if err := a.checkSignature(ctx, st, rc.Repo.NumericID(), l, sp, trusted, fa); err != nil {
		return nil, err
	}
	return &formats.Inspection{
		Package: l.ext.id(), Version: l.version, Properties: map[string]string{propPlatform: string(l.platform)}, Payload: fa,
	}, nil
}

// identity reads the .vsix's two members within the format's bounds and holds them to the location.
func (a remoteAdapter) identity(ctx context.Context, l location, sp formats.Spooled) (vsix.Info, error) {
	ra, err := sp.ReaderAt()
	if err != nil {
		return vsix.Info{}, err
	}
	info, err := vsix.Read(ctx, ra, sp.Size(), a.f.limits())
	if err != nil {
		if untrusted.IsRefused(err) || untrusted.IsTooLarge(err) {
			return vsix.Info{}, upstreamMismatch("The upstream's .vsix of "+l.ext.id()+" "+l.version+" does not read as a VS Code extension; it "+
				"is not stored.", errs.WithCause(err))
		}
		return vsix.Info{}, err
	}
	want := vsix.Identity{Publisher: l.ext.ns, Name: l.ext.name, Version: l.version, Platform: string(l.platform)}
	if ms := info.Against(want); len(ms) > 0 {
		m := ms[0]
		return vsix.Info{}, upstreamMismatch("The upstream's .vsix of " + l.ext.id() + " " + l.version + " for " + string(l.platform) +
			" names " + string(m.Field) + " " + short(m.Got) + " in " + m.Member + "; it is not stored.")
	}
	return info, nil
}

// checkSignature checks the signature the version's row lists over the spooled bytes, with the .sigzip and the key BeforeArtifact had
// stored: verified, No signature where the row lists none, Key unavailable where the key does not read or is not stored (Q-VSX-14). A
// .sigzip that yields no signature of 64 bytes, and a signature that does not verify, refuse the fill (Q-VSX-40).
//
// With trusted keys, the remote's vsx.upstreamKeys, only they verify (Q-VSX-9660): the version's key has to be one of them, and where the
// upstream serves none each of them is tried, so that leaving the key out gets nothing past the check.
func (remoteAdapter) checkSignature(ctx context.Context, st Store, repoID int64, l location, sp formats.Spooled, trusted []*sigzip.Key, fa *filled) error {
	row, found, err := st.ListedVersion(ctx, nil, repoID, l.ext.id(), l.version, string(l.platform))
	if err != nil {
		return err
	}
	if !found {
		return gone("list of the versions of " + l.ext.id())
	}
	if !row.SignatureListed {
		return nil
	}
	doc, found, err := st.StoredDocument(ctx, repoID, l.as(fileSigzip).stored(), sigzip.MaxEntries*sigzip.MaxMember)
	if err != nil {
		return err
	}
	if !found {
		return gone(".sigzip of " + l.ext.id() + " " + l.version)
	}
	what := l.ext.id() + " " + l.version + " for " + string(l.platform)
	sig, err := sigzip.Read(ctx, bytes.NewReader(doc), int64(len(doc)), untrusted.DefaultLimits())
	if err != nil {
		if sigzip.Invalid(err) {
			return signatureInvalid("The upstream's .sigzip of "+what+" holds no signature Quader reads; nothing is stored.", errs.WithCause(err))
		}
		return err
	}
	fa.keyID, fa.signature = row.KeyID, rows.SignatureKeyUnavailable
	key, err := storedKey(ctx, st, repoID, row.KeyID)
	if err != nil {
		return err
	}
	with := trusted
	switch {
	case key == nil && len(trusted) == 0:
		return nil
	case key != nil && len(trusted) > 0 && !slices.ContainsFunc(trusted, key.Equal):
		return keyUntrusted(what)
	case key != nil:
		with = []*sigzip.Key{key}
	}
	r, err := sp.Open()
	if err != nil {
		return err
	}
	defer func() { _ = r.Close() }()
	if err := sigzip.VerifyAny(with, sig, r); err != nil {
		if key == nil && errors.Is(err, sigzip.ErrMismatch) {
			return keyUntrusted(what)
		}
		if sigzip.Invalid(err) {
			return signatureInvalid("The upstream's signature does not verify the .vsix of "+what+"; it is not stored.", errs.WithCause(err))
		}
		return err
	}
	fa.signature = rows.SignatureVerified
	return nil
}

// storedKey reads the stored key of an ID: nil where none is stored or it does not read as an Ed25519 key.
func storedKey(ctx context.Context, st Store, repoID int64, id string) (*sigzip.Key, error) {
	if id == "" {
		return nil, nil
	}
	doc, found, err := st.StoredDocument(ctx, repoID, keyPath(id), sigzip.MaxKey)
	if err != nil || !found {
		return nil, err
	}
	key, err := sigzip.ParseKey(doc)
	if err != nil {
		if sigzip.KeyUnavailable(err) {
			return nil, nil
		}
		return nil, err
	}
	return key, nil
}

// gone is the 503 of a fill whose document went between the gate that read it and the check: the next request reads it again.
func gone(what string) error {
	return errs.E(errs.Unavailable, errs.CodeUnavailable, "The "+what+" is gone since the fill began; try again.",
		errs.WithRetryAfter(time.Second))
}

// Inspect reads a .vsix by its stored path alone, within the bounds given, and holds it to the path's extension, version and platform as
// a remote's fill does (R-VSX-014). No route of the format reaches it: a publish reads its .vsix itself (checks.go). A path that is no .vsix
// and a .vsix that does not read or names another identity are 422 content_refused; one past a bound is 413.
func (f *Format) Inspect(ctx context.Context, in formats.InspectInput) (*formats.Inspection, error) {
	l, ok := fetchedVSIX(in.Path)
	if !ok {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The path "+short(in.Path.Path)+" is no .vsix of an extension.")
	}
	ra, err := in.Body.ReaderAt()
	if err != nil {
		return nil, err
	}
	info, err := vsix.Read(ctx, ra, in.Body.Size(), in.Limits)
	if err != nil {
		return nil, err
	}
	if ms := info.Against(vsix.Identity{Publisher: l.ext.ns, Name: l.ext.name, Version: l.version, Platform: string(l.platform)}); len(ms) > 0 {
		return nil, errs.E(errs.Unprocessable, errs.CodeContentRefused, "The .vsix names "+string(ms[0].Field)+" "+short(ms[0].Got)+" in "+
			ms[0].Member+", not the one of its path.")
	}
	return &formats.Inspection{Package: l.ext.id(), Version: l.version, Properties: map[string]string{propPlatform: string(l.platform)}}, nil
}
