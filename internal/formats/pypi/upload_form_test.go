package pypi

import (
	"bytes"
	"context"
	"io"
	"net/http"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/formattest"
)

// endless is a body that says first and then repeats again until 8 MiB were read, where a test that lost its bound ends.
type endless struct {
	first, again string
	rest         string
	read         int64
}

func (e *endless) Read(p []byte) (int, error) {
	if e.read == 0 {
		e.rest = e.first
	}
	if e.rest == "" {
		e.rest = e.again
	}
	if e.read > 8<<20 {
		return 0, io.EOF
	}
	n := copy(p, e.rest)
	e.rest = e.rest[n:]
	e.read += int64(n)
	return n, nil
}

// send posts a form whose length is not announced.
func send(h *formattest.Host, contentType string, body io.Reader) (*formattest.Response, error) {
	return h.Serve(context.Background(), http.MethodPost, "", body, false, func(r *http.Request) {
		r.Header.Set("Content-Type", contentType)
		r.ContentLength = -1
	})
}

// TestR_PYPI_009_AFormWithoutEndIsBounded: everything of an upload's body that is no byte of its file counts against one budget, 128 KiB
// here: parts without a name Quader knows, a known field sent again and again, a part's header (64 KiB of it) and what is left of a
// part that was refused; a form of many short fields with its file passes. Milliseconds; no body is read past the budget and the upload
// limit of 4 KiB.
func TestR_PYPI_009_AFormWithoutEndIsBounded(t *testing.T) {
	const budget, upload = 128 << 10, 4 << 10
	part := func(disposition string) string {
		return "--b\r\nContent-Disposition: form-data; " + disposition + "\r\n\r\n"
	}
	text := strings.Repeat("x", 1<<10)
	host := func() *formattest.Host {
		o := hostOptions()
		o.MaxUpload = upload
		f := New()
		f.formBytes = budget
		return formattest.NewHost(f, o)
	}
	for name, c := range map[string]struct {
		body   *endless
		status int
		code   string
	}{
		"empty unknown parts":        {&endless{again: part(`name="x"`) + "\r\n"}, 413, errs.CodeTooLarge},
		"a known field again":        {&endless{again: part(`name="name"`) + "six\r\n"}, 413, errs.CodeTooLarge},
		"an unknown field":           {&endless{first: part(`name="x"`), again: text}, 413, errs.CodeTooLarge},
		"a part's header":            {&endless{first: part(`name="name"`) + "six\r\n--b\r\nX-A: ", again: text}, 400, errs.CodeInvalid},
		"many lines of a header":     {&endless{first: "--b\r\n", again: "X-A: b\r\n"}, 400, errs.CodeInvalid},
		"a preamble":                 {&endless{again: text}, 400, errs.CodeInvalid},
		"a known field":              {&endless{first: part(`name="name"`), again: text}, 400, errs.CodeInvalid},
		"attestations":               {&endless{first: part(`name="attestations"`), again: text}, 413, errs.CodeTooLarge},
		"a file past the limit":      {&endless{first: part(`name="content"; filename="a.whl"`), again: text}, 413, errs.CodeTooLarge},
		"a form that follows a file": {&endless{first: part(`name="content"; filename="a.whl"`) + "x\r\n", again: part(`name="x"`) + "\r\n"}, 413, errs.CodeTooLarge},
	} {
		r, err := send(host(), "multipart/form-data; boundary=b", c.body)
		wantAnswer(t, r, err, c.status, c.code)
		// The parser reads ahead in its own buffer of a few KiB while the file is read.
		if c.body.read > budget+upload+8<<10 {
			t.Errorf("%s: %d bytes were read", name, c.body.read)
		}
	}

	data := wheelOf("six", "1.17.0", "x")
	fields := twineForm("six", "1.17.0", sixWheel, data)
	for range 1000 {
		fields = append(fields, field{"requires_dist", "a"})
	}
	ct, body := multipartOf(fields, sixWheel, data)
	if len(body)-len(data) > budget || len(data) > upload {
		t.Fatalf("the form has %d bytes, its file %d", len(body)-len(data), len(data))
	}
	if r, err := send(host(), ct, bytes.NewReader(body)); err != nil || r.Code != http.StatusOK {
		t.Errorf("a form of %d fields: %v %d %s", len(fields), err, r.Code, r.Body.String())
	}
}

