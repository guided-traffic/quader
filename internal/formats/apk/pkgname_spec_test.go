package apk

import (
	"bytes"
	"crypto"
	"net/http"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/apk/adb"
)

// TestR_APK_015_AnIndexThatSendsApkElsewhereIsRefused: the two indexes `apk mkndx --pkgname-spec` of apk-tools 3.0.12 wrote for a spec
// with an address of its own and for one that leaves the directory (adb/testdata/make-pkgname-spec.sh shows apk following both) are
// refused at the fill though a key of the remote verifies them, with a sentence that names the spec and does not call the index
// unreadable; the connection test says the same (SR-060, Q-APK-84). Unit tier, 430 and 423 bytes.
func TestR_APK_015_AnIndexThatSendsApkElsewhereIsRefused(t *testing.T) {
	pub, err := os.ReadFile("adb/testdata/test-spec.pub")
	if err != nil {
		t.Fatal(err)
	}
	trusted := keySettings(string(pub))
	for file, spec := range map[string]string{
		"Packages-spec-absolute.adb": "http://127.0.0.1:8082/pool/${name}-${version}.apk",
		"Packages-spec-parent.adb":   "../../../elsewhere/${name}-${version}.apk",
	} {
		doc, err := os.ReadFile("adb/testdata/" + file)
		if err != nil {
			t.Fatal(err)
		}
		path := remoteDir + "/" + IndexV3
		_, err = prepare(t, path, doc, trusted)
		e, ok := errs.As(err)
		if !ok || e.Status() != http.StatusBadGateway || e.Code != errs.CodeUpstreamError || !strings.Contains(e.Detail, spec) ||
			strings.Contains(e.Detail, "no apk index") {
			t.Errorf("the fill of %s: %v, want 502 %s naming the spec", file, err, errs.CodeUpstreamError)
		}
		if _, refused := errs.RefusalOf(err); !refused {
			t.Errorf("the fill of %s: %v is not read as Quader's refusal (R-CUR-034)", file, err)
		}
		a := formats.ProbeAnswer{Address: "https://apk.upstream.test/" + path, Status: http.StatusOK, Body: doc}
		if v := (remoteAdapter{f: New()}).ProbeVerify(a, trusted); v.Code != probeIndexUnreadable || !strings.Contains(v.Message, spec) ||
			strings.Contains(v.Message, "no index apk reads") {
			t.Errorf("the connection test of %s: %+v, want a refusal naming the spec", file, v)
		}
	}
}

// TestR_APK_015_APkgnameSpecStaysBelowItsDirectory: which pkgname-spec the decode takes: none, the one Alpine and Quader write and other
// relative patterns; not an address, a way out of the directory, a character no path needs or an over-long one (Q-APK-84). The refusal
// shortens the value. Unit tier, indexes of one entry, about 500 bytes each.
func TestR_APK_015_APkgnameSpecStaysBelowItsDirectory(t *testing.T) {
	const file = "${name}-${version}.apk"
	pkgs := infosOf([]remotePkg{newRemotePkg("libfoo", "1.0-r0", "x86_64")})
	read := func(spec string) error {
		var buf bytes.Buffer
		if err := adb.WriteIndex(&buf, adb.IndexDoc{PkgnameSpec: spec, Packages: pkgs}, []crypto.Signer{upstreamKey()}); err != nil {
			t.Fatal(err)
		}
		_, err := readIndex(buf.Bytes(), true)
		return err
	}
	for _, spec := range []string{
		"", file, "x86_64/" + file, "${arch}/" + file, "${hash:2}/" + file, "a..b/" + file, strings.Repeat("a", 1024-1-len(file)) + "/" + file,
	} {
		if err := read(spec); err != nil {
			t.Errorf("%.80q: %v, want it read", spec, err)
		}
	}
	for _, spec := range []string{
		"https://example.test/" + file, "x86_64/ftp://example.test/" + file, "/" + file, "//example.test/" + file, "../" + file,
		"x86_64/../../" + file, "x86_64/..", "x86_64//" + file, "x86_64/", `x86_64\` + file, "x86_64/\r\n" + file, "x86_64/\x00" + file,
		"x86_64/\x7f" + file, strings.Repeat("a", 1024-len(file)) + "/" + file,
	} {
		err := read(spec)
		if e, ok := errs.As(err); !ok || e.Status() != http.StatusBadGateway || e.Code != errs.CodeUpstreamError || len(e.Detail) > 600 {
			t.Errorf("%.80q: %v, want 502 %s in a short sentence", spec, err, errs.CodeUpstreamError)
		}
	}
}
