// Package repodata holds the codecs of a conda channel's indexes (formats/conda.md R-CONDA-006, R-CONDA-007, R-CONDA-018): the shard
// index and the shards of CEP-16, written and read as MessagePack through internal/formats/untrusted; the classic repodata.json of
// CEP-36 with a streaming writer and a streaming reader; and the merge of a virtual's members by name over their classic indexes.
//
// The package is a leaf: it imports internal/formats/untrusted, internal/formats/conda/condapkg, errs, the Zstandard module and the
// standard library only, so that the format (a local's indexes, a remote's read) and its jobs (the built classic index) write and read
// an index one way (Q-CONDA-28).
package repodata

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// The members of a shard index and of a shard (CEP-16).
const (
	keyVersion       = "version"
	keyInfo          = "info"
	keyShards        = "shards"
	keyBaseURL       = "base_url"
	keyShardsBaseURL = "shards_base_url"
	keyCreatedAt     = "created_at"
	keySubdir        = "subdir"
	keyPackages      = "packages"
	keyPackagesConda = "packages.conda"
	keyRemoved       = "removed"
)

// IndexVersion is the version of the shard index Quader writes.
const IndexVersion = 1

// IndexInfo is the info of a shard index.
type IndexInfo struct {
	// Subdir is the subdir the index lists.
	Subdir string
	// BaseURL is where the files lie, resolved against the index's URL; "" is the index's own directory (CEP-15).
	BaseURL string
	// ShardsBaseURL is where the shards lie, resolved the same way.
	ShardsBaseURL string
	// CreatedAt is when the index was written; zero leaves the member out.
	CreatedAt time.Time
	// Relations is set by a read of an info that names other channels (keyRelations); no index is written with them.
	Relations bool
}

// ShardIndex is a subdir's shard index: the SHA-256 of each package name's shard.
type ShardIndex struct {
	Info   IndexInfo
	Shards map[string][32]byte
}

// PlainBytes is at least what ix takes as [WriteShardIndex] writes it, before its compression.
func (ix ShardIndex) PlainBytes() int64 {
	const (
		rest  = 128 // the members' names, the version, created_at and the headers
		entry = 40  // a name's header, its hash and the hash's header
	)
	n := rest + int64(len(ix.Info.Subdir)+len(ix.Info.BaseURL)+len(ix.Info.ShardsBaseURL))
	for name := range ix.Shards {
		n += entry + int64(len(name))
	}
	return n
}

// WriteShardIndex writes ix as Quader serves it (R-CONDA-006, Q-CONDA-31): a MessagePack map {"info", "shards", "version"} with its
// keys and info's keys sorted, the names in byte order, base_url and shards_base_url as ix names them, created_at as RFC 3339 in UTC
// to the second, compressed by [Compress]. The same index gives the same bytes on every replica, so the caller passes a created_at
// that is a fact of the index (its revision's time), not the time of the request.
func WriteShardIndex(ix ShardIndex) ([]byte, error) {
	var w untrusted.MsgpackWriter
	w.Grow(int(ix.PlainBytes()))
	w.MapHeader(3)
	w.String(keyInfo)
	writeInfo(&w, ix.Info)
	w.String(keyShards)
	w.MapHeader(len(ix.Shards))
	names := make([]string, 0, len(ix.Shards))
	for n := range ix.Shards {
		names = append(names, n)
	}
	slices.Sort(names)
	for _, n := range names {
		h := ix.Shards[n]
		w.String(n)
		w.Bin(h[:])
	}
	w.String(keyVersion)
	w.Int(IndexVersion)
	return Compress(w.Bytes())
}

func writeInfo(w *untrusted.MsgpackWriter, info IndexInfo) {
	n := 3
	if !info.CreatedAt.IsZero() {
		n++
	}
	w.MapHeader(n)
	w.String(keyBaseURL)
	w.String(info.BaseURL)
	if !info.CreatedAt.IsZero() {
		w.String(keyCreatedAt)
		w.String(info.CreatedAt.UTC().Format(time.RFC3339))
	}
	w.String(keyShardsBaseURL)
	w.String(info.ShardsBaseURL)
	w.String(keySubdir)
	w.String(info.Subdir)
}

