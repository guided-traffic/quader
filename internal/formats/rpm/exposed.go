package rpm

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"maps"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/indexhold"
	"github.com/guided-traffic/quader/internal/formats/rpm/build"
	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// What a local or a virtual repository serves of a root's repodata/ cut to what a caller can be shown (R-RPM-029): each published
// generation cut by build.Expose, and a repomd.xml naming the cut of the current one, signed with the repository's key through the data
// port (ExposedStore), built at the request and kept in the replica's rendition cache. Two things cut:
//
//   - an endpoint with exposure rules, to the packages it exposes, without the attached documents (Q-RPM-93);
//   - a virtual repository's remote members the caller may not fill, to the packages they cache at their member paths with the SHA-256
//     the element names (Q-RPM-96, Q-RPM-98): on an endpoint that does not fill (R-EP-019) every remote member, on one that fills those
//     whose remote.cacheFillAction the caller does not hold (R-AUTHZ-008). Without rules the attached documents pass through. A caller
//     who may fill every remote member of an endpoint without rules reads the published generation: no cut, no statement.
//
// The keys are the published files' digests, the endpoint and its exposure fingerprint, and the members not filled, decided once per root on
// the path of its repomd.xml (Q-RPM-98), with what they cache of the root, observed once per period (Q-RPM-99): a build, a change of the
// rules or of the caller's fill right, and a key change, which starts a build (R-RPM-007), each give new entries; nothing is stored, and no
// job runs. Each entry is rendered once while in flight (formats.RenditionCache.Load, Q-ARCH-1360); each cut file is kept on its own, under
// its path, which names its digest, and the members not filled, without what they cache (fileKey), and one above the cache's bound for one
// entry (an eighth of cache.rendition_bytes) is cut again at the next request of it. At most maxCuts cuts run at once on a replica; a
// further one waits for its turn (Q-RPM-35381).
//
//	repomd.xml, .asc     ─▶ the published repomd.xml ─▶ the cut of its three files ─▶ ExposedRepoMD ─▶ SignRepoMD   (key tree/<sha>[/cached-<members, state>])
//	<sha>-<type>.xml.zst ─▶ the cut file kept under its path                                                        (key file/<path>[/without-<members>])
//	                     ─▶ else the cut of each generation the retention keeps, the newest first (R-RPM-012)       (key files/<shas>[/cached-…])
//	what is cached       ─▶ CacheState of the members not filled, once per period                                   (key cache-state/<ids>/<period>)

// exposedRenderVersion is the version of the entries the rendition cache keeps; a change of their encoding raises it.
const exposedRenderVersion = 2

// maxCuts bounds the cuts one replica runs at once (Q-RPM-35381): one of a root of 26,820 packages leaves up to 108 MiB of its heap live,
// and three of them take half of what the heap gate leaves the role packages beside its full caches (R-ARCH-005).
const maxCuts = 3

// maxRepoMDBytes bounds the published repomd.xml an endpoint's generation reads: Quader writes a few kilobytes.
const maxRepoMDBytes = 1 << 20

// exposedTypes are the metadata files an endpoint's generation is cut from, in the order of repodata.Kind.
var exposedTypes = [3]repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other}

// exposedNow is the clock of the period of the members' cache state (Q-RPM-99); a test sets it.
var exposedNow = time.Now

