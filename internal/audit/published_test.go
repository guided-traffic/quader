package audit

import (
	"bytes"
	"encoding/json"
	"io/fs"
	"os"
	"path/filepath"
	"reflect"
	"slices"
	"strings"
	"testing"

	"github.com/santhosh-tekuri/jsonschema/v6"
)

// TestR_OPS_014_PackagePublishedDataIsItsSchema: package.published is written as a Published by every producer, and Published is the
// event's schema (R-OPS-014). Its members and their JSON names are the schema's properties, the members without omitempty its required
// ones, those of PublishedFile the properties and required members of a file; a Published with every member set and one with the
// required members alone validate, and a file without its digest does not. Every Go file of the binary that names the event, but the
// readers that only list it, builds it as an audit.Published, so a producer that writes a map of its own fails here. Milliseconds, the
// schema and the sources of internal/.
func TestR_OPS_014_PackagePublishedDataIsItsSchema(t *testing.T) {
	et, ok := Lookup(EventPackagePublished)
	if !ok {
		t.Fatal("package.published is not registered")
	}
	var schema struct {
		Properties map[string]struct {
			Items struct {
				Properties map[string]json.RawMessage `json:"properties"`
				Required   []string                   `json:"required"`
			} `json:"items"`
		} `json:"properties"`
		Required []string `json:"required"`
	}
	if err := json.Unmarshal([]byte(et.Schema), &schema); err != nil {
		t.Fatal(err)
	}
	members := func(v any) (all, required []string) {
		rt := reflect.TypeOf(v)
		for i := range rt.NumField() {
			name, opts, _ := strings.Cut(rt.Field(i).Tag.Get("json"), ",")
			all = append(all, name)
			if !strings.Contains(opts, "omitempty") {
				required = append(required, name)
			}
		}
		slices.Sort(all)
		slices.Sort(required)
		return all, required
	}
	keys := func(m map[string]json.RawMessage) []string {
		out := make([]string, 0, len(m))
		for k := range m {
			out = append(out, k)
		}
		slices.Sort(out)
		return out
	}
	props := map[string]json.RawMessage{}
	for k := range schema.Properties {
		props[k] = nil
	}
	all, required := members(Published{})
	if got := keys(props); !slices.Equal(all, got) {
		t.Errorf("Published has the members %q, the schema the properties %q", all, got)
	}
	if slices.Sort(schema.Required); !slices.Equal(required, schema.Required) {
		t.Errorf("Published requires %q, the schema %q", required, schema.Required)
	}
	file := schema.Properties["files"].Items
	all, required = members(PublishedFile{})
	if got := keys(file.Properties); !slices.Equal(all, got) {
		t.Errorf("PublishedFile has the members %q, the schema's file the properties %q", all, got)
	}
	if slices.Sort(file.Required); !slices.Equal(required, file.Required) {
		t.Errorf("PublishedFile requires %q, the schema's file %q", required, file.Required)
	}

	validate := compileSchema(t, et.Schema)
	full := Published{
		Package: "github.com/acme/lib", Version: "v1.4.0", Files: []PublishedFile{File("acme/lib/@v/v1.4.0.zip", [32]byte{1}, 812)},
		Format: "go", Unit: "github.com/acme/lib", CopiedFrom: "acme/go-remote", ZipHash: "h1:abc=", ModHash: "h1:def=", LeftOut: []string{"vendor"},
	}
	full.Guards("created", true)
	for name, p := range map[string]Published{"every member": full, "the required members": {Package: "a", Version: "1"}} {
		raw, err := p.Data()
		if err != nil {
			t.Fatal(err)
		}
		if err := validate(raw); err != nil {
			t.Errorf("%s: %s does not validate: %v", name, raw, err)
		}
	}
	if err := validate([]byte(`{"package":"a","version":"1","files":[{"path":"a","size":1}]}`)); err == nil {
		t.Error("a file without its digest validates")
	}

	readers := map[string]bool{"internal/bastionmain/feed.go": true, "internal/formatdata/nuget/journal_replay.go": true}
	root := filepath.Join("..", "..")
	var writers []string
	err := filepath.WalkDir(filepath.Join(root, "internal"), func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() || !strings.HasSuffix(p, ".go") || strings.HasSuffix(p, "_test.go") {
			return err
		}
		rel, _ := filepath.Rel(root, p)
		rel = filepath.ToSlash(rel)
		if strings.HasPrefix(rel, "internal/audit/") || readers[rel] {
			return nil
		}
		src, err := os.ReadFile(p) // #nosec G304 -- the repository's own sources
		if err != nil || !bytes.Contains(src, []byte("audit.EventPackagePublished")) {
			return err
		}
		writers = append(writers, rel)
		if !bytes.Contains(src, []byte("audit.Published{")) {
			t.Errorf("%s writes package.published without an audit.Published", rel)
		}
		return nil
	})
	if err != nil {
		t.Fatal(err)
	}
	if len(writers) < 10 {
		t.Errorf("found %d producers of package.published, want every format's: %q", len(writers), writers)
	}
}

// R-OCI-012, R-OPS-015: the event of a download names one of the deliveries Quader has, a mount's among them. Unit, literals.
func TestR_OCI_012_ADownloadsEventNamesAKnownDelivery(t *testing.T) {
	et, ok := Lookup(EventArtifactDownloaded)
	if !ok {
		t.Fatal("artifact.downloaded is not registered")
	}
	validate := compileSchema(t, et.Schema)
	for delivery, known := range map[string]bool{"link": true, "handover": true, "mount": true, "copy": false} {
		err := validate([]byte(`{"path":"app/_blobs/x","sha256":"` + strings.Repeat("ab", 32) + `","size":5,"delivery":"` + delivery + `"}`))
		if (err == nil) != known {
			t.Errorf("delivery %s: %v", delivery, err)
		}
	}
}

// compileSchema compiles an event's schema into a validator of its data.
func compileSchema(t *testing.T, schema string) func([]byte) error {
	t.Helper()
	doc, err := jsonschema.UnmarshalJSON(strings.NewReader(schema))
	if err != nil {
		t.Fatal(err)
	}
	c := jsonschema.NewCompiler()
	if err := c.AddResource("quader:audit/event", doc); err != nil {
		t.Fatal(err)
	}
	sch, err := c.Compile("quader:audit/event")
	if err != nil {
		t.Fatal(err)
	}
	return func(raw []byte) error {
		v, err := jsonschema.UnmarshalJSON(bytes.NewReader(raw))
		if err != nil {
			return err
		}
		return sch.Validate(v)
	}
}
