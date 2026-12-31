package ollama

import (
	"bytes"
	"context"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"mime"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The remote class (R-OLL-011 to R-OLL-014). The remote engine owns the request path, the freshness, the collapsing of concurrent
// fetches, the redirects and the negative cache (R-REPO-025 to R-REPO-031, R-REPO-039); this file is what the format adds to it: where an
// Ollama registry's resources are, the type of a manifest an upstream labels JSON (Q-OLL-12), what is recorded of a manifest in the
// transaction that stores it, and of a list's child when it is fetched as a blob (Q-OLL-8). The signed token request is remotekey.go,
// the answers a client sees remote_handlers.go, the catalogue catalogue.go, the probes probe.go.
//
//	GET <name>/manifests/<tag>   ─▶ the tag document, metadata of the remote's period, revalidated by a GET; stored as it came,
//	                                entered under its digest as well, its rows recorded (a list's children as child)
//	GET <name>/manifests/<digest>─▶ an artifact, verified against its digest, its rows recorded
//	GET <name>/blobs/<digest>    ─▶ an artifact through the upstream's redirects (R2, the Hub's resolve and CDN), verified; a list's
//	                                child among them is read and recorded with its references

// acceptManifests is the Accept of a manifest's request, as Ollama sends it (R-OLL-011).
var acceptManifests = TypeList + ", " + TypeModel

// Remote returns the format's remote adapter. It is a stable value, because Register records the instance it returns.
func (f *Format) Remote() formats.RemoteAdapter { return remoteAdapter{f: f} }

// remoteAdapter embeds the defaults of the contract: no pass-through queries (UpstreamQuery), no artifact gate beyond the digest the
// path names.
type remoteAdapter struct {
	formats.RemoteBase
	f *Format
}

var (
	_ formats.RemoteAdapter       = remoteAdapter{}
	_ formats.FillInspector       = remoteAdapter{}
	_ formats.FillStreamer        = remoteAdapter{}
	_ formats.StagedFillInspector = remoteAdapter{}
	_ formats.DigestAddressed     = remoteAdapter{}
	_ formats.Authenticator       = remoteAdapter{}
	_ formats.FolderDocument      = remoteAdapter{}
)

// target is a canonical path of the layout taken apart: the name, the part of the layout and the tag or digest after it.
type target struct {
	name, kind, tail string
}

// parseTarget resolves a canonical path a remote fetches: a tag, a manifest or a blob of a name. Anything else, the folder of the tags
// among it, is the 404 of a missing resource.
func parseTarget(p formats.Path) (target, error) {
	missing := errs.E(errs.NotFound, errs.CodeNotFound, "The resource does not exist.")
	name, kind, tail, ok := splitLayout(p.Path)
	switch {
	case !ok:
		return target{}, missing
	case kind == dirTags:
		if tag, ok := FoldTag(tail); !ok || tag != tail {
			return target{}, missing
		}
	case !ValidDigest(tail):
		return target{}, missing
	}
	return target{name: name, kind: kind, tail: tail}, nil
}

func (t target) isManifest() bool { return t.kind == dirTags || t.kind == dirManifests }

// spelledKey carries the spelling a client wrote a name and a tag in to the upstream request (Q-OLL-3): the canonical path is folded,
// the upstream is asked as the client wrote it, so that the Hub answers its canonical case without a redirect. A fetch the engine
// collapses asks in the spelling of the request that leads it; a background fetch, which has no client, asks folded.
type spelledKey struct{}

type spelled struct{ name, ref string }

// withSpelling records the client's spelling of a request's name and reference for the upstream request.
func withSpelling(ctx context.Context, rq *formats.Request) context.Context {
	return context.WithValue(ctx, spelledKey{}, spelled{name: rq.Params.Get("spelling"), ref: rq.Params.Get(paramReference)})
}

// upstreamSpelling is the name and the tag of t as the upstream is asked for them: the client's spelling where it folds to them.
func upstreamSpelling(ctx context.Context, t target) (name, tail string) {
	name, tail = t.name, t.tail
	s, ok := ctx.Value(spelledKey{}).(spelled)
	if !ok {
		return name, tail
	}
	if n, ok := FoldName(s.name); ok && n == t.name {
		name = s.name
	}
	if t.kind == dirTags {
		if tag, ok := FoldTag(s.ref); ok && tag == t.tail {
			tail = s.ref
		}
	}
	return name, tail
}

// registryURL is the address of a resource of the upstream's registry API: the upstream URL's origin and path, "v2/", the name and the
// part after it. The name and the tag or digest passed their grammars, so nothing here needs escaping.
func registryURL(up *url.URL, name, rest string) *url.URL {
	u := *up
	u.User, u.Fragment, u.RawFragment, u.RawQuery, u.RawPath = nil, "", "", "", ""
	u.Path = strings.TrimSuffix(up.Path, "/") + "/" + apiRoot + "/" + name + rest
	return &u
}

// shadowRefKey carries the reference a push names to the shadowing check's probe of the package document (Q-OLL-51).
type shadowRefKey struct{}

// withShadowRef makes the probe of a name's package document ask the upstream for ref, a tag or a digest.
func withShadowRef(ctx context.Context, ref string) context.Context {
	return context.WithValue(ctx, shadowRefKey{}, ref)
}

// documentTarget is the upstream resource the package document "<name>/_tags" stands for in the shadowing check's probe (R-REPO-048,
// Q-OLL-51): the manifest of the tag or the digest the push's check names (withShadowRef), and of `latest`, the tag Ollama pulls when
// none is named, for a check that names none (a configuration change's, Q-REPO-502). No registry lists a name's tags, and the check
// reads no page of ollama.com either (Q-OLL-75): a model the upstream serves under neither is not seen (H-4397).
func documentTarget(ctx context.Context, name string) target {
	ref, _ := ctx.Value(shadowRefKey{}).(string)
	if ValidDigest(ref) {
		return target{name: name, kind: dirManifests, tail: ref}
	}
	if tag, ok := FoldTag(ref); ok {
		return target{name: name, kind: dirTags, tail: tag}
	}
	return target{name: name, kind: dirTags, tail: lookedUpTag}
}

// DocumentEntries implements [formats.FolderDocument] (Q-OLL-63): the package document "<name>/_tags" is the folder of the tags the
// remote stores, "<name>/_tags/<tag>", so a stored tag counts as the stored document in the shadowing check (R-REPO-048 step 1), as a
// tag the upstream answers counts in its probe.
func (remoteAdapter) DocumentEntries(doc formats.Path) (string, bool) {
	if _, kind, tail, ok := splitLayout(doc.Path); !ok || kind != dirTags || tail != "" {
		return "", false
	}
	return doc.Path + "/", true
}

// UpstreamRequest maps a canonical path to the upstream request (R-OLL-011): the address is derived from the repository's URL, the name
// and the tag or digest, never from a host a client named. The package document "<name>/_tags", which only the shadowing check's probe
// asks for (R-REPO-048), is the manifest documentTarget names.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, _ string) (*http.Request, error) {
	t, err := parseTarget(p)
	if name, kind, tail, ok := splitLayout(p.Path); err != nil && ok && kind == dirTags && tail == "" {
		t, err = documentTarget(ctx, name), nil
	}
	if err != nil {
		return nil, err
	}
	name, tail := upstreamSpelling(ctx, t)
	word := wordManifests
	if t.kind == dirBlobs {
		word = wordBlobs
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, registryURL(rc.Upstream, name, "/"+word+"/"+tail).String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if t.isManifest() {
		req.Header.Set("Accept", acceptManifests)
	}
	return req, nil
}

// errRefused is the cause of every refusal of an upstream's manifest, which tells it from an upstream that does not answer.
var errRefused = errors.New("ollama: the upstream's manifest is refused")

// manifestRefused is the refusal of an upstream's manifest: a bad upstream document, 502, nothing stored (R-OLL-012). The reader's own
// error (nil where the answer's type refused it) stays in the cause beside errRefused, so a bound it carries is found
// (remote-curation.md R-CUR-034).
func manifestRefused(why string, reader error, opts ...errs.Option) error {
	cause := errRefused
	if reader != nil {
		cause = fmt.Errorf("%w: %w", errRefused, reader)
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The upstream served a manifest the registry does not accept (MANIFEST_INVALID): "+why+".",
		append(opts, errs.WithCause(cause))...)
}

// documentType is the mediaType member of a manifest's document, "" when it has none or is no JSON object.
func documentType(data []byte) string {
	var doc struct {
		MediaType string `json:"mediaType"`
	}
	if untrusted.UnmarshalJSON(data, untrusted.Limits{JSONDepth: maxDepth, JSONMembers: maxValues}, &doc) != nil {
		return ""
	}
	return doc.MediaType
}

// fetchedType is the type a fetched manifest is stored and served with (Q-OLL-12): the answer's Content-Type where it is one of the two
// manifest types, and the document's mediaType, if it names one, must agree; the document's mediaType where the upstream labels the
// answer JSON (the Hub's Ollama view, R-OLL-014); else the manifest is refused.
func fetchedType(contentType string, data []byte) (string, error) {
	ct, _, err := mime.ParseMediaType(contentType)
	if err != nil {
		ct = ""
	}
	doc := documentType(data)
	switch {
	case ct == TypeModel || ct == TypeList:
		if doc != "" && doc != ct {
			return "", manifestRefused("the document reads as "+strconv.Quote(cut(doc))+" and was served as "+ct, nil, errs.WithOwnRule())
		}
		return ct, nil
	case ct == "application/json" && (doc == TypeModel || doc == TypeList):
		return doc, nil
	case ct == "application/json":
		return "", manifestRefused("it was served as application/json and its mediaType names neither a model nor a model list", nil,
			errs.WithOwnRule())
	}
	return "", manifestRefused("it was served as "+strconv.Quote(cut(contentType))+", neither a model, a model list nor JSON", nil)
}

// cut bounds an upstream's string before a person reads it.
func cut(s string) string {
	if len(s) > 80 {
		return s[:80]
	}
	return s
}

// readBody is a manifest read whole: the body the engine spools, and the upstream's body closed with it.
type readBody struct {
	*bytes.Reader
	orig io.Closer
}

func (b readBody) Close() error { return b.orig.Close() }

// AcceptResponse checks what a 2xx answer says before a byte is stored (R-OLL-012): a manifest is read within 4 MiB and its type
// decided by fetchedType, which then is the answer's Content-Type, so that the engine stores and serves the document's own type. A
// blob passes as it came; its digest is the engine's check (BeforeArtifact).
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	t, err := parseTarget(p)
	if err != nil {
		return err
	}
	if !t.isManifest() {
		return nil
	}
	tooLargeUp := errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream manifest is larger than the limit of 4 MiB.",
		errs.WithBound(errs.BoundModelManifestBytes, MaxManifestBytes, max(resp.ContentLength, MaxManifestBytes+1)))
	if resp.ContentLength > MaxManifestBytes {
		return tooLargeUp
	}
	data, err := untrusted.ReadAll(resp.Body, MaxManifestBytes)
	if err != nil {
		if untrusted.IsTooLarge(err) {
			return tooLargeUp
		}
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream manifest could not be read.", errs.WithCause(err))
	}
	mt, err := fetchedType(resp.Header.Get("Content-Type"), data)
	if err != nil {
		return err
	}
	resp.Body = readBody{Reader: bytes.NewReader(data), orig: resp.Body}
	resp.ContentLength = int64(len(data))
	resp.Header.Set("Content-Length", strconv.Itoa(len(data)))
	resp.Header.Set("Content-Type", mt)
	return nil
}

