package gui

import (
	"bytes"
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"
	"unsafe"

	"github.com/guided-traffic/quader/internal/bastion/catalogue"
	"github.com/guided-traffic/quader/internal/bastion/guard"
	"github.com/guided-traffic/quader/internal/bastion/iface"
	"github.com/guided-traffic/quader/internal/statusbadge"
)

// The status badges at a Bastion (api-and-ui.md R-API-087) against the reader in memory of gui_test.go: every case runs in
// microseconds, the pictures are the renderer's (about 1 to 2.5 KB each), the documents a few hundred bytes.

const badgeAt = "/ui/data/v1/projects/acme/repositories/npm/badges/"

// The signature set in use and the bounds of the rescan, as the catalogue's state carries them; a check made with today's set is current.
const (
	todaySet   = "main-63.daily-28201.bytecode-339"
	todayBuilt = "2026-11-26T06:00:00Z"
)

// badgeReader is the reader of gui_test.go with @acme/ui's summary as a list's row keeps it (B · 4 Medium, a clean check under today's
// set, verified publicly), its newest version 1.1.0 and the pinned 1.0.0 (D · 2 Critical in acme/npm, checked 16 days before today's
// set, an invalid signature), today's set in the catalogue's state, and a generic file found to be infected.
func badgeReader() *reader {
	r := newReader()
	r.pkgs[0].Summary = json.RawMessage(`{"id":"` + pkgID + `","name":"@acme/ui","latestVersion":"1.1.0","signature":"verified_public",
		"vulnerabilityGrade":{"grade":"B","repository":"acme/npm","state":"checked","open":{"critical":0,"high":0,"medium":4,"low":1,"none":0,"unknown":0}},
		"malware":{"state":"clean","files":1,"released":false,"database":"` + todaySet + `","databaseBuiltAt":"` + todayBuilt + `"}}`)
	v := "packages/" + pkgID + "/versions/"
	r.docs["state"] = []byte(`{"malware":{"version":"` + todaySet + `","builtAt":"` + todayBuilt + `","scanner":"malware-scanner-clamav","cycleDays":7,"overdueAfterDays":7}}`)
	r.docs[v+"1.1.0"] = []byte(`{"version":"1.1.0","malware":{"state":"clean","files":1},"signatures":{"state":"verified_public"}}`)
	r.docs[v+"1.0.0"] = []byte(`{"version":"1.0.0","malware":{"state":"clean","files":1},"signatures":{"state":"invalid"}}`)
	r.docs[v+"1.0.0/state"] = []byte(`{"times":{"version":{"/malware/database":"main-60.daily-27000.bytecode-330","/malware/databaseBuiltAt":"2026-11-10T06:00:00Z"}}}`)
	r.docs[v+"1.0.0/vulnerabilities"] = []byte(`{"repositories":[
		{"repository":"acme/npm","grade":{"grade":"D","state":"checked","open":{"critical":2,"high":1}}},
		{"repository":"upstream/npmjs","grade":{"grade":"E","state":"checked","open":{"critical":9}}}]}`)
	r.docs["files/tools/downloads/file/tools/agent.tar.gz"] = []byte(`{"path":"tools/agent.tar.gz","kind":"file",
		"malware":{"state":"infected","database":"` + todaySet + `","databaseBuiltAt":"` + todayBuilt + `"},"signatures":{"state":"none"}}`)
	return r
}

// newest are the states of @acme/ui's newest version, as the main installation's badge reads them.
func newest() map[statusbadge.Check]statusbadge.State {
	return map[statusbadge.Check]statusbadge.State{
		statusbadge.CheckVulnerabilities: statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "B", State: "checked", Open: statusbadge.Counts{Medium: 4, Low: 1}}),
		statusbadge.CheckMalware:         statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeCurrent}),
		statusbadge.CheckSignature:       statusbadge.Signature("verified_public", ""),
	}
}

