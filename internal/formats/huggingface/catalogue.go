package huggingface

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-HF-002, R-HF-048): a model or a dataset is found by the Hub's
// searches over their IDs and looked up by its package name; its versions are the commits its branches and tags name, read from its refs.
// A download of one version is the files of the commit its probe names, read from the commit's listing (R-HF-012, R-HF-044). The Hub has
// no levels: an ID names its organization and its name at once.

// maxSearchBytes bounds an answer of the Hub's search.
const maxSearchBytes = 4 << 20

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchHint: discover.SearchHintHuggingFace,
		LevelsReason: "A model's or a dataset's ID names its organization and its name at once.",
		Sizes:        "unknown",
	}, nil
}

// Children implements [discover.Catalogue]: the Hub has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// searchCursor is the cursor of a page of the search (Q-HF-147): each kind's cursor of the Hub's own, which its Link header names, and
// whether the kind's search has ended.
type searchCursor struct {
	Models   kindCursor `json:"models"`
	Datasets kindCursor `json:"datasets"`
}

// kindCursor is where one kind's search of the Hub stands.
type kindCursor struct {
	Cursor string `json:"cursor,omitempty"`
	Done   bool   `json:"done,omitempty"`
}

// of is the kind's cursor.
func (c *searchCursor) of(t repoType) *kindCursor {
	if t == typeDataset {
		return &c.Datasets
	}
	return &c.Models
}

// searchHit is a model or a dataset of an answer of the Hub's search.
type searchHit struct {
	ID           string          `json:"id"`
	Tags         json.RawMessage `json:"tags"`
	Downloads    *int64          `json:"downloads"`
	LastModified string          `json:"lastModified"`
	CreatedAt    string          `json:"createdAt"`
	Private      bool            `json:"private"`
	Gated        json.RawMessage `json:"gated"`
	Disabled     bool            `json:"disabled"`
}

// Search implements [discover.Catalogue]: one page of the Hub's searches of models and of datasets, GET api/models?search=<text> and
// api/datasets?search=<text> (R-HF-048, Q-HF-147). While both go on each asks for half the page, the models the larger half, and the
// page lists the models, then the datasets by their package names; once one has ended the other asks for the whole page. A kind whose
// search the upstream answers 404 has ended: a Hub-compatible upstream without datasets searches its models alone, and where the models'
// search answers 404 the datasets fill the page; an upstream that answers 404 to both has no search. The Hub pages each by a cursor its
// Link header names and tells no total; the page's cursor carries both.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	var c searchCursor
	if len(q.Cursor) > 0 && json.Unmarshal(q.Cursor, &c) != nil {
		c = searchCursor{}
	}
	shares := map[repoType]int{typeModel: limit}
	if !c.Models.Done && !c.Datasets.Done {
		shares[typeModel], shares[typeDataset] = limit-limit/2, limit/2
	} else if c.Models.Done {
		shares = map[repoType]int{typeDataset: limit}
	}
	m := readMeter(ctx)
	defer m.Release()
	out := discover.SearchPage{Total: -1}
	missing := 0
	for _, t := range repoTypes {
		kc := c.of(t)
		if kc.Done || shares[t] == 0 {
			continue
		}
		hits, next, err := searchKind(ctx, m, u, t, strings.TrimSpace(q.Text), shares[t], kc.Cursor)
		if errors.Is(err, errNoSearch) {
			// The upstream has no search of the kind: it has ended, and where the models' ended the datasets take the whole page.
			if missing++; missing == len(repoTypes) {
				return discover.SearchPage{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The upstream answered 404 for its searches of models and of datasets.")
			}
			err, next = nil, ""
			if t == typeModel {
				shares[typeDataset] = limit
			}
		}
		if err != nil {
			return discover.SearchPage{}, err
		}
		out.Hits = append(out.Hits, hits...)
		kc.Cursor, kc.Done = next, next == ""
	}
	if c.Models.Done && c.Datasets.Done {
		out.Done = true
		return out, nil
	}
	out.Cursor, _ = json.Marshal(c) //nolint:errchkjson // a struct of strings and booleans always encodes
	return out, nil
}

