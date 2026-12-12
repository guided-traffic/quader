package dist

import (
	"reflect"
	"testing"
)

// TestR_PYPI_023_ARequiresDistLineIsReadAsPEP508WritesIt: the name, the extras, the specifier set with or without parentheses, a direct
// reference whose URL holds a ";" and the marker; a line that names no project, leaves a bracket open or holds no PEP 440 set is
// refused. Literals, microseconds.
func TestR_PYPI_023_ARequiresDistLineIsReadAsPEP508WritesIt(t *testing.T) {
	for in, want := range map[string]Requirement{
		"six":                   {Name: "six"},
		"requests (>=2.8.1,<3)": {Name: "requests", Specifier: ">=2.8.1,<3"},
		`rich[jupyter, pretty]>=13; extra == "x"`:             {Name: "rich", Extras: []string{"jupyter", "pretty"}, Specifier: ">=13", Marker: `extra == "x"`},
		`zope.interface ; python_version < "3.9"`:             {Name: "zope.interface", Marker: `python_version < "3.9"`},
		"pip @ https://h.example/p;v=1.whl ; os_name == 'nt'": {Name: "pip", URL: "https://h.example/p;v=1.whl", Marker: "os_name == 'nt'"},
		"pip@file:///tmp/pip.whl":                             {Name: "pip", URL: "file:///tmp/pip.whl"},
	} {
		got, err := ParseRequirement(in)
		if err != nil || !reflect.DeepEqual(got, want) {
			t.Errorf("%q: %+v %v, want %+v", in, got, err, want)
		}
	}
	for _, in := range []string{"", ">=1.0", "six[extra >=1", "six >>1", "six (>=1", "pip @ ", "pip @ https://h.example/p.whl and more"} {
		if r, err := ParseRequirement(in); err == nil {
			t.Errorf("%q read as %+v", in, r)
		}
	}
}