// TestR_API_087_ABastionAnswersABadgeFromItsCatalogueAlone: the newest version's three badges are the renderer's pictures of the states
// the repository's index entry and the version's document hold, byte for byte the main installation's for the same states, in both
// forms, with the headers that let another site load and keep them; If-None-Match answers 304, HEAD the headers. A second request reads
// nothing of the catalogue; the next round of the catalogue (its confirmation) reads the address once more.
func TestR_API_087_ABastionAnswersABadgeFromItsCatalogueAlone(t *testing.T) {
	r := badgeReader()
	h := newGUI(t, r, nil)
	for c, s := range newest() {
		want := statusbadge.Render(s)
		svg := do(h, http.MethodGet, badgeAt+string(c)+".svg?package=@acme/ui")
		if svg.Code != 200 || !bytes.Equal(svg.Body.Bytes(), want.SVG) {
			t.Fatalf("%s: %d %.200s, want the picture of %q", c, svg.Code, svg.Body, s.Words)
		}
		for k, v := range map[string]string{
			"Content-Type": "image/svg+xml", "Cache-Control": "public, max-age=300", "Cross-Origin-Resource-Policy": "cross-origin",
			"Access-Control-Allow-Origin": "*", "X-Robots-Tag": "noindex", "ETag": want.SVGETag, "Content-Security-Policy": dataCSP,
			"X-Content-Type-Options": "nosniff", "Referrer-Policy": "no-referrer",
		} {
			if got := svg.Header().Get(k); got != v {
				t.Errorf("%s: %s is %q, want %q", c, k, got, v)
			}
		}
		if doc := do(h, http.MethodGet, badgeAt+string(c)+".json?package=@acme/ui"); !bytes.Equal(doc.Body.Bytes(), want.JSON) ||
			doc.Header().Get("Content-Type") != "application/json" {
			t.Errorf("%s.json: %s %s", c, doc.Header().Get("Content-Type"), doc.Body)
		}
		if nm := do(h, http.MethodGet, badgeAt+string(c)+".svg?package=@acme/ui", "If-None-Match", want.SVGETag); nm.Code != 304 || nm.Body.Len() != 0 {
			t.Errorf("%s: the validator answers %d", c, nm.Code)
		}
		if hd := do(h, http.MethodHead, badgeAt+string(c)+".svg?package=@acme/ui"); hd.Code != 200 || hd.Body.Len() != 0 || hd.Header().Get("ETag") != want.SVGETag {
			t.Errorf("%s: HEAD %d %d", c, hd.Code, hd.Body.Len())
		}
	}
	reads := r.reads
	do(h, http.MethodGet, badgeAt+"malware.svg?package=@acme/ui")
	if r.reads != reads {
		t.Errorf("a kept address read the catalogue %d times", r.reads-reads)
	}
	r.state.ConfirmedAt = r.state.ConfirmedAt.Add(10 * time.Second)
	do(h, http.MethodGet, badgeAt+"malware.svg?package=@acme/ui")
	if r.reads == reads {
		t.Error("the next round of the catalogue read nothing again")
	}
	if other := do(h, http.MethodGet, "/ui/data/v1/state"); other.Header().Get("Cross-Origin-Resource-Policy") != "same-origin" ||
		other.Header().Get("Access-Control-Allow-Origin") != "" || other.Header().Get("Cache-Control") != "no-cache" {
		t.Errorf("another address of the web interface changed: %v", other.Header())
	}
}

