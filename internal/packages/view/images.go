package view

import (
	"bytes"
	"context"
	"encoding/hex"
	"slices"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
	"github.com/guided-traffic/quader/internal/textfold"
)

// The list by content (R-API-029, Q-API-432, ADR-280): for a format whose version is fetched as its document (OCI: an image's tags), one
// entry per content (an image's manifest digest) instead of one per version, led by the content's first version in the order of the
// versions, with its other versions as aliases. It walks the order of the versions as the plain list does (walk), a batch at a time; after
// each batch it asks of every holder which of the batch's (version, content) pairs a visible version earlier in the order names already
// (PackageViewImageSeen), and the others lead an image. The walk reads at most imageBudget version rows a request: a page may hold fewer
// entries than its limit, or none, with a cursor that names the walk's position (R-API-010); that bounds the end of a list whose versions
// lead no image (H-1900). With a text (VersionFilter.Text) a batch's leads are asked for the visible versions of their content that hold
// it, and those without one lead no entry (imagesHolding, Q-API-51940): the order, the cursor and the budget are the same. With a part
// (VersionFilter.Tags) the leads are asked the same way for the names of their content, and the images a name names and those only commit
// tags name are two lists that share no entry (imagesOfPart).

// imageBudget is the scan budget of one request of the list by content: the version rows its walk reads (Q-API-432).
const imageBudget = 1024

// maxAliases bounds the other versions an entry names; AliasesMore says that it has more.
const maxAliases = 100

// imageCandidate is a (version, content) pair of a batch of the walk.
type imageCandidate struct {
	key    pageKey
	digest []byte
	// holding are the versions the entry names first, in the order of the versions: those that hold the text of the list, then with
	// TagsNamed the names; nil without either.
	holding []string
}

// Images returns a page of the list by content: at most limit entries, more only to keep a version's entries together, and the cursor
// values of the next page, nil at the end; found is false when the scope holds no version of the package. A format whose version is no
// document lists each version as its own entry, the plain list in the order of the versions.
func (s *Service) Images(ctx context.Context, sc Scope, format, name string, f VersionFilter, after []string, limit int,
) ([]VersionSummary, []string, bool, error) {
	a, ok := s.adapters.For(format)
	if !ok {
		return nil, nil, false, nil
	}
	o := VersionOrder{Sort: "version", Desc: true}
	if a.Fetch() != FetchDocument {
		if f.Text != "" || f.Tags != TagsAll {
			return nil, nil, false, errNoContents
		}
		page, found, err := s.Versions(ctx, sc, format, name, f, o, after, limit)
		if err != nil || !found {
			return nil, nil, found, err
		}
		var next []string
		if len(page) > limit {
			page = page[:limit]
			next = o.VersionKey(page[len(page)-1])
		}
		for i := range page {
			page[i].Aliases = []string{}
		}
		return page, next, true, nil
	}
	withheld, err := s.withheld(ctx, sc, []string{format}, sc.Repos())
	if err != nil {
		return nil, nil, false, err
	}
	hs, err := s.holdersOf(ctx, sc, format, name)
	if err != nil || len(hs) == 0 {
		return nil, nil, false, err
	}
	var only []int64
	if f.HasRepositories {
		only = sc.expand(f.Repositories)
	}
	w, err := s.newWalk(sc, a, hs, name, withheld, f, only, true, after)
	if err != nil {
		found, err := s.foundBehind(ctx, sc, a, hs, name, withheld, after, true, true, err)
		return nil, nil, found, err
	}
	entries, next, err := s.imageWalk(ctx, w, hs, f, limit)
	if err != nil {
		return nil, nil, true, err
	}
	if len(entries) == 0 && next == nil {
		any, err := s.anyVersion(ctx, sc, a, hs, name, withheld)
		return []VersionSummary{}, nil, any, err
	}
	out, err := s.imageSummaries(ctx, sc, a, format, name, hs, w, entries, f)
	return out, next, true, err
}