// ReadShardIndex reads a compressed shard index (an upstream's or Quader's) within l: decompressed at most to l's document bound,
// then held to its MessagePack bounds. info and shards are required; each name is a string named once whose hash is 32 bytes; every
// other member (version, a later CEP's) is passed over. A refusal is untrusted's Refused, a bound crossed TooLarge.
func ReadShardIndex(ctx context.Context, compressed []byte, l untrusted.Limits) (ShardIndex, error) {
	r, err := openMsgpack(ctx, compressed, l)
	if err != nil {
		return ShardIndex{}, err
	}
	var ix ShardIndex
	var haveInfo, haveShards bool
	err = eachMember(r, "shard index", func(key string) error {
		switch key {
		case keyInfo:
			haveInfo = true
			info, err := readInfo(r)
			ix.Info = info
			return err
		case keyShards:
			haveShards = true
			shards, err := readShards(r)
			ix.Shards = shards
			return err
		}
		_, err := r.Skip()
		return err
	})
	if err != nil {
		return ShardIndex{}, err
	}
	if !haveInfo || !haveShards {
		return ShardIndex{}, untrusted.Refused("the shard index has no info or no shards")
	}
	return ix, nil
}

// readInfo reads the info map: subdir, base_url and shards_base_url as strings where present, created_at as RFC 3339 where it is one, and
// whether it names other channels.
func readInfo(r *untrusted.MsgpackReader) (IndexInfo, error) {
	var info IndexInfo
	err := eachMember(r, "shard index's info", func(key string) error {
		var to *string
		switch key {
		case keySubdir:
			to = &info.Subdir
		case keyBaseURL:
			to = &info.BaseURL
		case keyShardsBaseURL:
			to = &info.ShardsBaseURL
		case keyCreatedAt:
			if t, _ := r.Peek(); t == untrusted.MsgpackString {
				s, err := r.ReadString()
				info.CreatedAt, _ = time.Parse(time.RFC3339, s) // a time Quader cannot read is no time; nothing depends on it
				return err
			}
		case keyRelations:
			info.Relations = true
		}
		if to == nil {
			_, err := r.Skip()
			return err
		}
		s, err := r.ReadString()
		*to = s
		return err
	})
	return info, err
}

func readShards(r *untrusted.MsgpackReader) (map[string][32]byte, error) {
	n, err := r.ReadMapHeader()
	if err != nil {
		return nil, err
	}
	shards := make(map[string][32]byte, sizeHint(n))
	for range n {
		name, err := r.ReadString()
		if err != nil {
			return nil, err
		}
		h, err := r.ReadBin()
		if err != nil {
			return nil, err
		}
		if len(h) != sha256.Size {
			return nil, untrusted.Refused(fmt.Sprintf("the shard index names a hash of %d bytes for %q", len(h), name))
		}
		if _, dup := shards[name]; dup {
			return nil, untrusted.Refused(fmt.Sprintf("the shard index names %q twice", name))
		}
		shards[name] = [32]byte(h)
	}
	return shards, nil
}

// RewriteIndexBases returns a decompressed shard index with base_url and shards_base_url of its info set to "" and without the info's
// channel_relations, of whatever kind, every other member's bytes as they were (R-CONDA-012, Q-CONDA-8, Q-CONDA-83), and the info as the
// upstream wrote it, so that the caller keeps the bases to fetch from and sees whether anything changed. The document is held to l as
// [ReadShardIndex] holds it; an info without one of the two bases gets none added.
func RewriteIndexBases(plain []byte, l untrusted.Limits) ([]byte, IndexInfo, error) {
	r, err := untrusted.NewMsgpackReader(plain, l)
	if err != nil {
		return nil, IndexInfo{}, err
	}
	var w untrusted.MsgpackWriter
	w.Grow(len(plain)) // no member gets longer
	var info IndexInfo
	n, err := r.ReadMapHeader()
	if err != nil {
		return nil, IndexInfo{}, err
	}
	w.MapHeader(n)
	for range n {
		key, err := r.ReadString()
		if err != nil {
			return nil, IndexInfo{}, err
		}
		w.String(key)
		raw, err := r.Skip()
		if err != nil {
			return nil, IndexInfo{}, err
		}
		if key != keyInfo {
			w.Raw(raw)
			continue
		}
		if info, err = rewriteInfo(&w, raw, l); err != nil {
			return nil, IndexInfo{}, err
		}
	}
	return w.Bytes(), info, nil
}

