package deb

import (
	"context"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
)

// ReadIndex is **Read the index** of a Debian remote (formats/debian.md R-DEB-036, remote-curation.md Q-CUR-270), the run of a queue row
// that names a level of the upstream catalogue: through the row's upstream, whose fetches the queue charges to the person who started
// it as a client's apt update would be, it reads the release of the directory (stored and verified against deb.upstreamKeys as the fill
// of a client's request does, R-DEB-020), then every Packages index of the components and architectures named that the release lists
// (with the architecture all) and the English translation of each component, each parsed into rows in the run (R-DEB-023), as a mirror's
// pass does (MirrorReadIndex). An index parsed already at the hash the release names is not fetched again. So the row ends when the search
// finds what the indexes hold.
func (s *Store) ReadIndex(ctx context.Context, up discover.Upstream, r rows.IndexRead) (rows.IndexReadResult, error) {
	var res rows.IndexReadResult
	j := &RemoteJobs{Store: s, Log: s.o.Log}
	info, ok, err := j.repo(ctx, r.RepoID)
	if err != nil {
		return res, err
	}
	if !ok || info.Class != "remote" || info.Format != "deb" {
		return res, errs.E(errs.Internal, errs.CodeInternal, "The repository of the read is no Debian remote repository.")
	}
	if _, ok, err := j.usableRelease(ctx, up, info, r.RepoID, r.Dir); err != nil {
		return res, err
	} else if !ok {
		return res, noRelease(ctx, j, r)
	}
	files, err := s.Files(ctx, r.RepoID, r.Dir)
	if err != nil {
		return res, err
	}
	var refs []rows.IndexRef
	for _, ref := range rows.PreferredIndexes(files, false) {
		if rows.InScope(ref.Path, r.Components, r.Architectures) {
			refs = append(refs, ref)
		}
	}
	if len(refs) == 0 {
		return res, errs.E(errs.NotFound, errs.CodeNotFound, "The release of "+r.Dir+" lists no Packages index of the component "+
			strings.Join(r.Components, ", ")+" and the architecture "+strings.Join(r.Architectures, ", ")+".")
	}
	refs = append(refs, rows.TranslationsInScope(files, r.Components)...)
	for _, ref := range refs {
		parsed, err := j.parseIndex(ctx, up, info, ParseArgs{RepoID: r.RepoID, Dir: r.Dir, Path: ref.Path}, parseInRead)
		if err != nil {
			return res, err
		}
		res.Indexes++
		if parsed {
			res.Parsed++
			res.Bytes += ref.Size
		}
	}
	return res, nil
}

// noRelease is why a read found no usable release: the upstream has none in the directory, or no key of deb.upstreamKeys verifies the
// one it has.
func noRelease(ctx context.Context, j *RemoteJobs, r rows.IndexRead) error {
	stored, found, err := j.Store.Release(ctx, r.RepoID, r.Dir)
	if err != nil {
		return err
	}
	if found && stored.Document != rows.DocAbsent {
		return errs.E(errs.UpstreamFailed, errs.CodeDebUpstreamSignatureInvalid,
			"No key of deb.upstreamKeys verifies the release of "+r.Dir+"; Quader reads no index of it.")
	}
	return errs.E(errs.NotFound, errs.CodeNotFound, "The upstream has no release in "+r.Dir+": neither InRelease nor Release.")
}
