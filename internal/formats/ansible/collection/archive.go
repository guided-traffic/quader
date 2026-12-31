// Package collection reads a collection archive, the gzip-compressed tar file `ansible-galaxy collection build` writes and
// `ansible-galaxy collection install` downloads (R-ANS-010, R-ANS-031). The archive is untrusted input: it is read as a bounded stream
// through internal/formats/untrusted, never extracted, and accepted only when it is internally consistent: MANIFEST.json names its
// collection and the digest of FILES.json, FILES.json lists every file of the archive with its digest, and nothing is in the archive
// that FILES.json does not list. The client's `collection verify` has something to verify against then. A symbolic link whose target
// stays inside the archive is admitted, as the client's own build writes it and its install admits it, and is never read through
// (Q-ANS-91).
//
// It is a leaf: it imports the standard library, the YAML module (for one scalar of meta/runtime.yml), internal/errs,
// internal/formats/untrusted and internal/formats/yamlscan.
package collection

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"path"
	"sort"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/ansible/version"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// The bounds of the three documents the reader holds in memory (R-ANS-031). Everything else in the archive is streamed through a
// digest and kept nowhere. A MANIFEST.json or FILES.json past its bound refuses the archive; a meta/runtime.yml past its bound is not kept,
// and its field is left empty (Q-ANS-177).
const (
	MaxManifestBytes = 1 << 20
	MaxFilesBytes    = 16 << 20
	MaxRuntimeBytes  = 1 << 20
	// MaxDependencies bounds the dependencies of a manifest (R-ANS-031).
	MaxDependencies = 256
	// maxRequirement bounds the version requirement of one dependency.
	maxRequirement = 256
)

// The names of the archive's own documents.
const (
	ManifestName = "MANIFEST.json"
	FilesName    = "FILES.json"
	RuntimeName  = "meta/runtime.yml"
)

// reserved are these documents: each has one spelling in the archive (Q-ARCH-1586).
var reserved = untrusted.Reserve(ManifestName, FilesName, RuntimeName)

// The reasons of an [Error], stable strings that the format maps to the codes of R-ANS-007 and to the messages of a failed import task
// (R-ANS-009).
const (
	// ReasonUnreadable: the content is no gzip-compressed tar archive, or holds a structure no reader should be asked to resolve (a
	// hard link, a symbolic link with an absolute target or one that leaves the archive, a device, a repeated name, another spelling of one
	// of the archive's own documents, data after the end).
	ReasonUnreadable = "unreadable_archive"
	// ReasonBound: a bound was crossed (entries, bytes, a document, the compression ratio).
	ReasonBound = "bound_exceeded"
	// ReasonUnsafeName: an entry name is absolute, leaves the archive or holds a character no file name should.
	ReasonUnsafeName = "unsafe_name"
	// ReasonMissingManifest and ReasonMissingFiles: MANIFEST.json or FILES.json is not at the root of the archive.
	ReasonMissingManifest = "missing_manifest"
	ReasonMissingFiles    = "missing_files_json"
	// ReasonManifestInvalid and ReasonFilesInvalid: the document is not JSON of the shape the format defines.
	ReasonManifestInvalid = "manifest_invalid"
	ReasonFilesInvalid    = "files_invalid"
	// ReasonFilesChecksum: the digest of FILES.json is not the one MANIFEST.json holds.
	ReasonFilesChecksum = "files_checksum_mismatch"
	// ReasonMemberChecksum: a file's digest is not the one FILES.json lists; ReasonMemberMissing: a listed file is not in the archive;
	// ReasonUnlistedMember: a file of the archive is not listed.
	ReasonMemberChecksum = "member_checksum_mismatch"
	ReasonMemberMissing  = "member_missing"
	ReasonUnlistedMember = "unlisted_member"
	// ReasonInvalidName and ReasonInvalidVersion: the identity of the manifest breaks the rules of R-ANS-002.
	ReasonInvalidName    = "invalid_name"
	ReasonInvalidVersion = "invalid_version"
	// ReasonInvalidDependencies: a dependency key is no collection name, a requirement is no string, or there are too many.
	ReasonInvalidDependencies = "invalid_dependencies"
)