// imageWalk walks the order of the versions until the page holds limit entries and one more, the walk ends or it read the budget, and
// cuts the page at a version's last entry. With a text only the images with a version that holds it are entries, with a part only its own.
func (s *Service) imageWalk(ctx context.Context, w *walk, hs []q.PackageViewHoldersRow, f VersionFilter, limit int) ([]imageCandidate, []string, error) {
	var entries []imageCandidate
	var last pageKey
	ended := false
	for len(entries) < limit+1 {
		got, err := w.next(ctx, hs, keysetBatch)
		if err != nil {
			return nil, nil, err
		}
		if len(got) == 0 {
			ended = true
			break
		}
		cands := candidatesOf(got)
		seen, err := s.imagesSeen(ctx, w, cands)
		if err != nil {
			return nil, nil, err
		}
		leads := make([]imageCandidate, 0, len(cands))
		for i, c := range cands {
			if !seen[i] {
				leads = append(leads, c)
			}
		}
		if f.Text != "" {
			if leads, err = s.imagesHolding(ctx, w, leads, f.Text); err != nil {
				return nil, nil, err
			}
		}
		if f.Tags != TagsAll {
			if leads, err = s.imagesOfPart(ctx, w, leads, f.Tags); err != nil {
				return nil, nil, err
			}
		}
		entries = append(entries, leads...)
		last = got[len(got)-1]
		if w.read >= imageBudget && len(entries) < limit+1 {
			return entries, positionOf(last), nil
		}
	}
	if len(entries) <= limit {
		if ended {
			return entries, nil, nil
		}
		return entries, positionOf(last), nil
	}
	page := cutAtVersion(entries, limit)
	return page, positionOf(page[len(page)-1].key), nil
}

// cutAtVersion is the page of more than limit entries: the whole versions that fit in limit entries, at least the first version, so a
// version's entries (a tag that names two contents in two holders) are never parted by a cursor.
func cutAtVersion(entries []imageCandidate, limit int) []imageCandidate {
	cut := 0
	for i := 1; i <= len(entries); i++ {
		if i == len(entries) || entries[i].key.version != entries[i-1].key.version {
			if i > limit && cut > 0 {
				break
			}
			cut = i
		}
	}
	return entries[:cut]
}

// positionOf is the cursor values of a version of the walk: the version in the ranked part, its time and the version in the other.
func positionOf(k pageKey) []string {
	if k.unranked {
		return []string{k.published.UTC().Format(time.RFC3339Nano), k.version}
	}
	return []string{k.version}
}

// candidatesOf is the (version, content) pairs of a batch, in its order: a version that two holders hold with two contents is two pairs, a
// version without a stored content one pair of its own.
func candidatesOf(got []pageKey) []imageCandidate {
	var out []imageCandidate
	for _, k := range got {
		if len(k.digests) == 0 {
			out = append(out, imageCandidate{key: k})
			continue
		}
		for _, d := range k.digests {
			out = append(out, imageCandidate{key: k, digest: d})
		}
	}
	return out
}

// imagesSeen reports, per imageCandidate of a batch, whether a visible version earlier in the order names its content in one of the walk's
// holders: one PackageViewImageSeen per holder, none per imageCandidate. A imageCandidate without a content is never seen. The unranked part of several holders is read whole (H-1901), so its candidates are ordered among themselves here, by their place in
// it, and asked only for a ranked sibling.
func (s *Service) imagesSeen(ctx context.Context, w *walk, cands []imageCandidate) ([]bool, error) {
	seen := make([]bool, len(cands))
	var versions, ats []string
	var digests, keys [][]byte
	var at []int
	for i, c := range cands {
		if c.digest == nil {
			continue
		}
		if c.key.unranked && w.loaded {
			if first, ok := w.firstOf[string(c.digest)]; ok && first < c.key.pos {
				seen[i] = true
				continue
			}
		}
		key := c.key.key
		if c.key.unranked {
			key = []byte{versionkey.NotVersion}
		}
		versions, digests, keys = append(versions, c.key.version), append(digests, c.digest), append(keys, key)
		ats, at = append(ats, c.key.published.UTC().Format(time.RFC3339Nano)), append(at, i)
	}
	if len(at) == 0 {
		return seen, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		for _, k := range w.admitted {
			idx, err := qs.PackageViewImageSeen(ctx, q.PackageViewImageSeenParams{
				Versions: versions, Digests: digests, Keys: keys, Ats: ats, PackageID: k.holder.PackageID, RepoID: k.holder.RepoID, Name: k.name,
				Remote: k.remote, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name, ByTime: !w.loaded,
			})
			if err != nil {
				return err
			}
			for _, j := range idx {
				seen[at[j-1]] = true
			}
		}
		return nil
	})
	return seen, err
}