// TestR_API_087_ABastionReadsAPinnedVersionAndAFile: a pinned version's grade is the repository's own from the version's findings, its
// check's class follows from the set its state names (16 days before today's, overdue at 7 + 7 days), its signature from its document;
// a generic file reads its description. A new set in the catalogue's state turns the newest version's check due at the next round,
// without a new document of the version.
func TestR_API_087_ABastionReadsAPinnedVersionAndAFile(t *testing.T) {
	r := badgeReader()
	h := newGUI(t, r, nil)
	words := func(path string) string {
		t.Helper()
		var doc struct {
			Message string `json:"message"`
		}
		rec := do(h, http.MethodGet, path)
		if err := json.Unmarshal(rec.Body.Bytes(), &doc); err != nil || rec.Code != 200 {
			t.Fatalf("%s: %d %s", path, rec.Code, rec.Body)
		}
		return doc.Message
	}
	for path, want := range map[string]string{
		badgeAt + "vulnerabilities.json?package=@acme/ui&version=1.0.0":                                         "D · 2 Critical",
		badgeAt + "malware.json?package=@acme/ui&version=1.0.0":                                                 "Checked · recheck overdue",
		badgeAt + "signature.json?package=@acme/ui&version=1.0.0":                                               "Invalid signature",
		"/ui/data/v1/projects/tools/repositories/downloads/badges/malware.json?path=tools/agent.tar.gz":         "Malware",
		"/ui/data/v1/projects/tools/repositories/downloads/badges/vulnerabilities.json?path=tools/agent.tar.gz": "N/A · Not scanned",
	} {
		if got := words(path); got != want {
			t.Errorf("%s says %q, want %q", path, got, want)
		}
	}
	r.docs["state"] = []byte(`{"malware":{"version":"main-64","builtAt":"2026-12-04T06:00:00Z","cycleDays":7,"overdueAfterDays":7}}`)
	r.state.ConfirmedAt = r.state.ConfirmedAt.Add(10 * time.Second)
	if got := words(badgeAt + "malware.json?package=@acme/ui"); got != "Checked" {
		t.Errorf("under a set 8 days newer the newest version's check says %q", got)
	}
	if got := statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeDue}); got.Tone != statusbadge.ToneOK {
		t.Errorf("a due check is %s, the web's green", got.Tone)
	}
}

// TestR_SIG_079_ABastionsBadgeSaysWhyASignatureIsNotTrusted: a version's and a file's document carry the reason beside the state
// untrusted, and the badge says it in the main installation's words (R-SIG-079, Q-SIG-8370). Microseconds, documents of 100 bytes.
func TestR_SIG_079_ABastionsBadgeSaysWhyASignatureIsNotTrusted(t *testing.T) {
	for reason, words := range map[string]string{
		"signer_unknown": "Signed · signer not trusted", "signer_blocked": "Signed · signer blocked", "expired": "Signed · expired",
	} {
		r := badgeReader()
		member := `"signatures":{"state":"untrusted","untrustedReason":"` + reason + `","stale":false}`
		r.docs["packages/"+pkgID+"/versions/1.0.0"] = []byte(`{"version":"1.0.0",` + member + `}`)
		r.docs["files/tools/downloads/file/tools/agent.tar.gz"] = []byte(`{"path":"tools/agent.tar.gz","kind":"file",` + member + `}`)
		h := newGUI(t, r, nil)
		for _, path := range []string{
			badgeAt + "signature.json?package=@acme/ui&version=1.0.0",
			"/ui/data/v1/projects/tools/repositories/downloads/badges/signature.json?path=tools/agent.tar.gz",
		} {
			if rec := do(h, http.MethodGet, path); rec.Code != 200 || !strings.Contains(rec.Body.String(), `"`+words+`"`) {
				t.Errorf("%s for %s: %d %s, want %q", path, reason, rec.Code, rec.Body, words)
			}
		}
	}
}

