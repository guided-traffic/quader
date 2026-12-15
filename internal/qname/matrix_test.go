package qname

import "testing"

// TestR_STOR_009_TheOneCutOfMatrixParameters: the cut every reader of an address uses removes the parameters of the repository-key
// segment and nothing else; an /api/ address loses them only where its format takes them. Unit, microseconds.
func TestR_STOR_009_TheOneCutOfMatrixParameters(t *testing.T) {
	for _, tc := range []struct {
		in       string
		n        int
		want, ps string
		ok       bool
	}{
		{"/files/web/generic-local;build.number=17;t=a,b/a/b.bin", FilesKeySegment, "/files/web/generic-local/a/b.bin", "build.number=17;t=a,b", true},
		{"/api/maven/web/maven-local;build.number=17/org/acme/lib/maven-metadata.xml", APIKeySegment, "/api/maven/web/maven-local/org/acme/lib/maven-metadata.xml", "build.number=17", true},
		{"/api/maven/web/maven-local;build.number=17", APIKeySegment, "/api/maven/web/maven-local", "build.number=17", true},
		{"/files/web/generic-local/a;b=c.txt", FilesKeySegment, "/files/web/generic-local/a;b=c.txt", "", false},
		{"/files/web", FilesKeySegment, "/files/web", "", false},
	} {
		got, ps, ok := CutPathMatrix(tc.in, tc.n)
		if got != tc.want || ps != tc.ps || ok != tc.ok {
			t.Errorf("CutPathMatrix(%q, %d) = %q %q %v, want %q %q %v", tc.in, tc.n, got, ps, ok, tc.want, tc.ps, tc.ok)
		}
	}
	maven := func(format string) bool { return format == "maven" }
	for _, tc := range []struct {
		in, want string
		ok       bool
	}{
		{"/api/maven/web/maven-local;build.number=17/org/acme/lib/1.0/lib-1.0.jar", "/api/maven/web/maven-local/org/acme/lib/1.0/lib-1.0.jar", true},
		{"/api/npm/web/npm-local;a=b/left-pad", "/api/npm/web/npm-local;a=b/left-pad", false},
		{"/files/web/maven-local;a=b/x", "/files/web/maven-local;a=b/x", false},
		{"/api/v1/projects;a=b", "/api/v1/projects;a=b", false},
		{"/v2/web/docker;a=b/app/manifests/1", "/v2/web/docker;a=b/app/manifests/1", false},
	} {
		if got, ok := CutAddressMatrix(tc.in, maven); got != tc.want || ok != tc.ok {
			t.Errorf("CutAddressMatrix(%q) = %q %v, want %q %v", tc.in, got, ok, tc.want, tc.ok)
		}
	}
	if got, ok := CutAddressMatrix("/api/maven/web/m;a=b/x", nil); ok || got != "/api/maven/web/m;a=b/x" {
		t.Errorf("without facts: %q %v", got, ok)
	}
}
