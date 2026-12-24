// Package gitstub is the smallest Git server of quader's tests: it speaks Git's smart HTTP transport, protocol version 2, for repositories
// built in memory from a few files (formats/terraform.md R-TF-017, Q-TF-102). It answers the two commands a client of a module's Git
// location sends to <repository>/git-upload-pack:
//
//	command=ls-refs   the refs whose names start with a ref-prefix: HEAD (with symref-target), refs/heads/main and the tags, an annotated
//	                  tag with peeled:<commit>
//	command=fetch     the shallow-info and packfile sections: a pack of the wanted commit (or tag), its tree and its files, each object
//	                  whole (no delta), on side band 1
//
// Nothing else of Git (the capability advertisement, haves, history beyond one commit) is served. The objects are those Git would make of
// the same files, so their ids are Git's; a commit's author and time are fixed, so every run makes the same ids.
package gitstub

import (
	"bufio"
	"bytes"
	"compress/zlib"
	"crypto/sha1" //nolint:gosec // Git names its objects by SHA-1
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strings"
	"sync"
)

// Object is a Git object: its type ("commit", "tree", "blob", "tag") and content; ID is the SHA-1 Git names it by.
type Object struct {
	Type string
	Data []byte
}

// ID is the object's id in hexadecimal.
func (o Object) ID() string { return hex.EncodeToString(o.rawID()) }

func (o Object) rawID() []byte {
	h := sha1.New() //nolint:gosec // Git's object ids
	fmt.Fprintf(h, "%s %d\x00", o.Type, len(o.Data))
	h.Write(o.Data)
	return h.Sum(nil)
}

// File is a file of a commit: its path below the repository's root, its content and whether it is executable; or a symbolic link to Link,
// which Git keeps as a blob of the target.
type File struct {
	Path       string
	Content    string
	Executable bool
	Link       string
}

// Commit builds the objects of a commit of files without a parent: the blobs, the trees and the commit. It returns the commit's id and
// every object by its id.
func Commit(files []File, message string) (string, map[string]Object) {
	objs := map[string]Object{}
	type dir struct {
		files map[string]File
		dirs  map[string]*dir
	}
	root := &dir{files: map[string]File{}, dirs: map[string]*dir{}}
	for _, f := range files {
		d := root
		parts := strings.Split(f.Path, "/")
		for _, p := range parts[:len(parts)-1] {
			if d.dirs[p] == nil {
				d.dirs[p] = &dir{files: map[string]File{}, dirs: map[string]*dir{}}
			}
			d = d.dirs[p]
		}
		d.files[parts[len(parts)-1]] = f
	}
	var tree func(d *dir) []byte
	tree = func(d *dir) []byte {
		type entry struct {
			mode, name string
			id         []byte
			isDir      bool
		}
		var es []entry
		for n, f := range d.files {
			mode, content := "100644", f.Content
			switch {
			case f.Link != "":
				mode, content = "120000", f.Link
			case f.Executable:
				mode = "100755"
			}
			b := Object{Type: "blob", Data: []byte(content)}
			objs[b.ID()] = b
			es = append(es, entry{mode: mode, name: n, id: b.rawID()})
		}
		for n, sub := range d.dirs {
			es = append(es, entry{mode: "40000", name: n, id: tree(sub), isDir: true})
		}
		// Git sorts a tree's entries by name, a directory as if its name ended in "/".
		key := func(e entry) string {
			if e.isDir {
				return e.name + "/"
			}
			return e.name
		}
		sort.Slice(es, func(i, j int) bool { return key(es[i]) < key(es[j]) })
		var buf bytes.Buffer
		for _, e := range es {
			fmt.Fprintf(&buf, "%s %s\x00", e.mode, e.name)
			buf.Write(e.id)
		}
		t := Object{Type: "tree", Data: buf.Bytes()}
		objs[t.ID()] = t
		return t.rawID()
	}
	rootID := hex.EncodeToString(tree(root))
	c := Object{Type: "commit", Data: []byte("tree " + rootID + "\nauthor Test <test@example.com> 1765756800 +0000\n" +
		"committer Test <test@example.com> 1765756800 +0000\n\n" + message + "\n")}
	objs[c.ID()] = c
	return c.ID(), objs
}

// Tag builds an annotated tag object of a commit.
func Tag(name, commit string) Object {
	return Object{Type: "tag", Data: []byte("object " + commit + "\ntype commit\ntag " + name +
		"\ntagger Test <test@example.com> 1765756800 +0000\n\n" + name + "\n")}
}

// Repo is one repository: its refs and objects. Its zero value is empty.
type Repo struct {
	mu   sync.Mutex
	refs map[string]string // full name -> object id
	objs map[string]Object
}

