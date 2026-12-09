package fixup

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	_ "github.com/guided-traffic/quader/internal/formats/all" // registers the formats whose purgers are checked
	"github.com/guided-traffic/quader/internal/items"
)

// The item store is the storage delete path a purger empties a cache through (R-BAK-008).
var _ CacheEraser = (*items.Store)(nil)

// Every format with the class remote registers a purger, named by its ID (or "<id>-remote"), so that step 7 of a restore empties its
// caches (R-BAK-008).
func TestR_BAK_008_TheFormatsRegisterTheirPurgers(t *testing.T) {
	got := map[string]CachePurger{}
	for _, p := range Purgers() {
		got[strings.TrimSuffix(p.Name, "-remote")] = p
	}
	for _, f := range formats.List() {
		d := f.Descriptor()
		if !d.Supports(formats.Remote) {
			continue
		}
		name := string(d.ID)
		p, ok := got[name]
		if !ok {
			t.Errorf("%s has the class remote and no purger: a restore without the remote caches would leave its cached items without their blobs", name)
			continue
		}
		// A restore that composed no storage delete path must not purge around it.
		err := p.Purge(context.Background(), nil, Env{})
		if err == nil || !strings.Contains(err.Error(), "Env.Items") {
			t.Errorf("%s: purge without Env.Items = %v", name, err)
		}
	}
}
