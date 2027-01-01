package condatest

import (
	"bytes"
	"context"
	"crypto/md5" //nolint:gosec // G501: a conda record names the MD5 of its file; the test channel computes it, nothing is protected by it
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"io"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Channel is a conda channel as an upstream serves it, built from specs: per subdir a shard index, a shard per name, repodata.json and
// repodata.json.zst, and the package files, each by its path below the channel's URL. The kit's remote and the counting stub of the
// integration tests serve it.
type Channel struct {
	// Docs are the indexes by path: <subdir>/repodata_shards.msgpack.zst, <subdir>/repodata.json and <subdir>/repodata.json.zst.
	Docs map[string][]byte
	// Shards are the shards by the path a client asks Quader for: <subdir>/<hex>.msgpack.zst.
	Shards map[string][]byte
	// Files are the package files by path: <subdir>/<file>.
	Files map[string][]byte
	// Hashes are each name's shard hash by <subdir>/<name>, in hex.
	Hashes map[string]string
}

// ChannelOptions shape a channel.
type ChannelOptions struct {
	// BaseURL and ShardsBaseURL are the bases the shard indexes name (CEP-15, CEP-16), each followed by the subdir and a slash; ""
	// for none.
	BaseURL, ShardsBaseURL string
	// Records edits a file's classic record before it is written into the indexes (a size or a sha256 the file does not have); nil
	// keeps every record as the file is. The record is a compact JSON object of condapkg's classic form.
	Records func(path string, rec *condapkg.Record)
	// Unlisted are paths of files the indexes leave out: the channel serves them, no record names them.
	Unlisted []string
	// Foreign makes a name's shard hold the record of another package in place of its own, as an upstream whose shard lists a record of
	// another name than its own (formats/conda.md Q-CONDA-42): by <subdir>/<name>.
	Foreign map[string]Spec
	// Relations is the member channel_relations of every index's info, the classic and the shard index alike (CEP 42): the channels a
	// client is told to read beside this one, as JSON of any kind; nil writes none.
	Relations json.RawMessage
}

// NewChannel builds the channel of the specs; a spec that does not build or read panics, as a test's fixture would fail anyway.
func NewChannel(specs []Spec, o ChannelOptions) *Channel {
	c := &Channel{Docs: map[string][]byte{}, Shards: map[string][]byte{}, Files: map[string][]byte{}, Hashes: map[string]string{}}
	type entry struct {
		file string
		rec  condapkg.Record
	}
	bySubdir := map[string][]entry{}
	for _, s := range specs {
		sub := s.Subdir
		if sub == "" {
			sub = "noarch"
		}
		body := Build(s)
		path := sub + "/" + FileName(s)
		c.Files[path] = body
		if slices.Contains(o.Unlisted, path) {
			continue
		}
		rec := record(body, FileName(s), sub)
		if o.Records != nil {
			o.Records(path, &rec)
		}
		bySubdir[sub] = append(bySubdir[sub], entry{file: FileName(s), rec: rec})
	}
	for sub, es := range bySubdir {
		slices.SortFunc(es, func(a, b entry) int { return compareStrings(a.file, b.file) })
		var classic bytes.Buffer
		w := repodata.NewWriter(&classic, sub)
		byName := map[string]*repodata.Shard{}
		for _, e := range es {
			must(w.Add(condapkg.Conda, e.file, e.rec.ClassicJSON()))
			raw, err := repodata.EncodeRecord(e.rec)
			must(err)
			s := byName[e.rec.Index.Name]
			if s == nil {
				s = &repodata.Shard{}
				byName[e.rec.Index.Name] = s
			}
			s.Conda = append(s.Conda, repodata.ShardRecord{File: e.file, Raw: raw})
		}
		for key, other := range o.Foreign {
			if ksub, name, ok := cutLast(key); ok && ksub == sub && byName[name] != nil {
				rec := record(Build(other), FileName(other), sub)
				raw, err := repodata.EncodeRecord(rec)
				must(err)
				byName[name] = &repodata.Shard{Conda: []repodata.ShardRecord{{File: FileName(other), Raw: raw}}}
			}
		}
		must(w.Close())
		doc := relate(classic.Bytes(), o.Relations)
		c.Docs[sub+"/repodata.json"] = doc
		zst, err := repodata.Compress(doc)
		must(err)
		c.Docs[sub+"/repodata.json.zst"] = zst
		ix := repodata.ShardIndex{
			Info: repodata.IndexInfo{
				Subdir: sub, BaseURL: below(o.BaseURL, sub), ShardsBaseURL: below(o.ShardsBaseURL, sub),
				CreatedAt: time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC),
			},
			Shards: map[string][32]byte{},
		}
		for name, s := range byName {
			body, sum, err := repodata.WriteShard(*s)
			must(err)
			ix.Shards[name] = sum
			c.Hashes[sub+"/"+name] = hex.EncodeToString(sum[:])
			c.Shards[sub+"/"+hex.EncodeToString(sum[:])+".msgpack.zst"] = body
		}
		index, err := repodata.WriteShardIndex(ix)
		must(err)
		c.Docs[sub+"/repodata_shards.msgpack.zst"] = relateShards(index, o.Relations)
	}
	return c
}

