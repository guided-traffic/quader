package rpm

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a local or a virtual repository serves of a root's repodata/ on an endpoint with exposure rules (R-RPM-029, Q-RPM-93): each
// published generation cut to the packages the endpoint exposes (build.Expose), and a repomd.xml naming the cut of the current one,
// signed with the repository's key through the data port (ExposedStore), built at the request and kept in the replica's rendition
// cache. The keys are the published files' digests and the endpoint's exposure fingerprint, so a build, a change of the rules and a key
// change, which starts a build (R-RPM-007), each give new entries; nothing is stored, and no job runs. Each cut file is kept on its own,
// under its path, which names its digest: a file above the cache's bound for one entry (an eighth of cache.rendition_bytes) is cut again
// at each request, the others are not (H-4182).
//
// On an endpoint that does not fill (R-EP-019), a virtual repository's cut lists a remote member's package only where the member caches
// it at its member path with the SHA-256 the element names (Q-RPM-96), as no caller there can fill it: the cached files are one statement
// at a cut, and what the members cache of the root, one statement at a request of repomd.xml, is part of the keys, since a fill through
// another endpoint and a cleanup change it while the published generation stays.
//
//	repomd.xml, .asc     ─▶ the published repomd.xml ─▶ the cut of its three files ─▶ ExposedRepoMD ─▶ SignRepoMD   (key tree/<sha>)
//	<sha>-<type>.xml.zst ─▶ the cut file kept under its path                                                        (key file/<path>)
//	                     ─▶ else the cut of each generation the retention keeps, the newest first (R-RPM-012)       (key files/<shas>)

// exposedRenderVersion is the version of the entries the rendition cache keeps; a change of their encoding raises it.
const exposedRenderVersion = 1

// maxRepoMDBytes bounds the published repomd.xml an endpoint's generation reads: Quader writes a few kilobytes.
const maxRepoMDBytes = 1 << 20

// exposedTypes are the metadata files an endpoint's generation is cut from, in the order of repodata.Kind.
var exposedTypes = [3]repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other}

// serveExposed answers a root's repomd.xml, its signature or one of its metadata files on an endpoint with exposure rules, after the
// read check of the path (serveGenerated). A file of no generation the retention keeps, an attached document's included, is a 404.
func (f *Format) serveExposed(ctx context.Context, rq *formats.Request, w http.ResponseWriter, rp rpmPath) error {
	xs, ok := rq.Host.FormatData(ID).(ExposedStore)
	if !ok {
		return errs.E(errs.Internal, errs.CodeInternal, "The RPM data port has no part for an endpoint with exposure rules.")
	}
	x, err := newExposer(rq, xs, rp.root)
	if err != nil {
		return err
	}
	if rp.file == RepoMD || rp.file == RepoMDSig {
		tree, at, err := x.current(ctx)
		if err != nil {
			return err
		}
		b, _ := find(tree, DirRepodata+"/"+rp.file)
		return serveExposedFile(rq, w, rp.file, b, at)
	}
	if !hashedName(rp.file) {
		return errs.NotFoundBecause("an endpoint with exposure rules serves no " + rq.Path.Path)
	}
	if b, ok := x.rq.Host.Renditions().Get(x.key("file/" + DirRepodata + "/" + rp.file)); ok {
		return serveExposedFile(rq, w, rp.file, b, time.Time{})
	}
	b, ok, err := x.retained(ctx, DirRepodata+"/"+rp.file)
	if err != nil || !ok {
		return cmpErr(err, errs.NotFoundBecause("no generation the retention keeps names "+rq.Path.Path+" on this endpoint"))
	}
	return serveExposedFile(rq, w, rp.file, b, time.Time{})
}

