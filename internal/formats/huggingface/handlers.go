package huggingface

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The handlers of the routes (R-HF-003 to R-HF-006, R-HF-009). Every one of them asks for read on the model it names, resolves the
// revision to a commit through the stored model info (R-HF-004), applies the remote's delivery rules to the model and the commit
// (R-CUR-003) and renders its answer itself, a remote's request by a former name with a redirect to the current one (moved.go): no upstream document and no upstream header reaches a client as it came (R-HF-008). A
// dataset's twin runs the same handler with the package datasets/{id} (R-HF-042), from which every path helper reads the type.

// readImmutable reads a document a commit addresses (Q-HF-5): from the cache whatever its period says when it is stored, else through
// the engine, which fetches and stores it. A cache view reads the cache alone.
func readImmutable(ctx context.Context, h formats.Host, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if !rq.CacheView {
		cv := *rq
		cv.CacheView = true
		doc, err := h.Remote().Metadata(ctx, &cv, p, variant)
		switch {
		case err == nil && !doc.Status.Negative:
			return doc, nil
		case err != nil && errs.KindOf(err) != errs.NotFound:
			return nil, err
		}
	}
	return h.Remote().Metadata(ctx, rq, p, variant)
}

// documentBytes reads a document's bytes, which other requests share: a caller reads them and never writes to them. A negative entry, or an
// upstream that does not have the document, is ok false.
func documentBytes(ctx context.Context, doc *formats.RemoteDocument, err error) ([]byte, bool, error) {
	switch {
	case errs.KindOf(err) == errs.NotFound:
		return nil, false, nil
	case err != nil:
		return nil, false, err
	case doc.Status.Negative:
		return nil, false, nil
	}
	b, err := doc.Bytes(ctx)
	if err != nil {
		return nil, false, err
	}
	return b, true, nil
}

// revisionInfo is a revision resolved to a commit with the model info that named it.
type revisionInfo struct {
	commit string
	info   []byte
}

// defaultRevision is the revision a request without one names: huggingface_hub's DEFAULT_REVISION, which hf_hub_download and
// snapshot_download send when the caller names none.
const defaultRevision = "main"

// resolveRevision reads the model info of a revision and takes its sha as the commit (R-HF-004): a branch's or tag's within the
// metadata period, a commit's from the cache once stored. A request without a revision reads the stored model info of main, the
// document a resolve/main and a snapshot read as well, so that one document decides which commit the default branch names: the Hub's
// api/models/{id} is a document of its own, fetched at another time, and would name the commit before a push while revision/main
// names the one after. A model the upstream does not have is 404 RepoNotFound, a revision it does not have 404 RevisionNotFound.
func resolveRevision(ctx context.Context, h formats.Host, rq *formats.Request, id, rev string) (revisionInfo, error) {
	var (
		doc *formats.RemoteDocument
		err error
	)
	commit, isCommit := CommitOf(rev)
	switch {
	case rev == "":
		doc, err = h.Remote().Metadata(ctx, rq, formats.Path{Path: RevisionInfoPath(id, defaultRevision)}, "")
	case isCommit:
		doc, err = readImmutable(ctx, h, rq, formats.Path{Path: RevisionInfoPath(id, commit)}, "")
	default:
		doc, err = h.Remote().Metadata(ctx, rq, formats.Path{Path: RevisionInfoPath(id, rev)}, "")
	}
	info, found, err := documentBytes(ctx, doc, err)
	switch {
	case err != nil:
		return revisionInfo{}, err
	case !found && rev == "":
		return revisionInfo{}, repoNotFound(id)
	case !found:
		return revisionInfo{}, missingRevision(ctx, h, rq, id, rev)
	}
	got, err := infoCommit(info)
	if err != nil {
		return revisionInfo{}, err
	}
	return revisionInfo{commit: got, info: info}, nil
}

