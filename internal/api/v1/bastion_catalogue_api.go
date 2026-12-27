package v1

import (
	"io"
	"net/http"
	"strconv"

	"github.com/guided-traffic/quader/internal/api/v1/gen"
	"github.com/guided-traffic/quader/internal/bastion/cataloguebounds"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/bastionmain"
	"github.com/guided-traffic/quader/internal/bastionmain/catalogue"
	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/httpserver"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The catalogue routes of the Bastion interface (R-BAS-101 to R-BAS-103). The Bastion token was checked by the recognition stage;
// the shared authorization step admits the routes on that proof alone (the declaration {bastion: true}), so no other credential
// reads them. They answer by the registration's switches: 404 not_found while gui is off, and no documentation path while docs is
// off. What they serve is the catalogue the builder keeps (R-BAS-104 to R-BAS-108, internal/bastionmain/catalogue): a read renders
// nothing, it reads the change list and the compressed documents the builder wrote.
//
// What a read holds is charged to the replica's memory guard before it is read (Q-BAS-597), in the registration's name, so that all reads
// of one registration hold at most its share of the replica's work memory (Q-BAS-37540): the page of the change list, the body of a batch,
// and documentsCharge for the documents, which covers a batch's bound as well as one document of the largest size.

const (
	// documentsCharge is what a read of documents is charged.
	documentsCharge = cataloguebounds.DocumentMaxBytes
	// batchBodyMax bounds the body of a batch read.
	batchBodyMax = cataloguebounds.BatchMaxPaths*(iface.MaxCataloguePathBytes+8) + 1<<10
	// batchBodyCost is what a batch's body is charged per byte: the body, its strict decoding and the paths, measured at 4 to 5
	// times its length.
	batchBodyCost = 5
	// batchPathsCost is the part of batchBodyCost that is held until the answer ends: the paths, measured at 1.03 times the body for the
	// longest and 1.2 to 1.5 times for real ones, where the difference is the 16 bytes of a string's header, 100 KiB for a whole batch.
	batchPathsCost = 1
	// changeCost is what an entry of the change list is charged: its row, the answer's entry and the copies of its JSON until the answer
	// is written. Measured on 10,000 entries (2026-12-27): rows and answer hold 350 bytes per entry with paths of 120 bytes and the JSON is
	// 250, of which the encoder holds up to three copies; charged at about twice their sum.
	changeCost = 2 << 10
)

// chargeCatalogue charges n bytes of a read in the name of the registration that asks.
func chargeCatalogue(r *http.Request, n int64) (release func(), err error) {
	rec, _ := bastionmain.RecognitionFrom(r.Context())
	return workmem.ChargeFor(r.Context(), "bastion:"+rec.BastionID, n)
}

// readCatalogueBatch reads the body of a batch. What it holds is charged by its declared length, by the bound where none is declared: what
// decoding holds until it returns, what the paths hold until release, which the caller calls when the answer has ended.
func readCatalogueBatch(w http.ResponseWriter, r *http.Request) (req iface.CatalogueBatch, release func(), err error) {
	n := r.ContentLength
	if n < 0 || n > batchBodyMax {
		n = batchBodyMax
	}
	paths, err := chargeCatalogue(r, batchPathsCost*n)
	if err != nil {
		return req, nil, errs.Wrap(err, "api.readCatalogueBatch")
	}
	defer func() {
		if err != nil {
			paths()
		}
	}()
	decoded, err := chargeCatalogue(r, (batchBodyCost-batchPathsCost)*n)
	if err != nil {
		return req, nil, errs.Wrap(err, "api.readCatalogueBatch")
	}
	defer decoded()
	body, err := ReadBody(w, r, MediaJSON, batchBodyMax)
	if err != nil {
		return req, nil, err
	}
	if err := StrictUnmarshal(body, &req); err != nil {
		return req, nil, err
	}
	if err := req.Validate(cataloguebounds.BatchMaxPaths); err != nil {
		return req, nil, errs.E(errs.Invalid, errs.CodeValidation, "paths names 1 to "+strconv.Itoa(cataloguebounds.BatchMaxPaths)+
			" document paths of the catalogue, none twice (R-BAS-103).", errs.WithCause(err),
			errs.WithFields(errs.Between("/paths", 1, cataloguebounds.BatchMaxPaths, errs.UnitEntries).Saying("names 1 to "+strconv.Itoa(cataloguebounds.BatchMaxPaths)+" document paths of the catalogue, none twice")))
	}
	return req, paths, nil
}

// catalogueSwitches answers the recognized registration and its switches, or writes the refusal and reports false: 503 without the
// interface's services or the catalogue's reader, the configuration's error, and 404 not_found while the web interface is off.
func (s *Server) catalogueSwitches(w http.ResponseWriter, r *http.Request) (bastionmain.Recognition, iface.Switches, bool) {
	b := s.o.Bastion
	rec, ok := bastionmain.RecognitionFrom(r.Context())
	if !ok || b.Feed == nil || b.Catalogue == nil {
		httpserver.Problem(w, r, unavailable("The Bastion interface"))
		return rec, iface.Switches{}, false
	}
	c, err := b.configuration(r, rec)
	if err != nil {
		httpserver.Problem(w, r, err)
		return rec, iface.Switches{}, false
	}
	if !c.Switches.GUI {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "The web interface of this Bastion is off: it has no catalogue."))
		return rec, iface.Switches{}, false
	}
	return rec, c.Switches, true
}

