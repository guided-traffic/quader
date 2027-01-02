package conda

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/url"
	"os"
	"slices"
	"strconv"
	"strings"
	"testing"
	"testing/iotest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conda/condatest"
	"github.com/guided-traffic/quader/internal/formats/conda/repodata"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/proxy"
	"github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/workmem"
)

// What the remote decides without a stack: where a shard index sends a client and the remote, what a classic index and a shard are held
// to, and the gate's hand-off to its fetch. The integration area condaremote shows the same through the engine.

func TestR_CONDA_012_ShardIndexBasesResolveBelowTheUpstream(t *testing.T) {
	up, _ := url.Parse("https://conda.example.test/acme/")
	for _, c := range []struct{ base, want string }{
		{"", "https://conda.example.test/acme/noarch/a.conda"},
		{"../pkgs/noarch/", "https://conda.example.test/acme/pkgs/noarch/a.conda"},
		{"https://cdn.example.test/acme/noarch/", "https://cdn.example.test/acme/noarch/a.conda"},
		{"ftp://cdn.example.test/", ""},
		{"https:///noarch/", ""},
	} {
		got, err := belowBase(up, "noarch", c.base, "a.conda")
		switch {
		case c.want == "" && err == nil:
			t.Errorf("the base %q gave %s, want a refusal", c.base, got)
		case c.want == "":
			if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed {
				t.Errorf("the base %q: %v, want a 502", c.base, err)
			}
		case err != nil || got.String() != c.want:
			t.Errorf("the base %q gave %v, %v; want %s", c.base, got, err, c.want)
		}
	}
}

func TestR_CONDA_012_AServedShardIndexNamesNoBase(t *testing.T) {
	spec := condatest.Spec{Name: "acme-a", Version: "1.0", Build: "py_0", Noarch: "python"}
	based := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{
		BaseURL: "https://cdn.example.test/pkgs/", ShardsBaseURL: "https://cdn.example.test/shards/",
	}).Docs["noarch/repodata_shards.msgpack.zst"]
	out, err := rewriteIndex(t.Context(), workmem.NewMeter(t.Context(), 1), based)
	if err != nil {
		t.Fatal(err)
	}
	ix, err := repodata.ReadShardIndex(t.Context(), out, shardLimits())
	if err != nil {
		t.Fatal(err)
	}
	if ix.Info.BaseURL != "" || ix.Info.ShardsBaseURL != "" {
		t.Errorf("the rewritten index names %q and %q", ix.Info.BaseURL, ix.Info.ShardsBaseURL)
	}
	orig, _ := repodata.ReadShardIndex(t.Context(), based, shardLimits())
	if ix.Shards[spec.Name] != orig.Shards[spec.Name] {
		t.Errorf("the rewrite changed a shard's hash")
	}
	plain := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{}).Docs["noarch/repodata_shards.msgpack.zst"]
	if out, err := rewriteIndex(t.Context(), workmem.NewMeter(t.Context(), 1), plain); err != nil || !bytes.Equal(out, plain) {
		t.Errorf("an index without bases was not served as stored: %v", err)
	}
	related := condatest.NewChannel([]condatest.Spec{spec}, condatest.ChannelOptions{
		Relations: json.RawMessage(`{"base":"../sib"}`),
	}).Docs["noarch/repodata_shards.msgpack.zst"]
	if out, err := rewriteIndex(t.Context(), workmem.NewMeter(t.Context(), 1), related); err != nil || bytes.Equal(related, plain) || !bytes.Equal(out, plain) {
		t.Errorf("an index without bases that names another channel was not served without the name: %v", err)
	}
}