// TestR_PYPI_009_AnUploadIsDecidedBeforeItsFileIsKept: a form that names its project and version before the file is decided before the
// file is spooled, on the paths and with the ownership the upload is decided on; one that sends the file first is refused after it. A
// permitted upload decides each path once, wherever the fields stand. Milliseconds; a wheel of a few hundred bytes.
func TestR_PYPI_009_AnUploadIsDecidedBeforeItsFileIsKept(t *testing.T) {
	data := wheelOf("six", "1.17.0", "x")
	fields := twineForm("six", "1.17.0", sixWheel, data)
	ct, first := multipartOf(fields, sixWheel, data)
	last := contentFirst(t, first)
	path := FilePath("six", sixWheel)
	refused := func() error { return errs.E(errs.Forbidden, errs.CodeForbidden, "Not yours.") }
	without := func(p string) formattest.HostOptions {
		o := hostOptions()
		o.Allow = func(t formats.Target) error {
			if t.Path == p {
				return refused()
			}
			return nil
		}
		return o
	}
	owned := hostOptions()
	owned.Precheck = func(formats.Target, formats.OwnershipWrite) error { return refused() }
	for name, o := range map[string]formattest.HostOptions{
		"no deploy on the file": without(path), "no deploy on its metadata": without(MetadataPath("six", sixWheel)), "a project of others": owned,
	} {
		for order, body := range map[string][]byte{"name first": first, "file first": last} {
			h := formattest.NewHost(New(), o)
			r, err := post(h, ct, body)
			wantAnswer(t, r, err, 403, errs.CodeForbidden)
			if kept := h.SpooledBytes() > 0; kept != (order == "file first") {
				t.Errorf("%s, %s: %d bytes spooled", name, order, h.SpooledBytes())
			}
		}
	}
	for name, body := range map[string][]byte{"name first": first, "file first": last} {
		h := newHost()
		r, err := post(h, ct, body)
		if err != nil || r.Code != http.StatusOK {
			t.Fatalf("%s: %v %d %s", name, err, r.Code, r.Body.String())
		}
		var got []string
		for _, d := range h.Decisions() {
			got = append(got, d.Path)
		}
		if want := []string{path, MetadataPath("six", sixWheel)}; !slices.Equal(got, want) {
			t.Errorf("%s: decided %q, want %q", name, got, want)
		}
	}

	// The refusal reads no more of the file than the form's budget, and a wrong name is found before the file too.
	f := New()
	f.formBytes = 128 << 10
	for name, c := range map[string]struct {
		version string
		status  int
		code    string
	}{"no deploy": {"1.17.0", 403, errs.CodeForbidden}, "another version": {"1.18.0", 400, errs.CodeInvalidFilename}} {
		head, _, _ := strings.Cut(string(first), string(data))
		body := &endless{first: strings.Replace(head, "\r\n1.17.0\r\n", "\r\n"+c.version+"\r\n", 1), again: strings.Repeat("x", 1<<10)}
		h := formattest.NewHost(f, without(path))
		r, err := send(h, ct, body)
		wantAnswer(t, r, err, c.status, c.code)
		if h.SpooledBytes() != 0 || body.read > f.formBytes {
			t.Errorf("%s: %d bytes spooled, %d read", name, h.SpooledBytes(), body.read)
		}
	}
}

// contentFirst is a form of multipartOf with its file before its fields.
func contentFirst(t *testing.T, body []byte) []byte {
	t.Helper()
	at := bytes.LastIndex(body, []byte("\r\n--"+string(body[2:bytes.IndexByte(body, '\r')])+"\r\n"))
	end := bytes.LastIndex(body, []byte("\r\n--"))
	if at < 0 || end <= at {
		t.Fatal("no form with a file at its end")
	}
	return slices.Concat(body[at+2:end+2], body[:at], body[end:])
}
