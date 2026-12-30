package testformat_test

import (
	"context"
	"io"
	"net/http"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	"github.com/guided-traffic/quader/internal/formats/formattest/testformat"
)

// contentDoors are the ways a handler takes stored content out of the Host at a path.
var contentDoors = map[string]func(context.Context, *formats.Request, formats.Path, http.ResponseWriter) error{
	"Items.Serve": onItem(func(ctx context.Context, rq *formats.Request, it formats.Item, w http.ResponseWriter) error {
		return rq.Host.Items().Serve(ctx, rq, w, it, formats.ServeStored)
	}),
	"Items.Open": onItem(func(ctx context.Context, rq *formats.Request, it formats.Item, w http.ResponseWriter) error {
		return copied(w)(rq.Host.Items().Open(ctx, it))
	}),
	"Items.OpenRange": onItem(func(ctx context.Context, rq *formats.Request, it formats.Item, w http.ResponseWriter) error {
		return copied(w)(rq.Host.Items().OpenRange(ctx, it, 0, it.Size))
	}),
	"Ingest.Stored": onItem(func(ctx context.Context, rq *formats.Request, it formats.Item, w http.ResponseWriter) error {
		sp, err := rq.Host.Ingest().Stored(ctx, rq, it)
		if err != nil {
			return err
		}
		return copied(w)(sp.Open())
	}),
	"Remote.Artifact": func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		return rq.Host.Remote().Artifact(ctx, rq, p, formats.Digests{}, w)
	},
	"Remote.Metadata": func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		return written(w)(rq.Host.Remote().Metadata(ctx, rq, p, ""))
	},
	"Remote.MetadataSince": func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		return written(w)(rq.Host.Remote().MetadataSince(ctx, rq, p, "", time.Time{}))
	},
	"Remote.EnsureCurrent": func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		doc, _, err := rq.Host.Remote().EnsureCurrent(ctx, rq, p, "")
		return written(w)(doc, err)
	},
	"Remote.Query": func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		res, err := rq.Host.Remote().Query(ctx, rq, formats.Query{Path: p})
		if err == nil {
			_, err = w.Write(res.Body)
		}
		return err
	},
	"Resolver.Artifact": func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		return rq.Host.Resolver().Artifact(ctx, rq, p, formats.PathInfo{Kind: formats.Content}, w)
	},
}

const contentBody = "content"

// contentEngine and contentResolver answer every path with the test's bytes.
type contentEngine struct{ formats.RemoteFetcher }

func (contentEngine) doc() *formats.RemoteDocument {
	return &formats.RemoteDocument{Bytes: func(context.Context) ([]byte, error) { return []byte(contentBody), nil }}
}

func (contentEngine) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.Digests, w http.ResponseWriter) error {
	_, err := io.WriteString(w, contentBody)
	return err
}

func (e contentEngine) Metadata(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, error) {
	return e.doc(), nil
}

func (e contentEngine) MetadataSince(context.Context, *formats.Request, formats.Path, string, time.Time) (*formats.RemoteDocument, error) {
	return e.doc(), nil
}

func (e contentEngine) EnsureCurrent(context.Context, *formats.Request, formats.Path, string) (*formats.RemoteDocument, formats.Currency, error) {
	return e.doc(), formats.Current, nil
}

func (contentEngine) Query(context.Context, *formats.Request, formats.Query) (*formats.QueryResult, error) {
	return &formats.QueryResult{Body: []byte(contentBody)}, nil
}

type contentResolver struct{ formattest.Resolver }

func (contentResolver) Artifact(_ context.Context, _ *formats.Request, _ formats.Path, _ formats.PathInfo, w http.ResponseWriter) error {
	_, err := io.WriteString(w, contentBody)
	return err
}

func written(w io.Writer) func(*formats.RemoteDocument, error) error {
	return func(doc *formats.RemoteDocument, err error) error {
		if err != nil {
			return err
		}
		b, err := doc.Bytes(context.Background())
		if err == nil {
			_, err = w.Write(b)
		}
		return err
	}
}

