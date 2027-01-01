package docgen

import (
	"context"
	"path"
	"strings"
	"unicode"
	"unicode/utf8"

	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/storedtext"
)

// What the archive of a role of its own says of the role (R-ANS-020, R-ANS-056, Q-ANS-19880): the licence, the minimum Ansible version and
// the platforms of galaxy_info in meta/main.yml, and the entry points of its argument specs, shaped as a collection's role has them
// (R-ANS-052). The files are read under the refusals of the argument specs (parseYAMLExpanded). A fact that cannot be read, or that passes a
// bound, is left out and the others stay, argument specs with the code why: nothing here refuses an archive.

// The bounds of a role's facts. A text past its bound is no fact, a list keeps its first entries.
const (
	maxRoleMinAnsible       = 64
	maxRoleLicenses         = 8
	maxRoleLicense          = 256
	maxRolePlatforms        = 64
	maxRolePlatform         = 64
	maxRolePlatformVersions = 32
	maxRolePlatformVersion  = 32
)

// roleMetaFiles are the files that hold galaxy_info, in the order Ansible tries them; they are among argSpecFiles.
var roleMetaFiles = [...]string{"main.yml", "main.yaml", "main.json"}

// RoleArchiveReader takes the files of a role's archive as the archive's check meets them. The role is the directory whose meta/ holds one of
// argSpecFiles and whose path is the shortest, the first of equals: an archive may hold further roles below it, in tests for example. At most
// the six files of one meta/ are kept, each within Limits.File.
type RoleArchiveReader struct {
	lim   Limits
	dir   string
	files map[string][]byte
	large map[string]bool
	held  int64 // of files, or reserved
	room  *room
}

// NewRoleArchiveReader returns an empty reader, whose files and trees are charged to the request ctx carries. The caller calls
// [RoleArchiveReader.Release] when it is done.
func NewRoleArchiveReader(ctx context.Context) *RoleArchiveReader {
	return &RoleArchiveReader{lim: DefaultLimits(), room: newRoom(ctx)}
}

// Release gives back what the reader is charged, as Facts does at its end.
func (r *RoleArchiveReader) Release() { r.room.close() }

// Wants reports whether the content of the file named p, size bytes long, is to be handed to Take.
func (r *RoleArchiveReader) Wants(p string, size int64) bool {
	dir, file, ok := roleMetaFile(p)
	if !ok || r.files != nil && dir != r.dir && len(dir) >= len(r.dir) {
		return false
	}
	if r.files == nil || dir != r.dir {
		r.dir, r.files, r.large = dir, map[string][]byte{}, map[string]bool{}
		r.room.dropped(r.held)
		r.held = 0
	}
	if size > r.lim.File {
		// It is there, so no later file is read in its place.
		r.large[file] = true
		return false
	}
	size = max(size, 0)
	r.held += size
	return r.room.hold(size) // without room the pass ends with the guard's refusal, in Facts
}

// Take hands over the content of a file Wants asked for.
func (r *RoleArchiveReader) Take(p string, body []byte) {
	if dir, file, ok := roleMetaFile(p); ok && r.files != nil && dir == r.dir {
		r.files[file] = body
	}
}

// roleMetaFile is the directory of the role and the file of a path <dir>/meta/<file>, the file one of argSpecFiles; dir is "" for a role at
// the root of the archive.
func roleMetaFile(p string) (dir, file string, ok bool) {
	p = path.Clean(p)
	meta, file := path.Split(p)
	meta = strings.TrimSuffix(meta, "/")
	if !argSpecFile(file) || path.Base(meta) != "meta" {
		return "", "", false
	}
	return strings.TrimSuffix(strings.TrimSuffix(meta, "meta"), "/"), file, true
}

