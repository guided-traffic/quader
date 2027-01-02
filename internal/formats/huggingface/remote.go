package huggingface

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The remote class (R-HF-004 to R-HF-012): every document the format reads of the upstream is a metadata document of the remote, a
// branch's model info and the refs fresh for the metadata period, a commit's model info and listing stored once and read from the
// cache whatever their period says (readImmutable); every file is an artifact of its commit, fetched by its commit and verified
// against the commit's listing.

// remoteAdapter is the format's [formats.RemoteAdapter].
type remoteAdapter struct{ formats.RemoteBase }

var (
	_ formats.RemoteAdapter = remoteAdapter{}
	_ formats.FillInspector = remoteAdapter{}
	_ formats.FillStreamer  = remoteAdapter{}
	_ formats.Catalogue     = remoteAdapter{}
)

// Remote returns the adapter of the remote class.
func (Format) Remote() formats.RemoteAdapter { return remoteAdapter{} }

// UpstreamRequest maps a stored path to its upstream request (R-HF-006): a file by its commit, never by a branch; a page of a listing
// by its cursor; a name by a HEAD of the package's info.
func (remoteAdapter) UpstreamRequest(ctx context.Context, rc formats.RemoteContext, p formats.Path, variant string) (*http.Request, error) {
	if rc.Upstream == nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: the remote has no upstream URL")
	}
	u, err := upstreamURL(rc.Upstream, p, variant)
	if err != nil {
		return nil, err
	}
	s, _ := parseStored(p.Path)
	method := http.MethodGet
	if s.kind == kindName {
		method = http.MethodHead // the redirect alone says the name
	}
	req, err := http.NewRequestWithContext(ctx, method, u.String(), nil)
	if err != nil {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "", errs.WithCause(err))
	}
	if s.kind != kindFile {
		req.Header.Set("Accept", "application/json")
	}
	return req, nil
}

// upstreamURL is the upstream's address of a stored path, as the Hub writes it for the package's type (R-HF-041, R-HF-043): a file at
// {id}/resolve/{commit}/{path} of a model and datasets/{id}/resolve/… of a dataset, the package name's segments either way; a document
// below api/models/{id} or api/datasets/{id}.
func upstreamURL(base *url.URL, p formats.Path, variant string) (*url.URL, error) {
	s, ok := parseStored(p.Path)
	if !ok {
		return nil, errs.E(errs.NotFound, errs.CodeNotFound, "The upstream of this repository serves no such path.")
	}
	if s.kind == kindFile {
		return upstreamurl.Join(base, append(append(strings.Split(s.id, "/"), opResolve, s.commit), strings.Split(s.file, "/")...)...)
	}
	api := strings.Split(InfoPath(s.id), "/")
	switch s.kind {
	case kindModelInfo, kindName:
		return upstreamurl.Join(base, api...)
	case kindRevisionInfo:
		return upstreamurl.Join(base, append(api, opRevision, s.rev)...)
	case kindRefs:
		return upstreamurl.Join(base, append(api, opRefs)...)
	}
	cursor, ok := cursorOf(variant)
	if !ok {
		return nil, errs.E(errs.Internal, errs.CodeInternal, "huggingface: a page of a listing was asked for with the variant "+quote(variant))
	}
	u, err := upstreamurl.Join(base, append(api, opTree, s.commit)...)
	if err != nil {
		return nil, err
	}
	q := url.Values{"recursive": {"true"}}
	if cursor != "" {
		q.Set("cursor", cursor)
	}
	u.RawQuery = q.Encode()
	return u, nil
}

