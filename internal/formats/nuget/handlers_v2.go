package nuget

import (
	"context"
	"net/http"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/nuget/document"
	"github.com/guided-traffic/quader/internal/formats/nuget/odata"
)

// The v2 feed of a repository (R-NUGET-040): the service document and $metadata, the same for every caller, and the queries, which
// the class of the repository answers. The download, the push and the delete are the handlers of v3 (routes.go). The writing of
// the documents is the leaf odata's; this file reads the request and sends the answer.

// v2Answer is what a query answers: the entries of the page asked for, in order, and the number of entries the query matched.
type v2Answer struct {
	entries []odata.Entry
	total   int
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
		if next := q.Skip + q.Limit(); q.Pages() && next < a.total {
			feed.Next = odata.NextLink(base, q, next)
		}
		return writeV2Body(rq, w, odata.ContentTypeAtom, feed.Bytes())
	}
}

// v2AnswererOf is the answer of the class of the repository the request addressed: a local repository answers from its rows
// (v2_store.go). A remote's and a virtual repository's answers are not built yet (R-NUGET-045, R-NUGET-047): their queries answer
// 501, while the service document, $metadata and the download serve them already.
func (f *Format) v2AnswererOf(rq *formats.Request) v2Answerer {
	switch rq.Repo.Class {
	case formats.Remote:
		return func(context.Context, *formats.Request, odata.Query) (v2Answer, error) {
			return v2Answer{}, notImplemented("a query of a remote repository's v2 feed")
		}
	case formats.Virtual:
		return func(context.Context, *formats.Request, odata.Query) (v2Answer, error) {
			return v2Answer{}, notImplemented("a query of a virtual repository's v2 feed")
		}
	}
	return f.v2Local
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
