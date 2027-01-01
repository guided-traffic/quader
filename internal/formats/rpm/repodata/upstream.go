package repodata

import (
	"bytes"
	"crypto/sha1" //nolint:gosec // an older upstream's checksums are SHA-1
	"crypto/sha256"
	"crypto/sha512"
	"encoding/hex"
	"encoding/xml"
	"hash"
	"io"
	"path"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/rpm/rpmver"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// UpstreamData is one data element of an upstream's repomd.xml.
type UpstreamData struct {
	Type string
	// ChecksumType is the checksum's algorithm as repomd.xml names it ("sha256", "sha512", ...; "sha" is SHA-1).
	ChecksumType, Checksum         string
	OpenChecksumType, OpenChecksum string
	// Location is the file's path below the root.
	Location       string
	Size, OpenSize int64
	Timestamp      int64
}

// UpstreamRepoMD is an upstream's repomd.xml.
type UpstreamRepoMD struct {
	Revision string
	Data     []UpstreamData
}

// Find returns the data element of type typ.
func (m *UpstreamRepoMD) Find(typ string) (UpstreamData, bool) {
	for _, d := range m.Data {
		if d.Type == typ {
			return d, true
		}
	}
	return UpstreamData{}, false
}

// zchunkSuffix ends the type of a file's zchunk form (primary_zck).
const zchunkSuffix = "_zck"

// IsList reports whether typ is a list of packages: primary, filelists or other, or the zchunk form of one, which dnf5 and zypper read
// where repomd.xml names it (Q-RPM-212).
func IsList(typ string) bool {
	typ = strings.TrimSuffix(typ, zchunkSuffix)
	return typ == Primary.Type() || typ == Filelists.Type() || typ == Other.Type()
}

// Lists are the data elements of a list of packages, the form Quader reads first before its zchunk form (Q-RPM-214); none when repomd.xml
// names neither.
func (m *UpstreamRepoMD) Lists(k Kind) []UpstreamData {
	var out []UpstreamData
	for _, typ := range []string{k.Type(), k.Type() + zchunkSuffix} {
		if d, ok := m.Find(typ); ok {
			out = append(out, d)
		}
	}
	return out
}

// At are the data elements that name the file at location.
func (m *UpstreamRepoMD) At(location string) []UpstreamData {
	var out []UpstreamData
	for _, d := range m.Data {
		if d.Location == location {
			out = append(out, d)
		}
	}
	return out
}

// Named is what a repomd.xml says of a file that CheckAddresses holds the file to. The zero value is a file it does not name.
type Named struct {
	// List says that the file is a list of packages (IsList).
	List bool
	// TextType and Text are the checksum of the file's decompressed text, empty where it is held to none.
	TextType, Text string
	// Unstated says that the file is the zchunk form beside a primary and that repomd.xml states a usable checksum of the text of neither.
	Unstated bool
}

// Named says what the file at location is held to. Where primary has two forms, Quader reads its rows from one and a client may read its
// packages from the other, so both are held to one checksum, the open-checksum of primary or else that of the zchunk form: two texts of
// one checksum are one list (Q-RPM-216). No other file is held to the open-checksum it is given.
func (m *UpstreamRepoMD) Named(location string) Named {
	at := func(d UpstreamData) bool { return d.Location == location }
	n := Named{List: slices.ContainsFunc(m.At(location), func(d UpstreamData) bool { return IsList(d.Type) })}
	forms := m.Lists(Primary)
	if len(forms) < 2 || !slices.ContainsFunc(forms, at) {
		return n
	}
	for _, d := range forms {
		if validChecksum(d.OpenChecksumType, d.OpenChecksum) {
			n.TextType, n.Text = d.OpenChecksumType, d.OpenChecksum
			return n
		}
	}
	n.Unstated = !at(forms[0])
	return n
}

// NewHash is the hash of a checksum type repomd.xml names, one of SHA-1 and SHA-2 (ReadRepoMD takes no other).
func NewHash(typ string) hash.Hash {
	switch typ {
	case "sha", "sha1":
		return sha1.New() //nolint:gosec // an upstream's own checksum, compared, never trusted alone
	case "sha224":
		return sha256.New224()
	case "sha384":
		return sha512.New384()
	case "sha512":
		return sha512.New()
	}
	return sha256.New()
}

// validChecksum reports whether sum is a hex checksum of the type typ, one of SHA-1 ("sha" or "sha1") and SHA-2: the checksums Quader
// holds a file to. MD5 is not one (Q-RPM-38).
func validChecksum(typ, sum string) bool {
	n := map[string]int{"sha": 40, "sha1": 40, "sha224": 56, "sha256": 64, "sha384": 96, "sha512": 128}[typ]
	return n > 0 && len(sum) == n && isHex(sum)
}

type xmlRepoMD struct {
	XMLName  xml.Name `xml:"http://linux.duke.edu/metadata/repo repomd"`
	Revision string   `xml:"revision"`
	Data     []struct {
		Type     string `xml:"type,attr"`
		Checksum struct {
			Type  string `xml:"type,attr"`
			Value string `xml:",chardata"`
		} `xml:"checksum"`
		OpenChecksum struct {
			Type  string `xml:"type,attr"`
			Value string `xml:",chardata"`
		} `xml:"open-checksum"`
		Locations []struct {
			Href string `xml:"href,attr"`
		} `xml:"location"`
		Timestamp string `xml:"timestamp"`
		Size      string `xml:"size"`
		OpenSize  string `xml:"open-size"`
	} `xml:"data"`
}

// ReadRepoMD reads an upstream's repomd.xml within lim's document bound (the format's MaxDocumentBytes, 16 MiB): no declaration,
// no nesting past lim's depth, one data element per type, one location each, a relative path inside the root without an xml:base
// (Q-RPM-212), and every checksum one of SHA-1 and SHA-2 in hex of its length (Q-RPM-38).
func ReadRepoMD(data []byte, lim untrusted.Limits) (*UpstreamRepoMD, error) {
	const file = "repomd.xml"
	if err := scanRepoMD(data, file); err != nil {
		return nil, err
	}
	var doc xmlRepoMD
	if err := untrusted.UnmarshalXML(data, lim, &doc); err != nil {
		if untrusted.IsTooLarge(err) {
			return nil, err
		}
		return nil, invalid(file, "not a repomd document: %v", err)
	}
	m := &UpstreamRepoMD{Revision: strings.TrimSpace(doc.Revision)}
	seen := map[string]bool{}
	for _, d := range doc.Data {
		u := UpstreamData{
			Type: d.Type, ChecksumType: d.Checksum.Type, Checksum: strings.ToLower(strings.TrimSpace(d.Checksum.Value)),
			OpenChecksumType: d.OpenChecksum.Type, OpenChecksum: strings.ToLower(strings.TrimSpace(d.OpenChecksum.Value)),
		}
		if u.Type == "" || seen[u.Type] {
			return nil, invalid(file, "a data element without a type or a type twice: %q", u.Type)
		}
		seen[u.Type] = true
		if len(d.Locations) != 1 {
			return nil, invalid(file, "%s has %d locations, not one", u.Type, len(d.Locations))
		}
		u.Location = d.Locations[0].Href
		if !RelativePath(u.Location) {
			return nil, invalid(file, "the location %q of %s is not a path inside the root", u.Location, u.Type)
		}
		if !validChecksum(u.ChecksumType, u.Checksum) {
			return nil, invalid(file, "the checksum of %s is not SHA-1 or SHA-2 in hex", u.Type)
		}
		var err error
		for _, f := range []struct {
			s   string
			dst *int64
		}{{d.Size, &u.Size}, {d.OpenSize, &u.OpenSize}, {d.Timestamp, &u.Timestamp}} {
			if s := strings.TrimSpace(f.s); s != "" {
				if *f.dst, err = strconv.ParseInt(s, 10, 64); err != nil || *f.dst < 0 {
					return nil, invalid(file, "a size or time of %s is no number", u.Type)
				}
			}
		}
		m.Data = append(m.Data, u)
	}
	return m, nil
}

// RelativePath reports whether p is a clean relative path that stays inside the directory it is relative to.
func RelativePath(p string) bool {
	return p != "" && !strings.HasPrefix(p, "/") && !strings.Contains(p, "\\") && !strings.Contains(p, "://") &&
		path.Clean(p) == p && p != "." && p != ".." && !strings.HasPrefix(p, "../") && !forbidden(p)
}

func isHex(s string) bool {
	_, err := hex.DecodeString(s)
	return err == nil
}

// PackageRow is what a remote keeps of one package of an upstream's primary (R-RPM-016).
type PackageRow struct {
	Name, Arch string
	EVR        rpmver.EVR
	// ChecksumType and Checksum are the package's checksum; PkgID tells whether primary marks it as the package's id.
	ChecksumType, Checksum string
	Size                   int64
	Location               string
	// Raw is the package element as primary holds it, under the prefixes of a merged list; it is valid only during the callback. LocationSpan is where its location element's
	// start tag lies in Raw, from its '<' to the byte after its '>' (Relocate).
	Raw          []byte
	LocationSpan [2]int
}

// rowBytes is what a row costs beside its texts: the strings' headers, the checksum and the slots of the lists and maps that keep it.
const rowBytes = 256

// KeptBytes is what a reader that keeps the row's values holds of it: the texts, and rowBytes.
func (p PackageRow) KeptBytes() int64 {
	return rowBytes + int64(len(p.Name)+len(p.Arch)+len(p.EVR.Epoch)+len(p.EVR.Version)+len(p.EVR.Release)+
		len(p.ChecksumType)+len(p.Checksum)+len(p.Location))
}

// Relocate returns a package element of primary whose location names href instead (R-RPM-019): the start tag of its location becomes
// one with href alone, any other attribute dropped, and every other byte stays as the member served it (Q-RPM-38).
func Relocate(raw []byte, span [2]int, href string) []byte {
	from, to := span[0], span[1]
	if from < 0 || to <= from || to > len(raw) {
		return raw
	}
	var out bytes.Buffer
	out.Grow(len(raw) + len(href))
	w := &xmlw{out: &out}
	out.Write(raw[:from])
	w.raw(`<location href="`)
	w.esc(href, true)
	if raw[to-2] == '/' {
		w.raw(`"/>`)
	} else {
		w.raw(`">`)
	}
	out.Write(raw[to:])
	return out.Bytes()
}

// ReadPrimary reads a decompressed primary element by element within lim and calls fn with each package, in the file's order. A package
// without a valid name, a version, a known checksum or a location inside the root does not read, nor one that names an element twice or
// passes a bound of one package: left is told of it at its end, and the others are read (Q-RPM-9710). names are those it says for itself
// anywhere in the element, since a client may read what Quader does not, valid only during the call. A nil left refuses the file for it, as for a
// location that names another server (Q-RPM-212). Whoever keeps the rows holds at most lim.KeptBytes of them: the package that passes it
// refuses the file (Q-RPM-209). It returns the number of packages handed over.
func ReadPrimary(r io.Reader, lim Limits, left func(names []string, why error), fn func(PackageRow) error) (int, error) {
	n, kept := 0, int64(0)
	said := &saidNames{max: lim.StringBytes}
	spec := rootSpec{
		file: "primary", space: NSCommon, local: "metadata", prefixes: map[string]string{"rpm": NSRPM}, childSpace: NSCommon,
		child: func(t xml.StartElement) element {
			if t.Name.Local != "package" || attr(t, "type") != "rpm" {
				return nil // another type of package element; dnf reads only rpm
			}
			said.reset()
			return &primaryRow{lim: lim, said: said, fn: func(p PackageRow) error {
				n++
				if kept += p.KeptBytes(); kept > lim.KeptBytes {
					return invalid("primary", "the values of its packages hold more than %d bytes", lim.KeptBytes)
				}
				return fn(p)
			}}
		},
	}
	if left != nil {
		spec.left = func(_ element, why error) { left(said.list, why) }
	}
	_, err := stream(r, spec, lim)
	return n, err
}

// saidNames collects what a package element says for its name: the text of each name element of it, of whichever namespace.
type saidNames struct {
	nameSet
	max  int
	text []byte
	// in says that a name element is open, whole that its text was read whole so far.
	in, whole bool
}

func (s *saidNames) reset() {
	s.nameSet.reset()
	s.in = false
}

func (s *saidNames) watch(depth int, tok xml.Token, cut bool) {
	if depth != 2 {
		return
	}
	switch t := tok.(type) {
	case xml.StartElement:
		s.in, s.whole, s.text = t.Name.Local == "name", true, s.text[:0]
	case xml.CharData:
		if !s.in {
			return
		}
		if s.whole = s.whole && !cut && len(s.text)+len(t) <= s.max; s.whole {
			s.text = append(s.text, t...)
		}
	case xml.EndElement:
		if s.in && s.whole {
			s.add(string(bytes.TrimSpace(s.text)))
		}
		s.in = false
	}
}

// primaryRow collects one package element of primary.
type primaryRow struct {
	lim  Limits
	fn   func(PackageRow) error
	row  PackageRow
	cur  string
	text strings.Builder
	said *saidNames
	// seen says which of onceElements the package named.
	seen [len(onceElements)]bool
}

// onceElements are the elements of a package whose value Quader decides on; a package names each once.
var onceElements = [...]string{"name", "arch", "version", "checksum", "size", "location"}

// once refuses a second element of onceElements, of whichever namespace: one reader would take the first and another the last, or the one
// without a prefix, and Relocate rewrites one location alone.
func (p *primaryRow) once(name string) error {
	i := slices.Index(onceElements[:], name)
	if i < 0 {
		return nil
	}
	if p.seen[i] {
		return notRead("primary", "a package names its %s twice", name)
	}
	p.seen[i] = true
	return nil
}

func (p *primaryRow) token(depth int, tok xml.Token) error {
	switch t := tok.(type) {
	case xml.StartElement:
		if depth != 2 {
			return nil
		}
		if err := p.once(t.Name.Local); err != nil {
			return err
		}
		if t.Name.Space != NSCommon {
			return nil
		}
		p.cur = t.Name.Local
		p.text.Reset()
		switch p.cur {
		case "version":
			p.row.EVR = rpmver.EVR{Epoch: attr(t, "epoch"), Version: attr(t, "ver"), Release: attr(t, "rel")}
		case "checksum":
			p.row.ChecksumType = attr(t, "type")
		case "size":
			n, err := strconv.ParseInt(attr(t, "package"), 10, 64)
			if err != nil || n < 0 {
				return notRead("primary", "a package size is no number")
			}
			p.row.Size = n
		case "location":
			for _, a := range t.Attr {
				if a.Name.Local == "base" && a.Value != "" {
					return &ForeignAddress{File: "primary", Address: a.Value}
				}
			}
			if p.row.Location = attr(t, "href"); strings.Contains(p.row.Location, "://") {
				return &ForeignAddress{File: "primary", Address: p.row.Location}
			}
		}
	case xml.CharData:
		if depth == 2 && (p.cur == "name" || p.cur == "arch" || p.cur == "checksum") {
			if p.text.Len()+len(t) > p.lim.StringBytes {
				return notRead("primary", "a value is longer than %d bytes", p.lim.StringBytes)
			}
			p.text.Write(t)
		}
	case xml.EndElement:
		if depth != 2 {
			return nil
		}
		switch p.cur {
		case "name":
			p.row.Name = p.text.String()
		case "arch":
			p.row.Arch = p.text.String()
		case "checksum":
			p.row.Checksum = strings.ToLower(strings.TrimSpace(p.text.String()))
		}
		p.cur = ""
	}
	return nil
}

func (p *primaryRow) watch(depth int, tok xml.Token, cut bool) { p.said.watch(depth, tok, cut) }

func (p *primaryRow) span(depth int, tok xml.Token, from, to int) {
	if t, ok := tok.(xml.StartElement); ok && depth == 2 && t.Name.Space == NSCommon && t.Name.Local == "location" {
		p.row.LocationSpan = [2]int{from, to}
	}
}

func (p *primaryRow) done(raw []byte) error {
	r := p.row
	if !rpmver.ValidName(r.Name) || r.Arch == "" || r.EVR.Version == "" || forbidden(r.Arch) || forbidden(r.EVR.Version) ||
		forbidden(r.EVR.Release) || forbidden(r.EVR.Epoch) {
		return notRead("primary", "a package without a valid name, arch or version")
	}
	for _, v := range []struct {
		what, text string
		max        int
	}{
		{"arch", r.Arch, MaxArchBytes},
		{"epoch", r.EVR.Epoch, MaxVersionBytes},
		{"version", r.EVR.Version, MaxVersionBytes},
		{"release", r.EVR.Release, MaxVersionBytes},
		{"location", r.Location, p.lim.LocationBytes},
	} {
		if len(v.text) > v.max {
			return notRead("primary", "the %s of %s is longer than %d bytes", v.what, r.Name, v.max)
		}
	}
	if !validChecksum(r.ChecksumType, r.Checksum) {
		return notRead("primary", "the checksum of %s is not SHA-1 or SHA-2 in hex", r.Name)
	}
	if !RelativePath(r.Location) {
		return notRead("primary", "the location %q of %s is not a path inside the root", r.Location, r.Name)
	}
	r.Raw = raw
	return p.fn(r)
}

func attr(t xml.StartElement, local string) string { return attrNS(t, "", local) }

func attrNS(t xml.StartElement, space, local string) string {
	for _, a := range t.Attr {
		if a.Name.Space == space && a.Name.Local == local {
			return a.Value
		}
	}
	return ""
}

// ReadPackageIDs reads a decompressed filelists or other (k) element by element within lim and calls fn with each package's pkgid and its
// element as the file holds it, under the prefixes of a merged list, valid only during the call, in the file's order: what a virtual
// repository copies of the packages primary chose (R-RPM-019, Q-RPM-25). An element without a pkgid or past a bound of one package does not
// read: left is told of it with its pkgid, "" where it names none, and the others are read (Q-RPM-9710); a nil left refuses the file for
// it. It returns the number of packages handed over.
func ReadPackageIDs(r io.Reader, k Kind, lim Limits, left func(pkgid string, why error), fn func(pkgid string, raw []byte) error) (int, error) {
	spec := rootSpec{file: k.Type(), space: NSFilelists, local: "filelists", childSpace: NSFilelists}
	switch k {
	case Other:
		spec.space, spec.local, spec.childSpace = NSOther, "otherdata", NSOther
	case Primary:
		return 0, invalid(k.Type(), "primary is read by ReadPrimary")
	}
	n := 0
	spec.child = func(t xml.StartElement) element {
		if t.Name.Local != "package" {
			return nil
		}
		id := strings.ToLower(attr(t, "pkgid"))
		if len(id) > maxPkgID || !isHex(id) {
			id = ""
		}
		return &pkgidElement{file: spec.file, id: id, fn: func(id string, raw []byte) error { n++; return fn(id, raw) }}
	}
	if left != nil {
		spec.left = func(e element, why error) {
			if p, ok := e.(*pkgidElement); ok {
				left(p.id, why)
			}
		}
	}
	_, err := stream(r, spec, lim)
	return n, err
}

// maxPkgID is the longest pkgid: a SHA-512 in hex.
const maxPkgID = 2 * sha512.Size

// pkgidElement is one package element of filelists or other; its id is "" where the element names none in hex.
type pkgidElement struct {
	file string
	id   string
	fn   func(string, []byte) error
}

func (p *pkgidElement) token(int, xml.Token) error { return nil }

func (p *pkgidElement) done(raw []byte) error {
	if p.id == "" {
		return notRead(p.file, "a package without a pkgid in hex")
	}
	return p.fn(p.id, raw)
}