// ExpectsType declares the media types of the registry's resources, so that the engine does not block them: a manifest is one of the two
// types (AcceptResponse wrote it), a blob anything but a web page (an object store's octet stream, the Hub's generated template).
func (remoteAdapter) ExpectsType(p formats.Path, mediaType string) bool {
	t, err := parseTarget(p)
	if err != nil {
		return false
	}
	mt := strings.ToLower(mediaType)
	if t.isManifest() {
		return mt == TypeModel || mt == TypeList
	}
	return mt != "text/html" && mt != "application/xhtml+xml"
}

// BeforeArtifact allows every artifact and announces the digest the path names: a manifest by digest and a blob are addressed by their
// SHA-256, which the engine verifies a fill against before its last byte leaves (R-OLL-013).
func (remoteAdapter) BeforeArtifact(_ context.Context, _ formats.Host, _ *formats.Request, p formats.Path) (formats.Digests, error) {
	t, err := parseTarget(p)
	if err != nil || t.kind == dirTags {
		return formats.Digests{}, err
	}
	sum, _ := ParseDigest(t.tail)
	return formats.Digests{SHA256: sum[:]}, nil
}

// AddressedByDigest says that a manifest by digest and a blob are named by their digest (repositories-and-proxy.md R-REPO-078 rule 2).
func (remoteAdapter) AddressedByDigest(p formats.Path) bool {
	t, err := parseTarget(p)
	return err == nil && t.kind != dirTags
}

