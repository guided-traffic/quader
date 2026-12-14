package huggingface

import (
	"net/url"
	"strings"
	"unicode"
)

// The grammars of R-HF-002: a model ID, a revision, a file path, and the canonical paths the remote stores under.

// The bounds of a name, a revision and a file path (R-HF-002, R-HF-016).
const (
	// MaxSegmentBytes bounds each segment of a model ID, the namespace and the name (validate_repo_id of huggingface_hub 2.7.0).
	MaxSegmentBytes = 96
	// MaxIDBytes bounds a model ID, both segments and the slash: the width of the model columns of a local repository.
	MaxIDBytes = 2*MaxSegmentBytes + 1
	// MaxRevisionBytes bounds a revision as the client writes it: a branch or tag name of git's rules is far shorter.
	MaxRevisionBytes = 255
	// MaxFilePathBytes bounds the path of a file of a commit.
	MaxFilePathBytes = 1024
	// CommitLength is the length of a commit: 40 lower-case hexadecimal characters.
	CommitLength = 40
)

// reservedFirst reports whether seg is a first segment the routes take, which no model ID has (R-HF-002).
func reservedFirst(seg string) bool {
	switch seg {
	case "api", "datasets", "spaces":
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

// ValidID reports whether s is a model ID as the client's validate_repo_id takes it (huggingface_hub 2.7.0): one or two segments joined
// by "/", each of 1 to 96 of A-Z a-z 0-9 . _ -, not starting or ending with "." or "-", without "--" or "..", the whole not ending in
// ".git"; the first segment is none of api, datasets and spaces, and the name of a two-segment ID is neither a word of the routes nor a
// commit (Q-HF-17).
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

// ValidFilePath reports whether p is the path of a file of a commit: segments joined by "/", none empty, "." or "..", no control
// character or backslash, at most 1,024 bytes (R-HF-002).
func ValidFilePath(p string) bool {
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

// names is the format's one name rule (R-HF-002): a model ID, compared as written.
type names struct{}

func (names) Normalize(name string) (string, bool) { return name, ValidID(name) }

// The canonical paths (R-HF-002, Q-HF-6).
const (
	dirModels  = "models"
	apiModels  = "api/models"
	whoamiPath = "api/whoami-v2"
)

// FilePath is where a file of a commit is stored: models/{id}/{commit}/{path}.
func FilePath(id, commit, path string) string {
	return dirModels + "/" + id + "/" + commit + "/" + path
}

// ModelInfoPath is the stored model info of the default branch: api/models/{id}, the package document.
func ModelInfoPath(id string) string { return apiModels + "/" + id }

// RevisionInfoPath is the stored model info at a revision: api/models/{id}/revision/{rev}, a revision with "/" escaped into one segment.
func RevisionInfoPath(id, rev string) string {
	return apiModels + "/" + id + "/" + opRevision + "/" + url.PathEscape(rev)
}

// ListingPath is the stored listing of a commit, one page per variant: api/models/{id}/tree/{commit}.
func ListingPath(id, commit string) string {
	return apiModels + "/" + id + "/" + opTree + "/" + commit
}

// RefsPath is the stored refs of a model: api/models/{id}/refs.
func RefsPath(id string) string { return apiModels + "/" + id + "/" + opRefs }

// The kinds of a stored path.
const (
	kindFile = iota + 1
	kindModelInfo
	kindRevisionInfo
	kindListing
	kindRefs
)

// stored is a canonical path of the layout.
type stored struct {
	kind int
	id   string
	// rev is the revision of a model info at a revision, decoded; commit the commit of a file, a listing or a model info at a commit.
	rev, commit string
	// file is the path of a file within its commit.
	file string
}

// parseStored reads a canonical path of the layout; ok is false for every other path.
func parseStored(p string) (stored, bool) {
	if rest, ok := strings.CutPrefix(p, apiModels+"/"); ok {
		return parseAPI(rest)
	}
	rest, ok := strings.CutPrefix(p, dirModels+"/")
	if !ok {
		return stored{}, false
	}
	seg := strings.SplitN(rest, "/", 4)
	switch {
	case len(seg) == 4 && IsCommit(seg[2]) && ValidID(seg[0]+"/"+seg[1]) && ValidFilePath(seg[3]):
		return stored{kind: kindFile, id: seg[0] + "/" + seg[1], commit: seg[2], file: seg[3]}, true
	case len(seg) >= 3 && IsCommit(seg[1]) && ValidID(seg[0]):
		file := strings.Join(seg[2:], "/")
		if ValidFilePath(file) {
			return stored{kind: kindFile, id: seg[0], commit: seg[1], file: file}, true
		}
	}
	return stored{}, false
}

// parseAPI reads the part of a stored document's path after api/models/.
func parseAPI(rest string) (stored, bool) {
	id, op, tail, ok := splitModel(rest)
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

// splitModel cuts "<id>[/<op>[/<tail>]]": the model ID of one or two segments, the word of the route after it, and the rest. A second
// segment that is a word of the routes makes the ID one segment (reservedSecond).
func splitModel(rest string) (id, op, tail string, ok bool) {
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
