package nuget

import (
	"context"
	"encoding/json"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/document"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
	"github.com/guided-traffic/quader/internal/formats/nuget/remote"
	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// The v2 feed of a repository (R-NUGET-040): the service document and $metadata, the same for every caller, and the queries, which
// the class of the repository answers. The download, the push and the delete are the handlers of v3 (routes.go). The writing of
// the documents is the leaf odata's; this file reads the request and sends the answer.

// v2Answer is what a query answers: the entries of the page asked for, in order, and the number of entries the query matched.
type v2Answer struct {
	entries []odata.Entry
	total   int
	// paged says the answer names where its next page starts, next, 0 for none: a remote's search passed through, whose page ends
	// where the upstream's entries it took ended (search_v2.go). Any other answer's next page starts after its page.
	paged bool
	next  int
}

// v2Answerer answers a parsed query of a request.
type v2Answerer func(ctx context.Context, rq *formats.Request, q odata.Query) (v2Answer, error)

// v2FeedURL is the v2 feed of the addressed repository as its documents name it: <v2feed>, absolute and without a trailing slash
// (R-NUGET-040). The cache view of a remote serves under its own key, as the v3 documents do.
func v2FeedURL(rq *formats.Request) string {
	return rq.Host.Links(rq).Registry(servingName(rq)) + V2FeedSegment
}

// handleV2Service is GET <v2feed> and <v2feed>/: the service document (R-NUGET-040).
func (f *Format) handleV2Service(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	return writeV2Document(rq, w, odata.ServiceDocument(v2FeedURL(rq)))
}

// handleV2Metadata is GET <v2feed>/$metadata: the EDMX of the entity the entries are (R-NUGET-040).
func (f *Format) handleV2Metadata(_ context.Context, rq *formats.Request, w http.ResponseWriter) error {
	return writeV2Document(rq, w, odata.MetadataDocument())
}

// writeV2Document sends one of the two documents that are the same for every caller of a repository, with a weak validator of its
// bytes: a client that asks again with it gets a 304 (R-NUGET-002). The bytes depend on the address of the feed alone, so every
// replica sends the same validator for the same document.
func writeV2Document(rq *formats.Request, w http.ResponseWriter, body []byte) error {
	etag := `W/"` + document.ContentDigest(body)[:32] + `"`
	h := w.Header()
	h.Set("ETag", etag)
	if document.IfNoneMatch(rq.Header.Get("If-None-Match"), etag) {
		w.WriteHeader(http.StatusNotModified)
		return nil
	}
	return writeV2Body(rq, w, odata.ContentTypeXML, body)
}

// handleV2 is the handler of the queries of fn (R-NUGET-042): it reads the query, lets the class of the repository answer it and
// writes the feed, or the one entry of Packages(Id,Version), whose unknown version is a 404 (Q-NUGET-222). The answer depends on the
// caller's reads and on every push, so it is never stored by a cache.
func (f *Format) handleV2(fn odata.Function) formats.HandlerFunc {
	return func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
		q, err := odata.ParseQuery(fn, rq.URL.RawQuery)
		if err != nil {
			return err
		}
		a, err := f.v2AnswererOf(rq)(ctx, rq, q)
		if err != nil {
			return err
		}
		base := v2FeedURL(rq)
		w.Header().Set("Cache-Control", "no-store")
		if fn == odata.PackageByKey {
			if len(a.entries) == 0 {
				return errNoSuchResource()
			}
			return writeV2Body(rq, w, odata.ContentTypeAtom, odata.EntryDocument(base, a.entries[0]))
		}
		feed := odata.Feed{
			Base: base, Function: fn, Updated: time.Now().UTC(), Count: int64(a.total), HasCount: q.InlineCount, Entries: a.entries,
		}
		next := q.Skip + q.Limit()
		if a.paged {
			next = a.next
		} else if next >= a.total {
			next = 0
		}
		if q.Pages() && next > q.Skip {
			feed.Next = odata.NextLink(base, q, next)
		}
		return writeV2Body(rq, w, odata.ContentTypeAtom, feed.Bytes())
	}
}

// v2AnswererOf is the answer of the class of the repository the request addressed: a local repository answers from its rows
// (v2_store.go), a remote from its rendered registration and its upstream's search (handlers_v2_remote.go, search_v2.go), a virtual
// repository from its members' (handlers_v2_virtual.go).
func (f *Format) v2AnswererOf(rq *formats.Request) v2Answerer {
	switch rq.Repo.Class {
	case formats.Remote:
		return f.v2Remote
	case formats.Virtual:
		return f.v2Virtual
	}
	return f.v2Local
}

// v2NamedID is the ID a query reads alone, which a remote or a virtual repository answers from the ID's versions as its v3 documents
// do (R-NUGET-045, R-NUGET-047): the key's ID, id of FindPackagesById, or the ID an Id eq of the $filter fixes (R-NUGET-042) when the
// query is no search by words or tags. named is false for a query that reads no one ID; lowerID is "" for a query whose ID is no ID or
// contradicts its $filter, which no version answers.
func v2NamedID(rq *formats.Request, q odata.Query) (pkg string, named bool) {
	filterID, hasFilterID := q.Filter.ID()
	switch {
	case q.Function == odata.PackageByKey:
		return rq.Params.Get("id"), true
	case q.Function == odata.FindPackagesByID:
		id, ok := lowerID(q.ID)
		if !ok || hasFilterID && filterID != id {
			return "", true
		}
		return id, true
	case hasFilterID && (q.Function != odata.Search || len(q.Words) == 0 && len(q.Tags) == 0):
		id, ok := lowerID(filterID)
		if !ok {
			return "", true
		}
		return id, true
	}
	return "", false
}