func rewriteInfo(w *untrusted.MsgpackWriter, raw []byte, l untrusted.Limits) (IndexInfo, error) {
	info, err := readInfo(mustReader(raw, l))
	if err != nil {
		return IndexInfo{}, err
	}
	r := mustReader(raw, l)
	n, err := r.ReadMapHeader()
	if err != nil {
		return IndexInfo{}, err
	}
	kept := n
	if info.Relations {
		kept-- // readInfo refuses a member named twice
	}
	w.MapHeader(kept)
	for range n {
		key, err := r.ReadString()
		if err != nil {
			return IndexInfo{}, err
		}
		v, err := r.Skip()
		if err != nil {
			return IndexInfo{}, err
		}
		switch key {
		case keyRelations:
		case keyBaseURL, keyShardsBaseURL:
			w.String(key)
			w.String("")
		default:
			w.String(key)
			w.Raw(v)
		}
	}
	return info, nil
}

// mustReader is a reader of a value that a checked document holds, so it checks again without failing.
func mustReader(raw []byte, l untrusted.Limits) *untrusted.MsgpackReader {
	r, err := untrusted.NewMsgpackReader(raw, l)
	if err != nil {
		panic("repodata: a value of a checked document fails its check: " + err.Error())
	}
	return r
}

// Shard is one package name's shard (CEP-16): the records of its .tar.bz2 files (packages) and of its .conda files (packages.conda).
type Shard struct {
	Packages []ShardRecord
	Conda    []ShardRecord
	// other are the members ReadShard does not know, by name, read for addresses alone (Address).
	other []ShardRecord
}

// ShardRecord is one record of a shard: the file name and the record's MessagePack value as the shard holds it.
type ShardRecord struct {
	File string
	Raw  []byte
}

// EncodeRecord is the record r in the form Shard (R-CONDA-005): a MessagePack map of r's members, sorted, md5 and sha256 as binary,
// every other value converted from its JSON by [untrusted.MsgpackWriter.JSON]. The record's JSON was checked when it was made.
func EncodeRecord(r condapkg.Record) ([]byte, error) {
	ms := r.Members(condapkg.Shard)
	var w untrusted.MsgpackWriter
	w.MapHeader(len(ms))
	for _, m := range ms {
		w.String(m.Key)
		if m.Bytes != nil {
			w.Bin(m.Bytes)
			continue
		}
		if err := w.JSON(m.JSON, untrusted.Limits{}); err != nil {
			return nil, err
		}
	}
	return w.Bytes(), nil
}

// WriteShard writes a name's shard as Quader serves it (R-CONDA-006, Q-CONDA-31): {"packages", "packages.conda", "removed": []}, the
// records of each section sorted by file name, compressed by [Compress]. It returns the compressed bytes and their SHA-256, the
// shard's name. The same records in any order give the same bytes. A record listed twice, or in the section of the other file type,
// is an error of the caller.
func WriteShard(s Shard) ([]byte, [32]byte, error) {
	plain, err := plainShard(s)
	if err != nil {
		return nil, [32]byte{}, err
	}
	return sealShard(plain)
}

// ShardFull is the refusal of [WriteShardWithin]: the shard would pass Limit, in bytes or, when Values, in values.
type ShardFull struct {
	Limit  int64
	Values bool
}

func (e *ShardFull) Error() string {
	unit := "bytes"
	if e.Values {
		unit = "values"
	}
	return fmt.Sprintf("repodata: the shard would hold more than %d %s", e.Limit, unit)
}

// WriteShardWithin is [WriteShard] of a shard that [ReadShard] reads within l: one whose decompressed bytes or whose values pass what l
// allows is a *[ShardFull].
func WriteShardWithin(s Shard, l untrusted.Limits) ([]byte, [32]byte, error) {
	plain, err := plainShard(s)
	if err != nil {
		return nil, [32]byte{}, err
	}
	l = untrusted.DefaultLimits().Tighten(l)
	if int64(len(plain)) > l.Bound() {
		return nil, [32]byte{}, &ShardFull{Limit: l.Bound()}
	}
	switch n, err := untrusted.MsgpackValues(plain); {
	case err != nil:
		return nil, [32]byte{}, err
	case n > l.JSONMembers:
		return nil, [32]byte{}, &ShardFull{Limit: int64(l.JSONMembers), Values: true}
	}
	return sealShard(plain)
}