// The codecs of an index write no relations, as no index of Quader's names another channel, so an upstream's are put into the bytes the
// codecs wrote: behind the brace of the classic index's info, behind the header of the shard index's.

// relate is the classic index doc with the relations as the first member of its info.
func relate(doc []byte, relations json.RawMessage) []byte {
	const head = `{"info":{`
	if relations == nil {
		return doc
	}
	return slices.Concat([]byte(head+`"channel_relations":`), relations, []byte(","), doc[len(head):])
}

// relateShards is the compressed shard index doc with the relations as the first member of its info.
func relateShards(doc []byte, relations json.RawMessage) []byte {
	if relations == nil {
		return doc
	}
	r, err := untrusted.NewZstdReaderMax(context.Background(), bytes.NewReader(doc), untrusted.DefaultLimits().Bound())
	must(err)
	plain, err := io.ReadAll(r)
	must(err)
	at := len("\x83\xa4info") // a map of three, whose first key is info; the byte behind it counts the info's members
	var w untrusted.MsgpackWriter
	w.String("channel_relations")
	must(w.JSON(relations, untrusted.Limits{}))
	out, err := repodata.Compress(slices.Concat(plain[:at], []byte{plain[at] + 1}, w.Bytes(), plain[at+1:]))
	must(err)
	return out
}

// ShardPath is the path of name's shard in subdir.
func (c *Channel) ShardPath(subdir, name string) string {
	return subdir + "/" + c.Hashes[subdir+"/"+name] + ".msgpack.zst"
}

// record is the record of a package file as conda-index writes it.
func record(body []byte, file, subdir string) condapkg.Record {
	f, err := condapkg.ParseFileName(file)
	must(err)
	p, err := condapkg.Read(context.Background(), source(body), f, subdir, untrusted.DefaultLimits())
	must(err)
	rec, err := p.NewRecord(condapkg.Digests{MD5: md5.Sum(body), SHA256: sha256.Sum256(body), Size: int64(len(body))}) //nolint:gosec // see the import
	must(err)
	return rec
}

// source is a package file in memory as condapkg.Read takes it.
type source []byte

func (s source) Size() int64                    { return int64(len(s)) }
func (s source) Open() (io.ReadCloser, error)   { return io.NopCloser(bytes.NewReader(s)), nil }
func (s source) ReaderAt() (io.ReaderAt, error) { return bytes.NewReader(s), nil }
func compareStrings(a, b string) int            { return strings.Compare(a, b) }

// below is the base of a subdir: base followed by the subdir, "" for none.
func below(base, subdir string) string {
	if base == "" {
		return ""
	}
	return base + subdir + "/"
}

// cutLast splits "<subdir>/<name>" at its last slash.
func cutLast(key string) (string, string, bool) {
	i := strings.LastIndexByte(key, '/')
	if i < 0 {
		return "", "", false
	}
	return key[:i], key[i+1:], true
}

func must(err error) {
	if err != nil {
		panic("condatest: " + err.Error())
	}
}