// TestR_API_087_EveryRefusalOfABastionIsTheMainInstallationsNotFound: the web interface off, a replica without a state, a repository
// the catalogue does not show, a package it does not hold or not in that repository, a version or a file it does not hold answer the
// same 200, the "not found" picture of the renderer and the same headers as the main installation's refusals (max-age=60), for every
// check and form.
func TestR_API_087_EveryRefusalOfABastionIsTheMainInstallationsNotFound(t *testing.T) {
	r := badgeReader()
	r.similar = map[string]string{"acme.wbe": "acme.web"}
	h := newGUI(t, r, nil)
	for _, c := range statusbadge.Checks() {
		want := statusbadge.Render(statusbadge.NotFound(c))
		for _, form := range []string{"svg", "json"} {
			file := string(c) + "." + form
			body, tag := want.SVG, want.SVGETag
			if form == "json" {
				body, tag = want.JSON, want.JSONETag
			}
			check := func(name string) {
				t.Helper()
				for _, p := range map[string]string{
					"unknown repository":   "/ui/data/v1/projects/acme/repositories/private/badges/" + file + "?package=@acme/ui",
					"unknown package":      badgeAt + file + "?package=@acme/none",
					"another repository's": "/ui/data/v1/projects/web/repositories/galaxy/badges/" + file + "?package=@acme/ui",
					"misspelled package":   "/ui/data/v1/projects/web/repositories/galaxy/badges/" + file + "?package=acme.wbe",
					"unknown version":      badgeAt + file + "?package=@acme/ui&version=9.9.9",
					"unknown file":         "/ui/data/v1/projects/tools/repositories/downloads/badges/" + file + "?path=nothing.bin",
				} {
					rec := do(h, http.MethodGet, p)
					if rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), body) || rec.Header().Get("ETag") != tag ||
						rec.Header().Get("Cache-Control") != "public, max-age=60" || rec.Header().Get("Cross-Origin-Resource-Policy") != "cross-origin" ||
						rec.Header().Get("Access-Control-Allow-Origin") != "*" {
						t.Errorf("%s, %s: %d %v %.120s", name, p, rec.Code, rec.Header(), rec.Body)
					}
				}
			}
			r.state = onState()
			check("serving")
			r.state = catalogue.State{Enabled: false, Decided: true}
			check("off")
			r.state = catalogue.State{Enabled: true, Decided: true}
			check("not ready")
			r.state = onState()
		}
	}
	bads := []string{
		"malware.svg", "malware.svg?package=a&path=b", "malware.svg?package=a&x=1", "malware.png?package=a", "files.svg?package=a",
		"malware.svg?path=a&version=1", "malware.svg?package=a&version=",
	}
	for _, bad := range bads {
		if rec := do(h, http.MethodGet, badgeAt+bad); rec.Code != 400 || problemCode(t, rec) != "malformed_request" {
			t.Errorf("%s answers %d %s", bad, rec.Code, rec.Body)
		}
	}
}

// TestR_API_087_ABadgeKeepsNoAddressOfItsCallersLength: an address longer than any name the catalogue holds is "not found" without a read
// and is not kept; one that is kept holds its own bytes and not the request's target, which may be padded to any length. Kilobytes.
func TestR_API_087_ABadgeKeepsNoAddressOfItsCallersLength(t *testing.T) {
	r := badgeReader()
	h := newGUI(t, r, nil)
	svg := badgeAt + "malware.svg"
	want := statusbadge.Render(statusbadge.NotFound(statusbadge.CheckMalware)).SVG
	for name, p := range map[string]string{
		"a version":    svg + "?package=@acme/ui&version=" + strings.Repeat("1", iface.MaxCatalogueSegmentBytes+1),
		"a package":    svg + "?package=" + strings.Repeat("a", iface.MaxCataloguePathBytes+1),
		"a path":       "/ui/data/v1/projects/tools/repositories/downloads/badges/malware.svg?path=" + strings.Repeat("a", iface.MaxCataloguePathBytes+1),
		"a repository": "/ui/data/v1/projects/acme/repositories/" + strings.Repeat("n", iface.MaxCatalogueSegmentBytes+1) + "/badges/malware.svg?package=@acme/ui",
		"a project":    "/ui/data/v1/projects/" + strings.Repeat("n", iface.MaxCatalogueSegmentBytes+1) + "/repositories/npm/badges/malware.svg?package=@acme/ui",
	} {
		if rec := do(h, http.MethodGet, p); rec.Code != 200 || !bytes.Equal(rec.Body.Bytes(), want) {
			t.Errorf("%s: %d %.120s", name, rec.Code, rec.Body)
		}
	}
	if n := len(h.badges.states); r.reads != 0 || n != 0 {
		t.Errorf("addresses the catalogue cannot hold: %d reads, %d addresses kept", r.reads, n)
	}
	h.badges.states = nil
	req := httptest.NewRequest(http.MethodGet, svg+"?"+strings.Repeat("&", 4<<10)+"package=@acme/ui&version=1.0.0", nil)
	h.ServeHTTP(httptest.NewRecorder(), req)
	if len(h.badges.states) != 1 {
		t.Fatalf("%d addresses kept, want the one asked for", len(h.badges.states))
	}
	query := req.URL.RawQuery
	for a := range h.badges.states {
		for _, v := range []string{a.pkg, a.version} {
			if at := strings.Index(query, v); at < 0 || unsafe.StringData(v) == unsafe.StringData(query[at:]) {
				t.Errorf("the kept %q is a part of the request's query of %d bytes", v, len(query))
			}
		}
	}
}