// sealShard compresses a shard and names it by its hash.
func sealShard(plain []byte) ([]byte, [32]byte, error) {
	out, err := Compress(plain)
	if err != nil {
		return nil, [32]byte{}, err
	}
	return out, sha256.Sum256(out), nil
}

// plainShard is a shard before its compression.
func plainShard(s Shard) ([]byte, error) {
	var w untrusted.MsgpackWriter
	w.MapHeader(3)
	for _, sec := range []struct {
		key  string
		recs []ShardRecord
		ext  string
	}{{keyPackages, s.Packages, condapkg.TarBz2.Ext()}, {keyPackagesConda, s.Conda, condapkg.Conda.Ext()}} {
		recs := slices.Clone(sec.recs)
		slices.SortFunc(recs, func(a, b ShardRecord) int { return strings.Compare(a.File, b.File) })
		w.String(sec.key)
		w.MapHeader(len(recs))
		for i, rec := range recs {
			if !strings.HasSuffix(rec.File, sec.ext) || i > 0 && recs[i-1].File == rec.File {
				return nil, fmt.Errorf("repodata: the shard lists %q twice or in %s", rec.File, sec.key)
			}
			w.String(rec.File)
			w.Raw(rec.Raw)
		}
	}
	w.String(keyRemoved)
	w.ArrayHeader(0)
	return w.Bytes(), nil
}

// ReadShard reads a compressed shard within l, as [ReadShardIndex] reads an index: packages is required (rattler reads no shard
// without it), packages.conda optional, each a map of file names to maps, a file named once; removed and every other member are
// kept for Address alone. A record is kept as the shard holds it.
func ReadShard(ctx context.Context, compressed []byte, l untrusted.Limits) (Shard, error) {
	r, err := openMsgpack(ctx, compressed, l)
	if err != nil {
		return Shard{}, err
	}
	var s Shard
	var havePackages bool
	err = eachMember(r, "shard", func(key string) error {
		switch key {
		case keyPackages:
			havePackages = true
			recs, err := readSection(r, key)
			s.Packages = recs
			return err
		case keyPackagesConda:
			recs, err := readSection(r, key)
			s.Conda = recs
			return err
		}
		raw, err := r.Skip()
		s.other = append(s.other, ShardRecord{File: key, Raw: raw})
		return err
	})
	if err != nil {
		return Shard{}, err
	}
	if !havePackages {
		return Shard{}, untrusted.Refused("the shard has no packages")
	}
	return s, nil
}

func readSection(r *untrusted.MsgpackReader, key string) ([]ShardRecord, error) {
	n, err := r.ReadMapHeader()
	if err != nil {
		return nil, err
	}
	recs := make([]ShardRecord, 0, sizeHint(n))
	seen := make(map[string]bool, sizeHint(n))
	for range n {
		file, err := r.ReadString()
		if err != nil {
			return nil, err
		}
		if seen[file] {
			return nil, untrusted.Refused(fmt.Sprintf("the shard's %s names %q twice", key, file))
		}
		seen[file] = true
		if t, err := r.Peek(); err != nil || t != untrusted.MsgpackMap {
			return nil, untrusted.Refused(fmt.Sprintf("the shard's record of %q is not a map", file))
		}
		raw, err := r.Skip()
		if err != nil {
			return nil, err
		}
		recs = append(recs, ShardRecord{File: file, Raw: raw})
	}
	return recs, nil
}

// RecordFacts are the members of a shard's record that Quader reads: what names the file and what a remote's fill is held to
// (R-CONDA-014).
type RecordFacts struct {
	Name, Version, Build string
	BuildNumber          int64
	// SHA256 and MD5 are the record's digests, as binary (CEP-16) or as hex strings (what conda's reader takes too).
	SHA256    [32]byte
	MD5       [16]byte
	HasSHA256 bool
	HasMD5    bool
	// Size is the file's size, -1 when the record names none.
	Size int64
}