// missingRevision is the answer to a revision the upstream does not have (R-HF-010): 404 RevisionNotFound when the model exists, 404
// RepoNotFound when the upstream does not have the model either, and the refusal of a former name (moved.go). The upstream's 404 of a revision reaches the format as a missing
// document whatever its X-Error-Code said, so the model info of the default branch tells the two apart; huggingface_hub asks every model
// by a revision (revision/main, resolve/main) and would otherwise report an unknown model as an unknown revision.
func missingRevision(ctx context.Context, h formats.Host, rq *formats.Request, id, rev string) error {
	doc, err := h.Remote().Metadata(ctx, rq, formats.Path{Path: InfoPath(id)}, "")
	_, found, err := documentBytes(ctx, doc, err)
	switch {
	case err == nil && !found:
		return repoNotFound(id)
	case moveIn(err) != nil:
		return err // the revision is asked of the current name
	}
	return revisionNotFound(id, rev)
}

// readListing reads the listing of a commit (R-HF-005): from the replica's cache of listings, else every stored page in order, each
// fetched where it is not stored, merged within the bounds of R-HF-016. A commit the upstream does not have is 404 RevisionNotFound, and
// RepoNotFound when the upstream does not have the model either (missingRevision): a model the caller may not read answers RepoNotFound
// whatever the request names, so a model that does not exist must answer it too (R-AUTHZ-016).
func readListing(ctx context.Context, h formats.Host, rq *formats.Request, id, commit string) (*Listing, error) {
	key := listingKey(rq.Repo.ID, id, commit)
	port := h.FormatData(ID)
	if l, ok := cachedListing(port, key); ok {
		return l, nil
	}
	m := readMeter(ctx) // of the listing while its pages are read; then the cache's budget counts it
	defer m.Release()
	b := newListingBuilder(commit)
	cursor := ""
	for {
		doc, err := readImmutable(ctx, h, rq, formats.Path{Path: ListingPath(id, commit)}, pageVariant(cursor))
		page, found, err := documentBytes(ctx, doc, err)
		switch {
		case err != nil:
			return nil, err
		case !found:
			return nil, missingRevision(ctx, h, rq, id, commit)
		}
		if cursor, err = b.add(m, page); err != nil {
			return nil, err
		}
		if cursor == "" {
			break
		}
	}
	cacheListing(port, key, b.l)
	return b.l, nil
}

// authorize asks for read on the model (R-AUTHZ-005) and applies the delivery rules to the model, and to the commit once it is known.
func authorize(ctx context.Context, rq *formats.Request, id, commit, path string, kind rules.RefusalKind) error {
	if err := rq.Host.Authorize(ctx, rq, formats.Target{Package: id, Version: commit, Path: path, Actions: readAction()}); err != nil {
		return err
	}
	return formats.Undelivered(rq, id, commit, kind)
}

// modelInfo is GET and HEAD of api/models/{id} and api/models/{id}/revision/{rev} (R-HF-004), and of a dataset's twins: the info as the
// upstream wrote it, every xetHash member removed, its sha the commit the revision resolved to. It is a probe (R-HF-012, R-HF-044): of a
// model's commit the files downloadFiles names may be downloaded ahead, of a dataset's the card alone.
func (f Format) modelInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id, rev := rq.Params.Get(paramModel), rq.Params.Get(paramRev)
	docPath := InfoPath(id)
	if rev != "" {
		docPath = RevisionInfoPath(id, rev)
	}
	if err := authorize(ctx, rq, id, "", docPath, rules.KindDocument); err != nil {
		return err
	}
	if isLocal(rq) {
		return localModel(ctx, rq, w, id, rev)
	}
	if err := storedName(ctx, rq, id, rev, rules.KindDocument); err != nil {
		return err
	}
	ri, err := resolveRevision(ctx, rq.Host, rq, id, rev)
	if err != nil {
		return err
	}
	if err := formats.Undelivered(rq, id, ri.commit, rules.KindDocument); err != nil {
		return err
	}
	m := readMeter(ctx)
	defer m.Release()
	body, err := withoutXet(m, ri.info)
	if err != nil {
		return err
	}
	if err := writeDocument(rq, w, body, ri.commit); err != nil {
		return err
	}
	f.probeModel(ctx, rq, id, ri.commit)
	return nil
}