// Error is the refusal of an archive: a reason of this package and a sentence a person can act on. Bound is true when a bound was
// crossed (the archive may be a collection, only too large); the caller decides between 413 and a failed task.
type Error struct {
	Reason string
	Detail string
	Bound  bool
	cause  error
}

func (e *Error) Error() string { return e.Reason + ": " + e.Detail }

// Unwrap returns the error of the stream layer that raised the refusal, if there was one.
func (e *Error) Unwrap() error { return e.cause }

func refuse(reason, format string, args ...any) *Error {
	return &Error{Reason: reason, Detail: fmt.Sprintf(format, args...)}
}

// fromStream maps what the bounded reader returned: a bound crossed or a refused structure become an [Error]; an I/O or context error
// is the caller's and passes unchanged.
func fromStream(err error) error {
	switch {
	case untrusted.IsTooLarge(err):
		return &Error{Reason: ReasonBound, Detail: sentence(err), Bound: true, cause: err}
	case untrusted.IsRefused(err):
		return &Error{Reason: ReasonUnreadable, Detail: sentence(err), cause: err}
	}
	return err
}

func sentence(err error) string {
	s := err.Error()
	if i := strings.Index(s, ": "); i >= 0 && i < 40 && !strings.Contains(s[:i], " ") {
		return s[i+2:]
	}
	return s
}

// Archive is what the reader learned of a valid archive.
type Archive struct {
	Namespace, Name, Version string
	// Info is collection_info reduced to the keys of a version document's metadata (authors, description, documentation, homepage,
	// issues, license, license_file, readme, repository, tags), as compact JSON in the order of [InfoKeys]. The dependencies are
	// in Dependencies and not here.
	Info json.RawMessage
	// Dependencies are the collection_info.dependencies: "<ns>.<name>" to a version requirement.
	Dependencies map[string]string
	// RequiresAnsible is the requires_ansible of meta/runtime.yml, "" when the file is absent or was ignored.
	RequiresAnsible string
	// Files is the number of regular files besides MANIFEST.json and FILES.json.
	Files int
	// ReadmeName is the path of the readme inside the archive that collection_info.readme names and the archive holds, "" when there
	// is none.
	ReadmeName string
	// Warnings are the findings that did not refuse the archive (a meta/runtime.yml that was ignored).
	Warnings []string
	// HasRuntime says that meta/runtime.yml is a member, and RuntimeIgnored that it could not be read (a warning says why): the import
	// warns of a collection that declares no requires_ansible (R-ANS-062).
	HasRuntime, RuntimeIgnored bool
	// Manifest is MANIFEST.json as the archive holds it: what a detached signature of the collection signs (signatures.md R-SIG-031).
	Manifest []byte
}

// FileName is the name `ansible-galaxy collection build` gives the archive of this collection version.
func (a *Archive) FileName() string { return FileName(a.Namespace, a.Name, a.Version) }

// InfoKeys are the keys of collection_info that a version document's metadata carries, in the order the reader writes them.
func InfoKeys() []string {
	return []string{"authors", "description", "documentation", "homepage", "issues", "license", "license_file", "readme", "repository", "tags"}
}

// DefaultLimits are the bounds the format reads an archive under: the defaults of R-ARCH-028 with the one entry that is kept in
// memory raised per call (a FILES.json may be 16 MiB, [MaxFilesBytes]). A format may lower the core's defaults and not raise them,
// so the entry count (10,000), the inflated total (2 GiB) and the ratio (100:1, held over the whole archive, Q-ANS-176) are the core's
// (Q-ANS-30).
func DefaultLimits() untrusted.Limits { return untrusted.DefaultLimits() }

