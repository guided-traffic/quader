package condapkg_test

import (
	"archive/tar"
	"context"
	"errors"
	"fmt"
	"io"
	"math/rand/v2"
	"strings"
	"sync"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

const helloConda = "acme-hello-1.0.0-py_0.conda"

// R-CONDA-004: the files conda-package-handling 2.6.0 wrote (testdata/make-fixtures.sh), a .conda and a .tar.bz2 of one tree, read
// alike: index.json, run_exports.json and about.json. Milliseconds; 1,071 and 561 bytes.
func TestR_CONDA_004_ThePackagesCondaWritesAreRead(t *testing.T) {
	for _, file := range []string{helloConda, "acme-hello-1.0.0-py_0.tar.bz2"} {
		t.Run(file, func(t *testing.T) {
			p, err := read(t, fixture(t, file), file, "noarch")
			if err != nil {
				t.Fatal(err)
			}
			ix := p.Index
			if ix.Name != "acme-hello" || ix.Version != "1.0.0" || ix.Build != "py_0" || ix.BuildNumber != 0 || ix.Subdir != "noarch" ||
				ix.Noarch != condapkg.NoarchPython || ix.License != "MIT" || len(ix.Depends) != 1 || ix.Depends[0] != "python >=3.9" {
				t.Fatalf("index %+v", ix)
			}
			if _, ok := ix.Members["platform"]; ok || string(ix.Members["timestamp"]) != "1765929600000" {
				t.Errorf("members %v", ix.Members)
			}
			if string(p.RunExports) != `{"weak":["acme-hello >=1.0.0"]}` {
				t.Errorf("run_exports %s", p.RunExports)
			}
			if !strings.Contains(string(p.About), `"summary": "Says hello."`) {
				t.Errorf("about %s", p.About)
			}
		})
	}
}

// R-CONDA-004: a .conda is refused for its envelope (CEP-35) and for its info member: a member deflated, one too many or missing, a
// format version other than 2, an info file above its bound or compressed past the ratio, index.json twice or missing, an entry outside info/, a link that leaves
// the package. Each 400 conda_invalid_package; microseconds; files under 2 KB.
func TestR_CONDA_004_AConda(t *testing.T) {
	const stem = "acme-hello-1.0.0-py_0"
	info := infoOf(indexHello)
	infoMember := "info-" + stem + ".tar.zst"
	cases := []struct {
		name string
		src  func() source
		what string
	}{
		{"its info member is deflated", func() source {
			return zipOf(t, []member{
				{name: "metadata.json", body: []byte(`{"conda_pkg_format_version": 2}`)},
				{name: "pkg-" + stem + ".tar.zst", body: tarZst(t, nil)},
				{name: infoMember, body: tarZst(t, info), deflate: true},
			})
		}, "is compressed"},
		{"a fourth member", func() source { return condaOf(t, stem, info, member{name: "extra.json", body: []byte("{}")}) }, "more than 3 entries"},
		{"a member of another stem", func() source {
			return zipOf(t, []member{
				{name: "metadata.json", body: []byte(`{"conda_pkg_format_version": 2}`)},
				{name: "pkg-other-1-0.tar.zst", body: tarZst(t, nil)},
				{name: infoMember, body: tarZst(t, info)},
			})
		}, `"pkg-other-1-0.tar.zst" is not one of a .conda`},
		{"no pkg member", func() source {
			return zipOf(t, []member{{name: "metadata.json", body: []byte(`{"conda_pkg_format_version": 2}`)}, {name: infoMember, body: tarZst(t, info)}})
		}, "is missing"},
		{"format version 1", func() source {
			return zipOf(t, []member{
				{name: "metadata.json", body: []byte(`{"conda_pkg_format_version": 1}`)},
				{name: "pkg-" + stem + ".tar.zst", body: tarZst(t, nil)},
				{name: infoMember, body: tarZst(t, info)},
			})
		}, "format version"},
		{"no zip", func() source { return source("not a zip at all, but long enough to be looked at") }, "not a zip archive"},
		{"index.json above 1 MiB", func() source {
			return condaOf(t, stem, []entry{{name: "info/index.json", body: "{", zeros: condapkg.MaxInfoFileBytes}})
		}, "larger than 1048576 bytes"},
		{"index.json compressed past 100:1", func() source {
			return condaOf(t, stem, []entry{{name: "info/index.json", body: "{", zeros: 900 << 10}})
		}, "compresses by more than 100:1"},
		{"index.json twice", func() source {
			return condaOf(t, stem, append(info, entry{name: "./info/index.json", body: indexHello}))
		}, "used by two entries"},
		{"index.json in another letter case", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/Index.json", body: indexHello}))
		}, `"info/Index.json" is another spelling of info/index.json`},
		{"run_exports.json in another letter case", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/RUN_EXPORTS.json", body: "{}"}))
		}, `"info/RUN_EXPORTS.json" is another spelling of info/run_exports.json`},
		{"about.json in another letter case", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/About.json", body: "{}"}))
		}, `"info/About.json" is another spelling of info/about.json`},
		{"the older list of files in another letter case", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/files", body: "share/x\n"}, entry{name: "info/FILES", body: "bin/.acme-hello-post-link.sh\n"}))
		}, `"info/FILES" is another spelling of info/files`},
		{"paths.json in another letter case", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/Paths.json", body: `{"paths":[]}`}))
		}, `"info/Paths.json" is another spelling of info/paths.json`},
		{"no index.json", func() source { return condaOf(t, stem, info[1:]) }, "info/index.json is not a JSON object"},
		{"an entry outside info/", func() source {
			return condaOf(t, stem, append(info, entry{name: "share/acme/hello.txt", body: "hello\n"}))
		}, "outside info/"},
		{"an entry that climbs out", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/../../etc/x", body: "x"}))
		}, "lies outside the archive"},
		{"a link that leaves the package", func() source {
			return condaOf(t, stem, append(info, entry{name: "info/x", body: "/etc/passwd", typ: tar.TypeSymlink}))
		}, "absolute path"},
		{"index.json a link", func() source {
			return condaOf(t, stem, append(info[1:], entry{name: "info/index.json", body: "about.json", typ: tar.TypeSymlink}))
		}, "is not a regular file"},
	}
	if _, err := read(t, condaOf(t, stem, info), helloConda, "noarch"); err != nil {
		t.Fatalf("the built package: %v", err)
	}
	if p, err := read(t, condaOf(t, stem, []entry{info[0], {name: "info/.//run_exports.json", body: info[1].body}}), helloConda, "noarch"); err != nil ||
		p.RunExports == nil {
		t.Fatalf("run_exports.json behind /.//, which conda unpacks to its place: %s, %v", p.RunExports, err)
	}
	for _, c := range cases {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, c.src(), helloConda, "noarch")
			wantRefused(t, err, c.what)
		})
	}
}