// probeModel hands the host the probe of a model's or a dataset's info (R-HF-012, R-HF-044): commitProbe's files, read from the
// commit's listing; the host decides whether it starts a download. It fails nothing: the answer is out.
func (f Format) probeModel(ctx context.Context, rq *formats.Request, id, commit string) {
	l, err := readListing(ctx, rq.Host, rq, id, commit)
	if err != nil {
		return
	}
	if p, ok := commitProbe(l, id, settingsOf(formatSettingsOf(rq))); ok {
		rq.Host.Remote().Probed(ctx, rq, p)
	}
}

// commitProbe is the probe of a commit: of a model, the files of its listing that downloadFiles names and the commit's model card
// (Q-HF-47), at most ProbeFilesListed, none when downloadFiles names no file; of a dataset, the card alone, none without one (R-HF-044,
// Q-HF-141): a dataset runs to terabytes, and its clients send a HEAD before each file they read, which probes that file.
func commitProbe(l *Listing, id string, s settings) (formats.Probe, bool) {
	p := formats.Probe{Name: id, Version: l.Commit}
	if nameOf(id).typ == typeDataset {
		p = withCard(p, l, id)
		return p, len(p.Files) > 0
	}
	m := newFileMatcher(s.DownloadFiles)
	for _, e := range l.Entries {
		if e.IsFile() && m.Match(e.Path) && len(p.Files) < formats.ProbeFilesListed {
			p.Files = append(p.Files, formats.Path{Path: FilePath(id, l.Commit, e.Path)})
		}
	}
	if len(p.Files) == 0 {
		return p, false
	}
	return withCard(p, l, id), true
}

// formatSettingsOf is the repository's huggingface member.
func formatSettingsOf(rq *formats.Request) json.RawMessage {
	if rq == nil || rq.Repo == nil {
		return nil
	}
	var doc struct {
		HF json.RawMessage `json:"huggingface"`
	}
	if json.Unmarshal(rq.Repo.Config, &doc) != nil {
		return nil
	}
	return doc.HF
}

// refs is GET api/models/{id}/refs (R-HF-004): the upstream's refs, the branches and tags whose commits the delivery rules do not
// deliver left out; the targets are not rewritten.
func (f Format) refs(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id := rq.Params.Get(paramModel)
	if err := authorize(ctx, rq, id, "", RefsPath(id), rules.KindDocument); err != nil {
		return err
	}
	if isLocal(rq) {
		return localRefs(ctx, rq, w, id)
	}
	if err := storedName(ctx, rq, id, "", rules.KindDocument); err != nil {
		return err
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: RefsPath(id)}, "")
	raw, found, err := documentBytes(ctx, doc, err)
	switch {
	case err != nil:
		return err
	case !found:
		return repoNotFound(id)
	}
	m := readMeter(ctx)
	defer m.Release()
	r, err := parseRefs(m, raw)
	if err != nil {
		return err
	}
	if view := formats.DocumentView(rq); view != nil {
		keep := func(in []refEntry) []refEntry {
			out := []refEntry{}
			for _, e := range in {
				if c, _ := CommitOf(e.TargetCommit); view.Version(id, c) {
					out = append(out, e)
				}
			}
			return out
		}
		r.Branches, r.Tags, r.Converts = keep(r.Branches), keep(r.Tags), keep(r.Converts)
	}
	if r.Branches == nil {
		r.Branches = []refEntry{}
	}
	if r.Tags == nil {
		r.Tags = []refEntry{}
	}
	if r.Converts == nil {
		r.Converts = []refEntry{}
	}
	body, err := json.Marshal(r)
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: refs do not encode", errs.WithCause(err))
	}
	return writeDocument(rq, w, body, "")
}

// commitOf resolves the revision of a request and checks the commit against the delivery rules.
func commitOf(ctx context.Context, rq *formats.Request, id, rev string) (string, error) {
	commit, ok := CommitOf(rev)
	if !ok {
		ri, err := resolveRevision(ctx, rq.Host, rq, id, rev)
		if err != nil {
			return "", err
		}
		commit = ri.commit
	}
	return commit, formats.Undelivered(rq, id, commit, rules.KindDocument)
}

