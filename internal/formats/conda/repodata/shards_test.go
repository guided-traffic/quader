package repodata_test

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// richShard is conda-forge's shard of the name rich in noarch, fetched once on 2026-12-17 from
// https://conda.anaconda.org/conda-forge/noarch/03aa041015bec7d786a3de8a228d3be1d051fdf3be960766fe03274e95583978.msgpack.zst, the hash
// conda-forge's noarch/repodata_shards.msgpack.zst named for rich that day: 4,316 bytes, its SHA-256 its name, 56 records.
const richShard = "03aa041015bec7d786a3de8a228d3be1d051fdf3be960766fe03274e95583978"

func richBytes(t testing.TB) []byte {
	t.Helper()
	b, err := os.ReadFile(filepath.Join("testdata", richShard+".msgpack.zst"))
	if err != nil {
		t.Fatal(err)
	}
	return b
}

func mustHex(t testing.TB, s string) []byte {
	t.Helper()
	b, err := hex.DecodeString(s)
	if err != nil {
		t.Fatal(err)
	}
	return b
}

// TestR_CONDA_006_TheRichShardOfCondaForge: a shard that conda-forge's indexer wrote is read: its sections, a record's facts as
// conda-forge's index lists them; written again it gives the same bytes whatever the order of its records, and reads back with every
// record's bytes as conda-forge wrote them. Unit tier, the golden of 4,316 bytes, milliseconds.
func TestR_CONDA_006_TheRichShardOfCondaForge(t *testing.T) {
	data := richBytes(t)
	if sum := sha256.Sum256(data); hex.EncodeToString(sum[:]) != richShard || len(data) != 4316 {
		t.Fatalf("the golden is %d bytes, SHA-256 %x", len(data), sum)
	}
	s, err := repodata.ReadShard(t.Context(), data, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(s.Packages) != 21 || len(s.Conda) != 35 {
		t.Fatalf("%d .tar.bz2 and %d .conda records, want 21 and 35", len(s.Packages), len(s.Conda))
	}
	i := slices.IndexFunc(s.Packages, func(r repodata.ShardRecord) bool { return r.File == "rich-10.15.2-pyhd8ed1ab_1.tar.bz2" })
	if i < 0 {
		t.Fatal("rich-10.15.2-pyhd8ed1ab_1.tar.bz2 is not in packages")
	}
	f, err := s.Packages[i].Facts()
	if err != nil {
		t.Fatal(err)
	}
	if f.Name != "rich" || f.Version != "10.15.2" || f.Build != "pyhd8ed1ab_1" || f.BuildNumber != 1 || f.Size != 153963 ||
		!f.HasSHA256 || hex.EncodeToString(f.SHA256[:]) != "a38347390191fd3e60b17204f2f6470a013ec8753e1c2e8c9a892683f59c3e40" ||
		!f.HasMD5 || hex.EncodeToString(f.MD5[:]) != "2456071b5d040cba000f72ced5c72032" {
		t.Fatalf("facts %+v", f)
	}

	t.Run("R-CONDA-006 written again: the same bytes in any order, every record as conda-forge wrote it", func(t *testing.T) {
		out, hash, err := repodata.WriteShard(s)
		if err != nil {
			t.Fatal(err)
		}
		rev := repodata.Shard{Packages: slices.Clone(s.Packages), Conda: slices.Clone(s.Conda)}
		slices.Reverse(rev.Packages)
		slices.Reverse(rev.Conda)
		out2, hash2, _ := repodata.WriteShard(rev)
		if !bytes.Equal(out, out2) || hash != hash2 || hash != sha256.Sum256(out) {
			t.Fatal("the same records in another order give other bytes")
		}
		back, err := repodata.ReadShard(t.Context(), out, untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if !sameRecords(back.Packages, s.Packages) || !sameRecords(back.Conda, s.Conda) {
			t.Fatal("a record changed on the way")
		}
	})

	t.Run("R-CONDA-005 a record Quader encodes writes every member as conda-forge's shard does", func(t *testing.T) {
		for _, rec := range append(slices.Clone(s.Packages), s.Conda...) {
			theirs := membersOf(t, rec.Raw)
			ours, err := repodata.EncodeRecord(recordFrom(t, rec))
			if err != nil {
				t.Fatal(err)
			}
			mine := membersOf(t, ours)
			if len(mine) != len(theirs) {
				t.Fatalf("%s: %d members, conda-forge %d", rec.File, len(mine), len(theirs))
			}
			for k, v := range theirs {
				if !bytes.Equal(mine[k], v) {
					t.Errorf("%s: %s is %x, conda-forge %x", rec.File, k, mine[k], v)
				}
			}
		}
	})
}

func sameRecords(a, b []repodata.ShardRecord) bool {
	key := func(r repodata.ShardRecord) string { return r.File + "\x00" + string(r.Raw) }
	x, y := make([]string, len(a)), make([]string, len(b))
	for i := range a {
		x[i] = key(a[i])
	}
	for i := range b {
		y[i] = key(b[i])
	}
	slices.Sort(x)
	slices.Sort(y)
	return slices.Equal(x, y)
}

// membersOf is a record's members as their MessagePack bytes.
func membersOf(t *testing.T, raw []byte) map[string][]byte {
	t.Helper()
	r, err := untrusted.NewMsgpackReader(raw, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	n, err := r.ReadMapHeader()
	if err != nil {
		t.Fatal(err)
	}
	out := map[string][]byte{}
	for range n {
		k, err := r.ReadString()
		if err != nil {
			t.Fatal(err)
		}
		v, _ := r.Skip()
		out[k] = v
	}
	return out
}

// recordFrom makes the record conda-forge's shard describes as Quader makes one from a file: index.json's members, run_exports and the
// digests.
func recordFrom(t *testing.T, rec repodata.ShardRecord) condapkg.Record {
	t.Helper()
	f, err := rec.Facts()
	if err != nil {
		t.Fatal(err)
	}
	index := map[string]json.RawMessage{}
	var runExports json.RawMessage
	for k, v := range membersOf(t, rec.Raw) {
		switch k {
		case "md5", "sha256", "size":
		case "run_exports":
			runExports = jsonOf(t, v)
		default:
			index[k] = jsonOf(t, v)
		}
	}
	doc, _ := json.Marshal(index)
	ix, err := condapkg.ParseIndex(doc, untrusted.Limits{})
	if err != nil {
		t.Fatalf("%s: %v", rec.File, err)
	}
	return condapkg.Record{Index: ix, RunExports: runExports, Digests: condapkg.Digests{MD5: f.MD5, SHA256: f.SHA256, Size: f.Size}}
}

// jsonOf is the JSON of a MessagePack value of the kinds a record holds, members in their order.
func jsonOf(t *testing.T, raw []byte) json.RawMessage {
	t.Helper()
	r, err := untrusted.NewMsgpackReader(raw, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	var b bytes.Buffer
	writeJSON(t, r, &b)
	return b.Bytes()
}

func writeJSON(t *testing.T, r *untrusted.MsgpackReader, b *bytes.Buffer) {
	typ, _ := r.Peek()
	switch typ {
	case untrusted.MsgpackString:
		s, _ := r.ReadString()
		v, _ := json.Marshal(s)
		b.Write(v)
	case untrusted.MsgpackInt:
		n, _ := r.ReadInt()
		b.WriteString(strconv.FormatInt(n, 10))
	case untrusted.MsgpackNil:
		_, _ = r.Skip()
		b.WriteString("null")
	case untrusted.MsgpackArray, untrusted.MsgpackMap:
		n, _ := r.ReadArrayHeader()
		open, close := "[", "]"
		if typ == untrusted.MsgpackMap {
			n, _ = r.ReadMapHeader()
			open, close = "{", "}"
		}
		b.WriteString(open)
		for i := range n {
			if i > 0 {
				b.WriteByte(',')
			}
			if typ == untrusted.MsgpackMap {
				writeJSON(t, r, b)
				b.WriteByte(':')
			}
			writeJSON(t, r, b)
		}
		b.WriteString(close)
	default:
		t.Fatalf("a record holds a %v", typ)
	}
}

// TestR_CONDA_006_AShardFromQuadersRecords: the shard of a name is written from the records Quader keeps, md5 and sha256 as binary and
// run_exports in it, the same bytes whatever the order of the records, and read back to the digests it was written with. Unit tier,
// three records of a few hundred bytes, milliseconds.
func TestR_CONDA_006_AShardFromQuadersRecords(t *testing.T) {
	rec := func(version, build string, n byte) condapkg.Record {
		ix, err := condapkg.ParseIndex([]byte(`{"version":"`+version+`","name":"acme-hello","build":"`+build+`","build_number":0,`+
			`"subdir":"noarch","noarch":"python","depends":["python >=3.8"],"timestamp":1765929600000,"license":"MIT"}`), untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		return condapkg.Record{
			Index: ix, RunExports: json.RawMessage(`{"weak":["acme-hello >=` + version + `"]}`),
			Digests: condapkg.Digests{MD5: [16]byte{n}, SHA256: [32]byte{n}, Size: 1000 + int64(n)},
		}
	}
	encode := func(file string, r condapkg.Record) repodata.ShardRecord {
		raw, err := repodata.EncodeRecord(r)
		if err != nil {
			t.Fatal(err)
		}
		return repodata.ShardRecord{File: file, Raw: raw}
	}
	a := encode("acme-hello-1.0.0-py_0.conda", rec("1.0.0", "py_0", 1))
	b := encode("acme-hello-1.1.0-py_0.conda", rec("1.1.0", "py_0", 2))
	c := encode("acme-hello-1.0.0-py_0.tar.bz2", rec("1.0.0", "py_0", 3))
	one, h1, err := repodata.WriteShard(repodata.Shard{Packages: []repodata.ShardRecord{c}, Conda: []repodata.ShardRecord{a, b}})
	if err != nil {
		t.Fatal(err)
	}
	two, h2, _ := repodata.WriteShard(repodata.Shard{Packages: []repodata.ShardRecord{c}, Conda: []repodata.ShardRecord{b, a}})
	if !bytes.Equal(one, two) || h1 != h2 {
		t.Fatal("the same records in another order give other bytes")
	}
	members := membersOf(t, a.Raw)
	var keys []string
	for k := range members {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	if got := len(keys); got != 13 || members["sha256"][0] != 0xc4 || members["md5"][0] != 0xc4 || members["run_exports"][0] != 0x81 {
		t.Fatalf("members %v: sha256 %x, run_exports %x", keys, members["sha256"], members["run_exports"])
	}
	back, err := repodata.ReadShard(t.Context(), one, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if len(back.Packages) != 1 || len(back.Conda) != 2 || back.Conda[0].File != "acme-hello-1.0.0-py_0.conda" {
		t.Fatalf("read back %+v", back)
	}
	f, _ := back.Conda[1].Facts()
	if f.Version != "1.1.0" || f.SHA256 != [32]byte{2} || f.MD5 != [16]byte{2} || f.Size != 1002 {
		t.Fatalf("facts %+v", f)
	}
	if _, _, err := repodata.WriteShard(repodata.Shard{Packages: []repodata.ShardRecord{a}}); err == nil {
		t.Error("a .conda record in packages was written")
	}
	if _, _, err := repodata.WriteShard(repodata.Shard{Conda: []repodata.ShardRecord{a, a}}); err == nil {
		t.Error("a record listed twice was written")
	}
}

// TestR_CONDA_006_TheShardIndex: Quader's shard index is written with its keys sorted and read back; created_at is the caller's and
// left out when zero; the same index gives the same bytes. An index in conda-forge's order of keys is read, and one that names a name
// twice, a hash of the wrong length or no shards is refused, one past its bound too large. Unit tier, documents under 1 KB, milliseconds.
func TestR_CONDA_006_TheShardIndex(t *testing.T) {
	at := time.Date(2026, 12, 17, 12, 6, 18, 0, time.FixedZone("CET", 3600))
	ix := repodata.ShardIndex{
		Info:   repodata.IndexInfo{Subdir: "noarch", CreatedAt: at},
		Shards: map[string][32]byte{"rich": {1}, "acme-hello": {2}, "_go_select": {3}},
	}
	one, err := repodata.WriteShardIndex(ix)
	if err != nil {
		t.Fatal(err)
	}
	two, _ := repodata.WriteShardIndex(ix)
	if !bytes.Equal(one, two) {
		t.Fatal("the same index gives other bytes")
	}
	back, err := repodata.ReadShardIndex(t.Context(), one, untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if back.Info.Subdir != "noarch" || !back.Info.CreatedAt.Equal(at) || back.Info.BaseURL != "" || len(back.Shards) != 3 || back.Shards["rich"] != [32]byte{1} {
		t.Fatalf("read back %+v", back)
	}
	plain := decompress(t, one)
	if n := ix.PlainBytes(); n < int64(len(plain)) || n > int64(len(plain))+128 {
		t.Errorf("PlainBytes says %d of an index of %d bytes", n, len(plain))
	}
	if want := "83a4696e666f84a8626173655f75726ca0aa637265617465645f6174b4323032362d31322d31375431313a30363a31385a"; hex.EncodeToString(plain[:len(want)/2]) != want {
		t.Fatalf("the index begins %x, want {info: {base_url: \"\", created_at: \"2026-12-17T11:06:18Z\", …", plain[:48])
	}
	noTime, _ := repodata.WriteShardIndex(repodata.ShardIndex{Info: repodata.IndexInfo{Subdir: "linux-64"}})
	if p := decompress(t, noTime); !bytes.HasPrefix(p, mustHex(t, "83a4696e666f83")) {
		t.Fatalf("an index without created_at begins %x", p[:8])
	}

	t.Run("R-CONDA-006 conda-forge's order of keys and members Quader does not know", func(t *testing.T) {
		var w untrusted.MsgpackWriter
		w.MapHeader(4)
		w.String("version")
		w.Int(1)
		w.String("info")
		w.MapHeader(5)
		w.String("base_url")
		w.String("https://example.org/files/")
		w.String("shards_base_url")
		w.String("./shards/")
		w.String("created_at")
		w.String("2026-12-17T12:06:18Z")
		w.String("subdir")
		w.String("linux-64")
		w.String("repodata_revisions")
		w.MapHeader(0)
		w.String("shards")
		w.MapHeader(1)
		w.String("rich")
		w.Bin(make([]byte, 32))
		w.String("v3")
		w.ArrayHeader(0)
		got, err := repodata.ReadShardIndex(t.Context(), compress(t, w.Bytes()), untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if got.Info.BaseURL != "https://example.org/files/" || got.Info.ShardsBaseURL != "./shards/" || got.Info.Subdir != "linux-64" || len(got.Shards) != 1 {
			t.Fatalf("read %+v", got)
		}
	})

	t.Run("R-ARCH-028 an index Quader refuses", func(t *testing.T) {
		index := func(shards func(w *untrusted.MsgpackWriter)) []byte {
			var w untrusted.MsgpackWriter
			w.MapHeader(2)
			w.String("info")
			w.MapHeader(0)
			w.String("shards")
			shards(&w)
			return compress(t, w.Bytes())
		}
		for name, doc := range map[string][]byte{
			"a hash of 31 bytes": index(func(w *untrusted.MsgpackWriter) { w.MapHeader(1); w.String("a"); w.Bin(make([]byte, 31)) }),
			"a name twice": index(func(w *untrusted.MsgpackWriter) {
				w.MapHeader(2)
				w.String("a")
				w.Bin(make([]byte, 32))
				w.String("a")
				w.Bin(make([]byte, 32))
			}),
			"a hash as a string": index(func(w *untrusted.MsgpackWriter) { w.MapHeader(1); w.String("a"); w.String("00") }),
			"shards as a list":   index(func(w *untrusted.MsgpackWriter) { w.ArrayHeader(0) }),
			"no shards":          compress(t, mustHex(t, "81a4696e666f80")),
			"info twice":         compress(t, mustHex(t, "83a4696e666f80a4696e666f80a673686172647380")),
			"not MessagePack":    compress(t, []byte{0xc1}),
			"not Zstandard":      []byte("{}"),
		} {
			if _, err := repodata.ReadShardIndex(t.Context(), doc, untrusted.Limits{}); !untrusted.IsRefused(err) {
				t.Errorf("%s: %v, want refused", name, err)
			}
		}
		if _, err := repodata.ReadShardIndex(t.Context(), one, untrusted.Limits{DocumentBytes: 64}); !untrusted.IsTooLarge(err) {
			t.Errorf("an index past the document bound: %v", err)
		}
		bomb := compress(t, append(mustHex(t, "c6000f4240"), make([]byte, 1_000_000)...)) // a bin of 1 MB in about 50 bytes
		if _, err := repodata.ReadShardIndex(t.Context(), bomb, untrusted.Limits{DocumentBytes: 64 << 10}); !untrusted.IsTooLarge(err) {
			t.Errorf("an index that decompresses past the bound: %v", err)
		}
	})
}

// TestR_CONDA_012_TheUpstreamBasesAreRewritten: a remote passes its upstream's shard index with base_url and shards_base_url set to "",
// without the channels it tells a client to read as well, and every other byte as it came, and keeps the bases it read (Q-CONDA-8,
// Q-CONDA-83). Unit tier, documents under 1 KB, milliseconds.
func TestR_CONDA_012_TheUpstreamBasesAreRewritten(t *testing.T) {
	var detectors string // the channel's virtual_package_detectors, which pass (Q-CONDA-87); none while empty
	doc := func(base, shards string, relations ...string) []byte {
		var w untrusted.MsgpackWriter
		w.MapHeader(3)
		w.String("version")
		w.Int(1)
		w.String("info")
		n := 4 + len(relations)
		if detectors != "" {
			n++
		}
		w.MapHeader(n)
		w.String("base_url")
		w.String(base)
		for _, r := range relations {
			w.String("channel_relations")
			if err := w.JSON([]byte(r), untrusted.Limits{}); err != nil {
				t.Fatal(err)
			}
		}
		if detectors != "" {
			w.String("virtual_package_detectors")
			if err := w.JSON([]byte(detectors), untrusted.Limits{}); err != nil {
				t.Fatal(err)
			}
		}
		w.String("shards_base_url")
		w.String(shards)
		w.String("created_at")
		w.String("2026-12-17T12:06:18Z")
		w.String("subdir")
		w.String("noarch")
		w.String("shards")
		w.MapHeader(1)
		w.String("rich")
		w.Bin(mustHex(t, richShard))
		return w.Bytes()
	}
	got, info, err := repodata.RewriteIndexBases(doc("https://files.example.org/noarch/", "https://shards.example.org/"), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	if !bytes.Equal(got, doc("", "")) {
		t.Fatalf("rewritten\n%x\nwant\n%x", got, doc("", ""))
	}
	if info.BaseURL != "https://files.example.org/noarch/" || info.ShardsBaseURL != "https://shards.example.org/" || info.Subdir != "noarch" {
		t.Fatalf("the upstream's info %+v", info)
	}
	for _, c := range []struct{ relations, detectors string }{
		{`{"base":"../sib","overrides":"../.."}`, ""},
		{`"../sib"`, ""},
		{`7`, ""},
		{`null`, ""},
		{`{"base":"../sib"}`, `{"acme-detect":["__acme","__acme_abi"]}`},
	} {
		r := c.relations
		detectors = c.detectors
		related := doc("", "", r)
		got, info, err := repodata.RewriteIndexBases(related, untrusted.Limits{})
		if err != nil || !info.Relations || !bytes.Equal(got, doc("", "")) {
			t.Errorf("relations of %s: %+v, %v, rewritten\n%x", r, info, err, got)
		}
		ix, err := repodata.ReadShardIndex(t.Context(), compress(t, related), untrusted.Limits{})
		if err != nil {
			t.Fatal(err)
		}
		if ours, err := repodata.WriteShardIndex(ix); err != nil || bytes.Contains(decompress(t, ours), []byte("relations")) ||
			bytes.Contains(decompress(t, ours), []byte("detectors")) {
			t.Errorf("an index Quader writes of one with relations of %s: %v", r, err)
		}
	}
	detectors = ""
	if _, _, err := repodata.RewriteIndexBases(doc("", "", `1`, `2`), untrusted.Limits{}); !untrusted.IsRefused(err) {
		t.Errorf("relations named twice: %v", err)
	}
	if _, _, err := repodata.RewriteIndexBases(doc("", "")[:20], untrusted.Limits{}); !untrusted.IsRefused(err) {
		t.Fatalf("a document cut short: %v", err)
	}
}

// TestR_CONDA_008_AShardIsWrittenOnlyAsFarAsItIsRead: WriteShardWithin writes the shard WriteShard writes, up to the last byte and the last
// value ReadShard takes of it, and refuses the next one with the limit it met. A record of conda-forge's rich weighs far less than either
// default limit by a factor no real name comes near. Unit tier, the golden's 56 records, milliseconds.
func TestR_CONDA_008_AShardIsWrittenOnlyAsFarAsItIsRead(t *testing.T) {
	s, err := repodata.ReadShard(t.Context(), richBytes(t), untrusted.Limits{})
	if err != nil {
		t.Fatal(err)
	}
	whole, sum, err := repodata.WriteShard(s)
	if err != nil {
		t.Fatal(err)
	}
	plain := decompress(t, whole)
	values, err := untrusted.MsgpackValues(plain)
	if err != nil {
		t.Fatal(err)
	}
	records := len(s.Packages) + len(s.Conda)
	if size, n := len(plain)/records, values/records; size > 512 || n > 40 {
		t.Errorf("a record weighs %d bytes and %d values", size, n)
	}
	for _, c := range []struct {
		name string
		l    untrusted.Limits
		full *repodata.ShardFull
	}{
		{"the defaults", untrusted.Limits{}, nil},
		{"every byte", untrusted.Limits{DocumentBytes: int64(len(plain))}, nil},
		{"one byte less", untrusted.Limits{DocumentBytes: int64(len(plain)) - 1}, &repodata.ShardFull{Limit: int64(len(plain)) - 1}},
		{"every value", untrusted.Limits{JSONMembers: values}, nil},
		{"one value less", untrusted.Limits{JSONMembers: values - 1}, &repodata.ShardFull{Limit: int64(values) - 1, Values: true}},
	} {
		got, gotSum, err := repodata.WriteShardWithin(s, c.l)
		_, readErr := repodata.ReadShard(t.Context(), whole, c.l)
		if c.full == nil {
			if err != nil || readErr != nil || !bytes.Equal(got, whole) || gotSum != sum {
				t.Errorf("%s: written %v, read %v", c.name, err, readErr)
			}
			continue
		}
		var full *repodata.ShardFull
		if !errors.As(err, &full) || *full != *c.full || got != nil || !untrusted.IsTooLarge(readErr) {
			t.Errorf("%s: written %v, want %v; read %v", c.name, err, c.full, readErr)
		}
	}
}

func compress(t testing.TB, b []byte) []byte {
	t.Helper()
	out, err := repodata.Compress(b)
	if err != nil {
		t.Fatal(err)
	}
	return out
}

func decompress(t testing.TB, b []byte) []byte {
	t.Helper()
	r, err := untrusted.NewZstdReaderMax(t.Context(), bytes.NewReader(b), 1<<20)
	if err != nil {
		t.Fatal(err)
	}
	var out bytes.Buffer
	if _, err := out.ReadFrom(r); err != nil {
		t.Fatal(err)
	}
	return out.Bytes()
}

// FuzzR_CONDA_006_ReadShard: the shard and shard index readers end every input with a value or an error, and never panic.
func FuzzR_CONDA_006_ReadShard(f *testing.F) {
	f.Add(decompress(f, richBytes(f)))
	f.Add(mustHex(f, "82a4696e666f80a673686172647380"))
	f.Fuzz(func(t *testing.T, plain []byte) {
		doc := compress(t, plain)
		if s, err := repodata.ReadShard(t.Context(), doc, untrusted.Limits{JSONMembers: 100_000}); err == nil {
			for _, r := range append(s.Packages, s.Conda...) {
				_, _ = r.Facts()
			}
		}
		_, _ = repodata.ReadShardIndex(t.Context(), doc, untrusted.Limits{JSONMembers: 100_000})
		_, _, _ = repodata.RewriteIndexBases(plain, untrusted.Limits{JSONMembers: 100_000})
	})
}
