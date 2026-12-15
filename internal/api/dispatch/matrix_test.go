package dispatch

import (
	"net/http"
	"reflect"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/properties"
)

// TestR_STOR_009_AFormatsAddressTakesMatrixParametersWhereItDeclaresThem: on the address of a format that declares MatrixParameters
// (Maven), a PUT's parameters after the repository key are its properties and the key is the repository's; a read is served by the
// address without them, a malformed one included; a PUT's malformed parameters are 400. On any other format's address a key with ";"
// stays no key (storage.md R-STOR-009, H-2810; formats/maven.md Q-MVN-51). Strings; microseconds.
func TestR_STOR_009_AFormatsAddressTakesMatrixParametersWhereItDeclaresThem(t *testing.T) {
	d := &Dispatcher{matrixed: map[string]bool{"maven": true, "npm": false}}
	const put = "/api/maven/web/maven-local;build.number=17;targets=linux,darwin/org/acme/lib/1.0/lib-1.0.jar"
	id, addr, set, ok, err := d.address(http.MethodPut, put)
	want := properties.Set{"build.number": {"17"}, "targets": {"linux", "darwin"}}
	if err != nil || !ok || id != "maven" || addr.Repo.String() != "web/maven-local" || addr.Rest != "org/acme/lib/1.0/lib-1.0.jar" ||
		!reflect.DeepEqual(set, want) {
		t.Fatalf("PUT: %q %+v %v %v %v", id, addr, set, ok, err)
	}
	for _, p := range []string{put, "/api/maven/web/maven-local;broken/org/acme/lib/maven-metadata.xml"} {
		if _, addr, set, ok, err := d.address(http.MethodGet, p); err != nil || !ok || set != nil || addr.Repo.String() != "web/maven-local" {
			t.Errorf("GET %s: %+v %v %v %v, want the repository without properties", p, addr, set, ok, err)
		}
	}
	if _, _, _, _, err := d.address(http.MethodPut, "/api/maven/web/maven-local;broken/a"); errs.KindOf(err) != errs.Invalid {
		t.Errorf("a PUT's malformed parameters: %v, want 400", err)
	}
	if _, _, set, ok, err := d.address(http.MethodPut, "/api/npm/web/npm-local;a=b/acme"); ok || set != nil || err != nil {
		t.Errorf("npm's address took a key with ;: %v %v %v", set, ok, err)
	}
	if _, addr, set, ok, err := d.address(http.MethodPut, "/api/maven/web/maven-local/a;b=c.jar"); !ok || set != nil || err != nil || addr.Rest != "a;b=c.jar" {
		t.Errorf("a file name with ; is a name: %+v %v %v %v", addr, set, ok, err)
	}
}
