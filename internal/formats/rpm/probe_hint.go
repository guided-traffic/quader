package rpm

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint (R-RPM-018, Q-RPM-63, ADR-329): the test asks the probe's repomd.xml, the preset's root below a preset's
// URL, <url>repodata/repomd.xml below any other. A hint fails the test's stage Format, and the screen says it in its language by the
// code (connection-test-words.ts).
//
//	a web page with 2xx ─▶ HintRootExpected: a site, not a tree or a root
//	404 or 410          ─▶ HintRootAbsent: the URL is no root (a tree's top is tested at a root only for a preset)
//	anything else       ─▶ none: repomd.xml is read in the stage Signature (remote_probe.go)
const (
	HintRootExpected = "rpm_root_expected"
	HintRootAbsent   = "rpm_root_absent"
)

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint reads the answer to the probe for what it says of the URL (R-RPM-018).
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	switch {
	case a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices && a.WebPage():
		return formats.ProbeHint{Code: HintRootExpected, Message: a.Address + " answered with a web page. An RPM remote's URL is the top of " +
			"a distribution's tree, such as https://dl.rockylinux.org/pub/rocky/, or a root, the folder that holds repodata/."}, true
	case a.Status == http.StatusNotFound || a.Status == http.StatusGone:
		return formats.ProbeHint{Code: HintRootAbsent, Message: a.Address + " is not there, so the URL is no root, the folder that holds " +
			"repodata/. The top of a tree is tested at one of its roots only for a preset: test the URL of a root below it."}, true
	}
	return formats.ProbeHint{}, false
}
