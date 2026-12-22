package rows

import "testing"

// R-DEB-007: the properties of a stored file list its identity and its coordinates, sorted.
func TestR_DEB_007_FilePropertiesListTheCoordinates(t *testing.T) {
	b := Binary{Package: "hello", Version: "2.10-3", Architecture: "amd64", Source: "hello"}
	got := FileProperties(b, []Coordinate{{Suite: "testing", Component: "main"}, {Suite: "stable", Component: "main"}})
	if got["deb.coordinate"] != "stable/main,testing/main" || got["deb.package"] != "hello" || got["deb.architecture"] != "amd64" {
		t.Errorf("properties = %v", got)
	}
	if _, ok := FileProperties(b, nil)["deb.coordinate"]; ok {
		t.Error("a file without coordinates has a coordinate property")
	}
}
