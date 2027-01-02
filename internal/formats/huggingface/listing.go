package huggingface

import (
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"iter"
	"math"
	"net/url"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats/untrusted"
	"github.com/guided-traffic/quader/internal/workmem"
)

// The listing of a commit (R-HF-005, Q-HF-8): the upstream pages the recursive tree of a commit; each page is stored as one metadata
// document of the remote, its variant the cursor of the page (the first page has none), in the form the format writes it as it
// arrives: the entries with type, path, oid, size and lfs alone (every Xet member dropped) and the cursor of the next page, which the
// upstream names in a Link header the engine does not store. The handlers read every page of a commit and serve the merged entries in
// one page while they fit one, else in pages of their own (tree_pages.go).

// The bounds of a listing (R-HF-016).
const (
	MaxListingEntries = 100_000
	MaxListingBytes   = 64 << 20
	MaxListingPages   = 1_000
	// MaxSize is the largest size a listing may declare: 2^53 − 1, the largest integer a JSON number holds exactly.
	MaxSize = 1<<53 - 1
	// maxCursorBytes bounds the cursor of a page, which is the variant of its stored document, and that of a search.
	//
	// From below: a page may end on a path of MaxFilePathBytes, and the Hub's cursor names that path. It is base64 of
	// "<base64 of {"file_name":"<path>","tree_oid":"<40 hex>"}>:<entries so far>": 1,024 bytes of path make 1,094 of JSON, 1,460 of
	// base64, 1,467 with ":100000" (MaxListingEntries) and 1,956 as the cursor.
	//
	// From above: the variant is part of the primary key of remote_cache_entries, and PostgreSQL takes an index row of at most 2,704
	// bytes. The row's header and the repository take 16, the longest path of a listing (a dataset's ID of 193 bytes) 256 with its length,
	// the variant's length and "cursor=" 11: 2,421 are left.
	//
	// What is between the two is for the characters JSON escapes: a path of 1,024 bytes may hold 253 quotation marks. A page that ends
	// on one with more is refused.
	maxCursorBytes = 2400
)

// The types of an entry.
const (
	entryFile      = "file"
	entryDirectory = "directory"
)

// Entry is one entry of a commit's listing as the remote stores and serves it.
type Entry struct {
	Type string `json:"type"`
	OID  string `json:"oid"`
	Size int64  `json:"size"`
	LFS  *LFS   `json:"lfs,omitempty"`
	Path string `json:"path"`
}

// LFS is the LFS pointer of a file: the SHA-256 of its content and its size. huggingface_hub reads pointerSize of every lfs member.
type LFS struct {
	OID         string `json:"oid"`
	Size        int64  `json:"size"`
	PointerSize int64  `json:"pointerSize"`
}

// IsFile reports whether the entry is a file.
func (e Entry) IsFile() bool { return e.Type == entryFile }

// ETag is the identity a client keys its cache by (R-HF-006): the SHA-256 of an LFS file, else the git blob SHA-1.
func (e Entry) ETag() string {
	if e.LFS != nil {
		return e.LFS.OID
	}
	return e.OID
}

// FileSize is the size of the file's content.
func (e Entry) FileSize() int64 {
	if e.LFS != nil {
		return e.LFS.Size
	}
	return e.Size
}

// listingPage is a stored page of a listing: its entries and the cursor of the next page, "" on the last page.
type listingPage struct {
	Next    string  `json:"next,omitempty"`
	Entries []Entry `json:"entries"`
}

// pageVariant is the variant of the stored page a cursor names: "" for the first page.
func pageVariant(cursor string) string {
	if cursor == "" {
		return ""
	}
	return "cursor=" + cursor
}

// cursorOf reads the cursor of a page's variant; ok is false for a variant of another shape.
func cursorOf(variant string) (string, bool) {
	if variant == "" {
		return "", true
	}
	c, ok := strings.CutPrefix(variant, "cursor=")
	return c, ok && validCursor(c)
}

// validCursor is a cursor the format sends upstream: printable ASCII without spaces, at most maxCursorBytes.
func validCursor(c string) bool {
	if c == "" || len(c) > maxCursorBytes {
		return false
	}
	for i := 0; i < len(c); i++ {
		if c[i] <= 0x20 || c[i] >= 0x7f {
			return false
		}
	}
	return true
}

// upstreamEntry is an entry as the upstream writes it; the members the format does not keep are not read.
type upstreamEntry struct {
	Type string       `json:"type"`
	OID  string       `json:"oid"`
	Size json.Number  `json:"size"`
	LFS  *upstreamLFS `json:"lfs"`
	Path string       `json:"path"`
}

