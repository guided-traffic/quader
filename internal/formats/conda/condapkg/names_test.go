package condapkg_test

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/conda/condapkg"
)

// R-CONDA-003: the names, builds and subdirs of CEP-26 at their edges. Microseconds; strings.
func TestR_CONDA_003_NamesBuildsAndSubdirs(t *testing.T) {
	for _, c := range []struct {
		valid func(string) bool
		what  string
		ok    []string
		bad   []string
	}{
		{
			condapkg.ValidName, "name",
			[]string{
				"numpy", "r-base", "_libgcc_mutex", "_openmp_mutex", "python_abi", "ca-certificates", "a", "_", "7zip", "a.b-c_d",
				"_-a", "a-", "zope.interface", strings.Repeat("a", 64),
			},
			[]string{"", "__a", "-a", ".a", "a--b", "a..b", "a_.b", "NumPy", "a b", "a/b", "a+b", "é", strings.Repeat("a", 65)},
		},
		{
			condapkg.ValidBuild, "build",
			[]string{"py_0", "py313h17eae1a_0", "h0_0", "0", "cuda126_mkl_py312_h_1", "Py.3+x", strings.Repeat("b", 64)},
			[]string{"", "py-0", "py 0", "py/0", "py!0", strings.Repeat("b", 65)},
		},
		{
			condapkg.ValidSubdir, "subdir",
			[]string{"noarch", "linux-64", "linux-aarch64", "osx-arm64", "win-64", "linux-loongarch64", "emscripten-wasm32", "zos-z"},
			[]string{"", "linux", "Linux-64", "linux_64", "linux-", "-64", "linux-64-x", "noarch-", "a-" + strings.Repeat("b", 31)},
		},
	} {
		for _, s := range c.ok {
			if !c.valid(s) {
				t.Errorf("the %s %q is refused", c.what, s)
			}
		}
		for _, s := range c.bad {
			if c.valid(s) {
				t.Errorf("the %s %q is taken", c.what, s)
			}
		}
	}
}

// R-CONDA-003: a file name is <name>-<version>-<build> and its extension; the name keeps its own "-". Microseconds; strings.
func TestR_CONDA_003_FileNames(t *testing.T) {
	for _, c := range []struct {
		in                   string
		name, version, build string
		typ                  condapkg.Type
	}{
		{"r-base-4.5.2-h0_0.conda", "r-base", "4.5.2", "h0_0", condapkg.Conda},
		{"numpy-2.3.5-py313h17eae1a_0.conda", "numpy", "2.3.5", "py313h17eae1a_0", condapkg.Conda},
		{"acme-hello-1.0.0-py_0.tar.bz2", "acme-hello", "1.0.0", "py_0", condapkg.TarBz2},
		{"_libgcc_mutex-0.1-conda_forge.tar.bz2", "_libgcc_mutex", "0.1", "conda_forge", condapkg.TarBz2},
		{"openssl-1.0.2u-h516909a_0.conda", "openssl", "1.0.2u", "h516909a_0", condapkg.Conda},
	} {
		f, err := condapkg.ParseFileName(c.in)
		if err != nil {
			t.Fatalf("%s: %v", c.in, err)
		}
		if f.Name != c.name || f.Version != c.version || f.Build != c.build || f.Type != c.typ || f.String() != c.in {
			t.Errorf("%s: %+v", c.in, f)
		}
	}
	for _, c := range []struct{ in, what string }{
		{"numpy-2.3.5-py313_0.whl", "ends neither"},
		{"numpy-py313_0.conda", "is not <name>-<version>-<build>"},
		{"numpy.conda", "is not <name>-<version>-<build>"},
		{"NumPy-2.3.5-py313_0.conda", "no package name"},
		{"numpy-2.3.5C-py313_0.conda", "not one conda orders"},
		{"numpy-2.3..5-py313_0.conda", "not one conda orders"},
		{"numpy-2.3.5-py!313_0.conda", "no build string"},
		{"numpy-2.3.5--0.conda", "not one conda orders"},
		{strings.Repeat("a", 100) + "-" + strings.Repeat("1", 100) + "-" + strings.Repeat("b", 4) + ".conda", "longer than 211"},
	} {
		_, err := condapkg.ParseFileName(c.in)
		wantRefused(t, err, c.what)
	}
}
