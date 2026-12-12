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
