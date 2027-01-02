package catalogue

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/bastion/iface"
)

// Answer is the management API's answer to one read.
type Answer struct {
	Status      int
	ContentType string
	Body        []byte
}

// Renderer reads the management API as the anonymous caller of the default endpoint through the Bastion registration bastion (its
// principal ID), through its own router and handlers with the declarations of R-API-058 but outside the edge chain (no limit, no
// request log, no usage record), with base as the response base URL (R-BAS-104). Every read is decided within what that Bastion
// distributes (authorization.md R-AUTHZ-043, Q-BAS-523), so the builder needs no rule of its own for it. The composition root
// implements it.
type Renderer interface {
	Get(ctx context.Context, bastion, base, target string) (Answer, error)
}

// errRender is a read that did not answer what the builder needs: a status other than 200 and 404, or a body that does not read
// (unreadable). code is the problem's code; status is 0 for a read without an answer.
type errRender struct {
	target     string
	status     int
	code       string
	detail     string
	unreadable bool
}

func (e errRender) Error() string {
	return fmt.Sprintf("catalogue: GET %s answered %d %s", e.target, e.status, e.detail)
}

// unreadable is the failure of an answer the builder cannot read.
func unreadable(target string, a Answer, err error) errRender {
	return errRender{target: target, status: a.Status, detail: "a body that does not read: " + err.Error(), unreadable: true}
}

// reader is one registration's view of the renderer: its principal ID and its base URL.
type reader struct {
	r             Renderer
	bastion, base string
}

// get reads target and answers its body; found is false for a 404 (and the 401 of a part the anonymous caller does not read, the
// wiki of a repository whose wiki is not public).
func (rd reader) get(ctx context.Context, target string) (Answer, bool, error) {
	a, err := rd.r.Get(ctx, rd.bastion, rd.base, target)
	switch {
	case err != nil && ctx.Err() != nil:
		return Answer{}, false, err
	case err != nil:
		return Answer{}, false, errRender{target: target, detail: err.Error()}
	}
	switch a.Status {
	case http.StatusOK:
		return a, true, nil
	case http.StatusNotFound, http.StatusUnauthorized, http.StatusForbidden:
		return a, false, nil
	}
	var problem struct {
		Code string `json:"code"`
	}
	_ = json.Unmarshal(a.Body, &problem) // an answer that is no problem has no code
	return a, false, errRender{target: target, status: a.Status, code: problem.Code, detail: strings.TrimSpace(string(firstBytes(a.Body, 300)))}
}

// json reads target into v; found as get.
func (rd reader) json(ctx context.Context, target string, v any) (Answer, bool, error) {
	a, ok, err := rd.get(ctx, target)
	if err != nil || !ok {
		return a, ok, err
	}
	dec := json.NewDecoder(bytes.NewReader(a.Body))
	dec.UseNumber()
	if err := dec.Decode(v); err != nil {
		return a, false, unreadable(target, a, err)
	}
	return a, true, nil
}

// page is one page of a list of the management API.
type page struct {
	Items      []json.RawMessage `json:"items"`
	NextCursor *string           `json:"nextCursor"`
}

// list reads a list page by page (limit rows each) and hands the rows of every page to take, in their order; it holds one page at a time.
// found is as get's, of every page: the rows handed on before a page that was not found are no whole list.
func (rd reader) list(ctx context.Context, target string, limit int, take func(rows []json.RawMessage) error) (found bool, _ error) {
	cursor := ""
	for {
		t := withQuery(target, "limit", strconv.Itoa(limit))
		if cursor != "" {
			t = withQuery(t, "cursor", cursor)
		}
		var p page
		if _, ok, err := rd.json(ctx, t, &p); err != nil || !ok {
			return ok, err
		}
		if err := take(p.Items); err != nil {
			return false, err
		}
		if p.NextCursor == nil || *p.NextCursor == "" {
			return true, nil
		}
		cursor = *p.NextCursor
	}
}

// listDoc is a list's document in the making, its rows as a page, each with its check's time and set (PrepareList). It holds the rows
// while the document they make is within the bound of a document, and their number and size alone once it is above.
type listDoc struct {
	w    *pieces
	path iface.CataloguePath
	// pages are the prepared rows of every page read, without the document's frame; size is the whole document's.
	pages      [][]byte
	rows, size int
}

// The frame of a list's document.
const listHead, listTail = `{"items":[`, `]}`

// listDoc begins the document of a list.
func (r *run) listDoc(w *pieces, path iface.CataloguePath) *listDoc {
	return &listDoc{w: w, path: path, size: len(listHead) + len(listTail)}
}

// add takes the rows of a page of the list.
func (d *listDoc) add(rows []json.RawMessage) error {
	if len(rows) == 0 {
		return nil
	}
	b, err := json.Marshal(page{Items: rows})
	if err != nil {
		return err
	}
	p, err := PrepareList(b, d.w.r.rw)
	if err != nil {
		return err
	}
	if d.rows > 0 {
		d.size++ // the comma between two pages
	}
	d.rows, d.size = d.rows+len(rows), d.size+len(p.Body)-len(listHead)-len(listTail)
	if d.above() {
		d.pages = nil
		return nil
	}
	d.pages = append(d.pages, p.Body[len(listHead):len(p.Body)-len(listTail)])
	return nil
}

// above reports whether the document is above the bound of one, so that no Bastion reads it.
func (d *listDoc) above() bool { return d.size > d.w.r.b.o.DocumentBytes }

// close hands the document to the unit's writer, which holds it until the documents its rows name are written. One above the bound is left
// out, logged and counted.
func (d *listDoc) close() error {
	if d.above() {
		d.w.r.leaveOut(d.w, d.path, d.rows, d.size)
		return nil
	}
	body := append(make([]byte, 0, d.size), listHead...)
	for i, p := range d.pages {
		if i > 0 {
			body = append(body, ',')
		}
		body = append(body, p...)
	}
	body, d.pages = append(body, listTail...), nil
	return d.w.hold(&rendered{path: d.path.String(), body: body})
}

// withQuery adds one query parameter to a target.
func withQuery(target, key, value string) string {
	sep := "?"
	if strings.Contains(target, "?") {
		sep = "&"
	}
	return target + sep + url.QueryEscape(key) + "=" + url.QueryEscape(value)
}

// esc escapes one path segment of a target.
func esc(s string) string { return url.PathEscape(s) }

func firstBytes(b []byte, n int) []byte {
	if len(b) > n {
		return b[:n]
	}
	return b
}
