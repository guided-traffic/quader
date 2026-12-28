// Package docstamp dates the documents a format makes at the request (formats/alpine.md Q-APK-47, formats/composer.md Q-COMPOSER-4). A
// client that revalidates by If-Modified-Since alone compares whole seconds, so a document needs a date that is the same on every replica
// and later whenever its bytes differ from the ones served before:
//
//	handler: the bytes ─▶ Of (what names the document) ─▶ Port.DocumentDate ─▶ document_stamps
//	                     the bytes last served: their date · other bytes: the database's second, at least one after the date before
//
// The format's data port embeds internal/formatdata/docstamp.Stamps, which implements [Port].
package docstamp

import (
	"context"
	"crypto/sha256"
	"io"
	"strconv"
	"time"

	"github.com/guided-traffic/quader/internal/formats"
)

// Port is the part of a data port that dates documents.
type Port interface {
	// DocumentDate is the Last-Modified, a whole second in UTC, of the document [Of] names with the bytes whose SHA-256 is content: the
	// date these bytes were given when the document was served with no others since, else a new one.
	DocumentDate(ctx context.Context, document, content [sha256.Size]byte) (time.Time, error)
}

// Of names the document the request asks for: its repository, path and endpoint, the address its links stand on ("" for a document
// without a link) and the view it shows; a digest, so that a row holds neither a path nor an address. Every request with one key takes part in one order of dates, so a client is told of each change
// between two answers of a key, whoever asked in between. A view is part of the key only where callers see different documents at one path
// for long and a full answer at every change of the caller would cost more than what a client whose view changes keeps ("" elsewhere).
// What decides the bytes and changes with time (a setting, a member's content, the endpoint's rules) is never part of it: its return to
// an earlier state would find that state's old date.
func Of(rq *formats.Request, base, view string) [sha256.Size]byte {
	h := sha256.New()
	for _, s := range []string{strconv.FormatInt(rq.RepoRef().ID, 10), rq.Path.Path, rq.Endpoint.Name, base, view} {
		_, _ = io.WriteString(h, strconv.Itoa(len(s))+":"+s)
	}
	return [sha256.Size]byte(h.Sum(nil))
}