// AcceptResponse refuses an answer the upstream gave under another name of the package (R-HF-002, moved.go), so that nothing of it is
// stored under the former one; the answer to the question of a name becomes the stored name. It turns a page of a listing into the stored
// page as it arrives (listing.go): the members of R-HF-005 and the cursor of the next page, which the Link header names. The refs name no
// ID, so their validators do not change with a move and are not kept. Every other answer is taken as it is: PrepareFill checks the
// documents, the listing's digests the files.
func (remoteAdapter) AcceptResponse(p formats.Path, resp *http.Response) error {
	s, ok := parseStored(p.Path)
	if !ok {
		return nil
	}
	current, err := moveOf(s, resp.Request)
	switch {
	case err != nil:
		return err
	case s.kind == kindName:
		acceptName(s.id, current, resp)
		return nil
	case current != "":
		return movedAway(s.id, current, false)
	case s.kind == kindRefs:
		dropValidators(resp.Header)
		return nil
	case s.kind != kindListing:
		return nil
	}
	ctx, self := context.Background(), (*url.URL)(nil)
	if resp.Request != nil {
		ctx, self = resp.Request.Context(), resp.Request.URL
	}
	resp.Body = &pageBody{id: s.id, rc: resp.Body, link: resp.Header.Values("Link"), self: self, m: readMeter(ctx)}
	resp.ContentLength = -1
	resp.Header.Del("Content-Length")
	return nil
}

// PrepareFill checks an upstream document before it is stored (R-HF-016): a model info must name its commit in sha (the commit itself
// for the model info at a commit), the refs their commits, a page of a listing must hold the members of R-HF-005 within its bounds.
func (remoteAdapter) PrepareFill(ctx context.Context, _ formats.RemoteContext, p formats.Path, _ string, body io.ReaderAt, size int64) (formats.Prepared, error) {
	s, ok := parseStored(p.Path)
	if !ok || s.kind == kindFile {
		return formats.Prepared{}, nil
	}
	if size > MaxDocumentBytes {
		return formats.Prepared{}, upstreamBroken("a document larger than 16 MiB")
	}
	m := readMeter(ctx)
	defer m.Release()
	if err := m.Add(size); err != nil {
		return formats.Prepared{}, err
	}
	doc := make([]byte, size)
	if _, err := body.ReadAt(doc, 0); err != nil && err != io.EOF {
		return formats.Prepared{}, err
	}
	switch s.kind {
	case kindModelInfo, kindRevisionInfo:
		commit, err := infoCommit(doc)
		if err == nil && s.commit != "" && commit != s.commit {
			err = upstreamBroken("the model info at the commit " + s.commit + " names the commit " + commit)
		}
		return formats.Prepared{Data: namedCommit{id: s.id, commit: commit}}, err
	case kindRefs:
		r, err := parseRefs(m, doc)
		return formats.Prepared{Data: namedRefs{id: s.id, refs: r}}, err
	case kindName:
		_, err := checkName(s.id, doc)
		return formats.Prepared{}, err
	}
	_, err := walkPage(doc, 0, func(Entry) error { return nil })
	return formats.Prepared{}, err
}

// OnFill keeps the engine's order of fetches: the format records nothing of a document in the fill.
func (remoteAdapter) OnFill(context.Context, formats.Tx, formats.FillEvent) (formats.FillDecision, error) {
	return formats.FillByFetchTime, nil
}

// Rewrite returns the stored document unchanged: no upstream document is served as it is, the handlers render each answer.
func (remoteAdapter) Rewrite(_ context.Context, _ formats.RemoteContext, _ formats.Path, doc []byte, _ formats.LinkBuilder) ([]byte, error) {
	return doc, nil
}

// BeforeArtifact is the gate of a file (R-HF-006, R-HF-007, R-HF-011): a stored file was verified when it was fetched and is served
// as it is, without a request to the upstream. For any other the commit's listing names it, its size within the remote's limit, and
// the SHA-256 of an LFS file is the digest the engine holds the download to; a file in git is verified by its git blob SHA-1 in the
// fill inspection (InspectFill). A path the listing lacks is 404 EntryNotFound.
func (remoteAdapter) BeforeArtifact(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path) (formats.Digests, error) {
	s, ok := parseStored(p.Path)
	if !ok || s.kind != kindFile {
		return formats.Digests{}, nil
	}
	if it, found, err := h.Remote().Cached(ctx, rq, p); err != nil {
		return formats.Digests{}, err
	} else if found {
		return formats.Digests{SHA256: it.Digests.SHA256}, nil
	}
	l, err := readListing(ctx, h, rq, s.id, s.commit)
	if err != nil {
		return formats.Digests{}, err
	}
	e, ok := l.Find(s.file)
	if !ok || !e.IsFile() {
		return formats.Digests{}, entryNotFound(s.commit, s.file)
	}
	if err := withinLimit(rq, e); err != nil {
		return formats.Digests{}, err
	}
	if e.LFS == nil {
		return formats.Digests{}, nil
	}
	sum, err := hex.DecodeString(e.LFS.OID)
	if err != nil { // cannot happen: checkEntry held it to 64 hexadecimal characters
		return formats.Digests{}, upstreamBroken("an lfs oid that is no SHA-256")
	}
	return formats.Digests{SHA256: sum}, nil
}

