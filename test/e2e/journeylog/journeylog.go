// Package journeylog reads what the browser journey of the upgrade tests (web/e2e/upgrade/16-upgrade.spec.ts) prints beside Playwright's
// report, one event a line, and tells a failure of the machine's network from every other. It has no build tag, so that the rule is
// unit-tested without a cluster.
package journeylog

import "strings"

// The words the journey's lines start with. An address, <url>, stands there without its query.
const (
	PageLoad      = "PAGE-LOAD "      // <url>: the page asked for a document
	RequestFailed = "REQUEST-FAILED " // <network error> <method> <url>: a request ended without a whole answer
	ServerError   = "SERVER-ERROR "   // <status> <method> <url> <replica>: an answer of 500 or above
	AssetSkew     = "ASSET-SKEW "     // <url> <replica>: a 404 of a hashed asset
)

const (
	networkChanged = "net::ERR_NETWORK_CHANGED" // an interface or address of the machine changed, and the browser dropped its requests
	aborted        = "net::ERR_ABORTED"         // the page itself gave the request up, by loading the next document for one
)

// Causes are the lines of an iteration's output that name what its page met: every answer of 500 or above, every 404 of a hashed asset
// and every failed request the page did not give up itself.
func Causes(out string) []string {
	var causes []string
	for _, l := range lines(out) {
		if strings.HasPrefix(l, ServerError) || strings.HasPrefix(l, AssetSkew) || failure(l) != "" && failure(l) != aborted {
			causes = append(causes, l)
		}
	}
	return causes
}

// NetworkChanged reports whether the only thing the page of a failed iteration met is that the machine's network changed under the
// browser: the document it stopped on, or what that document loads, failed with that error, and in the whole iteration no request
// failed with another, no answer was 500 or above and no hashed asset was missing. A change an earlier document survived is no cause.
func NetworkChanged(out string) bool {
	met := false
	for _, l := range lines(out) {
		if strings.HasPrefix(l, PageLoad) {
			met = false
		}
		if strings.HasPrefix(l, ServerError) || strings.HasPrefix(l, AssetSkew) {
			return false
		}
		switch failure(l) {
		case "", aborted:
		case networkChanged:
			met = true
		default:
			return false
		}
	}
	return met
}

// failure is the network error of a REQUEST-FAILED line, "" for any other line.
func failure(line string) string {
	rest, ok := strings.CutPrefix(line, RequestFailed)
	if !ok {
		return ""
	}
	err, _, _ := strings.Cut(rest, " ")
	return err
}

func lines(out string) []string {
	ls := strings.Split(out, "\n")
	for i, l := range ls {
		ls[i] = strings.TrimSpace(l)
	}
	return ls
}