// ReadArchive reads and validates the collection archive in r in one pass: the stream is read once, every member goes through a digest
// and the two documents are kept, so the archive needs no random access and a fill can hand it the body it is storing. lim are the
// bounds of the call (the core's, tightened by the format); the deadline of lim ends the whole read. The error is an [*Error] for an
// archive that is refused, and the stream's own error for a failure of r or of ctx. A [Tap] given with [WithTap] sees the first bytes of the
// members it wants (R-ANS-034).
func ReadArchive(ctx context.Context, r io.Reader, lim untrusted.Limits, opts ...Option) (*Archive, error) {
	var cfg options
	for _, o := range opts {
		o(&cfg)
	}
	ctx, cancel := lim.Context(ctx)
	defer cancel()
	tr := untrusted.NewTarGz(ctx, r, lim, untrusted.ContainedSymlinks(), untrusted.ReservedNames(reserved))
	defer tr.Close()
	var (
		manifest, files []byte
		runtime         runtimeFile
		members         = map[string]string{} // file name to the hex digest of its content
		links           = map[string]string{} // link name to its resolved target; never read through (Q-ANS-91)
		spelled         = map[string]string{} // link name to its target as the link spells it
		names           []string              // every entry name, for the rule that nothing lies below a link
	)
	for {
		e, err := tr.Next()
		if err != nil {
			// A refusal can wrap io.EOF as its cause (an empty body), so the refusal is looked at first.
			if ferr := fromStream(err); !errors.Is(ferr, io.EOF) || errors.As(ferr, new(*Error)) {
				return nil, ferr
			}
			break
		}
		name, err := cleanName(e.Name)
		if err != nil {
			return nil, err
		}
		if e.Dir {
			continue
		}
		if name == "" {
			return nil, refuse(ReasonUnsafeName, "an entry has no name")
		}
		names = append(names, name)
		if e.Link {
			// A contained link is kept as a name and its target; nothing is read through it, so a document, the README or a
			// source reached only through a link is absent to the reader, as it is to the tap (Q-ANS-91).
			links[name], spelled[name] = e.Target, e.Linkname
			continue
		}
		switch name {
		case ManifestName:
			manifest, err = tr.ReadEntry(MaxManifestBytes)
		case FilesName:
			files, err = tr.ReadEntry(MaxFilesBytes)
			if err == nil {
				members[name] = digest(files)
			}
		case RuntimeName:
			members[name], err = streamMember(tr, name, e.Size, &runtime)
		default:
			members[name], err = streamMember(tr, name, e.Size, cfg.tap)
		}
		if err != nil {
			return nil, fromStream(err)
		}
	}
	if err := checkLinkSteps(links, spelled, names); err != nil {
		return nil, err
	}
	switch {
	case manifest == nil:
		return nil, refuse(ReasonMissingManifest, "the archive has no %s at its root", ManifestName)
	case files == nil:
		return nil, refuse(ReasonMissingFiles, "the archive has no %s at its root", FilesName)
	}
	a, err := readManifest(manifest, members[FilesName], lim)
	if err != nil {
		return nil, err
	}
	a.Manifest = manifest
	if err := checkFiles(files, members, links, lim); err != nil {
		return nil, err
	}
	a.Files = len(members) - 1 // FILES.json is one of the members; MANIFEST.json is not hashed
	if a.HasRuntime = runtime.found; a.HasRuntime {
		var unread error
		if a.RequiresAnsible, unread, err = runtime.requiresAnsible(ctx); err != nil {
			return nil, err
		}
		if unread != nil {
			a.RuntimeIgnored = true
			a.Warnings = append(a.Warnings, unread.Error()+"; requires_ansible is left empty")
		}
	}
	if a.ReadmeName != "" {
		if _, ok := members[a.ReadmeName]; !ok {
			a.ReadmeName = ""
		}
	}
	return a, nil
}

// checkLinkSteps refuses what a lexical check of a link's target cannot vouch for once the links are made on a file system: a target
// whose resolution passes through another link before its last step (a link "a" to "sub/l/../.." with "sub/l" a link to ".." cleans
// to the root and leaves it on a disk), and an entry that lies below a link. ansible-galaxy collection build writes neither: it
// resolves a target to the file it names and does not walk into a linked directory (Q-ANS-91, the rule of npm's Q-NPM-55).
func checkLinkSteps(links, spelled map[string]string, names []string) error {
	if len(links) == 0 {
		return nil
	}
	for name, target := range spelled {
		var at []string
		if dir := path.Dir(name); dir != "." {
			at = strings.Split(dir, "/")
		}
		steps := strings.Split(target, "/")
		for i, step := range steps {
			switch step {
			case "", ".":
				continue
			case "..":
				if len(at) > 0 {
					at = at[:len(at)-1]
				}
				continue
			}
			at = append(at, step)
			if _, isLink := links[strings.Join(at, "/")]; isLink && i < len(steps)-1 {
				return refuse(ReasonUnreadable, "the link %q is resolved through the link %q", short(name), short(strings.Join(at, "/")))
			}
		}
	}
	for _, n := range names {
		for d := path.Dir(n); d != "."; d = path.Dir(d) {
			if _, isLink := links[d]; isLink {
				return refuse(ReasonUnreadable, "the entry %q lies below the link %q", short(n), short(d))
			}
		}
	}
	return nil
}

