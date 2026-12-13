package maven

import (
	"net/http"

	"github.com/guided-traffic/quader/internal/formats"
)

// The connection test's hint (R-MVN-015, ADR-329): the test asks <url>org/apache/maven/apache-maven/maven-metadata.xml (probePath; a
// preset may name its own, Q-MVN-33) and reads at most 64 KiB of the answer. A Maven repository answers a document with XML and an
// absence with a 404 whose page says nothing (Maven Central's is text/html), so only a web page answered with success tells a web site; an
// absence says that the address is not the repository's root folder or that the repository does not mirror Maven Central. The verdict
// stays what the status says; the hint is a sentence beside it, which the screen says in its language by the code (upstream-test-words.ts).
//
//	a web page with 2xx  ─▶ HintRepositoryExpected: the address is a web site, not a Maven repository
//	404 or 410           ─▶ HintProbeAbsent: not the root folder, or a repository without Maven Central's artifacts
//	a document, a refusal, a 5xx ─▶ none: a refusal of the credential and a server's failure say nothing of the address
const (
	HintRepositoryExpected = "maven_repository_expected"
	HintProbeAbsent        = "maven_probe_absent"
)

var _ formats.ProbeHinter = remoteAdapter{}

// ProbeHint reads the answer to the upstream test's probe of a Maven remote.
func (remoteAdapter) ProbeHint(a formats.ProbeAnswer) (formats.ProbeHint, bool) {
	switch {
	case a.Status >= http.StatusOK && a.Status < http.StatusMultipleChoices && a.WebPage():
		return formats.ProbeHint{Code: HintRepositoryExpected, Message: a.Address + " answered with a web page. A Maven repository's URL is " +
			"the folder its group folders start in, such as https://repo.maven.apache.org/maven2/."}, true
	case a.Status == http.StatusNotFound || a.Status == http.StatusGone:
		return formats.ProbeHint{Code: HintProbeAbsent, Message: a.Address + " is not there. Either the URL is not the folder a Maven " +
			"repository's group folders start in, or the repository holds only its own artifacts and none of Maven Central's."}, true
	}
	return formats.ProbeHint{}, false
}