// imagesHolding keeps the leads whose content a visible version that holds the text names, with those versions: one PackageViewImageTags
// per holder. A lead without a content is its own only version.
func (s *Service) imagesHolding(ctx context.Context, w *walk, leads []imageCandidate, text string) ([]imageCandidate, error) {
	found, err := s.imageTags(ctx, w, contentsOf(leads), text, false)
	if err != nil {
		return nil, err
	}
	var out []imageCandidate
	for _, c := range leads {
		if c.digest != nil {
			c.holding = found.tags[string(c.digest)]
		} else if strings.Contains(textfold.Fold(c.key.version), text) {
			c.holding = []string{c.key.version}
		}
		if len(c.holding) > 0 {
			out = append(out, c)
		}
	}
	return out, nil
}

// imagesOfPart keeps the leads of one part of the list: one PackageViewImageTags per holder for the names of their contents.
func (s *Service) imagesOfPart(ctx context.Context, w *walk, leads []imageCandidate, part TagsPart) ([]imageCandidate, error) {
	names, err := s.imageTags(ctx, w, contentsOf(leads), "", true)
	if err != nil {
		return nil, err
	}
	return ofPart(leads, names.tags, part), nil
}

// ofPart keeps the leads whose content has a name (TagsNamed), with the names behind the versions they hold already, or those whose content
// has none (TagsCommit). names are the names by content; a lead without a content is its own only version and counts as a name.
func ofPart(leads []imageCandidate, names map[string][]string, part TagsPart) []imageCandidate {
	var out []imageCandidate
	for _, c := range leads {
		its := names[string(c.digest)]
		if named := c.digest == nil || len(its) > 0; named != (part == TagsNamed) {
			continue
		}
		if part == TagsNamed {
			c.holding = append(slices.Clone(c.holding), its...)
		}
		out = append(out, c)
	}
	return out
}

// contentsOf are the contents of the leads that have one.
func contentsOf(leads []imageCandidate) [][]byte {
	var digests [][]byte
	for _, c := range leads {
		if c.digest != nil {
			digests = append(digests, c.digest)
		}
	}
	return digests
}

// earlier reports whether x comes before y in the order of the versions, newest first: a ranked version before an unranked one, the
// ranked by key, the unranked by time and then by the version's bytes.
func earlier(x, y pageKey) bool {
	switch {
	case !x.unranked && !y.unranked:
		return bytes.Compare(x.key, y.key) > 0
	case !x.unranked:
		return true
	case !y.unranked:
		return false
	}
	if c := x.published.Compare(y.published); c != 0 {
		return c > 0
	}
	return x.version > y.version
}

