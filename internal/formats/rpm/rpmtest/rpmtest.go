// Package rpmtest writes minimal RPM package files for tests (formats/rpm.md R-RPM-032): a lead, a signature header with the header's
// SHA-256 and a header with the tags a Spec names, each header with its immutable region as rpm writes it. The payload is the bytes the
// Spec gives, not a cpio archive: rpm reads such a package's header and refuses to install it. Entry and Header build any header,
// malformed ones included, for the reader's tests. It is used by tests only.
package rpmtest

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"slices"
	"strings"
)

// The data types of an index entry.
const (
	TypeChar        = 1
	TypeInt16       = 3
	TypeInt32       = 4
	TypeInt64       = 5
	TypeString      = 6
	TypeBin         = 7
	TypeStringArray = 8
	TypeI18NString  = 9
)

// Dependency is one entry of a dependency list.
type Dependency struct {
	Name    string
	Flags   uint32
	Version string
}

// File is one file of a package.
type File struct {
	Path  string
	Mode  uint16
	Flags uint32
}

// Change is one entry of the changelog: when in seconds, who, and what changed.
type Change struct {
	Time       uint32
	Name, Text string
}

// Scriptlet is a script the package runs by itself: its name in a spec file (%post), the program that runs it with the program's
// arguments, its text and its flags (rpmscript.h). A scriptlet without a text names its program alone, as "%post -p /sbin/ldconfig" does.
type Scriptlet struct {
	Name    string
	Program []string
	Body    string
	Flags   uint32
}

// Trigger is a script the package runs for others: its name in a spec file (%triggerin, %filetriggerin), its program, its text, the
// packages (with their versions) or the folders it watches, and its flags (rpmscript.h).
type Trigger struct {
	Name, Program, Body string
	Watches             []Dependency
	Flags               uint32
}

// Spec is the package to write. Zero fields are left out of the header; Name, Version, Release and Arch default to a noarch
// package "quader-tiny-1.0-1".
type Spec struct {
	Name, Version, Release, Arch string
	// Epoch is written when HasEpoch is set.
	Epoch    uint32
	HasEpoch bool
	// Source writes a source package: SOURCEPACKAGE set and no SOURCERPM.
	Source                                                   bool
	SourceRPM, Summary, Description, License, URL, BuildHost string
	BuildTime                                                uint32
	Requires, Provides                                       []Dependency
	Files                                                    []File
	// Changelog is the changelog, the newest entry first as rpm writes it.
	Changelog []Change
	// Scriptlets and Triggers are the scripts the package runs.
	Scriptlets []Scriptlet
	Triggers   []Trigger
	// Payload follows the header; a few bytes by default. PayloadDigest writes its SHA-256 as PAYLOADSHA256, as rpm 4.14 and later do.
	Payload       []byte
	PayloadDigest bool
}

// Entry is one index entry: its tag, its type and its data, which Header aligns as rpm aligns the type. Count is the entry's count;
// zero means one for a string and the number of values or bytes otherwise.
type Entry struct {
	Tag, Type uint32
	Data      []byte
	Count     uint32
}

// String is a STRING entry.
func String(tag uint32, s string) Entry {
	return Entry{Tag: tag, Type: TypeString, Data: append([]byte(s), 0), Count: 1}
}

// Strings is a STRING_ARRAY entry.
func Strings(tag uint32, ss ...string) Entry {
	var b []byte
	for _, s := range ss {
		b = append(append(b, s...), 0)
	}
	return Entry{Tag: tag, Type: TypeStringArray, Data: b, Count: uint32(len(ss))} //nolint:gosec // G115: test data
}

// Bin is a BIN entry.
func Bin(tag uint32, b []byte) Entry { return Entry{Tag: tag, Type: TypeBin, Data: b} }

// Int32 is an INT32 entry.
func Int32(tag uint32, vs ...uint32) Entry {
	b := make([]byte, 4*len(vs))
	for i, v := range vs {
		binary.BigEndian.PutUint32(b[4*i:], v)
	}
	return Entry{Tag: tag, Type: TypeInt32, Data: b, Count: uint32(len(vs))} //nolint:gosec // G115: test data
}

// Int16 is an INT16 entry.
func Int16(tag uint32, vs ...uint16) Entry {
	b := make([]byte, 2*len(vs))
	for i, v := range vs {
		binary.BigEndian.PutUint16(b[2*i:], v)
	}
	return Entry{Tag: tag, Type: TypeInt16, Data: b, Count: uint32(len(vs))} //nolint:gosec // G115: test data
}

