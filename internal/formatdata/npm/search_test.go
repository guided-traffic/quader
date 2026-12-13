package npm

import (
	"reflect"
	"testing"
)

// TestR_NPM_037_ThePackageIsFoundByItsFoldedText: the words of the name, the keywords and the description folded by Quader, the
// scope and each keyword whole (R-HA-013).
func TestR_NPM_037_ThePackageIsFoundByItsFoldedText(t *testing.T) {
	got := foldSearch("@Acme/UI-Kit", "Ölmann's UI, fast.", []string{"React", " react ", "UI kit"})
	want := searchText{
		name: "acme ui kit", keywordWords: "react react ui kit", description: "ölmann s ui fast", scope: "acme",
		keywords: []string{"react", "ui kit"},
	}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("got %+v\nwant %+v", got, want)
	}
	if u := foldSearch("left-pad", "", nil); u.scope != "" || u.name != "left pad" || len(u.keywords) != 0 || u.keywords == nil {
		t.Fatalf("%+v", u)
	}
}
