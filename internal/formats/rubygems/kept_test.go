package rubygems

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/base64"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"slices"
	"strconv"
	"strings"
	"sync/atomic"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/qname"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
	"github.com/guided-traffic/quader/internal/repository"
	"github.com/guided-traffic/quader/internal/workmem"
)

// versions and names as they are kept for the callers of one read (kept.go), over the twin and the kit's upstream: files of a few hundred
// bytes, no gem's bytes. Milliseconds.

// watchedRemote is the kit's upstream whose stored documents a test watches while they are opened, and may refuse.
type watchedRemote struct {
	*formattest.MemRemote
	opened func() error
	refuse error
}

func (r *watchedRemote) Metadata(ctx context.Context, rq *formats.Request, p formats.Path, variant string) (*formats.RemoteDocument, error) {
	if r.refuse != nil {
		return nil, r.refuse
	}
	d, err := r.MemRemote.Metadata(ctx, rq, p, variant)
	if err != nil {
		return nil, err
	}
	out := *d
	out.Open = func(ctx context.Context) (io.ReadCloser, error) {
		if r.opened != nil {
			if err := r.opened(); err != nil {
				return nil, err
			}
		}
		return d.Open(ctx)
	}
	return &out, nil
}

const keptVersions = upHeader + "acme 1.0 " + upMD5 + "\nrack 3.0 " + upMD5 + "\nsinatra 4.0 " + upMD5 + "\nacme 1.1 " + upMD5 + "\n"

// keptRemote is a remote of three gems for the caller who holds at the request.
func keptRemote(who *formattest.Reader) (*formattest.Host, *watchedRemote) {
	return keptRemoteOf(New(), who)
}

func keptRemoteOf(f *Format, who *formattest.Reader) (*formattest.Host, *watchedRemote) {
	up := &watchedRemote{MemRemote: &formattest.MemRemote{Docs: map[string][]byte{
		pathVersions: []byte(keptVersions), pathNames: []byte("---\nacme\nrack\nsinatra\n"),
	}}}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Reader = func() formattest.Reader { return *who }
	return formattest.NewHost(f, o), up
}

func among(names ...string) func(string) bool {
	return func(n string) bool { return slices.Contains(names, n) }
}

// lineGems are the first words of the lines after the separator, each once.
func lineGems(body string) []string {
	_, lines, _ := strings.Cut(body, "---\n")
	var out []string
	for l := range strings.Lines(lines) {
		if n := lineName([]byte(strings.TrimSpace(l))); !slices.Contains(out, n) {
			out = append(out, n)
		}
	}
	return out
}

func with(field, value string) func(*http.Request) {
	return func(r *http.Request) { r.Header.Set(field, value) }
}

// answered is a GET that must end with the status.
func answered(t *testing.T, h *formattest.Host, p string, want int, opts ...func(*http.Request)) *formattest.Response {
	t.Helper()
	r, err := send(h, http.MethodGet, p, nil, opts...)
	if err != nil || r.Code != want {
		t.Fatalf("GET %s: %v %v, want %d", p, r, err, want)
	}
	return r
}

func reprDigest(body []byte) string {
	sum := sha256.Sum256(body)
	return "sha-256=:" + base64.StdEncoding.EncodeToString(sum[:]) + ":"
}