type upstreamLFS struct {
	OID         string      `json:"oid"`
	Size        json.Number `json:"size"`
	PointerSize json.Number `json:"pointerSize"`
}

// pageBody turns the body of an upstream tree page into the stored page as the engine spools it: it reads the page whole (at most
// MaxDocumentBytes), keeps the members of R-HF-005 and adds the cursor of the next page from the Link header, which must name the same
// origin and path as the page itself (R-HF-016). A page it cannot read fails the read with a 502, and one whose digests the upstream
// masks with the 403 GatedRepo of the package id, as the refusal of a file does (R-HF-010); the engine stores neither. m is charged for
// both texts until the body is closed.
type pageBody struct {
	id   string
	rc   io.ReadCloser
	link []string
	self *url.URL
	m    *workmem.Meter
	r    io.Reader
}

func (b *pageBody) Read(p []byte) (int, error) {
	if b.r == nil {
		raw, err := io.ReadAll(io.LimitReader(b.rc, MaxDocumentBytes+1))
		if err != nil {
			return 0, err
		}
		if len(raw) > MaxDocumentBytes {
			return 0, upstreamBroken("a page of a listing larger than 16 MiB")
		}
		if err := b.m.Add(int64(len(raw))); err != nil {
			return 0, err
		}
		page, err := convertPage(b.m, raw, b.link, b.self)
		if errors.Is(err, errMasked) {
			return 0, gatedRepo(b.id)
		}
		if err != nil {
			return 0, err
		}
		b.r = bytes.NewReader(page)
	}
	return b.r.Read(p)
}

func (b *pageBody) Close() error {
	b.m.Release()
	return b.rc.Close()
}

// convertPage is the stored page of an upstream tree page, written entry by entry as they are read; m is charged for its text.
func convertPage(m *workmem.Meter, raw []byte, link []string, self *url.URL) ([]byte, error) {
	next, err := nextCursor(link, self)
	if err != nil {
		return nil, err
	}
	const end = "]}"
	out, err := json.Marshal(listingPage{Next: next, Entries: []Entry{}})
	if err != nil {
		return nil, unencoded(err)
	}
	out = bytes.TrimSuffix(out, []byte(end))
	n := 0
	err = walkDoc(raw, func(dec *json.Decoder) error {
		return untrusted.WalkArray(dec, math.MaxInt, func() error {
			if n++; n > maxRemoteEntries {
				return tooManyListed()
			}
			var u upstreamEntry
			if err := decodeNext(dec, &u); err != nil {
				return err
			}
			e, err := u.entry()
			if err != nil {
				return err
			}
			if out, err = appendEntry(m, out, e); err != nil {
				return err
			}
			if len(out) > MaxDocumentBytes {
				return upstreamBroken("a page of a listing larger than 16 MiB")
			}
			return nil
		})
	})
	if err != nil {
		return nil, refusedDoc(err, "a page of a listing", "JSON array of entries")
	}
	return append(out, end...), nil
}

// appendEntry appends e to the open JSON array at the end of out and charges m for its text.
func appendEntry(m *workmem.Meter, out []byte, e Entry) ([]byte, error) {
	b, err := json.Marshal(e)
	if err != nil {
		return out, unencoded(err)
	}
	if err := m.Add(2 * int64(len(b)+1)); err != nil { // the text, and the copy it is moved from while it grows
		return out, err
	}
	if out[len(out)-1] != '[' {
		out = append(out, ',')
	}
	return append(out, b...), nil
}

func unencoded(cause error) error {
	return errs.E(errs.Internal, errs.CodeInternal, "huggingface: a listing does not encode", errs.WithCause(cause))
}

// tooManyListed is the refusal of a listing's entry past its bound.
func tooManyListed() error {
	return tooManyEntries(fmt.Sprintf("a listing of more than %d entries", maxRemoteEntries), maxRemoteEntries)
}

// maskedOID is the lfs.oid of every LFS file in the listing of a gated model or dataset for an account without access, as the Hub answers
// it (2027-01-02): 64 asterisks, beside the real path, git object id and size.
const maskedOID = "****************************************************************"

// errMasked says that the upstream lists a file with maskedOID: the account the remote asks with may not read the package (R-HF-010).
var errMasked = errors.New("huggingface: the upstream masks the digests of a listing")

