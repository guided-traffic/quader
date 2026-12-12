package repository

import (
	"strconv"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/catalog"
)

// TestR_GENERIC_009_AMirrorAndASyncOfARemoteWithoutPackageNamesAreNotApplicable: a remote of a format without package names (the
// generic format's shape: paths, no mirror lister) refuses mode mirror and a sync's settings with 422 not_applicable at their pointers,
// since neither has a package to act on (repositories-and-proxy.md Q-REPO-545); the defaults a document read back carries stay accepted.
// Unit tier, no I/O.
func TestR_GENERIC_009_AMirrorAndASyncOfARemoteWithoutPackageNamesAreNotApplicable(t *testing.T) {
	reg := remoteCatalog()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "fileslike", Classes: []Class{Local, Remote}, Layout: "fileslike", ProtocolBasePath: "/files/{project}/{key}/",
		PatternSubject: SubjectPath, DefaultMetadataTTLSeconds: intp(3600), DefaultNotFoundTTLSeconds: intp(1800),
	}})
	check := func(remote string) map[string]string {
		t.Helper()
		d, err := DecodeDocument([]byte(`{"key":"f-remote","class":"remote","format":"fileslike","remote":` + remote + `}`))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		_, v := validate(reg, &d, true)
		return fieldCodes(v)
	}
	for remote, pointer := range map[string]string{
		`{"url":"https://files.example.test/","mode":"mirror"}`:                  "/remote/mode",
		`{"url":"https://files.example.test/","syncs":{"intervalSeconds":7200}}`: "/remote/syncs",
		`{"url":"https://files.example.test/","syncs":{"paused":true}}`:          "/remote/syncs",
		`{"url":"https://files.example.test/","syncs":{"maxBytes":1048576}}`:     "/remote/syncs",
	} {
		if got := check(remote); got[pointer] != "not_applicable" {
			t.Errorf("%s: %s = %q, want not_applicable (%v)", remote, pointer, got[pointer], got)
		}
	}
	def := DefaultSyncSettings()
	if got := check(`{"url":"https://files.example.test/","mode":"pullThrough","syncs":{"intervalSeconds":` + strconv.Itoa(def.IntervalSeconds) + `,"paused":false,"maxBytes":null}}`); len(got) != 0 {
		t.Errorf("the defaults are refused: %v", got)
	}
}

// TestR_GENERIC_009_AnExaminationAndAMirrorScopeOfARemoteWithoutPackageNamesAreNotApplicable: a remote of a format without package
// names refuses delivery.examineOnRequest, delivery.examinedRetentionDays and mirror.include with 422 not_applicable at their pointers,
// since each acts on a package's name or version (R-GENERIC-009's table, Q-REPO-545); a create without them stores examineOnRequest
// false, the format's own default, and that section read back is written back unchanged. A format with package names keeps
// examineOnRequest true by default. Unit tier, no I/O.
func TestR_GENERIC_009_AnExaminationAndAMirrorScopeOfARemoteWithoutPackageNamesAreNotApplicable(t *testing.T) {
	reg := remoteCatalog()
	reg.Register(catalog.Entry{Facts: catalog.Facts{
		ID: "fileslike", Classes: []Class{Local, Remote}, Layout: "fileslike", ProtocolBasePath: "/files/{project}/{key}/",
		PatternSubject: SubjectPath, DefaultMetadataTTLSeconds: intp(3600), DefaultNotFoundTTLSeconds: intp(1800),
	}})
	check := func(format, remote string) (Document, map[string]string) {
		t.Helper()
		d, err := DecodeDocument([]byte(`{"key":"f-remote","class":"remote","format":"` + format + `","remote":` + remote + `}`))
		if err != nil {
			t.Fatalf("decode: %v", err)
		}
		_, v := validate(reg, &d, true)
		return d, fieldCodes(v)
	}
	const url = `"url":"https://files.example.test/"`
	for remote, pointer := range map[string]string{
		`{` + url + `,"delivery":{"examineOnRequest":true}}`:   "/remote/delivery/examineOnRequest",
		`{` + url + `,"delivery":{"examinedRetentionDays":7}}`: "/remote/delivery/examinedRetentionDays",
		`{` + url + `,"mirror":{"include":["releases/**"]}}`:   "/remote/mirror/include",
	} {
		if _, got := check("fileslike", remote); got[pointer] != "not_applicable" || len(got) != 1 {
			t.Errorf("%s: %s = %q, want not_applicable alone (%v)", remote, pointer, got[pointer], got)
		}
	}
	d, got := check("fileslike", `{`+url+`}`)
	if len(got) != 0 {
		t.Fatalf("a create with the url alone is refused: %v", got)
	}
	s := settingsOf(t, d)
	if s.Delivery.ExamineOnRequest || s.Delivery.ExaminedRetentionDays != DefaultExaminedRetentionDays || len(s.Mirror.Include) != 0 {
		t.Fatalf("the stored defaults are %+v, include %v: want examineOnRequest false", s.Delivery, s.Mirror.Include)
	}
	if _, got := check("fileslike", string(d.Remote)); len(got) != 0 {
		t.Errorf("the section read back is refused: %v", got)
	}
	d, _ = check("npmlike", `{"url":"https://registry.example.com/"}`)
	if !settingsOf(t, d).Delivery.ExamineOnRequest {
		t.Error("a format with package names no longer examines on a request by default")
	}
}