// TestR_CONDA_013_ADocumentIsReadForRelationsOnce: a replica looks for other channels once per stored document, and an answer is never
// another document's; a stored index that cannot be read is not remembered. Unit tier, documents of about 100 bytes, microseconds.
func TestR_CONDA_013_ADocumentIsReadForRelationsOnce(t *testing.T) {
	opened := 0
	docOf := func(n byte, body string) *formats.RemoteDocument {
		return &formats.RemoteDocument{Digest: [32]byte{n}, Open: func(context.Context) (io.ReadCloser, error) {
			opened++
			return io.NopCloser(strings.NewReader(body)), nil
		}}
	}
	f := New()
	related, plain := docOf(1, `{"info":{"channel_relations":1}}`), docOf(2, `{"info":{"subdir":"noarch"}}`)
	for range 2 {
		if s, err := f.relationsOf(t.Context(), related, false); err != nil || s != (repodata.Span{From: 9, To: 30}) {
			t.Errorf("a related index: %+v, %v", s, err)
		}
		if s, err := f.relationsOf(t.Context(), plain, false); err != nil || s != (repodata.Span{}) {
			t.Errorf("a plain index: %+v, %v", s, err)
		}
	}
	if opened != 2 {
		t.Errorf("two documents were opened %d times, want once each", opened)
	}
	if _, err := f.relationsOf(t.Context(), docOf(3, `{"info":`), false); err == nil {
		t.Error("a document cut short was read")
	} else if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed {
		t.Errorf("a document cut short: %v, want a 502", err)
	}
	if _, ok := f.relations.get([32]byte{3}); ok {
		t.Error("a document that was not read is remembered")
	}
	for i := range maxRelations {
		f.relations.put([32]byte{4, byte(i), byte(i >> 8)}, repodata.Span{})
	}
	if n := len(f.relations.m); n > maxRelations {
		t.Errorf("%d documents kept, want at most %d", n, maxRelations)
	}
}

