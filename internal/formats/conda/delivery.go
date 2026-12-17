package conda

import (
	"context"
	"encoding/hex"
	"io"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// The delivery rules of a remote (R-CONDA-015, Q-CONDA-11). The rules decide by name, and by version only for the names a rule of a
// version or a range names (rules.Set.VersionDecides), so a remote filters its indexes without reading every shard:
//
//	shard index  ─▶ a name the rules refuse whole is dropped; a name whose versions they decide has its shard fetched, its refused
//	                records taken out and the rest written as a new shard, listed by its own hash; every other name keeps its upstream hash
//	shard <hex>  ─▶ of a name refused whole: the refusal; the upstream shard of a filtered name: 404; a filtered shard: from the rendering
//	classic      ─▶ the build of R-CONDA-018 (build.go), stored as a blob and served to every caller; a caller's narrower read
//	                filters the build while it is sent
//	file         ─▶ the engine's refusal before the upstream is asked (R-CUR-003)
//
// A remote without rules and a system read pay nothing: the stored index is served as stored (R-ARCH-027).

// deliveredIndex is a subdir's shard index under the rules: the stored upstream index with its bases "" (Q-CONDA-8), the names the rules
// refuse whole dropped, and the filtered shards of the names whose versions they decide, by their hashes.
type deliveredIndex struct {
	body   []byte
	shards map[[32]byte][]byte
}

// renderDelivered renders the shard index of the stored document doc under set. A name all of whose records the rules refuse is dropped
// as one refused whole is. The filtered shards are kept in the rendition cache beside the index, so that a client's request for one finds
// it (filteredShard).
func (f *Format) renderDelivered(ctx context.Context, rq *formats.Request, subdir string, stored []byte, set *rules.Set) (deliveredIndex, error) {
	ix, err := repodata.ReadShardIndex(stored, shardLimits())
	if err != nil {
		return deliveredIndex{}, invalidUpstream("shard index", err)
	}
	out := deliveredIndex{shards: map[[32]byte][]byte{}}
	kept := make(map[string][32]byte, len(ix.Shards))
	for name, sum := range ix.Shards {
		switch {
		case !set.Package(name).Delivered:
		case !set.VersionDecides(name):
			kept[name] = sum
		default:
			body, filtered, any, err := f.filterShard(ctx, rq, subdir, name, sum, set)
			if err != nil {
				return deliveredIndex{}, err
			}
			if any {
				kept[name] = filtered
				out.shards[filtered] = body
				rq.Host.Renditions().Put(filteredShardKey(rq, subdir, filtered, set), body)
			}
		}
	}
	ix.Shards = kept
	ix.Info.BaseURL, ix.Info.ShardsBaseURL = "", ""
	out.body, err = repodata.WriteShardIndex(ix)
	return out, err
}

// filterShard is a name's shard without the records the rules refuse, and its hash; any is false when the rules refuse every record.
func (f *Format) filterShard(ctx context.Context, rq *formats.Request, subdir, name string, sum [32]byte, set *rules.Set) ([]byte, [32]byte, bool, error) {
	raw, err := f.shardBytes(ctx, rq, subdir, sum, name)
	if err != nil {
		return nil, [32]byte{}, false, err
	}
	s, err := repodata.ReadShard(raw, shardLimits())
	if err != nil {
		return nil, [32]byte{}, false, invalidUpstream("shard of "+name, err)
	}
	keep := func(recs []repodata.ShardRecord) ([]repodata.ShardRecord, error) {
		var out []repodata.ShardRecord
		for _, r := range recs {
			facts, err := r.Facts()
			if err != nil {
				return nil, invalidUpstream("shard of "+name, err)
			}
			if set.Decide(name, facts.Version).Delivered {
				out = append(out, r)
			}
		}
		return out, nil
	}
	var filtered repodata.Shard
	if filtered.Packages, err = keep(s.Packages); err != nil {
		return nil, [32]byte{}, false, err
	}
	if filtered.Conda, err = keep(s.Conda); err != nil {
		return nil, [32]byte{}, false, err
	}
	if len(filtered.Packages)+len(filtered.Conda) == 0 {
		return nil, [32]byte{}, false, nil
	}
	body, h, err := repodata.WriteShard(filtered)
	return body, h, true, err
}

// filteredShardKey is the rendition key of a filtered shard: its subdir, its hash and the rule set it was filtered under.
func filteredShardKey(rq *formats.Request, subdir string, sum [32]byte, set *rules.Set) formats.RenditionKey {
	return formats.RenditionKey{
		Repo: rq.RepoRef(), Variant: "filtered/" + subdir + "/" + hex.EncodeToString(sum[:]) + "#" + set.Fingerprint(), Encoding: "identity",
		RenderVersion: RenderVersion,
	}
}

// deliveredShard answers a shard of a remote with rules (R-CONDA-015): handled is false for a shard the rules leave alone, which is served
// as stored. A shard of a name the rules refuse whole is the refusal; the upstream shard of a name whose versions they decide is 404, as
// the index lists that name by its filtered shard; a hash the stored index does not name is a filtered shard of the rendering, or 404.
func (f *Format) deliveredShard(ctx context.Context, rq *formats.Request, w http.ResponseWriter, cp condaPath, set *rules.Set) (bool, error) {
	ix, found, err := f.storedIndex(ctx, rq, cp.subdir)
	if err != nil || !found {
		return false, err
	}
	switch owners := ix.owners(cp.hash); {
	case len(owners) > 1:
		return false, nil // the gate refuses it (Q-CONDA-42)
	case len(owners) == 1 && !set.Package(owners[0]).Delivered:
		return true, formats.Undelivered(rq, owners[0], "", rules.KindDocument)
	case len(owners) == 1 && set.VersionDecides(owners[0]):
		return true, notFound("shard " + cp.path() + ": the rules of the repository filter the versions of " + owners[0] +
			", whose shard the index lists by another hash")
	case len(owners) == 1:
		return false, nil
	}
	body, ok, err := f.filteredShard(ctx, rq, cp, set)
	if err != nil {
		return true, err
	}
	if !ok {
		return true, notFound("shard " + cp.path() + ": no shard of this repository has this hash")
	}
	h := w.Header()
	h.Set("Content-Type", mediaShard)
	h.Set("Cache-Control", immutableCacheControl)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method != http.MethodHead {
		_, err = w.Write(body)
	}
	return true, err
}

// filteredShard is the filtered shard of the hash cp names under set: from the rendition cache, else from a new rendering of the stored
// shard index, which puts it there; ok is false when no filtered shard has the hash.
func (f *Format) filteredShard(ctx context.Context, rq *formats.Request, cp condaPath, set *rules.Set) ([]byte, bool, error) {
	if body, ok := rq.Host.Renditions().Get(filteredShardKey(rq, cp.subdir, cp.hash, set)); ok {
		return body, true, nil
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: cp.subdir + "/" + FileShardIndex}, "")
	if err != nil {
		return nil, false, err
	}
	if doc.Status.Negative || doc.Bytes == nil {
		return nil, false, nil
	}
	stored, err := doc.Bytes(ctx)
	if err != nil {
		return nil, false, err
	}
	d, err := f.renderDelivered(ctx, rq, cp.subdir, stored, set)
	if err != nil {
		return nil, false, err
	}
	body, ok := d.shards[cp.hash]
	return body, ok, nil
}

