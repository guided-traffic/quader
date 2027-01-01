package conda

import (
	"bytes"
	"context"
	"encoding/hex"
	"io"
	"maps"
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The connection test's own stage (R-CONDA-016, Q-CONDA-20060, api-and-ui.md R-UI-288): a channel's shard index may name another host for
// its shards and its package files, and a remote fetches from one its further hosts name alone. The stage reads noarch's shard index as a
// fill does and holds both places to that rule; it asks a shard where they lie on another host. The other subdirs' indexes are not read.
//
//	no shard index (404, 410)                       ─▶ clients read the classic index, whose files lie beside it: its records are counted
//	refused (403 without Retry-After)               ─▶ the same: the test read noarch/repodata.json with the same credential just before
//	another answer, or an index conda does not read ─▶ ReasonShardIndexUnreadable
//	shards or files on a host not allowed           ─▶ ReasonHostNotAllowed, which names the host
//	shards on a further host                        ─▶ one of them is asked; no 2xx ─▶ ReasonShardAbsent
const (
	ReasonShardIndexUnreadable = "conda_shard_index_unreadable"
	ReasonHostNotAllowed       = "conda_host_not_allowed"
	ReasonShardAbsent          = "conda_shard_absent"
)

// StageIndex is the format's own stage of the test: the channel's shard index and where it keeps what it lists.
const StageIndex = "index"

// indexReadFactor is what reading a shard index holds, as a multiple of its decompressed bytes: the document and its map of
// names.
const indexReadFactor = 5

var _ formats.ProbeStager = remoteAdapter{}

// ProbeStages implements [formats.ProbeStager].
func (remoteAdapter) ProbeStages() []string { return []string{StageIndex} }

// ProbeStageBytes implements [formats.ProbeStager]: the stage reads the shard index, not the probe's classic one.
func (remoteAdapter) ProbeStageBytes() int64 { return 0 }

// ProbeStage implements [formats.ProbeStager].
func (remoteAdapter) ProbeStage(ctx context.Context, name string, r formats.ProbeRun) formats.ProbeVerdict {
	address, ok := strings.CutSuffix(r.Answer.Address, noarch+"/"+FileRepodata)
	channel, err := url.Parse(address)
	if name != StageIndex || !ok || err != nil {
		return formats.ProbeVerdict{Code: ReasonShardIndexUnreadable, Message: "The Conda format has no stage " + name + " for " + r.Answer.Address + "."}
	}
	work := workmem.NewMeter(ctx, classicChargeStep)
	defer work.Release()
	body := &chargedBuffer{work: work}
	a, err := r.Fetch(ctx, noarch+"/"+FileShardIndex, body)
	switch {
	case err != nil:
		return formats.ProbeVerdict{Err: err}
	case a.Status == http.StatusNotFound || a.Status == http.StatusGone:
		return probeClassic(ctx, r, formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: "shardIndex", Value: "none"}}})
	case errs.ForbidsPath(a.Status, a.Header):
		return probeClassic(ctx, r, formats.ProbeVerdict{Facts: []formats.ProbeFact{
			{Name: "shardIndex", Value: "none"}, {Name: "shardIndexStatus", Value: strconv.Itoa(a.Status)},
		}})
	case a.Status < http.StatusOK || a.Status >= http.StatusMultipleChoices:
		return formats.ProbeVerdict{Code: ReasonShardIndexUnreadable, Message: a.Address + " answered " + strconv.Itoa(a.Status) +
			". The remote reads the shard index before every package file, so every download would fail."}
	}
	ix, err := chargedIndex(work, body.b.Bytes())
	if err != nil {
		return unreadableIndex(a.Address, err)
	}
	return probeBases(ctx, channel, a.Address, ix, r)
}