// TestR_CONDA_013_AClassicIndexNamesNoPlaceOfItsOwn: an upstream's classic index that names an address for its files, wherever a client
// could read it, is a 502 that names the gap; what names none passes. Each document is read whole and one byte at a time, so that a name
// split between two reads is found too. Unit tier, documents of about 200 bytes, microseconds.
func TestR_CONDA_013_AClassicIndexNamesNoPlaceOfItsOwn(t *testing.T) {
	const addr = `"https://cdn.example.test/pkgs/"`
	doc := func(info, record, tail string) string {
		return `{"info":{"subdir":"noarch"` + info + `},"packages":{},"packages.conda":{"a-1-0.conda":{"name":"a"` + record + `}},"repodata_version":1` + tail + `}`
	}
	for _, c := range []struct{ name, doc, at string }{
		{"no address", doc("", `,"depends":["url","base_url"],"license":"url"`, `,"removed":["b-1-0.conda"],"v3":{"whl":{}}`), ""},
		{"empty ones", doc(`,"base_url":""`, `,"url":"","urls":[ ]`, `,"v3":{"whl":{"a-1-0":{"url":null,"urls":{}}}}`), ""},
		{"BASE_URL and Url, which no client reads", doc(`,"BASE_URL":`+addr, `,"Url":`+addr, ""), ""},
		{"a base", doc(`,"base_url":`+addr, "", ""), `"base_url" ("https://cdn.example.test/pkgs/") in its member "info"`},
		{"a base beside an empty BASE_URL", doc(`,"base_url":`+addr+`,"BASE_URL":""`, "", ""), `"base_url" (`},
		{"a base spelled with an escape", doc(`,"base\u005furl":`+addr, "", ""), `"base_url" (`},
		{"base_url twice, the last empty", doc(`,"base_url":`+addr+`,"base_url":""`, "", ""), `names "/base_url" twice`},
		{"a second info behind the records", doc("", "", `,"info":{"subdir":"noarch","base_url":`+addr+`}`), `names "info" twice`},
		{"a second section behind the first", doc("", "", `,"packages.conda":{"a-1-0.conda":{}}`), `names "packages.conda" twice`},
		{"a base deeper in the info", doc(`,"x":{"base_url":`+addr+`}`, "", ""), `"base_url" in its member "info"`},
		{"a record's url", doc("", `,"url":`+addr, ""), `"url" in the record of "a-1-0.conda"`},
		{"a record's url twice, the last empty", doc("", `,"url":`+addr+`,"url":""`, ""), `"url" in the record of`},
		{"a record's url spelled with escapes", doc("", `,"\u0075r\u006C" : `+addr, ""), `"url" in the record of`},
		{"a record's urls", doc("", `,"urls": [ `+addr+`]`, ""), `"urls" in the record of`},
		{"a url that is a number", doc("", `,"url":1`, ""), `"url" in the record of`},
		{"a url inside v3", doc("", "", `,"v3":{"whl":{"a-1-0":{"name":"a","url":`+addr+`}}}`), `"url" in its member "v3"`},
		{"a base beside the info", doc("", "", `,"base_url":`+addr), `"base_url" in its member "base_url"`},
		{"a quote behind a backslash outside a text", doc("", `,"x":\","url":`+addr+`,"y":\"`, ""), "not valid JSON"},
		{"a record that is a list", `{"packages":{"a-1-0.tar.bz2":[]}}`, "not a JSON object"},
		{"a document cut short", `{"info":{"subdir":"noarch"},"packages":{"a-1-0.tar.bz2":{}`, "ends inside the document"},
	} {
		for how, r := range map[string]io.Reader{"whole": strings.NewReader(c.doc), "by the byte": iotest.OneByteReader(strings.NewReader(c.doc))} {
			err := checkClassic(context.Background(), r, false)
			if c.at == "" {
				if err != nil {
					t.Errorf("%s, %s: %v", c.name, how, err)
				}
				continue
			}
			e, ok := errs.As(err)
			if !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !strings.Contains(e.Detail, c.at) {
				t.Errorf("%s, %s: %v, want a 502 that says %s", c.name, how, err, c.at)
			}
			if ok && strings.Contains(e.Detail, "place of its own") != strings.Contains(e.Detail, "H-4103") {
				t.Errorf("%s: the refusal does not name its gap: %v", c.name, err)
			}
		}
	}
	zst, err := repodata.Compress([]byte(doc("", `,"url":`+addr, "")))
	if err != nil {
		t.Fatal(err)
	}
	p := formats.Path{Path: "noarch/" + FileRepodataZst}
	if _, err := (remoteAdapter{}).PrepareFill(context.Background(), formats.RemoteContext{}, p, "", bytes.NewReader(zst), int64(len(zst))); err == nil ||
		!strings.Contains(err.Error(), "H-4103") {
		t.Errorf("the fill of a compressed index with a record's url: %v", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := checkClassic(ctx, strings.NewReader(doc("", "", "")), false); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled check: %v", err)
	}
}

// TestR_CONDA_014_AShardNamesNoPlaceOfItsOwn: a shard is passed on under the hash of its bytes, so one that names an address for a file is
// refused whole. Unit tier, shards of about 200 bytes, microseconds.
func TestR_CONDA_014_AShardNamesNoPlaceOfItsOwn(t *testing.T) {
	const addr = `"https://cdn.example.test/a-1-0.conda"`
	doc := func(record, tail string) string {
		return `{"packages":{},"packages.conda":{"a-1-0.conda":{"name":"a","version":"1","build":"0"` + record + `}}` + tail + `}`
	}
	for _, c := range []struct{ name, doc, at string }{
		{"no address", doc(`,"license":"url"`, `,"removed":[],"v3":{"whl":{}}`), ""},
		{"empty ones", doc(`,"url":null,"urls":[]`, `,"base_url":"","v3":{"whl":{"a-1-0":{"url":"","urls":{}}}}`), ""},
		{"Url, which no client reads", doc(`,"Url":`+addr, ""), ""},
		{"a record's url", doc(`,"url":`+addr, ""), `"url" in the record of "a-1-0.conda"`},
		{"a record's urls", doc(`,"urls":[`+addr+`]`, ""), `"urls" in the record of "a-1-0.conda"`},
		{"a url deeper in a record", doc(`,"x":[{"url":`+addr+`}]`, ""), `"url" in the record of "a-1-0.conda"`},
		{"a url inside v3", doc("", `,"v3":{"whl":{"a-1-0":{"url":`+addr+`}}}`), `"url" in its member "v3"`},
		{"a base", doc("", `,"base_url":`+addr), `"base_url" in its member "base_url"`},
	} {
		var w untrusted.MsgpackWriter
		if err := w.JSON([]byte(c.doc), untrusted.Limits{}); err != nil {
			t.Fatal(err)
		}
		body, err := repodata.Compress(w.Bytes())
		if err != nil {
			t.Fatal(err)
		}
		s, err := holdShard(context.Background(), body, "a")
		if c.at == "" {
			if err != nil || len(s.Conda) != 1 {
				t.Errorf("%s: %d records, %v", c.name, len(s.Conda), err)
			}
			continue
		}
		if e, ok := errs.As(err); !ok || e.Kind != errs.UpstreamFailed || e.Code != errs.CodeUpstreamError || !strings.Contains(e.Detail, c.at) ||
			!strings.Contains(e.Detail, "H-4103") {
			t.Errorf("%s: %v, want a 502 that says %s", c.name, err, c.at)
		}
		if _, refused := errs.RefusalOf(err); !refused {
			t.Errorf("%s: %v is not read as Quader's refusal (R-CUR-034)", c.name, err)
		}
	}
}

// TestR_CUR_034_AnIndexPastALimitIsQuadersBound: a classic index or a shard nested deeper than Quader reads fails a download as a limit of
// Quader's, never as the upstream's failure. Unit tier, documents of 200 bytes, microseconds.
func TestR_CUR_034_AnIndexPastALimitIsQuadersBound(t *testing.T) {
	limit := untrusted.DefaultLimits().JSONDepth
	deep := strings.Repeat("[", limit+1) + strings.Repeat("]", limit+1)
	shard, err := repodata.Compress([]byte("\x81\xa1x" + strings.Repeat("\x91", limit+1) + "\x01")) // the same in MessagePack
	if err != nil {
		t.Fatal(err)
	}
	_, shardErr := holdShard(t.Context(), shard, "a")
	for what, err := range map[string]error{
		"a classic index": checkClassic(t.Context(), strings.NewReader(`{"info":{"x":`+deep+`},"packages":{}}`), false),
		"a shard":         shardErr,
	} {
		f := proxy.Describe(proxy.WithAttemptLog(t.Context()), err)
		if f.Class != remotecuration.ClassBound || f.Side != remotecuration.SideQuader || f.Bound == nil ||
			f.Bound.Key != errs.BoundUpstreamDocumentDepth.String() || f.Bound.Limit != int64(limit) {
			t.Errorf("R-CUR-034 %s nested deeper than %d levels: %v is %s, %s with the bound %+v", what, limit, err, f.Class, f.Side, f.Bound)
		}
	}
}

func TestR_CONDA_014_AShardHoldsItsOwnNamesRecordsOnly(t *testing.T) {
	own := condatest.Spec{Name: "acme-own", Version: "1.0", Build: "py_0", Noarch: "python"}
	other := condatest.Spec{Name: "acme-other", Version: "9.0", Build: "py_0", Noarch: "python"}
	ch := condatest.NewChannel([]condatest.Spec{own}, condatest.ChannelOptions{Foreign: map[string]condatest.Spec{"noarch/" + own.Name: other}})
	if _, err := holdShard(context.Background(), ch.Shards[ch.ShardPath("noarch", own.Name)], own.Name); err == nil {
		t.Fatal("a shard that lists a record of another name was held")
	} else if e, ok := errs.As(err); !ok || e.Code != errs.CodeUpstreamPackageMismatch {
		t.Errorf("the refusal is %v, want %s", err, errs.CodeUpstreamPackageMismatch)
	}
	ok := condatest.NewChannel([]condatest.Spec{own}, condatest.ChannelOptions{})
	s, err := holdShard(context.Background(), ok.Shards[ok.ShardPath("noarch", own.Name)], own.Name)
	if err != nil || len(s.Conda) != 1 {
		t.Errorf("the shard of its own name: %d records, %v", len(s.Conda), err)
	}
}

// R-CONDA-014, R-CONDA-004: a file an older build tool wrote, whose frames declare a window of 128 MiB and whose metadata.json is empty,
// is stored as its upstream sent it; a fetch the memory guard has no room for is the guard's refusal, not the upstream's. Unit;
// milliseconds; a file of 982 bytes.
func TestR_CONDA_014_AFileOfAnOlderToolIsStored(t *testing.T) {
	cp, ok := parsePath("noarch/acme-early-1.0.0-cph170_0.conda")
	if !ok {
		t.Fatal("the path is not read")
	}
	body, err := os.ReadFile("condapkg/testdata/old/" + cp.file.String())
	if err != nil {
		t.Fatal(err)
	}
	var l formattest.WorkLedger
	in, err := new(Format).inspectFile(l.In(t.Context()), cp, fetch{}, false, formattest.Spool(body))
	if err != nil || in.Package != "acme-early" || in.Version != "1.0.0" || l.Charged == 0 || l.Held != 0 {
		t.Fatalf("%+v, %d bytes charged, %d held, %v", in, l.Charged, l.Held, err)
	}
	l.Refuse = true
	_, err = new(Format).inspectFile(l.In(t.Context()), cp, fetch{}, false, formattest.Spool(body))
	if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
		t.Fatalf("a guard without room: %v", err)
	}
}

