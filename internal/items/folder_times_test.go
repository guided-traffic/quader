package items

import (
	"strings"
	"testing"
)

// TestR_UI_283_TheFoldersNamedByARevisionsHash: of the layout of a Conan repository, the folders of a recipe revision, of a package and of
// a package revision are read for their time, with the version as Quader names it; every other path, one of another layout among them, is
// not. Unit, no data.
func TestR_UI_283_TheFoldersNamedByARevisionsHash(t *testing.T) {
	rrev, scm, id, prev := strings.Repeat("a1", 16), strings.Repeat("b2", 20), strings.Repeat("c3", 20), strings.Repeat("d4", 16)
	for path, want := range map[string]revisionFolder{
		"acme/1.0/_/_/" + rrev:                                                        {name: "acme", version: "1.0", rrev: rrev},
		"acme/1.0/team/stable/" + scm:                                                 {name: "acme", version: "1.0@team/stable", rrev: scm},
		"acme/1.0/team/_/" + rrev + "/package/" + id:                                  {name: "acme", version: "1.0@team", rrev: rrev, packageID: id},
		"acme/1.0/_/_/" + rrev + "/package/" + id + "/" + prev:                        {name: "acme", version: "1.0", rrev: rrev, packageID: id, prev: prev},
		"acme/1.0/_/_":                                                                {},
		"acme/1.0/_/_/" + rrev + "/export":                                            {},
		"acme/1.0/_/_/" + rrev + "/package":                                           {},
		"acme/1.0/_/_/" + rrev + "/export/" + id:                                      {},
		"acme/1.0/_/_/" + rrev[:12]:                                                   {},
		"acme/1.0/_/_/" + strings.ToUpper(rrev):                                       {},
		"acme/1.0/_/_/" + rrev + "/package/" + prev:                                   {},
		"acme/1.0/_/_/" + rrev + "/package/" + id + "/" + id:                          {},
		"acme/1.0/_/_/" + rrev + "/package/" + id + "/" + prev + "/conan_package.tgz": {},
		"docs/" + rrev: {},
		"":             {},
	} {
		if got, ok := revisionFolderOf(path); got != want || ok != (want != revisionFolder{}) {
			t.Errorf("%q = %+v, %v; want %+v", path, got, ok, want)
		}
	}
}
