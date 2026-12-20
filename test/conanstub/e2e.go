package conanstub

import (
	"crypto/sha1" //nolint:gosec // Conan's package ID
	"encoding/hex"

	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
)

// The registry of the e2e set conan (formats/conan.md R-CONAN-030, Q-CONAN-37): one header-only recipe of one version with its one binary,
// which the recipe the set uploads requires through a version range, so that conan fetches both through the remote member of the virtual
// repository. Its name is not the uploaded recipe's, so no claim of the local member hides it (R-CONAN-021).
const (
	E2ERegistry = "center"
	E2ERecipe   = "tiny/1.0.0"
	// E2ETime is the time ConanCenter writes of both revisions.
	E2ETime = "2026-12-01T10:00:00.250+0000"
)

// E2EConanfile is the recipe of E2ERecipe as Conan 2.35.0 builds it: a header-only library whose package copies its one header, so that
// the package ID is the same for every profile and the client of the set needs no compiler.
const E2EConanfile = `from conan import ConanFile
from conan.tools.files import copy


class Recipe(ConanFile):
    name = "tiny"
    version = "1.0.0"
    package_type = "header-library"
    exports_sources = "include/*"
    no_copy_source = True

    def package(self):
        copy(self, "*.h", self.source_folder, self.package_folder)

    def package_info(self):
        self.cpp_info.bindirs = []
        self.cpp_info.libdirs = []
`

// e2eHeader is the one header of the recipe and its binary.
const e2eHeader = "// tiny 1.0.0\n"

// E2ERevisions are the recipe revision of E2ERecipe and its binary, under a kilobyte together, the same bytes on every start. The binary's
// conaninfo.txt is empty, as Conan writes it for a header-only library, and its package ID is that text's SHA-1, as Conan computes it.
func E2ERevisions() (recipe, binary conantest.Revision) {
	ref := conantest.Ref(E2ERecipe)
	recipe = conantest.Sealed(conantest.Revision{Ref: ref, Files: []conantest.File{
		{Name: "conan_sources.tgz", Data: conantest.Tar(conantest.Member{Name: "include/tiny.h", Body: e2eHeader})},
		{Name: "conanfile.py", Data: []byte(E2EConanfile)},
	}}, map[string]string{"conanfile.py": E2EConanfile, "export_source/include/tiny.h": e2eHeader})
	id := sha1.Sum(nil) //nolint:gosec // Conan's package ID
	binary = conantest.Sealed(conantest.Revision{Ref: ref, RRev: recipe.RRev, PkgID: hex.EncodeToString(id[:]), Files: []conantest.File{
		{Name: "conan_package.tgz", Data: conantest.Tar(conantest.Member{Name: "include/tiny.h", Body: e2eHeader})},
		{Name: "conaninfo.txt", Data: []byte{}},
	}}, map[string]string{"conaninfo.txt": "", "include/tiny.h": e2eHeader})
	return recipe, binary
}

// NewE2E makes the stub of the e2e set: E2ERegistry with E2ERecipe and its binary.
func NewE2E() *Server {
	s := New()
	recipe, binary := E2ERevisions()
	s.Add(E2ERegistry, Revision{recipe, E2ETime}, Revision{binary, E2ETime})
	return s
}