// R-CONDA-004 (Q-CONDA-86): info/ is held to the bounds of a pass that keeps nothing, whatever a package ships in it: a test suite of
// 65 MiB, one of more entries than the tar reader's default of 10,000, and one that ends with a file it holds 65 MiB before (Q-ARCH-7330)
// are read. The zeros are written in chunks and never held. About 0.3 s; files of about 8, 30 and 13 kB.
func TestR_CONDA_004_ALargeInfoIsRead(t *testing.T) {
	const stem = "acme-hello-1.0.0-py_0"
	many := infoOf(indexHello)
	for i := len(many); i <= untrusted.DefaultLimits().Entries; i++ {
		many = append(many, entry{name: fmt.Sprintf("info/test/%d", i)})
	}
	noise := make([]byte, 4<<10)
	rand.NewChaCha8([32]byte{}).Read(noise)
	for name, info := range map[string][]entry{
		"65 MiB":         append(infoOf(indexHello), entry{name: "info/test/zeros", zeros: 65 << 20}),
		"10,001 entries": many,
		"a match 65 MiB back": append(infoOf(indexHello), entry{name: "info/test/a", body: string(noise)},
			entry{name: "info/test/zeros", zeros: 65 << 20}, entry{name: "info/test/b", body: string(noise)}),
	} {
		t.Run(name, func(t *testing.T) {
			if p, err := read(t, condaOf(t, stem, info), helloConda, "noarch"); err != nil || p.Index.Name != "acme-hello" || p.RunExports == nil {
				t.Fatalf("%+v, %v", p.Index, err)
			}
		})
	}
}

