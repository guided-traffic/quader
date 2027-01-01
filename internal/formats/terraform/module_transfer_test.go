package terraform

import (
	"archive/zip"
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"slices"
	"strings"
	"testing"
	"testing/synctest"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/observability"
)

// arrivingBody is an upstream's body in parts: before runs ahead of every part but the first, and end is what follows the last, io.EOF
// when nil.
type arrivingBody struct {
	parts  [][]byte
	before func()
	end    error
	next   int
}

func (b *arrivingBody) Read(p []byte) (int, error) {
	if b.next == len(b.parts) {
		if b.end != nil {
			return 0, b.end
		}
		return 0, io.EOF
	}
	if b.next > 0 && b.before != nil {
		b.before()
	}
	n := copy(p, b.parts[b.next])
	if b.parts[b.next] = b.parts[b.next][n:]; len(b.parts[b.next]) == 0 {
		b.next++
	}
	return n, nil
}

func (*arrivingBody) Close() error { return nil }

// halves cuts b in two.
func halves(b []byte) [][]byte { return [][]byte{b[:len(b)/2], b[len(b)/2:]} }

var transferPath = formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveTarGz)}

// TestR_CUR_034_ATransferThatBreaksOffIsNoRefusalOfTheArchive: every rewrite of a module archive hands the failure of the body it reads on
// as it came, a connection that ended before the announced length included: nothing of it says that Quader refused the archive or that
// the archive is no archive. Microseconds; archives under 1 KiB.
func TestR_CUR_034_ATransferThatBreaksOffIsNoRefusalOfTheArchive(t *testing.T) {
	const commit = "0123456789abcdef0123456789abcdef01234567"
	var pack bytes.Buffer
	writePkt(&pack, "packfile\n")
	writePkt(&pack, "\x01PACK\x00\x00")
	transcoded := func(packed string) func(io.ReadCloser) (io.ReadCloser, error) {
		return func(body io.ReadCloser) (io.ReadCloser, error) {
			return transcodeArchive(nil, nil, body, packing{packed: packed}, Format{}.Descriptor().Limits, transferPath), nil
		}
	}
	for _, tc := range []struct {
		name    string
		half    []byte
		rewrite func(io.ReadCloser) (io.ReadCloser, error)
	}{
		{"without its top directory", halves(githubArchive())[0], func(body io.ReadCloser) (io.ReadCloser, error) {
			return stripTopDirectory(nil, nil, body, Format{}.Descriptor().Limits, transferPath, nil), nil
		}},
		{"a tar.bz2", halves(fixture("module.tar.bz2"))[0], transcoded(packedBzip2)},
		{"a tar.xz before its first block", []byte("\xfd7zXZ"), transcoded(packedXz)},
		{"a Git commit", pack.Bytes(), func(body io.ReadCloser) (io.ReadCloser, error) {
			req, err := gitRequest(t.Context(), moduleSource{URL: "https://git.example.com/net"}, fetchRequest(commit))
			if err != nil {
				return nil, err
			}
			resp := &http.Response{Body: body, Header: http.Header{}}
			err = acceptGitPack(transferPath, req, resp)
			return resp.Body, err
		}},
	} {
		for _, end := range []error{errors.New("connection reset by peer"), io.ErrUnexpectedEOF} {
			r, err := tc.rewrite(&arrivingBody{parts: [][]byte{bytes.Clone(tc.half)}, end: end})
			if err != nil {
				t.Fatalf("%s: %v", tc.name, err)
			}
			_, err = io.Copy(io.Discard, r)
			if _, typed := errs.As(err); typed || !errors.Is(err, end) {
				t.Errorf("%s, %v: the reader answers %v, want the transfer's own failure", tc.name, end, err)
			}
			if refusal, ok := errs.RefusalOf(err); ok {
				t.Errorf("%s, %v: a refusal of Quader's: %s", tc.name, end, refusal.Detail)
			}
		}
	}
}