// TestR_GEMS_015_AFilteredFileIsKeptPerReadSet: a caller whose read depends on the name gets a remote's versions and names with an ETag, a
// length and a digest; a second caller of the read set gets the same bytes and a 304 without the stored file being opened. A caller of
// another read set gets its own gems under another ETag, one without a read set the bytes of its gems, no ETag, and leaves nothing kept. A
// caller the engine refuses gets the refusal and no 304.
func TestR_GEMS_015_AFilteredFileIsKeptPerReadSet(t *testing.T) {
	for _, p := range []string{pathVersions, pathNames} {
		t.Run(p, func(t *testing.T) {
			acme := formattest.Reader{Reads: among("acme"), Set: "acme"}
			who := acme
			h, up := keptRemote(&who)
			opened := 0
			up.opened = func() error { opened++; return nil }

			who.Set = ""
			alone := answered(t, h, p, http.StatusOK)
			if got := lineGems(alone.Body.String()); !slices.Equal(got, []string{"acme"}) || alone.Header().Get("ETag") != "" {
				t.Fatalf("made for one caller: %q, %v", got, alone.Header())
			}
			who = acme
			first := answered(t, h, p, http.StatusOK)
			etag := first.Header().Get("ETag")
			if opened != 2 {
				t.Errorf("the file made for one caller was kept: %d reads", opened)
			}
			if !bytes.Equal(first.Body.Bytes(), alone.Body.Bytes()) {
				t.Errorf("kept:\n%s\nmade for one caller:\n%s", first.Body, alone.Body)
			}
			if etag == "" || first.Header().Get("Content-Length") != strconv.Itoa(first.Body.Len()) || first.Header().Get("Repr-Digest") != reprDigest(first.Body.Bytes()) {
				t.Errorf("the headers of a kept file: %v", first.Header())
			}
			if again := answered(t, h, p, http.StatusOK); !bytes.Equal(again.Body.Bytes(), first.Body.Bytes()) || again.Header().Get("ETag") != etag {
				t.Error("the second caller of the read set got another file")
			}
			h.ForgetRenditions()
			answered(t, h, p, http.StatusNotModified, with("If-None-Match", etag))
			if opened != 2 {
				t.Errorf("a kept file and a 304 opened the stored file: %d reads", opened)
			}

			who = formattest.Reader{Reads: among("rack"), Set: "rack"}
			other := answered(t, h, p, http.StatusOK, with("If-None-Match", etag))
			if got := lineGems(other.Body.String()); !slices.Equal(got, []string{"rack"}) || other.Header().Get("ETag") == etag {
				t.Errorf("another read set got %q under %s", got, other.Header().Get("ETag"))
			}
			who = formattest.Reader{}
			if got := lineGems(answered(t, h, p, http.StatusOK, with("If-None-Match", etag)).Body.String()); len(got) != 3 {
				t.Errorf("a caller who reads every gem got %q", got)
			}
			who = acme
			answered(t, h, p, http.StatusOK)
			up.refuse = errs.E(errs.Forbidden, errs.CodePopulateNotPermitted, "not this caller")
			answered(t, h, p, http.StatusForbidden, with("If-None-Match", etag))
		})
	}
}

// TestR_GEMS_015_AKeptFileGrowsAtItsEnd: what a caller is sent of a versions file begins with what it was sent of any shorter form of it, a
// version the endpoint hides included, so the range a client asks for its tail completes its copy: asked of the grown file it is
// answered 206 with the rest and the digest of the whole. An If-Range of the older ETag is answered whole.
func TestR_GEMS_015_AKeptFileGrowsAtItsEnd(t *testing.T) {
	grown := keptVersions + "acme 2.0 " + upMD5 + "\nrack 3.1 " + upMD5 + "\nacme -1.0,1.2 " + upMD5 + "\n"
	form := func(doc string) string {
		rq := &formats.Request{Request: httptest.NewRequest(http.MethodGet, "/", nil), Path: formats.Path{Path: pathVersions}, Repo: &repository.Repository{}}
		rq.Endpoint.Exposure = hidden{"2.0": true}
		d := &formats.RemoteDocument{Open: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(doc)), nil }}
		w := httptest.NewRecorder()
		if err := filteredDocument(rq, d, among("acme"), everyGem).stream(t.Context(), w, rq, ""); err != nil {
			t.Fatal(err)
		}
		return w.Body.String()
	}
	whole, doc := form(grown), ""
	if !strings.HasSuffix(whole, "acme -1.0,1.2 "+zeroMD5+"\n") {
		t.Fatalf("the grown file as sent:\n%s", whole)
	}
	for l := range strings.Lines(grown) {
		if doc += l; !strings.HasPrefix(whole, form(doc)) {
			t.Errorf("sent of a shorter file:\n%s\nis no beginning of:\n%s", form(doc), whole)
		}
	}

	who := formattest.Reader{Reads: among("acme"), Set: "acme"}
	h, up := keptRemote(&who)
	old := answered(t, h, pathVersions, http.StatusOK)
	up.Docs[pathVersions] = []byte(grown)
	size := old.Body.Len()
	last := with("Range", "bytes="+strconv.Itoa(size-1)+"-")
	tail := answered(t, h, pathVersions, http.StatusPartialContent, last, with("If-None-Match", old.Header().Get("ETag")))
	if got := append(old.Body.Bytes()[:size-1:size-1], tail.Body.Bytes()...); tail.Header().Get("Repr-Digest") != reprDigest(got) ||
		!strings.HasSuffix(string(got), "\nacme -1.0,1.2 "+upMD5+"\n") {
		t.Errorf("the copy with its tail:\n%s\n%v", got, tail.Header())
	}
	answered(t, h, pathVersions, http.StatusOK, last, with("If-Range", old.Header().Get("ETag")))
}