// R-CONDA-004 (Q-CONDA-86): the walk of info/ leaves out the ratio of the archive as a whole, in both forms: a file of zeros it passes over
// refuses no package, whatever the allowance beside that ratio. Milliseconds; files of at most 2 KB, 4 MiB of zeros decompressed.
func TestR_CONDA_004_TheWalkOfInfoLeavesOutTheRatioOfTheArchive(t *testing.T) {
	lim := untrusted.DefaultLimits()
	lim.RatioAllowance = 64 << 10
	for file, src := range map[string]source{
		helloConda:                      condaOf(t, "acme-hello-1.0.0-py_0", append([]entry{{name: "info/zeros", zeros: 1 << 20}}, infoOf(indexHello)...)),
		"acme-hello-1.0.0-py_0.tar.bz2": fixture(t, "crafted-zeros-first.tar.bz2"),
	} {
		if p, err := condapkg.Read(t.Context(), src, fileName(t, file), "noarch", lim); err != nil || p.Index.Name != "acme-hello" {
			t.Errorf("%s: %+v, %v", file, p.Index, err)
		}
	}
}

// R-CONDA-004 (Q-CONDA-86): what the walk of info/ passes is bounded alike in both forms: the caller's StreamBytes, compressed and
// decompressed (the .tar.bz2 in TestR_CONDA_004_ATarBz2), and the walk's own count of entries. Milliseconds; files of at most 2 KB, 1 MiB
// of zeros decompressed.
func TestR_CONDA_004_TheWalkOfInfoIsBounded(t *testing.T) {
	const stem = "acme-hello-1.0.0-py_0"
	const bz2 = "acme-hello-1.0.0-py_0.tar.bz2"
	lim := untrusted.DefaultLimits()
	lim.StreamBytes = 1 << 20
	_, err := condapkg.Read(t.Context(), condaOf(t, stem, append(infoOf(indexHello), entry{name: "info/zeros", zeros: 1<<20 + 1})),
		fileName(t, helloConda), "noarch", lim)
	wantRefused(t, err, "unpacks to more than 1048576 bytes")
	lim.StreamBytes = 100
	_, err = condapkg.Read(t.Context(), condaOf(t, stem, infoOf(indexHello)), fileName(t, helloConda), "noarch", lim)
	wantRefused(t, err, "larger than 100 bytes")
	if _, err := condapkg.Read(t.Context(), condaOf(t, stem, infoOf(indexHello)), fileName(t, helloConda), "noarch", untrusted.Limits{}); err != nil {
		t.Errorf("limits the caller left unset: %v", err)
	}

	defer condapkg.SetInfoEntries(3)()
	if _, err := read(t, condaOf(t, stem, infoOf(indexHello)), helloConda, "noarch"); err != nil {
		t.Errorf("as many entries as the bound: %v", err)
	}
	_, err = read(t, condaOf(t, stem, append(infoOf(indexHello), entry{name: "info/one-more"})), helloConda, "noarch")
	wantRefused(t, err, "holds more than 3 entries")
	_, err = read(t, fixture(t, bz2), bz2, "noarch")
	wantRefused(t, err, "holds more than 3 entries")
}

// R-CONDA-004: what older tools wrote (testdata/old/make-fixtures.sh) is read: every Zstandard frame of conda-package-handling before 2.0.2
// declares a window of 128 MiB whatever it holds (Q-ARCH-1598), and 1.7.0 left metadata.json empty (Q-CONDA-82). Anything else in
// metadata.json that is not format version 2 stays refused. Milliseconds; files of 982 and 1,118 bytes.
func TestR_CONDA_004_PackagesOfOlderToolsAreRead(t *testing.T) {
	for _, build := range []string{"cph170_0", "cph201_0"} {
		file := "acme-early-1.0.0-" + build + ".conda"
		p, err := read(t, fixture(t, "old/"+file), file, "noarch")
		if err != nil || p.Index.Build != build || !strings.Contains(string(p.About), "older tool") {
			t.Errorf("%s: %+v, about %s, %v", file, p.Index, p.About, err)
		}
	}
	const stem = "acme-hello-1.0.0-py_0"
	for body, what := range map[string]string{
		"": "", " ": "not a JSON object", "{}": "format version", `{"conda_pkg_format_version": 3}`: "format version",
	} {
		_, err := read(t, zipOf(t, []member{
			{name: "metadata.json", body: []byte(body)},
			{name: "pkg-" + stem + ".tar.zst", body: tarZst(t, nil)},
			{name: "info-" + stem + ".tar.zst", body: tarZst(t, infoOf(indexHello))},
		}), helloConda, "noarch")
		if what != "" {
			wantRefused(t, err, what)
		} else if err != nil {
			t.Errorf("an empty metadata.json: %v", err)
		}
	}
}

