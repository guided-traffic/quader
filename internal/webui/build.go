package webui

import (
	"crypto/sha256"
	"encoding/hex"
	"html"
	"io/fs"
	"strconv"
)

// BuildMeta is the name of the meta element through which a document tells its window the build it was served from (R-UI-213):
// the window compares it with the build every answer of the management API names, and loads its next navigation from
// the server once they differ.
const BuildMeta = "quader-build"

// BuildOf names the build a tree holds (R-UI-213): 16 hexadecimal characters of the SHA-256 over every file's path and
// content, empty for a tree without a locale's index.html (the placeholder of a binary built without the web build). The names of
// the hashed files cover the code before the translations go in (hashed.go), so a change of a translation alone keeps every name;
// the contents are read for that reason. It reads the whole tree once: 6.7 MiB for two locales, some 15 ms.
func BuildOf(assets fs.FS) string {
	if assets == nil {
		return ""
	}
	built, err := fs.Glob(assets, "*/index.html")
	if err != nil || len(built) == 0 {
		return ""
	}
	h := sha256.New()
	err = fs.WalkDir(assets, ".", func(p string, d fs.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return err
		}
		data, err := fs.ReadFile(assets, p)
		if err != nil {
			return err
		}
		// The path and the length first, so that no two trees run into one stream of bytes.
		_, _ = h.Write([]byte(p + "\x00" + strconv.Itoa(len(data)) + "\x00"))
		_, _ = h.Write(data)
		return nil
	})
	if err != nil {
		return ""
	}
	return hex.EncodeToString(h.Sum(nil))[:16]
}

// buildMetaTag is the element [Options.Build] puts into the head of every document.
func buildMetaTag(build string) []byte {
	if build == "" {
		return nil
	}
	return []byte(`<meta name="` + BuildMeta + `" content="` + html.EscapeString(build) + `">`)
}