// Header writes a header structure of the entries, sorted by tag, with the immutable region tag region (62 for a signature header,
// 63 for a header) first and its trailer at the end of the data store; region 0 writes none.
func Header(region uint32, entries []Entry) []byte {
	entries = slices.Clone(entries)
	slices.SortStableFunc(entries, func(a, b Entry) int { return int(a.Tag) - int(b.Tag) })
	n := len(entries)
	if region != 0 {
		n++
	}
	var store, index []byte
	add := func(e Entry, off int) {
		count := e.Count
		if count == 0 {
			count = uint32(len(e.Data)) //nolint:gosec // G115: test data
		}
		var ie [16]byte
		binary.BigEndian.PutUint32(ie[0:], e.Tag)
		binary.BigEndian.PutUint32(ie[4:], e.Type)
		binary.BigEndian.PutUint32(ie[8:], uint32(off)) //nolint:gosec // G115: test data
		binary.BigEndian.PutUint32(ie[12:], count)
		index = append(index, ie[:]...)
	}
	for _, e := range entries {
		for len(store)%align(e.Type) != 0 {
			store = append(store, 0)
		}
		add(e, len(store))
		store = append(store, e.Data...)
	}
	if region != 0 {
		var trailer [16]byte
		binary.BigEndian.PutUint32(trailer[0:], region)
		binary.BigEndian.PutUint32(trailer[4:], TypeBin)
		binary.BigEndian.PutUint32(trailer[8:], uint32(-int32(16*n))) //nolint:gosec // G115: rpm's negative offset
		binary.BigEndian.PutUint32(trailer[12:], 16)
		regionIndex := index
		index = nil
		add(Entry{Tag: region, Type: TypeBin, Count: 16}, len(store))
		index = append(index, regionIndex...)
		store = append(store, trailer[:]...)
	}
	out := []byte{0x8e, 0xad, 0xe8, 0x01, 0, 0, 0, 0}
	out = binary.BigEndian.AppendUint32(out, uint32(n))          //nolint:gosec // G115: test data
	out = binary.BigEndian.AppendUint32(out, uint32(len(store))) //nolint:gosec // G115: test data
	return append(append(out, index...), store...)
}

func align(typ uint32) int {
	switch typ {
	case TypeInt16:
		return 2
	case TypeInt32:
		return 4
	case TypeInt64:
		return 8
	}
	return 1
}

// Lead writes the 96 bytes of a lead of a binary package (type 0) or a source package (type 1) named name.
func Lead(name string, source bool) []byte {
	lead := make([]byte, 96)
	copy(lead, []byte{0xed, 0xab, 0xee, 0xdb, 3, 0})
	if source {
		lead[7] = 1
	}
	lead[9] = 1
	copy(lead[10:75], name)
	lead[77] = 1
	lead[79] = 5
	return lead
}

// FileOf writes a package file of a signature header, the padding to eight bytes, a header and a payload.
func FileOf(lead, sig, hdr, payload []byte) []byte {
	var b bytes.Buffer
	b.Write(lead)
	b.Write(sig)
	b.Write(make([]byte, (8-len(sig)%8)%8))
	b.Write(hdr)
	b.Write(payload)
	return b.Bytes()
}

// Signature writes the signature header of a header and a payload: the header's SHA-256, the size of both and the extra entries.
func Signature(hdr, payload []byte, extra ...Entry) []byte {
	sum := sha256.Sum256(hdr)
	return Header(62, append([]Entry{
		String(273, hex.EncodeToString(sum[:])),
		Int32(1000, uint32(len(hdr)+len(payload))), //nolint:gosec // G115: test data
	}, extra...))
}

// Build writes the package of s.
func Build(s Spec) []byte { return BuildSigned(s, nil) }

// BuildSigned writes the package of s with the signature header entries sign makes of the header's bytes: an OpenPGP signature of the
// header in RSAHEADER (268) or rpm 6's OPENPGP (278), as rpmsign --addsign writes it. A nil sign adds none.
func BuildSigned(s Spec, sign func(hdr []byte) []Entry) []byte {
	s = defaults(s)
	hdr := Header(63, s.entries())
	var extra []Entry
	if sign != nil {
		extra = sign(hdr)
	}
	return FileOf(Lead(s.Name+"-"+s.Version+"-"+s.Release, s.Source), Signature(hdr, s.Payload, extra...), hdr, s.Payload)
}

func defaults(s Spec) Spec {
	def := func(v *string, d string) {
		if *v == "" {
			*v = d
		}
	}
	def(&s.Name, "quader-tiny")
	def(&s.Version, "1.0")
	def(&s.Release, "1")
	def(&s.Arch, "noarch")
	if s.Payload == nil {
		s.Payload = []byte("payload")
	}
	return s
}

func (s Spec) entries() []Entry {
	e := []Entry{
		String(1000, s.Name), String(1001, s.Version), String(1002, s.Release), String(1022, s.Arch),
		Int32(1009, 0), Int32(1006, s.BuildTime),
	}
	if s.HasEpoch {
		e = append(e, Int32(1003, s.Epoch))
	}
	if s.PayloadDigest {
		sum := sha256.Sum256(s.Payload)
		e = append(e, Strings(5092, hex.EncodeToString(sum[:])), Int32(5093, 8))
	}
	if s.Source {
		e = append(e, Int32(1106, 1))
	} else {
		srpm := s.SourceRPM
		if srpm == "" {
			srpm = s.Name + "-" + s.Version + "-" + s.Release + ".src.rpm"
		}
		e = append(e, String(1044, srpm))
	}
	for _, t := range []struct {
		tag uint32
		v   string
	}{{1004, s.Summary}, {1005, s.Description}, {1014, s.License}, {1020, s.URL}, {1007, s.BuildHost}} {
		if t.v != "" {
			e = append(e, String(t.tag, t.v))
		}
	}
	e = append(e, deps(1047, 1112, 1113, s.Provides)...)
	e = append(e, deps(1049, 1048, 1050, s.Requires)...)
	if len(s.Files) > 0 {
		e = append(e, files(s.Files)...)
	}
	if len(s.Changelog) > 0 {
		var times []uint32
		var names, texts []string
		for _, c := range s.Changelog {
			times, names, texts = append(times, c.Time), append(names, c.Name), append(texts, c.Text)
		}
		e = append(e, Int32(1080, times...), Strings(1081, names...), Strings(1082, texts...))
	}
	return append(e, scripts(s.Scriptlets, s.Triggers)...)
}