// BastionCatalogue implements GET /api/v1/bastion/catalogue (R-BAS-101): the changes after the cursor, at most limit, clamped to
// cataloguebounds.ChangesPageMax; reset for a cursor the catalogue does not continue.
func (s *Server) BastionCatalogue(w http.ResponseWriter, r *http.Request, p gen.BastionCatalogueParams) {
	switch {
	case p.After < 0:
		httpserver.Problem(w, r, refusedParam(errs.AtLeast("after", 0, errs.UnitNumber)))
		return
	case p.Limit != nil && *p.Limit < 1:
		httpserver.Problem(w, r, refusedParam(errs.AtLeast("limit", 1, errs.UnitNumber)))
		return
	}
	rec, _, ok := s.catalogueSwitches(w, r)
	if !ok {
		return
	}
	limit := catalogue.ClampLimit(p.Limit)
	release, err := chargeCatalogue(r, int64(limit)*changeCost)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCatalogue"))
		return
	}
	defer release()
	ans, err := s.o.Bastion.Catalogue.Changes(r.Context(), rec.BastionID, p.After, limit)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCatalogue"))
		return
	}
	writeInterface(w, r, http.StatusOK, ans)
}

// BastionCatalogueDocument implements GET /api/v1/bastion/catalogue/document (R-BAS-101, R-BAS-103): one document,
// gzip-compressed, with the SHA-256 of its raw bytes as the ETag. A path outside the grammar is refused at path; a documentation path while
// docs is off, and a path the catalogue does not hold, 404 not_found.
func (s *Server) BastionCatalogueDocument(w http.ResponseWriter, r *http.Request, p gen.BastionCatalogueDocumentParams) {
	path, err := iface.ParseCataloguePath(p.Path)
	if err != nil {
		httpserver.Problem(w, r, errs.E(errs.Invalid, errs.CodeValidation, "path is no document path of the catalogue (R-BAS-103).",
			errs.WithFields(errs.InvalidValue("path", errs.ReasonPath, "is no document path of the catalogue")), errs.WithCause(err)))
		return
	}
	rec, sw, ok := s.catalogueSwitches(w, r)
	if !ok {
		return
	}
	if path.Documentation() && !sw.Docs {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "The documentation of this Bastion's web interface is off."))
		return
	}
	release, err := chargeCatalogue(r, documentsCharge)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCatalogueDocument"))
		return
	}
	defer release()
	docs, err := s.o.Bastion.Catalogue.Documents(r.Context(), rec.BastionID, []string{path.String()})
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCatalogueDocument"))
		return
	}
	d, found := docs[path.String()]
	if !found {
		httpserver.Problem(w, r, errs.E(errs.NotFound, errs.CodeNotFound, "The catalogue holds no document "+path.String()+"."))
		return
	}
	h := w.Header()
	h.Set("Content-Type", iface.CatalogueDocumentMediaType)
	h.Set("Cache-Control", "no-store")
	h.Set("ETag", `"`+d.SHA256+`"`)
	h.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
	h.Set("Content-Length", strconv.Itoa(len(d.Gzip)))
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(d.Gzip)
}

