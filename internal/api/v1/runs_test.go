package v1

import (
	"slices"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/packages/view"
)

// TestR_UI_221_TheAPIKnowsEveryKindOfWhatAPackageRuns: PackageRunKind of api/openapi.yaml, for each value of which the screens have a
// sentence, is the format contract's list of kinds. Reads the embedded document, milliseconds.
func TestR_UI_221_TheAPIKnowsEveryKindOfWhatAPackageRuns(t *testing.T) {
	var kinds []string
	for _, k := range formats.RunKinds() {
		kinds = append(kinds, string(k))
	}
	listed := schemaEnum(t, "PackageRunKind")
	slices.Sort(kinds)
	slices.Sort(listed)
	if !slices.Equal(kinds, listed) {
		t.Errorf("formats.RunKinds has %q, PackageRunKind of api/openapi.yaml lists %q", kinds, listed)
	}
}

// TestR_UI_221_AVersionSaysNotKnownAndNothingApart: a version whose code is not known yet has no member runs, one that runs nothing an
// empty list, and a kind without a name an empty list of names. Microseconds.
func TestR_UI_221_AVersionSaysNotKnownAndNothingApart(t *testing.T) {
	if got := runsRep(nil); got != nil {
		t.Errorf("not known: %+v", *got)
	}
	if got := runsRep([]view.Run{}); got == nil || *got == nil || len(*got) != 0 {
		t.Errorf("nothing: %v", got)
	}
	got := runsRep([]view.Run{{Kind: "recipe"}, {Kind: "maintainer-scripts", Names: []string{"postinst"}}})
	if got == nil || len(*got) != 2 || (*got)[0].Names == nil || (*got)[0].Kind != "recipe" || !slices.Equal((*got)[1].Names, []string{"postinst"}) {
		t.Errorf("two kinds: %+v", got)
	}
}
