package pub

import (
	"net/http"
	"net/url"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// probeListingOf is a listing of meta in pub.dev's form [V-live]: name, latest, then the versions, oldest first, each with its pubspec
// and its archive on host.
func probeListingOf(host string, versions ...string) []byte {
	entry := func(v string) string {
		return `{"version":"` + v + `","pubspec":{"name":"meta","version":"` + v + `","environment":{"sdk":"^3.5.0"}},"archive_url":"` + host +
			`api/archives/meta-` + v + `.tar.gz","archive_sha256":"` + strings.Repeat("ab", 32) + `","published":"2026-12-01T10:00:00.000Z"}`
	}
	entries := make([]string, len(versions))
	for i, v := range versions {
		entries[i] = entry(v)
	}
	latest := `"latest":` + entry(versions[len(versions)-1]) + `,`
	return []byte(`{"name":"meta",` + latest + `"versions":[` + strings.Join(entries, ",") + `]}`)
}

// reaches is a repository's host rule over the hosts it may reach, as the stage Format hands it (Q-ARCH-1384).
func reaches(hosts ...string) func(*url.URL) bool {
	return func(u *url.URL) bool { return u.Scheme == "https" && slices.Contains(hosts, u.Hostname()) }
}

// TestR_PUB_017_TheHintNamesAHostedURLAndTheArchiveHost: a site's page gives the hint that a hosted URL is what PUB_HOSTED_URL takes, a
// 404 of meta's listing that the upstream holds no meta (H-4320), an answer that is no listing of meta with a version and its archive's
// address that it is none, and a listing whose archives are on a host the repository may not reach that the host is to be added; pub.dev's
// listing cut at 64 KiB, one whose archive host is an extra host, a refusal and a server's failure give none (R-PUB-017, Q-PUB-22). Unit,
// microseconds; bodies of a few hundred bytes, the cut listing 4 KiB.
func TestR_PUB_017_TheHintNamesAHostedURLAndTheArchiveHost(t *testing.T) {
	const probe = "https://pub.example.com/api/packages/meta"
	page := []byte("<!DOCTYPE html><html><body>meta | Dart package</body></html>")
	whole := probeListingOf("https://pub.example.com/", "1.0.0", "1.17.0", "1.19.0")
	many := make([]string, 60)
	for i := range many {
		many[i] = "1." + strconv.Itoa(i) + ".0"
	}
	cut := probeListingOf("https://pub.example.com/", many...)[:4096]
	cdn := probeListingOf("https://cdn.example.net/", "1.19.0")
	plain := probeListingOf("http://pub.example.com/", "1.19.0")
	ours := reaches("pub.example.com")
	cases := []struct {
		name string
		a    formats.ProbeAnswer
		code string
	}{
		{"meta's page on pub.dev", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "text/html; charset=utf-8", Body: page}, HintHostedURLExpected},
		{"a site's 404 page", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "text/html", Body: page}, HintHostedURLExpected},
		{"pub.dev's 404 of an unknown package", formats.ProbeAnswer{Address: probe, Status: http.StatusNotFound, ContentType: "application/xml", Body: []byte("<?xml version='1.0'?><Error/>")}, HintPackageAbsent},
		{"a 410", formats.ProbeAnswer{Address: probe, Status: http.StatusGone}, HintPackageAbsent},
		{"a listing without versions", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: []byte(`{"name":"meta","versions":[]}`), MayReach: ours}, HintListingUnreadable},
		{"a listing without archive_url", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: []byte(`{"name":"meta","versions":[{"version":"1.0.0","archive_url":"/meta-1.0.0.tar.gz"}]}`)}, HintListingUnreadable},
		{"the listing of another package", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: []byte(strings.Replace(string(whole), `"name":"meta"`, `"name":"http"`, 1))}, HintListingUnreadable},
		{"JSON of another kind", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: "application/json", Body: []byte(`["meta"]`)}, HintListingUnreadable},
		{"archives on a host the repository may not reach", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: cdn, MayReach: ours}, HintArchiveHostNotAllowed},
		{"archives over plain http", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: plain, MayReach: ours}, HintArchiveHostNotAllowed},
		{"archives on an extra host", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: cdn, MayReach: reaches("pub.example.com", "cdn.example.net")}, ""},
		{"pub.dev's listing", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: `application/json; charset="utf-8"`, Body: whole, MayReach: ours}, ""},
		{"pub.dev's listing cut at the test's bound", formats.ProbeAnswer{Address: probe, Status: http.StatusOK, ContentType: mediaAPI, Body: cut, Cut: true, MayReach: ours}, ""},
		{"a refusal", formats.ProbeAnswer{Address: probe, Status: http.StatusUnauthorized, ContentType: "text/html", Body: page}, ""},
		{"a server's failure", formats.ProbeAnswer{Address: probe, Status: http.StatusBadGateway, ContentType: "text/html", Body: page}, ""},
	}
	for _, c := range cases {
		h, ok := remoteAdapter{}.ProbeHint(c.a)
		switch {
		case c.code == "" && ok:
			t.Errorf("%s: hint %+v, want none", c.name, h)
		case c.code != "" && (!ok || h.Code != c.code || !strings.HasPrefix(h.Message, c.a.Address+" ")):
			t.Errorf("%s: hint %+v %v, want %s with a sentence that names the address", c.name, h, ok, c.code)
		}
	}
	if h, _ := (remoteAdapter{}).ProbeHint(cases[8].a); !strings.Contains(h.Message, "add cdn.example.net to its extra hosts") {
		t.Errorf("the foreign host's sentence %q does not name the host to add", h.Message)
	}
	if h, _ := (remoteAdapter{}).ProbeHint(cases[9].a); !strings.Contains(h.Message, "plain http") {
		t.Errorf("the plain http's sentence %q does not say so", h.Message)
	}
}

// TestR_PUB_017_TheStageFormatNamesTheNewestVersionAndTheArchiveHost: a listing of meta the hint passed names its latest, the number of its
// versions where the answer came whole, and the host of its archives; the probe path is meta's listing (R-PUB-017, Q-PUB-22). Unit,
// microseconds.
func TestR_PUB_017_TheStageFormatNamesTheNewestVersionAndTheArchiveHost(t *testing.T) {
	if d := New().Descriptor(); d.ProbePath != "api/packages/meta" {
		t.Errorf("the probe path %q, want api/packages/meta", d.ProbePath)
	}
	facts := func(body []byte, cut bool) []string {
		var out []string
		for _, f := range (remoteAdapter{}).ProbeFacts(formats.ProbeAnswer{Address: "https://pub.dev/api/packages/meta", Status: http.StatusOK, Body: body, Cut: cut}) {
			out = append(out, f.Name+"="+f.Value)
		}
		return out
	}
	whole := probeListingOf("https://pub.dev/", "1.0.0", "1.19.0", "1.17.0")
	if got, want := facts(whole, false), []string{"latest=1.17.0", "versions=3", "archiveHost=pub.dev"}; !slices.Equal(got, want) {
		t.Errorf("a whole listing: facts %q, want %q", got, want)
	}
	noLatest := []byte(strings.Replace(string(whole), `"latest":`, `"other":`, 1))
	if got, want := facts(noLatest, false), []string{"latest=1.19.0", "versions=3", "archiveHost=pub.dev"}; !slices.Equal(got, want) {
		t.Errorf("a listing without latest: facts %q, want %q", got, want)
	}
	if got, want := facts(whole[:len(whole)-40], true), []string{"latest=1.17.0", "archiveHost=pub.dev"}; !slices.Equal(got, want) {
		t.Errorf("a cut listing: facts %q, want %q", got, want)
	}
}