// noRoom is a ticket of the memory guard without room.
type noRoom struct{}

func (noRoom) ChargeWork(context.Context, int64) (func(), error) { return nil, errors.New("no room") }

// TestR_GEMS_015_AFilteredFileThatIsNotHeldIsStreamed: a filtered file larger than what the rendition cache keeps of one document, or one
// the memory guard has no room to hold, is sent while it is written, without a length or a range, with the ETag and the bytes a kept one
// has; the next request of it opens the stored file once, as it does not try to hold it. Where the cache keeps nothing, no request tries.
func TestR_GEMS_015_AFilteredFileThatIsNotHeldIsStreamed(t *testing.T) {
	who := formattest.Reader{Reads: among("acme"), Set: "acme"}
	h, _ := keptRemote(&who)
	kept := answered(t, h, pathVersions, http.StatusOK)
	for _, c := range []struct {
		why   string
		bound int
		ctx   context.Context
		opens []int // the stored file, after each request
	}{
		{"past the bound", sha256.Size + kept.Body.Len() - 1, t.Context(), []int{2, 3}},
		{"a cache that keeps nothing", 0, t.Context(), []int{1, 2}},
		{"no room", sha256.Size + kept.Body.Len(), workmem.With(t.Context(), noRoom{}), []int{2, 3}},
	} {
		t.Run(c.why, func(t *testing.T) {
			f := New()
			f.SetKeptIndex(c.bound)
			h, up := keptRemoteOf(f, &who)
			opened := 0
			up.opened = func() error { opened++; return nil }
			for i, want := range c.opens {
				r, err := h.Serve(c.ctx, http.MethodGet, pathVersions, nil, false, with("Range", "bytes=-5"))
				if err != nil || r.Code != http.StatusOK || !bytes.Equal(r.Body.Bytes(), kept.Body.Bytes()) {
					t.Fatalf("request %d: %v %v", i, r, err)
				}
				if hd := r.Header(); hd.Get("ETag") != kept.Header().Get("ETag") || hd.Get("Content-Length") != "" || hd.Get("Accept-Ranges") != "" {
					t.Errorf("request %d: %v", i, hd)
				}
				if opened != want {
					t.Errorf("after request %d the stored file was opened %d times, want %d", i, opened, want)
				}
			}
			answered(t, h, pathVersions, http.StatusNotModified, with("If-None-Match", kept.Header().Get("ETag")))
		})
	}
	t.Run("at the bound", func(t *testing.T) {
		f := New()
		f.SetKeptIndex(sha256.Size + kept.Body.Len())
		h, _ := keptRemoteOf(f, &who)
		if r := answered(t, h, pathVersions, http.StatusOK); r.Header().Get("Content-Length") == "" {
			t.Errorf("a file of the bound was not held: %v", r.Header())
		}
	})
}