// streamMember streams the current member through its digest and hands tap the first bytes it wants of it.
func streamMember(tr *untrusted.TarReader, name string, size int64, tap Tap) (sum string, err error) {
	h := sha256.New()
	var w io.Writer = h
	var kept *capWriter
	if tap != nil {
		if n, ok := tap.Wants(name, size); ok {
			kept = newCapWriter(n, size)
			w = io.MultiWriter(h, kept)
		}
	}
	if _, err := tr.Stream(w); err != nil {
		return "", err
	}
	if kept != nil {
		tap.Take(name, kept.buf)
	}
	return hex.EncodeToString(h.Sum(nil)), nil
}

func digest(b []byte) string {
	sum := sha256.Sum256(b)
	return hex.EncodeToString(sum[:])
}

// cleanName turns the name of an entry into the name FILES.json uses: no leading "./", no trailing slash. A directory "." is "". An
// absolute name, a ".." or "." segment inside, a backslash or a control character is refused.
func cleanName(n string) (string, error) {
	n = strings.TrimSuffix(strings.TrimPrefix(n, "./"), "/")
	if n == "" || n == "." {
		return "", nil
	}
	if strings.HasPrefix(n, "/") || strings.ContainsRune(n, '\\') || !printable(n) {
		return "", refuse(ReasonUnsafeName, "the entry name %q is not a relative path of the archive", short(n))
	}
	for _, seg := range strings.Split(n, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return "", refuse(ReasonUnsafeName, "the entry name %q leaves the archive or has an empty segment", short(n))
		}
	}
	return path.Clean(n), nil
}

func short(s string) string {
	if len(s) > 80 {
		return s[:80] + "..."
	}
	return s
}

// invalidDoc is the refusal of one of the two documents for what its reader met: a bound as a bound, anything else with reason and what
// the reader says of it.
func invalidDoc(reason, name string, err error) error {
	if untrusted.IsTooLarge(err) {
		return fromStream(err)
	}
	return &Error{Reason: reason, Detail: name + ": " + sentence(err), cause: err}
}

// fileEntry is a file as FILES.json lists it, and as MANIFEST.json names FILES.json.
type fileEntry struct {
	name, ftype              string
	chksumType, chksumSHA256 *string
}

// readFileEntry reads an entry by the exact names of its members, each at most once, as ansible-galaxy does (Q-ARCH-1587).
func readFileEntry(raw json.RawMessage, lim untrusted.Limits) (fileEntry, error) {
	var e fileEntry
	m, err := untrusted.JSONObject(raw, lim, "name", "ftype", "chksum_type", "chksum_sha256")
	if err != nil {
		return e, err
	}
	for _, f := range [...]struct {
		member string
		into   any
	}{{"name", &e.name}, {"ftype", &e.ftype}, {"chksum_type", &e.chksumType}, {"chksum_sha256", &e.chksumSHA256}} {
		if v, ok := m[f.member]; ok {
			if err := json.Unmarshal(v, f.into); err != nil {
				return e, untrusted.Refused(f.member+" of an entry is not a string", errs.WithCause(err))
			}
		}
	}
	return e, nil
}

// sum is the entry's SHA-256, ok false where it names none.
func (e fileEntry) sum() (hexSum string, ok bool) {
	if e.chksumType == nil || *e.chksumType != "sha256" || e.chksumSHA256 == nil {
		return "", false
	}
	return *e.chksumSHA256, true
}

