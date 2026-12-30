package indexjob_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formatdata/indexjob"
	"github.com/guided-traffic/quader/internal/formatdata/indexjob/indexjobtest"
)

// TestR_REPO_081_AFileOfABuildGoesThroughTheSpool: a file of any size, written in pieces, is spooled as written; a small one takes the
// room of its bytes and no more; Close empties the spool of finished files, of one still being written and of one never begun.
func TestR_REPO_081_AFileOfABuildGoesThroughTheSpool(t *testing.T) {
	port := indexjobtest.New(t)
	spools := indexjob.NewSpools(port, nil)
	var room int64
	for _, size := range []int{0, 700, 512 << 10, 512<<10 + 1, 3 << 20} {
		want := bytes.Repeat([]byte("0123456"), size/7+1)[:size]
		f := spools.File(context.Background())
		for rest := want; len(rest) > 0; {
			n := min(len(rest), 100_003)
			if _, err := f.Write(rest[:n]); err != nil {
				t.Fatal(err)
			}
			rest = rest[n:]
		}
		sp, err := f.Finish()
		if err != nil {
			t.Fatal(err)
		}
		if got, _ := io.ReadAll(sp.Reader()); !bytes.Equal(got, want) || sp.SHA256 != sha256.Sum256(want) || sp.InMemory() {
			t.Errorf("a file of %d bytes: %d spooled, in memory %t", size, len(got), sp.InMemory())
		}
		if size <= 512<<10 {
			if room += int64(size); port.Reserved() != room {
				t.Errorf("after the file of %d bytes the spool gave %d bytes of room, want %d", size, port.Reserved(), room)
			}
		}
	}
	open := spools.File(context.Background())
	if _, err := open.Write(make([]byte, 2<<20)); err != nil {
		t.Fatal(err)
	}
	spools.File(context.Background())
	spools.Close()
	port.Empty("Close")
}

// TestR_REPO_081_ASpoolThatFailsStopsTheWriter: the writer of a file learns the spool's error, whether it stood before the first byte or
// comes while the file is written, and a panic of the spool is an error of the file.
func TestR_REPO_081_ASpoolThatFailsStopsTheWriter(t *testing.T) {
	full := errors.New("the spool is full")
	for name, fail := range map[string]func(int) error{"an error": func(int) error { return full }, "a panic": func(int) error { panic("spool") }} {
		port := indexjobtest.New(t)
		port.SpoolErr = fail
		spools := indexjob.NewSpools(port, nil)
		f := spools.File(context.Background())
		var werr error
		for i := 0; i < 64 && werr == nil; i++ {
			_, werr = f.Write(make([]byte, 100_000))
		}
		if _, err := f.Finish(); werr == nil || err == nil || name == "an error" && (!errors.Is(werr, full) || !errors.Is(err, full)) {
			t.Errorf("%s: the write says %v, the end %v", name, werr, err)
		}
		spools.Close()
		port.Empty(name)
	}
}