// listingOf resolves the revision of a request to its commit and reads the commit's listing: a local repository's from its rows, a
// remote's from its stored pages.
func listingOf(ctx context.Context, rq *formats.Request, id, rev string) (*Listing, error) {
	if isLocal(rq) {
		return localListingOf(ctx, rq, id, rev)
	}
	if err := storedName(ctx, rq, id, rev, rules.KindDocument); err != nil {
		return nil, err
	}
	commit, err := commitOf(ctx, rq, id, rev)
	if err != nil {
		return nil, err
	}
	return readListing(ctx, rq.Host, rq, id, commit)
}

// tree is GET api/models/{id}/tree/{rev}[/{path}] (R-HF-005): the entries of the commit's listing below path, all of them with
// recursive=true, else the direct children, in one page without Link while they fit one, else in pages by cursor (tree_pages.go); expand
// and limit change nothing.
func (f Format) tree(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id, rev, sub := rq.Params.Get(paramModel), rq.Params.Get(paramRev), rq.Params.Get(paramFile)
	if err := authorize(ctx, rq, id, "", InfoPath(id), rules.KindDocument); err != nil {
		return err
	}
	l, err := listingOf(ctx, rq, id, rev)
	if err != nil {
		return err
	}
	commit, query := l.Commit, rq.URL.Query()
	recursive, _ := strconv.ParseBool(query.Get("recursive"))
	page, err := newTreePage(query)
	if err != nil {
		return err
	}
	m := readMeter(ctx)
	defer m.Release()
	found, err := l.Tree(m, sub, recursive, func(e Entry) error { return page.keep(m, e) })
	switch {
	case errors.Is(err, errPageFull):
		w.Header().Set("Link", nextTreePage(rq, id, commit, sub, recursive, page.seen))
	case err != nil:
		return err
	case !found:
		return entryNotFound(commit, sub)
	case page.skip > 0 && page.seen <= page.skip:
		return errCursor()
	}
	return writeDocument(rq, w, append(page.body, ']'), commit)
}

// maxPathsInfoForm bounds the body of a paths-info form.
const maxPathsInfoForm = 1 << 20

// MaxPathsInfoPaths bounds the paths of one paths-info form (R-HF-016).
const MaxPathsInfoPaths = 1000

// pathsInfo is POST api/models/{id}/paths-info/{rev} (R-HF-005): the entries of the paths the form names, from the stored listing; a
// path the listing lacks is left out. No POST reaches the upstream.
func (f Format) pathsInfo(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id, rev := rq.Params.Get(paramModel), rq.Params.Get(paramRev)
	if err := authorize(ctx, rq, id, "", InfoPath(id), rules.KindDocument); err != nil {
		return err
	}
	paths, err := formPaths(rq)
	if err != nil {
		return err
	}
	l, err := listingOf(ctx, rq, id, rev)
	if err != nil {
		return err
	}
	m := readMeter(ctx)
	defer m.Release()
	body := []byte{'['}
	if err := l.PathsInfo(m, paths, func(e Entry) (err error) {
		body, err = appendEntry(m, body, e)
		return err
	}); err != nil {
		return err
	}
	return writeDocument(rq, w, append(body, ']'), l.Commit)
}

// formPaths reads the paths of a paths-info form: form-encoded (paths=a&paths=b) or a JSON object {"paths": [...]}.
func formPaths(rq *formats.Request) ([]string, error) {
	var body []byte
	if rq.Body != nil {
		b, err := io.ReadAll(io.LimitReader(rq.Body, maxPathsInfoForm+1))
		if err != nil {
			return nil, err
		}
		if len(b) > maxPathsInfoForm {
			return nil, errs.E(errs.TooLarge, errs.CodeTooLarge, "The form of paths-info is larger than 1 MiB.")
		}
		body = b
	}
	var paths []string
	if strings.HasPrefix(strings.TrimSpace(rq.Header.Get("Content-Type")), "application/json") {
		var doc struct {
			Paths []string `json:"paths"`
		}
		if err := json.Unmarshal(body, &doc); err != nil {
			return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The body of paths-info is no JSON object with paths.")
		}
		paths = doc.Paths
	} else {
		v, err := url.ParseQuery(string(body))
		if err != nil {
			return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The form of paths-info does not parse.")
		}
		paths = v["paths"]
	}
	if len(paths) > MaxPathsInfoPaths {
		return nil, errs.E(errs.Invalid, errs.CodeInvalid, "The form of paths-info names more than 1000 paths.")
	}
	return paths, nil
}