// errNoSearch is searchKind's answer to a 404: the upstream has no search of the kind (Search).
var errNoSearch = errors.New("the upstream has no search of the kind")

// searchKind is one page of the Hub's search of a kind, of at most limit entries from the Hub's cursor ("" for the first page): the
// public entries that are not disabled, a dataset by its package name, and the cursor of the next page, "" where the search ends.
func searchKind(ctx context.Context, m *workmem.Meter, u discover.Upstream, t repoType, text string, limit int, cursor string) ([]discover.Hit, string, error) {
	target, err := upstreamurl.Join(u.Base(), strings.Split(t.apiDir(), "/")...)
	if err != nil {
		return nil, "", err
	}
	v := url.Values{"search": {text}, "limit": {strconv.Itoa(limit)}}
	if validCursor(cursor) {
		v.Set("cursor", cursor)
	}
	target.RawQuery = v.Encode()
	resp, err := u.Get(ctx, target, "application/json", maxSearchBytes)
	if err != nil {
		return nil, "", err
	}
	if resp.Status == http.StatusNotFound {
		return nil, "", errNoSearch
	}
	if resp.Status != 200 {
		return nil, "", errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The Hub answered "+strconv.Itoa(resp.Status)+" for its search of "+t.word()+"s.")
	}
	var hits []discover.Hit
	rows := 0
	err = walkDoc(resp.Body, func(dec *json.Decoder) error {
		return walkEntries(resp.Body, dec, func() error {
			if rows++; rows > limit {
				return nil // more than asked for: passed
			}
			var r searchHit
			if err := decodeNext(dec, &r); err != nil {
				return err
			}
			if !ValidID(r.ID) || r.Private || r.Disabled {
				return nil
			}
			h := discover.Hit{Name: t.pkg(r.ID), Updated: hubTime(r.LastModified, r.CreatedAt), Keywords: keywords(r.Tags), Downloads: r.Downloads}
			if gated(r.Gated) {
				h.Flags = append(h.Flags, "gated")
			}
			hits = append(hits, h)
			cost := hitCost + len(h.Name)
			for _, k := range h.Keywords {
				cost += keywordCost + len(k)
			}
			return m.Add(int64(cost))
		})
	})
	if err != nil {
		return nil, "", refusedDoc(err, "a search answer", "list of "+t.word()+"s")
	}
	next, err := nextCursor(resp.Header.Values("Link"), target)
	if err != nil || rows == 0 {
		return hits, "", nil //nolint:nilerr // a Link the format cannot follow ends the kind's search; the page is what the Hub answered
	}
	return hits, next, nil
}

// gated reads the Hub's gated member: false, or "auto" or "manual".
func gated(member json.RawMessage) bool {
	var how string
	if json.Unmarshal(member, &how) == nil {
		return how != "" && how != "false"
	}
	return string(member) == "true"
}

// errEnough ends the walk of a list of which a caller has what it wants.
var errEnough = errors.New("huggingface: the walk of a list has enough of it")

// keywords are the tags a screen shows, discover.CutKeywords of the Hub's member, of which no more is decoded than that takes; none where
// the member is no list of texts.
func keywords(tags json.RawMessage) []string {
	if len(tags) == 0 {
		return nil
	}
	var out []string
	err := walkDoc(tags, func(dec *json.Decoder) error {
		return walkEntries(tags, dec, func() error {
			var tag string
			if err := decodeNext(dec, &tag); err != nil {
				return err
			}
			if out = append(out, discover.CutKeywords([]string{tag})...); len(out) == discover.MaxKeywords {
				return errEnough
			}
			return nil
		})
	})
	if err != nil && !errors.Is(err, errEnough) {
		return nil
	}
	return out
}

// hubTime is the first of the times that parses, the zero time for none.
func hubTime(texts ...string) time.Time {
	for _, s := range texts {
		if t, err := time.Parse(time.RFC3339, s); err == nil {
			return t
		}
	}
	return time.Time{}
}