// TestR_API_087_AStaleBastionShowsNoGreenItCannotVouchFor: while the replica's state is older than stale_after (R-BAS-111), a clean check's
// green class reads Checked without a class, a grade S, A or B N/A · Not checked; a verified signature, a grade C to E and an overdue
// check stay. The same addresses show their states again once the state is fresh.
func TestR_API_087_AStaleBastionShowsNoGreenItCannotVouchFor(t *testing.T) {
	r := badgeReader()
	h := newGUI(t, r, nil)
	r.state.Stale = true
	for path, want := range map[string]statusbadge.State{
		badgeAt + "malware.svg?package=@acme/ui":                       statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1}),
		badgeAt + "vulnerabilities.svg?package=@acme/ui":               statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "N/A", State: "not_checked"}),
		badgeAt + "signature.svg?package=@acme/ui":                     statusbadge.Signature("verified_public", ""),
		badgeAt + "vulnerabilities.svg?package=@acme/ui&version=1.0.0": statusbadge.Vulnerabilities(statusbadge.Grade{Letter: "D", State: "checked", Open: statusbadge.Counts{Critical: 2, High: 1}}),
		badgeAt + "malware.svg?package=@acme/ui&version=1.0.0":         statusbadge.MalwareScan(statusbadge.Malware{State: "clean", Files: 1, Age: statusbadge.AgeOverdue}),
	} {
		if rec := do(h, http.MethodGet, path); !bytes.Equal(rec.Body.Bytes(), statusbadge.Render(want).SVG) {
			t.Errorf("stale, %s: %.200s, want the picture of %q", path, rec.Body, want.Words)
		}
	}
	for _, s := range []statusbadge.State{badgeVouched(newest()[statusbadge.CheckMalware], true), badgeVouched(newest()[statusbadge.CheckVulnerabilities], true)} {
		if s.Tone == statusbadge.ToneOK || strings.Contains(s.Words, "B ·") {
			t.Errorf("a stale replica still shows %q in %s", s.Words, s.Tone)
		}
	}
	r.state.Stale = false
	if rec := do(h, http.MethodGet, badgeAt+"malware.svg?package=@acme/ui"); !bytes.Equal(rec.Body.Bytes(), statusbadge.Render(newest()[statusbadge.CheckMalware]).SVG) {
		t.Errorf("fresh again: %.200s", rec.Body)
	}
}

// countingGuard admits every request and counts the class it was asked in.
type countingGuard struct{ pages, requests int }

func (g *countingGuard) Blocked(context.Context, string) guard.Verdict {
	return guard.Verdict{Allowed: true}
}

func (g *countingGuard) Page(context.Context, string) guard.Verdict {
	g.pages++
	return guard.Verdict{Allowed: true}
}

func (g *countingGuard) Request(context.Context, string, guard.Credentialed) guard.Verdict {
	g.requests++
	return guard.Verdict{Allowed: true}
}

// TestR_API_087_ABadgeCountsInTheClassOfPages: a badge request is a request of the web interface (R-BAS-035's class gui, Q-LIM-307), not
// a package request: the guard is asked for a page, never for the anonymous request class.
func TestR_API_087_ABadgeCountsInTheClassOfPages(t *testing.T) {
	g := &countingGuard{}
	h := newGUI(t, badgeReader(), func(o *Options) { o.Guard = g })
	for range 3 {
		do(h, http.MethodGet, badgeAt+"malware.svg?package=@acme/ui")
	}
	if g.pages != 3 || g.requests != 0 {
		t.Errorf("three badges took %d pages and %d requests", g.pages, g.requests)
	}
}
