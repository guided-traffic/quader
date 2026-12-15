package blob_test

import (
	"bytes"
	"errors"
	"io"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/config"
)

// TestR_STOR_004_ABoundBodyIsHeldToTheUploadLimitAsItArrives: a body a format parses as it arrives (Store.Bound, ADR-629) is held to the
// smaller of storage.upload.max_size and its own limit, as Ingest holds an upload: a declared length above it is refused before a byte is
// read, a body of unknown length fails the read that crosses it, and a body within it reads whole; every refusal is Ingest's 413 naming
// the limit. Unit tier, microseconds; bodies of at most 2 KiB.
func TestR_STOR_004_ABoundBodyIsHeldToTheUploadLimitAsItArrives(t *testing.T) {
	f := newFixture(t, func(c *config.Storage) { c.Upload.MaxSize = 1 << 10 })
	body := content(2<<10, 5)
	for _, c := range []struct {
		name           string
		size, declared int64
		limit          int64
		want           int64 // the limit named, 0 for a body read whole
	}{
		{"declared above upload.max_size", 2 << 10, 2 << 10, 0, 1 << 10},
		{"unknown length past upload.max_size", 2 << 10, -1, 0, 1 << 10},
		{"unknown length past its own lower limit", 600, -1, 512, 512},
		{"within the limit", 1 << 10, -1, 0, 0},
	} {
		t.Run(c.name, func(t *testing.T) {
			r := &unread{r: bytes.NewReader(body[:c.size])}
			bounded, err := f.store.Bound(r, blob.IngestOptions{ContentLength: c.declared, MaxSize: c.limit})
			var got []byte
			if err == nil {
				got, err = io.ReadAll(bounded)
			}
			switch {
			case c.want == 0 && (err != nil || int64(len(got)) != c.size):
				t.Fatalf("%d of %d bytes read: %v", len(got), c.size, err)
			case c.want != 0 && (!errors.Is(err, blob.ErrTooLarge) || !strings.Contains(err.Error(), strconv.FormatInt(c.want, 10)+" bytes")):
				t.Fatalf("%v, want the 413 naming %d bytes", err, c.want)
			case c.declared > 0 && r.reads != 0:
				t.Fatalf("a declared length above the limit read the body %d times", r.reads)
			}
		})
	}
}