// slowGuard refuses a charge after the deadline of the read has passed, as the memory guard does that waited for room. It waits on the
// clock of a synctest bubble, which moves only while it waits: the deadline can pass nowhere else in the read.
type slowGuard struct{ formattest.WorkLedger }

func (g *slowGuard) ChargeWork(ctx context.Context, n int64) (func(), error) {
	time.Sleep(2 * untrusted.DefaultLimits().Deadline)
	return g.WorkLedger.ChargeWork(ctx, n)
}

// R-CONDA-004 (Q-CONDA-81): what the decoder of the info member allocates is charged to the work memory of the read before it does, and
// given back when the read ends, whatever it ends with; a guard without room ends it with its own 503, also where the read's deadline
// passed while it waited, and never with a refusal of the file. A .tar.bz2 is charged the names of its entries and one
// block. Milliseconds; files of at most 1,118 bytes.
func TestR_CONDA_004_TheDecodersMemoryIsCharged(t *testing.T) {
	const old = "acme-early-1.0.0-cph170_0.conda"
	src := fixture(t, "old/"+old)
	lim := untrusted.DefaultLimits()
	var l formattest.WorkLedger
	if _, err := condapkg.Read(l.In(t.Context()), src, fileName(t, old), "noarch", lim); err != nil || l.Held != 0 {
		t.Fatalf("%d bytes held after the read, %v", l.Held, err)
	}
	// Twice the window of one block, the look's few hundred bytes, and one step of a meter for each of the three readers of entries.
	if l.Charged < 256<<10 || l.Charged > 460<<10 {
		t.Errorf("%d bytes charged", l.Charged)
	}
	l = formattest.WorkLedger{}
	_, err := condapkg.Read(l.In(t.Context()), src, fileName(t, old), "linux-64", lim)
	wantRefused(t, err, "subdir")
	broken := condaOf(t, "acme-hello-1.0.0-py_0", append(infoOf(indexHello), entry{name: "etc/x", body: "x"}))
	_, err = condapkg.Read(l.In(t.Context()), broken, fileName(t, helloConda), "noarch", lim)
	wantRefused(t, err, "outside info/")
	if l.Charged == 0 || l.Held != 0 {
		t.Errorf("reads that failed: %d bytes charged, %d held", l.Charged, l.Held)
	}
	full := slowGuard{formattest.WorkLedger{Refuse: true}}
	synctest.Test(t, func(t *testing.T) {
		_, err := condapkg.Read(workmem.With(t.Context(), &full), src, fileName(t, old), "noarch", lim)
		if e, ok := errs.As(err); !ok || e.Code != errs.CodeServerBusy {
			t.Errorf("a guard without room: %v", err)
		}
	})
	const bz2 = "acme-hello-1.0.0-py_0.tar.bz2"
	l = formattest.WorkLedger{}
	if _, err := condapkg.Read(l.In(t.Context()), fixture(t, bz2), fileName(t, bz2), "noarch", lim); err != nil || l.Charged != (64+3700)<<10 || l.Held != 0 {
		t.Errorf("a .tar.bz2: %d bytes charged, %d held, %v", l.Charged, l.Held, err)
	}
}