// R-CONDA-005, R-CONDA-014 (Q-CONDA-60790): a file whose noarch is written "Python" is refused at the upload, by the member's name and with
// nothing stored, and a remote stores the same file of its upstream. Unit; milliseconds; a file of under 1 KB.
func TestR_CONDA_005_TheContentOfAMemberIsCheckedAtTheUploadAlone(t *testing.T) {
	spec := condatest.Spec{Name: "acme-hello", Version: "1.0.0", Build: "py_0", Noarch: "Python"}
	body, p := condatest.Build(spec), "noarch/"+condatest.FileName(spec)
	h, _ := newHost(t)
	r, err := put(h, p, body)
	must(t, r, err, http.StatusBadRequest)
	if got := r.Body.String(); !strings.Contains(got, errs.CodeCondaInvalidPackage) || !strings.Contains(got, "the noarch of info/index.json") {
		t.Fatalf("the upload: %s", got)
	}
	if ix := shardIndex(t, h, noarch); len(ix.Shards) != 0 {
		t.Fatalf("the refused file is listed: %v", ix.Shards)
	}
	cp, _ := parsePath(p)
	in, err := new(Format).inspectFile(t.Context(), cp, fetch{}, false, formattest.Spool(body))
	if err != nil || in.Properties["conda.noarch"] != "python" {
		t.Fatalf("the fill: %+v, %v", in, err)
	}
}

