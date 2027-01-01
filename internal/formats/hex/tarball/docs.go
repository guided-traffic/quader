package tarball

import (
	"context"
	"crypto/sha256"
	"errors"
	"fmt"
	"io"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// ErrDocs is the cause of a refusal of a documentation tarball: no gzip-compressed tar, an entry the client's extraction refuses.
var ErrDocs = errors.New("the documentation is no gzipped tar the client unpacks")

// docsName is a documentation tarball in a sentence.
const docsName = "The documentation"

// CheckDocs reads a release's documentation from r, once, and says how many files it holds (R-HEX-013): a gzipped tar of at most
// lim.Bytes whose entries stay within lim's bounds of an unpacked archive and in the directory `mix hex.docs fetch` unpacks them into
// (hex_tarball:unpack_docs/2 extracts with the rules of a package's contents). Nothing of it is kept or written anywhere.
func CheckDocs(ctx context.Context, r io.Reader, lim Limits) (files int, err error) {
	ctx, cancel := untrusted.Limits{Deadline: lim.Deadline}.Context(ctx)
	defer cancel()
	src := &source{r: r, max: lim.Bytes, sum: sha256.New(), over: func(limit, n int64) error {
		return bound(fmt.Sprintf("The documentation is larger than %d bytes.", limit), errs.BoundHexDocsBytes, limit, n, nil)
	}}
	a := archive{
		name: docsName, cause: ErrDocs, entries: lim.ContentsEntries, bytes: lim.ContentsBytes, ratio: lim.Ratio, allowance: lim.RatioAllowance,
		overEntries: errs.BoundHexDocsEntries, overBytes: errs.BoundHexDocsUnpackedBytes, overNames: errs.BoundHexDocsNameBytes,
		overRatio: errs.BoundHexDocsRatio,
	}
	in := untrusted.NewTarGz(ctx, src, untrusted.Limits{Ratio: lim.Ratio, RatioAllowance: lim.RatioAllowance},
		untrusted.PassBounds(lim.ContentsEntries, lim.ContentsBytes), untrusted.ContainedSymlinks())
	defer in.Close()
	refusal := func(err error, names bool) error {
		if src.err != nil {
			return src.err
		}
		return a.refusal(in, err, names)
	}
	names := int64(0)
	for {
		e, err := in.Next()
		if errors.Is(err, io.EOF) {
			return files, nil
		}
		if err != nil {
			return 0, refusal(err, names > maxNames-untrusted.MaxNameBytes)
		}
		if err := a.entry(e); err != nil {
			return 0, err
		}
		names += int64(len(e.Name))
		if e.Dir || e.Link {
			continue
		}
		files++
		if _, err := in.Stream(io.Discard); err != nil {
			return 0, refusal(err, false)
		}
	}
}
