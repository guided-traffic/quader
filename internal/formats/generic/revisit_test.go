package generic

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"slices"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// TestR_GENERIC_021_WhatTheUpstreamStatesDecidesWhetherTheFileIsReplaced is the comparison, one row per rule. Unit tier, no I/O.
func TestR_GENERIC_021_WhatTheUpstreamStatesDecidesWhetherTheFileIsReplaced(t *testing.T) {
	noon := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	held := formats.HeldFile{Path: "x", SHA256: [32]byte{1}, Size: 4, ETag: `"a"`, LastModified: noon.Add(300 * time.Millisecond)}
	undated := held
	undated.LastModified = time.Time{}
	bare := formats.HeldFile{Path: "x", SHA256: [32]byte{1}, Size: 4}
	same, other := reprDigest(held.SHA256[:]), reprDigest(make([]byte, 32))
	for what, c := range map[string]struct {
		n    name
		held formats.HeldFile
		want bool
	}{
		"another target":                          {name{Target: "y", Digest: same}, held, true},
		"the same digest, all else other":         {name{Target: "x", Digest: same, Size: 5, ETag: `"b"`, LastModified: noon.Add(time.Hour)}, held, false},
		"another digest, all else the same":       {name{Target: "x", Digest: other, Size: 4, ETag: `"a"`, LastModified: noon}, held, true},
		"another length":                          {name{Target: "x", Size: 5, ETag: `"a"`, LastModified: noon}, held, true},
		"the same time to the second, other tag":  {name{Target: "x", Size: 4, ETag: `"b"`, LastModified: noon}, held, false},
		"another time, the same tag":              {name{Target: "x", Size: 4, ETag: `"a"`, LastModified: noon.Add(time.Second)}, held, true},
		"another tag, no times":                   {name{Target: "x", ETag: `"b"`}, undated, true},
		"the same tag, weak":                      {name{Target: "x", ETag: `W/"a"`}, undated, false},
		"another tag, a time on one side only":    {name{Target: "x", ETag: `"b"`, LastModified: noon}, undated, false},
		"nothing stated":                          {name{Target: "x"}, held, false},
		"nothing the held file has, but a length": {name{Target: "x", Size: 4, ETag: `"b"`, LastModified: noon}, bare, false},
	} {
		if got := replaced(c.n, c.held); got != c.want {
			t.Errorf("%s: replaced = %v, want %v", what, got, c.want)
		}
	}
}

// TestR_GENERIC_021_AnAnswerThatIsNotTheFileStatesNothingOfIt: a redirect, an answer with a content coding and a length of 0 state
// nothing; a 2xx states what it carries. Unit tier, no I/O.
func TestR_GENERIC_021_AnAnswerThatIsNotTheFileStatesNothingOfIt(t *testing.T) {
	states := func(status int, length int64, coding string) string {
		h := http.Header{"Etag": {`"a"`}, "Last-Modified": {"Tue, 01 Dec 2026 12:00:00 GMT"}}
		if coding != "" {
			h.Set("Content-Encoding", coding)
		}
		return stated(&http.Response{StatusCode: status, Header: h, ContentLength: length})
	}
	for what, got := range map[string]string{
		"a redirect": states(http.StatusFound, 4, ""), "a coded answer": states(http.StatusOK, 4, "gzip"),
	} {
		if got != "" {
			t.Errorf("%s states %q, want nothing", what, got)
		}
	}
	full, unmeasured := states(http.StatusOK, 4, ""), states(http.StatusOK, 0, "identity")
	if want := "\nETag: \"a\"\nLast-Modified: Tue, 01 Dec 2026 12:00:00 GMT"; unmeasured != want || full != want+"\nContent-Length: 4" {
		t.Errorf("a 2xx states %q and without a length %q", full, unmeasured)
	}
	n, err := parseName([]byte("v1/x" + full))
	if err != nil || n.Target != "v1/x" || n.ETag != `"a"` || n.Size != 4 || n.LastModified.Hour() != 12 {
		t.Errorf("the name reads back as %+v (%v)", n, err)
	}
	digest := reprDigest(make([]byte, 32))
	if n, err = parseName([]byte("v1/x\n" + digest)); err != nil || n != (name{Target: "v1/x", Digest: digest}) {
		t.Errorf("a name of a digest alone reads as %+v (%v)", n, err)
	}
}

// fill is a name's fill over the files a remote holds, with what it dropped and recorded.
type fill struct {
	held     []formats.HeldFile
	dropped  []string
	recorded []formats.ReplacedFile
}

