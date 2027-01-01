package conda

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"net/http"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/conda/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, formats/conda.md R-CONDA-016): a remote's names are the names of its
// subdirs' shard indexes, a name's versions those of its shards; a subdir without a shard index is read from its classic index. Nothing
// is stored (R-CUR-008): an index is read through u.Document, which answers the stored copy where the remote holds one, a shard through
// u.Get, held to its hash and its name.
//
//	Search(text)          ─▶ the shard index of each subdir ─▶ the names that hold the text, by name
//	Package(name)         ─▶ the same ─▶ the name's shard of each subdir ─▶ its versions, newest first by conda's order
//	VersionProbe(name, v) ─▶ the same ─▶ the version's files of every subdir

// noLevels is the declaration's reason the catalogue has no levels.
const noLevels = "a channel's subdirs are the platforms a package is built for, not levels above it: a lookup reads every subdir"

// catalogueSubdirs are the subdirs the catalogue reads: noarch and the platforms conda-forge builds for [V-live].
func catalogueSubdirs() []string {
	return []string{noarch, "linux-64", "linux-aarch64", "linux-ppc64le", "osx-64", "osx-arm64", "win-64"}
}

var (
	_ formats.Catalogue  = remoteAdapter{}
	_ discover.Catalogue = remoteAdapter{}
)

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchIndex, SearchHint: discover.SearchHintCondaIndex, LevelsReason: noLevels, Sizes: "unknown",
	}, nil
}

// Search implements [discover.Catalogue]: the names of the subdirs' indexes that hold the text without regard to case, by name.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	text := strings.ToLower(strings.TrimSpace(q.Text))
	if text == "" {
		return discover.SearchPage{Total: -1, Done: true}, nil
	}
	names, err := catalogueNames(ctx, u)
	if err != nil {
		return discover.SearchPage{}, err
	}
	var hits []discover.Hit
	for _, n := range names {
		if strings.Contains(n, text) {
			hits = append(hits, discover.Hit{Name: n})
		}
	}
	page := discover.SearchPage{Total: len(hits)}
	page.Hits, page.Cursor, page.Done = discover.PageHits(hits, q.Cursor, q.Limit, discover.MaxSearchHits)
	return page, nil
}

// Children implements [discover.Catalogue]: a channel has no levels above a package.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// Package implements [discover.Catalogue]: the versions the name's records name in every subdir, newest first by conda's order
// (R-CONDA-003).
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	name = strings.TrimSpace(name)
	if !condapkg.ValidName(name) {
		return discover.PackageInfo{}, formats.NameShapeError("A Conda lookup takes a package's name, for example numpy or r-base.")
	}
	files, refusal, err := catalogueFiles(ctx, u, name, catalogueShard)
	if err != nil || len(files) == 0 {
		return discover.PackageInfo{}, cmp.Or(err, refusal)
	}
	var vs []version.Version
	seen := map[string]bool{}
	for _, f := range files {
		if seen[f.version] {
			continue
		}
		seen[f.version] = true
		if v, err := version.Parse(f.version); err == nil {
			vs = append(vs, v)
		}
	}
	slices.SortFunc(vs, func(a, b version.Version) int { return version.Compare(b, a) })
	facts := make([]discover.VersionFacts, len(vs))
	for i, v := range vs {
		facts[i] = discover.VersionFacts{Version: v.String()}
	}
	info := discover.PackageInfo{Found: true, Name: name}
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageVersions(facts, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the version's files of every subdir; a version no
// record names is not there. It runs in a download's run, whose upstream stores what it reads: the shards are stored as a client's request
// stores them (storedShard).
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, v string) (formats.Probe, bool, error) {
	name, v = strings.TrimSpace(name), strings.TrimSpace(v)
	if !condapkg.ValidName(name) {
		return formats.Probe{}, false, nil
	}
	files, refusal, err := catalogueFiles(ctx, u, name, storedShard)
	if err != nil {
		return formats.Probe{}, false, err
	}
	p := formats.Probe{Name: name, Version: v}
	for _, f := range files {
		if f.version == v && len(p.Files) < formats.ProbeFilesListed {
			p.Files = append(p.Files, formats.Path{Path: f.path})
		}
	}
	if len(p.Files) == 0 {
		return p, false, refusal
	}
	return p, true, nil
}

// catalogueFile is one file of a name the catalogue read.
type catalogueFile struct {
	path, version string
}

// catalogueNames are the names of each subdir's shard index, or of its classic index where it has none or the upstream refuses it, sorted. A
// subdir refused in every form is skipped where another subdir was read (discover.Folders).
func catalogueNames(ctx context.Context, u discover.Upstream) ([]string, error) {
	set := map[string]bool{}
	var read discover.Folders
	work := workmem.NewMeter(ctx, classicChargeStep)
	defer work.Release()
	for _, sub := range catalogueSubdirs() {
		ix, found, err := catalogueIndex(ctx, u, &read, work, sub)
		if err != nil && !errs.IsUpstreamForbidden(err) {
			return nil, err
		}
		if !found {
			found, err = eachClassicRecord(ctx, u, &read, sub, err, func(fn condapkg.FileName, _ []byte) { set[fn.Name] = true })
			if err := read.Done(u, sub, found, err); err != nil {
				return nil, err
			}
			continue
		}
		for n := range ix.shards {
			set[n] = true
		}
	}
	if err := read.Settle(ctx, u); err != nil {
		return nil, err
	}
	out := make([]string, 0, len(set))
	for n := range set {
		out = append(out, n)
	}
	slices.Sort(out)
	return out, nil
}

// shardReader reads a name's shard of a subdir, held to its hash and its name.
type shardReader func(ctx context.Context, u discover.Upstream, ix *remoteIndex, subdir string, sum [32]byte, name string) (repodata.Shard, error)