// v2Candidate is a version of one ID a remote's or a virtual repository's answer may hold, one the request may see: the row its entry
// is written from, whose Downloads is the version's download count, and the SHA-512 and the size of its package where Quader stores
// it or the upstream announced it (R-NUGET-041).
type v2Candidate struct {
	reg    rows.RegistrationVersion
	sha512 []byte
	size   int64
	// latest are the latest flags of an answer about one version of a v2 upstream, the upstream's own (Q-NUGET-66240); nil where they are
	// decided over the candidates.
	latest *remote.V2Latest
	// whole reads the version's metadata from the upstream's own entry of it, nil where that cannot be had. It is set where the metadata of
	// reg lost tags (Q-NUGET-81120), and asked only for an answer that holds this version alone.
	whole func(ctx context.Context) []byte
}

// withStored completes a version of an upstream's registration with what Quader stores of it once its package is cached: the
// .nuspec's descriptive properties, the package types, the download count, the SHA-512 and the size (R-NUGET-045). Its listing and its
// publish time stay the upstream's, which state its unlisting.
func (c v2Candidate) withStored(st *rows.V2Entry) v2Candidate {
	if st == nil {
		return c
	}
	c.reg.Metadata, c.reg.PackageTypes, c.reg.Downloads, c.whole = st.Metadata, st.PackageTypes, st.Downloads, nil
	if len(st.SHA512) > 0 {
		c.sha512, c.size = st.SHA512, st.Size
	}
	return c
}

// storedV2 reads what a repository stores of the versions of one ID, by the version's URL form.
func storedV2(ctx context.Context, h formats.Host, repoID int64, lowerID string) (map[string]*rows.V2Entry, error) {
	st, err := searchStoreOf(h)
	if err != nil {
		return nil, err
	}
	versions, err := st.V2Versions(ctx, rows.V2Query{RepoID: repoID, LowerIDs: []string{lowerID}})
	if err != nil || len(versions) == 0 {
		return nil, err
	}
	ids := make([]int64, len(versions))
	for i, v := range versions {
		ids[i] = v.VersionID
	}
	read, err := st.V2Entries(ctx, repoID, ids)
	if err != nil {
		return nil, err
	}
	out := make(map[string]*rows.V2Entry, len(read))
	for i := range read {
		out[read[i].LowerVersion] = &read[i]
	}
	return out, nil
}

// answerCandidates answers a query over the versions of one ID the request may see (R-NUGET-042): the latest flags over them, then
// the function, the $filter, the order and the page, as a local repository's answer decides them; key is the URL form of the version
// Packages(Id,Version) names. An answer of one entry has the version's metadata whole (v2Candidate.whole).
func answerCandidates(ctx context.Context, rq *formats.Request, q odata.Query, key, lowerID string, cands []v2Candidate) (v2Answer, error) {
	if len(cands) == 0 {
		return v2Answer{}, nil
	}
	s := &v2Selection{q: q, key: key, budget: newScanBudget(), mayRead: func(string, string) bool { return true }}
	versions := make([]rows.V2Version, len(cands))
	for i, c := range cands {
		ve := c.reg.VersionEntry
		ve.VersionID = int64(i + 1) // the candidate's place: the selection names a version by it
		var md struct {
			Title       string   `json:"title"`
			Description string   `json:"description"`
			Tags        []string `json:"tags"`
		}
		if len(c.reg.Metadata) > 0 {
			_ = json.Unmarshal(c.reg.Metadata, &md) // metadata that cannot be read has no texts; EntryOf refuses it below
		}
		versions[i] = rows.V2Version{LowerID: lowerID, VersionEntry: ve, Title: md.Title, Description: md.Description, Tags: md.Tags}
	}
	if err := s.take(versions); err != nil {
		return v2Answer{}, err
	}
	for i := range s.matched {
		if m := &s.matched[i]; cands[m.versionID-1].latest != nil {
			l := cands[m.versionID-1].latest
			m.row.IsLatestVersion, m.row.IsAbsoluteLatestVersion = l.Latest, l.Absolute
		}
	}
	window, total := s.window()
	w := newV2Writer(rq)
	entries := make([]odata.Entry, 0, len(window))
	for _, m := range window {
		c := cands[m.versionID-1]
		if len(window) == 1 && c.whole != nil {
			if md := c.whole(ctx); md != nil {
				c.reg.Metadata = md
			}
		}
		e, err := w.entry(m, c.reg, c.sha512, c.size)
		if err != nil {
			return v2Answer{}, internalError(err)
		}
		entries = append(entries, e)
	}
	return v2Answer{entries: entries, total: total}, nil
}

// writeV2Body sends a v2 document with its type and length, the body left out for a HEAD.
func writeV2Body(rq *formats.Request, w http.ResponseWriter, contentType string, body []byte) error {
	h := w.Header()
	h.Set("Content-Type", contentType)
	h.Set("Content-Length", strconv.Itoa(len(body)))
	w.WriteHeader(http.StatusOK)
	if rq.Method == http.MethodHead {
		return nil
	}
	_, err := w.Write(body)
	return err
}