// R-CONDA-004: what index.json names is held to the path: the file name, the subdir, and a noarch package in noarch. Microseconds;
// files under 1 KB.
func TestR_CONDA_004_TheIndexAgreesWithThePath(t *testing.T) {
	const stem = "acme-hello-1.0.0-py_0"
	linux := strings.Replace(strings.Replace(indexHello, `"noarch":"python",`, "", 1), `"subdir":"noarch"`, `"subdir":"linux-64"`, 1)
	for _, c := range []struct {
		name, index, subdir, what string
	}{
		{"another subdir than the path", linux, "osx-arm64", `names the subdir "linux-64", the path "osx-arm64"`},
		{"a noarch package in linux-64", strings.Replace(indexHello, `"subdir":"noarch"`, `"subdir":"linux-64"`, 1), "linux-64", "a noarch package lies in noarch"},
		{"another version", strings.Replace(indexHello, `"1.0.0"`, `"1.0.1"`, 1), "noarch", "the file name"},
		{"another name", strings.Replace(indexHello, `"acme-hello"`, `"acme-other"`, 1), "noarch", "the file name"},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, condaOf(t, stem, infoOf(c.index)), helloConda, c.subdir)
			wantRefused(t, err, c.what)
		})
	}
	p, err := read(t, condaOf(t, stem, infoOf(linux)), helloConda, "linux-64")
	if err != nil || p.Index.Subdir != "linux-64" || p.Index.Noarch != "" {
		t.Fatalf("%+v, %v", p.Index, err)
	}
}

// R-CONDA-004: a .tar.bz2 is read until its info/ entries end (Q-CONDA-26), to its end when info/ lies last (H-4050); index.json twice
// or missing is refused, and a walk that decompresses past its bound stops. The files were written by Python's tarfile and bz2
// (testdata/make-fixtures.sh). Milliseconds; files of 155 to 350 bytes, the last 4 MiB of zeros decompressed at most 1 MiB.
func TestR_CONDA_004_ATarBz2(t *testing.T) {
	const file = "acme-hello-1.0.0-py_0.tar.bz2"
	p, err := read(t, fixture(t, "crafted-info-last.tar.bz2"), file, "noarch")
	if err != nil || p.Index.Name != "acme-hello" || p.RunExports != nil || p.About != nil {
		t.Fatalf("info/ last: %+v, %v", p, err)
	}
	_, err = read(t, fixture(t, "crafted-twice.tar.bz2"), file, "noarch")
	wantRefused(t, err, "used by two entries")
	_, err = read(t, fixture(t, "crafted-no-index.tar.bz2"), file, "noarch")
	wantRefused(t, err, "info/index.json is not a JSON object")
	lim := untrusted.DefaultLimits()
	lim.StreamBytes = 1 << 20
	_, err = condapkg.Read(context.Background(), fixture(t, "crafted-zeros-first.tar.bz2"), fileName(t, file), "noarch", lim)
	wantRefused(t, err, "unpacks to more than 1048576 bytes")
	_, err = read(t, fixture(t, helloConda), file, "noarch")
	wantRefused(t, err, "bzip2-compressed tar")
}

// eventSource is a package file at whose first read something happens, in either form.
type eventSource struct {
	source
	event func() error
}

func (s eventSource) Open() (io.ReadCloser, error) {
	rc, err := s.source.Open()
	return eventReader{ReadCloser: rc, event: sync.OnceValue(s.event)}, err
}

func (s eventSource) ReaderAt() (io.ReaderAt, error) {
	ra, err := s.source.ReaderAt()
	return eventReader{ReaderAt: ra, event: sync.OnceValue(s.event)}, err
}

type eventReader struct {
	io.ReadCloser
	io.ReaderAt
	event func() error
}

func (r eventReader) Read(p []byte) (int, error) {
	if err := r.event(); err != nil {
		return 0, err
	}
	return r.ReadCloser.Read(p)
}

func (r eventReader) ReadAt(p []byte, off int64) (int, error) {
	if err := r.event(); err != nil {
		return 0, err
	}
	return r.ReaderAt.ReadAt(p, off)
}

