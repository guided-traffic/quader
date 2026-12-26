package huggingface

import (
	"net/url"
	"strings"
	"unicode"

	"github.com/guided-traffic/quader/internal/formats"
)

// The grammars of R-HF-002 and R-HF-041: a model or dataset ID, the package name with its repository type, a revision, a file path, and
// the canonical paths the repositories store under.

// The bounds of a name, a revision and a file path (R-HF-002, R-HF-016).
const (
	// MaxSegmentBytes bounds each segment of a model ID, the namespace and the name (validate_repo_id of huggingface_hub 2.7.0).
	MaxSegmentBytes = 96
	// MaxIDBytes bounds a model or dataset ID, both segments and the slash.
	MaxIDBytes = 2*MaxSegmentBytes + 1
	// MaxPackageBytes bounds a package name, a dataset's datasets/{id} the longest: the width of the package columns of a local
	// repository (migration 00318, R-HF-045).
	MaxPackageBytes = len(datasetPrefix) + MaxIDBytes
	// MaxRevisionBytes bounds a revision as the client writes it: a branch or tag name of git's rules is far shorter.
	MaxRevisionBytes = 255
	// MaxFilePathBytes bounds the path of a file of a commit.
	MaxFilePathBytes = 1024
	// CommitLength is the length of a commit: 40 lower-case hexadecimal characters.
	CommitLength = 40
)

// reservedFirst reports whether seg is a first segment the routes or the Hub's other repository types take, which no model ID has
// (R-HF-002): so a dataset's package name, datasets/{id}, is never a model's, and kernels/… and buckets/… read as no model (R-HF-042).
func reservedFirst(seg string) bool {
	switch seg {
	case "api", "datasets", "spaces", "kernels", "buckets":
		return true
	}
	return false
}

// reservedSecond reports whether seg is a word of the routes that follows a one-segment model ID (api/models/gpt2/refs,
// gpt2/resolve/main/x), which no two-segment ID has as its name, so that every request path reads one way (Q-HF-17).
func reservedSecond(seg string) bool {
	switch seg {
	case opResolve, opRevision, opTree, opRefs, opPathsInfo, opXetReadToken, opPreupload, opCommit, opBranch, opTag, opXetWriteToken:
		return true
	}
	return false
}

// The words of the routes.
const (
	opResolve      = "resolve"
	opRevision     = "revision"
	opTree         = "tree"
	opRefs         = "refs"
	opPathsInfo    = "paths-info"
	opXetReadToken = "xet-read-token" //nolint:gosec // the word of a route, not a credential
	// The words of the write routes of the classes local and virtual (R-HF-021).
	opPreupload     = "preupload"
	opCommit        = "commit"
	opBranch        = "branch"
	opTag           = "tag"
	opXetWriteToken = "xet-write-token" //nolint:gosec // the word of a route, not a credential
)

// ValidID reports whether s is a model or dataset ID as the client's validate_repo_id takes it (huggingface_hub 2.7.0, which applies it
// to every repository type): one or two segments joined by "/", each of 1 to 96 of A-Z a-z 0-9 . _ -, not starting or ending with "."
// or "-", without "--" or "..", the whole not ending in ".git"; the first segment is no reserved one (reservedFirst), and the name of a
// two-segment ID is neither a word of the routes nor a commit (Q-HF-17).
func ValidID(s string) bool {
	if strings.HasSuffix(s, gitSuffix) {
		return false
	}
	first, second, two := strings.Cut(s, "/")
	if !validSegment(first) || reservedFirst(first) {
		return false
	}
	if !two {
		return true
	}
	return validSegment(second) && !reservedSecond(second) && !IsCommit(second)
}

// validSegment is one segment of a model ID.
func validSegment(s string) bool {
	if s == "" || len(s) > MaxSegmentBytes {
		return false
	}
	if c := s[0]; c == '.' || c == '-' {
		return false
	}
	if c := s[len(s)-1]; c == '.' || c == '-' {
		return false
	}
	if strings.Contains(s, "--") || strings.Contains(s, "..") {
		return false
	}
	for i := 0; i < len(s); i++ {
		c := s[i]
		switch {
		case c >= 'a' && c <= 'z', c >= 'A' && c <= 'Z', c >= '0' && c <= '9', c == '.', c == '_', c == '-':
		default:
			return false
		}
	}
	return true
}