// Facts is what the files say. The error is the memory guard's refusal alone, which says nothing of the archive. The facts stay charged to
// the request, which holds them until they are stored.
func (r *RoleArchiveReader) Facts() (rows.RoleArchive, error) {
	defer r.Release()
	out := r.facts()
	if err := r.room.result(int64(len(out.EntryPoints)+len(out.ShortDescription)+len(out.SearchText)), 1+len(out.Licenses)+len(out.Platforms)); err != nil {
		return rows.RoleArchive{}, err
	}
	return out, nil
}

func (r *RoleArchiveReader) facts() rows.RoleArchive {
	out := rows.RoleArchive{Generator: Version}
	r.galaxyInfo(&out)
	r.room.drop(0)
	var w searchWords
	files := make(map[string][]byte, len(r.files))
	for _, f := range argSpecFiles {
		if r.large[f] {
			out.Refused = refusedSpecs(&rows.DocWarning{Path: f, Code: CodeFileTooLarge}, nil)
			return out
		}
		if body, ok := r.files[f]; ok {
			files[f] = body
			break
		}
	}
	eps, short, warn := r.room.readEntryPoints(files, r.lim.File, &w)
	if warn != nil {
		out.Refused = refusedSpecs(warn, files[warn.Path])
	}
	if len(eps) == 0 {
		return out
	}
	blob, err := roleDoc(eps)
	if err != nil || int64(len(blob)) > r.lim.Entry {
		out.Refused = CodeEntryTooLarge
		return out
	}
	out.EntryPoints, out.ShortDescription, out.SearchText = blob, storedtext.Clean(short), storedtext.Clean(w.text())
	return out
}

// galaxyInfo reads the galaxy_info of the first of roleMetaFiles the role has.
func (r *RoleArchiveReader) galaxyInfo(out *rows.RoleArchive) {
	for _, f := range roleMetaFiles {
		if r.large[f] {
			return
		}
		body, ok := r.files[f]
		if !ok {
			continue
		}
		n, err := r.room.parseYAMLExpanded(string(body))
		if err != nil {
			return
		}
		info := member(n, "galaxy_info")
		out.MinAnsibleVersion = roleFact(member(info, "min_ansible_version"), maxRoleMinAnsible)
		out.Licenses = roleFactList(member(info, "license"), maxRoleLicenses, maxRoleLicense)
		out.Platforms = rolePlatforms(member(info, "platforms"))
		return
	}
}

// rolePlatforms reads the list of platforms: each a mapping with a name and versions, or the name alone.
func rolePlatforms(n *yamlNode) []rows.RolePlatform {
	if n == nil || n.Kind != sequenceKind {
		return nil
	}
	var out []rows.RolePlatform
	for _, c := range n.Content {
		if len(out) == maxRolePlatforms {
			break
		}
		p := rows.RolePlatform{Name: roleFact(c, maxRolePlatform)}
		if c.Kind == mappingKind {
			p.Name = roleFact(member(c, "name"), maxRolePlatform)
			p.Versions = roleFactList(member(c, "versions"), maxRolePlatformVersions, maxRolePlatformVersion)
		}
		if p.Name != "" {
			out = append(out, p)
		}
	}
	return out
}

// roleFact is a scalar as one line of at most maxChars characters; "" for anything else, for null and for a longer one.
func roleFact(n *yamlNode, maxChars int) string {
	if n == nil || n.Kind != scalarKind || n.Tag == "!!null" {
		return ""
	}
	s := strings.TrimSpace(storedtext.Clean(n.Value))
	if utf8.RuneCountInString(s) > maxChars || strings.ContainsFunc(s, unicode.IsControl) {
		return ""
	}
	return s
}

// roleFactList is the facts of a sequence, or of a scalar as a list of one, at most maxEntries of them.
func roleFactList(n *yamlNode, maxEntries, maxChars int) []string {
	if n == nil {
		return nil
	}
	nodes := []*yamlNode{n}
	if n.Kind == sequenceKind {
		nodes = n.Content
	}
	var out []string
	for _, c := range nodes {
		if len(out) == maxEntries {
			break
		}
		if s := roleFact(c, maxChars); s != "" {
			out = append(out, s)
		}
	}
	return out
}
