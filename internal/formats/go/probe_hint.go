package gomod

import (
	"mime"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint (R-GO-013, ADR-329): the test asks <url>golang.org/x/mod/@v/list (probePath) and reads at most 64 KiB of
// the answer. The common mistake is a web site's address where GOPROXY's is meant; and a proxy of private modules rightly holds no
// golang.org/x/mod, which its plain-text 404 says, so its failed test names no wrong address. The verdict stays what the status says; the
// hint is a sentence beside it, which the screen says in its language by the code (upstream-test-words.ts).
//
//	a web page with 2xx, 404 or 410 ─▶ HintProxyExpected: the address is a web site, not a module proxy
//	404 or 410 in text/plain        ─▶ HintPrivateProxy: a module proxy without the public module
//	a list, a refusal, a 5xx        ─▶ none: a refusal of the credential and a server's failure say nothing of the address
const (
	HintProxyExpected = "go_proxy_expected"
	HintPrivateProxy  = "go_proxy_private"
)

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint reads the answer to the upstream test's probe of a Go remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	judged := (a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices) || absent
	switch {
	case judged && a.WebPage():
		return formats.ProbeHint{Code: HintProxyExpected, Message: a.Address + " answered with a web page. A module proxy's URL is " +
			"what GOPROXY takes, such as https://proxy.golang.org/."}, true
	case absent && plainText(a.ContentType):
		return formats.ProbeHint{Code: HintPrivateProxy, Message: a.Address + " answered as a module proxy that does not hold " +
			"golang.org/x/mod, which is expected of a proxy of private modules."}, true
	}
	return formats.ProbeHint{}, false
}

// plainText reports whether a media type is text/plain, the type a module proxy answers its lists and absences with.
func plainText(contentType string) bool {
	t, _, err := mime.ParseMediaType(contentType)
	return err == nil && t == "text/plain"
}