// catalogueFiles are the name's files in every subdir: from its shard where the subdir has a shard index, else from its classic index. A
// subdir refused in every form is skipped as catalogueNames skips it; its refusal is the answer where the others have none of what was asked
// for, which may be in it.
func catalogueFiles(ctx context.Context, u discover.Upstream, name string, shard shardReader) (files []catalogueFile, refusal, err error) {
	var out []catalogueFile
	var read discover.Folders
	work := workmem.NewMeter(ctx, classicChargeStep)
	defer work.Release()
	for _, sub := range catalogueSubdirs() {
		ix, found, err := catalogueIndex(ctx, u, &read, work, sub)
		if err != nil && !errs.IsUpstreamForbidden(err) {
			return nil, nil, err
		}
		if !found {
			found, err = eachClassicRecord(ctx, u, &read, sub, err, func(fn condapkg.FileName, _ []byte) {
				if fn.Name == name {
					out = append(out, catalogueFile{path: sub + "/" + fn.String(), version: fn.Version})
				}
			})
			if err := read.Done(u, sub, found, err); err != nil {
				return nil, nil, err
			}
			continue
		}
		sum, ok := ix.shards[name]
		if !ok {
			continue
		}
		s, err := shard(ctx, u, ix, sub, sum, name)
		if err != nil {
			return nil, nil, err
		}
		for _, sec := range [][]repodata.ShardRecord{s.Packages, s.Conda} {
			for _, r := range sec {
				if facts, err := r.Facts(); err == nil {
					out = append(out, catalogueFile{path: sub + "/" + r.File, version: facts.Version})
				}
			}
		}
	}
	if err := read.Settle(ctx, u); err != nil {
		return nil, nil, err
	}
	return out, read.Refusal(), nil
}

// catalogueIndex reads a subdir's shard index through u, charged to work in place of the subdir's before; found is false when the
// upstream has none.
func catalogueIndex(ctx context.Context, u discover.Upstream, read *discover.Folders, work *workmem.Meter, subdir string) (*remoteIndex, bool, error) {
	work.Release()
	b, found, err := read.Document(ctx, u, subdir+"/"+FileShardIndex)
	if err != nil || !found {
		return &remoteIndex{}, false, err
	}
	ix, err := readIndex(ctx, work, b)
	if err != nil {
		return nil, false, err
	}
	return &remoteIndex{shards: ix.Shards, base: ix.Info.BaseURL, shardsBase: ix.Info.ShardsBaseURL}, true, nil
}

// catalogueShard reads a name's shard through u without storing it, held to its hash and its name (Q-CONDA-42).
func catalogueShard(ctx context.Context, u discover.Upstream, ix *remoteIndex, subdir string, sum [32]byte, name string) (repodata.Shard, error) {
	target, err := belowBase(u.Base(), subdir, ix.shardsBase, hex.EncodeToString(sum[:])+shardExt)
	if err != nil {
		return repodata.Shard{}, err
	}
	resp, err := u.Get(ctx, target, "", maxShardBytes)
	if err != nil {
		return repodata.Shard{}, err
	}
	if resp.Status != http.StatusOK {
		return repodata.Shard{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The upstream answered "+http.StatusText(resp.Status)+" for the shard of "+name+" its index names.")
	}
	if sha256.Sum256(resp.Body) != sum {
		return repodata.Shard{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch,
			"The upstream's shard of "+name+" does not have the hash its index names.")
	}
	return holdShard(ctx, resp.Body, name)
}

// storedShard reads a name's shard through u as an artifact, which the engine fetches through the gate and stores: held to its hash and
// to its name (BeforeArtifact, InspectFill).
func storedShard(ctx context.Context, u discover.Upstream, _ *remoteIndex, subdir string, sum [32]byte, name string) (repodata.Shard, error) {
	body, found, err := u.Artifact(ctx, shardPath(subdir, sum), maxShardBytes)
	switch {
	case err != nil:
		return repodata.Shard{}, err
	case !found || body == nil:
		return repodata.Shard{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The shard of "+name+" its index names could not be read.")
	}
	return holdShard(ctx, body, name)
}

// eachClassicRecord calls fn for each record of a subdir's classic index the upstream has, the .zst where it has one, read through u by
// a streaming scan; found is false where it has none. refused is the upstream's refusal of the subdir's shard index, nil for none: the
// first refusal of a form is the answer when the subdir has no other (Q-CONDA-69390).
func eachClassicRecord(
	ctx context.Context, u discover.Upstream, read *discover.Folders, subdir string, refused error, fn func(condapkg.FileName, []byte),
) (found bool, err error) {
	var b []byte
	zst := false
	for _, name := range []string{FileRepodataZst, FileRepodata} {
		doc, has, err := read.Document(ctx, u, subdir+"/"+name)
		switch {
		case errs.IsUpstreamForbidden(err):
			refused = cmp.Or(refused, err)
			continue
		case err != nil:
			return false, err
		}
		if has {
			b, found, zst = doc, true, name == FileRepodataZst
			break
		}
	}
	if !found {
		return false, refused
	}
	rd, done, err := classicReader(ctx, bytes.NewReader(b), zst)
	if err != nil {
		return true, invalidUpstream("classic index", err)
	}
	defer done()
	r := repodata.NewReader(untrusted.WithContext(ctx, rd), untrusted.DefaultLimits())
	for {
		e, err := r.Next()
		if errors.Is(err, io.EOF) {
			return true, nil
		}
		if err != nil {
			return true, unreadIndex("classic index", err)
		}
		if f, err := condapkg.ParseFileName(e.File); err == nil && f.Type == e.Type {
			fn(f, e.Record)
		}
	}
}
