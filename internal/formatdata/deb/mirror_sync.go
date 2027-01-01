package deb

import (
	"context"
	"encoding/hex"
	"errors"
	"path"
	"slices"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/deb/release"
	"github.com/guided-traffic/quader/internal/formats/deb/rows"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// The notes of the index step (Q-DEB-91): a suite or an index the pass skipped, with the reason.
const (
	noteSuiteUnavailable  = "suite_unavailable"
	noteReleaseUnverified = "release_unverified"
	noteReleaseExpired    = "release_expired"
	noteReleaseRollback   = "release_rollback"
	noteIndexUnlisted     = "index_unlisted"
)

// indexVariants lists the compressions an index file is fetched in, as the release lists them: the plain file and each suffix.
func indexVariants() []string { return []string{"", ".xz", ".gz", ".bz2", ".lzma", ".zst"} }

// The index step of a pass (R-DEB-024, Mirror discovery; Q-DEB-91, Q-DEB-182) in two calls, which the engine makes before the first page
// of names: MirrorIndexes judges the releases and says what there is to read, MirrorReadIndex reads one index of it.

// mirrorJob is what both calls start with: the repository of the pass, its keys and the parse.
func (s *Store) mirrorJob(ctx context.Context, sc rows.MirrorScope) (*RemoteJobs, repoInfo, []openpgp.Certificate, error) {
	j := &RemoteJobs{Store: s, Log: s.o.Log}
	info, ok, err := j.repo(ctx, sc.RepoID)
	if err != nil {
		return nil, repoInfo{}, nil, err
	}
	if !ok || info.Class != "remote" {
		return nil, repoInfo{}, nil, errs.E(errs.Internal, errs.CodeInternal, "The repository of the mirror pass is not a remote repository.")
	}
	certs, err := info.certs()
	if err != nil {
		return nil, repoInfo{}, nil, errs.E(errs.Internal, errs.CodeInternal, "The upstream keys of the repository do not read.", errs.WithCause(err))
	}
	if len(certs) == 0 {
		return nil, repoInfo{}, nil, errs.E(errs.Unprocessable, errs.CodeDebUpstreamKeysRequired, "A mirror needs deb.upstreamKeys to verify the releases it keeps.")
	}
	return j, info, certs, nil
}

// MirrorIndexes asks the pass's upstream for the release document of each suite of the scope (stored, revalidated once per attempt),
// checks it against the current keys and its Valid-Until, and lists the indexes the scope names that the releases list. The Packages and
// Sources indexes come first, so that the pass knows packages to store as soon as it can, then the translations, then the files of
// [scopeExtras], which most archives do not have and which are no note when a release lists none. A suite the upstream does not have is
// recorded absent and noted; a release no key verifies, that has expired or that is older than the directory's floor while the remote holds
// no newer one lists nothing. A rate-limit answer or any other error of the
// upstream ends the call.
func (s *Store) MirrorIndexes(ctx context.Context, up discover.Upstream, sc rows.MirrorScope) (list []rows.MirrorIndex, notes []string, err error) {
	j, info, certs, err := s.mirrorJob(ctx, sc)
	if err != nil {
		return nil, nil, err
	}
	var translations, extras []rows.MirrorIndex
	for _, suite := range sc.Suites {
		dir := rows.MirrorIndex{Suite: suite}.Dir()
		_, note, err := j.mirrorRelease(ctx, up, info, certs, sc.RepoID, suite, dir)
		if err != nil {
			return nil, nil, err
		}
		if note != "" {
			notes = append(notes, note+": "+suite)
			continue
		}
		files, err := s.Files(ctx, sc.RepoID, dir)
		if err != nil {
			return nil, nil, err
		}
		names, langs := scopeIndexes(sc)
		for i, p := range append(names, langs...) {
			ix := rows.MirrorIndex{Suite: suite, Path: p}
			switch {
			case len(variantsOf(files, p)) == 0:
				notes = append(notes, noteIndexUnlisted+": "+dir+"/"+p)
			case i < len(names):
				list = append(list, ix)
			default:
				translations = append(translations, ix)
			}
		}
		for _, p := range scopeExtras(sc) {
			if len(variantsOf(files, p)) > 0 {
				extras = append(extras, rows.MirrorIndex{Suite: suite, Path: p})
			}
		}
	}
	return slices.Concat(list, translations, extras), notes, nil
}

// scopeIndexes are the canonical paths of the indexes a scope names in each of its suites: the Packages and Sources indexes, and the
// translations.
func scopeIndexes(sc rows.MirrorScope) (packages, translations []string) {
	archs := slices.Clone(sc.Architectures)
	if !slices.Contains(archs, "all") {
		archs = append(archs, "all")
	}
	for _, comp := range sc.Components {
		for _, arch := range archs {
			packages = append(packages, comp+"/binary-"+arch+"/Packages")
		}
		if sc.Sources {
			packages = append(packages, comp+"/source/Sources")
		}
		for _, lang := range sc.Translations {
			translations = append(translations, comp+"/i18n/Translation-"+lang)
		}
	}
	return packages, translations
}

// iconSizes are the sizes of the icon archives apt's configuration for desktops names, plain and for a screen of twice the density.
func iconSizes() []string {
	return []string{"48x48", "48x48@2", "64x64", "64x64@2", "128x128", "128x128@2"}
}

// scopeExtras are the canonical paths of the files an apt-get update asks for beside the package lists on some systems: the metadata and
// icons of a desktop's software centre (dep11) and the commands of Ubuntu's command-not-found (cnf), of the components and architectures
// of the scope (Q-DEB-12660). apt asks for one only when the release lists it.
func scopeExtras(sc rows.MirrorScope) []string {
	var out []string
	for _, comp := range sc.Components {
		for _, arch := range sc.Architectures {
			out = append(out, comp+"/dep11/Components-"+arch+".yml", comp+"/cnf/Commands-"+arch)
		}
		for _, size := range iconSizes() {
			out = append(out, comp+"/dep11/icons-"+size+".tar")
		}
	}
	return out
}

// variantsOf are the files of a release that hold an index, one per compression.
func variantsOf(files []rows.ReleaseFile, base string) []rows.ReleaseFile {
	var out []rows.ReleaseFile
	for _, suffix := range indexVariants() {
		if f, ok := rows.FileOf(files, base+suffix); ok {
			out = append(out, f)
		}
	}
	return out
}

// MirrorReadIndex keeps an index in every variant the release lists, by hash when the release says Acquire-By-Hash and at the plain path
// otherwise, and parses a Packages or Sources index and the English translation (the long descriptions, Q-CUR-269) into rows in the
// pass, where the job of R-DEB-023 would have waited for a client or a queue. An index parsed at the listed digest is not parsed again; one
// whose parse was cut is continued (Q-DEB-179). The release is judged again, from the stored document: it may have changed since the
// list was made.
func (s *Store) MirrorReadIndex(ctx context.Context, up discover.Upstream, sc rows.MirrorScope, ix rows.MirrorIndex) (string, error) {
	j, info, certs, err := s.mirrorJob(ctx, sc)
	if err != nil {
		return "", err
	}
	rel, note, err := j.mirrorRelease(ctx, up, info, certs, sc.RepoID, ix.Suite, ix.Dir())
	if err != nil {
		return "", err
	}
	if note != "" {
		return note + ": " + ix.Suite, nil
	}
	files, err := s.Files(ctx, sc.RepoID, ix.Dir())
	if err != nil {
		return "", err
	}
	variants := variantsOf(files, ix.Path)
	if len(variants) == 0 {
		return noteIndexUnlisted + ": " + ix.Dir() + "/" + ix.Path, nil
	}
	for _, f := range variants {
		if err := j.fetchVariant(ctx, up, rel, ix.Dir(), f); err != nil {
			return "", err
		}
	}
	if _, _, parsed := rows.IndexBase(ix.Path); !parsed && !rows.IsTranslation(ix.Path) {
		return "", nil // a translation into another language, a dep11 or cnf file: kept for the clients, no rows
	}
	_, err = j.parseIndex(ctx, up, info, ParseArgs{RepoID: sc.RepoID, Dir: ix.Dir(), Path: ix.Path}, parseInPass)
	return "", err
}

// mirrorRelease reads the release of a suite for a pass and judges it: a note names why it plans nothing.
func (j *RemoteJobs) mirrorRelease(ctx context.Context, up discover.Upstream, info repoInfo, certs []openpgp.Certificate, repoID int64, suite, dir string) (*release.Release, string, error) {
	now := j.now()
	body, found, asked, err := j.askDocument(ctx, up, info, dir, rows.DocInRelease)
	if err != nil {
		return notedRefusal(err)
	}
	var rel *release.Release
	if found {
		var rerr error
		if rel, _, rerr = release.Signed(body, certs, now); rerr != nil {
			j.signatureFailed(ctx, info, dir, openpgp.Reason(rerr))
			return nil, noteReleaseUnverified, nil //nolint:nilerr // the release is noted and plans nothing (Q-DEB-32)
		}
	} else {
		doc, ok, then, err := j.askDocument(ctx, up, info, dir, rows.DocRelease)
		if err != nil {
			return notedRefusal(err)
		}
		if !ok {
			return nil, noteSuiteUnavailable, j.Store.RecordAbsent(ctx, repoID, dir, up.Base().String(), rows.Earlier(asked, then))
		}
		reason, err := j.verifyPair(ctx, up, info, dir, doc)
		if err != nil {
			return nil, "", err
		}
		if reason == release.ReasonValidUntilPassed {
			return nil, noteReleaseExpired, nil
		}
		stored, ok, err := j.Store.Release(ctx, repoID, dir)
		if err != nil {
			return nil, "", err
		}
		if !ok || stored.VerifiedBy == "" {
			return nil, noteReleaseUnverified, nil
		}
		if rel, err = release.Parse(doc); err != nil {
			return nil, noteReleaseUnverified, nil //nolint:nilerr // a Release that does not parse plans nothing
		}
	}
	if err := rel.CheckValidUntil(suite, now, info.AcceptExpiredReleases); err != nil {
		return nil, noteReleaseExpired, nil //nolint:nilerr // the suite is noted and plans nothing (Q-DEB-32)
	}
	if err := rel.CheckSuite(suite); err != nil {
		return nil, noteReleaseUnverified, nil //nolint:nilerr // the release is another suite's
	}
	return rel, "", nil
}

// notedRefusal is what a pass makes of a release document the fill refused: one past its Valid-Until is noted, as a stored one is, and so
// is one older than the directory's floor (R-DEB-019), and the pass goes on with the other suites; any other error ends the step.
func notedRefusal(err error) (*release.Release, string, error) {
	if _, expired := release.Expired(err); expired {
		return nil, noteReleaseExpired, nil
	}
	if errors.Is(err, release.ErrRolledBack) {
		return nil, noteReleaseRollback, nil
	}
	return nil, "", err
}

// fetchVariant keeps one listed file of an index the way a client asks for it: by its hash when the release says Acquire-By-Hash and at
// its plain path otherwise. A client takes the strongest hash a release lists, so with a SHA512 section the file is kept by that hash
// as well (Q-DEB-92). A variant the upstream does not serve is skipped. The bytes are not read back.
func (j *RemoteJobs) fetchVariant(ctx context.Context, up discover.Upstream, rel *release.Release, dir string, f rows.ReleaseFile) error {
	if !rel.ByHash {
		_, _, err := up.Document(ctx, join(dir, f.Path), "")
		return err
	}
	hashes := []string{"SHA256/" + hex.EncodeToString(f.SHA256[:])}
	if d, ok := rel.SHA512[f.Path]; ok {
		hashes = append(hashes, "SHA512/"+d)
	}
	for _, h := range hashes {
		if _, _, err := up.Artifact(ctx, join(dir, path.Dir(f.Path)+"/by-hash/"+h), 0); err != nil {
			return err
		}
	}
	return nil
}
