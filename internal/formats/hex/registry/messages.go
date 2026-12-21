package registry

import (
	"math"

	"google.golang.org/protobuf/encoding/protowire"
)

// The messages of hex_core 0.22.0's proto/hex_pb_names.proto, hex_pb_versions.proto and hex_pb_package.proto. Each keeps the fields
// it does not know in Unknown, as they came, and writes them after its known fields (Q-HEX-44). An optional string or bool is
// written when it is set, which is not empty or true; an optional message or a scalar whose zero means something is a pointer.

// Timestamp is google.protobuf.Timestamp's shape: seconds since the Unix epoch and nanoseconds.
type Timestamp struct {
	Seconds int64
	Nanos   int32
	Unknown []byte
}

// Names is the file names: every package of the repository the caller may read (R-HEX-004).
type Names struct {
	Packages   []NamesPackage
	Repository string
	Unknown    []byte
}

// NamesPackage is one package of Names.
type NamesPackage struct {
	Name      string
	UpdatedAt *Timestamp // the newest change of its releases
	Unknown   []byte
}

// Versions is the file versions: every package with its versions.
type Versions struct {
	Packages   []VersionsPackage
	Repository string
	Unknown    []byte
}

// VersionsPackage is one package of Versions. Retired and WithAdvisories are indexes into Versions.
type VersionsPackage struct {
	Name           string
	Versions       []string
	Retired        []int32
	WithAdvisories []int32
	Unknown        []byte
}

// Package is the file packages/<name>: the package's releases, oldest first, and the advisories its releases name.
type Package struct {
	Releases   []Release
	Name       string
	Repository string
	Advisories []Advisory
	Unknown    []byte
}

// Release is one version of a package.
type Release struct {
	Version         string
	InnerChecksum   []byte // the SHA-256 of VERSION, metadata.config and contents.tar.gz, 32 bytes
	Dependencies    []Dependency
	Retired         *RetirementStatus
	OuterChecksum   []byte   // the SHA-256 of the tarball, 32 bytes; required when a release is written
	AdvisoryIndexes []uint32 // indexes into Package.Advisories
	PublishedAt     *Timestamp
	Unknown         []byte
}

// RetirementReason is why a release is retired. A value this package does not name is kept as its number.
type RetirementReason int32

// The reasons of hex_pb_package.proto.
const (
	RetiredOther      RetirementReason = 0
	RetiredInvalid    RetirementReason = 1
	RetiredSecurity   RetirementReason = 2
	RetiredDeprecated RetirementReason = 3
	RetiredRenamed    RetirementReason = 4
)

// RetirementStatus marks a retired release.
type RetirementStatus struct {
	Reason  RetirementReason
	Message string
	Unknown []byte
}

// Dependency is one requirement of a release.
type Dependency struct {
	Package     string
	Requirement string
	Optional    bool
	App         string // the OTP application, when it is not the package's name
	Repository  string // the repository of the dependency; Quader writes none (Q-HEX-7)
	Unknown     []byte
}

// Severity is an advisory's severity. A value this package does not name is kept as its number.
type Severity int32

// The severities of hex_pb_package.proto.
const (
	SeverityNone     Severity = 0
	SeverityLow      Severity = 1
	SeverityMedium   Severity = 2
	SeverityHigh     Severity = 3
	SeverityCritical Severity = 4
)

// Advisory is one security advisory of a package (hex_pb_package.proto's SecurityAdvisory).
type Advisory struct {
	ID        string
	Summary   string
	HTMLURL   string
	Severity  *Severity
	CVSSScore *float32
	APIURL    string
	Aliases   []string
	Unknown   []byte
}

// DecodeNames reads a Names payload.
func DecodeNames(b []byte, lim Limits) (*Names, error) {
	budget := lim.Values
	return decodeNames(b, &budget)
}

