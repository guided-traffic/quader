package stored

import (
	"bytes"
	"context"
	"errors"
	"io"
	"testing"

	"github.com/jackc/pgx/v5"
)

type blobs struct {
	body []byte
	err  error
}

func (b blobs) Open(context.Context, [32]byte, int64) (io.ReadCloser, error) {
	return io.NopCloser(bytes.NewReader(b.body)), b.err
}

// TestR_ARCH_019_AStoredDocumentIsReadWithTheDigestOfItsRow: whatever the read of the document answers, its digest is the one the row gives
// a transaction, so that the two are compared for the same document.
func TestR_ARCH_019_AStoredDocumentIsReadWithTheDigestOfItsRow(t *testing.T) {
	sum := [32]byte{1, 2, 3}
	failed := errors.New("failed")
	for name, c := range map[string]struct {
		row    Row
		blobs  BlobReader
		limit  int64
		doc    string
		digest [32]byte
		found  bool
		err    error
	}{
		"stored":            {row: RowOf(sum[:], 3, nil), blobs: blobs{body: []byte("abc")}, limit: 3, doc: "abc", digest: sum, found: true},
		"not stored":        {row: RowOf(nil, 0, pgx.ErrNoRows), blobs: blobs{}, limit: 3},
		"past the limit":    {row: RowOf(sum[:], 4, nil), blobs: blobs{body: []byte("abcd")}, limit: 3, digest: sum},
		"the row failed":    {row: RowOf(nil, 0, failed), blobs: blobs{}, limit: 3, err: failed},
		"the store failed":  {row: RowOf(sum[:], 3, nil), blobs: blobs{err: failed}, limit: 3, digest: sum, err: failed},
		"no store is wired": {row: RowOf(sum[:], 3, nil), limit: 3, digest: sum},
	} {
		t.Run(name, func(t *testing.T) {
			doc, digest, found, err := c.row.Read(t.Context(), c.blobs, c.limit)
			if string(doc) != c.doc || digest != c.digest || found != c.found || !errors.Is(err, c.err) || (err != nil) != (c.err != nil) {
				t.Errorf("Read answers %q %x %v %v", doc, digest[:3], found, err)
			}
			if again, _ := c.row.Digest(); again != digest {
				t.Errorf("the row's digest is %x, the read's %x", again[:3], digest[:3])
			}
		})
	}
}
