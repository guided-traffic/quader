package huggingface

import (
	"context"
	"encoding/json"
	"errors"
	"net/url"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/mirror/discover"
	"github.com/guided-traffic/quader/internal/upstreamurl"
)

// The upstream catalogue of a remote (remote-curation.md R-CUR-007, R-HF-002): a model is found by the Hub's search over model IDs and
// looked up by its ID; its versions are the commits its branches and tags name, read from its refs. A download of one version is the
// files of the commit that downloadFiles names, read from the commit's listing (R-HF-012). The Hub has no levels: a model ID names its
// organization and its name at once.

// maxSearchBytes bounds an answer of the Hub's search.
const maxSearchBytes = 4 << 20

// CatalogueCaps implements [discover.Catalogue].
func (remoteAdapter) CatalogueCaps(context.Context, discover.Upstream) (discover.CatalogueCaps, error) {
	return discover.CatalogueCaps{
		Search: discover.SearchUpstream, SearchHint: discover.SearchHintHuggingFace,
		LevelsReason: "A model ID names its organization and its name at once.",
		Sizes:        "unknown",
	}, nil
}

// Children implements [discover.Catalogue]: the Hub has no levels.
func (remoteAdapter) Children(context.Context, discover.Upstream, discover.LevelRequest) (discover.LevelPage, error) {
	return discover.LevelPage{}, discover.ErrNotOffered
}

// hubCursor is the cursor of a page of the Hub's search: the Hub's own, which its Link header names.
type hubCursor struct {
	Cursor string `json:"cursor"`
}

// searchHit is a model of an answer of the Hub's search.
type searchHit struct {
	ID           string   `json:"id"`
	Tags         []string `json:"tags"`
	Downloads    *int64   `json:"downloads"`
	LastModified string   `json:"lastModified"`
	CreatedAt    string   `json:"createdAt"`
	Private      bool     `json:"private"`
	Gated        any      `json:"gated"`
	Disabled     bool     `json:"disabled"`
}

// Search implements [discover.Catalogue]: one page of the Hub's search over model IDs, GET api/models?search=<text>. The Hub pages by
// a cursor its Link header names and tells no total.
func (remoteAdapter) Search(ctx context.Context, u discover.Upstream, q discover.SearchQuery) (discover.SearchPage, error) {
	limit := q.Limit
	if limit <= 0 || limit > discover.MaxSearchHits {
		limit = discover.MaxSearchHits
	}
	target, err := upstreamurl.Join(u.Base(), "api", "models")
	if err != nil {
		return discover.SearchPage{}, err
	}
	v := url.Values{"search": {strings.TrimSpace(q.Text)}, "limit": {strconv.Itoa(limit)}}
	var c hubCursor
	if len(q.Cursor) > 0 && json.Unmarshal(q.Cursor, &c) == nil && validCursor(c.Cursor) && c.Cursor != "" {
		v.Set("cursor", c.Cursor)
	}
	target.RawQuery = v.Encode()
	resp, err := u.Get(ctx, target, "application/json", maxSearchBytes)
	if err != nil {
		return discover.SearchPage{}, err
	}
	if resp.Status != 200 {
		return discover.SearchPage{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError,
			"The Hub answered "+strconv.Itoa(resp.Status)+" for its search.")
	}
	var rows []searchHit
	if err := json.Unmarshal(resp.Body, &rows); err != nil {
		return discover.SearchPage{}, upstreamBroken("a search answer that is no list of models")
	}
	out := discover.SearchPage{Total: -1}
	for _, r := range rows {
		if !ValidID(r.ID) || r.Private || r.Disabled {
			continue
		}
		h := discover.Hit{Name: r.ID, Updated: hubTime(r.LastModified, r.CreatedAt)}
		h.Keywords, h.Downloads = discover.CutKeywords(r.Tags), r.Downloads
		if gated(r.Gated) {
			h.Flags = append(h.Flags, "gated")
		}
		out.Hits = append(out.Hits, h)
	}
	next, err := nextCursor(resp.Header.Values("Link"), target)
	if err != nil || next == "" || len(rows) == 0 {
		out.Done = true
		return out, nil //nolint:nilerr // a Link the format cannot follow ends the search; the page is what the Hub answered
	}
	out.Cursor, _ = json.Marshal(hubCursor{Cursor: next}) //nolint:errchkjson // a struct of a string always encodes
	return out, nil
}

