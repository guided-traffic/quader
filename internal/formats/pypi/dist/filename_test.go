package dist

import (
	"errors"
	"slices"
	"strings"
	"testing"
)

// TestR_PYPI_005_FileNamesFollowTheWheelAndSdistGrammars: the examples of the binary and source distribution formats and of pypi.org's
// files read as their grammars say; a name that follows neither, and the kinds the format does not take, are refused.
func TestR_PYPI_005_FileNamesFollowTheWheelAndSdistGrammars(t *testing.T) {
	type want struct {
		kind                          Kind
		name, project, version, build string
		python, abi, platform         string
	}
	for _, c := range []struct {
		file string
		want want
	}{
		{"distribution-1.0-py32-none-any.whl", want{Wheel, "distribution", "distribution", "1.0", "", "py32", "none", "any"}},
		{"distribution-1.0-1-py27-none-any.whl", want{Wheel, "distribution", "distribution", "1.0", "1", "py27", "none", "any"}},
		{"six-1.17.0-py2.py3-none-any.whl", want{Wheel, "six", "six", "1.17.0", "", "py2.py3", "none", "any"}},
		{
			"numpy-2.1.3-cp312-cp312-manylinux_2_17_x86_64.manylinux2014_x86_64.whl",
			want{Wheel, "numpy", "numpy", "2.1.3", "", "cp312", "cp312", "manylinux_2_17_x86_64.manylinux2014_x86_64"},
		},
		{"torch-2.5.1+cu121-cp312-cp312-linux_x86_64.whl", want{Wheel, "torch", "torch", "2.5.1+cu121", "", "cp312", "cp312", "linux_x86_64"}},
		{
			"zope_interface-7.1.1-cp313-cp313-win_amd64.whl",
			want{Wheel, "zope_interface", "zope-interface", "7.1.1", "", "cp313", "cp313", "win_amd64"},
		},
		{"Foo.Bar-1.0-py3-none-any.whl", want{Wheel, "Foo.Bar", "foo-bar", "1.0", "", "py3", "none", "any"}},
		{"foo-1.0-20241212a_x.1-py3-none-any.whl", want{Wheel, "foo", "foo", "1.0", "20241212a_x.1", "py3", "none", "any"}},
		{"six-1.17.0.tar.gz", want{kind: Sdist, name: "six", project: "six", version: "1.17.0"}},
		{"Foo.Bar-1.0.tar.gz", want{kind: Sdist, name: "Foo.Bar", project: "foo-bar", version: "1.0"}},
		{"foo_bar-1.1.zip", want{kind: Sdist, name: "foo_bar", project: "foo-bar", version: "1.1"}},
		{"zope.interface-7.1.1.tar.gz", want{kind: Sdist, name: "zope.interface", project: "zope-interface", version: "7.1.1"}},
		{"python-dateutil-2.8.2.tar.gz", want{kind: Sdist, name: "python-dateutil", project: "python-dateutil", version: "2.8.2"}},
		{"foo-1.0rc1.tar.gz", want{kind: Sdist, name: "foo", project: "foo", version: "1.0rc1"}},
		{"foo-2-1.tar.gz", want{kind: Sdist, name: "foo-2", project: "foo-2", version: "1"}},
	} {
		f, err := Parse(c.file)
		if err != nil {
			t.Errorf("Parse(%q): %v", c.file, err)
			continue
		}
		got := want{
			f.Kind, f.Name, f.Project, f.Version.String(), f.Build,
			strings.Join(f.Python, "."), strings.Join(f.ABI, "."), strings.Join(f.Platform, "."),
		}
		if got != c.want {
			t.Errorf("Parse(%q) = %+v, want %+v", c.file, got, c.want)
		}
	}
	for _, file := range []string{
		"six-1.17.0-py3-none.whl", "foo-1.0-py3-none-any-x-y.whl", "six-1.17.0-a-py3-none-any.whl", "foo-1.0-py3..py2-none-any.whl",
		"foo-1.0-py3-none-an/y.whl", "foo-x-py3-none-any.whl", "_foo-1.0-py3-none-any.whl", "foo__bar-1.0-py3-none-any.whl", "foo-1.0-py3-none-any.WHL",
		"six-1.17.0.egg", "six-1.17.0-py3.12.egg", "setup.exe", "foo-1.0.win32.exe", "foo-1.0.msi", "foo-1.0.tar.bz2", "foo-1.0.tgz",
		"foo.tar.gz", "foo-bar.tar.gz", "-1.0.tar.gz", "foo-.tar.gz", "../evil-1.0.tar.gz", "foo-1.0 .tar.gz", "foo-1.0.tar.gz\n",
		"föö-1.0.tar.gz", "foo-1.0", strings.Repeat("a", MaxFileName-len("-1.0.tar.gz")+1) + "-1.0.tar.gz",
	} {
		if f, err := Parse(file); !errors.Is(err, ErrInvalid) {
			t.Errorf("Parse(%q) = %+v, %v; want ErrInvalid", file, f, err)
		}
	}
	if got := mustParse(t, "six-1.17.0-py2.py3-none-any.whl").Tags(); !slices.Equal(got, []string{"py2-none-any", "py3-none-any"}) {
		t.Errorf("the compressed tag set expands to %v", got)
	}
	if got := mustParse(t, "six-1.17.0.tar.gz").Tags(); got != nil {
		t.Errorf("a source distribution has the tags %v", got)
	}
}

