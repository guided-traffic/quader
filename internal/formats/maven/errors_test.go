package maven

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/maven/pom"
	"github.com/guided-traffic/quader/internal/formats/maven2/layout"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// TestR_MVN_003_ARefusalSaysItsReasonOnce: the one line of a path outside the layout, of a version folder that is no version and of a POM
// that does not read names what is wrong once. Strings, microseconds.
func TestR_MVN_003_ARefusalSaysItsReasonOnce(t *testing.T) {
	outside := func(p string) error {
		_, err := layout.Parse(p)
		return err
	}
	_, noPOM := pom.Read(strings.NewReader("<project>"), untrusted.DefaultLimits())
	for _, c := range []struct {
		err          error
		code         string
		detail, once string
	}{
		{outside("org/acme/lib/1.0/other-1.0.jar"), errs.CodeInvalidPath, `The path is outside the Maven 2 layout: "org/acme/lib/1.0/other-1.0.jar": `, "Maven 2 layout"},
		{outside("org/acme/lib/1,0/lib-1,0.jar"), errs.CodeInvalidVersion, `The version folder is no Maven version: "1,0" holds `, "Maven version"},
		{noPOM, errs.CodeInvalidPOM, "The POM is refused: ", "POM"},
	} {
		e, ok := errs.As(refusal(c.err))
		if !ok || e.Code != c.code || !strings.HasPrefix(e.Detail, c.detail) || strings.Count(e.Detail, c.once) != 1 {
			t.Errorf("%v is refused as %+v, want %s with %q once", c.err, e, c.code, c.once)
		}
	}
}
