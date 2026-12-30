package condapkg

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"slices"
	"strconv"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
)

// MaxRecordBytes bounds a record's stored JSON (R-CONDA-005).
const MaxRecordBytes = 64 << 10

// The members of a record Quader writes itself, from the bytes it stored: an index.json that names them has them replaced.
const (
	memberMD5        = "md5"
	memberSHA256     = "sha256"
	memberSize       = "size"
	memberRunExports = "run_exports"
)

// memberFn would name another file than Quader's: an index.json that names it has it left out (Q-CONDA-76).
const memberFn = "fn"

// maxTimestamp is the last timestamp Quader takes, in milliseconds: the end of the year 9998. pixi reads none past 9999-12-30 [V-run].
const maxTimestamp = 253370764800000 - 1

// filtered is whether a member of index.json is one the reference indexer leaves out of a record (conda-index 0.13.0, the
// filter_fields of index/cache.py): a record lists none of them, as conda-forge's repodata.json does not.
func filtered(member string) bool {
	switch member {
	case "arch", "binstar", "has_prefix", "machine", "mtime", "operatingsystem", "platform", "requires_features", "target-triplet", "ucs":
		return true
	}
	return false
}

// The kinds of a noarch package (conda's NoarchType).
const (
	NoarchPython  = "python"
	NoarchGeneric = "generic"
)

// Index is a file's info/index.json (CEP-36): the members Quader checks and uses, and every member as the file holds it.
type Index struct {
	Name, Version, Build string
	BuildNumber          int64
	Subdir               string
	// Noarch is "python", "generic" or "" for a package of one platform: conda's reading of the member, where true is "generic" and
	// false or null is none.
	Noarch     string
	Depends    []string
	Constrains []string
	License    string
	// Members is every member of index.json, compacted, but md5, sha256, size and run_exports, which Quader writes, fn, the members
	// conda's indexer leaves out (arch, platform and eight more), and a typed member that is null; and none of them names an address, at any
	// depth (AddressMember).
	Members map[string]json.RawMessage
}

// ParseIndex reads info/index.json within l's JSON bounds: name, version, build, build_number (an integer from 0) and subdir are
// required and valid by R-CONDA-003; depends and constrains, when present, are lists of strings; license a string; noarch "python",
// "generic", a boolean or null; the other members the clients' readers type are of their kind (checkKinds). Every other member is kept
// as the file holds it, but those conda's indexer leaves out, fn, and at any depth what names an address (AddressMember). A document two parsers read differently is refused
// (untrusted.CompactJSON): its members go into the index every client of the channel reads. A refusal is 400 conda_invalid_package.
func ParseIndex(data []byte, l untrusted.Limits) (Index, error) {
	doc, err := compactObject(indexJSON, data, l)
	if err != nil {
		return Index{}, err
	}
	members, err := untrusted.JSONObject(doc, l)
	if err != nil {
		return Index{}, invalid("info/index.json is not a JSON object")
	}
	for _, m := range []string{memberMD5, memberSHA256, memberSize, memberRunExports, memberFn} {
		delete(members, m)
	}
	for m := range members {
		if filtered(m) {
			delete(members, m)
		}
	}
	ix := Index{Members: members}
	if err := ix.decode(); err != nil {
		return Index{}, err
	}
	if err := ix.checkKinds(); err != nil {
		return Index{}, err
	}
	return ix, nil
}

// compactObject is the JSON object of the info file name, compacted, refused where two parsers read it differently, without the members
// that name an address.
func compactObject(name string, data []byte, l untrusted.Limits) (json.RawMessage, error) {
	doc, err := untrusted.CompactJSON(data, l)
	if err != nil && json.Valid(data) {
		if e, ok := errs.As(err); ok {
			return nil, invalid("%s: %s", name, strings.TrimSuffix(e.Detail, "."))
		}
		return nil, err
	}
	if err != nil || doc[0] != '{' {
		return nil, invalid("%s is not a JSON object", name)
	}
	return withoutAddresses(doc)
}