func (f *fill) take(t *testing.T, p string, fetched time.Time, n name) {
	t.Helper()
	d, err := remoteAdapter{}.OnFill(context.Background(), nil, formats.FillEvent{
		Path: formats.Path{Path: p}, Variant: nameVariant, FetchedAt: fetched, Prepared: formats.Prepared{Data: n},
		Held: func(_ context.Context, paths ...string) ([]formats.HeldFile, error) {
			var out []formats.HeldFile
			for _, h := range f.held {
				if slices.Contains(paths, h.Path) {
					out = append(out, h)
				}
			}
			return out, nil
		},
		DropFiles:      func(_ context.Context, paths ...string) error { f.dropped = append(f.dropped, paths...); return nil },
		RecordReplaced: func(_ context.Context, r formats.ReplacedFile) error { f.recorded = append(f.recorded, r); return nil },
	})
	if err != nil || d != formats.FillByFetchTime {
		t.Fatalf("the fill of the name of %s: %v, %v", p, d, err)
	}
	slices.Sort(f.dropped)
}

// TestR_GENERIC_021_AReplacedFileGoesWithWhatWasStatedAboutIt: the file, its checksum and its signature files go, one level, and only what
// is held as a file; a file stored after the question stays. Unit tier, no I/O.
func TestR_GENERIC_021_AReplacedFileGoesWithWhatWasStatedAboutIt(t *testing.T) {
	then := time.Date(2026, 12, 1, 12, 0, 0, 0, time.UTC)
	files := func() *fill {
		f := &fill{}
		for _, p := range []string{"x", "x.sha256", "x.md5", "x.asc", "x.sig", "x.sha256.asc", "x.asc.sig.asc", "xy", "y"} {
			f.held = append(f.held, formats.HeldFile{Path: p, Size: 4, StoredAt: then})
		}
		return f
	}
	about := []string{"x", "x.asc", "x.md5", "x.sha256", "x.sig"}
	for p, want := range map[string][]string{
		"x": about, "x.sha256": {"x", "x.asc", "x.md5", "x.sha256", "x.sha256.asc", "x.sig"}, "x.asc": about, "y": {"y"},
	} {
		f := files()
		f.take(t, p, then.Add(time.Hour), name{Target: p, Size: 5})
		if !slices.Equal(f.dropped, want) {
			t.Errorf("%s replaced: %v went, want %v", p, f.dropped, want)
		}
		if len(f.recorded) != 1 || f.recorded[0].Held.Path != p || f.recorded[0].Size != 5 || f.recorded[0].Target != "" {
			t.Errorf("%s replaced: recorded %+v", p, f.recorded)
		}
	}
	for what, c := range map[string]struct {
		fetched time.Time
		n       name
	}{
		"an unchanged file":                         {then.Add(time.Hour), name{Target: "x", Size: 4}},
		"a file stored after the question's answer": {then.Add(-time.Second), name{Target: "x", Size: 5}},
	} {
		f := files()
		if f.take(t, "x", c.fetched, c.n); len(f.dropped)+len(f.recorded) != 0 {
			t.Errorf("%s: %v went", what, f.dropped)
		}
	}
	f := files()
	if f.take(t, "x", then.Add(time.Hour), name{Target: "v2/x"}); len(f.recorded) != 1 || f.recorded[0].Target != "v2/x" {
		t.Errorf("a path that names another file now: recorded %+v", f.recorded)
	}
}

// askedRemote is a remote that holds x since stored and answers the question of its name with doc or err.
type askedRemote struct {
	*formattest.MemRemote
	stored time.Time
	doc    formats.RemoteDocument
	err    error
	denied bool
	reads  int
	asked  int
}

func (r *askedRemote) Cached(context.Context, *formats.Request, formats.Path) (formats.Item, bool, error) {
	r.reads++
	return formats.Item{Ref: formats.ItemRef{Path: "x"}, Modified: r.stored}, !r.stored.IsZero(), nil
}

func (r *askedRemote) MayAsk(_ context.Context, rq *formats.Request, _ formats.Path) bool {
	return !r.denied && !rq.CacheView
}

func (r *askedRemote) Metadata(ctx context.Context, _ *formats.Request, _ formats.Path, _ string) (*formats.RemoteDocument, error) {
	r.asked++
	if _, bounded := ctx.Deadline(); !bounded {
		return nil, errors.New("the question has no bound")
	}
	return &r.doc, r.err
}