// serveCut answers a root's repomd.xml, its signature or one of its metadata files cut to what the caller can be shown, after the read
// check of the path (serveGenerated); served is false where nothing cuts: an endpoint without rules and a caller who may fill every remote
// member, or a local repository there. What the caller may fill is decided on the root's repomd.xml for every file of the root, so a file
// is cut as the repomd.xml that names it. A kept file answers the callers of its endpoint who may fill the same members; a file of no
// generation the retention keeps, an attached document's on an endpoint with rules included, is a 404.
func (f *Format) serveCut(ctx context.Context, rq *formats.Request, w http.ResponseWriter, rp rpmPath) (served bool, err error) {
	xs, ok := rq.Host.FormatData(ID).(ExposedStore)
	if !ok {
		return false, errs.E(errs.Internal, errs.CodeInternal, "The RPM data port has no part for a cut of the metadata.")
	}
	repomd := formats.Path{Path: build.Under(rp.root, build.RepoMD)}
	x, err := newExposer(ctx, rq, xs, rp.root, repomd, f.Classify(repomd))
	if err != nil || !x.cuts() {
		return false, err
	}
	x.slots = f.cuts
	if rp.file == RepoMD || rp.file == RepoMDSig {
		tree, at, err := x.current(ctx)
		if err != nil {
			return true, err
		}
		b, _ := find(tree, DirRepodata+"/"+rp.file)
		return true, serveExposedFile(rq, w, rp.file, b, at)
	}
	if !hashedName(rp.file) {
		return true, errs.NotFoundBecause("an endpoint with exposure rules serves no " + rq.Path.Path)
	}
	path := DirRepodata + "/" + rp.file
	// No hold is asked here: a cut list is named by its digest and reached only through repomd.xml, which is read from the current state at
	// each request and answers a hold (Q-RPM-99).
	b, err := rq.Host.Renditions().Load(ctx, x.fileKey(path), func(ctx context.Context) ([]byte, error) {
		b, ok, err := x.retained(ctx, path)
		if err == nil && !ok {
			err = errs.NotFoundBecause("no generation the retention keeps names " + rq.Path.Path + " on this endpoint")
		}
		return b, err
	})
	if err != nil {
		return true, err
	}
	return true, serveExposedFile(rq, w, rp.file, b, time.Time{})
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

// exposer builds the generations of one root for one caller on one endpoint.
type exposer struct {
	rq   *formats.Request
	xs   ExposedStore
	root string
	// view is the endpoint's exposure; nil on an endpoint without rules, where a package is kept unless a member the caller may not fill
	// lacks it.
	view formats.ExposureView
	// remotes are a virtual repository's active remote members the caller may not fill, by tag (Q-RPM-96, Q-RPM-98); nil where every
	// member's package is listed whether or not it is cached.
	remotes map[string]int64
	// state names the members not filled and what they cache of the root, a suffix of the keys tree/ and files/ (observe); held is the files
	// they cache by the member's tag, each path with its SHA-256, read at the first cut of the request.
	state string
	held  map[string]map[string]string
	// slots are the format's, of which every cut takes one (maxCuts).
	slots chan struct{}
}

// newExposer is the exposer of a root for the request's caller on its endpoint: the endpoint's view, and of a virtual repository the
// active remote members the caller may not fill. On an endpoint that does not fill that is every one; on one that fills, the plan of
// R-REPO-019 for repomd, the path of the root's repomd.xml, says which (MayFill, R-AUTHZ-008), decided in process; a remote member the
// plan does not hold is not filled.
func newExposer(ctx context.Context, rq *formats.Request, xs ExposedStore, root string, repomd formats.Path, info formats.PathInfo) (*exposer, error) {
	x := &exposer{rq: rq, xs: xs, root: root, view: rq.Endpoint.Exposure}
	if rq.Repo.Class != formats.Virtual {
		return x, nil
	}
	remotes := map[string]int64{}
	for _, m := range rq.Repo.Members() {
		if m.Class != formats.Remote || !memberActive(m.Disabled, string(m.Lifecycle)) {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		id := mrq.RepoRef().ID
		remotes[formats.MemberTag(id)] = id
	}
	if len(remotes) > 0 && rq.Endpoint.CacheFill {
		plan, err := rq.Host.Resolver().Plan(ctx, rq, repomd, info)
		if err != nil {
			return nil, err
		}
		for _, pm := range plan.Members {
			if pm.Tier != formats.TierLocal && pm.MayFill {
				maps.DeleteFunc(remotes, func(_ string, id int64) bool { return id == pm.Member.ID })
			}
		}
	}
	if len(remotes) > 0 {
		x.remotes = remotes
	}
	return x, nil
}

// cuts reports whether the caller's generation is a cut: under exposure rules, or of remote members the caller may not fill.
func (x *exposer) cuts() bool { return x.view != nil || len(x.remotes) > 0 }

// keep is the endpoint's view of a package of the root's primary: its name, and its version as the decision point decides it, the
// canonical <EVR> (R-RPM-004); and of a member the caller may not fill, whether the caller can download it (holds).
func (x *exposer) keep(p repodata.PackageRow) bool {
	return (x.view == nil || x.view.Package(p.Name) && x.view.Version(p.Name, p.EVR.String())) && x.holds(p)
}

// holds reports whether a package element of a virtual repository's primary names a file a caller can download without a fill
// (Q-RPM-96): one of a local member or of a remote member the caller may fill always, one of a remote member it may not fill only when the
// member caches the file at its member path, with the SHA-256 the element names where its checksum is one. dnf refuses a file of another
// checksum, so such a file is no download.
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

// observe names the members not filled and what they cache of the root, once a request needs a cut: a hash of both is the keys' suffix.
func (x *exposer) observe(ctx context.Context) error {
	if len(x.remotes) == 0 || x.state != "" {
		return nil
	}
	set := x.memberSet()
	st, err := x.cacheState(ctx, x.memberIDs(), set)
	if err != nil {
		return err
	}
	sum := sha256.Sum256([]byte(set + "\n" + st))
	x.state = "/cached-" + hex.EncodeToString(sum[:8])
	return nil
}

// cacheState is what the members cache of the root, read at most once per period on the replica (Q-RPM-99): the period is the virtual
// repository's virtual.mergedMetadataTtlSeconds, after which Debian's check looks at its members' caches again (Q-DEB-148), and the
// state read in a period is kept for it in the rendition cache, whose entries live at most an hour. A period of 0 reads it at every
// request, as does a repository that holds no period: every virtual repository of the snapshot holds one, its default included.
func (x *exposer) cacheState(ctx context.Context, ids []int64, set string) (string, error) {
	period := int64(0)
	if v, ok := x.rq.Repo.Virtual(); ok && v.MergedMetadataTTLSeconds != nil {
		period = int64(*v.MergedMetadataTTLSeconds)
	}
	if period <= 0 {
		return x.xs.CacheState(ctx, ids, x.root)
	}
	k := formats.RenditionKey{
		Repo: x.rq.RepoRef(), Package: x.root, RenderVersion: exposedRenderVersion,
		Variant: "cache-state/" + set + "/" + strconv.FormatInt(period, 10) + "/" + strconv.FormatInt(exposedNow().Unix()/period, 10),
	}
	b, err := x.rq.Host.Renditions().Load(ctx, k, func(ctx context.Context) ([]byte, error) {
		st, err := x.xs.CacheState(ctx, ids, x.root)
		return []byte(st), err
	})
	return string(b), err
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
	for tag, id := range x.remotes {
		x.held[tag] = byID[id]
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

// memberSet names the remote members the caller may not fill, "" for none.
func (x *exposer) memberSet() string {
	ids := x.memberIDs()
	members := make([]string, len(ids))
	for i, id := range ids {
		members[i] = strconv.FormatInt(id, 10)
	}
	return strings.Join(members, ",")
}

// fileKey is the key of a cut file: its path, which names its digest, and the members the caller may not fill. What those cache is not in
// it, so that a client that read repomd.xml before their caches changed still finds the files it names.
func (x *exposer) fileKey(path string) formats.RenditionKey {
	if set := x.memberSet(); set != "" {
		path += "/without-" + set
	}
	return x.key("file/" + path)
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
	it, found, err := x.rq.Host.Items().Stat(ctx, x.rq.RepoRef(), formats.Path{Path: build.Under(x.root, build.RepoMD)})
	if err != nil {
		return nil, time.Time{}, err
	}
	if !found || it.Folder || len(it.Digests.SHA256) == 0 {
		return nil, time.Time{}, errs.NotFoundBecause("no build has published " + x.rq.Path.Path)
	}
	// The cut is made of the published generation, which no serve check guards here (Q-ARCH-1534).
	if err := indexhold.Check(ctx, x.rq.Host, ID, it.Ref, x.root); err != nil {
		return nil, time.Time{}, err
	}
	key := x.key("tree/" + hex.EncodeToString(it.Digests.SHA256) + x.state)
	b, err := x.rq.Host.Renditions().Load(ctx, key, func(ctx context.Context) ([]byte, error) { return x.sign(ctx, it) })
	if err != nil {
		return nil, time.Time{}, err
	}
	var t exposedTree
	if err := json.Unmarshal(b, &t); err != nil {
		return nil, time.Time{}, err
	}
	files, at := t.files()
	return files, at, nil
}

// sign cuts the generation the published repomd.xml it names and signs a repomd.xml of the cut, at the published revision; without
// rules it names the published attached documents too.
func (x *exposer) sign(ctx context.Context, it formats.Item) ([]byte, error) {
	published, err := x.read(ctx, it, maxRepoMDBytes)
	if err != nil {
		return nil, err
	}
	md, err := repodata.ReadRepoMD(published, untrusted.Limits{})
	if err != nil {
		return nil, err
	}
	rev, err := strconv.ParseInt(md.Revision, 10, 64)
	if err != nil {
		return nil, errors.New("rpm: a published repomd.xml has no revision of seconds")
	}
	at := time.Unix(rev, 0).UTC()
	var gen [3]string
	sums := map[string]string{}
	for i, k := range exposedTypes {
		d, ok := md.Find(k.Type())
		if !ok {
			return nil, errors.New("rpm: a published repomd.xml names no " + k.Type())
		}
		gen[i], sums[d.Location] = d.Location, d.Checksum
	}
	files, err := x.cut(ctx, gen, sums)
	if err != nil {
		return nil, err
	}
	repomd, err := build.ExposedRepoMD(files, x.attached(md), at)
	if err != nil {
		return nil, err
	}
	sig, err := x.xs.SignRepoMD(ctx, x.rq.RepoRef().ID, repomd, at)
	if err != nil {
		return nil, err
	}
	return json.Marshal(exposedTree{At: at.Unix(), RepoMD: repomd, Sig: sig})
}

// attached is what the cut's repomd.xml names of the published attached documents (comps, updateinfo, modules): nothing under rules,
// which may hide a package a document names (Q-RPM-93); every one without, where only uncached packages leave (Q-RPM-98).
func (x *exposer) attached(md *repodata.UpstreamRepoMD) []repodata.Data {
	if x.view != nil {
		return nil
	}
	var out []repodata.Data
	for _, d := range md.Data {
		if !slices.ContainsFunc(exposedTypes[:], func(k repodata.Kind) bool { return k.Type() == d.Type }) {
			out = append(out, repodata.Data{Type: d.Type, Checksum: d.Checksum, Size: d.Size, Location: d.Location, Timestamp: d.Timestamp})
		}
	}
	return out
}

// retained finds a metadata file in the endpoint's cut of a generation the retention keeps, the newest first: the current one, and an
// older one for a client that read the endpoint's repomd.xml before the last build.
func (x *exposer) retained(ctx context.Context, path string) ([]byte, bool, error) {
	if err := x.observe(ctx); err != nil {
		return nil, false, err
	}
	if err := indexhold.Check(ctx, x.rq.Host, ID, formats.ItemRef{Repo: x.rq.RepoRef()}, x.root); err != nil {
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

// cut is the endpoint's cut of a generation's three files, named by their paths below the root and their digests, rendered once while in
// flight. The cache keeps each cut file under its path and the members not filled (fileKey), and the paths under the generation's digests,
// with the bytes of a file it did not keep, so that requests in flight share a file above the bound too; a file the cache let go of while
// its list stayed is cut again.
func (x *exposer) cut(ctx context.Context, gen [3]string, sums map[string]string) ([]build.File, error) {
	rc := x.rq.Host.Renditions()
	var made []build.File
	b, err := rc.Load(ctx, x.key("files/"+sums[gen[0]]+"/"+sums[gen[1]]+"/"+sums[gen[2]]+x.state), func(ctx context.Context) ([]byte, error) {
		files, err := x.expose(ctx, gen)
		if err != nil {
			return nil, err
		}
		made = files
		var list []byte
		for _, f := range files {
			rc.Put(x.fileKey(f.Path), f.Body)
			list = x.appendCutFile(list, f)
		}
		return list, nil
	})
	switch {
	case err != nil:
		return nil, err
	case made != nil:
		return made, nil
	}
	if files, ok := x.cached(b); ok {
		return files, nil
	}
	return x.expose(ctx, gen)
}

// expose cuts a generation: the files the remote members not filled cache are read first. It waits for a slot as long as its caller
// does, and nothing it holds a slot for waits for another one.
func (x *exposer) expose(ctx context.Context, gen [3]string) ([]build.File, error) {
	select {
	case x.slots <- struct{}{}:
	case <-ctx.Done():
		return nil, ctx.Err()
	}
	defer func() { <-x.slots }()
	if err := x.readHeld(ctx); err != nil {
		return nil, err
	}
	return build.Expose(ctx, x.source(ctx, gen), x.keep)
}

// appendCutFile appends a cut file to the list of a generation: "<path> <n>\n" and n bytes, its body where the cache did not keep it,
// none where it did.
func (x *exposer) appendCutFile(list []byte, f build.File) []byte {
	var body []byte
	if _, kept := x.rq.Host.Renditions().Get(x.fileKey(f.Path)); !kept {
		body = f.Body
	}
	list = append(list, f.Path+" "+strconv.Itoa(len(body))+"\n"...)
	return append(list, body...)
}

// cached is the cut files of a list from the rendition cache; ok is false when it holds one of them no more.
func (x *exposer) cached(list []byte) ([]build.File, bool) {
	var out []build.File
	for len(list) > 0 {
		line, rest, ok := bytes.Cut(list, []byte("\n"))
		path, size, ok2 := strings.Cut(string(line), " ")
		n, err := strconv.Atoi(size)
		if !ok || !ok2 || err != nil || n > len(rest) {
			return nil, false
		}
		body := rest[:n]
		list = rest[n:]
		if n == 0 {
			if body, ok = x.rq.Host.Renditions().Get(x.fileKey(path)); !ok {
				return nil, false
			}
		}
		out = append(out, build.File{Path: path, Body: body})
	}
	return out, len(out) == len(exposedTypes)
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