func onItem(open func(context.Context, *formats.Request, formats.Item, http.ResponseWriter) error) func(context.Context, *formats.Request, formats.Path, http.ResponseWriter) error {
	return func(ctx context.Context, rq *formats.Request, p formats.Path, w http.ResponseWriter) error {
		it, found, err := rq.Host.Items().Stat(ctx, rq.RepoRef(), p)
		if err != nil || !found {
			return errs.E(errs.NotFound, errs.CodeNotFound, "The test's file is not stored.", errs.WithCause(err))
		}
		return open(ctx, rq, it, w)
	}
}

func copied(w io.Writer) func(io.ReadCloser, error) error {
	return func(r io.ReadCloser, err error) error {
		if err != nil {
			return err
		}
		defer func() { _ = r.Close() }()
		_, err = io.Copy(w, r)
		return err
	}
}

// TestR_ARCH_008_ARouteAsksForTheContentItServes: on the kit's Host a route of each reading kind that is no Download is handed stored
// content only after an allowed read of the file, or of another file of its package; after a read of the package's document alone it
// answers 500 and serves nothing, through every door. A route that declares that it reads content as a document is handed it, and a
// document's own path is never held. Kit, milliseconds, one file of a few bytes.
func TestR_ARCH_008_ARouteAsksForTheContentItServes(t *testing.T) {
	const file, sibling = "left-pad/-/left-pad-1.0.0.tgz", "left-pad/-/left-pad-1.1.0.tgz"
	read := []formats.Action{formats.ActionRead}
	for _, kind := range []formats.RouteKind{formats.Metadata, formats.Computed, formats.Volatile} {
		for door, open := range contentDoors {
			for _, c := range []struct {
				name     string
				asked    formats.Target
				declared formats.ContentAsDocument
				served   bool
			}{
				{"the document's path", formats.Target{Package: "left-pad", Path: "left-pad", Actions: read}, formats.ContentAsDocument{}, false},
				{"the package alone", formats.Target{Package: "left-pad", Actions: read}, formats.ContentAsDocument{}, false},
				{"another package's file", formats.Target{Package: "other", Path: "other/-/other-1.0.0.tgz", Actions: read}, formats.ContentAsDocument{}, false},
				{"the wiki of the file", formats.Target{Package: "left-pad", Path: file, Part: authz.PartWiki, Actions: read}, formats.ContentAsDocument{}, false},
				{"the file", formats.Target{Package: "left-pad", Path: file, Actions: read}, formats.ContentAsDocument{}, true},
				{"another file of the package", formats.Target{Package: "left-pad", Path: sibling, Actions: read}, formats.ContentAsDocument{}, true},
				{
					"the document's path, declared",
					formats.Target{Package: "left-pad", Path: "left-pad", Actions: read},
					formats.ContentAsDocument{What: "the file as a document", Decided: "R-ARCH-008"},
					true,
				},
			} {
				h := formattest.NewHost(testformat.New(), formattest.HostOptions{Class: formats.Remote, Data: &testformat.MemStore{}, Remote: contentEngine{}, Resolver: contentResolver{}})
				h.PutItem(file, "application/octet-stream", []byte(contentBody))
				rq, err := h.NewRequest(t.Context(), http.MethodGet, "left-pad", nil)
				if err != nil {
					t.Fatal(err)
				}
				rq.Route = &formats.Route{
					Name: "test.read", Method: http.MethodGet, Kind: kind, Action: formats.ActionRead, ContentAsDocument: c.declared,
					Handler: func(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
						if err := rq.Host.Authorize(ctx, rq, c.asked); err != nil {
							return err
						}
						return open(ctx, rq, formats.Path{Path: file}, w)
					},
				}
				resp := h.ServeRequest(rq, false)
				switch got := resp.Body.String(); {
				case c.served && (resp.Code != http.StatusOK || got != contentBody):
					t.Errorf("%s, %s, asked %s: %d %q, want the file", kind, door, c.name, resp.Code, got)
				case !c.served && (resp.Code != http.StatusInternalServerError || len(h.ServedPaths()) != 0 || got == contentBody):
					t.Errorf("%s, %s, asked %s: %d, served %v, want 500 and nothing served", kind, door, c.name, resp.Code, h.ServedPaths())
				}
			}
		}
	}
}
