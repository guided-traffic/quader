package manual

import (
	"bytes"
	"crypto/sha256"
	"encoding/base32"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"html"
	"io"
	"io/fs"
	"path"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/yuin/goldmark/ast"
	"github.com/yuin/goldmark/util"
)

// The illustrations of a page (R-UI-276, Q-UI-1673, Q-UI-1674):
//
//   - a diagram is a ```mermaid block at the top level of a page; `make docs-diagrams` (web/scripts/docs-diagrams.mjs) draws it to
//     _diagrams/<DiagramHash>.svg, in the site's diagram tokens, and the site inlines that SVG;
//   - a screenshot is an image paragraph `![alt](../shots/<id>.light.webp)`; `make docs-shots` takes it from the render seed as
//     shots/<id>.light.webp, shots/<id>.dark.webp and shots/<id>.aria (its region's accessibility snapshot, which the renders compare to
//     find a stale shot), and the site serves both pictures under hashed names below AssetDir and shows the one of the reader's scheme.

// DiagramDir holds the drawn diagrams and their manifest.
const DiagramDir = "_diagrams"

// ManifestFile names Mermaid's version and the diagrams drawn with it.
const ManifestFile = DiagramDir + "/manifest.json"

// ShotDir holds the screenshots.
const ShotDir = "shots"

// shotExt is the one format of a screenshot's pictures, lossless WebP (Q-UI-2548): the pages name it, the site serves it, and any
// other file of ShotDir stops Load. web/e2e/renders/docs-shots.ts writes it.
const shotExt = ".webp"

// The bounds of the screenshots (R-UI-276): a picture is a cropped region, and all of them together are what the image carries.
// A format's page shows its setup-<id> shot outside the bound of all, so that every new format has room for one.
const (
	maxShotBytes  = 64 << 10
	maxShotsBytes = 6 << 20
)

// The schemes a screenshot is taken in.
const (
	SchemeLight = "light"
	SchemeDark  = "dark"
)

var (
	// shotRef is the destination of a screenshot in a page, relative to its section's directory.
	shotRef = regexp.MustCompile(`^\.\./shots/([a-z0-9]+(?:-[a-z0-9]+)*)\.light` + regexp.QuoteMeta(shotExt) + `$`)
	// shotFile is a file of ShotDir: its screenshot, and its scheme if it is a picture.
	shotFile = regexp.MustCompile(`^([a-z0-9]+(?:-[a-z0-9]+)*)\.(?:(light|dark)` + regexp.QuoteMeta(shotExt) + `|aria)$`)
	// svgTitle is the title the drawing gives a diagram.
	svgTitle = regexp.MustCompile(`<title id="d-[0-9a-f]{12}-title">([^<]+)</title>`)
)

// Manifest is _diagrams/manifest.json.
type Manifest struct {
	// Mermaid is the version of mermaid that drew the diagrams; the test holds it to web/package.json's.
	Mermaid string `json:"mermaid"`
	// Diagrams maps the hash of every drawn block to the page that holds it.
	Diagrams map[string]string `json:"diagrams"`
}

// ReadManifest reads the diagrams' manifest from the sources.
func ReadManifest(fsys fs.FS) (Manifest, error) {
	var mf Manifest
	raw, err := fs.ReadFile(fsys, ManifestFile)
	if err != nil {
		return mf, fmt.Errorf("manual: %w", err)
	}
	if err := json.Unmarshal(raw, &mf); err != nil {
		return mf, fmt.Errorf("manual: %s: %w", ManifestFile, err)
	}
	return mf, nil
}

// DiagramHash names the SVG of a Mermaid block: the first twelve hex digits of the SHA-256 of its lines, each with its newline, as
// web/scripts/docs-diagrams.mjs computes them.
func DiagramHash(code []byte) string {
	sum := sha256.Sum256(code)
	return hex.EncodeToString(sum[:])[:12]
}

// diagram is a drawn diagram as a page inlines it.
type diagram struct {
	hash  string
	svg   []byte
	title string
}

// loadDiagram reads and checks the SVG of a block: drawn by the script (its id, its title, one style element), with nothing a
// page may not run.
func loadDiagram(fsys fs.FS, code []byte) (*diagram, error) {
	hash := DiagramHash(code)
	file := DiagramDir + "/" + hash + ".svg"
	svg, err := fs.ReadFile(fsys, file)
	if err != nil {
		return nil, fmt.Errorf("a Mermaid block has no drawing %s: run make docs-diagrams", file)
	}
	svg = bytes.TrimSpace(svg)
	t := svgTitle.FindSubmatch(svg)
	switch {
	case !bytes.HasPrefix(svg, []byte(`<svg id="d-`+hash+`"`)):
		return nil, fmt.Errorf("%s is not the drawing of its block", file)
	case t == nil:
		return nil, fmt.Errorf("%s has no title (accTitle)", file)
	case bytes.Count(svg, []byte("<style>")) != 1:
		return nil, fmt.Errorf("%s holds no style element or more than one", file)
	case bytes.Contains(svg, []byte("<script")), bytes.Contains(svg, []byte("<foreignObject")), bytes.Contains(svg, []byte(` style="`)):
		return nil, fmt.Errorf("%s holds a script, a foreign object or a style attribute", file)
	}
	return &diagram{hash: hash, svg: svg, title: html.UnescapeString(string(t[1]))}, nil
}