// entry checks an upstream entry against R-HF-016 and keeps its members of R-HF-005; errMasked for a file whose SHA-256 is masked.
func (u upstreamEntry) entry() (Entry, error) {
	if u.Type == entryFile && u.LFS != nil && u.LFS.OID == maskedOID {
		return Entry{}, errMasked
	}
	e := Entry{Type: u.Type, OID: u.OID, Path: u.Path}
	size, err := sizeOf(u.Size)
	if err != nil {
		return Entry{}, err
	}
	e.Size = size
	if u.LFS != nil {
		lfs := LFS{OID: u.LFS.OID}
		if lfs.Size, err = sizeOf(u.LFS.Size); err != nil {
			return Entry{}, err
		}
		if u.LFS.PointerSize != "" {
			if lfs.PointerSize, err = sizeOf(u.LFS.PointerSize); err != nil {
				return Entry{}, err
			}
		}
		e.LFS = &lfs
	}
	return e, checkEntry(e)
}

// sizeOf reads a size: an integer from 0 to 2^53 − 1; an absent size is 0.
func sizeOf(n json.Number) (int64, error) {
	if n == "" {
		return 0, nil
	}
	v, err := n.Int64()
	if err != nil || v < 0 || v > MaxSize {
		return 0, upstreamBroken("an entry of a listing with the size " + quote(string(n)) + ", which is no size from 0 to 2^53 - 1")
	}
	return v, nil
}

// checkEntry holds an entry to R-HF-016: a known type, a valid path, a git oid of 40 hexadecimal characters and an LFS oid of 64.
func checkEntry(e Entry) error {
	switch {
	case e.Type != entryFile && e.Type != entryDirectory:
		return upstreamBroken("an entry of a listing of the type " + quote(e.Type))
	case !ValidListedPath(e.Path):
		return upstreamBroken("an entry of a listing with the path " + quote(e.Path) + ", which is no path of a file")
	case !hexOf(e.OID, 40):
		return upstreamBroken("an entry of a listing whose oid is no git object id")
	case e.LFS != nil && (e.Type != entryFile || !hexOf(e.LFS.OID, 64)):
		return upstreamBroken("an entry of a listing whose lfs oid is no SHA-256")
	}
	return nil
}

// hexOf reports whether s is n lower-case hexadecimal characters.
func hexOf(s string, n int) bool {
	if len(s) != n {
		return false
	}
	_, err := hex.DecodeString(s)
	return err == nil && strings.ToLower(s) == s
}

// nextCursor reads the cursor of the next page from the Link headers of a page: "" when none names a next page. A next page of another
// origin or path than the page itself is refused (R-HF-016): pages are fetched only from the upstream's origin.
func nextCursor(link []string, self *url.URL) (string, error) {
	target := nextLink(link)
	if target == "" {
		return "", nil
	}
	u, err := url.Parse(target)
	if err != nil {
		return "", upstreamBroken("a Link to the next page of a listing that is no URL")
	}
	if self != nil {
		u = self.ResolveReference(u)
		if u.Scheme != self.Scheme || u.Host != self.Host || u.EscapedPath() != self.EscapedPath() {
			return "", upstreamBroken("a Link to the next page of a listing on another host or path")
		}
	}
	c := u.Query().Get("cursor")
	if !validCursor(c) {
		return "", upstreamBroken("a Link to the next page of a listing without a cursor Quader can send")
	}
	return c, nil
}

// nextLink is the target of the rel="next" link of Link header values, "" when there is none.
func nextLink(values []string) string {
	for _, v := range values {
		for part := range strings.SplitSeq(v, ",") {
			target, params, ok := strings.Cut(strings.TrimSpace(part), ";")
			if !ok || !strings.HasPrefix(target, "<") || !strings.HasSuffix(target, ">") {
				continue
			}
			for p := range strings.SplitSeq(params, ";") {
				k, val, _ := strings.Cut(strings.TrimSpace(p), "=")
				if strings.EqualFold(k, "rel") && strings.EqualFold(strings.Trim(val, `"`), "next") {
					return target[1 : len(target)-1]
				}
			}
		}
	}
	return ""
}

// walkPage reads a stored page, hands keep one entry at a time and returns the cursor of the next page. Every entry is checked again
// (R-HF-016): the engine stores what the format wrote, and a page read back is held to the same rules. held is how many entries of the
// listing the pages before had; the entry past the bound is refused before it is decoded.
func walkPage(doc []byte, held int, keep func(Entry) error) (string, error) {
	const what, shape = "a stored page of a listing", "page Quader wrote"
	if len(doc) > MaxDocumentBytes {
		return "", upstreamBroken("a page of a listing larger than 16 MiB")
	}
	next, listed := "", false
	err := walkDoc(doc, func(dec *json.Decoder) error {
		return walkMembers(dec, func(key string) error {
			switch key {
			case "next":
				return decodeNext(dec, &next)
			case "entries":
				listed = true
				return untrusted.WalkArray(dec, math.MaxInt, func() error {
					if held++; held > maxRemoteEntries {
						return tooManyListed()
					}
					var e Entry
					if err := decodeNext(dec, &e); err != nil {
						return err
					}
					if err := checkEntry(e); err != nil {
						return err
					}
					return keep(e)
				})
			}
			return nil
		})
	})
	switch {
	case err != nil:
		return "", refusedDoc(err, what, shape)
	case !listed:
		return "", upstreamBroken(what + " that is no " + shape)
	case next != "" && !validCursor(next):
		return "", upstreamBroken("a page of a listing whose next cursor Quader cannot send")
	}
	return next, nil
}