// R-CONDA-004: a read whose own deadline ends while the request lives refuses the file and names the time, in both forms. The request's
// end, by its cancellation or a deadline of its own, and a failure of the source pass through, and what the reader refuses by itself is
// not replaced by the time. The clock is the bubble's. Milliseconds; files of at most 1,071 bytes.
func TestR_CONDA_004_AReadPastItsDeadlineIsRefusedWithTheTime(t *testing.T) {
	const bz2 = "acme-hello-1.0.0-py_0.tar.bz2"
	infoLast := fixture(t, "crafted-info-last.tar.bz2")
	lim := untrusted.DefaultLimits()
	broken := errors.New("connection reset")
	after := func(d time.Duration, err error) func(context.CancelFunc) error {
		return func(context.CancelFunc) error { time.Sleep(d); return err } // moves the bubble's clock
	}
	past := lim.Deadline + time.Second
	const late = "conda package Quader reads: reading it did not end within 30 s."
	for _, c := range []struct {
		name    string
		src     source
		file    string
		request time.Duration // the request's own deadline, an hour when 0
		event   func(cancel context.CancelFunc) error
		refused string
		passes  error
	}{
		{name: "a .tar.bz2", src: infoLast, file: bz2, event: after(past, nil), refused: late},
		{name: "a .conda", src: fixture(t, helloConda), file: helloConda, event: after(past, nil), refused: late},
		{name: "no bzip2 stream", src: source("not a package"), file: bz2, event: after(past, nil), refused: "bzip2-compressed tar"},
		{name: "the request is cancelled", src: infoLast, file: bz2, event: func(cancel context.CancelFunc) error { cancel(); return nil }, passes: context.Canceled},
		{name: "the request's deadline is the earlier", src: infoLast, file: bz2, request: time.Second, event: after(2*time.Second, nil), passes: context.DeadlineExceeded},
		{name: "the source breaks off", src: infoLast, file: bz2, event: after(past, broken), passes: broken},
	} {
		t.Run(c.name, func(t *testing.T) {
			synctest.Test(t, func(t *testing.T) {
				request := c.request
				if request == 0 {
					request = time.Hour
				}
				ctx, cancel := context.WithTimeout(t.Context(), request)
				defer cancel()
				src := eventSource{source: c.src, event: func() error { return c.event(cancel) }}
				p, err := condapkg.Read(ctx, src, fileName(t, c.file), "noarch", lim)
				if c.passes == nil {
					wantRefused(t, err, c.refused)
				} else if _, isRefusal := errs.As(err); isRefusal || !errors.Is(err, c.passes) {
					t.Fatalf("%+v, %v, want %v", p.Index, err, c.passes)
				}
			})
		})
	}
}

// R-CONDA-004: hard links as conda-package-handling 2.6.0 writes them (testdata/make-fixtures.sh). A content file that is a
// hard link of a file of info/ is read in both forms: the .tar.bz2 holds it as the first entry after info/, where the walk stops, the
// .conda in its pkg member, which is never opened. Two files of info/ that are one hold a hard link in info/ in both forms, and are read
// (Q-ARCH-10800). Milliseconds; files of 435 to 1,004 bytes.
func TestR_CONDA_004_HardLinksTheToolWrites(t *testing.T) {
	for _, build := range []string{"infolink_0", "ininfo_0"} {
		for _, ext := range []string{".conda", ".tar.bz2"} {
			file := "acme-links-1.0.0-" + build + ext
			if p, err := read(t, fixture(t, file), file, "noarch"); err != nil || p.Index.Build != build {
				t.Errorf("%s: %+v, %v", file, p.Index, err)
			}
		}
	}
}

