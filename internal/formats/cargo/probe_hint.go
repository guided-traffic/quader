package cargo

import (
	"net/http"
	"net/url"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint (R-CARGO-018, ADR-329): the test asks <url>config.json (probePath) and reads at most 64 KiB of the answer.
// A sparse index answers a JSON object with a dl. The common mistakes are crates.io's web site, and the git index Cargo read before sparse
// indexes, whose address is still in many configurations. A refusal is the stage Credential's (login_required, credential_refused) and a
// plain 404 the stage Format's probe_not_found, so neither gets a hint of its own (Q-CARGO-50). A hint fails the test's stage Format, and
// the screen says it in its language by the code (connection-test-words.ts).
//
//	an address of a git index (…/crates.io-index, a .git repository) ─▶ HintGitIndex
//	a web page with 2xx, 404 or 410                                   ─▶ HintSparseIndexExpected
//	2xx that is no config.json with a dl                              ─▶ HintConfigUnreadable
//	config.json, a refusal, a plain 404, a 5xx                        ─▶ none
const (
	HintSparseIndexExpected = "cargo_sparse_index_expected"
	HintGitIndex            = "cargo_git_index"
	HintConfigUnreadable    = "cargo_config_unreadable"
)

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint reads the answer to the upstream test's probe of a Cargo remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	success := a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices
	if success && !a.Cut && !a.WebPage() {
		if _, err := parseConfig(a.Body); err == nil {
			return formats.ProbeHint{}, false
		}
	}
	absent := a.Status == http.StatusNotFound || a.Status == http.StatusGone
	switch {
	case (success || absent) && gitIndex(a.Address):
		return formats.ProbeHint{Code: HintGitIndex, Message: a.Address + " is in a git index. Quader reads sparse indexes only: " +
			"crates.io's is https://index.crates.io/."}, true
	case (success || absent) && a.WebPage():
		return formats.ProbeHint{Code: HintSparseIndexExpected, Message: a.Address + " answered with a web page. A sparse index's URL is " +
			`what Cargo's index = "sparse+…" takes, such as https://index.crates.io/.`}, true
	case success:
		return formats.ProbeHint{Code: HintConfigUnreadable, Message: a.Address + " answered, but not with a sparse index's config.json, " +
			"which names dl."}, true
	}
	return formats.ProbeHint{}, false
}

// gitIndex reports whether the probe's address lies in a git index: the folder that holds config.json is a .git repository or is named
// crates.io-index, as crates.io's git index on GitHub and its mirrors are.
func gitIndex(address string) bool {
	u, err := url.Parse(address)
	if err != nil {
		return false
	}
	dir := strings.TrimSuffix(strings.TrimSuffix(u.Path, FileConfig), "/")
	last := strings.ToLower(dir[strings.LastIndexByte(dir, '/')+1:])
	return strings.HasSuffix(last, ".git") || last == "crates.io-index"
}
