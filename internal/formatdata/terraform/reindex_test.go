package terraform

import "testing"

// TestR_TF_011_TheReindexReadsAnArchivesIdentityFromItsPath: the job writes the rows of an archive from its path alone, so it takes the
// stored layout of a module archive and nothing else: no other file, no name the format would not have written, no version outside
// R-TF-003. Unit, microseconds.
func TestR_TF_011_TheReindexReadsAnArchivesIdentityFromItsPath(t *testing.T) {
	for _, c := range []struct {
		path, name, version, file string
	}{
		{"modules/acme/network/aws/1.0.0/archive.tar.gz", "acme/network/aws", "1.0.0", "archive.tar.gz"},
		{"modules/acme/network/aws/2.0.0-rc.1/archive.zip", "acme/network/aws", "2.0.0-rc.1", "archive.zip"},
		{"modules/Acme/network/aws/1.0.0/archive.zip", "", "", ""},
		{"modules/acme/network/aws/1.0.0/other.tar.gz", "", "", ""},
		{"modules/acme/network/aws/1.0.0+build/archive.zip", "", "", ""},
		{"modules/acme/network/aws/versions", "", "", ""},
		{"modules/acme//aws/1.0.0/archive.zip", "", "", ""},
		{"providers/acme/inventory/1.0.0/archive.zip", "", "", ""},
	} {
		name, ver, file, ok := archiveAt(c.path)
		if ok != (c.name != "") || name != c.name || ver != c.version || file != c.file {
			t.Errorf("archiveAt(%q) = %q %q %q %v, want %q %q %q", c.path, name, ver, file, ok, c.name, c.version, c.file)
		}
	}
}