// fillManifest is a parsed manifest a fill carries to its rows: from PrepareFill of a tag to OnFill and to the alias's OnCommit, from
// InspectFill of a manifest by digest, or of a list's child fetched as a blob, to OnCommit.
type fillManifest struct {
	name string
	m    *Manifest
}

// readFetched reads a fetched manifest of the type its document names (fetchedType made the answer agree); a document without a
// mediaType is a list when it names manifests and a model otherwise. What the reader refuses is a bad upstream document; the
// memory guard's refusal is Quader's and says nothing of it (untrusted.NoRoom).
func readFetched(ctx context.Context, name string, data []byte, mediaType string) (*fillManifest, error) {
	if mediaType == "" {
		mediaType = documentType(data)
	}
	if mediaType == "" {
		mediaType = TypeModel
		if bytes.Contains(data, []byte(`"manifests"`)) {
			mediaType = TypeList
		}
	}
	m, err := parseCharged(ctx, data, mediaType)
	if untrusted.NoRoom(err) {
		return nil, err
	}
	if err != nil {
		detail := "the reader refused it"
		if e, ok := errs.As(err); ok && e.Detail != "" {
			detail = strings.TrimSuffix(e.Detail, ".")
		}
		return nil, manifestRefused(detail, err)
	}
	return &fillManifest{name: name, m: m}, nil
}

