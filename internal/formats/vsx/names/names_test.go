package names

import (
	"errors"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

func code(err error) string {
	var e *errs.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// R-VSX-003: an extension ID is <namespace>.<name> of the characters Open VSX's ExtensionValidator accepts, at tag v1.5.0.
func TestR_VSX_003_AnIDIsOpenVSXsNamespaceAndName(t *testing.T) {
	for s, want := range map[string]ID{
		"redhat.vscode-yaml":              {"redhat", "vscode-yaml"},
		"ms-python.python":                {"ms-python", "python"},
		"CodeInKlingon.git-worktree-menu": {"CodeInKlingon", "git-worktree-menu"},
		"a_b.c+d":                         {"a_b", "c+d"},
		"x$y.z~w":                         {"x$y", "z~w"},
		"0.1":                             {"0", "1"},
		"-a.-":                            {"-a", "-"},
		strings.Repeat("n", 255) + "." + strings.Repeat("e", 255): {strings.Repeat("n", 255), strings.Repeat("e", 255)},
	} {
		got, err := ParseID(s)
		if err != nil || got != want {
			t.Errorf("ParseID(%q) = %+v, %v, want %+v", s, got, err, want)
		}
		if got.String() != s {
			t.Errorf("ParseID(%q).String() = %q", s, got.String())
		}
	}
	for _, s := range []string{
		"", ".", "redhat", "redhat.", ".yaml", "a.b.c", "-.name", "red hat.yaml", "redhat.yaml/x", "red@hat.yaml", "redhät.yaml",
		"redhat.yaml\x00", "a\u202e.b", strings.Repeat("n", 256) + ".e", "n." + strings.Repeat("e", 256),
		strings.Repeat("n", 300) + "." + strings.Repeat("e", 300),
	} {
		if _, err := ParseID(s); code(err) != errs.CodeVSXInvalidName {
			t.Errorf("ParseID(%q) = %v, want vsx_invalid_name", s, err)
		}
	}
	if err := ValidNamespace("-"); code(err) != errs.CodeVSXInvalidName {
		t.Errorf(`ValidNamespace("-") = %v, want vsx_invalid_name`, err)
	}
	if err := ValidName("-"); err != nil {
		t.Errorf(`ValidName("-") = %v: Open VSX refuses "-" only as a namespace`, err)
	}
	_, err := ParseID("red hat.yaml")
	if err == nil || !strings.Contains(err.Error(), `namespace "red hat"`) {
		t.Errorf("the refusal does not name the part: %v", err)
	}
}

// R-VSX-003, Q-VSX-21: IDs are compared folded to lower case and kept in the spelling given.
func TestR_VSX_003_IDsCompareWithoutCase(t *testing.T) {
	a, _ := ParseID("CodeInKlingon.Git-Worktree-Menu")
	b, _ := ParseID("codeinklingon.git-worktree-menu")
	if !a.Equal(b) || a.Fold() != "codeinklingon.git-worktree-menu" {
		t.Errorf("fold: %q, %q, equal %v", a.Fold(), b.Fold(), a.Equal(b))
	}
	if a.String() != "CodeInKlingon.Git-Worktree-Menu" {
		t.Errorf("the spelling given is not kept: %q", a.String())
	}
	c, _ := ParseID("codeinklingon.other")
	if a.Equal(c) {
		t.Error("two extensions compare equal")
	}
}

// R-VSX-009, Q-VSX-11, Q-VSX-35: the gallery's identifiers are UUIDs of version 5 of the folded ID and the folded namespace in a
// namespace UUID that is itself the UUID of version 5 of the URL namespace and Quader's URL for the format.
func TestR_VSX_009_TheGallerysIdentifiersAreUUIDsOfTheFoldedNames(t *testing.T) {
	urlNamespace := mustUUIDBytes("6ba7b811-9dad-11d1-80b4-00c04fd430c8")                             // RFC 9562 section 6.6, NameSpace_URL
	dnsNamespace := mustUUIDBytes("6ba7b810-9dad-11d1-80b4-00c04fd430c8")                             // NameSpace_DNS
	if got := uuid5(dnsNamespace, "www.example.com"); got != "2ed6657d-e927-568b-95e1-2665a8aea6a2" { // RFC 9562 appendix A.4
		t.Fatalf("RFC 9562's example of version 5 = %s", got)
	}
	if got := uuid5(urlNamespace, "https://guided-traffic.com/products/quader/vsx"); got != GalleryNamespace {
		t.Errorf("GalleryNamespace is not its derivation: %s", got)
	}
	upper, _ := ParseID("RedHat.VSCode-YAML")
	lower, _ := ParseID("redhat.vscode-yaml")
	for _, c := range []struct{ got, want string }{
		{ExtensionUUID(lower), "2e01e907-d762-5bfe-96ff-232535c65e29"},
		{ExtensionUUID(upper), "2e01e907-d762-5bfe-96ff-232535c65e29"},
		{PublisherUUID("redhat"), "950f5efd-d04b-5261-ac8a-d3ca56c17b12"},
		{PublisherUUID("RedHat"), "950f5efd-d04b-5261-ac8a-d3ca56c17b12"},
	} {
		if c.got != c.want {
			t.Errorf("UUID = %s, want %s (Python's uuid.uuid5 of the same input)", c.got, c.want)
		}
	}
	if ExtensionUUID(lower) == PublisherUUID("redhat") {
		t.Error("an extension and its publisher share an identifier")
	}
}
