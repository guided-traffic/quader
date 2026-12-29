package rubygems

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
	"github.com/guided-traffic/quader/internal/observability"
	"github.com/guided-traffic/quader/test/cputime"
)

// The bounds of a build and of what a filtered caller is sent (Q-GEMS-56 to Q-GEMS-59), each lowered so that at most 3 KB
// pass it. Over the twin, no gem's bytes; milliseconds.

// set gives a bound a value for the test.
func set(t *testing.T, bound *int, v int) {
	t.Helper()
	was := *bound
	*bound = v
	t.Cleanup(func() { *bound = was })
}

// numbered are the versions 1.<from>.0 to 1.<to-1>.0, joined as a versions line lists them.
func numbered(from, to int) string {
	vs := make([]string, 0, to-from)
	for i := from; i < to; i++ {
		vs = append(vs, fmt.Sprintf("1.%d.0", i))
	}
	return strings.Join(vs, ",")
}

// addedUp is what a versions file says of a gem to a client that adds its lines up: its versions and its last MD5; lines is how many it has.
func addedUp(t *testing.T, doc, name string) (state string, lines int) {
	t.Helper()
	v, err := index.ParseVersions([]byte(doc))
	if err != nil {
		t.Fatalf("%v:\n%s", err, doc)
	}
	var ls []index.VersionsLine
	for _, l := range v.Lines {
		if l.Name == name {
			ls = append(ls, l)
		}
	}
	g := index.Fold(name, ls)
	return index.JoinEntries(g.Versions) + " " + g.MD5, len(ls)
}

// hidden is a view that hides versions of any gem.
type hidden map[string]bool

func (hidden) Package(string) bool              { return true }
func (h hidden) Version(_, version string) bool { return !h[version] }

// filtered is a document of a build as a caller is sent it from whom versions are hidden.
func (fx *buildFixture) filtered(b rows.Build, path string, hide ...string) string {
	fx.tb.Helper()
	h := hidden{}
	for _, v := range hide {
		h[v] = true
	}
	w := httptest.NewRecorder()
	rq := &formats.Request{Request: httptest.NewRequest(http.MethodGet, "/", nil), Path: formats.Path{Path: path}}
	x, ok := filteredBuild(rq, fx.t, b, &builtCaller{show: func(_ int64, name string, es []index.Entry) []index.Entry {
		var out []index.Entry
		for _, e := range es {
			if h.Version(name, e.Version) {
				out = append(out, e)
			}
		}
		return out
	}})
	if !ok {
		fx.tb.Fatal("the build has no state")
	}
	if err := x.stream(context.Background(), w, rq, ""); err != nil {
		fx.tb.Fatal(err)
	}
	return w.Body.String()
}

// TestR_GEMS_020_AGemOfManyVersionsTakesSeveralLines: a gem whose entries pass the size of a piece is written as several lines in the build's
// state and in its versions, each versions line with the gem's MD5; the next run reads every entry back and appends the change alone, and
// a filtered caller is served every version it may see and the name once. Until this held, the next run of a name past 2 MiB of state failed
// (SR-044). 200 versions, 2 KB, with pieces of 256 bytes.
func TestR_GEMS_020_AGemOfManyVersionsTakesSeveralLines(t *testing.T) {
	set(t, &linePieceBytes, 256)
	fx := newBuildFixture(t, nil)
	up := upHeader + "big " + numbered(0, 200) + " " + upMD5 + "\nrack 3.0.0 " + upMD5 + "\n"
	fx.upstream(up)
	first := fx.run()
	doc := fx.file(first, rows.BuildVersions)
	if got, lines := addedUp(t, doc, "big"); got != numbered(0, 200)+" "+upMD5 || lines < 5 {
		t.Fatalf("%d lines of the gem add up to %s", lines, got)
	}
	for l := range strings.Lines(doc) {
		if len(l) > 256+len("big ")+len(upMD5)+2 {
			t.Errorf("a line of %d bytes: %s", len(l), l)
		}
	}

	fx.upstream(up + "big -1.7.0,1.200.0 fedcba9876543210fedcba9876543210\n")
	second := fx.run()
	if got, want := strings.TrimPrefix(fx.file(second, rows.BuildVersions), doc), "big -1.7.0,1.200.0 fedcba9876543210fedcba9876543210\n"; got != want {
		t.Errorf("the second run appended %q, want %q", got, want)
	}
	all := numbered(0, 7) + "," + numbered(8, 201)
	state, err := readServed(context.Background(), fx.t, second.Files[rows.BuildState])
	if err != nil {
		t.Fatal(err)
	}
	if big := state["big"]; index.JoinEntries(big.raw) != all || index.JoinEntries(big.entries) != all {
		t.Errorf("the state reads back as %+v", big)
	}
	if got, _ := addedUp(t, fx.filtered(second, pathVersions), "big"); got != all+" fedcba9876543210fedcba9876543210" {
		t.Errorf("a filtered caller's versions add up to %s", got)
	}
	if got := fx.filtered(second, pathNames); got != "---\nbig\nrack\n" {
		t.Errorf("a filtered caller's names %q", got)
	}
}

