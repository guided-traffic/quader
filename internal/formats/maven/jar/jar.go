// Package jar reads the facts Quader takes from a JAR (formats/maven.md R-MVN-010, R-MVN-023, R-MVN-4900): the `goalPrefix` of a Maven
// plugin's descriptor `META-INF/maven/plugin.xml` (Q-MVN-12), the class-file version of the main JAR's classes, which declares the Java a
// version needs (Q-MVN-20), the classes it names as annotation processors, and whether the JAR holds an archetype's descriptor. They are
// read through untrusted's zip reader, within the bounds of Limits: 200,000 entries, 32 MiB of entry names, a declared total of
// 2 GiB, a ratio of 100:1, the descriptor at most 1 MiB, and of a class only its first eight bytes are inflated.
//
// It is a leaf: it imports the untrusted readers and the standard library only.
package jar

import (
	"context"
	"encoding/binary"
	"encoding/xml"
	"errors"
	"fmt"
	"io"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// PluginDescriptor is the entry of a Maven plugin's descriptor.
const PluginDescriptor = "META-INF/maven/plugin.xml"

// MaxClasses is how many classes ClassVersion reads (Q-MVN-20).
const MaxClasses = 64

// The format's own declared bounds of a JAR's directory (Q-MVN-27750), those of a Go module zip (formats/go.md Q-GO-350, Q-GO-781): a JAR
// that bundles its dependencies holds their entries too. What the reader keeps of the entries is charged to the request's work memory.
const (
	MaxEntries   = 200_000
	MaxNameBytes = 32 << 20
)

// Limits are the bounds a JAR is read within: MaxEntries and MaxNameBytes over l, whose other bounds stay, the defaults of R-ARCH-028
// where l leaves one unset.
func Limits(l untrusted.Limits) untrusted.Limits {
	d := untrusted.DefaultLimits().Tighten(l)
	d.Entries, d.NameBytes = MaxEntries, MaxNameBytes
	return d
}

// classMagic starts every class file.
const classMagic = 0xCAFEBABE

// javaOffset is what a class file's major version is above its Java line: 52 is Java 8, 65 Java 21.
const javaOffset = 44

// ErrInvalid is under every error of a JAR Quader cannot read: an archive untrusted's zip reader refuses or whose bounds it crosses
// (its error is in the chain too), or a plugin descriptor that is no XML of a plugin.
var ErrInvalid = errors.New("not a readable JAR")

// JAR is an archive opened for the reads.
type JAR struct {
	z *untrusted.ZipReader
	l untrusted.Limits
}

// Open opens the JAR in ra, size bytes long, within l as it is given, which Limits makes: a bound left unset is an error. The central
// directory is read and checked here; an archive of more than l's entries, or one that declares more than l's stream bytes in all, is refused.
func Open(ctx context.Context, ra io.ReaderAt, size int64, l untrusted.Limits) (*JAR, error) {
	z, err := untrusted.NewZipDeclared(ctx, ra, size, l)
	if err != nil {
		return nil, invalid(err)
	}
	return &JAR{z: z, l: l}, nil
}

// Close gives back what the JAR's entries are charged to the request's work memory.
func (j *JAR) Close() { j.z.Close() }

func invalid(err error) error { return fmt.Errorf("%w: %w", ErrInvalid, err) }

// Archetype reports whether the JAR is an archetype's: it holds one of the three descriptors Maven's archetype plugin knows one by
// (R-MVN-4900), the current one or an older one's. The entries' names decide; none is read.
func (j *JAR) Archetype() bool {
	for _, e := range j.z.Entries() {
		if e.Dir {
			continue
		}
		switch e.Name {
		case "META-INF/maven/archetype-metadata.xml", "META-INF/maven/archetype.xml", "META-INF/archetype.xml":
			return true
		}
	}
	return false
}

// ProcessorService is the entry that names a JAR's annotation processors to the compiler that has the JAR on its class path.
const ProcessorService = "META-INF/services/javax.annotation.processing.Processor"

// The bounds of what is read of the entry ProcessorService.
const (
	maxServiceBytes   = 64 << 10
	maxProcessors     = 32
	maxClassNameBytes = 256
)

// Processors is the classes the JAR names as annotation processors, in the entry's order and each once, at most 32: a line's text before
// a "#" is a name. A name past 256 bytes, or with a byte other than a letter, a digit, ".", "_" and "$", is left out; an entry past 64 KiB
// or one that does not read names nothing.
func (j *JAR) Processors() []string {
	var out []string
	for _, e := range j.z.Entries() {
		if e.Name != ProcessorService || e.Dir {
			continue
		}
		data, err := j.z.ReadEntry(e, maxServiceBytes)
		if err != nil {
			return nil
		}
		for line := range strings.Lines(string(data)) {
			name, _, _ := strings.Cut(line, "#")
			if name = trim(name); className(name) && !slices.Contains(out, name) {
				if out = append(out, name); len(out) == maxProcessors {
					break
				}
			}
		}
	}
	return out
}

func className(s string) bool {
	for i := range len(s) {
		if c := s[i]; (c|0x20 < 'a' || c|0x20 > 'z') && (c < '0' || c > '9') && c != '.' && c != '_' && c != '$' {
			return false
		}
	}
	return s != "" && len(s) <= maxClassNameBytes
}

// Plugin is what is read of a plugin's descriptor.
type Plugin struct {
	GoalPrefix, Name, GroupID, ArtifactID, Version string
}

// Plugin reads the plugin's descriptor; false when the JAR has none.
func (j *JAR) Plugin() (Plugin, bool, error) {
	for _, e := range j.z.Entries() {
		if e.Name != PluginDescriptor || e.Dir {
			continue
		}
		data, err := j.z.ReadEntry(e, 0)
		if err != nil {
			return Plugin{}, false, invalid(err)
		}
		var d descriptor
		if err := untrusted.UnmarshalXML(data, j.l, &d); err != nil {
			return Plugin{}, false, invalid(err)
		}
		return Plugin{trim(d.GoalPrefix), trim(d.Name), trim(d.GroupID), trim(d.ArtifactID), trim(d.Version)}, true, nil
	}
	return Plugin{}, false, nil
}

// descriptor is the part of plugin.xml that is read.
type descriptor struct {
	XMLName    xml.Name `xml:"plugin"`
	GoalPrefix string   `xml:"goalPrefix"`
	Name       string   `xml:"name"`
	GroupID    string   `xml:"groupId"`
	ArtifactID string   `xml:"artifactId"`
	Version    string   `xml:"version"`
}

func trim(s string) string { return strings.TrimFunc(s, func(r rune) bool { return r <= ' ' }) }

// ClassVersion is a class file's version.
type ClassVersion struct {
	Major, Minor uint16
}

// Line is the Java line the version needs: Major − 44, 8 for 52 and 21 for 65.
func (c ClassVersion) Line() int { return int(c.Major) - javaOffset }

// ClassVersion is the highest version of the first MaxClasses classes in the order of the central directory (Q-MVN-20): entries named
// `*.class` outside `META-INF/versions/`, whose classes only a later Java loads, and other than `module-info.class`, which a Java 8 build
// carries for later Javas and Java 8 never loads (Q-MVN-25). An entry that does not start as a class file is not counted. False when
// the JAR has no class.
func (j *JAR) ClassVersion() (ClassVersion, bool, error) {
	var best ClassVersion
	found, read := false, 0
	for _, e := range j.z.Entries() {
		if read == MaxClasses {
			break
		}
		if e.Dir || !strings.HasSuffix(e.Name, ".class") || strings.HasPrefix(e.Name, "META-INF/versions/") ||
			e.Name == "module-info.class" || strings.HasSuffix(e.Name, "/module-info.class") {
			continue
		}
		read++
		h := &header{}
		if _, err := j.z.StreamEntry(e, 0, h); err != nil && !errors.Is(err, errHeaderRead) {
			return ClassVersion{}, false, invalid(err)
		}
		if h.n < len(h.b) || binary.BigEndian.Uint32(h.b[:4]) != classMagic {
			continue
		}
		v := ClassVersion{Minor: binary.BigEndian.Uint16(h.b[4:6]), Major: binary.BigEndian.Uint16(h.b[6:8])}
		if !found || v.Major > best.Major || v.Major == best.Major && v.Minor > best.Minor {
			best, found = v, true
		}
	}
	return best, found, nil
}

// errHeaderRead stops the inflater once a class's header is read.
var errHeaderRead = errors.New("the class file's header is read")

// header keeps the first eight bytes written to it and stops the copy there.
type header struct {
	b [8]byte
	n int
}

func (h *header) Write(p []byte) (int, error) {
	h.n += copy(h.b[h.n:], p)
	if h.n == len(h.b) {
		return 0, errHeaderRead
	}
	return len(p), nil
}