// readManifest reads MANIFEST.json (R-ANS-010) by the exact names of its members (Q-ARCH-1587). collection_info, of which members go on
// into the version's documents, holds nothing two parsers read differently (Q-ARCH-1593).
func readManifest(doc []byte, filesDigest string, lim untrusted.Limits) (*Archive, error) {
	invalid := func(err error) error { return invalidDoc(ReasonManifestInvalid, ManifestName, err) }
	m, err := untrusted.JSONObject(doc, lim, "collection_info", "file_manifest_file")
	if err != nil {
		return nil, invalid(err)
	}
	if m["collection_info"] == nil {
		return nil, refuse(ReasonManifestInvalid, "%s has no collection_info", ManifestName)
	}
	compact, err := untrusted.CompactJSON(m["collection_info"], lim)
	if err != nil {
		return nil, invalid(err)
	}
	info, err := untrusted.JSONObject(compact, lim)
	if err != nil {
		return nil, invalid(err)
	}
	var f fileEntry
	if raw, ok := m["file_manifest_file"]; ok {
		if f, err = readFileEntry(raw, lim); err != nil {
			return nil, invalid(err)
		}
	}
	sum, ok := f.sum()
	if f.name != FilesName || f.ftype != "file" || !ok {
		return nil, refuse(ReasonManifestInvalid, "file_manifest_file of %s does not describe %s with a sha256 digest", ManifestName, FilesName)
	}
	if !strings.EqualFold(sum, filesDigest) || len(sum) != sha256.Size*2 {
		return nil, refuse(ReasonFilesChecksum, "the sha256 of %s is not the one %s holds", FilesName, ManifestName)
	}
	a := &Archive{}
	if a.Namespace, err = stringField(info, "namespace"); err != nil || !ValidPart(a.Namespace) {
		return nil, refuse(ReasonInvalidName, "the namespace %q is not valid: 1 to 64 characters of a-z, 0-9 and _, not starting with _, with a letter", short(a.Namespace))
	}
	if a.Name, err = stringField(info, "name"); err != nil || !ValidPart(a.Name) {
		return nil, refuse(ReasonInvalidName, "the collection name %q is not valid: 1 to 64 characters of a-z, 0-9 and _, not starting with _, with a letter", short(a.Name))
	}
	if a.Version, err = stringField(info, "version"); err != nil || !version.Valid(a.Version) {
		return nil, refuse(ReasonInvalidVersion, "the version %q is not a semantic version 2.0.0", short(a.Version))
	}
	if a.Dependencies, err = dependencies(info["dependencies"]); err != nil {
		return nil, err
	}
	a.Info = reduceInfo(info)
	if r, e := stringField(info, "readme"); e == nil {
		if n, e := cleanName(r); e == nil {
			a.ReadmeName = n
		}
	}
	return a, nil
}

// stringField reads a JSON string member; a missing member, null or a non-string is an error.
func stringField(m map[string]json.RawMessage, key string) (string, error) {
	var s string
	raw, ok := m[key]
	if !ok {
		return "", errors.New("missing")
	}
	if err := json.Unmarshal(raw, &s); err != nil {
		return "", err
	}
	return s, nil
}

// dependencies reads collection_info.dependencies: an object of "<ns>.<name>" to a requirement string, at most [MaxDependencies].
// A missing member or null is no dependency.
func dependencies(raw json.RawMessage) (map[string]string, error) {
	out := map[string]string{}
	if len(raw) == 0 || string(raw) == "null" {
		return out, nil
	}
	var in map[string]json.RawMessage
	if err := json.Unmarshal(raw, &in); err != nil {
		return nil, refuse(ReasonInvalidDependencies, "dependencies is not an object")
	}
	if len(in) > MaxDependencies {
		return nil, refuse(ReasonInvalidDependencies, "dependencies has %d entries; at most %d are accepted", len(in), MaxDependencies)
	}
	for k, v := range in {
		if _, _, ok := SplitName(k); !ok {
			return nil, refuse(ReasonInvalidDependencies, "the dependency %q is not a collection name <namespace>.<name>", short(k))
		}
		var req string
		if err := json.Unmarshal(v, &req); err != nil || len(req) > maxRequirement || !printable(req) {
			return nil, refuse(ReasonInvalidDependencies, "the requirement of the dependency %q is not a short string", short(k))
		}
		out[k] = req
	}
	return out, nil
}