// TestR_ARCH_028_ASlowTransferDoesNotSpendTheReadersTime: the reader's time runs over what Quader reads of its own accord, not over a body
// that is still arriving: a module archive that needs longer than that time on its way is rewritten and stored. The time passes in a
// bubble; milliseconds, an archive under 1 KiB.
func TestR_ARCH_028_ASlowTransferDoesNotSpendTheReadersTime(t *testing.T) {
	l := Format{}.Descriptor().Limits
	synctest.Test(t, func(t *testing.T) {
		wait := func() { time.Sleep(untrusted.DefaultLimits().Tighten(l).Deadline + time.Second) }
		archive := packTree(topDir, treeEntry{name: "main.tf", body: "m"}, treeEntry{name: "net.tf", link: "main.tf"})
		got, err := io.ReadAll(stripTopDirectory(nil, nil, &arrivingBody{parts: halves(archive), before: wait}, l, transferPath, nil))
		if err != nil {
			t.Fatalf("a whole archive that arrived slowly: %v", err)
		}
		if got, want := stored(t, got), []string{"main.tf 644 m", "net.tf 644 m"}; !slices.Equal(got, want) {
			t.Errorf("stored %q, want %q", got, want)
		}
	})
}

// readmeSpool is a spooled zip whose reads from the offset at on run ahead first.
type readmeSpool struct {
	formats.Spooled
	at    int64
	ahead func()
}

func (s readmeSpool) ReaderAt() (io.ReaderAt, error) {
	ra, err := s.Spooled.ReaderAt()
	return readmeReader{ra, s}, err
}

type readmeReader struct {
	io.ReaderAt
	s readmeSpool
}

func (r readmeReader) ReadAt(p []byte, off int64) (int, error) {
	if off == r.s.at {
		r.s.ahead()
	}
	return r.ReaderAt.ReadAt(p, off)
}

// TestR_TF_022_AZipsReadmeThatIsNotReadIsLogged: a remote's zip module whose README is not read to its end is stored without one, and one
// line of the log names the repository, the path and the reason; a request that ended meanwhile stores nothing. Milliseconds; the testdata
// module, under 1 KiB.
func TestR_TF_022_AZipsReadmeThatIsNotReadIsLogged(t *testing.T) {
	data := fixture("module.zip")
	z, err := zip.NewReader(bytes.NewReader(data), int64(len(data)))
	if err != nil {
		t.Fatal(err)
	}
	var at int64
	for _, f := range z.File {
		if f.Name == "README.md" {
			if at, err = f.DataOffset(); err != nil {
				t.Fatal(err)
			}
		}
	}
	path := formats.Path{Path: ArchivePath(moduleUpstreamPkg, "1.0.0", ArchiveZip)}
	fill := func(ctx context.Context, ahead func()) (*formats.Inspection, error) {
		o := hostOptions()
		o.Class, o.RemoteURL = formats.Remote, upstreamOrigin+"/"
		o.Data.(*memStore).documents = map[string][]byte{LocationPath(moduleUpstreamPkg, "1.0.0"): locationDoc("https://cdn.example.com/net.zip")}
		return remoteAdapter{}.InspectFill(ctx, fillContext(formattest.NewHost(Format{}, o)), path, readmeSpool{formattest.Spool(data), at, ahead})
	}
	ctx, cancel := context.WithCancel(t.Context())
	if ins, err := fill(ctx, cancel); !errors.Is(err, context.Canceled) {
		t.Errorf("a cancelled fill: %+v, %v", ins, err)
	}
	synctest.Test(t, func(t *testing.T) {
		var log bytes.Buffer
		ctx := observability.ContextWithLogger(t.Context(), slog.New(slog.NewTextHandler(&log, nil)))
		ins, err := fill(ctx, func() { time.Sleep(untrusted.DefaultLimits().Deadline + time.Second) })
		if err != nil || ins.Payload.(*remoteModuleArchive).doc.Readme.Text != "" {
			t.Fatalf("%+v, %v, want the module without a README", ins, err)
		}
		if got := log.String(); strings.Count(got, "\n") != 1 || !strings.Contains(got, "level=WARN") || !strings.Contains(got, path.Path) ||
			!strings.Contains(got, "repo=") || !strings.Contains(got, "did not end within") {
			t.Errorf("the log holds %q", got)
		}
	})
}