func TestR_CONDA_014_AFileIsHeldToItsClassicRecord(t *testing.T) {
	sum := sha256.Sum256([]byte("x"))
	hexSum := hex.EncodeToString(sum[:])
	for _, c := range []struct {
		record string
		want   fileRecord
	}{
		{`{"sha256":"` + hexSum + `","size":12}`, fileRecord{listed: true, sha256: sum, size: 12}},
		{`{"sha256":"` + hexSum + `"}`, fileRecord{listed: true, sha256: sum, size: -1}},
		{`{"md5":"00","size":12}`, fileRecord{size: 12}},
		{`{"sha256":"zz","size":12}`, fileRecord{size: 12}},
		{`{"sha256":"` + hexSum + `","SHA256":"zz","Size":1}`, fileRecord{listed: true, sha256: sum, size: -1}}, // a client reads sha256
		{`{"sha256":1,"size":12}`, fileRecord{}},
		{`not json`, fileRecord{}},
	} {
		if got := classicFacts([]byte(c.record)); got != c.want {
			t.Errorf("%s: %+v, want %+v", c.record, got, c.want)
		}
	}
}

func TestR_CONDA_014_TheGateHandsItsReadToTheFetch(t *testing.T) {
	var p pendingFetches
	f := fetch{base: "https://cdn.example.test/", record: fileRecord{listed: true, size: 3}}
	p.put("repo-1", "noarch/a.conda", f)
	if got, ok := p.get("repo-1", "noarch/a.conda"); !ok || got.base != f.base || got.record != f.record {
		t.Errorf("the fetch read %+v, %v", got, ok)
	}
	if _, ok := p.get("repo-2", "noarch/a.conda"); ok {
		t.Error("another remote read the gate's entry")
	}
	p.m[pendingKey{"repo-1", "noarch/old.conda"}] = pendingEntry{f: f, at: time.Now().Add(-pendingTTL - time.Minute)}
	if _, ok := p.get("repo-1", "noarch/old.conda"); ok {
		t.Error("an entry older than its time was read")
	}
	for i := range maxPending + 5 {
		p.put("repo-1", "noarch/"+strconv.Itoa(i)+".conda", f)
	}
	if n := len(p.m); n > maxPending {
		t.Errorf("%d entries kept, want at most %d", n, maxPending)
	}
	var none *pendingFetches
	none.put("repo-1", "noarch/a.conda", f)
	if _, ok := none.get("repo-1", "noarch/a.conda"); ok {
		t.Error("a format without a registry read an entry")
	}
}

