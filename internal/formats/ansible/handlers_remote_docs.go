package ansible

import (
	"context"
	"net/http"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/galaxydoc"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
)

func init() {
	registerHandler(formats.Remote, routeDocs, func(f *Format) formats.HandlerFunc { return f.counted(f.remoteDocs) })
}

// remoteDocs is the remote class: the route is an ordinary metadata document of the remote (R-ANS-035). The engine fetches the upstream's
// docs-blob document, runs PrepareFill and OnFill (which write the rows) and stores it as received; the answer is rendered from the
// parsed document through the Host's sanitizer, so the stored document keeps what the upstream sent and nothing unsanitized is served.
// Its validator is the stored document's digest with the Host's markup policy, so a revalidation is answered 304 without reading or
// parsing the document (Q-ANS-163), as the remote's other documents are.
func (f *Format) remoteDocs(ctx context.Context, rq *formats.Request, w http.ResponseWriter) error {
	ns, name, err := remoteCollectionOf(rq)
	if err != nil {
		return err
	}
	ver := rq.Params.Get(paramVersion)
	if !version.Valid(ver) {
		return missing()
	}
	t := docsTarget(ns, name, ver)
	t.Path = DocsDocumentPath(ns, name, ver)
	if err := rq.Host.Authorize(ctx, rq, t); err != nil {
		return err
	}
	if !wikiReadable(ctx, rq, t) {
		return missing()
	}
	doc, found, err := f.remoteDocDocument(ctx, rq, ns, name, ver)
	if err != nil {
		return err
	}
	if !found {
		return errNoDocs(ns+"."+name, ver)
	}
	return replyDocs(rq, w, galaxydoc.StoredDocsTag(doc.Digest, rq.Host.Markup().Policy()), func() (rows.DocSet, error) {
		return parseStoredDocs(ctx, doc)
	})
}

// remoteDocSet reads and parses the documentation of a version of a remote member for a virtual repository (remoteDocDocument).
func (f *Format) remoteDocSet(ctx context.Context, rq *formats.Request, ns, name, ver string) (rows.DocSet, bool, error) {
	doc, found, err := f.remoteDocDocument(ctx, rq, ns, name, ver)
	if err != nil || !found {
		return rows.DocSet{}, false, err
	}
	set, err := parseStoredDocs(ctx, doc)
	return set, err == nil, err
}

// parseStoredDocs reads and parses a stored upstream documentation document.
func parseStoredDocs(ctx context.Context, doc *formats.RemoteDocument) (rows.DocSet, error) {
	raw, err := doc.Bytes(ctx)
	if err != nil {
		return rows.DocSet{}, err
	}
	set, err := galaxydoc.ParseUpstreamDocs(raw)
	if err != nil {
		return rows.DocSet{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamFailed, "The stored documentation of the upstream cannot be used.", errs.WithCause(err))
	}
	return set, nil
}

// remoteDocDocument reads the stored documentation document of a version of a remote repository: through the engine, which serves the
// stored document while it is fresh and fetches it otherwise for a caller who may fill the cache (R-AUTHZ-008). found is false when the
// repository does not fetch documentation (ansible.fetchDocumentation), when the upstream has none, or when the version document named no
// usable address. A failure of the upstream is recorded in the fetch row of the version and returned.
func (f *Format) remoteDocDocument(ctx context.Context, rq *formats.Request, ns, name, ver string) (*formats.RemoteDocument, bool, error) {
	if !SettingsOf(rq.Repo.Config).FetchDocumentation {
		return nil, false, nil
	}
	pkg := ns + "." + name
	st, err := storeOf(rq.Host.FormatData(ID))
	if err != nil {
		return nil, false, err
	}
	repo := rq.RepoRef().ID
	if state, err := st.DocState(ctx, repo, pkg, ver); err != nil {
		return nil, false, err
	} else if state.NoneKnown {
		return nil, false, nil
	}
	doc, err := rq.Host.Remote().Metadata(ctx, rq, formats.Path{Path: DocsDocumentPath(ns, name, ver)}, documentVariant)
	if err != nil {
		if errs.KindOf(err) == errs.NotFound {
			_ = st.SetDocFetch(ctx, nil, repo, pkg, ver, rows.DocFetchNone, "") //nolint:errcheck // a note for the screens; the answer is the 404
			f.countFill(rq.Host.FormatData(ID), fillNone)
			return nil, false, nil
		}
		// A failure to fetch or to use the document is the state unavailable; the previous documentation, if any, stays.
		reason := galaxydoc.FetchFailure(err)
		_ = st.SetDocFetch(ctx, nil, repo, pkg, ver, rows.DocFetchUnavailable, reason) //nolint:errcheck // the answer is the error
		f.countFill(rq.Host.FormatData(ID), reason)
		return nil, false, err
	}
	if doc.Status.Negative {
		_ = st.SetDocFetch(ctx, nil, repo, pkg, ver, rows.DocFetchNone, "") //nolint:errcheck // a note for the screens; the answer is the 404
		f.countFill(rq.Host.FormatData(ID), fillNone)
		return nil, false, nil
	}
	return doc, true, nil
}
