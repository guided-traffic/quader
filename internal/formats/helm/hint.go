package helm

import (
	"bytes"
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint (R-HELM-014, Q-HELM-18, ADR-329): the test asks <url>index.yaml (the descriptor's ProbePath) and reads at
// most 64 KiB of the answer. The common mistake is a chart repository's site, a GitHub Pages page, instead of the folder of its index:
// such a URL answers 404 or a page for a browser. The verdict stays what the status says; the hint is a sentence beside it.
//
//	404, or a web page with 2xx  ─▶ hintIndexExpected: the URL is not the folder of an index.yaml
//	2xx, neither YAML nor JSON   ─▶ hintNoIndex: the answer is no chart repository's index
//	an index, a refusal, a 5xx   ─▶ none: a refusal of the credential and a server's failure say nothing of the address
//
// The codes join the API's enum of UpstreamTestResult.hint.code, and the method ProbeHint the remote adapter, with the screen's sentence
// for each (Q-HELM-33).
const (
	hintIndexExpected = "helm_index_expected"
	hintNoIndex       = "helm_index_unreadable"
)

// indexHint reads the answer to the upstream test's probe of a Helm remote.
func indexHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	ok2xx := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	switch {
	case a.Status == http.StatusNotFound || (ok2xx && a.WebPage()):
		return formats.ProbeHint{Code: hintIndexExpected, Message: a.Address + " is no index.yaml. A chart repository's URL is the folder " +
			"of its index.yaml, as helm repo add takes it."}, true
	case ok2xx && !looksLikeIndex(a.Body):
		return formats.ProbeHint{Code: hintNoIndex, Message: a.Address + " answered, but not with a chart repository's index."}, true
	}
	return formats.ProbeHint{}, false
}

// looksLikeIndex reports whether the start of an answer is an index Helm reads: a JSON object, or YAML whose first key is one of an
// index's top-level keys or that names apiVersion at the start of a line. Comments, blank lines and a document marker are passed over.
func looksLikeIndex(body []byte) bool {
	body = bytes.TrimPrefix(body, []byte("\xef\xbb\xbf"))
	if t := bytes.TrimSpace(body); len(t) > 0 && t[0] == '{' {
		return true
	}
	first := true
	for line := range bytes.Lines(body) {
		line = bytes.TrimRight(line, "\r\n")
		if bytes.HasPrefix(line, []byte("apiVersion:")) {
			return true
		}
		t := bytes.TrimSpace(line)
		if !first || len(t) == 0 || t[0] == '#' || bytes.Equal(t, []byte("---")) {
			continue
		}
		first = false
		for _, k := range []string{"entries:", "generated:", "serverInfo:"} {
			if bytes.HasPrefix(line, []byte(k)) {
				return true
			}
		}
	}
	return false
}