// imageSummaries builds the entries of a page: the leading version's summary (its rows, its size), the content's digest, its other
// versions in the order of the versions, the repositories that hold any of them and the downloads of the content, and with
// VersionFilter.WithKind the kind of the leading version.
func (s *Service) imageSummaries(ctx context.Context, sc Scope, a Adapter, format, name string, hs []q.PackageViewHoldersRow, w *walk,
	entries []imageCandidate, f VersionFilter,
) ([]VersionSummary, error) {
	if len(entries) == 0 {
		// A page the budget ended before any image led: nothing to read (PackageViewVersions reads every version for no version).
		return []VersionSummary{}, nil
	}
	versions := make([]string, 0, len(entries))
	var digests [][]byte
	for _, e := range entries {
		if !slices.Contains(versions, e.key.version) {
			versions = append(versions, e.key.version)
		}
		if e.digest != nil {
			digests = append(digests, e.digest)
		}
	}
	rows, err := s.versionRows(ctx, sc, packageIDs(hs), versions, true, w.admitted[0].withheld)
	if err != nil {
		return nil, err
	}
	groupOf := map[string]versionGroup{}
	for _, g := range groupRows(rows) {
		groupOf[g.version] = g
	}
	facts, err := s.imageFacts(ctx, w, digests)
	if err != nil {
		return nil, err
	}
	var only []int64
	if f.HasRepositories {
		only = sc.expand(f.Repositories)
	}
	out := make([]VersionSummary, 0, len(entries))
	for _, e := range entries {
		g, ok := groupOf[e.key.version]
		if !ok {
			continue // removed between the reads; the next request is right
		}
		held := g.repoIDs()
		if e.digest != nil {
			held = facts.holders[string(e.digest)]
		}
		holders, err := sc.holderNames(ctx, name, held)
		if err != nil {
			return nil, err
		}
		files, shown := g.primary().SizeBytes, g.shown(only)
		v := VersionSummary{
			Version: e.key.version, Prerelease: a.Prerelease(e.key.version), PublishedAt: shown.CreatedAt.Time, ArrivedBy: arrivalOf(shown),
			UpstreamGoneAt: upstreamGoneOf(sc, g.rows, only), SizeBytes: &files,
			Repositories: holders, DownloadCount: g.downloads(), LastDownloadedAt: g.lastDownload(),
			Unranked: e.key.unranked, Aliases: []string{}, VersionID: g.primary().VersionID, Repo: sc.topo.Name(g.primary().RepoID),
			ShownID: shown.VersionID,
		}
		if e.digest != nil {
			d := string(e.digest)
			v.Digest = "sha256:" + hex.EncodeToString(e.digest)
			v.Aliases, v.AliasesMore = facts.others(d, e.key.version, e.holding)
			v.DownloadCount, v.LastDownloadedAt = facts.downloads[d].n, facts.downloads[d].last
		}
		out = append(out, v)
	}
	if err := s.adapterSizes(ctx, sc, a, format, groupOf, out); err != nil {
		return nil, err
	}
	if f.WithKind {
		// The kind of each entry's leading version (R-OCI-041), read as the list by version reads it; the digest is the entry's own.
		f.WithDigest, f.WithState = false, false
		return out, s.fillFromMetadata(ctx, sc, a, format, groupOf, out, f)
	}
	return out, nil
}

type imageDownloads struct {
	n    int64
	last *time.Time
}

// contentTags are the visible versions of contents, by the content's bytes: tags in the order of the versions, holders the repositories that
// hold any of them, more whether a holder had more than were read.
type contentTags struct {
	tags    map[string][]string
	holders map[string][]int64
	more    map[string]bool
}

// contentFacts is what a page of the list by content says of its contents beside the leading versions.
type contentFacts struct {
	contentTags
	downloads map[string]imageDownloads
}

// others are the versions of the content d other than version, first of them those of first, at most maxAliases; more says that there are
// more.
func (f contentFacts) others(d, version string, first []string) (out []string, more bool) {
	out = []string{}
	listed := map[string]bool{version: true}
	for _, t := range append(slices.Clone(first), f.tags[d]...) {
		if !listed[t] {
			listed[t] = true
			out = append(out, t)
		}
	}
	if len(out) > maxAliases {
		return out[:maxAliases], true
	}
	return out, f.more[d]
}

// imageFacts reads, for the page's contents, their visible versions (imageTags) and their downloads (PackageViewImageDownloads): two
// statements per holder for the page. A content with more versions than an entry names is asked once more for those that are names, which
// come first then: an image that has a name is not shown as one that only commit tags name (Q-API-51940, Q-UI-2395).
func (s *Service) imageFacts(ctx context.Context, w *walk, digests [][]byte) (contentFacts, error) {
	tags, err := s.imageTags(ctx, w, digests, "", false)
	if err != nil {
		return contentFacts{}, err
	}
	var full [][]byte
	for _, d := range digests {
		if tags.more[string(d)] || len(tags.tags[string(d)]) > maxAliases {
			full = append(full, d)
		}
	}
	names, err := s.imageTags(ctx, w, full, "", true)
	if err != nil {
		return contentFacts{}, err
	}
	for _, d := range full {
		k := string(d)
		tags.tags[k], tags.more[k] = append(names.tags[k], tags.tags[k]...), true
	}
	dl, err := s.contentDownloads(ctx, w, digests)
	return contentFacts{contentTags: tags, downloads: dl}, err
}

