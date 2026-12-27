package untrusted_test

import (
	"bytes"
	"context"
	"errors"
	"io"
	"sync"
	"testing"
	"unsafe"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// countedAt counts the bytes read of an archive.
type countedAt struct {
	*bytes.Reader
	n int64
}

func (c *countedAt) ReadAt(p []byte, off int64) (int, error) {
	n, err := c.Reader.ReadAt(p, off)
	c.n += int64(n)
	return n, err
}

// R-ARCH-028, R-VSX-008: a kept directory reads a member, stored or deflated, by its local header and its data alone, with the bounds and
// the refusals of the reader it came from. Unit: archives in memory, 200 members of a few bytes.
func TestR_ARCH_028_AKeptZipDirectoryReadsAMemberWithoutTheDirectory(t *testing.T) {
	specs := []entrySpec{
		{name: "stored.txt", body: []byte("stored as it is")},
		{name: "deflated.txt", body: bytes.Repeat([]byte("deflate "), 100), deflate: true},
		{name: "empty.txt"},
		{name: "dir/"},
	}
	for range 200 {
		specs = append(specs, entrySpec{name: "more/" + string(rune('a'+len(specs)%26)) + string(rune('0'+len(specs)/26)), body: []byte("x")})
	}
	data := zipOf(t, specs...)
	z, err := untrusted.NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	d := z.Directory()
	for _, s := range specs[:3] {
		src := &countedAt{Reader: bytes.NewReader(data)}
		k := d.Open(context.Background(), src)
		e := entryByName(t, k, s.name)
		got, err := k.ReadEntry(e, 0)
		if err != nil || !bytes.Equal(got, s.body) {
			t.Errorf("%s: %q, %v", s.name, got, err)
		}
		if want := 30 + e.CompressedSize; src.n > want {
			t.Errorf("%s: read %d bytes of the archive, want its local header and its data, %d", s.name, src.n, want)
		}
		rc, err := k.OpenEntry(e, 0)
		if err != nil {
			t.Fatal(err)
		}
		if got, err := io.ReadAll(rc); err != nil || !bytes.Equal(got, s.body) {
			t.Errorf("%s as a stream: %q, %v", s.name, got, err)
		}
		_ = rc.Close()
	}
	k := d.Open(context.Background(), bytes.NewReader(data))
	if _, err := k.ReadEntry(entryByName(t, k, "dir/"), 0); !untrusted.IsRefused(err) {
		t.Errorf("a folder: %v, want refused", err)
	}
	if _, err := k.ReadEntry(entryByName(t, k, "deflated.txt"), 8); !untrusted.IsTooLarge(err) {
		t.Errorf("a member above the bound: %v, want too large", err)
	}
	if k.Directory() != d {
		t.Error("a reader of a kept directory gives another directory")
	}
}

// R-ARCH-028: bytes that are not those of the directory are refused, and a store that breaks off is its own failure, no refusal. Unit.
func TestR_ARCH_028_AKeptZipDirectoryHoldsTheMembersToTheirChecksum(t *testing.T) {
	data := zipOf(t, entrySpec{name: "a.txt", body: []byte("the content")}, entrySpec{name: "b.txt", body: bytes.Repeat([]byte("b"), 64), deflate: true})
	z, err := untrusted.NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	d := z.Directory()
	changed := bytes.Replace(data, []byte("the content"), []byte("the Content"), 1)
	k := d.Open(context.Background(), bytes.NewReader(changed))
	if _, err := k.ReadEntry(entryByName(t, k, "a.txt"), 0); !untrusted.IsRefused(err) {
		t.Errorf("another content: %v, want refused", err)
	}
	headless := bytes.Clone(data)
	headless[0] = 'X'
	k = d.Open(context.Background(), bytes.NewReader(headless))
	if _, err := k.ReadEntry(entryByName(t, k, "a.txt"), 0); !untrusted.IsRefused(err) {
		t.Errorf("no local header: %v, want refused", err)
	}
	k = d.Open(context.Background(), bytes.NewReader(data[:40]))
	if _, err := k.ReadEntry(entryByName(t, k, "b.txt"), 0); err == nil || untrusted.IsRefused(err) || untrusted.IsTooLarge(err) {
		t.Errorf("a source that ends early: %v, want its own failure", err)
	}
	ctx, cancel := context.WithCancel(context.Background())
	cancel()
	k = d.Open(ctx, bytes.NewReader(data))
	if _, err := k.ReadEntry(entryByName(t, k, "a.txt"), 0); !errors.Is(err, context.Canceled) {
		t.Errorf("a request that ended: %v", err)
	}
}

// R-ARCH-018, R-ARCH-028: a kept directory says what it holds, and any number of requests read from one at a time. Unit, race detector.
func TestR_ARCH_018_AKeptZipDirectoryIsSharedAndSaysItsBytes(t *testing.T) {
	specs := make([]entrySpec, 0, 64)
	var names int64
	for i := range cap(specs) {
		n := "extension/" + string(rune('a'+i%26)) + string(rune('0'+i/26))
		names += int64(len(n))
		specs = append(specs, entrySpec{name: n, body: []byte(n), deflate: i%2 == 0})
	}
	data := zipOf(t, specs...)
	z, err := untrusted.NewZip(context.Background(), bytes.NewReader(data), int64(len(data)), untrusted.DefaultLimits())
	if err != nil {
		t.Fatal(err)
	}
	d := z.Directory()
	if least := int64(len(specs))*int64(unsafe.Sizeof(untrusted.ZipEntry{})) + names; d.Bytes() < least || d.Bytes() > 2*least {
		t.Errorf("the directory says %d bytes, its entries and names alone hold %d", d.Bytes(), least)
	}
	var wg sync.WaitGroup
	for _, s := range specs {
		wg.Go(func() {
			k := d.Open(context.Background(), bytes.NewReader(data))
			for _, e := range k.Entries() {
				if e.Name != s.name {
					continue
				}
				if got, err := k.ReadEntry(e, 0); err != nil || !bytes.Equal(got, s.body) {
					t.Errorf("%s: %q, %v", s.name, got, err)
				}
			}
		})
	}
	wg.Wait()
}
