//go:build integration

package apkremote

import (
	"net/http"
	"os"
	"testing"

	"github.com/guided-traffic/quader/test/apkstub"
)

// openwrtFeed is the OpenWrt case of R-APK-015 and R-APK-017 on the stack of TestR_APK_015_R_APK_016_…, about a second: a remote of
// an OpenWrt feed whose packages.adb the stub's ECDSA P-256 key signs. A package asked before its index makes the remote read the feed's
// packages.adb after the two indexes OpenWrt does not have (Q-APK-52); OpenWrt's own v3 package and a version with a commit hash are
// checked and stored under the architecture they are built for, which apk_packages' check holds the row to (Q-APK-51); the index and its
// detached packages.adb.asc are passed through byte for byte. OpenWrt's 464xlat-13.apk (4,751 bytes), a package of about 600 bytes.
func openwrtFeed(t *testing.T, e *env) {
	v3, err := os.ReadFile("../../../internal/formats/apk/adb/testdata/464xlat-13.apk")
	if err != nil {
		t.Fatal(err)
	}
	if err := e.stub.OpenWrt(v3); err != nil {
		t.Fatal(err)
	}
	e.create("openwrt", "e")
	v3File, hashed := apkstub.OpenWrtDir+"/464xlat-13.apk", apkstub.OpenWrtHashed.File()

	if a := e.get("openwrt", v3File); a.Status != http.StatusOK || string(a.Body) != string(v3) {
		t.Fatalf("OpenWrt's package before its index: %d %.200s", a.Status, a.Body)
	}
	for _, ix := range []string{"APKINDEX.tar.gz", "Packages.adb", "packages.adb"} {
		if n := e.gets(apkstub.OpenWrtDir + "/" + ix); n != 1 {
			t.Errorf("the stub was asked for %s %d times, want once", ix, n)
		}
	}
	for _, p := range []string{apkstub.OpenWrtIndex, apkstub.OpenWrtSignature, hashed} {
		if a := e.get("openwrt", p); a.Status != http.StatusOK || string(a.Body) != string(e.stub.File(p)) {
			t.Fatalf("%s: %d %.200s", p, a.Status, a.Body)
		}
	}
	if n := e.gets(apkstub.OpenWrtIndex); n != 1 {
		t.Errorf("the stub served the feed's index %d times, want once in its period", n)
	}
	if n := e.rows("apk_remote_entries", "openwrt"); n != 2 {
		t.Errorf("%d rows of the feed's index, want 2", n)
	}
	archs := e.st.Number(`SELECT count(*) FROM apk_packages t JOIN repositories r ON r.id = t.repo_id JOIN project p ON p.id = r.project_id
		WHERE p.key = $1 AND r.key = 'openwrt' AND t.arch = 'x86_64' AND t.package_arch = 'x86_64' AND t.dir = $2`, project, apkstub.OpenWrtDir)
	if archs != 2 {
		t.Errorf("%d of the feed's packages stored under x86_64, want both", archs)
	}
}