// shot is a screenshot as a page shows it.
type shot struct {
	id, alt       string
	width, height int
}

// ShotName is the name below AssetDir under which the site serves a picture of a screenshot: its scheme and the first eight
// characters of the base32 of its SHA-256, so that the name changes with the picture and is served as immutable (R-HA-020).
func ShotName(id, scheme string, data []byte) string {
	sum := sha256.Sum256(data)
	return ShotDir + "/" + id + "." + scheme + "-" + base32.StdEncoding.EncodeToString(sum[:5]) + shotExt
}

// webpSize reads the width and height of a lossless WebP from its header: the RIFF container whose first chunk is VP8L, then the
// signature 0x2f and 14 bits each of the width and the height less one. A lossy picture, or one with an extended header, is none.
func webpSize(data []byte) (int, int, bool) {
	if len(data) < 25 || string(data[:4]) != "RIFF" || string(data[8:16]) != "WEBPVP8L" || data[20] != 0x2f {
		return 0, 0, false
	}
	bits := binary.LittleEndian.Uint32(data[21:25])
	return int(bits&0x3fff) + 1, int(bits>>14&0x3fff) + 1, true
}

// loadShot checks a screenshot a page names: both pictures, within the bound, of one size, and its fingerprint.
func loadShot(fsys fs.FS, id, alt string) (*shot, error) {
	light, err := fs.ReadFile(fsys, ShotDir+"/"+id+"."+SchemeLight+shotExt)
	if err != nil {
		return nil, fmt.Errorf("the screenshot %s has no light picture: run make docs-shots GREP=%s", id, id)
	}
	dark, err := fs.ReadFile(fsys, ShotDir+"/"+id+"."+SchemeDark+shotExt)
	if err != nil {
		return nil, fmt.Errorf("the screenshot %s has no dark picture: run make docs-shots GREP=%s", id, id)
	}
	if _, err := fs.Stat(fsys, ShotDir+"/"+id+".aria"); err != nil {
		return nil, fmt.Errorf("the screenshot %s has no fingerprint %s.aria: run make docs-shots GREP=%s", id, id, id)
	}
	w, h, ok := webpSize(light)
	w2, h2, ok2 := webpSize(dark)
	switch {
	case !ok || !ok2:
		return nil, fmt.Errorf("a picture of the screenshot %s is no lossless WebP: run make docs-shots GREP=%s", id, id)
	case w != w2 || h != h2:
		return nil, fmt.Errorf("the pictures of the screenshot %s differ in size (%d×%d, %d×%d)", id, w, h, w2, h2)
	case len(light) > maxShotBytes || len(dark) > maxShotBytes:
		return nil, fmt.Errorf("a picture of the screenshot %s exceeds %d KiB: crop a smaller region", id, maxShotBytes>>10)
	}
	return &shot{id: id, alt: alt, width: w, height: h}, nil
}

// checkIllustrationFiles refuses a drawing or a screenshot no page shows, and screenshots that together exceed their bound; the
// setup shots of the format pages (setupShots, page to id) are not counted.
func checkIllustrationFiles(fsys fs.FS, diagrams, shots map[string]bool, setupShots map[string]string) []error {
	var problems []error
	svgs, _ := fs.Glob(fsys, DiagramDir+"/*.svg")
	for _, f := range svgs {
		if !diagrams[strings.TrimSuffix(path.Base(f), ".svg")] {
			problems = append(problems, fmt.Errorf("%s: no page has its block: run make docs-diagrams", f))
		}
	}
	if len(diagrams) > 0 || len(svgs) > 0 {
		mf, err := ReadManifest(fsys)
		if err != nil {
			problems = append(problems, err)
		} else if len(mf.Diagrams) != len(diagrams) {
			problems = append(problems, fmt.Errorf("%s names %d diagrams, the pages hold %d: run make docs-diagrams", ManifestFile, len(mf.Diagrams), len(diagrams)))
		}
	}
	files, _ := fs.ReadDir(fsys, ShotDir)
	setup := map[string]bool{}
	for _, id := range setupShots {
		setup[id] = true
	}
	total := 0
	for _, f := range files {
		m := shotFile.FindStringSubmatch(f.Name())
		if m == nil {
			problems = append(problems, fmt.Errorf("%s/%s: not a screenshot's picture (<id>.light%s, <id>.dark%s) or fingerprint: make docs-shots writes them", ShotDir, f.Name(), shotExt, shotExt))
			continue
		}
		if !shots[m[1]] {
			problems = append(problems, fmt.Errorf("%s/%s: no page shows the screenshot %s", ShotDir, f.Name(), m[1]))
		}
		if m[2] != "" && !setup[m[1]] {
			if info, err := f.Info(); err == nil {
				total += int(info.Size())
			}
		}
	}
	if total > maxShotsBytes {
		problems = append(problems, fmt.Errorf("%s: the screenshots take %d KiB, more than %d MiB (the format pages' setup shots not counted)", ShotDir, total>>10, maxShotsBytes>>20))
	}
	return problems
}