// imageTags reads the visible versions of the contents (PackageViewImageTags, at most 101 of each kind per holder), with a text only those
// that hold it, with names only those that are no hash. One statement per holder, none without a content.
func (s *Service) imageTags(ctx context.Context, w *walk, digests [][]byte, text string, names bool) (contentTags, error) {
	out := contentTags{tags: map[string][]string{}, holders: map[string][]int64{}, more: map[string]bool{}}
	if len(digests) == 0 {
		return out, nil
	}
	byDigest := map[string][]pageKey{}
	err := s.read(ctx, func(qs *q.Queries) error {
		for _, k := range w.admitted {
			rs, err := qs.PackageViewImageTags(ctx, q.PackageViewImageTagsParams{
				Digests: digests, PackageID: k.holder.PackageID, RepoID: k.holder.RepoID, Name: k.name, Remote: k.remote, Needle: textfold.Pattern(text), NamesOnly: names,
				Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name,
			})
			if err != nil {
				return err
			}
			count := map[string][2]int{}
			for _, r := range rs {
				d := string(r.Digest)
				p := pageKey{version: r.Version, published: r.CreatedAt.Time, key: r.SortKey}
				if p.key == nil {
					p.key = w.a.SortKey(r.Version)
				}
				p.unranked = p.key[0] != versionkey.Version
				c := count[d]
				if p.unranked {
					c[1]++
				} else {
					c[0]++
				}
				count[d] = c
				if c[0] > maxAliases || c[1] > maxAliases {
					out.more[d] = true
				}
				byDigest[d] = append(byDigest[d], p)
				if !slices.Contains(out.holders[d], k.holder.RepoID) {
					out.holders[d] = append(out.holders[d], k.holder.RepoID)
				}
			}
		}
		return nil
	})
	if err != nil {
		return contentTags{}, err
	}
	for d, ps := range byDigest {
		out.tags[d] = inOrder(ps)
	}
	return out, nil
}

// inOrder is the versions of the keys in the order of the versions, newest first, each once.
func inOrder(ps []pageKey) []string {
	slices.SortStableFunc(ps, func(x, y pageKey) int {
		switch {
		case earlier(x, y):
			return -1
		case earlier(y, x):
			return 1
		}
		return strings.Compare(x.version, y.version)
	})
	var out []string
	listed := map[string]bool{}
	for _, p := range ps {
		if !listed[p.version] {
			listed[p.version] = true
			out = append(out, p.version)
		}
	}
	return out
}

// contentDownloads reads the downloads of the contents: one statement per holder, none without a content.
func (s *Service) contentDownloads(ctx context.Context, w *walk, digests [][]byte) (map[string]imageDownloads, error) {
	dl := map[string]imageDownloads{}
	if len(digests) == 0 {
		return dl, nil
	}
	err := s.read(ctx, func(qs *q.Queries) error {
		for _, k := range w.admitted {
			ds, err := qs.PackageViewImageDownloads(ctx, q.PackageViewImageDownloadsParams{
				RepoID: k.holder.RepoID, Name: k.name, Digests: digests, Withheld: k.withheld, Whole: k.whole, Allowed: k.allowed, Readable: k.readable, HolderRepo: k.holder.RepoID, HolderName: k.name,
			})
			if err != nil {
				return err
			}
			for _, r := range ds {
				d := string(r.Digest)
				x := dl[d]
				x.n += r.Downloads
				if r.LastDownloadAt.Valid && (x.last == nil || r.LastDownloadAt.Time.After(*x.last)) {
					at := r.LastDownloadAt.Time
					x.last = &at
				}
				dl[d] = x
			}
		}
		return nil
	})
	return dl, err
}