// NewRepo is a repository whose default branch main holds the commit of files, with a lightweight tag for each name of tags.
func NewRepo(files []File, tags ...string) *Repo {
	commit, objs := Commit(files, "the module")
	r := &Repo{refs: map[string]string{"refs/heads/main": commit}, objs: objs}
	for _, t := range tags {
		r.refs["refs/tags/"+t] = commit
	}
	return r
}

// Head is the commit of the default branch.
func (r *Repo) Head() string {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.refs["refs/heads/main"]
}

// AnnotatedTag adds an annotated tag of the default branch's commit.
func (r *Repo) AnnotatedTag(name string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	t := Tag(name, r.refs["refs/heads/main"])
	r.objs[t.ID()] = t
	r.refs["refs/tags/"+name] = t.ID()
}

// AddTag adds a lightweight tag of a commit and the commit's objects (Commit's results), so that one repository holds a tag per
// version.
func (r *Repo) AddTag(name, commit string, objs map[string]Object) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, o := range objs {
		r.objs[id] = o
	}
	r.refs["refs/tags/"+name] = commit
}

// Server serves repositories by their path ("/acme/storage.git") over smart HTTP; it is safe for concurrent use.
type Server struct {
	mu    sync.Mutex
	repos map[string]*Repo
}

// Put serves repo at path, or forgets the repository there when repo is nil.
func (s *Server) Put(path string, repo *Repo) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.repos == nil {
		s.repos = map[string]*Repo{}
	}
	if repo == nil {
		delete(s.repos, path)
		return
	}
	s.repos[path] = repo
}

// ServeHTTP answers POST <repository>/git-upload-pack with protocol version 2; every other request is 404.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	path, ok := strings.CutSuffix(r.URL.Path, "/git-upload-pack")
	s.mu.Lock()
	repo := s.repos[path]
	s.mu.Unlock()
	switch {
	case !ok || repo == nil || r.Method != http.MethodPost:
		http.NotFound(w, r)
		return
	case r.Header.Get("Git-Protocol") != "version=2":
		http.Error(w, "this server speaks protocol version 2 only", http.StatusBadRequest)
		return
	}
	cmd, args, err := readCommand(io.LimitReader(r.Body, 1<<20))
	if err != nil {
		http.Error(w, err.Error(), http.StatusBadRequest)
		return
	}
	w.Header().Set("Content-Type", "application/x-git-upload-pack-result")
	switch cmd {
	case "ls-refs":
		repo.lsRefs(w, args)
	case "fetch":
		repo.fetch(w, args)
	default:
		writePkt(w, "ERR unknown command "+cmd+"\n")
	}
}

// Repo is the repository served at path, nil for none.
func (s *Server) Repo(path string) *Repo {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.repos[path]
}

// Advertise writes the capability advertisement of protocol version 2 that a server sends first over SSH (gitprotocol-v2).
func Advertise(w io.Writer) {
	writePkt(w, "version 2\n")
	writePkt(w, "agent=gitstub\n")
	writePkt(w, "ls-refs\n")
	writePkt(w, "fetch\n")
	_, _ = io.WriteString(w, "0000")
}

// Serve reads one command of protocol version 2 (ls-refs or fetch) from r and writes its answer to w, as ServeHTTP does over HTTP.
func (r *Repo) Serve(w io.Writer, in io.Reader) error {
	cmd, args, err := readCommand(in)
	if err != nil {
		return err
	}
	switch cmd {
	case "ls-refs":
		r.lsRefs(w, args)
	case "fetch":
		r.fetch(w, args)
	default:
		writePkt(w, "ERR unknown command "+cmd+"\n")
	}
	return nil
}

// readCommand reads a request: command=<name>, the capabilities, a delimiter, the arguments, a flush.
func readCommand(r io.Reader) (string, []string, error) {
	br := bufio.NewReader(r)
	var cmd string
	var args []string
	inArgs := false
	for {
		var head [4]byte
		if _, err := io.ReadFull(br, head[:]); err != nil {
			return "", nil, fmt.Errorf("a request that ends with a flush packet: %w", err)
		}
		switch string(head[:]) {
		case "0000":
			return cmd, args, nil
		case "0001":
			inArgs = true
			continue
		}
		var n int
		if _, err := fmt.Sscanf(string(head[:]), "%04x", &n); err != nil || n < 4 {
			return "", nil, fmt.Errorf("a packet length of %q", head)
		}
		line := make([]byte, n-4)
		if _, err := io.ReadFull(br, line); err != nil {
			return "", nil, err
		}
		l := strings.TrimSuffix(string(line), "\n")
		switch {
		case inArgs:
			args = append(args, l)
		case strings.HasPrefix(l, "command="):
			cmd = strings.TrimPrefix(l, "command=")
		}
	}
}