// TestR_GEMS_015_CallersOfOneReadSetShareARead: a request that meets the rendering of its key waits for it and is sent its bytes from one read of
// the stored file; a failure of that read answers both, one that is the first request's own the first alone.
func TestR_GEMS_015_CallersOfOneReadSetShareARead(t *testing.T) {
	lost := errs.E(errs.Unavailable, errs.CodeContentUnavailable, "not read")
	for _, c := range []struct {
		what          string
		err           error
		first, second int
		reads         int64
	}{
		{"a read", nil, http.StatusOK, http.StatusOK, 1},
		{"a failed read", lost, http.StatusServiceUnavailable, http.StatusServiceUnavailable, 1},
		{"a failure of the request's own", errs.Own(lost), http.StatusServiceUnavailable, http.StatusOK, 2},
	} {
		t.Run(c.what, func(t *testing.T) {
			who := formattest.Reader{Reads: among("acme"), Set: "acme"}
			h, up := keptRemote(&who)
			var reads atomic.Int64
			started, release := make(chan struct{}), make(chan struct{})
			up.opened = func() error {
				if reads.Add(1) != 1 {
					return nil
				}
				close(started)
				<-release
				return c.err
			}
			type answer struct {
				r   *formattest.Response
				err error
			}
			ask := func() chan answer {
				out := make(chan answer, 1)
				go func() { r, err := send(h, http.MethodGet, pathVersions, nil); out <- answer{r, err} }()
				return out
			}
			first := ask()
			<-started
			second := ask()
			for end := time.Now().Add(10 * time.Second); h.RenderWaiters() == 0; time.Sleep(time.Millisecond) {
				if time.Now().After(end) {
					t.Error("the second request did not wait for the rendering in flight")
					break
				}
			}
			close(release)
			a, b := <-first, <-second
			if a.err != nil || b.err != nil || a.r.Code != c.first || b.r.Code != c.second {
				t.Fatalf("answered %v (%v) and %v (%v)", a.r, a.err, b.r, b.err)
			}
			if c.first == c.second && !bytes.Equal(a.r.Body.Bytes(), b.r.Body.Bytes()) {
				t.Error("two callers of one rendering got two answers")
			}
			if got := reads.Load(); got != c.reads {
				t.Errorf("the stored file was read %d times, want %d", got, c.reads)
			}
		})
	}
}

// memberCaller is a caller of a virtual repository over local members: its read of each it reads by the name with the name of its read
// set, "" for none; a member that is not named it reads whole.
type memberCaller struct {
	by map[string]formattest.Reader
	// lacks are the members it may not read, unsealed that the host has no key for its marks.
	lacks    []string
	unsealed bool
}

// callerPlan plans the virtual repository's members for the caller at the request.
type callerPlan struct {
	memberPlan
	who *memberCaller
}

func (p callerPlan) Plan(_ context.Context, rq *formats.Request, _ formats.Path, _ formats.PathInfo) (*formats.VirtualPlan, error) {
	out := &formats.VirtualPlan{Admitted: true}
	for i, m := range rq.Repo.Members() {
		if slices.Contains(p.who.lacks, m.Name.Key) {
			continue
		}
		mrq, err := rq.Member(&m)
		if err != nil {
			return nil, err
		}
		out.Members = append(out.Members, formats.PlannedMember{Member: mrq.RepoRef(), Tier: formats.TierLocal, Position: i})
	}
	return out, nil
}

func (p callerPlan) ReadScope(context.Context, *formats.Request, []qname.Repo) (formats.ReadScope, error) {
	return callerScope{who: *p.who}, nil
}

type callerScope struct {
	formats.NoCompiledRows
	who memberCaller
}

func (s callerScope) Shape(repo qname.Repo) formats.ReadShape {
	if _, ok := s.who.by[repo.Key]; ok {
		return formats.ReadRows
	}
	return formats.ReadAll
}

func (s callerScope) MayRead(repo qname.Repo, pkg, _ string) bool {
	r, ok := s.who.by[repo.Key]
	return !ok || r.Reads(pkg)
}

func (s callerScope) ReadSet(repo qname.Repo) (formats.ReadSet, bool) {
	r := s.who.by[repo.Key]
	return callerSet{r}, r.Set != ""
}

func (s callerScope) Seal(text string) (string, bool) { return "sealed " + text, !s.who.unsealed }

type callerSet struct{ r formattest.Reader }

func (c callerSet) Fingerprint() string    { return c.r.Set }
func (c callerSet) Reads(name string) bool { return c.r.Reads(name) }

// claimedSource builds a repository whose claims keep names from members (by the member's id).
type claimedSource struct {
	hostSource
	away map[string]int64
}

func (s claimedSource) BuildRepository(ctx context.Context, id int64) (BuildRepo, bool, error) {
	b, ok, err := s.hostSource.BuildRepository(ctx, id)
	b.KeepsPackage = func(_ context.Context, m formats.RepoRef, name string) (bool, error) {
		return s.away[name] == m.ID, nil
	}
	return b, ok, err
}