// scriptletTags are the tags of a scriptlet's text, program and flags.
func scriptletTags(name string) [3]uint32 {
	return map[string][3]uint32{
		"%pre": {1023, 1085, 5020}, "%post": {1024, 1086, 5021}, "%preun": {1025, 1087, 5022}, "%postun": {1026, 1088, 5023},
		"%verifyscript": {1079, 1091, 5026}, "%pretrans": {1151, 1153, 5024}, "%posttrans": {1152, 1154, 5025},
		"%preuntrans": {5103, 5105, 5107}, "%postuntrans": {5104, 5106, 5108},
	}[name]
}

// scripts are the entries of the scriptlets and the triggers. A program with arguments is a list, one without a string, as rpmbuild
// writes them; the triggers of one kind are one list each of texts, programs and what they watch, an entry of which names its script, and
// of flags where one has any.
func scripts(ss []Scriptlet, ts []Trigger) []Entry {
	var e []Entry
	for _, s := range ss {
		tags := scriptletTags(s.Name)
		if s.Body != "" {
			e = append(e, String(tags[0], s.Body))
		}
		switch len(s.Program) {
		case 0:
		case 1:
			e = append(e, String(tags[1], s.Program[0]))
		default:
			e = append(e, Strings(tags[1], s.Program...))
		}
		if s.Flags != 0 {
			e = append(e, Int32(tags[2], s.Flags))
		}
	}
	for _, kind := range []struct {
		prefix                                                string
		body, prog, name, index, version, moment, scriptFlags uint32
	}{
		{"%trigger", 1065, 1092, 1066, 1069, 1067, 1068, 5027},
		{"%filetrigger", 5066, 5067, 5069, 5070, 5071, 5072, 5068},
		{"%transfiletrigger", 5076, 5077, 5079, 5080, 5081, 5082, 5078},
	} {
		var bodies, progs, names, versions []string
		var index, flags, scriptFlags []uint32
		for _, t := range ts {
			moment := map[string]uint32{"prein": 1 << 25, "in": 1 << 16, "un": 1 << 17, "postun": 1 << 18}[strings.TrimPrefix(t.Name, kind.prefix)]
			if moment == 0 {
				continue
			}
			for _, w := range t.Watches {
				names, versions = append(names, w.Name), append(versions, w.Version)
				flags, index = append(flags, w.Flags|moment), append(index, uint32(len(bodies))) //nolint:gosec // G115: test data
			}
			bodies, progs, scriptFlags = append(bodies, t.Body), append(progs, t.Program), append(scriptFlags, t.Flags)
		}
		if len(bodies) > 0 {
			e = append(e, Strings(kind.body, bodies...), Strings(kind.prog, progs...), Strings(kind.name, names...), Int32(kind.index, index...),
				Strings(kind.version, versions...), Int32(kind.moment, flags...))
		}
		if slices.ContainsFunc(scriptFlags, func(f uint32) bool { return f != 0 }) {
			e = append(e, Int32(kind.scriptFlags, scriptFlags...))
		}
	}
	return e
}

func deps(nameTag, flagsTag, versionTag uint32, ds []Dependency) []Entry {
	if len(ds) == 0 {
		return nil
	}
	var names, versions []string
	var flags []uint32
	for _, d := range ds {
		names, flags, versions = append(names, d.Name), append(flags, d.Flags), append(versions, d.Version)
	}
	return []Entry{Strings(nameTag, names...), Int32(flagsTag, flags...), Strings(versionTag, versions...)}
}

func files(fs []File) []Entry {
	var dirs, bases []string
	var idx, flags []uint32
	var modes []uint16
	for _, f := range fs {
		i := bytes.LastIndexByte([]byte(f.Path), '/') + 1
		dir, base := f.Path[:i], f.Path[i:]
		k := slices.Index(dirs, dir)
		if k < 0 {
			k = len(dirs)
			dirs = append(dirs, dir)
		}
		bases, idx = append(bases, base), append(idx, uint32(k)) //nolint:gosec // G115: test data
		modes, flags = append(modes, f.Mode), append(flags, f.Flags)
	}
	return []Entry{Strings(1117, bases...), Strings(1118, dirs...), Int32(1116, idx...), Int16(1030, modes...), Int32(1037, flags...)}
}