func writePkt(w io.Writer, s string) {
	fmt.Fprintf(w, "%04x%s", len(s)+4, s)
}

func (r *Repo) lsRefs(w io.Writer, args []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var prefixes []string
	peel, symrefs := false, false
	for _, a := range args {
		switch {
		case a == "peel":
			peel = true
		case a == "symrefs":
			symrefs = true
		case strings.HasPrefix(a, "ref-prefix "):
			prefixes = append(prefixes, strings.TrimPrefix(a, "ref-prefix "))
		}
	}
	names := []string{"HEAD"}
	for n := range r.refs {
		names = append(names, n)
	}
	sort.Strings(names)
	for _, n := range names {
		if len(prefixes) > 0 && !hasAnyPrefix(n, prefixes) {
			continue
		}
		if n == "HEAD" {
			line := r.refs["refs/heads/main"] + " HEAD"
			if symrefs {
				line += " symref-target:refs/heads/main"
			}
			writePkt(w, line+"\n")
			continue
		}
		id := r.refs[n]
		line := id + " " + n
		if o := r.objs[id]; peel && o.Type == "tag" {
			line += " peeled:" + strings.TrimPrefix(strings.SplitN(string(o.Data), "\n", 2)[0], "object ")
		}
		writePkt(w, line+"\n")
	}
	_, _ = io.WriteString(w, "0000")
}

func hasAnyPrefix(s string, ps []string) bool {
	for _, p := range ps {
		if strings.HasPrefix(s, p) {
			return true
		}
	}
	return false
}

func (r *Repo) fetch(w io.Writer, args []string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	var wants []string
	for _, a := range args {
		if id, ok := strings.CutPrefix(a, "want "); ok {
			wants = append(wants, id)
		}
	}
	var objs []Object
	seen := map[string]bool{}
	var walk func(id string) bool
	walk = func(id string) bool {
		if seen[id] {
			return true
		}
		o, ok := r.objs[id]
		if !ok {
			return false
		}
		seen[id] = true
		objs = append(objs, o)
		switch o.Type {
		case "tag":
			return walk(strings.TrimPrefix(strings.SplitN(string(o.Data), "\n", 2)[0], "object "))
		case "commit":
			return walk(strings.TrimPrefix(strings.SplitN(string(o.Data), "\n", 2)[0], "tree "))
		case "tree":
			d := o.Data
			for len(d) > 0 {
				nul := bytes.IndexByte(d, 0)
				if !walk(hex.EncodeToString(d[nul+1 : nul+21])) {
					return false
				}
				d = d[nul+21:]
			}
		}
		return true
	}
	for _, want := range wants {
		if !walk(want) {
			writePkt(w, "ERR upload-pack: not our ref "+want+"\n")
			return
		}
	}
	writePkt(w, "packfile\n")
	pack := Pack(objs)
	for len(pack) > 0 {
		n := min(len(pack), 65515)
		writePkt(w, "\x01"+string(pack[:n]))
		pack = pack[n:]
	}
	_, _ = io.WriteString(w, "0000")
}

var packTypes = map[string]byte{"commit": 1, "tree": 2, "blob": 3, "tag": 4}

// Pack is a pack of version 2 of the objects, each whole, with its trailer.
func Pack(objs []Object) []byte {
	var buf bytes.Buffer
	buf.WriteString("PACK")
	_ = binary.Write(&buf, binary.BigEndian, uint32(2))
	_ = binary.Write(&buf, binary.BigEndian, uint32(len(objs))) //nolint:gosec // a test's pack holds a handful of objects
	for _, o := range objs {
		WriteObject(&buf, packTypes[o.Type], o.Data)
	}
	h := sha1.Sum(buf.Bytes()) //nolint:gosec // Git's pack trailer
	buf.Write(h[:])
	return buf.Bytes()
}

// WriteObject writes one object of a pack: its header of type and length, and its data compressed with zlib. A delta's base (its offset
// or id) is the caller's to write between the header and the data: use WriteHeader and WriteData.
func WriteObject(buf *bytes.Buffer, typ byte, data []byte) {
	WriteHeader(buf, typ, len(data))
	WriteData(buf, data)
}

// WriteHeader writes an object's type and length.
func WriteHeader(buf *bytes.Buffer, typ byte, size int) {
	c := typ<<4 | byte(size&0x0f)
	size >>= 4
	for size > 0 {
		buf.WriteByte(c | 0x80)
		c = byte(size & 0x7f)
		size >>= 7
	}
	buf.WriteByte(c)
}

// WriteData writes an object's data compressed with zlib.
func WriteData(buf *bytes.Buffer, data []byte) {
	zw := zlib.NewWriter(buf)
	_, _ = zw.Write(data)
	_ = zw.Close()
}