// Listing is the merged listing of a commit.
type Listing struct {
	Commit  string
	Entries []Entry
	byPath  map[string]int
	// bytes is what the listing's pages held, its weight in the cache.
	bytes int64
}

// listingBuilder merges the pages of a listing in order and holds the merge to the bounds of R-HF-016.
type listingBuilder struct {
	l       *Listing
	pages   int
	cursors map[string]bool
}

func newListingBuilder(commit string) *listingBuilder {
	return &listingBuilder{l: &Listing{Commit: commit, byPath: map[string]int{}}, cursors: map[string]bool{}}
}

// add merges one stored page, charges m for what it keeps of it, and returns the cursor of the next page, "" after the last.
func (b *listingBuilder) add(m *workmem.Meter, doc []byte) (string, error) {
	b.pages++
	if b.pages > MaxListingPages {
		return "", upstreamBroken(fmt.Sprintf("a listing of more than %d pages", MaxListingPages))
	}
	b.l.bytes += int64(len(doc))
	if b.l.bytes > MaxListingBytes {
		return "", upstreamBroken("a listing larger than 64 MiB")
	}
	next, err := walkPage(doc, len(b.l.Entries), func(e Entry) error {
		if _, dup := b.l.byPath[e.Path]; dup {
			return upstreamBroken("a listing that names the path " + quote(e.Path) + " twice")
		}
		b.l.byPath[e.Path] = len(b.l.Entries)
		b.l.Entries = append(b.l.Entries, e)
		return m.Add(entryCost + int64(len(e.Path)))
	})
	if err != nil {
		return "", err
	}
	if next != "" {
		if b.cursors[next] {
			return "", upstreamBroken("a listing whose pages name one another in a circle")
		}
		b.cursors[next] = true
	}
	return next, nil
}

// Find returns the entry of a path.
func (l *Listing) Find(path string) (Entry, bool) {
	i, ok := l.byPath[path]
	if !ok {
		return Entry{}, false
	}
	return l.Entries[i], true
}

// isDir reports whether a path is a directory of the listing: an entry of the type directory or the parent of an entry.
func (l *Listing) isDir(path string) bool {
	if e, ok := l.Find(path); ok {
		return e.Type == entryDirectory
	}
	prefix := path + "/"
	for _, e := range l.Entries {
		if strings.HasPrefix(e.Path, prefix) {
			return true
		}
	}
	return false
}

// Tree hands keep the entries of the answer of tree/{rev}[/{path}] (R-HF-005): every entry below path with recursive, else its direct
// children with the directories derived from the deeper paths, whose names m is charged for, in the upstream's order; found is false for
// a path that is neither a file nor a directory. A file's path answers its own entry.
func (l *Listing) Tree(m *workmem.Meter, path string, recursive bool, keep func(Entry) error) (found bool, err error) {
	prefix := ""
	if path != "" {
		if e, ok := l.Find(path); ok && e.IsFile() {
			return true, keep(e)
		}
		if !l.isDir(path) {
			return false, nil
		}
		prefix = path + "/"
	}
	seen := map[string]bool{}
	for _, e := range l.Entries {
		rest, ok := strings.CutPrefix(e.Path, prefix)
		if !ok || rest == "" {
			continue
		}
		if !recursive {
			child, _, deeper := strings.Cut(rest, "/")
			if seen[child] {
				continue
			}
			if err := m.Add(childCost); err != nil {
				return true, err
			}
			seen[child] = true
			if deeper {
				e = l.directory(prefix + child)
			}
		}
		if err := keep(e); err != nil {
			return true, err
		}
	}
	return true, nil
}

// directory is the entry of a directory: the listing's, or one derived where it has none.
func (l *Listing) directory(path string) Entry {
	if d, ok := l.Find(path); ok {
		return d
	}
	return Entry{Type: entryDirectory, Path: path}
}