// PrepareFill checks a fetched tag document before anything is stored, outside every transaction (R-ARCH-019): the manifest is parsed
// and entered under its digest as an alias, so that a pull by digest after a pull by tag is answered from the cache.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	t, err := parseTarget(p)
	if err != nil {
		return formats.Prepared{}, err
	}
	if t.kind != dirTags {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The Ollama remote fills tag documents as metadata.")
	}
	if size > MaxManifestBytes {
		return formats.Prepared{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream manifest is larger than the limit of 4 MiB.",
			errs.WithBound(errs.BoundModelManifestBytes, MaxManifestBytes, size))
	}
	data, err := io.ReadAll(io.NewSectionReader(body, 0, size))
	if err != nil {
		return formats.Prepared{}, errs.E(errs.Internal, errs.CodeInternal, "The fetched manifest cannot be read.", errs.WithCause(err))
	}
	fm, err := readFetched(ctx, t.name, data, "")
	if err != nil {
		return formats.Prepared{}, err
	}
	return formats.Prepared{Aliases: []formats.Path{{Path: ManifestPath(t.name, fm.m.Digest)}}, Data: fm}, nil
}

// OnFill runs in the transaction that upserts a tag document's cache entry: the manifest is recorded as a push records it, unless the
// stored document was fetched later (the entry then stays and its rows with it, R-REPO-026). The alias item the engine enters afterwards
// ties the rows to the cache.
func (remoteAdapter) OnFill(ctx context.Context, tx formats.Tx, ev formats.FillEvent) (formats.FillDecision, error) {
	fm, ok := ev.Prepared.Data.(*fillManifest)
	if !ok || (!ev.StoredAt.IsZero() && ev.StoredAt.After(ev.FetchedAt)) {
		return formats.FillByFetchTime, nil
	}
	return formats.FillByFetchTime, recordFilled(ctx, tx, ev.Packages, ev.Repo, ev.Data, fm)
}

// recordFilled writes the row of a manifest a remote fetched and what it names (a list's children as child, Q-OLL-8), and raises the
// revision of the name's package: a remote fill is a rev_seq trigger (R-ARCH-012).
func recordFilled(ctx context.Context, tx formats.Tx, pw formats.PackageWriter, repo formats.RepoRef, data any, fm *fillManifest) error {
	st, err := portOf(data)
	if err != nil {
		return err
	}
	pkg, _, err := pw.EnsureLocked(ctx, repo, fm.name, fm.name)
	if err != nil {
		return err
	}
	if err := st.PutManifest(ctx, tx, manifestInput(repo.ID, fm.name, fm.m)); err != nil {
		return err
	}
	_, _, err = pw.BumpRevision(ctx, pkg)
	return err
}

