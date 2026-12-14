package formattest

import (
	"context"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/repository"
)

// CheckDocumentRows is check 34 (storage.md R-STOR-045, Q-STOR-787), for a format that states that its remote fill writes rows it parsed
// from a metadata document (Descriptor.DocumentRows), or whose remote adapter has the hook that drops them (formats.DocumentRowsDropper):
// the statement and the hook go together, so that the task remote-cache-cleanup takes the rows with the document's cache entry; and the
// hook, called in a transaction of the in-memory host for each document of the Remote fixture as removed, twice, and for a path that
// produced no row, succeeds on the format's data port. What the hook drops is each format's unit test: the kit cannot read a format's
// rows. A format that neither states nor has it is skipped with that reason. In process, no data, milliseconds.
const CheckDocumentRows Check = 34

// noDocumentRowsPath is a path of a remote repository from which no fill parses a row.
const noDocumentRowsPath = "-/kit-check-34/no-document"

// documentRows is check 34.
func (r *run) documentRows() {
	rm := r.f.Remote()
	var hook formats.DocumentRowsDropper
	if rm != nil {
		hook = formats.CapabilitiesOf(r.f).Remote.Rows
	}
	switch {
	case !r.d.DocumentRows && hook == nil:
		r.res.Skipped = "the format does not state that its remote fill writes rows of a document (Descriptor.DocumentRows)"
		return
	case rm == nil:
		r.failf("%s: the format states Descriptor.DocumentRows and has no remote adapter", CheckDocumentRows)
		return
	case hook == nil:
		r.failf("%s: the format states Descriptor.DocumentRows and its remote adapter has no DocumentRowsDropper: the cache cleanup would leave "+
			"the rows of every document it removes", CheckDocumentRows)
		return
	case !r.d.DocumentRows:
		r.failf("%s: the remote adapter drops the rows of removed documents (DocumentRowsDropper) and the format does not state "+
			"Descriptor.DocumentRows", CheckDocumentRows)
		return
	}
	var docs []formats.RemovedDocument
	if fx := r.fx.Remote; fx != nil {
		for _, d := range fx.Docs {
			clean, err := repository.CleanPath(d.Path)
			if err != nil {
				r.failf("%s: document %q: %q is no clean path: %v", CheckDocumentRows, d.Name, d.Path, err)
				return
			}
			docs = append(docs, formats.RemovedDocument{Path: clean, Variant: d.Variant})
		}
	}
	if len(docs) == 0 {
		r.failf("%s: the format states Descriptor.DocumentRows and the fixture has no Remote documents to remove", CheckDocumentRows)
		return
	}
	h := r.host(formats.Remote)
	ctx := context.Background()
	drop := func(what string, ds []formats.RemovedDocument) {
		err := h.Write(ctx, nil, func(tx formats.Tx, w formats.PackageWriter) error {
			return hook.DropDocumentRows(ctx, tx, formats.RemovedDocuments{Repo: h.Ref(), Documents: ds, Packages: w, Data: h.opts.Data})
		})
		if err != nil {
			r.failf("%s: DropDocumentRows of %s fails: %v", CheckDocumentRows, what, err)
		}
	}
	drop("the Remote fixture's documents", docs)
	drop("the Remote fixture's documents a second time, whose rows are gone", docs)
	drop("a path no fill parses a row from", []formats.RemovedDocument{{Path: formats.Path{Path: noDocumentRowsPath}}})
}