// checkKinds holds the optional members pixi's reader types to their kind, since one of another kind takes every record of its package's
// name from pixi [V-run] (Q-CONDA-76), and leaves out one that is null: null says nothing, and pixi reads no null where it expects a
// list. It runs at the read of a file alone: a stored record passed it.
func (ix *Index) checkKinds() error {
	for _, k := range []struct {
		name, kind string
		ok         func(json.RawMessage) bool
	}{
		{"constrains", "a list of strings", isTexts},
		{"depends", "a list of strings", isTexts},
		{"extra_depends", "an object of lists of strings", isTextLists},
		{"features", "a string", isText},
		{"flags", "a list of strings", isTexts},
		{"legacy_bz2_md5", "an MD5 in hex", isMD5},
		{"legacy_bz2_size", "an integer from 0", isSize},
		{"license_family", "a string", isText},
		{"purls", "a list of strings", isTexts},
		{"python_site_packages_path", "a string", isText},
		{"timestamp", "an integer from 0, in milliseconds, before the year 9999", isTimestamp},
		{"track_features", "a string or a list of strings", func(v json.RawMessage) bool { return isText(v) || isTexts(v) }},
	} {
		raw, present := ix.Members[k.name]
		if !present {
			continue
		}
		if isNull(raw) {
			delete(ix.Members, k.name)
		} else if !k.ok(raw) {
			return invalid("the %s of info/index.json is not %s", k.name, k.kind)
		}
	}
	// decode checked noarch; one that is null or empty says nothing either.
	if raw, present := ix.Members["noarch"]; present && (isNull(raw) || string(raw) == `""`) {
		delete(ix.Members, "noarch")
	}
	return nil
}

func isText(v json.RawMessage) bool { return v[0] == '"' }

// isTexts is whether v is a list of strings; json.Unmarshal reads a null in one as "".
func isTexts(v json.RawMessage) bool {
	var l []*string
	return json.Unmarshal(v, &l) == nil && l != nil && !slices.Contains(l, nil)
}

func isTextLists(v json.RawMessage) bool {
	var m map[string]json.RawMessage
	if json.Unmarshal(v, &m) != nil || m == nil {
		return false
	}
	for _, l := range m {
		if !isTexts(l) {
			return false
		}
	}
	return true
}

func isMD5(v json.RawMessage) bool {
	var s string
	var sum [16]byte
	return json.Unmarshal(v, &s) == nil && decodeHex(s, sum[:])
}

func isSize(v json.RawMessage) bool {
	n, ok := integer(v)
	return ok && n >= 0
}

func isTimestamp(v json.RawMessage) bool {
	n, ok := integer(v)
	return ok && n >= 0 && n <= maxTimestamp
}

// decode reads the typed members out of Members and checks them.
func (ix *Index) decode() error {
	for _, f := range []struct {
		name string
		to   *string
	}{{"name", &ix.Name}, {"version", &ix.Version}, {"build", &ix.Build}, {"subdir", &ix.Subdir}} {
		if !stringMember(ix.Members, f.name, f.to) || *f.to == "" {
			return invalid("info/index.json has no %s string", f.name)
		}
	}
	if err := checkIdentity(ix.Name, ix.Version, ix.Build); err != nil {
		return err
	}
	if !ValidSubdir(ix.Subdir) {
		return invalid("info/index.json names the subdir %s, which is no subdir of CEP-26", quote(ix.Subdir))
	}
	n, ok := integerMember(ix.Members, "build_number")
	if !ok || n < 0 {
		return invalid("info/index.json has no build_number that is an integer from 0")
	}
	ix.BuildNumber = n
	for _, f := range []struct {
		name string
		to   *[]string
	}{{"depends", &ix.Depends}, {"constrains", &ix.Constrains}} {
		if raw, present := ix.Members[f.name]; present && !isNull(raw) {
			if json.Unmarshal(raw, f.to) != nil {
				return invalid("the %s of info/index.json is not a list of strings", f.name)
			}
		}
	}
	if raw, present := ix.Members["license"]; present && !isNull(raw) && !stringMember(ix.Members, "license", &ix.License) {
		return invalid("the license of info/index.json is not a string")
	}
	return ix.decodeNoarch()
}