// R-CONDA-004, Q-ARCH-10800: an info file that is a hard link reads as the earlier file it is a second name of, in both forms: a file
// Quader does not read otherwise, one it does, and one before info/. It is held to the bounds and rules of the info file it is, and an
// info file that is one with another has one spelling under each name. Milliseconds; files under 2 KB.
func TestR_CONDA_004_AnInfoFileThatIsAHardLinkReadsAsItsTarget(t *testing.T) {
	const file = "acme-hello-1.0.0-py_0.tar.bz2"
	if p, err := read(t, fixture(t, "crafted-index-link.tar.bz2"), file, "noarch"); err != nil || p.Index.Name != "acme-hello" {
		t.Errorf("a .tar.bz2: %+v, %v", p.Index, err)
	}
	const stem = "acme-hello-1.0.0-py_0"
	hard := func(name, to string) entry { return entry{name: name, body: to, typ: tar.TypeLink} }
	exports := `{"weak":["acme-hello >=1.0.0"]}`
	about := entry{name: "info/about.json", body: `{"summary":"Says hello."}`}
	index := entry{name: "info/index.json", body: indexHello}
	p, err := read(t, condaOf(t, stem, []entry{
		{name: "info/recipe/run_exports.json", body: exports},
		about, hard("info/run_exports.json", "info/recipe/run_exports.json"),
		{name: "info/recipe/index.json", body: indexHello},
		hard("info/test/index.json", "info/recipe/index.json"),
		hard("info/index.json", "info/test/index.json"), hard("info/recipe/about.json", "info/about.json"),
	}), helloConda, "noarch")
	if err != nil || p.Index.Name != "acme-hello" || string(p.RunExports) != exports || string(p.About) != about.body {
		t.Fatalf("a .conda: %+v, %v", p, err)
	}
	if p, err = read(t, condaOf(t, stem, []entry{about, index, hard("info/run_exports.json", "info/about.json")}), helloConda, "noarch"); err != nil ||
		string(p.RunExports) != about.body || string(p.About) != about.body {
		t.Fatalf("one file under two of the names: %+v, %v", p, err)
	}
	for _, c := range []struct {
		name    string
		entries []entry
		what    string
	}{
		{"no JSON", []entry{index, {name: "info/x", body: "x"}, hard("info/about.json", "info/x")}, "info/about.json is not a JSON object"},
		{"empty", []entry{index, {name: "info/x"}, hard("info/run_exports.json", "info/x")}, "info/run_exports.json is not a JSON object"},
		{"above 1 MiB", []entry{index, {name: "info/x", body: "{", zeros: condapkg.MaxInfoFileBytes}, hard("info/about.json", "info/x")}, "larger than 1048576 bytes"},
		{"to a later file", []entry{hard("info/index.json", "info/x"), {name: "info/x", body: indexHello}}, "no earlier file"},
		{"its file in another letter case", []entry{
			{name: "info/x", body: indexHello}, hard("info/index.json", "info/x"), {name: "info/X", body: "{}"},
		}, `one with "info/index.json"`},
	} {
		t.Run(c.name, func(t *testing.T) {
			_, err := read(t, condaOf(t, stem, c.entries), helloConda, "noarch")
			wantRefused(t, err, c.what)
		})
	}
}

// FuzzR_CONDA_004_ReadConda: whatever the bytes, the reader of a .conda returns a package or an error and never panics, and a package
// it returns names the file it was read as.
func FuzzR_CONDA_004_ReadConda(f *testing.F) {
	f.Add([]byte(fixture(f, helloConda)))
	f.Add([]byte(condaOf(f, "acme-hello-1.0.0-py_0", infoOf(indexHello))))
	f.Add([]byte(fixture(f, "old/acme-early-1.0.0-cph170_0.conda")))
	f.Add([]byte("PK\x05\x06"))
	fuzzRead(f, helloConda)
}

// FuzzR_CONDA_004_ReadTarBz2: whatever the bytes, the reader of a .tar.bz2 returns a package or an error and never panics, and a
// package it returns names the file it was read as.
func FuzzR_CONDA_004_ReadTarBz2(f *testing.F) {
	for _, n := range []string{"acme-hello-1.0.0-py_0.tar.bz2", "crafted-info-last.tar.bz2", "crafted-twice.tar.bz2", "crafted-index-link.tar.bz2", "acme-links-1.0.0-infolink_0.tar.bz2"} {
		f.Add([]byte(fixture(f, n)))
	}
	f.Add([]byte("BZh9"))
	fuzzRead(f, "acme-hello-1.0.0-py_0.tar.bz2")
}

func fuzzRead(f *testing.F, file string) {
	fn := fileName(f, file)
	lim := untrusted.DefaultLimits()
	lim.StreamBytes = 8 << 20
	f.Cleanup(condapkg.SetInfoEntries(200))
	f.Fuzz(func(t *testing.T, data []byte) {
		p, err := condapkg.Read(context.Background(), source(data), fn, "noarch", lim)
		if err != nil {
			return
		}
		if p.Index.Name != fn.Name || p.Index.Version != fn.Version || p.Index.Build != fn.Build || p.Index.Subdir != "noarch" {
			t.Fatalf("accepted %+v as %s", p.Index, file)
		}
	})
}