// PathsInfo hands keep the answer of paths-info (R-HF-005): the entries of the paths named, each path once and in their order, a directory
// derived where the listing has no entry of it; a path the listing lacks is left out. m is charged for each path.
func (l *Listing) PathsInfo(m *workmem.Meter, paths []string, keep func(Entry) error) error {
	return l.pathsInfo(m, paths, slices.Values(l.Entries), keep)
}

// pathsInfo is PathsInfo over the listing's entries as the caller reads them.
func (l *Listing) pathsInfo(m *workmem.Meter, paths []string, entries iter.Seq[Entry], keep func(Entry) error) error {
	named, seen := make([]string, 0, len(paths)), make(map[string]bool, len(paths))
	var unlisted []string // the paths without an entry, as the prefix of what would lie below them
	for _, p := range paths {
		if seen[p] {
			continue
		}
		if err := m.Add(childCost + int64(len(p))); err != nil {
			return err
		}
		seen[p] = true
		named = append(named, p)
		if _, ok := l.Find(p); !ok && ValidListedPath(p) {
			unlisted = append(unlisted, p+"/")
		}
	}
	folders := foldersAmong(unlisted, entries)
	for _, p := range named {
		e, ok := l.Find(p)
		if !ok {
			if !folders[p] {
				continue
			}
			e = Entry{Type: entryDirectory, Path: p}
		}
		if err := keep(e); err != nil {
			return err
		}
	}
	return nil
}

// foldersAmong are those of the prefixes, each a path and a slash, that an entry lies below, without the slash: one pass over the entries,
// which ends once every prefix is found. The prefixes are sorted, so those of an entry's path are the last one not after it and the ones
// that enclose that one: an entry costs one search, however many paths are asked and however deep they are.
func foldersAmong(prefixes []string, entries iter.Seq[Entry]) map[string]bool {
	found := make(map[string]bool, len(prefixes))
	if len(prefixes) == 0 {
		return found
	}
	slices.Sort(prefixes)
	encloses := make([]int, len(prefixes)) // the longest prefix that encloses the prefix, -1 for none
	for i, p := range prefixes {
		up := i - 1
		for up >= 0 && !strings.HasPrefix(p, prefixes[up]) {
			up = encloses[up]
		}
		encloses[i] = up
	}
	jumps := jumpsOver(encloses)
	for e := range entries {
		i, _ := slices.BinarySearch(prefixes, e.Path) // never an entry's path itself: a prefix ends in a slash
		i--
		if i < 0 {
			continue
		}
		i, _ = enclosing(prefixes, jumps, i, commonPrefix(prefixes[i], e.Path))
		for ; i >= 0; i = encloses[i] {
			folder := strings.TrimSuffix(prefixes[i], "/")
			if found[folder] {
				break // and so is every folder that encloses it
			}
			found[folder] = true
		}
		if len(found) == len(prefixes) {
			break
		}
	}
	return found
}

// jumpsOver are the jumps over the chains of encloses: jumps[k][i] is the prefix 2^k steps up from the prefix i, -1 past the end of its
// chain. There are as many as the longest chain needs.
func jumpsOver(encloses []int) [][]int {
	jumps := [][]int{encloses}
	for {
		last := jumps[len(jumps)-1]
		next, any := make([]int, len(last)), false
		for i, up := range last {
			next[i] = -1
			if up >= 0 {
				next[i] = last[up]
			}
			any = any || next[i] >= 0
		}
		if !any {
			return jumps
		}
		jumps = append(jumps, next)
	}
}

// enclosing is the longest of the prefix i and those that enclose it that is at most common bytes long, -1 for none, and how many prefixes
// it looked at: one, and one a jump.
func enclosing(prefixes []string, jumps [][]int, i, common int) (at, looks int) {
	if looks++; len(prefixes[i]) <= common {
		return i, looks
	}
	for k := len(jumps) - 1; k >= 0; k-- {
		up := jumps[k][i]
		if up < 0 {
			continue
		}
		if looks++; len(prefixes[up]) > common {
			i = up
		}
	}
	return jumps[0][i], looks
}

// commonPrefix is how many bytes a and b begin with alike.
func commonPrefix(a, b string) int {
	n := 0
	for n < len(a) && n < len(b) && a[n] == b[n] {
		n++
	}
	return n
}

// The listings of commits a replica read lately (Q-HF-18): a commit's listing never changes, so the merged form of its pages is kept in
// the replica's cache that the data port holds (the registered cache huggingface_listings), bounded by what its pages held, and every
// HEAD of a file of the commit is answered from it without reading the pages again. It is also where the fill inspection of a git file
// finds the oid the gate read: BeforeArtifact reads the listing on the replica that then fetches the file, before the fetch.
