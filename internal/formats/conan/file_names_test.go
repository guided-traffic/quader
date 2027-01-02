package conan

import (
	"context"
	"maps"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/conan/conantest"
	"github.com/guided-traffic/quader/internal/qname"
)

// TestR_CONAN_027_APackagesFolderIsNamedByItsConfiguration: the folder of a package, whose name is its ID, is named by the settings and
// the options its conaninfo.txt states, as the version's page names the binary; two of a recipe revision that read alike are numbered; a
// package of no settings, a recipe revision's folder, the folders beside them, a file, and a folder of
// another repository have no words, and a page without a package's folder is not asked of the store. A recipe and five binaries of one
// small file, milliseconds.
func TestR_CONAN_027_APackagesFolderIsNamedByItsConfiguration(t *testing.T) {
	rcp, linux, windows := zip()
	lib := map[string]string{"lib/libzip.a": "zip"}
	binary := func(info string) conantest.Revision {
		return conantest.BinaryInfo(rcp, info, lib, conantest.Member{Name: "lib/libzip.a", Body: "zip"})
	}
	// The C++ standard is no part of a configuration: this one reads as the other binary for Linux.
	newer := binary("[settings]\narch=x86_64\nbuild_type=Release\ncompiler=gcc\ncompiler.cppstd=17\ncompiler.version=13\nos=Linux\n[options]\nfPIC=True\nshared=False\n")
	plain := binary("[settings]\n[options]\n")
	h, st := newHost(t, hostOptions(), uploaded(rcp, linux, windows, newer, plain))
	repo := h.Ref().Name
	st.repos = map[int64]string{h.Ref().ID: repo.String()}

	root := "acme-zip/1.3.1/_/_/" + rcp.RRev
	ref := func(path string) formats.FileRef { return formats.FileRef{Repo: repo, Path: path} }
	folder := func(r conantest.Revision) formats.FileRef { return ref(root + "/package/" + r.PkgID) }
	others := []formats.FileRef{
		folder(plain), ref(root), ref(root + "/package"), ref(root + "/export"), ref(root + "/package/" + linux.PkgID + "/" + linux.PRev),
		ref(root + "/package/" + linux.PkgID + "/" + linux.PRev + "/conan_package.tgz"), ref("acme-zip/1.3.1/_/_"), ref("notes/" + linux.PkgID),
		{Repo: qname.Repo{Project: "platform", Key: "other"}, Path: folder(linux).Path},
	}
	got, err := New().FileNames(context.Background(), h, append([]formats.FileRef{folder(linux), folder(windows), folder(newer)}, others...), nil)
	want := map[formats.FileRef]string{
		folder(linux):   "Linux · x86_64 · gcc 13 · Release (1)",
		folder(newer):   "Linux · x86_64 · gcc 13 · Release (2)",
		folder(windows): "Windows · x86_64 · msvc 194 · Release · shared",
	}
	if err != nil || !maps.Equal(got, want) {
		t.Fatalf("names = %v, %v\nwant %v", got, err, want)
	}
	if got, err := New().FileNames(context.Background(), nil, others[1:8], nil); err != nil || len(got) != 0 {
		t.Errorf("paths without a package's folder = %v, %v; want no read and no words", got, err)
	}
}