// BastionCatalogueDocuments implements POST /api/v1/bastion/catalogue/documents (R-BAS-101): the batch read, one frame per path in
// the request's order (iface.WriteCatalogueFrame), up to the bound of compressed bytes and never less than the first document. A
// documentation path while docs is off, and a path the catalogue does not hold, is a missing frame. The frames are written as they
// are made, so the answer has no Content-Length.
func (s *Server) BastionCatalogueDocuments(w http.ResponseWriter, r *http.Request, _ gen.BastionCatalogueDocumentsParams) {
	req, releasePaths, err := readCatalogueBatch(w, r)
	if err != nil {
		httpserver.Problem(w, r, err)
		return
	}
	defer releasePaths()
	rec, sw, ok := s.catalogueSwitches(w, r)
	if !ok {
		return
	}
	releaseDocs, err := chargeCatalogue(r, documentsCharge)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCatalogueDocuments"))
		return
	}
	defer releaseDocs()
	asked := batchPaths(req.Paths, sw.Docs)
	docs, err := s.o.Bastion.Catalogue.Batch(r.Context(), rec.BastionID, asked, cataloguebounds.BatchMaxBytes)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCatalogueDocuments"))
		return
	}
	h := w.Header()
	h.Set("Content-Type", iface.CatalogueBatchMediaType)
	h.Set("Cache-Control", "no-store")
	h.Set(iface.HeaderInterface, strconv.Itoa(iface.InterfaceVersion))
	w.WriteHeader(http.StatusOK)
	_ = writeCatalogueFrames(w, req.Paths, asked, docs)
}

// batchPaths answers the paths of a batch the store is asked for: every one, without the documentation paths while docs is off, which
// are missing frames as a path the catalogue does not hold is.
func batchPaths(paths []string, docsOn bool) []string {
	if docsOn {
		return paths
	}
	asked := make([]string, 0, len(paths))
	for _, p := range paths {
		if path, err := iface.ParseCataloguePath(p); err == nil && !path.Documentation() {
			asked = append(asked, p)
		}
	}
	return asked
}

// writeCatalogueFrames writes the frames of a batch in the order of paths: docs are the documents the store answered for asked, a
// subsequence of paths, and a path that was not asked is a missing frame. It ends before the first asked path docs does not reach.
func writeCatalogueFrames(w io.Writer, paths, asked []string, docs []catalogue.Stored) error {
	n := 0
	for _, p := range paths {
		var d catalogue.Stored
		if n < len(asked) && asked[n] == p {
			if n == len(docs) {
				return nil
			}
			d = docs[n]
			n++
		}
		f := iface.CatalogueFrame{Path: p, SHA256: d.SHA256, Size: d.Size, Missing: d.SHA256 == ""}
		if err := iface.WriteCatalogueFrame(w, f, d.Gzip); err != nil {
			return err
		}
	}
	return nil
}

// BastionCataloguePublic implements GET /api/v1/bastion/catalogue/public (R-BAS-101): the public set of the catalogue's last build,
// empty before the first.
func (s *Server) BastionCataloguePublic(w http.ResponseWriter, r *http.Request, _ gen.BastionCataloguePublicParams) {
	rec, _, ok := s.catalogueSwitches(w, r)
	if !ok {
		return
	}
	pub, err := s.o.Bastion.Catalogue.Public(r.Context(), rec.BastionID)
	if err != nil {
		httpserver.Problem(w, r, errs.Wrap(err, "api.BastionCataloguePublic"))
		return
	}
	writeInterface(w, r, http.StatusOK, pub)
}