// TestR_GEMS_020_APieceNamesTheMD5OnlyWhereNothingWasLeftOut: the lines a filtered caller is sent of a gem in three pieces end with the gem's MD5
// when no entry was left out, and with the 32 zeros when one of any piece was, also when that piece is left out whole (Q-GEMS-25, Q-GEMS-56).
func TestR_GEMS_020_APieceNamesTheMD5OnlyWhereNothingWasLeftOut(t *testing.T) {
	set(t, &linePieceBytes, 20) // three entries of three characters
	fx := newBuildFixture(t, nil)
	fx.upstream(upHeader + "big 1.0,2.0,3.0,4.0,5.0,6.0,7.0 " + upMD5 + "\nrack 9.0 " + upMD5 + "\n")
	b := fx.run()
	for _, c := range []struct {
		hide []string
		want string
	}{
		{nil, "big 1.0,2.0,3.0 0\nbig 4.0,5.0,6.0 0\nbig 7.0 M\n"},
		{[]string{"1.0"}, "big 2.0,3.0 0\nbig 4.0,5.0,6.0 0\nbig 7.0 0\n"},
		{[]string{"4.0", "5.0", "6.0"}, "big 1.0,2.0,3.0 0\nbig 7.0 0\n"},
		{[]string{"7.0"}, "big 1.0,2.0,3.0 0\nbig 4.0,5.0,6.0 0\n"},
	} {
		want := strings.NewReplacer(" 0\n", " "+zeroMD5+"\n", " M\n", " "+upMD5+"\n").Replace(c.want) + "rack 9.0 " + upMD5 + "\n"
		if _, got, _ := strings.Cut(fx.filtered(b, pathVersions, c.hide...), "---\n"); got != want {
			t.Errorf("without %v:\n%s\nwant:\n%s", c.hide, got, want)
		}
	}
	if got := fx.filtered(b, pathNames, "1.0", "2.0", "3.0"); got != "---\nbig\nrack\n" {
		t.Errorf("names without the first piece: %q", got)
	}

	// A member's own entries can take more pieces than those its rules deliver: the last line still holds served ones.
	raw, _ := index.ParseEntries("1.0,2.0,3.0,4.0,5.0,6.0,7.0")
	lines := strings.Split(strings.TrimSpace(string(stateOf([]string{"big"}, map[string]*servedName{
		"big": {member: brID, raw: raw, rawMD5: upMD5, entries: raw[:2], md5: zeroMD5},
	}))), "\n")
	if last := lines[len(lines)-1]; len(lines) != 3 || !strings.Contains(last, `"r":"7.0"`) || !strings.Contains(last, `"s":"1.0,2.0"`) {
		t.Errorf("the state of a gem whose rules leave two versions: %q", lines)
	}
}

// brokenState is the twin whose store fails while a build's state is read.
type brokenState struct {
	*twin
	state [32]byte
	err   error
}

func (s brokenState) OpenBlob(ctx context.Context, b rows.Blob, off, n int64) (io.ReadCloser, error) {
	rc, err := s.twin.OpenBlob(ctx, b, off, n)
	if err != nil || b.SHA256 != s.state {
		return rc, err
	}
	return io.NopCloser(io.MultiReader(io.LimitReader(rc, n/2), failing{s.err})), nil
}

type failing struct{ err error }

func (f failing) Read([]byte) (int, error) { return 0, f.err }