// serveExposedFile writes a file of an endpoint's generation with the ETag of its SHA-256, and the revision as Last-Modified where
// known; repomd.xml and its signature are revalidated, a file named by its digest never changes (R-RPM-014).
func serveExposedFile(rq *formats.Request, w http.ResponseWriter, file string, body []byte, at time.Time) error {
	sum := sha256.Sum256(body)
	switch file {
	case RepoMD:
		return writeDoc(rq, w, sum, at, "", body, build.MediaRepoMD)
	case RepoMDSig:
		return writeDoc(rq, w, sum, at, "", body, build.MediaSignature)
	}
	return writeDoc(rq, cacheWriter{ResponseWriter: w, cache: cacheImmutable}, sum, at, "", body, build.MediaZstd)
}

// exposer builds the generations of one root on one endpoint.
type exposer struct {
	rq   *formats.Request
	xs   ExposedStore
	root string
	view formats.ExposureView
	// remotes are a virtual repository's active remote members by key, on an endpoint that does not fill (Q-RPM-96); nil where a
	// member's package is listed whether or not it is cached.
	remotes map[string]int64
	// state is what the remote members cache of the root, a suffix of the keys of the cut (observe); held is the files they cache by
	// member key, each path with its SHA-256, read at the first cut of the request.
	state string
	held  map[string]map[string]string
}

// newExposer is the exposer of a root on the request's endpoint.
func newExposer(rq *formats.Request, xs ExposedStore, root string) (*exposer, error) {
	x := &exposer{rq: rq, xs: xs, root: root, view: rq.Endpoint.Exposure}
	if rq.Repo.Class != formats.Virtual || rq.Endpoint.CacheFill {
		return x, nil
	}
	for _, m := range rq.Repo.Members() {
		if m.Class != formats.Remote || !memberActive(m.Disabled, string(m.Lifecycle)) {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		if x.remotes == nil {
			x.remotes = map[string]int64{}
		}
		x.remotes[m.Name.Key] = mrq.RepoRef().ID
	}
	return x, nil
}

// keep is the endpoint's view of a package of the root's primary: its name, and its version as the decision point decides it, the
// canonical <EVR> (R-RPM-004); and on an endpoint that does not fill, whether it can be downloaded there (holds).
func (x *exposer) keep(p repodata.PackageRow) bool {
	return x.view.Package(p.Name) && x.view.Version(p.Name, p.EVR.String()) && x.holds(p)
}

// holds reports whether a package element of a virtual repository's primary names a file a caller can download on an endpoint that does
// not fill (Q-RPM-96): one of a local member always, one of a remote member only when the member caches the file at its member path, with
// the SHA-256 the element names where its checksum is one. dnf refuses a file of another checksum, so such a file is no download.
func (x *exposer) holds(p repodata.PackageRow) bool {
	if len(x.remotes) == 0 {
		return true
	}
	rp, ok := parsePath(build.Under(x.root, p.Location))
	if !ok || rp.kind != kindMember {
		return true
	}
	files, remote := x.held[rp.member]
	if !remote {
		return true
	}
	sum, cached := files[rp.rest]
	return cached && (p.ChecksumType != "sha256" || strings.EqualFold(sum, p.Checksum))
}

// observe reads what the remote members cache of the root, once a request needs a cut: a hash of it is the keys' suffix.
func (x *exposer) observe(ctx context.Context) error {
	if len(x.remotes) == 0 || x.state != "" {
		return nil
	}
	st, err := x.xs.CacheState(ctx, x.memberIDs(), x.root)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(st))
	x.state = "/cached-" + hex.EncodeToString(sum[:8])
	return nil
}

// readHeld reads the files the remote members cache of the root, before the first cut of the request.
func (x *exposer) readHeld(ctx context.Context) error {
	if len(x.remotes) == 0 || x.held != nil {
		return nil
	}
	byID, err := x.xs.CachedPackages(ctx, x.memberIDs(), x.root)
	if err != nil {
		return err
	}
	x.held = make(map[string]map[string]string, len(x.remotes))
	for key, id := range x.remotes {
		x.held[key] = byID[id]
	}
	return nil
}