// catalogueInfo is what the lookup reads of a model's or a dataset's info.
type catalogueInfo struct {
	ID           string          `json:"id"`
	SHA          string          `json:"sha"`
	LastModified string          `json:"lastModified"`
	CreatedAt    string          `json:"createdAt"`
	Tags         json.RawMessage `json:"tags"`
	Downloads    *int64          `json:"downloads"`
}

// Package implements [discover.Catalogue]: the model or the dataset by its package name and the commits its branches and tags name, the
// default branch's first, then the others in the order of the refs. A version is found by the name of a branch or tag as well
// (PageTaggedVersions). A package the upstream has under another name, typed in another case or moved, is answered under that one.
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if !ValidPackage(name) {
		return discover.PackageInfo{}, nil
	}
	doc, found, err := u.Document(ctx, InfoPath(name), "")
	if m := moveIn(err); m != nil { // an upstream that stores what it reads refuses the former name's document
		name = m.pkg
		doc, found, err = u.Document(ctx, InfoPath(name), "")
	}
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	var mi catalogueInfo
	if err := readInfo(doc, &mi); err != nil {
		return discover.PackageInfo{}, err
	}
	head, ok := CommitOf(mi.SHA)
	if !ok {
		return discover.PackageInfo{}, upstreamBroken("an info whose sha is no commit")
	}
	if ValidID(mi.ID) {
		// The Hub's spelling of an ID typed in another case (Q-CUR-295), and the current ID of a moved one, whose redirect the lookup
		// followed (R-HF-002); a dataset's info names its ID alone.
		name = nameOf(name).typ.pkg(mi.ID)
	}
	refsRaw, found, err := u.Document(ctx, RefsPath(name), "")
	if errors.Is(err, discover.ErrDocumentRefused) {
		// A gated model or dataset whose terms the remote's account has not accepted: the Hub answers its info and refuses its refs, so
		// the lookup answers the head commit the info names (Q-CUR-294).
		found, err = false, nil
	}
	if err != nil {
		return discover.PackageInfo{}, err
	}
	m := readMeter(ctx)
	defer m.Release()
	var r refsDoc
	if found {
		if r, err = parseRefs(m, refsRaw); err != nil {
			return discover.PackageInfo{}, err
		}
	}
	tags := map[string]string{}
	all := []discover.VersionFacts{{Version: head, Published: hubTime(mi.LastModified, mi.CreatedAt)}}
	seen := map[string]bool{head: true}
	for _, list := range [][]refEntry{r.Branches, r.Tags} {
		for _, e := range list {
			c, _ := CommitOf(e.TargetCommit)
			tags[e.Name] = c
			if !seen[c] {
				seen[c] = true
				all = append(all, discover.VersionFacts{Version: c})
			}
		}
	}
	info := discover.PackageInfo{Found: true, Name: name, Tags: tags}
	info.Keywords, info.Downloads = keywords(mi.Tags), mi.Downloads
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageTaggedVersions(all, tags, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the files of the commit its probe names, read from the
// commit's listing: a model's that downloadFiles names (R-HF-012), a dataset's card (R-HF-044). A commit the upstream does not have is
// not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, ver string) (formats.Probe, bool, error) {
	commit, ok := CommitOf(ver)
	if !ValidPackage(name) || !ok {
		return formats.Probe{}, false, nil
	}
	m := readMeter(ctx)
	defer m.Release()
	b := newListingBuilder(commit)
	cursor := ""
	for {
		page, found, err := u.Document(ctx, ListingPath(name, commit), pageVariant(cursor))
		if err != nil || !found {
			return formats.Probe{}, false, err
		}
		if cursor, err = b.add(m, page); err != nil {
			return formats.Probe{}, false, err
		}
		if cursor == "" {
			break
		}
	}
	p, _ := commitProbe(b.l, name, settingsOf(u.Settings()))
	return p, true, nil
}
