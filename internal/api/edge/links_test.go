package edge

import (
	"encoding/json"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/blob"
	"github.com/guided-traffic/quader/internal/items"
)

func TestDescribeItem(t *testing.T) {
	links := Links{Base: "https://quader.example.com/"}
	var d blob.Digest
	d[0] = 0x5b
	file := items.Item{
		Repository: qr("generic-local"), Path: "tools/wid get/widget 2.3.bin", Kind: items.KindFile, Size: 48213, Digest: d,
		SHA1: make([]byte, 20), MD5: make([]byte, 16), SHA512: make([]byte, 64), ContentStatus: "ok",
		CreatedAt: time.Date(2026, 10, 28, 9, 14, 3, 117_000_000, time.UTC), ModifiedAt: time.Date(2026, 10, 28, 9, 14, 3, 117_000_000, time.UTC),
		CreatedBy: "user:alice", DeclaredSHA256: d[:],
	}

	t.Run("R-STOR-016 a file is described with digests, urls, package null and the content address as ETag", func(t *testing.T) {
		raw, err := json.Marshal(DescribeItem(file, links, nil, ItemAudience{Address: true, Names: true}))
		if err != nil {
			t.Fatal(err)
		}
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if m["kind"] != "file" || m["size"] != float64(48213) || m["mediaType"] != "application/octet-stream" {
			t.Errorf("%s", raw)
		}
		if p, present := m["package"]; !present || p != nil {
			t.Errorf("package = %v (present %v)", p, present)
		}
		if p, present := m["upstreamUrl"]; !present || p != nil {
			t.Errorf("upstreamUrl = %v", p)
		}
		if m["downloadUrl"] != "https://quader.example.com/files/it/generic-local/tools/wid%20get/widget%202.3.bin" {
			t.Errorf("downloadUrl = %v", m["downloadUrl"])
		}
		if m["itemUrl"] != "https://quader.example.com/api/v1/projects/it/repositories/generic-local/items?path=tools%2Fwid+get%2Fwidget+2.3.bin" {
			t.Errorf("itemUrl = %v", m["itemUrl"])
		}
		if c := m["created"].(map[string]any); c["at"] != "2026-10-28T09:14:03.117Z" || c["by"] != "user:alice" {
			t.Errorf("created = %v", c)
		}
		if m["modified"].(map[string]any)["by"] != nil {
			t.Errorf("modified.by = %v, want null for a principal without a record", m["modified"])
		}
		if got := m["digests"].(map[string]any)["sha256"]; got != d.Hex() {
			t.Errorf("sha256 = %v", got)
		}
		if _, ok := m["declaredDigests"].(map[string]any)["sha256"]; !ok {
			t.Errorf("declaredDigests = %v", m["declaredDigests"])
		}
		if file.ETag() != `"`+d.Hex()+`"` {
			t.Errorf("ETag = %s", file.ETag())
		}
	})

	// A file stored as application/octet-stream before the table knew its name, or without a type, is described with the type a raw
	// download serves it with; a stored type that says something stands, and an operator's override reaches the description too.
	t.Run("R-OPS-034 the description names the type a raw download serves the file with", func(t *testing.T) {
		types := items.NewContentTypes(map[string]string{".sbom.json": "application/vnd.cyclonedx+json"})
		for _, c := range []struct{ path, stored, want string }{
			{"pkg/ui-2.4.0.tgz", "application/octet-stream", "application/gzip"},
			{"README.md", "", "text/markdown"},
			{"README.md", "text/plain", "text/plain"},
			{"out/app.sbom.json", "", "application/vnd.cyclonedx+json"},
			{"tool.bin", "", "application/octet-stream"},
		} {
			it := file
			it.Path, it.MediaType = c.path, c.stored
			if got := *DescribeItem(it, links, types, ItemAudience{Address: true, Names: true}).MediaType; got != c.want || got != types.Served(c.path, c.stored) {
				t.Errorf("%s stored as %q: described as %q, want %q", c.path, c.stored, got, c.want)
			}
		}
	})

	t.Run("R-API-025 a file carries the relative content route, a folder none", func(t *testing.T) {
		raw, _ := json.Marshal(DescribeItem(file, links, nil, ItemAudience{Address: true, Names: true}))
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if m["contentUrl"] != "/api/v1/projects/it/repositories/generic-local/content/tools/wid%20get/widget%202.3.bin" {
			t.Errorf("contentUrl = %v", m["contentUrl"])
		}
		raw, _ = json.Marshal(DescribeItem(items.Item{Repository: qr("generic-local"), Path: "tools", Kind: items.KindFolder}, links, nil, ItemAudience{Address: true, Names: true}))
		m = map[string]any{}
		_ = json.Unmarshal(raw, &m)
		if _, has := m["contentUrl"]; has {
			t.Errorf("a folder has contentUrl: %s", raw)
		}
	})

	t.Run("R-STOR-016 who uploaded and who changed the file is told only to a reader who is told names, the times to every reader", func(t *testing.T) {
		changed := file
		changed.ModifiedBy = "sa:deployer"
		for names, want := range map[bool][2]any{true: {"user:alice", "sa:deployer"}, false: {}} {
			raw, _ := json.Marshal(DescribeItem(changed, links, nil, ItemAudience{Address: true, Names: names}))
			var m map[string]map[string]any
			_ = json.Unmarshal(raw, &m)
			for i, stamp := range []string{"created", "modified"} {
				if by, has := m[stamp]["by"]; !has || by != want[i] || m[stamp]["at"] != "2026-10-28T09:14:03.117Z" {
					t.Errorf("names %v: %s = %v, want by %v", names, stamp, m[stamp], want[i])
				}
			}
		}
	})

	t.Run("R-STOR-016 the address a remote fetched a file from is told only to a reader who is shown it, null otherwise", func(t *testing.T) {
		cached := file
		cached.UpstreamURL = "https://registry.example.org/widget/-/widget-2.3.tgz"
		for shown, want := range map[bool]any{true: cached.UpstreamURL, false: nil} {
			raw, _ := json.Marshal(DescribeItem(cached, links, nil, ItemAudience{Address: shown}))
			var m map[string]any
			_ = json.Unmarshal(raw, &m)
			if got, has := m["upstreamUrl"]; !has || got != want {
				t.Errorf("shown %v: upstreamUrl = %v (present %v), want %v", shown, got, has, want)
			}
		}
	})

	t.Run("R-STOR-016 a folder carries explicit and the listing, no size and no digests", func(t *testing.T) {
		folder := items.Item{Repository: qr("generic-local"), Path: "tools", Kind: items.KindFolder, Explicit: true}
		raw, _ := json.Marshal(DescribeItem(folder, links, nil, ItemAudience{Address: true, Names: true}))
		var m map[string]any
		_ = json.Unmarshal(raw, &m)
		if m["kind"] != "folder" || m["explicit"] != true || m["listingUrl"] != "https://quader.example.com/api/v1/projects/it/repositories/generic-local/children?path=tools" {
			t.Errorf("%s", raw)
		}
		for _, k := range []string{"size", "digests", "downloadUrl"} {
			if _, ok := m[k]; ok {
				t.Errorf("a folder has %s", k)
			}
		}
	})

	t.Run("R-ARCH-007 a content link is built from one place, every segment encoded", func(t *testing.T) {
		got := links.File(qr("r"), "a b/c%d/é", false)
		if got != "https://quader.example.com/files/it/r/a%20b/c%25d/%C3%A9" || strings.Contains(got, "//files") {
			t.Errorf("File = %s", got)
		}
		if got := links.File(qr("r"), "dir", true); !strings.HasSuffix(got, "/dir/") {
			t.Errorf("a folder link ends in a slash: %s", got)
		}
	})
}
