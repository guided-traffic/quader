package jar

import (
	"archive/zip"
	"bytes"
	"compress/flate"
	"context"
	"encoding/binary"
	"errors"
	"fmt"
	"hash/crc32"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

type entry struct {
	name     string
	content  []byte
	declared uint64 // a size the entry declares other than its own: a bomb's
}

// class is the start of a class file of a major version, and a few bytes of its constant pool.
func class(major uint16) []byte {
	b := binary.BigEndian.AppendUint32(nil, classMagic)
	b = binary.BigEndian.AppendUint16(b, 0)
	b = binary.BigEndian.AppendUint16(b, major)
	return append(b, 0, 2, 1, 0, 1, 'A')
}

const pluginXML = `<plugin><name>Acme Maven Plugin</name><groupId>org.acme</groupId><artifactId>acme-maven-plugin</artifactId><version>1.0</version>
<goalPrefix> acme </goalPrefix></plugin>`

func build(t *testing.T, entries ...entry) []byte {
	t.Helper()
	var buf bytes.Buffer
	zw := zip.NewWriter(&buf)
	for _, e := range entries {
		if e.declared == 0 {
			w, err := zw.CreateHeader(&zip.FileHeader{Name: e.name, Method: zip.Deflate})
			if err != nil {
				t.Fatal(err)
			}
			if _, err := w.Write(e.content); err != nil {
				t.Fatal(err)
			}
			continue
		}
		var raw bytes.Buffer
		fw, _ := flate.NewWriter(&raw, flate.BestCompression)
		_, _ = fw.Write(e.content)
		_ = fw.Close()
		w, err := zw.CreateRaw(&zip.FileHeader{
			Name: e.name, Method: zip.Deflate, CRC32: crc32.ChecksumIEEE(e.content),
			CompressedSize64: uint64(raw.Len()), UncompressedSize64: e.declared,
		})
		if err != nil {
			t.Fatal(err)
		}
		if _, err := w.Write(raw.Bytes()); err != nil {
			t.Fatal(err)
		}
	}
	if err := zw.Close(); err != nil {
		t.Fatal(err)
	}
	return buf.Bytes()
}

func open(t *testing.T, data []byte, l untrusted.Limits) (*JAR, error) {
	t.Helper()
	return Open(context.Background(), bytes.NewReader(data), int64(len(data)), l)
}

func mustOpen(t *testing.T, data []byte) *JAR {
	t.Helper()
	j, err := open(t, data, Limits(untrusted.Limits{}))
	if err != nil {
		t.Fatal(err)
	}
	return j
}

// plugin is the JAR of a plugin built for Java 8 with a module descriptor and a class for Java 17: 729 bytes.
func plugin(t *testing.T) []byte {
	return build(t,
		entry{name: "module-info.class", content: class(53)},
		entry{name: "META-INF/versions/17/A.class", content: class(61)},
		entry{name: "a/A.class", content: class(52)},
		entry{name: PluginDescriptor, content: []byte(pluginXML)},
	)
}

// TestR_MVN_023_TheClassFileVersionDeclaresJava: the highest version of the first 64 classes, without META-INF/versions/ and
// module-info.class; an entry that is no class is not counted. Unit, JARs of 0.2 to 8.6 KiB built here.
func TestR_MVN_023_TheClassFileVersionDeclaresJava(t *testing.T) {
	data := plugin(t)
	t.Logf("the plugin's JAR is %d bytes", len(data))
	v, ok, err := mustOpen(t, data).ClassVersion()
	if err != nil || !ok || v != (ClassVersion{Major: 52}) || v.Line() != 8 {
		t.Errorf("ClassVersion = %+v, %v, %v; want 52, Java 8", v, ok, err)
	}

	mixed := build(t, entry{name: "a/A.class", content: class(61)}, entry{name: "a/B.class", content: class(65)},
		entry{name: "a/module-info.class", content: class(66)}, entry{name: "a/C.class", content: []byte("not a class")},
		entry{name: "a/D.class", content: []byte{0xCA, 0xFE}})
	if v, ok, err := mustOpen(t, mixed).ClassVersion(); err != nil || !ok || v.Line() != 21 {
		t.Errorf("ClassVersion = %+v, %v, %v; want Java 21", v, ok, err)
	}

	var many []entry
	for i := range MaxClasses {
		many = append(many, entry{name: fmt.Sprintf("a/C%d.class", i), content: class(55)})
	}
	many = append(many, entry{name: "a/Late.class", content: class(69)})
	if v, _, _ := mustOpen(t, build(t, many...)).ClassVersion(); v.Line() != 11 {
		t.Errorf("the 65th class was read: Java %d", v.Line())
	}

	for _, data := range [][]byte{
		build(t, entry{name: "README.txt", content: []byte("x")}),
		build(t, entry{name: "a/C.class", content: []byte("no class")}),
		build(t, entry{name: "META-INF/versions/11/a/C.class", content: class(55)}),
	} {
		if v, ok, err := mustOpen(t, data).ClassVersion(); ok || err != nil {
			t.Errorf("a JAR without a class: %+v, %v, %v", v, ok, err)
		}
	}
}

// TestR_MVN_010_APluginsGoalPrefixIsRead: the descriptor's prefix and names, none without a descriptor. Unit, JARs of under 1 KiB.
func TestR_MVN_010_APluginsGoalPrefixIsRead(t *testing.T) {
	p, ok, err := mustOpen(t, plugin(t)).Plugin()
	want := Plugin{GoalPrefix: "acme", Name: "Acme Maven Plugin", GroupID: "org.acme", ArtifactID: "acme-maven-plugin", Version: "1.0"}
	if err != nil || !ok || p != want {
		t.Errorf("Plugin = %+v, %v, %v", p, ok, err)
	}
	if p, ok, err := mustOpen(t, build(t, entry{name: "a/A.class", content: class(52)})).Plugin(); ok || err != nil {
		t.Errorf("a JAR without a descriptor: %+v, %v, %v", p, ok, err)
	}
	for _, doc := range []string{`<project/>`, `<!DOCTYPE plugin [<!ENTITY p "acme">]><plugin><goalPrefix>&p;</goalPrefix></plugin>`} {
		data := build(t, entry{name: PluginDescriptor, content: []byte(doc)})
		if _, _, err := mustOpen(t, data).Plugin(); !errors.Is(err, ErrInvalid) || !untrusted.IsRefused(err) {
			t.Errorf("descriptor %q: %v", doc, err)
		}
	}
}

// TestR_MVN_023_AHostileJARIsRefusedByTheBounds: a ZIP bomb's declared size, a class and a descriptor past their bounds, more
// entries or names than the limits given, no zip at all; Limits states the format's own bounds of the two. Unit, JARs of under 1 KiB; nothing large is inflated.
func TestR_MVN_023_AHostileJARIsRefusedByTheBounds(t *testing.T) {
	bomb := build(t, entry{name: "a/A.class", content: class(52), declared: 3 << 30})
	if _, err := open(t, bomb, Limits(untrusted.Limits{})); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) {
		t.Errorf("a class declaring 3 GiB: %v", err)
	}
	ratio := build(t, entry{name: "a/A.class", content: class(52), declared: 1 << 20})
	if _, _, err := mustOpen(t, ratio).ClassVersion(); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) {
		t.Errorf("a class of 1 MiB from a few bytes: %v", err)
	}
	big := build(t, entry{name: PluginDescriptor, content: []byte(pluginXML), declared: 2 << 20})
	if _, _, err := mustOpen(t, big).Plugin(); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) {
		t.Errorf("a descriptor of 2 MiB: %v", err)
	}
	l := Limits(untrusted.Limits{Entries: 3, NameBytes: 3, UncompressedBytes: 512 << 10})
	if d := untrusted.DefaultLimits(); l.Entries != 200_000 || l.NameBytes != 32<<20 || l.UncompressedBytes != 512<<10 || l.StreamBytes != d.StreamBytes || l.Ratio != d.Ratio {
		t.Errorf("the bounds of a JAR are %+v; want its own of entries and names, and the caller's or the defaults of the rest", l)
	}
	for what, bound := range map[string]func(*untrusted.Limits){
		"four entries under a bound of three": func(l *untrusted.Limits) { l.Entries = 3 },
		"the names under a bound of 64 bytes": func(l *untrusted.Limits) { l.NameBytes = 64 },
	} {
		l := Limits(untrusted.Limits{})
		bound(&l)
		if _, err := open(t, plugin(t), l); !errors.Is(err, ErrInvalid) || !untrusted.IsTooLarge(err) {
			t.Errorf("%s: %v", what, err)
		}
	}
	if _, err := open(t, []byte("PK not a zip"), Limits(untrusted.Limits{})); !errors.Is(err, ErrInvalid) {
		t.Errorf("no zip: %v", err)
	}
}