// memberIDs are the remote members' ids, in order.
func (x *exposer) memberIDs() []int64 {
	ids := make([]int64, 0, len(x.remotes))
	for _, id := range x.remotes {
		ids = append(ids, id)
	}
	slices.Sort(ids)
	return ids
}

// key is the rendition cache's key of an entry of the endpoint.
func (x *exposer) key(variant string) formats.RenditionKey {
	return formats.RenditionKey{
		Repo: x.rq.RepoRef(), Package: x.root, Variant: variant, Endpoint: x.rq.Endpoint.Name, Exposure: x.rq.Endpoint.ExposureFingerprint,
		RenderVersion: exposedRenderVersion,
	}
}

// current is the endpoint's repomd.xml and its signature for the root's published generation, and its revision. A root no build has
// published answers 404, as on an endpoint without rules.
func (x *exposer) current(ctx context.Context) ([]build.File, time.Time, error) {
	if err := x.observe(ctx); err != nil {
		return nil, time.Time{}, err
	}
	repo := x.rq.RepoRef()
	it, found, err := x.rq.Host.Items().Stat(ctx, repo, formats.Path{Path: build.Under(x.root, build.RepoMD)})
	if err != nil {
		return nil, time.Time{}, err
	}
	if !found || it.Folder || len(it.Digests.SHA256) == 0 {
		return nil, time.Time{}, errs.NotFoundBecause("no build has published " + x.rq.Path.Path)
	}
	key := x.key("tree/" + hex.EncodeToString(it.Digests.SHA256) + x.state)
	if b, ok := x.rq.Host.Renditions().Get(key); ok {
		var t exposedTree
		if json.Unmarshal(b, &t) == nil && len(t.RepoMD) > 0 && len(t.Sig) > 0 {
			files, at := t.files()
			return files, at, nil
		}
	}
	published, err := x.read(ctx, it, maxRepoMDBytes)
	if err != nil {
		return nil, time.Time{}, err
	}
	md, err := repodata.ReadRepoMD(published, untrusted.Limits{})
	if err != nil {
		return nil, time.Time{}, err
	}
	rev, err := strconv.ParseInt(md.Revision, 10, 64)
	if err != nil {
		return nil, time.Time{}, errors.New("rpm: a published repomd.xml has no revision of seconds")
	}
	at := time.Unix(rev, 0).UTC()
	var gen [3]string
	sums := map[string]string{}
	for i, k := range exposedTypes {
		d, ok := md.Find(k.Type())
		if !ok {
			return nil, time.Time{}, errors.New("rpm: a published repomd.xml names no " + k.Type())
		}
		gen[i], sums[d.Location] = d.Location, d.Checksum
	}
	files, err := x.cut(ctx, gen, sums)
	if err != nil {
		return nil, time.Time{}, err
	}
	repomd, err := build.ExposedRepoMD(files, at)
	if err != nil {
		return nil, time.Time{}, err
	}
	sig, err := x.xs.SignRepoMD(ctx, repo.ID, repomd, at)
	if err != nil {
		return nil, time.Time{}, err
	}
	t := exposedTree{At: at.Unix(), RepoMD: repomd, Sig: sig}
	if b, err := json.Marshal(t); err == nil {
		x.rq.Host.Renditions().Put(key, b)
	}
	served, _ := t.files()
	return served, at, nil
}

// retained finds a metadata file in the endpoint's cut of a generation the retention keeps, the newest first: the current one, and an
// older one for a client that read the endpoint's repomd.xml before the last build.
func (x *exposer) retained(ctx context.Context, path string) ([]byte, bool, error) {
	if err := x.observe(ctx); err != nil {
		return nil, false, err
	}
	gens, err := x.xs.Generations(ctx, x.rq.RepoRef().ID, x.root)
	if err != nil {
		return nil, false, err
	}
	for _, g := range gens {
		var gen [3]string
		for p := range g {
			for i, k := range exposedTypes {
				if strings.HasSuffix(p, "-"+k.Type()+".xml.zst") {
					gen[i] = p
				}
			}
		}
		if gen[0] == "" || gen[1] == "" || gen[2] == "" {
			continue
		}
		files, err := x.cut(ctx, gen, g)
		if err != nil {
			return nil, false, err
		}
		if b, ok := find(files, path); ok {
			return b, true, nil
		}
	}
	return nil, false, nil
}

