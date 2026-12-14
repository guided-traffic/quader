package generic

import (
	"testing"
)

// TestR_GENERIC_012_TheMavenLayoutNamesModulesAndVersions: generic.moduleLayout maven reads a release's and a snapshot build's file, its
// signature and checksum files as the module's at its version; a maven-metadata.xml, a base-version name and a path outside the layout
// are no module's file; none, an absent member and another value identify no module. Unit, microseconds, strings.
func TestR_GENERIC_012_TheMavenLayoutNamesModulesAndVersions(t *testing.T) {
	for _, doc := range []string{``, `{}`, `{"generic":{}}`, `{"generic":{"moduleLayout":"none"}}`, `{"generic":`} {
		if (Format{}).ModuleLayout([]byte(doc)) != nil {
			t.Errorf("%s identifies modules", doc)
		}
	}
	ml := Format{}.ModuleLayout([]byte(`{"key":"tools","generic":{"moduleLayout":"maven"}}`))
	if ml == nil {
		t.Fatal("moduleLayout maven identifies no modules")
	}
	for path, want := range map[string]string{
		"org/acme/app/2.1.0/app-2.1.0.jar":                                "org.acme:app@2.1.0",
		"org/acme/app/2.1.0/app-2.1.0-sources.jar.sha256":                 "org.acme:app@2.1.0",
		"org/acme/app/2.1.0/app-2.1.0.pom.asc":                            "org.acme:app@2.1.0",
		"org/acme/app/2.2-SNAPSHOT/app-2.2-20261213.101500-7.tar.gz":      "org.acme:app@2.2-SNAPSHOT",
		"org/acme/app/maven-metadata.xml":                                 "",
		"org/acme/app/2.2-SNAPSHOT/app-2.2-SNAPSHOT.jar":                  "",
		"tools/linux/kubectl":                                             "",
		"org/acme/app/2.1.0/other-2.1.0.jar":                              "",
		"org/acme/app/2.1.0/app-2.1.0.jar/../../../../etc/passwd-2.1.jar": "",
	} {
		m, v, ok := ml.Module(path)
		got := ""
		if ok {
			got = m + "@" + v
		}
		if got != want {
			t.Errorf("Module(%q) = %q, want %q", path, got, want)
		}
	}
	if f, ok := ml.Folder("org.acme.tools:app"); !ok || f != "org/acme/tools/app" {
		t.Errorf("Folder = %q, %v", f, ok)
	}
	for _, bad := range []string{"app", "org.acme:", ":app", "org/acme:app", "org.acme:app/x", "org..acme:app"} {
		if _, ok := ml.Folder(bad); ok {
			t.Errorf("Folder(%q) names a module", bad)
		}
	}
	k1, pre1, ok1 := ml.Version("1.10")
	k2, pre2, ok2 := ml.Version("1.9")
	_, preRC, _ := ml.Version("2.0-rc1")
	if !ok1 || !ok2 || pre1 || pre2 || !preRC || string(k1) <= string(k2) {
		t.Errorf("Version: 1.10 must sort above 1.9 as releases, 2.0-rc1 is a pre-release (%v %v %v)", ok1, ok2, preRC)
	}
	if _, _, ok := ml.Version("1.0 "); ok {
		t.Error("a string with a space is a version")
	}
	if maj, minor, patch, _, ok := ml.VersionLine("4.3-SNAPSHOT"); !ok || maj+"."+minor+"."+patch != "4.3.0" {
		t.Errorf("VersionLine(4.3-SNAPSHOT) = %s.%s.%s, %v", maj, minor, patch, ok)
	}
}