// TestR_MVN_4900_AnArchetypeIsKnownByItsDescriptor: each of the three descriptors' names marks a JAR, whatever it holds; a JAR without
// one, one that holds it as a folder or below another folder is none. Unit, JARs of about 150 bytes.
func TestR_MVN_4900_AnArchetypeIsKnownByItsDescriptor(t *testing.T) {
	for _, name := range []string{"META-INF/maven/archetype-metadata.xml", "META-INF/maven/archetype.xml", "META-INF/archetype.xml"} {
		if !mustOpen(t, build(t, entry{name: "pom.xml"}, entry{name: name})).Archetype() {
			t.Errorf("a JAR with %s is no archetype's", name)
		}
	}
	for _, name := range []string{PluginDescriptor, "META-INF/archetype.xml/", "archetype-resources/META-INF/maven/archetype.xml"} {
		if mustOpen(t, build(t, entry{name: name})).Archetype() {
			t.Errorf("a JAR with %s alone is an archetype's", name)
		}
	}
}

// TestR_MVN_023_AJARNamesItsAnnotationProcessors: the classes of the JAR's service entry are read in its order and once each, without its
// comments; a name past 256 bytes or that no class has is left out, and an entry past 64 KiB, one as a folder or none names nothing. Unit,
// JARs of about 200 bytes.
func TestR_MVN_023_AJARNamesItsAnnotationProcessors(t *testing.T) {
	many := func(n int) string {
		var b strings.Builder
		for i := range n {
			fmt.Fprintf(&b, "a.P%d\n", i)
		}
		return b.String()
	}
	for name, c := range map[string]struct {
		entry   string
		content string
		want    []string
	}{
		"two classes and a comment": {ProcessorService, "# Generated\norg.acme.B # the builder's\r\n\n  org.acme.a_$1\norg.acme.B\n", []string{"org.acme.B", "org.acme.a_$1"}},
		"a name past the bound":     {ProcessorService, strings.Repeat("a", 257) + "\n" + strings.Repeat("a", 256) + "\n<b>\n", []string{strings.Repeat("a", 256)}},
		"more than 32":              {ProcessorService, many(33), strings.Fields(many(32))},
		"an entry past 64 KiB":      {ProcessorService, many(10_000), nil},
		"comments alone":            {ProcessorService, "# none\n", nil},
		"a folder":                  {ProcessorService + "/", "", nil},
		"another service":           {"META-INF/services/java.sql.Driver", "a.P\n", nil},
	} {
		if got := mustOpen(t, build(t, entry{name: "a/A.class", content: class(52)}, entry{name: c.entry, content: []byte(c.content)})).Processors(); !slices.Equal(got, c.want) {
			t.Errorf("%s: %q, want %q", name, got, c.want)
		}
	}
}