// SiteAssets is the tree the site serves below AssetDir: the build of its styles and script, and the pictures of its screenshots
// under their hashed names (ShotName), which the replicas also publish to the UI's shared asset store.
func SiteAssets(build, sources fs.FS) (fs.FS, error) {
	t := &assetTree{build: build, shots: map[string][]byte{}}
	pictures, err := fs.Glob(sources, ShotDir+"/*"+shotExt)
	if err != nil {
		return nil, err
	}
	for _, f := range pictures {
		m := shotFile.FindStringSubmatch(path.Base(f))
		if m == nil {
			continue
		}
		data, err := fs.ReadFile(sources, f)
		if err != nil {
			return nil, err
		}
		t.shots[path.Base(ShotName(m[1], m[2], data))] = data
	}
	return t, nil
}

// assetTree overlays the build with the directory ShotDir of the screenshots' pictures.
type assetTree struct {
	build fs.FS
	shots map[string][]byte
}

func (t *assetTree) Open(name string) (fs.File, error) {
	if !fs.ValidPath(name) {
		return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrInvalid}
	}
	if name == ShotDir {
		return &memFile{info: memInfo{name: ShotDir, dir: true}}, nil
	}
	if base, ok := strings.CutPrefix(name, ShotDir+"/"); ok {
		data, found := t.shots[base]
		if !found {
			return nil, &fs.PathError{Op: "open", Path: name, Err: fs.ErrNotExist}
		}
		return &memFile{info: memInfo{name: base, size: int64(len(data))}, r: bytes.NewReader(data)}, nil
	}
	return t.build.Open(name)
}

func (t *assetTree) ReadDir(name string) ([]fs.DirEntry, error) {
	switch name {
	case ShotDir:
		names := make([]string, 0, len(t.shots))
		for n := range t.shots {
			names = append(names, n)
		}
		sort.Strings(names)
		out := make([]fs.DirEntry, 0, len(names))
		for _, n := range names {
			out = append(out, fs.FileInfoToDirEntry(memInfo{name: n, size: int64(len(t.shots[n]))}))
		}
		return out, nil
	case ".":
		entries, err := fs.ReadDir(t.build, ".")
		if err != nil {
			return nil, err
		}
		if len(t.shots) > 0 {
			entries = append(entries, fs.FileInfoToDirEntry(memInfo{name: ShotDir, dir: true}))
			sort.Slice(entries, func(i, j int) bool { return entries[i].Name() < entries[j].Name() })
		}
		return entries, nil
	}
	return fs.ReadDir(t.build, name)
}

// memFile is a picture of the overlay, or its directory.
type memFile struct {
	info memInfo
	r    *bytes.Reader
}

func (f *memFile) Stat() (fs.FileInfo, error) { return f.info, nil }
func (f *memFile) Close() error               { return nil }
func (f *memFile) Read(p []byte) (int, error) {
	if f.r == nil {
		return 0, io.EOF
	}
	return f.r.Read(p)
}

type memInfo struct {
	name string
	size int64
	dir  bool
}

func (i memInfo) Name() string { return i.name }
func (i memInfo) Size() int64  { return i.size }
func (i memInfo) Mode() fs.FileMode {
	if i.dir {
		return fs.ModeDir | 0o555
	}
	return 0o444
}
func (i memInfo) ModTime() time.Time { return time.Time{} }
func (i memInfo) IsDir() bool        { return i.dir }
func (i memInfo) Sys() any           { return nil }

// containsSlot names a slot of the server's that a page's text holds, or "".
func containsSlot(raw []byte) string {
	for _, slot := range []string{VersionSlot, SchemeSlot, ThemeSlot, NonceSlot} {
		if bytes.Contains(raw, []byte(slot)) {
			return slot
		}
	}
	return ""
}