// gated reads the Hub's gated member: false, or "auto" or "manual".
func gated(v any) bool {
	switch t := v.(type) {
	case bool:
		return t
	case string:
		return t != "" && t != "false"
	}
	return false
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

// catalogueInfo is what the lookup reads of a model info.
type catalogueInfo struct {
	ID           string   `json:"id"`
	SHA          string   `json:"sha"`
	LastModified string   `json:"lastModified"`
	CreatedAt    string   `json:"createdAt"`
	Tags         []string `json:"tags"`
	Downloads    *int64   `json:"downloads"`
	Gated        any      `json:"gated"`
	CardData     struct {
		License any `json:"license"`
	} `json:"cardData"`
}

// Package implements [discover.Catalogue]: the model by its ID and the commits its branches and tags name, the default branch's first,
// then the others in the order of the refs. A version is found by the name of a branch or tag as well (PageTaggedVersions).
func (remoteAdapter) Package(ctx context.Context, u discover.Upstream, name string, rq discover.VersionsRequest) (discover.PackageInfo, error) {
	if !ValidID(name) {
		return discover.PackageInfo{}, nil
	}
	doc, found, err := u.Document(ctx, ModelInfoPath(name), "")
	if err != nil || !found {
		return discover.PackageInfo{}, err
	}
	var mi catalogueInfo
	if err := json.Unmarshal(doc, &mi); err != nil {
		return discover.PackageInfo{}, upstreamBroken("a model info that is no JSON object")
	}
	head, ok := CommitOf(mi.SHA)
	if !ok {
		return discover.PackageInfo{}, upstreamBroken("a model info whose sha is no commit")
	}
	if strings.EqualFold(mi.ID, name) {
		name = mi.ID // the Hub's spelling of an ID typed in another case (Q-CUR-295)
	}
	refsRaw, found, err := u.Document(ctx, RefsPath(name), "")
	if errors.Is(err, discover.ErrDocumentRefused) {
		// A gated model whose terms the remote's account has not accepted: the Hub answers its info and refuses its refs, so the lookup
		// answers the head commit the info names (Q-CUR-294).
		found, err = false, nil
	}
	if err != nil {
		return discover.PackageInfo{}, err
	}
	var r refsDoc
	if found {
		if r, err = parseRefs(refsRaw); err != nil {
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
	info.Keywords, info.Downloads = discover.CutKeywords(mi.Tags), mi.Downloads
	info.Versions, info.Total, info.Cursor, info.Done = discover.PageTaggedVersions(all, tags, rq)
	return info, nil
}

// VersionProbe implements [formats.VersionProber] (remote-curation.md R-CUR-011): the files of the commit that downloadFiles names, read
// from the commit's listing (R-HF-012). A commit the upstream does not have is not there.
func (remoteAdapter) VersionProbe(ctx context.Context, u discover.Upstream, name, ver string) (formats.Probe, bool, error) {
	commit, ok := CommitOf(ver)
	if !ValidID(name) || !ok {
		return formats.Probe{}, false, nil
	}
	b := newListingBuilder(commit)
	cursor := ""
	for {
		page, found, err := u.Document(ctx, ListingPath(name, commit), pageVariant(cursor))
		if err != nil || !found {
			return formats.Probe{}, false, err
		}
		if cursor, err = b.add(page); err != nil {
			return formats.Probe{}, false, err
		}
		if cursor == "" {
			break
		}
	}
	p, _ := commitProbe(b.l, name, settingsOf(u.Settings()))
	return p, true, nil
}