// reduceInfo keeps the members of collection_info, compacted, that a version document's metadata has, in the order of [InfoKeys], with what
// the database refuses in a text replaced (Q-ANS-220).
func reduceInfo(info map[string]json.RawMessage) json.RawMessage {
	var b bytes.Buffer
	b.WriteByte('{')
	for _, k := range InfoKeys() {
		raw, ok := info[k]
		if !ok {
			continue
		}
		if b.Len() > 1 {
			b.WriteByte(',')
		}
		kb, _ := json.Marshal(k)
		b.Write(kb)
		b.WriteByte(':')
		b.Write(raw)
	}
	b.WriteByte('}')
	return storedtext.JSON(b.Bytes())
}

// checkFiles holds FILES.json (R-ANS-010), read by exact names (Q-ARCH-1587), against the archive: every listed file is a member with the
// listed digest, and every member is listed.
func checkFiles(doc []byte, members, links map[string]string, lim untrusted.Limits) error {
	m, err := untrusted.JSONObject(doc, lim, "files")
	if err != nil {
		return invalidDoc(ReasonFilesInvalid, FilesName, err)
	}
	listed := map[string]bool{}
	if raw := m["files"]; raw != nil && string(raw) != "null" {
		dec := json.NewDecoder(bytes.NewReader(raw))
		err := untrusted.WalkArray(dec, untrusted.DefaultLimits().Tighten(lim).JSONMembers, func() error {
			var raw json.RawMessage
			if err := dec.Decode(&raw); err != nil {
				return untrusted.Refused("the list of files does not parse", errs.WithCause(err))
			}
			e, err := readFileEntry(raw, lim)
			if err != nil {
				return err
			}
			return checkListed(e, listed, members, links)
		})
		if err != nil {
			if errors.As(err, new(*Error)) {
				return err
			}
			return invalidDoc(ReasonFilesInvalid, FilesName, err)
		}
	}
	var unlisted []string
	for name := range members {
		if name != FilesName && !listed[name] {
			unlisted = append(unlisted, name)
		}
	}
	for name := range links {
		if !listed[name] {
			unlisted = append(unlisted, name)
		}
	}
	if len(unlisted) > 0 {
		sort.Strings(unlisted)
		return refuse(ReasonUnlistedMember, "the archive holds %q, which %s does not list", short(unlisted[0]), FilesName)
	}
	return nil
}

// checkListed holds one entry of FILES.json against the archive and marks it in listed. A file that is a link is listed with the digest
// of the file it points at, as ansible-galaxy collection build writes it: the target is found among the members by its name, and its
// digest, taken when the target itself was read, is compared (Q-ANS-91).
func checkListed(e fileEntry, listed map[string]bool, members, links map[string]string) error {
	name, err := cleanName(e.name)
	if err != nil {
		return err
	}
	if listed[name] && name != "" {
		return refuse(ReasonFilesInvalid, "%s lists %q twice", FilesName, short(e.name))
	}
	listed[name] = true
	switch e.ftype {
	case "dir":
		return nil
	case "file":
	default:
		return refuse(ReasonFilesInvalid, "%s lists %q with the type %q; only file and dir are accepted", FilesName, short(e.name), short(e.ftype))
	}
	sum, ok := e.sum()
	if name == "" || !ok {
		return refuse(ReasonFilesInvalid, "%s lists the file %q without a sha256 digest", FilesName, short(e.name))
	}
	have, ok := members[name]
	if _, isLink := links[name]; isLink {
		target, resolved := untrusted.ResolveLink(links, name)
		if have, ok = members[target]; !resolved || !ok {
			return refuse(ReasonMemberMissing, "%s lists %q, a link to %q, which is no file of the archive", FilesName, short(e.name), short(links[name]))
		}
	}
	switch {
	case !ok || name == FilesName:
		return refuse(ReasonMemberMissing, "%s lists the file %q, which the archive does not hold", FilesName, short(e.name))
	case !strings.EqualFold(have, sum):
		return refuse(ReasonMemberChecksum, "the sha256 of %q is not the one %s lists", short(e.name), FilesName)
	}
	return nil
}