// illustrate turns a page's Mermaid blocks into their drawings and its image paragraphs into its screenshots, and refuses any
// other image.
func (r *siteRenderer) illustrate(fsys fs.FS, ps *pageSource) []error {
	var problems []error
	key := ps.page.Key()
	seen := map[string]bool{}
	for _, b := range ps.mermaid {
		if _, top := b.Parent().(*ast.Document); !top {
			problems = append(problems, fmt.Errorf("%s: a Mermaid block inside a list, quote or alert; write it at the top level of the page", key))
			continue
		}
		var code bytes.Buffer
		for i := 0; i < b.Lines().Len(); i++ {
			seg := b.Lines().At(i)
			code.Write(seg.Value(ps.src))
		}
		d, err := loadDiagram(fsys, code.Bytes())
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", key, err))
			continue
		}
		if seen[d.hash] {
			problems = append(problems, fmt.Errorf("%s: the same Mermaid block twice", key))
			continue
		}
		seen[d.hash] = true
		r.diagrams[d.hash] = true
		b.Parent().ReplaceChild(b.Parent(), b, &diagramNode{d: d})
	}
	for _, img := range ps.images {
		dest := string(img.Destination)
		m := shotRef.FindStringSubmatch(dest)
		para, alone := img.Parent().(*ast.Paragraph)
		alt := strings.TrimSpace(plainText(img, ps.src))
		switch {
		case m == nil:
			problems = append(problems, fmt.Errorf("%s: the image %s; a page shows screenshots only, as ../shots/<id>.light%s", key, dest, shotExt))
			continue
		case !alone || para.ChildCount() != 1:
			problems = append(problems, fmt.Errorf("%s: the screenshot %s is not a paragraph of its own", key, m[1]))
			continue
		case alt == "":
			problems = append(problems, fmt.Errorf("%s: the screenshot %s has no alternative text", key, m[1]))
			continue
		}
		s, err := loadShot(fsys, m[1], alt)
		if err != nil {
			problems = append(problems, fmt.Errorf("%s: %w", key, err))
			continue
		}
		light, _ := fs.ReadFile(fsys, ShotDir+"/"+s.id+"."+SchemeLight+shotExt)
		dark, _ := fs.ReadFile(fsys, ShotDir+"/"+s.id+"."+SchemeDark+shotExt)
		r.shots[s.id] = true
		if ps.page.Section.ID == "formats" && strings.HasPrefix(s.id, "setup-") {
			if other := r.setupShots[key]; other != "" && other != s.id {
				problems = append(problems, fmt.Errorf("%s: a format's page shows one setup shot, not %s and %s", key, other, s.id))
			}
			r.setupShots[key] = s.id
		}
		node := &shotNode{s: s, light: r.m.base + AssetDir + ShotName(s.id, SchemeLight, light), dark: r.m.base + AssetDir + ShotName(s.id, SchemeDark, dark)}
		para.Parent().ReplaceChild(para.Parent(), para, node)
	}
	return problems
}

// renderDiagram inlines a drawing in its frame with the button that shows it large; its style element carries the nonce the
// server fills per response, which the site's CSP requires of a style element.
func renderDiagram(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	d := node.(*diagramNode).d
	svg := bytes.Replace(d.svg, []byte("<style>"), []byte(`<style nonce="`+NonceSlot+`">`), 1)
	_, _ = w.WriteString("<figure class=\"diagram\">\n<div class=\"diagram-frame\">")
	_, _ = w.Write(svg)
	fmt.Fprintf(w, "</div>\n<button class=\"zoom\" type=\"button\" aria-label=\"Enlarge: %s\"><span class=\"icon\" aria-hidden=\"true\">zoom_in</span></button>\n</figure>\n",
		html.EscapeString(d.title))
	return ast.WalkSkipChildren, nil
}

// renderShot writes a screenshot as both pictures, of which the stylesheet shows the one of the reader's scheme, in a button that
// shows it large.
func renderShot(w util.BufWriter, _ []byte, node ast.Node, entering bool) (ast.WalkStatus, error) {
	if !entering {
		return ast.WalkContinue, nil
	}
	n := node.(*shotNode)
	alt := html.EscapeString(n.s.alt)
	fmt.Fprintf(w, "<figure class=\"shot\">\n<button class=\"zoom shot-open\" type=\"button\" aria-label=\"Enlarge: %s\">", alt)
	for _, p := range []struct{ scheme, src string }{{SchemeLight, n.light}, {SchemeDark, n.dark}} {
		fmt.Fprintf(w, "<img class=\"shot-%s\" src=\"%s\" alt=\"%s\" width=\"%d\" height=\"%d\" loading=\"lazy\" decoding=\"async\">",
			p.scheme, html.EscapeString(p.src), alt, n.s.width, n.s.height)
	}
	_, _ = w.WriteString("</button>\n</figure>\n")
	return ast.WalkSkipChildren, nil
}