// withinLimit refuses a file its listing declares larger than the remote's artifact limit (R-HF-011): 502 upstream_item_too_large
// before a byte of it is fetched, at the HEAD and the GET alike.
func withinLimit(rq *formats.Request, e Entry) error {
	if rq == nil || rq.Repo == nil {
		return nil
	}
	st, ok := rq.Repo.Remote()
	if !ok || st.Limits.MaxArtifactBytes == nil || e.FileSize() <= *st.Limits.MaxArtifactBytes {
		return nil
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamItemTooLarge,
		"The file "+quote(e.Path)+" is larger than the artifact limit of "+rq.Repo.Name.String()+".",
		errs.WithBound(errs.BoundRepositoryArtifactBytes, *st.Limits.MaxArtifactBytes, e.FileSize()))
}

// ProbeContent is the probe's files (R-REPO-065): the files of the commit that the handler of the probe named, matched by
// downloadFiles for a model info, the file itself for a HEAD. The commit's model card, which withCard named, is no file of them: it is
// fetched here through u, and a failure of the card's own (the upstream fails it, its bytes do not match the listing) is dropped, so
// that the download stores the client's files and ends done without it (Q-HF-60). What ends the run for every file (a pre-emption, a
// wait, a rate limit, the replica's shutdown, an offline remote) ends it here too.
func (remoteAdapter) ProbeContent(ctx context.Context, u discover.Upstream, p formats.Probe) ([]discover.Item, error) {
	items := formats.ProbeFiles(p)
	card := FilePath(p.Name, p.Version, CardFile)
	i := slices.IndexFunc(items, func(it discover.Item) bool { return it.Path == card })
	if i < 0 {
		return items, nil
	}
	items = slices.Delete(items, i, i+1)
	if _, _, err := u.Artifact(ctx, card, MaxCardBytes); err != nil && !cardsOwnFailure(ctx, err) {
		return nil, err
	}
	return items, nil
}

// cardsOwnFailure reports whether the failure of a card's fetch is the card's alone: a failure of the upstream (502), a refusal (404,
// 403). An error the run's engine reads (a pre-emption, a wait, a rate limit) is no error of the codes, and the replica's shutdown and
// an offline remote refuse every file alike.
func cardsOwnFailure(ctx context.Context, err error) bool {
	if ctx.Err() != nil {
		return false
	}
	if _, limited := discover.AsRateLimited(err); limited {
		return false
	}
	e, ok := errs.As(err)
	if !ok || e.Code == errs.CodeShuttingDown || e.Code == errs.CodeNotCachedOffline {
		return false
	}
	return e.Kind == errs.UpstreamFailed || e.Kind == errs.NotFound || e.Kind == errs.Forbidden
}

// modelInfo is what the format reads of a model info.
type modelInfo struct {
	SHA string `json:"sha"`
	// LastModified is the time of the revision's commit, as the Hub writes it (RFC 3339); the screens' date of a commit (R-HF-014).
	LastModified string `json:"lastModified"`
}

// infoCommit reads the commit a model info names (R-HF-004): its sha, 40 hexadecimal characters; any other answer is refused with 502.
func infoCommit(doc []byte) (string, error) {
	var mi modelInfo
	if err := readInfo(doc, &mi); err != nil {
		return "", err
	}
	commit, ok := CommitOf(mi.SHA)
	if !ok {
		return "", upstreamBroken("a model info whose sha is no commit")
	}
	return commit, nil
}