func decodeNames(b []byte, budget *int) (*Names, error) {
	m := &Names{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Packages, err = appendMessage(f, budget, m.Packages, decodeNamesPackage)
		case 2:
			m.Repository, err = r.stringOnce(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(2)
}

// EachName reads a Names payload package by package and answers the repository it names: a caller that keeps a few fields of each holds
// no second copy of the file. each sees packages before the rest of the payload is read, so what it kept counts only without an error.
func EachName(b []byte, lim Limits, each func(p *NamesPackage)) (repository string, err error) {
	budget := lim.Values
	r := newReader(&budget)
	_, err = r.walk(b, func(f field) (bool, error) {
		switch f.num {
		case 1:
			v, err := repeatedBytes(f)
			if err != nil {
				return true, err
			}
			p, err := decodeNamesPackage(v, &budget)
			if err != nil {
				return true, err
			}
			each(p)
		case 2:
			var err error
			repository, err = r.stringOnce(f)
			return true, err
		}
		return true, nil // a field of a later version names no package
	})
	if err != nil {
		return "", err
	}
	return repository, r.need(2)
}

func decodeNamesPackage(b []byte, budget *int) (*NamesPackage, error) {
	m := &NamesPackage{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Name, err = r.stringOnce(f)
		case 3:
			m.UpdatedAt, err = r.timestamp(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1)
}

// Marshal writes the payload in hex_core's field order.
func (m *Names) Marshal() []byte {
	var b []byte
	for i := range m.Packages {
		b = putBytes(b, 1, m.Packages[i].marshal())
	}
	b = putString(b, 2, m.Repository)
	return append(b, m.Unknown...)
}

func (m *NamesPackage) marshal() []byte {
	b := putString(nil, 1, m.Name)
	if m.UpdatedAt != nil {
		b = putBytes(b, 3, m.UpdatedAt.marshal())
	}
	return append(b, m.Unknown...)
}

// DecodeVersions reads a Versions payload.
func DecodeVersions(b []byte, lim Limits) (*Versions, error) {
	budget := lim.Values
	m := &Versions{}
	r := newReader(&budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Packages, err = appendMessage(f, &budget, m.Packages, decodeVersionsPackage)
		case 2:
			m.Repository, err = r.stringOnce(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(2)
}

func decodeVersionsPackage(b []byte, budget *int) (*VersionsPackage, error) {
	m := &VersionsPackage{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Name, err = r.stringOnce(f)
		case 2:
			var v []byte
			v, err = repeatedBytes(f)
			m.Versions = append(m.Versions, string(v))
		case 3:
			m.Retired, err = r.int32s(f, m.Retired)
		case 5:
			m.WithAdvisories, err = r.int32s(f, m.WithAdvisories)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1)
}

// Marshal writes the payload in hex_core's field order, retired and with_advisories packed as the .proto declares them.
func (m *Versions) Marshal() []byte {
	var b []byte
	for i := range m.Packages {
		b = putBytes(b, 1, m.Packages[i].marshal())
	}
	b = putString(b, 2, m.Repository)
	return append(b, m.Unknown...)
}

func (m *VersionsPackage) marshal() []byte {
	b := putString(nil, 1, m.Name)
	for _, v := range m.Versions {
		b = putString(b, 2, v)
	}
	b = putPacked(b, 3, m.Retired)
	b = putPacked(b, 5, m.WithAdvisories)
	return append(b, m.Unknown...)
}

// DecodePackage reads a Package payload. Whether its name and repository are the ones asked for is the caller's to check
// (R-HEX-016).
func DecodePackage(b []byte, lim Limits) (*Package, error) {
	budget := lim.Values
	m := &Package{}
	r := newReader(&budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Releases, err = appendMessage(f, &budget, m.Releases, decodeRelease)
		case 2:
			m.Name, err = r.stringOnce(f)
		case 3:
			m.Repository, err = r.stringOnce(f)
		case 4:
			m.Advisories, err = appendMessage(f, &budget, m.Advisories, decodeAdvisory)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(2, 3)
}

func decodeRelease(b []byte, budget *int) (*Release, error) {
	m := &Release{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Version, err = r.stringOnce(f)
		case 2:
			m.InnerChecksum, err = r.bytesOnce(f)
		case 3:
			m.Dependencies, err = appendMessage(f, budget, m.Dependencies, decodeDependency)
		case 4:
			var v []byte
			if v, err = r.bytesOnce(f); err == nil {
				m.Retired, err = decodeRetirement(v, budget)
			}
		case 5:
			m.OuterChecksum, err = r.bytesOnce(f)
		case 6:
			m.AdvisoryIndexes, err = r.uint32s(f, m.AdvisoryIndexes)
		case 7:
			m.PublishedAt, err = r.timestamp(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1, 2)
}

func decodeRetirement(b []byte, budget *int) (*RetirementStatus, error) {
	m := &RetirementStatus{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			var v uint64
			v, err = r.varintOnce(f)
			m.Reason = RetirementReason(int32(int64(v))) //nolint:gosec // an enum is the low 32 bits of the varint
		case 2:
			m.Message, err = r.stringOnce(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1)
}

func decodeDependency(b []byte, budget *int) (*Dependency, error) {
	m := &Dependency{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.Package, err = r.stringOnce(f)
		case 2:
			m.Requirement, err = r.stringOnce(f)
		case 3:
			var v uint64
			v, err = r.varintOnce(f)
			m.Optional = v != 0
		case 4:
			m.App, err = r.stringOnce(f)
		case 5:
			m.Repository, err = r.stringOnce(f)
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1, 2)
}

func decodeAdvisory(b []byte, budget *int) (*Advisory, error) {
	m := &Advisory{}
	r := newReader(budget)
	unknown, err := r.walk(b, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			m.ID, err = r.stringOnce(f)
		case 2:
			m.Summary, err = r.stringOnce(f)
		case 3:
			m.HTMLURL, err = r.stringOnce(f)
		case 4:
			var v uint64
			v, err = r.varintOnce(f)
			s := Severity(int32(int64(v))) //nolint:gosec // an enum is the low 32 bits of the varint
			m.Severity = &s
		case 5:
			if f.typ != protowire.Fixed32Type {
				return true, ErrMalformed
			}
			if err = r.once(f); err == nil {
				v := math.Float32frombits(uint32(f.v)) //nolint:gosec // a fixed32 value
				m.CVSSScore = &v
			}
		case 6:
			m.APIURL, err = r.stringOnce(f)
		case 7:
			var v []byte
			v, err = repeatedBytes(f)
			m.Aliases = append(m.Aliases, string(v))
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	m.Unknown = unknown
	return m, r.need(1, 2, 3, 6)
}

// timestamp reads a singular Timestamp field.
func (r *reader) timestamp(f field) (*Timestamp, error) {
	v, err := r.bytesOnce(f)
	if err != nil {
		return nil, err
	}
	m := &Timestamp{}
	tr := newReader(r.budget)
	m.Unknown, err = tr.walk(v, func(f field) (bool, error) {
		var err error
		switch f.num {
		case 1:
			var x uint64
			x, err = tr.varintOnce(f)
			m.Seconds = int64(x) //nolint:gosec // protobuf's int64 is the varint's 64 bits
		case 2:
			var x uint64
			x, err = tr.varintOnce(f)
			m.Nanos = int32(int64(x)) //nolint:gosec // protobuf's int32 is the low 32 bits of the varint
		default:
			return false, nil
		}
		return true, err
	})
	if err != nil {
		return nil, err
	}
	return m, tr.need(1, 2)
}

// Marshal writes the payload in hex_core's field order.
func (m *Package) Marshal() []byte {
	var b []byte
	for i := range m.Releases {
		b = putBytes(b, 1, m.Releases[i].marshal())
	}
	b = putString(b, 2, m.Name)
	b = putString(b, 3, m.Repository)
	for i := range m.Advisories {
		b = putBytes(b, 4, m.Advisories[i].marshal())
	}
	return append(b, m.Unknown...)
}

func (m *Release) marshal() []byte {
	b := putString(nil, 1, m.Version)
	b = putBytes(b, 2, m.InnerChecksum)
	for i := range m.Dependencies {
		b = putBytes(b, 3, m.Dependencies[i].marshal())
	}
	if m.Retired != nil {
		b = putBytes(b, 4, m.Retired.marshal())
	}
	if m.OuterChecksum != nil {
		b = putBytes(b, 5, m.OuterChecksum)
	}
	for _, i := range m.AdvisoryIndexes { // repeated uint32 without [packed=true]: proto2 writes each element as a field
		b = putVarint(b, 6, uint64(i))
	}
	if m.PublishedAt != nil {
		b = putBytes(b, 7, m.PublishedAt.marshal())
	}
	return append(b, m.Unknown...)
}

func (m *RetirementStatus) marshal() []byte {
	b := putInt(nil, 1, int64(m.Reason))
	if m.Message != "" {
		b = putString(b, 2, m.Message)
	}
	return append(b, m.Unknown...)
}

func (m *Dependency) marshal() []byte {
	b := putString(nil, 1, m.Package)
	b = putString(b, 2, m.Requirement)
	if m.Optional {
		b = putVarint(b, 3, 1)
	}
	if m.App != "" {
		b = putString(b, 4, m.App)
	}
	if m.Repository != "" {
		b = putString(b, 5, m.Repository)
	}
	return append(b, m.Unknown...)
}

func (m *Advisory) marshal() []byte {
	b := putString(nil, 1, m.ID)
	b = putString(b, 2, m.Summary)
	b = putString(b, 3, m.HTMLURL)
	if m.Severity != nil {
		b = putInt(b, 4, int64(*m.Severity))
	}
	if m.CVSSScore != nil {
		b = putFloat(b, 5, *m.CVSSScore)
	}
	b = putString(b, 6, m.APIURL)
	for _, a := range m.Aliases {
		b = putString(b, 7, a)
	}
	return append(b, m.Unknown...)
}

func (m *Timestamp) marshal() []byte {
	b := putInt(nil, 1, m.Seconds)
	b = putInt(b, 2, int64(m.Nanos))
	return append(b, m.Unknown...)
}

// appendMessage reads one element of a repeated message field into the slice.
func appendMessage[T any](f field, budget *int, into []T, decode func([]byte, *int) (*T, error)) ([]T, error) {
	v, err := repeatedBytes(f)
	if err != nil {
		return into, err
	}
	m, err := decode(v, budget)
	if err != nil {
		return into, err
	}
	return append(into, *m), nil
}