// TestR_PYPI_005_AFileNameIsReadForItsProject: read for a project, a source distribution splits after the project's name and a file of
// another project is told apart from a file name that follows no grammar.
func TestR_PYPI_005_AFileNameIsReadForItsProject(t *testing.T) {
	for _, c := range []struct{ file, project, name, version string }{
		{"python-dateutil-2.8.2.tar.gz", "python_dateutil", "python-dateutil", "2.8.2"},
		{"foo-2-1.tar.gz", "foo-2", "foo-2", "1"},
		{"foo-2-1.tar.gz", "foo", "foo", "2.post1"},
		{"Foo.Bar-1.0.tar.gz", "foo-bar", "Foo.Bar", "1.0"},
		{"six-1.17.0-py2.py3-none-any.whl", "Six", "six", "1.17.0"},
	} {
		f, err := ParseFor(c.file, c.project)
		if err != nil || f.Name != c.name || f.Version.String() != c.version {
			t.Errorf("ParseFor(%q, %q) = %q %q, %v; want %q %q", c.file, c.project, f.Name, f.Version.String(), err, c.name, c.version)
		}
	}
	for _, c := range []struct {
		file, project string
		err           error
	}{
		{"six-1.0.tar.gz", "seven", ErrOtherProject},
		{"six-1.17.0-py3-none-any.whl", "seven", ErrOtherProject},
		{"foo-bar-1.0.tar.gz", "foo", ErrOtherProject},
		{"foo-1.0.tar.bz2", "foo", ErrInvalid},
		{"foo-bar.tar.gz", "foo", ErrInvalid},
	} {
		if _, err := ParseFor(c.file, c.project); !errors.Is(err, c.err) {
			t.Errorf("ParseFor(%q, %q): %v, want %v", c.file, c.project, err, c.err)
		}
	}
}

// TestR_PYPI_005_BuildTagsOrderAsTheWheelFormatSays: no build tag first, then by the leading number, then by the rest as text.
func TestR_PYPI_005_BuildTagsOrderAsTheWheelFormatSays(t *testing.T) {
	order := []string{"", "1", "1a", "1b", "2", "10", "10_x"}
	for i := range order {
		for j := range order {
			want := 0
			if i < j {
				want = -1
			} else if i > j {
				want = 1
			}
			if got := CompareBuild(order[i], order[j]); got != want {
				t.Errorf("CompareBuild(%q, %q) = %d, want %d", order[i], order[j], got, want)
			}
		}
	}
	if CompareBuild("01", "1") != 0 {
		t.Error("the number of a build tag is compared by value")
	}
}

func mustParse(t *testing.T, file string) File {
	t.Helper()
	f, err := Parse(file)
	if err != nil {
		t.Fatal(err)
	}
	return f
}