// R-ARCH-028 (architecture.md Q-ARCH-219300): a memory guard without room for the decoder of an upstream's index or shard is no fault of
// the upstream: the answer is the guard's 503 and not the 502 of a document that does not read. Milliseconds; a few hundred bytes.
func TestR_ARCH_028_AGuardWithoutRoomIsNoFaultOfTheUpstream(t *testing.T) {
	doc, err := repodata.Compress([]byte("\x80"))
	if err != nil {
		t.Fatal(err)
	}
	full := formattest.WorkLedger{Refuse: true}
	ctx := full.In(t.Context())
	room := workmem.NewMeter(t.Context(), 1) // what is read has room, its decoder has none
	for name, read := range map[string]func() error{
		"a shard index": func() error { _, err := readStoredIndex(ctx, room, bytes.NewReader(doc), int64(len(doc))); return err },
		"its rewrite":   func() error { _, err := rewriteIndex(ctx, room, doc); return err },
		"a classic index": func() error {
			r, done, err := classicReader(ctx, bytes.NewReader(doc), true)
			if err != nil {
				return invalidUpstream("classic index", err)
			}
			defer done()
			_, err = io.ReadAll(r)
			return invalidUpstream("classic index", err)
		},
	} {
		if err := read(); !untrusted.NoRoom(err) {
			t.Errorf("%s: %v, want the guard's refusal", name, err)
		}
	}
}

// TestR_CONDA_014_APassedFileIsHeldToItsShardsRecord: a remote that stores no artifact reads a file's record from its name's shard, which
// it fetches for itself and keeps no copy of: two files of one name are each one answer to the client and one fetch of the shard, both
// held to their record, and a file whose bytes its record does not name is 502. Unit tier, the kit's engine, five packages of under a
// kilobyte, milliseconds.
func TestR_CONDA_014_APassedFileIsHeldToItsShardsRecord(t *testing.T) {
	up := kitRemote(kitKept, kitRefused, "1.3.0")
	o := hostOptions()
	o.RemoteURL = kitUpstream
	h, err := formattest.PassHost(New(), o, up)
	if err != nil {
		t.Fatal(err)
	}
	shard := "own " + kitChannel(kitKept, kitRefused, "1.3.0").ShardPath(noarch, kitPackage)
	var want []string
	for _, v := range []string{kitKept, kitRefused} {
		r, err := get(h, kitFile(v))
		if err != nil || r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), up.Artifacts[kitFile(v)]) {
			t.Fatalf("%s: %d with %d bytes, %v", v, r.Code, r.Body.Len(), err)
		}
		want = append(want, shard, "artifact "+kitFile(v))
	}
	files := slices.DeleteFunc(up.Asked(), func(s string) bool { return strings.HasPrefix(s, "metadata ") })
	if !slices.Equal(files, want) {
		t.Errorf("the remote asked for %v, want %v", files, want)
	}
	up.Artifacts[kitFile("1.3.0")] = up.Artifacts[kitFile(kitKept)]
	if r, err := get(h, kitFile("1.3.0")); err != nil || r.Code != http.StatusBadGateway {
		t.Errorf("a file its record does not name: %d %s, %v; want 502", r.Code, r.Body.String(), err)
	}
	if n := h.LiveItems(""); len(n) != 0 {
		t.Errorf("the remote stored %v", n)
	}
}