// TestR_GENERIC_021_AStoredFileIsAskedAboutOncePerPeriod: which reads ask, and how long a replica leaves the path alone afterwards. Unit
// tier, the kit's in-memory host, no I/O.
func TestR_GENERIC_021_AStoredFileIsAskedAboutOncePerPeriod(t *testing.T) {
	old := time.Now().Add(-48 * time.Hour)
	fresh := formats.RemoteDocument{ExpiresAt: time.Now().Add(time.Hour)}
	for what, c := range map[string]struct {
		r        askedRemote
		off      bool
		asked    int // of three reads
		reads    int
		answered bool
	}{
		"a fresh name":                 {r: askedRemote{stored: old, doc: fresh}, asked: 1, reads: 1, answered: true},
		"a period of 0":                {r: askedRemote{stored: old, doc: formats.RemoteDocument{ExpiresAt: time.Now()}}, asked: 3, reads: 3, answered: true},
		"a question that fails":        {r: askedRemote{stored: old, err: errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "no")}, asked: 1, reads: 1},
		"an upstream without the file": {r: askedRemote{stored: old, doc: formats.RemoteDocument{Status: formats.CacheStatus{Negative: true}}}, asked: 1, reads: 1, answered: true},
		"a caller without budget":      {r: askedRemote{stored: old, err: errs.E(errs.RateLimited, errs.CodeRateLimited, "no")}, asked: 3, reads: 3},
		"a caller who may not fill":    {r: askedRemote{stored: old, denied: true}, reads: 3},
		"a young file":                 {r: askedRemote{stored: time.Now()}, reads: 1},
		"a path without a file":        {r: askedRemote{}, reads: 3},
		"the switch off":               {r: askedRemote{stored: old, doc: fresh}, off: true},
	} {
		t.Run(what, func(t *testing.T) {
			r := c.r
			r.MemRemote = &formattest.MemRemote{}
			f := New()
			o := formattest.HostOptions{Class: formats.Remote, RemoteURL: releases, Remote: &r, Document: map[string]any{"remote": map[string]any{
				"url": releases, "cache": map[string]any{"metadataTtlSeconds": 3600, "metadataRefreshTimeoutSeconds": 10, "notFoundTtlSeconds": 1800},
			}}}
			if c.off {
				o.Document["generic"] = map[string]any{"followChanges": false}
			}
			h := formattest.NewHost(f, o)
			rq, err := h.NewRequest(context.Background(), http.MethodGet, "x", nil)
			if err != nil {
				t.Fatal(err)
			}
			gate := f.Remote().(formats.FactsGate)
			for i := range 3 {
				d, facts, err := gate.BeforeArtifactWith(context.Background(), h, rq, formats.Path{Path: "x"}, formats.ServeFacts{})
				if err != nil || d.SHA256 != nil {
					t.Fatalf("the gate refuses or announces: %+v, %v", d, err)
				}
				if i == 0 && facts.Refreshed != c.answered {
					t.Errorf("the facts say the upstream was asked: %v, want %v", facts.Refreshed, c.answered)
				}
			}
			if r.asked != c.asked || r.reads != c.reads {
				t.Errorf("three reads asked %d times and read the item %d times, want %d and %d", r.asked, r.reads, c.asked, c.reads)
			}
		})
	}
}

// TestR_GENERIC_021_AReplicaRemembersABoundedNumberOfPaths: the memory forgets everything when it is full, and a path at the end of its
// note. Unit tier, 4,097 paths of a few bytes.
func TestR_GENERIC_021_AReplicaRemembersABoundedNumberOfPaths(t *testing.T) {
	n, now := &notes{}, time.Now()
	key := func(i int) noteKey { return noteKey{path: strings.Repeat("p", i%7) + "/" + time.Duration(i).String()} }
	for i := range maxNotes {
		n.leave(key(i), now, now.Add(time.Minute))
	}
	if !n.quiet(key(0), now) || n.quiet(key(0), now.Add(time.Minute)) {
		t.Error("a note does not last until its end alone")
	}
	n.leave(key(0), now, now.Add(time.Minute))
	n.leave(key(maxNotes), now, now.Add(time.Minute))
	if len(n.until) != 1 {
		t.Errorf("the full memory holds %d paths after the next one, want 1", len(n.until))
	}
}

// TestR_GENERIC_021_TheSwitchIsOnUnlessItIsOff reads generic.followChanges. Unit tier, no I/O.
func TestR_GENERIC_021_TheSwitchIsOnUnlessItIsOff(t *testing.T) {
	for doc, want := range map[string]bool{
		``: true, `{}`: true, `{"generic":{}}`: true, `{"generic":{"followChanges":true}}`: true, `{"generic":{"followChanges":false}}`: false,
	} {
		if got := followsChanges(json.RawMessage(doc)); got != want {
			t.Errorf("%q follows: %v, want %v", doc, got, want)
		}
	}
}