// twoMembers is a virtual repository of two local members, b before a: b holds acme 9.0 and boot 1.0, a holds acme 1.0 and tool 1.0. Its
// build is made by the function returned alone.
func twoMembers(t *testing.T, who *memberCaller, away map[string]int64) (h *formattest.Host, build func()) {
	t.Helper()
	o := hostOptions()
	o.Class, o.Resolver = formats.Virtual, callerPlan{who: who}
	for _, m := range []struct{ id, key string }{{"8", "b"}, {"7", "a"}} {
		o.Members = append(o.Members, repository.Repository{
			ID: m.id, Name: qname.Repo{Project: "it", Key: m.key}, Class: formats.Local, Format: string(ID), Lifecycle: repository.Active, Version: 1,
		})
	}
	h = formattest.NewHost(New(), o)
	for _, g := range []struct {
		repo          int64
		name, version string
	}{{8, "acme", "9.0"}, {8, "boot", "1.0"}, {7, "acme", "1.0"}, {7, "tool", "1.0"}} {
		if err := seedGem(h, g.repo, g.name, g.version); err != nil {
			t.Fatal(err)
		}
	}
	tw := h.FormatData(ID).(*twin)
	build = func() {
		t.Helper()
		if err := RunIndex(t.Context(), tw, claimedSource{hostSource{h}, away}, h.Ref().ID, false, tw.clock()); err != nil {
			t.Fatal(err)
		}
	}
	build()
	return h, build
}

// TestR_GEMS_020_AnOldBuildListsNoLineOfAMemberTheCallerMayNotRead: a build lists acme from the member b; then a claim keeps the name from b, and the
// build is served as it was until the next one. A caller who may not read b, wholly or for the name, is listed no line of b from it,
// neither before a caller who reads b had the file kept nor after, and not under that caller's ETag. The next build lists the other
// member's acme to each under a new ETag.
func TestR_GEMS_020_AnOldBuildListsNoLineOfAMemberTheCallerMayNotRead(t *testing.T) {
	reader := memberCaller{by: map[string]formattest.Reader{"b": {Reads: among("acme"), Set: "acme"}}}
	callers := []struct {
		what     string
		who      memberCaller
		old, new []string
	}{
		{"b is not its member", memberCaller{lacks: []string{"b"}}, []string{"tool"}, []string{"acme", "tool"}},
		{"reads another gem of b", memberCaller{by: map[string]formattest.Reader{"b": {Reads: among("boot"), Set: "boot"}}}, []string{"boot", "tool"}, []string{"acme", "boot", "tool"}},
		{"reads another gem of b, without a read set", memberCaller{by: map[string]formattest.Reader{"b": {Reads: among("boot")}}}, []string{"boot", "tool"}, []string{"acme", "boot", "tool"}},
	}
	for _, p := range []string{pathVersions, pathNames} {
		for _, c := range callers {
			t.Run(p+", "+c.what, func(t *testing.T) {
				who, away := reader, map[string]int64{}
				h, build := twoMembers(t, &who, away)
				tw := h.FormatData(ID).(*twin)
				away["acme"], tw.claims = 8, "a claim keeps acme from b"
				lists := func(etag string, want []string) {
					t.Helper()
					who = c.who
					r := answered(t, h, p, http.StatusOK, with("If-None-Match", etag))
					if got := lineGems(r.Body.String()); !slices.Equal(got, want) || strings.Contains(r.Body.String(), "acme 9.0") {
						t.Errorf("lists %q, want %q:\n%s", got, want, r.Body)
					}
				}
				lists(`"none"`, c.old)
				who = reader
				kept := answered(t, h, p, http.StatusOK)
				if got := lineGems(kept.Body.String()); !slices.Equal(got, []string{"acme", "tool"}) || p == pathVersions && !strings.Contains(kept.Body.String(), "acme 9.0") {
					t.Fatalf("the build before the claim lists %q to who reads b:\n%s", got, kept.Body)
				}
				lists(kept.Header().Get("ETag"), c.old)
				h.ForgetRenditions()
				who = reader
				answered(t, h, p, http.StatusOK)
				lists(kept.Header().Get("ETag"), c.old)
				if tw.requested == 0 {
					t.Error("no build was asked for after the claim")
				}

				build()
				lists(kept.Header().Get("ETag"), c.new)
				who = reader
				if r := answered(t, h, p, http.StatusOK, with("If-None-Match", kept.Header().Get("ETag"))); strings.Contains(r.Body.String(), "acme 9.0") {
					t.Errorf("the next build still lists b's acme:\n%s", r.Body)
				}
			})
		}
	}
}

