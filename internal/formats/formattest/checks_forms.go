package formattest

import (
	"bytes"
	"context"
	"maps"
	"net/http"
	"slices"

	"github.com/guided-traffic/quader/internal/authz"
	"github.com/guided-traffic/quader/internal/formats"
)

// The second half of check 12 (R-BAS-013, R-BAS-018, Q-BAS-37530): a document that differs when a request header a Bastion forwards
// differs names that header in Vary, in every form. A Bastion keeps one copy of a document per value of the headers Vary names, so it
// would hand a form chosen by a header that is not named there to a client that asked for another one.

// Form is a request header and its value by which a client asks for a form of a document.
type Form struct{ Header, Value string }

// inForm is a fixture whose Hosts build every GET and HEAD in the form.
func (fx Fixture) inForm(fm Form) Fixture {
	host := fx.Host
	fx.Host = func() HostOptions {
		var o HostOptions
		if host != nil {
			o = host()
		}
		o.Form = fm
		return o
	}
	return fx
}

// inEveryForm runs a check that judges what a document says once more per form of the fixture. A form every content case answers as the
// default is left out: the check has judged it. A failure names the form, and one the default form has word for word is not repeated.
func (r *run) inEveryForm(check func(*run)) {
	for _, name := range slices.Sorted(maps.Keys(r.fx.Forms)) {
		for _, v := range r.fx.Forms[name] {
			fm, res := Form{http.CanonicalHeaderKey(name), v}, Result{}
			if !r.changesADocument(fm) {
				continue
			}
			other := &run{f: r.f, fx: r.fx.inForm(fm), d: r.d, res: &res}
			func() {
				defer other.panicked()
				check(other)
			}()
			for _, msg := range res.Failures {
				if !slices.Contains(r.res.Failures, msg) {
					r.failf("asked with %s: %s: %s", fm.Header, fm.Value, msg)
				}
			}
		}
	}
}

// changesADocument reports whether a content case, asked again on the Host that served it, is answered otherwise in the form.
func (r *run) changesADocument(fm Form) bool {
	return slices.ContainsFunc(r.fx.Content, func(c ContentCase) bool {
		method, ok := readMethod(c)
		if !ok {
			return false
		}
		h := r.contentHost(c, false, nil)
		if !r.seeded(c, h) {
			return false
		}
		ask := func(mods ...func(*http.Request)) *Response {
			resp, err := h.Serve(context.Background(), method, c.Path, bytes.NewReader(c.Body), false, mods...)
			if err != nil {
				return nil // a case that matches no route is check 7's finding
			}
			return resp
		}
		def := ask()
		return def != nil && formDifference(def, ask(func(rq *http.Request) { rq.Header.Set(fm.Header, fm.Value) })) != ""
	})
}

// formAsk is one value of a forwarded request header the kit asks a document with.
type formAsk struct{ header, value string }

// generalForms are the values every format's documents are asked with: a page or JSON, a type no format knows, a coding, a checksum of a
// symbol file. The values only a format's own clients send are its fixture's (Fixture.Forms).
func generalForms() []formAsk {
	return []formAsk{
		{"Accept", "text/html"},
		{"Accept", "application/json"},
		{"Accept", "application/x-no-format-knows-this"},
		{"Accept-Encoding", "gzip"},
		{"Accept-Encoding", "identity"},
		{"Symbolchecksum", "SHA256:0000000000000000000000000000000000000000000000000000000000000000"},
	}
}

// unaskedHeaders are the forwarded headers no document is asked with, each with the reason why none can differ by it. Every other one is
// in generalForms or differs between the callers (callerHeaders); TestR_BAS_013_EveryForwardedHeaderIsVariedAskedWithOrListed holds it.
func unaskedHeaders() map[string]string {
	const edge = "read by the edge alone, for the challenge of a 401, which no Bastion keeps"
	return map[string]string{"Sec-Fetch-Dest": edge, "Sec-Fetch-Mode": edge}
}

// formAsks are the general values and those of the fixture, which must be of headers a Bastion forwards.
func (r *run) formAsks() []formAsk {
	asks := generalForms()
	for _, name := range slices.Sorted(maps.Keys(r.fx.Forms)) {
		header := http.CanonicalHeaderKey(name)
		if !slices.Contains(ForwardedHeaders(), header) {
			r.failf("Forms names %s, which a Bastion does not forward: a document must not differ by it", name)
			continue
		}
		if len(r.fx.Forms[name]) == 0 {
			r.failf("Forms names %s without a value", name)
		}
		for _, v := range r.fx.Forms[name] {
			if a := (formAsk{header, v}); !slices.Contains(asks, a) {
				asks = append(asks, a)
			}
		}
	}
	return asks
}

// forms asks for the document of a content case again as its first caller, once per value of asks with that one header changed, on the
// Host that served first. An answer that differs must be named by the header in Vary: in the first answer's, and in its own where a
// Bastion keeps it.
func (r *run) forms(h *Host, c ContentCase, method string, caller authz.Subject, first *Response, asks []formAsk) {
	named, star := varyNames(first.Result().Header)
	for _, a := range asks {
		rq, err := h.NewRequest(callerContext(caller), method, c.Path, bytes.NewReader(nil))
		if err != nil {
			r.failf("content case %q: %v", c.Name, err)
			return
		}
		rq.Subject = caller
		maps.Copy(rq.Header, headersFor(0, nil))
		rq.Header.Set(a.header, a.value)
		other := h.ServeRequest(rq, false)
		what := formDifference(first, other)
		if what == "" {
			continue
		}
		otherNamed, otherStar := varyNames(other.Result().Header)
		if !star && !named[a.header] {
			r.failFormVary(c, rq.Route, a, what, "the answer without it")
		}
		if keptByABastion(other.Code) && !otherStar && !otherNamed[a.header] {
			r.failFormVary(c, rq.Route, a, what, "the answer to it")
		}
	}
}

func (r *run) failFormVary(c ContentCase, rt *formats.Route, a formAsk, what, which string) {
	r.failf("content case %q (route %q, %s): %s with the request header %s: %s, and %s does not name %s in Vary; "+
		"a Bastion keeps one copy per value of the headers Vary names, so it would serve one client the form another asked for: name the header on every form",
		c.Name, rt.Name, rt.Kind, what, a.header, a.value, which, a.header)
}

// formDifference says how two answers differ in what check 12 compares, "" for equal ones.
func formDifference(a, b *Response) string {
	switch {
	case a.Code != b.Code:
		return "the status differs"
	case !bytes.Equal(a.Body.Bytes(), b.Body.Bytes()):
		return "the document differs"
	}
	for _, hd := range sharedHeaders() {
		if !equalStrings(a.Result().Header.Values(hd), b.Result().Header.Values(hd)) {
			return "the header " + hd + " differs"
		}
	}
	return ""
}
