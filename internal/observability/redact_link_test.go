package observability

import (
	"strings"
	"testing"
)

// TestR_STOR_113_ALinkInAPathIsRedacted: the link of a file travels in the path of its route (storage.md R-STOR-113), so the scrubber
// of the request log, the spans and the audit details hides it there as it hides every token, and keeps its public hint and the
// file's name readable.
func TestR_STOR_113_ALinkInAPathIsRedacted(t *testing.T) {
	const link = "qdr_lnk_000000000000000000000000000000000000000000005aUGf"
	for _, in := range []string{
		"/files/-/" + link + "/installer-2.4.1.msi",
		"/files/-/" + link + "/installer-2.4.1.msi?stats=false",
		"https://quader.example.com/files/-/" + link + "/a%20b.tar.gz",
	} {
		got := Scrub(in)
		if strings.Contains(got, link[8:]) || !strings.Contains(got, "/files/-/qdr_lnk_"+RedactedValue+"/") {
			t.Errorf("Scrub(%q) = %q", in, got)
		}
	}
	if got := Scrub("qdr_lnk_7Hq2"); got != "qdr_lnk_7Hq2" {
		t.Errorf("the hint was redacted: %q", got)
	}
}