// TestR_GEMS_020_ABuildIsHandedOutWholeOnlyToWhoReadsEveryMemberOfIt: a build is made with the members b and a; then b leaves the repository, is
// switched off in it or is being deleted. Until the next build that succeeds, who reads a whole, all there is now, is listed no gem of b in versions and names, also after a
// caller who reads b had them kept, and gets no specs file. The next build is handed out whole, and no line of b stays in its versions,
// though the month's file is else appended to.
func TestR_GEMS_020_ABuildIsHandedOutWholeOnlyToWhoReadsEveryMemberOfIt(t *testing.T) {
	leaves := map[string]func(b, a repository.Repository) []repository.Repository{
		"taken out": func(_, a repository.Repository) []repository.Repository { return []repository.Repository{a} },
		"switched off": func(b, a repository.Repository) []repository.Repository {
			b.Disabled = true
			return []repository.Repository{b, a}
		},
		"being deleted": func(b, a repository.Repository) []repository.Repository {
			b.Lifecycle = repository.Deleting
			return []repository.Repository{b, a}
		},
	}
	for what, leave := range leaves {
		for _, p := range []string{pathVersions, pathNames, fileSpecs, fileLatestSpecs, filePrereleaseSpecs} {
			t.Run(what+", "+p, func(t *testing.T) {
				who := memberCaller{}
				h, build := twoMembers(t, &who, nil)
				stored := answered(t, h, p, http.StatusOK).Header().Get("ETag")
				ms := h.Repo().Members()
				*h.Repo() = repository.Assemble(*h.Repo(), leave(ms[0], ms[1]), nil, 0)

				specs := p != pathVersions && p != pathNames
				reader, onlyA := memberCaller{by: map[string]formattest.Reader{"b": {Reads: among("acme", "boot"), Set: "b"}}}, memberCaller{lacks: []string{"b"}}
				withoutB := func(when string) {
					t.Helper()
					for _, c := range []memberCaller{onlyA, reader, onlyA} {
						who = c
						if specs {
							answered(t, h, p, http.StatusNotFound, with("If-None-Match", stored))
							continue
						}
						if r := answered(t, h, p, http.StatusOK, with("If-None-Match", stored)); !slices.Equal(lineGems(r.Body.String()), []string{"tool"}) {
							t.Errorf("%s the build made with b lists:\n%s", when, r.Body)
						}
					}
				}
				withoutB("before the next build")
				tw := h.FormatData(ID).(*twin)
				tw.putErr = errors.New("the store does not answer")
				if err := RunIndex(t.Context(), tw, claimedSource{hostSource{h}, nil}, h.Ref().ID, false, tw.clock()); !errors.Is(err, tw.putErr) {
					t.Fatalf("the build that fails: %v", err)
				}
				withoutB("after a build that failed")
				tw.putErr = nil

				build()
				body := answered(t, h, p, http.StatusOK).Body.Bytes()
				if specs {
					zr, err := gzip.NewReader(bytes.NewReader(body))
					if err == nil {
						body, err = io.ReadAll(zr)
					}
					if err != nil {
						t.Fatal(err)
					}
				} else if got := lineGems(string(body)); !slices.Equal(got, []string{"acme", "tool"}) {
					t.Errorf("the next build lists %q", got)
				}
				if bytes.Contains(body, []byte("boot")) || bytes.Contains(body, []byte("9.0")) {
					t.Errorf("the next build still holds a gem of b:\n%q", body)
				}
			})
		}
	}
}