// file is GET and HEAD of {id}/resolve/{rev}/{path} (R-HF-006). A HEAD is answered from the commit's listing without a request for the
// file (Q-HF-7) and is a probe of the file and the commit's card (R-HF-012); a GET serves the stored file or fetches it by its commit.
func (f Format) file(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	id, rev, file := rq.Params.Get(paramModel), rq.Params.Get(paramRev), rq.Params.Get(paramFile)
	if err := authorize(ctx, rq, id, "", InfoPath(id), rules.KindArtifact); err != nil {
		return err
	}
	if isLocal(rq) {
		return f.localFile(ctx, rq, w, id, rev, file)
	}
	if err := storedName(ctx, rq, id, rev, rules.KindArtifact); err != nil {
		return err
	}
	commit, ok := CommitOf(rev)
	if !ok {
		ri, err := resolveRevision(ctx, rq.Host, rq, id, rev)
		if err != nil {
			return err
		}
		commit = ri.commit
	}
	stored := FilePath(id, commit, file)
	if err := authorize(ctx, rq, id, commit, stored, rules.KindArtifact); err != nil {
		if errs.KindOf(err) == errs.NotFound {
			// A file the caller may not read in a model it may read answers what a file the commit lacks answers (R-AUTHZ-016).
			return missingFile(ctx, rq, id, commit, file)
		}
		return err
	}
	if rq.Method == http.MethodHead {
		return f.headFile(ctx, rq, w, id, commit, file)
	}
	cw := &commitWriter{ResponseWriter: w, commit: commit, entry: f.remoteEntryHeaders(ctx, rq, id, commit, file)}
	err := rq.Host.Remote().Artifact(ctx, rq, formats.Path{Path: stored}, formats.Digests{}, cw)
	if errs.KindOf(err) == errs.NotFound {
		return missingFile(ctx, rq, id, commit, file)
	}
	return err
}

// missingFile is the 404 of a file a request names and the remote cannot serve, read from the commit's listing as a HEAD reads it:
// RepoNotFound for a model the upstream does not have, RevisionNotFound for a commit it does not have, else EntryNotFound with the
// commit. A file the caller may not read, a file the upstream lacks and a file of a model that does not exist answer alike, by GET
// and by HEAD (R-AUTHZ-016); the listing is read only for such a 404.
func missingFile(ctx context.Context, rq *formats.Request, id, commit, file string) error {
	if _, err := readListing(ctx, rq.Host, rq, id, commit); err != nil {
		return err
	}
	return entryNotFound(commit, file)
}

// commitWriter puts the commit in X-Repo-Commit when the status line of a file's answer goes out below 400: a 404 carries it only as
// EntryNotFound does, so a request for a model that does not exist is not told a commit the hidden model's 404 would not tell. A 200
// carries the file's X-Linked-Etag, X-Linked-Size and Xet signals as its HEAD does (R-HF-033, Q-HF-132), so that a cache that keeps the
// answer answers the HEAD with them.
type commitWriter struct {
	http.ResponseWriter
	commit string
	// entry adds the headers of the file's listing entry to the header of a 200; nil adds none.
	entry func(http.Header)
	wrote bool
}

func (w *commitWriter) WriteHeader(code int) {
	if !w.wrote {
		w.wrote = true
		if code < http.StatusBadRequest {
			w.Header().Set(headerRepoCommit, w.commit)
		}
		if code == http.StatusOK && w.entry != nil {
			w.entry(w.Header())
		}
	}
	w.ResponseWriter.WriteHeader(code)
}

func (w *commitWriter) Write(p []byte) (int, error) {
	if !w.wrote {
		w.WriteHeader(http.StatusOK)
	}
	return w.ResponseWriter.Write(p)
}

func (w *commitWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }

// headFile answers a HEAD of a file from the commit's listing (R-HF-006): the commit, the identity in ETag and X-Linked-Etag, the size
// in Content-Length and X-Linked-Size, no Location, and the Xet signals only above the threshold (R-HF-033).
func (f Format) headFile(ctx context.Context, rq *formats.Request, w http.ResponseWriter, id, commit, file string) error {
	l, err := readListing(ctx, rq.Host, rq, id, commit)
	if err != nil {
		return err
	}
	e, ok := l.Find(file)
	if !ok || !e.IsFile() {
		return entryNotFound(commit, file)
	}
	if err := withinLimit(rq, e); err != nil {
		return err
	}
	f.writeFileHeaders(rq, w, id, commit, e)
	w.WriteHeader(http.StatusOK)
	p := formats.Probe{Name: id, Version: commit, Files: []formats.Path{{Path: FilePath(id, commit, file)}}}
	rq.Host.Remote().Probed(ctx, rq, withCard(p, l, id))
	return nil
}

// writeFileHeaders sets the headers of a file's HEAD from its listing entry (R-HF-006): the commit, the identity in ETag and
// X-Linked-Etag, the size in Content-Length and X-Linked-Size, and X-Xet-Hash with the Link to the Xet token of a file above the threshold
// (R-HF-033).
func (f Format) writeFileHeaders(rq *formats.Request, w http.ResponseWriter, id, commit string, e Entry) {
	h := w.Header()
	h.Set(headerRepoCommit, commit)
	h.Set("ETag", `"`+e.ETag()+`"`)
	h.Set("Content-Length", strconv.FormatInt(e.FileSize(), 10))
	h.Set("Accept-Ranges", "bytes")
	h.Set("Content-Type", "application/octet-stream")
	f.writeEntryHeaders(rq, h, id, commit, e)
}

// writeEntryHeaders adds what a file's listing entry says of it to a HEAD and to a GET's 200 alike (Q-HF-132): the identity in
// X-Linked-Etag, the size in X-Linked-Size, which huggingface_hub reads for its cache key and size, and the Xet signals above the
// threshold (R-HF-033).
func (f Format) writeEntryHeaders(rq *formats.Request, h http.Header, id, commit string, e Entry) {
	h.Set("X-Linked-Etag", `"`+e.ETag()+`"`)
	h.Set("X-Linked-Size", strconv.FormatInt(e.FileSize(), 10))
	f.writeXetSignals(rq, h, id, commit, e)
}

// whoami is GET api/whoami-v2 (R-HF-009): the caller's name, so that hf auth login --token accepts a Quader token; 401 for an anonymous
// caller. It is the caller's own answer: no validator, and nothing between the client and Quader stores it.
func (f Format) whoami(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	name := rq.Subject.Name
	if rq.Subject.Anonymous || name == "" {
		return errs.E(errs.Unauthenticated, errs.CodeUnauthenticated, "Sign in with a Quader token in HF_TOKEN.")
	}
	body, err := json.Marshal(map[string]string{"type": "user", "name": name})
	if err != nil {
		return errs.E(errs.Internal, errs.CodeInternal, "huggingface: whoami does not encode", errs.WithCause(err))
	}
	h := w.Header()
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-store")
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err = w.Write(body)
	return err
}

// writeDocument writes a document the format rendered: JSON, its ETag the SHA-256 of the bytes, answered 304 to a client that holds
// it, with X-Repo-Commit where a commit stands behind it.
func writeDocument(rq *formats.Request, w http.ResponseWriter, body []byte, commit string) error {
	sum := sha256.Sum256(body)
	etag := `"` + hex.EncodeToString(sum[:]) + `"`
	h := w.Header()
	h.Set("ETag", etag)
	h.Set("Content-Type", "application/json")
	h.Set("Cache-Control", "no-cache")
	if commit != "" {
		h.Set(headerRepoCommit, commit)
	}
	if ifNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, _ = w.Write(body)
	}
	return nil
}

// ifNoneMatch reports whether a client's If-None-Match names the ETag (weak comparison) or is "*".
func ifNoneMatch(header, etag string) bool {
	if header == "" {
		return false
	}
	for c := range strings.SplitSeq(header, ",") {
		c = strings.TrimSpace(c)
		if c == "*" || strings.TrimPrefix(c, "W/") == etag {
			return true
		}
	}
	return false
}