// decodeNoarch reads noarch as conda's NoarchType.coerce does, for the values a package carries.
func (ix *Index) decodeNoarch() error {
	raw, present := ix.Members["noarch"]
	if !present || isNull(raw) {
		return nil
	}
	var b bool
	if json.Unmarshal(raw, &b) == nil {
		if b {
			ix.Noarch = NoarchGeneric
		}
		return nil
	}
	var s string
	if json.Unmarshal(raw, &s) != nil {
		return invalid("the noarch of info/index.json is neither a string nor a boolean")
	}
	switch strings.ToLower(s) {
	case "":
	case NoarchPython:
		ix.Noarch = NoarchPython
	case NoarchGeneric:
		ix.Noarch = NoarchGeneric
	default:
		return invalid("info/index.json names the noarch kind %s, which is neither python nor generic", quote(s))
	}
	return nil
}

// Check holds the index to the file it came from (R-CONDA-004): the name, version and build of the file name, the subdir of the path,
// and a noarch package in noarch.
func (ix Index) Check(f FileName, subdir string) error {
	if ix.Name != f.Name || ix.Version != f.Version || ix.Build != f.Build {
		return elsewhere("info/index.json names %s, the file name %s", quote(ix.Name+"-"+ix.Version+"-"+ix.Build), quote(f.Stem()))
	}
	if ix.Subdir != subdir {
		return elsewhere("info/index.json names the subdir %s, the path %s", quote(ix.Subdir), quote(subdir))
	}
	if ix.Noarch != "" && subdir != Noarch {
		return elsewhere("a noarch package lies in noarch, not in %s", quote(subdir))
	}
	return nil
}

// Digests are what Quader computed of the bytes it stored.
type Digests struct {
	MD5    [16]byte
	SHA256 [32]byte
	Size   int64
}

// Record is the record of a file (R-CONDA-005, CEP-36): its index.json, run_exports.json (CEP-21) and the digests of the stored bytes.
type Record struct {
	Index Index
	// RunExports is the object of info/run_exports.json, nil when the file has none. It joins a shard's record, never repodata.json's.
	RunExports json.RawMessage
	Digests
}

// NewRecord is the record of a file read and stored. A record whose stored JSON is larger than MaxRecordBytes is 400
// conda_invalid_package.
func (p Package) NewRecord(d Digests) (Record, error) {
	r := Record{Index: p.Index, RunExports: p.RunExports, Digests: d}
	if n := len(r.JSON()); n > MaxRecordBytes {
		return Record{}, invalid("its record is %d bytes, more than %d", n, MaxRecordBytes)
	}
	return r, nil
}

// Form is how a record is written.
type Form uint8

const (
	// Classic is the record of repodata.json: no run_exports, md5 and sha256 in hex.
	Classic Form = iota
	// Stored is the record as Quader keeps it: Classic and run_exports.
	Stored
	// Shard is the record of a shard (CEP-16): run_exports, md5 and sha256 as bytes.
	Shard
)

// Member is one member of a record. JSON is its value, or Bytes for md5 and sha256 in the form Shard.
type Member struct {
	Key   string
	JSON  json.RawMessage
	Bytes []byte
}

// Members are the record's members in form, sorted by key: the file's own, then Quader's md5, sha256 and size replacing any the file
// named, and run_exports in the forms Stored and Shard.
func (r Record) Members(form Form) []Member {
	m := make(map[string]Member, len(r.Index.Members)+4)
	for k, v := range r.Index.Members {
		m[k] = Member{Key: k, JSON: v}
	}
	if form == Shard {
		m[memberMD5] = Member{Key: memberMD5, Bytes: r.MD5[:]}
		m[memberSHA256] = Member{Key: memberSHA256, Bytes: r.SHA256[:]}
	} else {
		m[memberMD5] = Member{Key: memberMD5, JSON: quoted(hex.EncodeToString(r.MD5[:]))}
		m[memberSHA256] = Member{Key: memberSHA256, JSON: quoted(hex.EncodeToString(r.SHA256[:]))}
	}
	m[memberSize] = Member{Key: memberSize, JSON: json.RawMessage(strconv.FormatInt(r.Size, 10))}
	if form != Classic && r.RunExports != nil {
		m[memberRunExports] = Member{Key: memberRunExports, JSON: r.RunExports}
	}
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	slices.Sort(keys)
	out := make([]Member, len(keys))
	for i, k := range keys {
		out[i] = m[k]
	}
	return out
}