// TestR_GEMS_020_AFilteredFileOfABuildIsKeptPerReadsOfTheMembers: versions and names of a build for a caller whose names are filtered have an ETag,
// a length and a digest and are the bytes the request writes for the caller itself; callers of the same reads of every member share them
// and get a 304 without the state being read, others do not. A range is answered whole, since a build's filtered file does not grow at
// its end. Where a member's read has no read set, or the host seals no mark, nothing is kept and there is no ETag.
func TestR_GEMS_020_AFilteredFileOfABuildIsKeptPerReadsOfTheMembers(t *testing.T) {
	named := func(name, set string) formattest.Reader { return formattest.Reader{Reads: among(name), Set: set} }
	of := func(b, a formattest.Reader) memberCaller {
		return memberCaller{by: map[string]formattest.Reader{"b": b, "a": a}}
	}
	for _, p := range []string{pathVersions, pathNames} {
		t.Run(p, func(t *testing.T) {
			first := of(named("acme", "acme"), named("tool", "tool"))
			who := first
			h, _ := twoMembers(t, &who, nil)
			tw := h.FormatData(ID).(*twin)
			unkept := func(why string, c memberCaller) []byte {
				t.Helper()
				who = c
				r := answered(t, h, p, http.StatusOK, with("Range", "bytes=-3"))
				if r.Header().Get("ETag") != "" || r.Header().Get("Content-Length") != "" {
					t.Errorf("%s: %v", why, r.Header())
				}
				return r.Body.Bytes()
			}
			alone := unkept("a member's read without a read set", of(named("acme", "acme"), named("tool", "")))
			unsealed := first
			unsealed.unsealed = true
			if got := unkept("a host that seals nothing", unsealed); !bytes.Equal(got, alone) {
				t.Errorf("two requests of one reader wrote:\n%s\nand:\n%s", alone, got)
			}

			who = first
			r := answered(t, h, p, http.StatusOK, with("Range", "bytes=-3"))
			etag := r.Header().Get("ETag")
			if !bytes.Equal(r.Body.Bytes(), alone) || !slices.Equal(lineGems(r.Body.String()), []string{"acme", "tool"}) {
				t.Errorf("kept:\n%s\nwritten for the request:\n%s", r.Body, alone)
			}
			if etag == "" || r.Header().Get("Repr-Digest") != reprDigest(alone) || r.Header().Get("Content-Length") != strconv.Itoa(len(alone)) ||
				r.Header().Get("Accept-Ranges") != "" {
				t.Errorf("the headers of a kept file: %v", r.Header())
			}
			blobs := tw.blobs
			tw.blobs = nil
			if again := answered(t, h, p, http.StatusOK); !bytes.Equal(again.Body.Bytes(), alone) || again.Header().Get("ETag") != etag {
				t.Error("a second caller of the reads got another file")
			}
			h.ForgetRenditions()
			answered(t, h, p, http.StatusNotModified, with("If-None-Match", etag))
			tw.blobs = blobs

			// A reindex writes the same state at another time, which versions names in its header.
			if err := RunIndex(t.Context(), tw, claimedSource{hostSource{h}, nil}, h.Ref().ID, true, tw.clock().Add(time.Hour)); err != nil {
				t.Fatal(err)
			}
			fresh := answered(t, h, p, http.StatusOK, with("If-None-Match", etag))
			if p == pathVersions && bytes.Equal(fresh.Body.Bytes(), alone) {
				t.Errorf("after a reindex the file is the old one:\n%s", fresh.Body)
			}

			etag = fresh.Header().Get("ETag")
			seen := map[string]bool{etag: true}
			for _, c := range []struct {
				who  memberCaller
				want []string
			}{
				{of(named("boot", "boot"), named("tool", "tool")), []string{"boot", "tool"}},
				{of(named("tool", "tool"), named("acme", "acme")), nil}, // the first caller's sets, each of the other member
				{memberCaller{by: map[string]formattest.Reader{"b": named("acme", "acme")}}, []string{"acme", "tool"}},
				{memberCaller{by: map[string]formattest.Reader{"a": named("tool", "tool")}, lacks: []string{"b"}}, []string{"tool"}},
				{memberCaller{lacks: []string{"b"}}, []string{"tool"}}, // each of the two members read whole, the other not at all
				{memberCaller{lacks: []string{"a"}}, []string{"acme", "boot"}},
			} {
				who = c.who
				r := answered(t, h, p, http.StatusOK, with("If-None-Match", etag))
				if got := lineGems(r.Body.String()); !slices.Equal(got, c.want) || seen[r.Header().Get("ETag")] {
					t.Errorf("another caller got %q, want %q, under %s", got, c.want, r.Header().Get("ETag"))
				}
				seen[r.Header().Get("ETag")] = true
			}
		})
	}
}