// Facts reads the facts of rec. A member of another kind than these are is left unset; a record that is no map, or names a member
// twice, is Refused.
func (rec ShardRecord) Facts() (RecordFacts, error) {
	r, err := untrusted.NewMsgpackReader(rec.Raw, untrusted.Limits{})
	if err != nil {
		return RecordFacts{}, err
	}
	f := RecordFacts{Size: -1}
	err = eachMember(r, "record of "+rec.File, func(key string) error { return f.read(r, key) })
	return f, err
}

func (f *RecordFacts) read(r *untrusted.MsgpackReader, key string) error {
	t, err := r.Peek()
	if err != nil {
		return err
	}
	switch {
	case t == untrusted.MsgpackString && (key == "name" || key == "version" || key == "build"):
		s, err := r.ReadString()
		switch key {
		case "name":
			f.Name = s
		case "version":
			f.Version = s
		default:
			f.Build = s
		}
		return err
	case t == untrusted.MsgpackInt && (key == "build_number" || key == "size"):
		n, err := r.ReadInt()
		if key == "size" {
			f.Size = n
		} else {
			f.BuildNumber = n
		}
		return err
	case key == "sha256":
		return readDigest(r, t, f.SHA256[:], &f.HasSHA256)
	case key == "md5":
		return readDigest(r, t, f.MD5[:], &f.HasMD5)
	}
	_, err = r.Skip()
	return err
}

// readDigest reads a digest written as binary of its length or as a hex string; another value leaves it unset.
func readDigest(r *untrusted.MsgpackReader, t untrusted.MsgpackType, to []byte, has *bool) error {
	switch t {
	case untrusted.MsgpackBin:
		b, err := r.ReadBin()
		if err == nil && len(b) == len(to) {
			copy(to, b)
			*has = true
		}
		return err
	case untrusted.MsgpackString:
		s, err := r.ReadString()
		if err == nil && len(s) == hex.EncodedLen(len(to)) {
			_, herr := hex.Decode(to, []byte(s))
			*has = herr == nil
		}
		return err
	}
	_, err := r.Skip()
	return err
}

// sizeHint is what a reader allocates ahead for a map of n entries: a declared count past it grows as entries are read, so a count a
// document declares never allocates more than the entries it holds.
func sizeHint(n int) int { return min(n, 1<<12) }

// openMsgpack decompresses a document within l's document bound and checks it. The bytes are in memory, so a failure to read them is
// a stream that is no Zstandard, Refused.
func openMsgpack(ctx context.Context, compressed []byte, l untrusted.Limits) (*untrusted.MsgpackReader, error) {
	zr, err := untrusted.NewZstdReaderMax(ctx, bytes.NewReader(compressed), untrusted.DefaultLimits().Tighten(l).Bound())
	if err != nil {
		return nil, err
	}
	r, err := untrusted.DecodeMsgpack(zr, l)
	var e *errs.Error
	if err != nil && !errors.As(err, &e) {
		return nil, untrusted.Refused("the document is not a valid Zstandard stream", errs.WithCause(err))
	}
	return r, err
}

// eachMember reads a map with string keys, each named once, and calls fn at each key with the reader at the key's value; fn reads or
// skips the value.
func eachMember(r *untrusted.MsgpackReader, what string, fn func(key string) error) error {
	if t, err := r.Peek(); err != nil || t != untrusted.MsgpackMap {
		return untrusted.Refused(fmt.Sprintf("the %s is not a map", what))
	}
	n, err := r.ReadMapHeader()
	if err != nil {
		return err
	}
	seen := make(map[string]bool, sizeHint(n))
	for range n {
		if t, err := r.Peek(); err != nil || t != untrusted.MsgpackString {
			return untrusted.Refused(fmt.Sprintf("a key of the %s is not a string", what))
		}
		key, err := r.ReadString()
		if err != nil {
			return err
		}
		if seen[key] {
			return untrusted.Refused(fmt.Sprintf("the %s names %q twice", what, key))
		}
		seen[key] = true
		if err := fn(key); err != nil {
			return err
		}
	}
	return nil
}