// probeBases holds the places the index at address names to the remote's hosts, the shards' first, since a client asks for them first.
func probeBases(ctx context.Context, channel *url.URL, address string, ix repodata.ShardIndex, r formats.ProbeRun) formats.ProbeVerdict {
	v := formats.ProbeVerdict{Facts: []formats.ProbeFact{{Name: "packages", Value: strconv.Itoa(len(ix.Shards))}}}
	if len(ix.Shards) == 0 {
		return v
	}
	sum := ix.Shards[slices.Min(slices.Collect(maps.Keys(ix.Shards)))]
	shard, err := belowBase(channel, noarch, ix.Info.ShardsBaseURL, hex.EncodeToString(sum[:])+shardExt)
	if err != nil {
		return unreadableIndex(address, err)
	}
	// The host of the files is what matters of this address: which file it names does not.
	file, err := belowBase(channel, noarch, ix.Info.BaseURL, FileRepodata)
	if err != nil {
		return unreadableIndex(address, err)
	}
	for _, p := range []struct {
		fact, what string
		at         *url.URL
	}{{"shardsHost", "shards", shard}, {"filesHost", "package files", file}} {
		if !elsewhere(channel, p.at) {
			continue
		}
		v.Facts = append(v.Facts, formats.ProbeFact{Name: p.fact, Value: p.at.Host})
		if r.Answer.MayReach != nil && !r.Answer.MayReach(p.at) {
			return deniedBase(v, channel, p.at, p.what)
		}
	}
	if !elsewhere(channel, shard) {
		return v
	}
	a, err := r.Ask(ctx, shard)
	switch {
	case err != nil:
		v.Err = err
	case a.Status < http.StatusOK || a.Status >= http.StatusMultipleChoices:
		v.Code, v.Message = ReasonShardAbsent, a.Address+" answered "+strconv.Itoa(a.Status)+" for a shard the channel's index names."
	}
	return v
}

// elsewhere reports whether u is on another host than the channel, or reached another way.
func elsewhere(channel, u *url.URL) bool {
	return !strings.EqualFold(channel.Scheme, u.Scheme) || !strings.EqualFold(channel.Host, u.Host)
}

// deniedBase fails v for a place the remote may not fetch from.
func deniedBase(v formats.ProbeVerdict, channel, at *url.URL, what string) formats.ProbeVerdict {
	place := at.Scheme + "://" + at.Host
	if strings.EqualFold(channel.Scheme, "https") && !strings.EqualFold(at.Scheme, "https") {
		v.Code, v.Message = errs.CodeInsecureRedirect, "The channel's index names "+place+" for its "+what+", plain http, which an https upstream is never left for."
		return v
	}
	v.Code, v.Message = ReasonHostNotAllowed, "The channel's index names "+place+" for its "+what+", and "+strings.ToLower(at.Hostname())+
		" is neither the upstream's host nor one of the repository's further hosts."
	return v
}

// unreadableIndex is the failure of an index the remote could not read; the memory guard's refusal says nothing of the index.
func unreadableIndex(address string, err error) formats.ProbeVerdict {
	e, ok := errs.As(err)
	if !ok || e.Kind == errs.Unavailable {
		return formats.ProbeVerdict{Err: err}
	}
	return formats.ProbeVerdict{Code: ReasonShardIndexUnreadable, Message: address + ": " + e.Detail}
}

// chargedIndex reads a fetched shard index as a fill does (readStoredIndex), charged to work before it is built: a pass that keeps
// nothing finds how long the document is.
func chargedIndex(work *workmem.Meter, compressed []byte) (repodata.ShardIndex, error) {
	zr, err := untrusted.NewZstdReaderMax(bytes.NewReader(compressed), maxShardBytes)
	if err != nil {
		return repodata.ShardIndex{}, invalidUpstream("shard index", err)
	}
	plain, err := io.Copy(io.Discard, zr)
	if err != nil {
		return repodata.ShardIndex{}, invalidUpstream("shard index", err)
	}
	if err := work.Add(indexReadFactor * plain); err != nil {
		return repodata.ShardIndex{}, err
	}
	return readStoredIndex(bytes.NewReader(compressed), int64(len(compressed)))
}

// chargedBuffer keeps a fetched document of at most MaxDocumentBytes, charged before it grows: a buffer that doubles holds twice its
// content.
type chargedBuffer struct {
	b    bytes.Buffer
	work *workmem.Meter
}

func (w *chargedBuffer) Write(p []byte) (int, error) {
	if int64(w.b.Len()+len(p)) > MaxDocumentBytes {
		return 0, tooLarge("shard index", MaxDocumentBytes, int64(w.b.Len()+len(p)))
	}
	if err := w.work.Add(2 * int64(len(p))); err != nil {
		return 0, err
	}
	return w.b.Write(p)
}