// TestR_GEMS_020_AFilteredFileOfARemotesBuildIsKeptPerReadSet: a remote with delivery rules serves a caller whose read depends on the name its build
// filtered, kept for the read set with an ETag that a new build changes.
func TestR_GEMS_020_AFilteredFileOfARemotesBuildIsKeptPerReadSet(t *testing.T) {
	who := formattest.Reader{Reads: among("acme", "rack"), Set: "both"}
	up := &formattest.MemRemote{Docs: map[string][]byte{pathVersions: []byte(keptVersions)}}
	o := hostOptions()
	o.Class, o.RemoteURL, o.Remote = formats.Remote, kitUpstream, up
	o.Reader = func() formattest.Reader { return who }
	o.Delivery = &formattest.DeliveryRules{Mode: rc.AllExceptBlocked, Rules: []rules.Rule{{Kind: rc.KindPackage, Name: "rack", Effect: rc.Block}}}
	h := formattest.NewHost(New(), o)
	tw := h.FormatData(ID).(*twin)
	tw.storeDocument(h.Ref().ID, pathVersions, up.Docs[pathVersions])
	tw.buildsFor(h)
	first := answered(t, h, pathVersions, http.StatusOK)
	etag := first.Header().Get("ETag")
	if got := lineGems(first.Body.String()); !slices.Equal(got, []string{"acme"}) || etag == "" {
		t.Fatalf("lists %q, %v", got, first.Header())
	}
	answered(t, h, pathVersions, http.StatusNotModified, with("If-None-Match", etag))

	up.Docs[pathVersions] = []byte(keptVersions + "acme 1.2 " + upMD5 + "\n")
	tw.storeDocument(h.Ref().ID, pathVersions, up.Docs[pathVersions])
	// The build the first request asks for is served from the request after it.
	answered(t, h, pathVersions, http.StatusNotModified, with("If-None-Match", etag))
	if r := answered(t, h, pathVersions, http.StatusOK, with("If-None-Match", etag)); !strings.Contains(r.Body.String(), "acme 1.0,1.1,1.2 ") {
		t.Errorf("after a new build:\n%s", r.Body)
	}
}

// TestR_GEMS_026_AKeptFileIsOfItsEndpointAndExposure: a caller who reads every gem is sent versions of a remote, and of a build, as the
// endpoint exposes it, kept under the endpoint and its exposure: another endpoint, or other rules of it, has another file and another ETag.
func TestR_GEMS_026_AKeptFileIsOfItsEndpointAndExposure(t *testing.T) {
	remote, _ := keptRemote(&formattest.Reader{})
	virtual, _ := twoMembers(t, &memberCaller{}, nil)
	for name, h := range map[string]*formattest.Host{"a remote": remote, "a build": virtual} {
		t.Run(name, func(t *testing.T) {
			seen := map[string]bool{}
			for _, c := range []struct {
				endpoint, exposure, hide string
			}{{"one", "x", "1.0"}, {"one", "y", "9.0"}, {"two", "x", "3.0"}} {
				ask := func() (body, etag string) {
					rq, err := h.NewRequest(t.Context(), http.MethodGet, pathVersions, nil)
					if err != nil {
						t.Fatal(err)
					}
					rq.Endpoint = formats.EndpointFacts{Name: c.endpoint, Exposure: hidden{c.hide: true}, ExposureFingerprint: c.exposure}
					w, serve := httptest.NewRecorder(), New().handleRemoteIndex
					if h == virtual {
						serve = New().handleBuilt
					}
					if err := serve(t.Context(), rq, w, mediaText); err != nil {
						t.Fatal(err)
					}
					return w.Body.String(), w.Header().Get("ETag")
				}
				body, etag := ask()
				if strings.Contains(body, " "+c.hide+" ") || etag == "" || seen[etag] {
					t.Errorf("%+v is sent under %q:\n%s", c, etag, body)
				}
				seen[etag] = true
				if again, same := ask(); again != body || same != etag {
					t.Errorf("%+v is sent another file the second time", c)
				}
			}
		})
	}
}
