package testformat

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The forms of the package document chosen by Accept, for the second half of check 12 (R-BAS-013): a page for text/html, a short form for
// the test format's own media type, else the document.
const (
	// VariesByAccept serves the page and names no header in Vary: check 12 fails it.
	VariesByAccept Defect = "varies-by-accept"
	// NamesAcceptOnOneForm serves the page and names Accept on the document alone, not on the page: check 12 fails it.
	NamesAcceptOnOneForm Defect = "names-accept-on-one-form"
	// VariesByOwnType serves the short form and names no header in Vary: check 12 fails it once the fixture's Forms name ShortType,
	// which no general value of the kit reaches.
	VariesByOwnType Defect = "varies-by-own-type"
	// ShortListsAnotherPackage lets the short form list what ListsAnotherPackage lists in the document: check 21 in that form alone. Its
	// variant serves the short form by ServesForms.
	ShortListsAnotherPackage Defect = "short-lists-another-package"
	// ServesForms serves the page and the short form and names Accept on every form, so the variant passes check 12.
	ServesForms Option = "serves-forms"

	// ShortType is the media type of the short form.
	ShortType = "application/vnd.tf.short+json"
)

// listsOthers reports whether the document the request asks for lists the other packages of the repository.
func (f Format) listsOthers(rq *formats.Request) bool {
	return f.has(string(ListsAnotherPackage)) || (f.has(string(ShortListsAnotherPackage)) && rq.Header.Get("Accept") == ShortType)
}

// formOf is the form of the package document the request asks for, with the Vary the variant names.
func (f Format) formOf(w http.ResponseWriter, rq *formats.Request, doc []byte) []byte {
	page := f.has(string(VariesByAccept)) || f.has(string(NamesAcceptOnOneForm)) || f.has(string(ServesForms))
	short := f.has(string(VariesByOwnType)) || f.has(string(ServesForms))
	mark := ""
	switch accept := rq.Header.Get("Accept"); {
	case page && accept == "text/html":
		mark = "\n// as a page"
	case short && accept == ShortType:
		mark = "\n// in short"
	}
	if f.has(string(ServesForms)) || (f.has(string(NamesAcceptOnOneForm)) && mark == "") {
		w.Header().Add("Vary", "Accept")
	}
	if mark == "" {
		return doc
	}
	return append(append([]byte(nil), doc...), mark...)
}