// TestR_GEMS_020_AStateThatDoesNotReadCostsOneWholeRun: a build whose state is damaged is no old build: the next run writes every file anew and
// says so in the log, and the run after it appends again. A failure of the store while the state is read ends the run, also one that
// reads like a cut document, and the build stays (Q-GEMS-59).
func TestR_GEMS_020_AStateThatDoesNotReadCostsOneWholeRun(t *testing.T) {
	set(t, &linePieceBytes, 20)
	fx := newBuildFixture(t, nil)
	up := upHeader + "big 1.0,2.0,3.0,4.0,5.0 " + upMD5 + "\n"
	fx.upstream(up)
	b := fx.run()
	state := b.Files[rows.BuildState].SHA256
	good := fx.t.blobs[state]
	first, _, _ := bytes.Cut(good, []byte("\n"))
	fx.upstream(up + "rack 3.0 " + upMD5 + "\n")

	for _, err := range []error{errors.New("the store is away"), io.ErrUnexpectedEOF} {
		st := brokenState{twin: fx.t, state: state, err: err}
		if got := RunIndex(context.Background(), st, fx, bvID, false, fx.now); !errors.Is(got, err) {
			t.Errorf("a store that fails with %v: %v", err, got)
		}
		if now, _, _ := fx.t.Build(context.Background(), bvID); now.Files[rows.BuildState].SHA256 != state {
			t.Fatalf("a store that fails with %v replaced the build", err)
		}
	}

	for name, bad := range map[string]string{
		"no JSON":                         "\x00\x01",
		"a cut line":                      string(good[:len(good)-5]),
		"an unfinished name":              string(first) + "\n",
		"a name inside an unfinished one": string(first) + "\n" + `{"n":"rack","m":3,"r":"3.0","s":"3.0","sm":""}` + "\n",
		"an entry without a version":      `{"n":"big","m":3,"r":"1.0,,2.0","s":"1.0","sm":""}` + "\n",
	} {
		fx.t.builds[bvID] = b
		fx.t.blobs[state] = []byte(bad)
		b.Files[rows.BuildState] = rows.Blob{SHA256: state, Size: int64(len(bad))}
		var logs bytes.Buffer
		ctx := observability.ContextWithLogger(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)))
		if err := RunIndex(ctx, fx.t, fx, bvID, false, fx.now.AddDate(0, 0, 1)); err != nil {
			t.Fatalf("%s: %v", name, err)
		}
		whole, _, _ := fx.t.Build(ctx, bvID)
		doc := fx.file(whole, rows.BuildVersions)
		if got, _ := addedUp(t, doc, "big"); got != "1.0,2.0,3.0,4.0,5.0 "+upMD5 || !strings.HasPrefix(doc, "created_at: 2026-12-11T") ||
			!strings.Contains(doc, "rack 3.0 ") {
			t.Errorf("%s: the next run wrote\n%s", name, doc)
		}
		if n := strings.Count(logs.String(), "level=WARN"); n != 1 || !strings.Contains(logs.String(), "it/gems") {
			t.Errorf("%s: %d warnings: %s", name, n, logs.String())
		}
	}
}

// TestR_GEMS_016_ALineOfAnUpstreamTooLongToReadIsPassed: an upstream's versions with a line past the bound between two gems is read on after it, by
// the build, whose log names the member and the gem, and for a filtered caller. A line that does not read is not sent to a caller from
// whom versions are hidden, and the gem's later lines carry the 32 zeros (Q-GEMS-58, SR-304).
func TestR_GEMS_016_ALineOfAnUpstreamTooLongToReadIsPassed(t *testing.T) {
	set(t, &upstreamLineBytes, 64)
	doc := upHeader + "acme 1.0 " + upMD5 + "\nbig " + numbered(0, 40) + " " + upMD5 + "\nrack 1.0,,2.0 " + upMD5 + "\nrack 3.0 " + upMD5 +
		"\nzeitwerk 1.0,2.0 " + upMD5 + "\n"
	fx := newBuildFixture(t, nil)
	fx.upstream(doc)
	var logs bytes.Buffer
	ctx := observability.ContextWithLogger(context.Background(), slog.New(slog.NewTextHandler(&logs, nil)))
	if err := RunIndex(ctx, fx.t, fx, bvID, false, fx.now); err != nil {
		t.Fatal(err)
	}
	b, _, _ := fx.t.Build(ctx, bvID)
	if got := fx.file(b, rows.BuildNames); got != "---\nacme\nrack\nzeitwerk\n" {
		t.Errorf("the build's names %q", got)
	}
	if got := logs.String(); strings.Count(got, "level=WARN") != 1 || !strings.Contains(got, "member=it/gems-remote gem=big ") {
		t.Errorf("the job's log: %s", got)
	}

	sent := func(view formats.ExposureView) string {
		w := httptest.NewRecorder()
		rq := &formats.Request{Request: httptest.NewRequest(http.MethodGet, "/", nil), Path: formats.Path{Path: pathVersions}, Repo: &fx.repo}
		rq.Endpoint.Exposure = view
		d := &formats.RemoteDocument{Open: func(context.Context) (io.ReadCloser, error) { return io.NopCloser(strings.NewReader(doc)), nil }}
		if err := filteredDocument(rq, d, func(string) bool { return true }, everyGem).stream(context.Background(), w, rq, ""); err != nil {
			t.Fatal(err)
		}
		return strings.TrimPrefix(w.Body.String(), upHeader)
	}
	if got, want := sent(nil), "acme 1.0 "+upMD5+"\nrack 1.0,,2.0 "+upMD5+"\nrack 3.0 "+upMD5+"\nzeitwerk 1.0,2.0 "+upMD5+"\n"; got != want {
		t.Errorf("a caller with hidden names:\n%s\nwant:\n%s", got, want)
	}
	if got, want := sent(hidden{"2.0": true}), "acme 1.0 "+upMD5+"\nrack 3.0 "+zeroMD5+"\nzeitwerk 1.0 "+zeroMD5+"\n"; got != want {
		t.Errorf("a caller with hidden versions:\n%s\nwant:\n%s", got, want)
	}
}

