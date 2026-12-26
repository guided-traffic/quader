package app

import (
	"maps"
	"strings"
	"testing"

	"go.yaml.in/yaml/v3"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
)

// TestTheAPIDocumentIsParsedOncePerProcess: every App of a process reads the one parse of the embedded management API document
// (Q-OPS-157, Q-ARCH-583). A replica runs one App; the tests of this package and the integration harness start many in one
// process, and each paid 0.04 to 0.07 s for its own parse.
func TestTheAPIDocumentIsParsedOncePerProcess(t *testing.T) {
	t.Run("two Apps of one process share one parse of the document", func(t *testing.T) {
		a, b := &App{}, &App{}
		da, err := a.apiDocument()
		if err != nil {
			t.Fatal(err)
		}
		db, err := b.apiDocument()
		if err != nil {
			t.Fatal(err)
		}
		if da != db {
			t.Fatal("two Apps hold two parses of the API document")
		}
		if len(da.Operations()) == 0 {
			t.Fatal("the shared document has no operations")
		}
	})
}

// TestR_API_002_ThePublicOperationsAreTheDocumentsDeclarations holds the table the authentication stage reads against the document
// itself, read here without the table's code: every management operation declared public, or public by a switch, and those among
// them that ignore credentials (R-API-087).
func TestR_API_002_ThePublicOperationsAreTheDocumentsDeclarations(t *testing.T) {
	var doc struct {
		Paths map[string]map[string]any `yaml:"paths"`
	}
	if err := yaml.Unmarshal(v1.EmbeddedYAML(), &doc); err != nil {
		t.Fatal(err)
	}
	wantPublic, wantIgnored := map[string]bool{}, map[string]bool{}
	for path, item := range doc.Paths {
		if !strings.HasPrefix(path, "/api/v1/") || strings.HasPrefix(path, "/api/v1/projects/{projectKey}/repositories/{repoKey}/content/") {
			continue
		}
		for method, v := range item {
			op, ok := v.(map[string]any)
			if !ok {
				continue
			}
			perm, _ := op["x-quader-permission"].(map[string]any)
			pattern := strings.ToUpper(method) + " " + path
			if perm["public"] == true || perm["publicSwitch"] != nil {
				wantPublic[pattern] = true
			}
			if op["x-quader-credentials"] == "ignored" {
				wantIgnored[pattern] = true
			}
		}
	}
	public, ignored, err := (&App{}).publicOperations()
	if err != nil {
		t.Fatal(err)
	}
	if len(wantPublic) == 0 || !maps.Equal(public, wantPublic) {
		t.Errorf("public operations: table %d, document %d", len(public), len(wantPublic))
	}
	if !maps.Equal(ignored, wantIgnored) {
		t.Errorf("operations that ignore credentials: table %v, document %v", ignored, wantIgnored)
	}
	// The browser's start of terraform login: an ended session's cookie does not stand before the approval page (R-AUTH-036).
	if !ignored["GET /api/v1/auth/code/authorize"] {
		t.Error("the authorization request of terraform login reads the caller's credential")
	}
}