// classicKeep is what a remote's classic index keeps of its records for one request (R-CONDA-015): the versions the rules deliver, of
// the names the caller's filter lets pass; nil for a remote without rules read by a caller who reads every package, which is served as
// stored.
func classicKeep(set *rules.Set, filter nameFilter) func(condapkg.FileName) bool {
	switch {
	case set == nil && filter == nil:
		return nil
	case filter == nil:
		return func(fn condapkg.FileName) bool { return set.Decide(fn.Name, fn.Version).Delivered }
	case set == nil:
		return func(fn condapkg.FileName) bool { return filter(fn.Name) }
	}
	return func(fn condapkg.FileName) bool { return filter(fn.Name) && set.Decide(fn.Name, fn.Version).Delivered }
}

// writeFilteredClassic writes the stored classic index doc filtered while it is sent: the records keep lets pass, as the upstream wrote
// them, compressed when zst. A remote without rules uses it for a caller's narrower read (H-4044); under rules the build of
// R-CONDA-018 is what is filtered. Nothing is kept: the stored index is read twice per request (repodata.Merge).
func writeFilteredClassic(ctx context.Context, w io.Writer, subdir string, doc *formats.RemoteDocument, storedZst, zst bool, keep func(condapkg.FileName) bool) error {
	out := w
	var zw io.WriteCloser
	if zst {
		var err error
		if zw, err = repodata.NewCompressor(w); err != nil {
			return err
		}
		out = zw
	}
	cw := repodata.NewWriter(out, subdir)
	member := repodata.Member{
		Open: func(ctx context.Context) (io.ReadCloser, error) { return openDoc(ctx, doc, storedZst) },
		Keep: keep,
	}
	if _, err := repodata.Merge(ctx, cw, []repodata.Member{member}, nil, untrusted.DefaultLimits()); err != nil {
		return err
	}
	if err := cw.Close(); err != nil {
		return err
	}
	if zw != nil {
		return zw.Close()
	}
	return nil
}

// shardReadable decides a shard of a remote for a caller whose read depends on the package (R-CONDA-015, Q-CONDA-47): the shard of a name
// the filter lets pass. The name is the one the stored index gives the hash; a hash it does not name is a filtered shard of the rules,
// whose records name it. A hash no shard of the repository has passes to the handler, which answers 404 for it.
func (f *Format) shardReadable(ctx context.Context, rq *formats.Request, cp condaPath, set *rules.Set, filter nameFilter) (bool, error) {
	ix, found, err := f.storedIndex(ctx, rq, cp.subdir)
	if err != nil || !found {
		return true, err
	}
	if owners := ix.owners(cp.hash); len(owners) > 0 {
		for _, n := range owners {
			if !filter(n) {
				return false, nil
			}
		}
		return true, nil
	}
	if set == nil {
		return true, nil
	}
	body, ok, err := f.filteredShard(ctx, rq, cp, set)
	if err != nil || !ok {
		return true, err
	}
	s, err := repodata.ReadShard(body, shardLimits())
	if err != nil {
		return false, err
	}
	for _, sec := range [][]repodata.ShardRecord{s.Packages, s.Conda} {
		for _, r := range sec {
			if fn, err := condapkg.ParseFileName(r.File); err != nil || !filter(fn.Name) {
				return false, err
			}
		}
	}
	return true, nil
}
