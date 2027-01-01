package build

import (
	"bytes"
	"cmp"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"io"
	"math"
	"time"

	"github.com/guided-traffic/quader/internal/formats/rpm/repodata"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// Keep decides whether an endpoint lists a package element of a root's primary: by its name and its <EVR>, and where it lies, which on an
// endpoint that does not fill decides whether a virtual repository's remote member holds it (formats/rpm.md Q-RPM-96).
type Keep func(p repodata.PackageRow) bool

// Source opens one of the three metadata files of a published generation as it is stored: its body, compressed as the suffix of its
// location says.
type Source func(k repodata.Kind) (body io.ReadCloser, location string, err error)

// maxPublishedLocation is the longest location of a primary a build of Quader published: a virtual repository's names a member's package
// at members/<member tag>/<location>.
const maxPublishedLocation = repodata.MaxLocationBytes + repodata.MemberPathBytes

// Expose writes the metadata files of a root that an endpoint with exposure rules serves (R-RPM-029, formats/rpm.md Q-RPM-93): the
// package elements of the published primary that keep admits, and the filelists and other elements of the same pkgids, each byte for
// byte as the published file holds it, in its order, compressed in chunks as a virtual repository's merge; no attached document, since
// an advisory, a group or a module names packages the endpoint may hide. The files are primary, filelists and other, in that order, and
// depend on the published files and on keep alone, so one generation under one view always gives the same names (ExposedRepoMD).
func Expose(ctx context.Context, open Source, keep Keep) ([]File, error) {
	return expose(ctx, open, keep, repodata.DefaultLimits())
}

// expose is Expose of a root whose members' files were read within lim.
func expose(ctx context.Context, open Source, keep Keep, lim repodata.Limits) ([]File, error) {
	var merged [3]repodata.Chunker
	// Of a package that is kept, Expose holds the checksum alone: the sum of the rows is bounded by nothing but their number (Q-RPM-209).
	lim.LocationBytes, lim.KeptBytes = maxPublishedLocation, math.MaxInt64
	// A virtual repository wrote the location of a member's element anew, which makes the element and that token longer by at most this.
	const relocated = len("&quot;") * maxPublishedLocation
	lim.ElementBytes, lim.TokenBytes = lim.ElementBytes+relocated, lim.TokenBytes+relocated
	kept := map[string]bool{}
	listed := 0
	err := read(ctx, open, repodata.Primary, func(r io.Reader) error {
		_, err := repodata.ReadPrimary(r, lim, nil, func(p repodata.PackageRow) error {
			if keep(p) {
				kept[p.Checksum] = true
				listed++
				return merged[repodata.Primary].Add(p.Raw)
			}
			return nil
		})
		return err
	})
	if err != nil {
		return nil, err
	}
	for _, k := range []repodata.Kind{repodata.Filelists, repodata.Other} {
		err := read(ctx, open, k, func(r io.Reader) error {
			_, err := repodata.ReadPackageIDs(r, k, lim, nil, func(id string, raw []byte) error {
				if kept[id] {
					return merged[k].Add(raw)
				}
				return nil
			})
			return err
		})
		if err != nil {
			return nil, err
		}
		if merged[k].Total != listed {
			return nil, fmt.Errorf("rpm: the published %s lists %d of the %d packages its primary keeps", k.Type(), merged[k].Total, listed)
		}
	}
	files := make([]File, len(merged))
	for k := range merged {
		if files[k], err = inMemory(repodata.Kind(k), &merged[k]); err != nil {
			return nil, err
		}
	}
	return files, nil
}

// inMemory writes the list of the elements c collected; the memory is the request's.
func inMemory(k repodata.Kind, c *repodata.Chunker) (File, error) {
	if err := c.Flush(); err != nil {
		return File{}, err
	}
	var body bytes.Buffer
	w, err := repodata.NewWriter(&body, k, c.Total)
	if err != nil {
		return File{}, err
	}
	for i, f := range c.Frames {
		if err := w.AddChunk(f, c.Counts[i]); err != nil {
			return File{}, err
		}
	}
	d, err := w.Close()
	return File{Path: d.Location, Body: body.Bytes(), Media: MediaZstd}, err
}

// ExposedRepoMD is the repomd.xml that names the files Expose wrote, with revision and timestamps at, as a build writes them (R-RPM-005,
// R-RPM-012), and the attached documents of the published generation as its repomd.xml names them: an endpoint without rules passes
// them through to a caller who may not fill a remote member, since no rule hides a package there (formats/rpm.md Q-RPM-98).
func ExposedRepoMD(files []File, attached []repodata.Data, at time.Time) ([]byte, error) {
	kinds := []repodata.Kind{repodata.Primary, repodata.Filelists, repodata.Other}
	if len(files) != len(kinds) {
		return nil, fmt.Errorf("rpm: an endpoint's generation has %d files, not primary, filelists and other", len(files))
	}
	data := make([]repodata.Data, len(files), len(files)+len(attached))
	for i, f := range files {
		sum := sha256.Sum256(f.Body)
		data[i] = repodata.Data{Type: kinds[i].Type(), Checksum: hex.EncodeToString(sum[:]), Size: int64(len(f.Body)), Location: f.Path, Timestamp: at.Unix()}
	}
	return repodata.RepoMD(at.Unix(), append(data, attached...)), nil
}

// read opens one metadata file of a generation, decompresses it and hands it to fn, as long as ctx lasts.
func read(ctx context.Context, open Source, k repodata.Kind, fn func(io.Reader) error) error {
	body, location, err := open(k)
	if err != nil {
		return err
	}
	defer body.Close()
	r, err := repodata.Decompress(ctx, body, location, repodata.DefaultLimits().Bytes)
	if err != nil {
		return err
	}
	if err := fn(untrusted.WithContext(ctx, r)); err != nil {
		return cmp.Or(ctx.Err(), err) // a list whose read ended with ctx is not malformed
	}
	return nil
}