// Rewrite serves a stored manifest as it is stored: the digest Ollama computes is that of the stored bytes (R-OLL-012).
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// InspectsFill is true for a manifest by digest, which is read and recorded before it is stored, and for a blob, which may be a list's
// child (Q-OLL-8): InspectFill reads a blob only when it is small enough to be one and a list of the name names it as a child.
func (remoteAdapter) InspectsFill(p formats.Path) bool {
	t, err := parseTarget(p)
	return err == nil && t.kind != dirTags
}

// StreamsFill lets a blob reach the client that leads its fetch while it arrives, as a blob of a format without the hook does: a model's
// layer may be hundreds of gigabytes (R-OLL-013). A manifest by digest is held until it was read.
func (remoteAdapter) StreamsFill(p formats.Path) bool {
	t, err := parseTarget(p)
	return err == nil && t.kind == dirBlobs
}

// InspectsStagedFill says that the hook of a blob reads no byte of a large one (storage.md R-STOR-118): a blob above the manifest
// limit is no child, so a fill above one part may be staged in the object store.
func (remoteAdapter) InspectsStagedFill(p formats.Path) bool {
	t, err := parseTarget(p)
	return err == nil && t.kind == dirBlobs
}

// InspectFill reads a manifest fetched by digest, and a blob that a list of the name names as a child: the blob is a model, whose row
// and references are recorded when it is stored (Q-OLL-8). Any other blob, and one above the manifest limit, is stored as it came.
func (a remoteAdapter) InspectFill(ctx context.Context, rc formats.RemoteContext, p formats.Path, sp formats.Spooled) (*formats.Inspection, error) {
	t, err := parseTarget(p)
	if err != nil {
		return nil, err
	}
	if t.kind == dirBlobs {
		child, err := isChild(ctx, rc, t, sp.Size())
		if err != nil || !child {
			return nil, err
		}
	}
	r, err := sp.Open()
	if err != nil {
		if t.kind == dirBlobs {
			return nil, nil //nolint:nilerr // a staged blob of unknown length cannot be read; it is stored and its rows wait for a fill that can
		}
		return nil, err
	}
	defer func() { _ = r.Close() }()
	data, err := untrusted.ReadAll(r, MaxManifestBytes)
	if err != nil {
		if untrusted.IsTooLarge(err) {
			return nil, errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge, "The upstream manifest is larger than the limit of 4 MiB.",
				errs.WithBound(errs.BoundModelManifestBytes, MaxManifestBytes, max(sp.Size(), MaxManifestBytes+1)))
		}
		return nil, err
	}
	mt := ""
	if t.kind == dirBlobs {
		mt = TypeModel // a child is a model (Q-OLL-8)
	}
	fm, err := readFetched(ctx, t.name, data, mt)
	if err != nil {
		return nil, err
	}
	return &formats.Inspection{Package: t.name, Payload: fm}, nil
}

// isChild reports whether a blob of size bytes is a child that a recorded list of the name names.
func isChild(ctx context.Context, rc formats.RemoteContext, t target, size int64) (bool, error) {
	if size < 0 || size > MaxManifestBytes || rc.Repo == nil {
		return false, nil
	}
	st, err := portOf(rc.Data)
	if err != nil {
		return false, err
	}
	sum, _ := ParseDigest(t.tail)
	repoID := rc.Repo.NumericID()
	return st.IsChild(ctx, repoID, t.name, sum)
}

// remoteCommit records the rows of a manifest a remote fetched by digest, and of a list's child fetched as a blob, in the transaction
// that wrote its item. The alias item of a tag's fill carries no inspection: its rows are OnFill's.
func (f *Format) remoteCommit(ctx context.Context, tx formats.Tx, c formats.CommitEvent) error {
	if c.Inspection == nil {
		return nil
	}
	fm, ok := c.Inspection.Payload.(*fillManifest)
	if !ok {
		return nil
	}
	if d := c.Digests.SHA256; len(d) != 32 || hex.EncodeToString(d) != hex.EncodeToString(fm.m.Sum[:]) {
		return errs.E(errs.Conflict, errs.CodeConflict, "The stored content is not the manifest that was read.")
	}
	return recordFilled(ctx, tx, c.Packages, c.Repo, c.Data, fm)
}
