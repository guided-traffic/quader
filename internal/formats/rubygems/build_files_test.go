package rubygems

import (
	"bytes"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"maps"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/rubygems/index"
	"github.com/guided-traffic/quader/internal/formats/rubygems/rows"
)

// buildDigests are the first 16 hexadecimal digits of the SHA-256 of a build's files, the specs files' unpacked.
func (fx *buildFixture) buildDigests(b rows.Build) map[string]string {
	fx.tb.Helper()
	out := map[string]string{}
	for name := range b.Files {
		body := []byte(fx.file(b, name))
		if strings.HasSuffix(name, ".gz") {
			gz, err := gzip.NewReader(bytes.NewReader(body))
			if err != nil {
				fx.tb.Fatal(err)
			}
			if body, err = io.ReadAll(gz); err != nil {
				fx.tb.Fatal(err)
			}
		}
		sum := sha256.Sum256(body)
		out[name] = hex.EncodeToString(sum[:8])
	}
	return out
}

// TestR_GEMS_020_TheBytesOfABuildsFiles pins the files of a build and of the run that appends to it: a change of a byte a client is sent, or
// of the state the next run reads, raises buildRenderVersion. Names in both cases, platforms, a pre-release, a file at a content address, a
// gem of several pieces, and enough gems that every file is written in parts.
func TestR_GEMS_020_TheBytesOfABuildsFiles(t *testing.T) {
	set(t, &linePieceBytes, 256)
	fx := newBuildFixture(t, nil)
	fx.publish("acme", "1.0.0", "1.1.0", "2.0.0.rc1")
	fx.publish("Zeta", "0.9", "1.0")
	var up strings.Builder
	up.WriteString(upHeader)
	up.WriteString("Beta 1.0,1.0-java,1.1,1.1-x86_64-linux,2.0.beta1,2.0.beta1-java " + upMD5 + "\n")
	up.WriteString("big " + numbered(0, 200) + " " + upMD5 + "\n")
	up.WriteString("hashed 1.0,1.0-" + strings.Repeat("a", 20) + " " + upMD5 + "\nodd not_a_version,3.0 " + upMD5 + "\n")
	for i := range 2_000 {
		fmt.Fprintf(&up, "gem-%04d 1.%d.0,1.%d.0-java,2.%d.0.rc1 %s\n", i, i, i, i%7, upMD5)
	}
	fx.upstream(up.String())
	first := fx.run()
	fx.upstream(up.String() + "Beta -1.1,3.0 fedcba9876543210fedcba9876543210\nnew 1.0 " + upMD5 + "\n")
	second := fx.run()
	for _, c := range []struct {
		run  string
		b    rows.Build
		want map[string]string
	}{
		{"the first run", first, map[string]string{
			rows.BuildVersions:  "2a2f2e1718b59a3a",
			rows.BuildNames:     "84dc99142838bdee",
			rows.BuildState:     "5714053ee9b37ef9",
			fileSpecs:           "2aabebd7b4210462",
			fileLatestSpecs:     "fd2d5ce8fbefc274",
			filePrereleaseSpecs: "a9622311bea5ad29",
		}},
		{"the run that appends", second, map[string]string{
			rows.BuildVersions:  "ab9917c53fa3d7b7",
			rows.BuildNames:     "cf278402852ce8e9",
			rows.BuildState:     "0558d69951fba6df",
			fileSpecs:           "eb9e6da4ba52fc8a",
			fileLatestSpecs:     "f76db3bd534e6059",
			filePrereleaseSpecs: "a9622311bea5ad29",
		}},
	} {
		if got := fx.buildDigests(c.b); !maps.Equal(got, c.want) {
			t.Errorf("%s wrote %v, want %v", c.run, got, c.want)
		}
	}
}

// cutStore is the twin whose PutBuild ends after the first bytes of each file, or before any (none), and counts the blobs that are open.
type cutStore struct {
	*twin
	none   bool
	opened int
	open   int
}

func (s *cutStore) OpenBlob(ctx context.Context, b rows.Blob, off, n int64) (io.ReadCloser, error) {
	rc, err := s.twin.OpenBlob(ctx, b, off, n)
	if err != nil {
		return nil, err
	}
	s.opened++
	s.open++
	return countedCloser{Reader: rc, closed: func() { s.open-- }}, nil
}

type countedCloser struct {
	io.Reader
	closed func()
}

func (c countedCloser) Close() error { c.closed(); return nil }

var errCut = errors.New("the spool is away")

func (s *cutStore) PutBuild(_ context.Context, _ rows.Build, files map[string]io.Reader, _ rows.NameMembers) error {
	for _, r := range files {
		if s.none {
			break
		}
		if _, err := r.Read(make([]byte, 10)); err != nil {
			return err
		}
	}
	return errCut
}

// TestR_GEMS_020_AFileThatIsNotReadToItsEndLeavesNothingOpen: the stored versions a run appends to is opened when it is read, and closed with the
// run also where the store takes no more of it; so is the memory the files charged given back.
func TestR_GEMS_020_AFileThatIsNotReadToItsEndLeavesNothingOpen(t *testing.T) {
	fx := newBuildFixture(t, nil)
	fx.upstream(manyGems(2))
	fx.run()
	fx.publish("acme", "1.0.0")
	opened := map[bool]int{}
	for _, none := range []bool{true, false} {
		st, l := &cutStore{twin: fx.t, none: none}, &formattest.WorkLedger{}
		if err := RunIndex(l.In(t.Context()), st, fx, bvID, false, fx.now); !errors.Is(err, errCut) {
			t.Fatalf("the run: %v", err)
		}
		if st.open != 0 || l.Held != 0 || l.Charged == 0 {
			t.Errorf("read none: %t: %d blobs open, %d of %d bytes held", none, st.open, l.Held, l.Charged)
		}
		opened[none] = st.opened
	}
	if opened[false] != opened[true]+1 {
		t.Errorf("%d blobs opened without a read of the files, %d with one", opened[true], opened[false])
	}
}

// BenchmarkSpecsFile writes the specs file of one gem of 20,000 versions; its figures are for whoever changes what a build holds.
func BenchmarkSpecsFile(b *testing.B) {
	es, _ := index.ParseEntries(numbered(0, 20_000))
	next := map[string]*servedName{"big": {entries: es}}
	b.ReportAllocs()
	for b.Loop() {
		run := &builder{links: freeMeter()}
		if _, err := io.Copy(io.Discard, run.specsFile(b.Context(), fileSpecs, len(es), []string{"big"}, next)); err != nil {
			b.Fatal(err)
		}
	}
}