// JSON is the record as Quader stores it (the form Stored): one compact object, keys sorted, the same bytes for the same record.
func (r Record) JSON() []byte { return writeObject(r.Members(Stored)) }

// ClassicJSON is the record as repodata.json lists it (the form Classic), written the same way.
func (r Record) ClassicJSON() []byte { return writeObject(r.Members(Classic)) }

// ParseRecord reads a record Quader stored (Record.JSON) back.
func ParseRecord(data []byte) (Record, error) {
	if len(data) > MaxRecordBytes {
		return Record{}, invalid("its record is %d bytes, more than %d", len(data), MaxRecordBytes)
	}
	var members map[string]json.RawMessage
	if err := untrusted.UnmarshalJSON(data, untrusted.Limits{}, &members); err != nil || members == nil {
		return Record{}, invalid("its record is not a JSON object")
	}
	var r Record
	var md5Hex, shaHex string
	if !stringMember(members, memberMD5, &md5Hex) || !decodeHex(md5Hex, r.MD5[:]) ||
		!stringMember(members, memberSHA256, &shaHex) || !decodeHex(shaHex, r.SHA256[:]) {
		return Record{}, invalid("its record has no md5 and sha256 in hex")
	}
	size, ok := integerMember(members, memberSize)
	if !ok || size < 0 {
		return Record{}, invalid("its record has no size")
	}
	r.Size = size
	if v, present := members[memberRunExports]; present {
		r.RunExports = v
	}
	for _, m := range []string{memberMD5, memberSHA256, memberSize, memberRunExports} {
		delete(members, m)
	}
	r.Index = Index{Members: members}
	if err := r.Index.decode(); err != nil {
		return Record{}, err
	}
	return r, nil
}

// Properties are the file's properties (R-CONDA-005): conda.name, conda.version, conda.build, conda.buildNumber, conda.subdir, and
// conda.noarch and conda.license when the index names them.
func (r Record) Properties() map[string]string {
	p := map[string]string{
		"conda.name": r.Index.Name, "conda.version": r.Index.Version, "conda.build": r.Index.Build,
		"conda.buildNumber": strconv.FormatInt(r.Index.BuildNumber, 10), "conda.subdir": r.Index.Subdir,
	}
	if r.Index.Noarch != "" {
		p["conda.noarch"] = r.Index.Noarch
	}
	if r.Index.License != "" {
		p["conda.license"] = r.Index.License
	}
	return p
}

// writeObject writes members, sorted, as one compact JSON object.
func writeObject(ms []Member) []byte {
	var b bytes.Buffer
	b.WriteByte('{')
	for i, m := range ms {
		if i > 0 {
			b.WriteByte(',')
		}
		b.Write(quoted(m.Key))
		b.WriteByte(':')
		if m.Bytes != nil {
			b.Write(quoted(hex.EncodeToString(m.Bytes)))
		} else {
			b.Write(m.JSON)
		}
	}
	b.WriteByte('}')
	return b.Bytes()
}

// quoted is s as a JSON string, with no HTML escapes.
func quoted(s string) json.RawMessage {
	var b bytes.Buffer
	enc := json.NewEncoder(&b)
	enc.SetEscapeHTML(false)
	_ = enc.Encode(s) // a string always encodes
	return bytes.TrimSuffix(b.Bytes(), []byte("\n"))
}

func isNull(v json.RawMessage) bool { return string(v) == "null" }

func stringMember(m map[string]json.RawMessage, name string, to *string) bool {
	raw, ok := m[name]
	return ok && json.Unmarshal(raw, to) == nil
}

// integerMember reads a member that is an integer (integer).
func integerMember(m map[string]json.RawMessage, name string) (int64, bool) {
	raw, ok := m[name]
	if !ok {
		return 0, false
	}
	return integer(raw)
}

// integer reads a JSON integer: no fraction, no exponent, within int64, and not -0, which pixi reads as a fraction [V-run].
func integer(raw json.RawMessage) (int64, bool) {
	n, err := strconv.ParseInt(string(raw), 10, 64)
	return n, err == nil && string(raw) != "-0"
}

func decodeHex(s string, to []byte) bool {
	b, err := hex.DecodeString(s)
	if err != nil || len(b) != len(to) {
		return false
	}
	copy(to, b)
	return true
}
