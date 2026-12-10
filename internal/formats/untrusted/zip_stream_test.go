package untrusted_test

import (
	"bytes"
	"context"
	"crypto/sha256"
	"errors"
	"io"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// R-ARCH-028, R-TF-006: StreamEntry hashes an entry larger than what may be read into memory, under the bounds of its declaration,
// and refuses an entry whose bytes do not match it.
func TestR_ARCH_028_ZipStreamEntry(t *testing.T) {
	exe := bytes.Repeat([]byte("0123456789abcdef"), 8<<10) // 128 KiB, above the in-memory bound below
	flat := bytes.Repeat([]byte{'a'}, 1<<20)               // deflates far beyond 100:1 and the slack
	data := zipOf(t,
		entrySpec{name: "terraform-provider-x_v1", body: exe},
		entrySpec{name: "flat", body: flat, deflate: true},
		entrySpec{name: "dir/"},
		entrySpec{name: "small", body: []byte("small")},
	)
	l := untrusted.Limits{Entries: 10, UncompressedBytes: 64 << 10, StreamBytes: 4 << 20, Ratio: 100, ManifestEntryBytes: 1 << 10}
	open := func(data []byte) *untrusted.ZipReader {
		z, err := untrusted.NewZipDeclared(context.Background(), bytes.NewReader(data), int64(len(data)), l)
		if err != nil {
			t.Fatal(err)
		}
		return z
	}
	z := open(data)

	h := sha256.New()
	n, err := z.StreamEntry(entryByName(t, z, "terraform-provider-x_v1"), 0, h)
	if want := sha256.Sum256(exe); err != nil || n != int64(len(exe)) || !bytes.Equal(h.Sum(nil), want[:]) {
		t.Fatalf("StreamEntry = %d, %v; or the digest differs", n, err)
	}
	if _, err := z.ReadEntry(entryByName(t, z, "small"), 0); err != nil {
		t.Errorf("a streamed entry used up the in-memory bound: %v", err)
	}

	refusals := []struct {
		name  string
		entry string
		max   int64
		dst   *failingWriter
		check func(error) bool
	}{
		{"above the entry's bound", "terraform-provider-x_v1", 1 << 10, nil, untrusted.IsTooLarge},
		{"above the ratio", "flat", 0, nil, untrusted.IsTooLarge},
		{"a directory", "dir/", 0, nil, untrusted.IsRefused},
		{"a failing destination", "small", 0, &failingWriter{}, func(err error) bool { return errors.Is(err, errWrite) }},
	}
	for _, tc := range refusals {
		t.Run(tc.name, func(t *testing.T) {
			var dst io.Writer = &bytes.Buffer{}
			if tc.dst != nil {
				dst = tc.dst
			}
			if _, err := z.StreamEntry(entryByName(t, z, tc.entry), tc.max, dst); !tc.check(err) {
				t.Errorf("StreamEntry = %v", err)
			}
		})
	}

	t.Run("damaged content", func(t *testing.T) {
		bad := bytes.Clone(data)
		i := bytes.Index(bad, exe[:64])
		bad[i+10] ^= 0xFF // stored, so the CRC-32 of the entry no longer matches
		zb := open(bad)
		if _, err := zb.StreamEntry(entryByName(t, zb, "terraform-provider-x_v1"), 0, sha256.New()); !untrusted.IsRefused(err) {
			t.Errorf("StreamEntry of a damaged entry = %v, want a refusal", err)
		}
	})
}

var errWrite = errors.New("write failed")

type failingWriter struct{}

func (*failingWriter) Write([]byte) (int, error) { return 0, errWrite }