// IsCommit reports whether s is a commit as the remote stores it: 40 lower-case hexadecimal characters.
func IsCommit(s string) bool {
	if len(s) != CommitLength {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// CommitOf reads a revision as a commit: 40 hexadecimal characters in either case, compared in lower case (R-HF-002).
func CommitOf(rev string) (string, bool) {
	l := strings.ToLower(rev)
	return l, IsCommit(l)
}

// ValidRevision reports whether rev is a revision a client may name: a branch, a tag or a commit, one decoded path parameter that may
// hold "/" (refs/pr/1), without control characters, not "." or "..", at most 255 bytes.
func ValidRevision(rev string) bool {
	if rev == "" || rev == "." || rev == ".." || len(rev) > MaxRevisionBytes {
		return false
	}
	for _, r := range rev {
		if unicode.IsControl(r) || r == '\\' {
			return false
		}
	}
	return true
}

// ValidFilePath reports whether a commit may store a file at p (R-HF-002, Q-HF-184): a path of ValidListedPath that also keeps the rules
// of a request's path, since it comes in a commit's body and every read of the file names it in a URL.
func ValidFilePath(p string) bool { return ValidListedPath(p) && formats.CheckPath(p) == nil }

// ValidListedPath reports whether a commit's listing or a request may name a file p: segments joined by "/", none empty, "." or "..", no
// control character or backslash, at most 1,024 bytes (R-HF-002, R-HF-016). An upstream's listing is held to no more, so that one odd
// name takes no model away (Q-HF-184): the dispatcher refuses the request for such a file, and a background fill does not fetch it.
func ValidListedPath(p string) bool {
	if p == "" || len(p) > MaxFilePathBytes {
		return false
	}
	for _, r := range p {
		if unicode.IsControl(r) || r == '\\' {
			return false
		}
	}
	for seg := range strings.SplitSeq(p, "/") {
		if seg == "" || seg == "." || seg == ".." {
			return false
		}
	}
	return true
}

// names is the format's one name rule (R-HF-002, R-HF-041): a package name, a model's ID or a dataset's datasets/{id}, compared as written.
type names struct{}

func (names) Normalize(name string) (string, bool) { return name, ValidPackage(name) }

// repoType is a repository type of the Hub that the format serves (R-HF-040, Q-HF-137): a model, and a dataset beside it at the same
// repository URL.
type repoType uint8

const (
	typeModel repoType = iota
	typeDataset
)

// repoTypes are the repository types, the model first.
var repoTypes = [...]repoType{typeModel, typeDataset}

// datasetPrefix begins a dataset's package name and every path the Hub writes of it outside its API: datasets/{id} (Q-HF-139).
const datasetPrefix = "datasets/"

// apiDir is where the type's documents stand below the repository URL, as the Hub writes them: api/models, api/datasets.
func (t repoType) apiDir() string {
	if t == typeDataset {
		return apiDatasets
	}
	return apiModels
}

// fileDir is the top folder of the type's stored files: models, datasets.
func (t repoType) fileDir() string {
	if t == typeDataset {
		return dirDatasets
	}
	return dirModels
}

// word is the type as a message names it.
func (t repoType) word() string {
	if t == typeDataset {
		return "dataset"
	}
	return "model"
}

// pkg is the package name of an ID of the type: the model ID itself, datasets/ and the dataset ID.
func (t repoType) pkg(id string) string {
	if t == typeDataset {
		return datasetPrefix + id
	}
	return id
}

// repoName is a package name read with its repository type (R-HF-041): a model's package is its ID, a dataset's datasets/{id}. No model
// ID begins with datasets/ (reservedFirst), so the two types' names never meet, in the package rows, the claims or a pattern.
type repoName struct {
	typ repoType
	id  string
}

// nameOf reads the repository type and the ID of a package name; whether the ID is one is ValidPackage's to say.
func nameOf(pkg string) repoName {
	if id, ok := strings.CutPrefix(pkg, datasetPrefix); ok {
		return repoName{typ: typeDataset, id: id}
	}
	return repoName{typ: typeModel, id: pkg}
}

// ValidPackage reports whether pkg is a package name of the format (R-HF-041): a model ID, or datasets/ and a dataset ID.
func ValidPackage(pkg string) bool { return ValidID(nameOf(pkg).id) }

// named names a package in a message: the model "acme/x", the dataset "acme/x".
func named(pkg string) string {
	n := nameOf(pkg)
	return "the " + n.typ.word() + " " + quote(n.id)
}

// The canonical paths (R-HF-002, R-HF-041, Q-HF-6).
const (
	dirModels   = "models"
	dirDatasets = "datasets"
	dirNames    = "names"
	apiModels   = "api/models"
	apiDatasets = "api/datasets"
	whoamiPath  = "api/whoami-v2"
)

// packageDir is the folder of a package's stored files: models/{id} of a model, datasets/{id} of a dataset.
func packageDir(pkg string) string {
	n := nameOf(pkg)
	return n.typ.fileDir() + "/" + n.id
}

// FilePath is where a file of a commit of a package is stored: models/{id}/{commit}/{path} of a model, datasets/{id}/{commit}/{path} of a
// dataset.
func FilePath(pkg, commit, path string) string {
	return packageDir(pkg) + "/" + commit + "/" + path
}

// InfoPath is the stored info of a package's default branch: api/models/{id} or api/datasets/{id}, the package document.
func InfoPath(pkg string) string {
	n := nameOf(pkg)
	return n.typ.apiDir() + "/" + n.id
}

// RevisionInfoPath is the stored info of a package at a revision: {InfoPath}/revision/{rev}, a revision with "/" escaped into one
// segment.
func RevisionInfoPath(pkg, rev string) string {
	return InfoPath(pkg) + "/" + opRevision + "/" + url.PathEscape(rev)
}

// ListingPath is the stored listing of a commit, one page per variant: {InfoPath}/tree/{commit}.
func ListingPath(pkg, commit string) string {
	return InfoPath(pkg) + "/" + opTree + "/" + commit
}

// RefsPath is the stored refs of a package: {InfoPath}/refs.
func RefsPath(pkg string) string { return InfoPath(pkg) + "/" + opRefs }

// NamePath is the stored name of a package the upstream has under another one: names/models/{id} or names/datasets/{id}, a folder no route
// of the Hub's API and no file has, its body the current ID (R-HF-002).
func NamePath(pkg string) string { return dirNames + "/" + packageDir(pkg) }

// The kinds of a stored path.
const (
	kindFile = iota + 1
	kindModelInfo
	kindRevisionInfo
	kindListing
	kindRefs
	kindName
)

// stored is a canonical path of the layout.
type stored struct {
	kind int
	// id is the package name: a model's ID, a dataset's datasets/{id}.
	id string
	// rev is the revision of a model info at a revision, decoded; commit the commit of a file, a listing or a model info at a commit.
	rev, commit string
	// file is the path of a file within its commit.
	file string
}

// parseStored reads a canonical path of the layout, a model's or a dataset's; ok is false for every other path.
func parseStored(p string) (stored, bool) {
	name, isName := strings.CutPrefix(p, dirNames+"/")
	for _, t := range repoTypes {
		if id, ok := strings.CutPrefix(name, t.fileDir()+"/"); isName && ok {
			return stored{kind: kindName, id: t.pkg(id)}, ValidID(id)
		}
		if rest, ok := strings.CutPrefix(p, t.apiDir()+"/"); ok {
			s, ok := parseAPI(rest)
			s.id = t.pkg(s.id)
			return s, ok
		}
		if rest, ok := strings.CutPrefix(p, t.fileDir()+"/"); ok {
			s, ok := parseFile(rest)
			s.id = t.pkg(s.id)
			return s, ok
		}
	}
	return stored{}, false
}

// parseFile reads the part of a stored file's path after models/ or datasets/: {id}/{commit}/{path}.
func parseFile(rest string) (stored, bool) {
	seg := strings.SplitN(rest, "/", 4)
	switch {
	case len(seg) == 4 && IsCommit(seg[2]) && ValidID(seg[0]+"/"+seg[1]) && ValidListedPath(seg[3]):
		return stored{kind: kindFile, id: seg[0] + "/" + seg[1], commit: seg[2], file: seg[3]}, true
	case len(seg) >= 3 && IsCommit(seg[1]) && ValidID(seg[0]):
		file := strings.Join(seg[2:], "/")
		if ValidListedPath(file) {
			return stored{kind: kindFile, id: seg[0], commit: seg[1], file: file}, true
		}
	}
	return stored{}, false
}

// parseAPI reads the part of a stored document's path after api/models/ or api/datasets/.
func parseAPI(rest string) (stored, bool) {
	id, op, tail, ok := splitID(rest)
	if !ok {
		return stored{}, false
	}
	switch {
	case op == "" && tail == "":
		return stored{kind: kindModelInfo, id: id}, true
	case op == opRefs && tail == "":
		return stored{kind: kindRefs, id: id}, true
	case op == opTree && IsCommit(tail):
		return stored{kind: kindListing, id: id, commit: tail}, true
	case op == opRevision && tail != "" && !strings.Contains(tail, "/"):
		rev, err := url.PathUnescape(tail)
		if err != nil || !ValidRevision(rev) {
			return stored{}, false
		}
		s := stored{kind: kindRevisionInfo, id: id, rev: rev}
		if IsCommit(rev) {
			s.commit = rev
		}
		return s, true
	}
	return stored{}, false
}

// splitID cuts "<id>[/<op>[/<tail>]]": the model or dataset ID of one or two segments, the word of the route after it, and the rest. A
// second segment that is a word of the routes makes the ID one segment (reservedSecond).
func splitID(rest string) (id, op, tail string, ok bool) {
	seg := strings.SplitN(rest, "/", 3)
	switch {
	case len(seg) == 1:
		return seg[0], "", "", ValidID(seg[0])
	case reservedSecond(seg[1]):
		tail := ""
		if len(seg) == 3 {
			tail = seg[2]
		}
		return seg[0], seg[1], tail, ValidID(seg[0])
	}
	id = seg[0] + "/" + seg[1]
	if !ValidID(id) {
		return "", "", "", false
	}
	if len(seg) == 2 {
		return id, "", "", true
	}
	op, tail, _ = strings.Cut(seg[2], "/")
	return id, op, tail, reservedSecond(op)
}