// cut is the endpoint's cut of a generation's three files, named by their paths below the root and their digests. The cache keeps each
// cut file under its path and the paths under the generation's digests; a file the cache does not hold cuts the generation again.
func (x *exposer) cut(ctx context.Context, gen [3]string, sums map[string]string) ([]build.File, error) {
	rc := x.rq.Host.Renditions()
	key := x.key("files/" + sums[gen[0]] + "/" + sums[gen[1]] + "/" + sums[gen[2]] + x.state)
	if b, ok := rc.Get(key); ok {
		if files, ok := x.cached(strings.Split(string(b), "\n")); ok {
			return files, nil
		}
	}
	if err := x.readHeld(ctx); err != nil {
		return nil, err
	}
	files, err := build.Expose(x.source(ctx, gen), x.keep)
	if err != nil {
		return nil, err
	}
	paths := make([]string, len(files))
	for i, f := range files {
		rc.Put(x.key("file/"+f.Path), f.Body)
		paths[i] = f.Path
	}
	rc.Put(key, []byte(strings.Join(paths, "\n")))
	return files, nil
}

// cached is the cut files of the paths from the rendition cache; ok is false when it holds one of them no more.
func (x *exposer) cached(paths []string) ([]build.File, bool) {
	out := make([]build.File, 0, len(paths))
	for _, p := range paths {
		b, ok := x.rq.Host.Renditions().Get(x.key("file/" + p))
		if !ok {
			return nil, false
		}
		out = append(out, build.File{Path: p, Body: b})
	}
	return out, true
}

// source opens the published files of a generation by their locations below the root.
func (x *exposer) source(ctx context.Context, locations [3]string) build.Source {
	return func(k repodata.Kind) (io.ReadCloser, string, error) {
		loc := locations[k]
		it, found, err := x.rq.Host.Items().Stat(ctx, x.rq.RepoRef(), formats.Path{Path: build.Under(x.root, loc)})
		if err != nil {
			return nil, "", err
		}
		if !found || it.Folder {
			return nil, "", errors.New("rpm: the published " + build.Under(x.root, loc) + " is gone")
		}
		r, err := x.rq.Host.Items().Open(ctx, it)
		return r, loc, err
	}
}

// read reads a stored item of at most max bytes.
func (x *exposer) read(ctx context.Context, it formats.Item, max int64) ([]byte, error) {
	r, err := x.rq.Host.Items().Open(ctx, it)
	if err != nil {
		return nil, err
	}
	defer r.Close()
	b, err := io.ReadAll(io.LimitReader(r, max+1))
	if err == nil && int64(len(b)) > max {
		err = errors.New("rpm: a published repomd.xml is larger than 1 MiB")
	}
	return b, err
}

func find(files []build.File, path string) ([]byte, bool) {
	for _, f := range files {
		if f.Path == path {
			return f.Body, true
		}
	}
	return nil, false
}

// exposedTree is the rendition cache's entry of an endpoint's repomd.xml, its signature and their revision.
type exposedTree struct {
	At     int64  `json:"at"`
	RepoMD []byte `json:"repomd"`
	Sig    []byte `json:"sig"`
}

// files is the entry as the files served.
func (t exposedTree) files() ([]build.File, time.Time) {
	return []build.File{
		{Path: build.RepoMD, Body: t.RepoMD, Media: build.MediaRepoMD}, {Path: build.RepoMDSig, Body: t.Sig, Media: build.MediaSignature},
	}, time.Unix(t.At, 0).UTC()
}