// TestR_GEMS_016_AVersionsPastTheMostABuildReadsLeavesTheOldBuild: a member's versions of more entries than a build reads ends the run, read whole or by
// its tail, the entries before the cursor counted; so does the end of the context, and the old build stays served (Q-GEMS-57, SR-045).
func TestR_GEMS_016_AVersionsPastTheMostABuildReadsLeavesTheOldBuild(t *testing.T) {
	set(t, &maxVersionsEntries, 10)
	fx := newBuildFixture(t, nil)
	up := upHeader + "big " + numbered(0, 8) + " " + upMD5 + "\n"
	fx.upstream(up)
	b := fx.run()
	if b.Cursors[0].Entries != 8 {
		t.Fatalf("the cursor counts %+v", b.Cursors[0])
	}
	refused := func(name string, whole bool) {
		t.Helper()
		err := RunIndex(context.Background(), fx.t, fx, bvID, whole, fx.now)
		now, _, _ := fx.t.Build(context.Background(), bvID)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeContentRefused || now.Failure != "A member's versions is larger than the most a build reads." {
			t.Errorf("%s: %v, recorded %q", name, err, now.Failure)
		}
		if now.Files[rows.BuildVersions] != b.Files[rows.BuildVersions] {
			t.Errorf("%s: the old build is gone", name)
		}
	}
	fx.upstream(up + "rack 1.0,2.0,3.0 " + upMD5 + "\n")
	refused("the tail", false)
	refused("the whole file", true)

	fx.upstream(up + "rack 1.0,2.0 " + upMD5 + "\n")
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	if err := RunIndex(ctx, fx.t, fx, bvID, false, fx.now); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled run: %v", err)
	}
	if b = fx.run(); b.Cursors[0].Entries != 10 {
		t.Errorf("the tail's cursor counts %+v", b.Cursors[0])
	}
}

// TestR_GEMS_020_ARunComparesAGemsVersionsInLinearTime: what a run appends for a gem and whether its member holds more than its upstream lists are
// found in time linear in the gem's versions (SR-045). 2,000 against 16,000 versions, half of them new.
func TestR_GEMS_020_ARunComparesAGemsVersionsInLinearTime(t *testing.T) {
	run := func(n int) func() {
		es := make([]index.Entry, n+n/2)
		for i := range es {
			es[i].Version = strconv.Itoa(i)
		}
		old, now := &servedName{entries: es[:n]}, &servedName{entries: es[n/2:]}
		return func() {
			if l, _ := appendLine("g", old, now); len(l.Versions) != n {
				t.Fatalf("%d entries appended, want %d", len(l.Versions), n)
			}
			if sv := serve(BuildMember{}, "g", index.GemState{Versions: es[:n], MD5: upMD5}, es[:n]); sv.md5 != upMD5 {
				t.Fatalf("the files a remote holds of what its upstream lists: MD5 %s", sv.md5)
			}
		}
	}
	cputime.Linear(t, "the comparisons of a run", run(16_000/cputime.GrowthFactor), run(16_000))
}
