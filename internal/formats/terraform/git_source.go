package terraform

import (
	"bufio"
	"bytes"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"strconv"
	"strings"
)

// A remote fetches a module whose location is a Git repository over HTTPS itself (R-TF-017, Q-TF-102): it speaks the smart HTTP
// transport of Git, protocol version 2, which GitHub, GitLab and Bitbucket answer to a POST of git-upload-pack without the capability
// advertisement first (verified on 2026-12-15, one request each). Two requests, each through the remote's upstream client (its egress
// rules, trust store and credential policy):
//
//	POST <repository>/git-upload-pack   command=ls-refs, peel, symrefs, ref-prefix of the location's ref  ──▶  the refs document
//	POST <repository>/git-upload-pack   command=fetch, deepen 1, want <the commit>, done                  ──▶  a pack of that commit
//
// The pack is read in memory within the bounds of gitBounds, every object named by the SHA-1 of its content, so the tree that is stored
// is the one the commit's id names; it is written as a gzip-compressed tar archive of the commit's tree (git_pack.go). Nothing of Git
// is run as a program and no dependency speaks it: the protocol is small and every byte of it is untrusted input.

// The pkt-line framing of the Git protocol: a four-digit hexadecimal length that counts itself, or one of the special packets.
const (
	pktFlush       = "0000"
	pktDelim       = "0001"
	pktResponseEnd = "0002"
	maxPktLen      = 65520
)

// pktLine is one packet of a Git answer: its payload, or the special packet it is (special != "").
type pktLine struct {
	payload []byte
	special string
}

// readPkt reads one packet.
func readPkt(r io.Reader) (pktLine, error) {
	var head [4]byte
	if _, err := io.ReadFull(r, head[:]); err != nil {
		if errors.Is(err, io.EOF) {
			return pktLine{}, gitBroken("the answer ends before its last packet")
		}
		return pktLine{}, err
	}
	switch s := string(head[:]); s {
	case pktFlush, pktDelim, pktResponseEnd:
		return pktLine{special: s}, nil
	}
	n, err := strconv.ParseUint(string(head[:]), 16, 16)
	if err != nil || n < 4 || n > maxPktLen {
		return pktLine{}, gitBroken("a packet length of " + strconv.Quote(string(head[:])))
	}
	buf := make([]byte, n-4)
	if _, err := io.ReadFull(r, buf); err != nil {
		return pktLine{}, gitBroken("a packet shorter than its length")
	}
	if bytes.HasPrefix(buf, []byte("ERR ")) {
		return pktLine{}, gitRefused(string(bytes.TrimSpace(buf[4:])))
	}
	return pktLine{payload: buf}, nil
}

// writePkt appends one data packet of s.
func writePkt(b *bytes.Buffer, s string) {
	fmt.Fprintf(b, "%04x%s", len(s)+4, s)
}

// gitError is a Git server's answer Quader cannot use; gitFailure turns it into the archive's 502 naming the rule.
type gitError struct {
	detail string
	server bool
	// rule says that the commit is one Quader does not store, not an answer that breaks the protocol.
	rule bool
}

func (e *gitError) Error() string { return e.detail }

// gitBroken is an answer that is not the protocol.
func gitBroken(what string) error {
	return &gitError{detail: "The Git server's answer is not one of Git's smart HTTP protocol version 2: " + what + "."}
}

// gitRefused is an error the Git server reported itself.
func gitRefused(msg string) error {
	if len(msg) > 200 {
		msg = msg[:200] + "..."
	}
	return &gitError{detail: "The Git server refused the request: " + strings.ToValidUTF8(msg, "?"), server: true}
}

// oidLen is the length of a SHA-1 object id in hexadecimal; a repository of SHA-256 ids (64 digits) is refused.
const oidLen = 40

// validOID is an object id of SHA-1 in lower-case hexadecimal.
func validOID(s string) bool {
	if len(s) != oidLen {
		return false
	}
	for i := 0; i < len(s); i++ {
		if c := s[i]; (c < '0' || c > '9') && (c < 'a' || c > 'f') {
			return false
		}
	}
	return true
}

// gitRef is one ref of a ls-refs answer: its name, the object it names and, for an annotated tag, the commit it peels to.
type gitRef struct {
	Name   string `json:"name"`
	OID    string `json:"oid"`
	Peeled string `json:"peeled,omitempty"`
}

// refsDocument is the stored answer of ls-refs: the refs the location's ref may name.
type refsDocument struct {
	Refs []gitRef `json:"refs"`
}

// maxRefs bounds a ls-refs answer: the refs whose names start as the location's ref does.
const maxRefs = 10_000

// lsRefsRequest is the body of the ls-refs request for ref: HEAD for none, else the tags and branches whose name starts with it, peeled.
func lsRefsRequest(ref string) []byte {
	var b bytes.Buffer
	writePkt(&b, "command=ls-refs\n")
	b.WriteString(pktDelim)
	writePkt(&b, "peel\n")
	writePkt(&b, "symrefs\n")
	for _, p := range refCandidates(ref) {
		writePkt(&b, "ref-prefix "+p+"\n")
	}
	b.WriteString(pktFlush)
	return b.Bytes()
}

// refCandidates are the full names a location's ref may name, in the order go-getter's checkout resolves them in a fresh clone
// (resolveCheckoutRef of go-getter v1.8.6 to v1.8.10: the ref by git rev-parse, which takes refs/tags/<ref> before the only local
// branch, then refs/remotes/origin/<ref>): a tag before a branch. "" names the default branch, HEAD.
func refCandidates(ref string) []string {
	switch {
	case ref == "":
		return []string{"HEAD"}
	case strings.HasPrefix(ref, "refs/tags/"):
		return []string{ref}
	}
	return []string{"refs/tags/" + ref, "refs/heads/" + ref}
}

// parseLsRefs reads the ls-refs answer: one packet per ref, "<oid> <name>[ symref-target:<t>][ peeled:<oid>]", then a flush.
func parseLsRefs(r io.Reader) (refsDocument, error) {
	br := bufio.NewReader(r)
	doc := refsDocument{Refs: []gitRef{}}
	for {
		p, err := readPkt(br)
		if err != nil {
			return refsDocument{}, err
		}
		if p.special == pktFlush {
			return doc, nil
		}
		if p.special != "" {
			return refsDocument{}, gitBroken("a special packet inside the ref list")
		}
		if len(doc.Refs) == maxRefs {
			return refsDocument{}, gitBroken("a ref list of at most 10,000 refs")
		}
		f := strings.Fields(strings.TrimSuffix(string(p.payload), "\n"))
		if len(f) < 2 || !validOID(f[0]) {
			return refsDocument{}, gitBroken("a ref line of an object id of SHA-1 and a name")
		}
		ref := gitRef{Name: f[1], OID: f[0]}
		for _, attr := range f[2:] {
			if v, ok := strings.CutPrefix(attr, "peeled:"); ok {
				if !validOID(v) {
					return refsDocument{}, gitBroken("a peeled object id of SHA-1")
				}
				ref.Peeled = v
			}
		}
		doc.Refs = append(doc.Refs, ref)
	}
}

// acceptRefs turns a ls-refs answer into the stored refs document as it arrives.
func acceptRefs(resp io.ReadCloser) ([]byte, error) {
	defer func() { _ = resp.Close() }()
	doc, err := parseLsRefs(io.LimitReader(resp, maxUpstreamDocument))
	if err != nil {
		return nil, err
	}
	return json.Marshal(doc)
}

// parseRefsDocument reads a stored refs document.
func parseRefsDocument(b []byte) (refsDocument, error) {
	var d refsDocument
	if len(b) > maxUpstreamDocument || json.Unmarshal(b, &d) != nil || d.Refs == nil {
		return refsDocument{}, upstreamBroken(`a Git repository's refs ({"refs":[…]})`)
	}
	for _, r := range d.Refs {
		if !validOID(r.OID) || (r.Peeled != "" && !validOID(r.Peeled)) {
			return refsDocument{}, upstreamBroken("a Git ref that names an object id of SHA-1")
		}
	}
	return d, nil
}

// resolveRef is the commit a location's ref names: a full object id as it is, else the first of refCandidates the refs name, peeled.
// ok is false for a ref that names nothing.
func resolveRef(d refsDocument, ref string) (oid, name string, ok bool) {
	if validOID(strings.ToLower(ref)) {
		return strings.ToLower(ref), "", true
	}
	for _, want := range refCandidates(ref) {
		for _, r := range d.Refs {
			if r.Name != want {
				continue
			}
			if r.Peeled != "" {
				return r.Peeled, r.Name, true
			}
			return r.OID, r.Name, true
		}
	}
	return "", "", false
}

// fetchRequest is the body of the fetch of one commit without its history: deepen 1, no progress, deltas against offsets, done.
func fetchRequest(oid string) []byte {
	var b bytes.Buffer
	writePkt(&b, "command=fetch\n")
	b.WriteString(pktDelim)
	writePkt(&b, "no-progress\n")
	writePkt(&b, "ofs-delta\n")
	writePkt(&b, "deepen 1\n")
	writePkt(&b, "want "+oid+"\n")
	writePkt(&b, "done\n")
	b.WriteString(pktFlush)
	return b.Bytes()
}

// wantOf reads the object id a fetch request asks for: the request's body, read again.
func wantOf(body []byte) (string, bool) {
	r := bytes.NewReader(body)
	for {
		p, err := readPkt(r)
		if err != nil || p.special == pktFlush {
			return "", false
		}
		if w, ok := strings.CutPrefix(strings.TrimSuffix(string(p.payload), "\n"), "want "); ok && validOID(w) {
			return w, true
		}
	}
}

// packOf returns the pack of a fetch answer: the bytes of side band 1 of its section "packfile". The sections before it (shallow-info,
// acknowledgments) are read over; a message of band 3 is the server's refusal, band 2 its progress, which is dropped.
func packOf(r io.Reader) (io.Reader, error) {
	br := bufio.NewReader(r)
	for {
		p, err := readPkt(br)
		if err != nil {
			return nil, err
		}
		switch {
		case p.special == pktDelim:
			continue
		case p.special != "":
			return nil, gitBroken("a fetch answer that holds a pack")
		}
		section := strings.TrimSuffix(string(p.payload), "\n")
		if section == "packfile" {
			return &sideBand{r: br}, nil
		}
		// Another section: its lines up to the next delimiter are not needed.
		for {
			q, err := readPkt(br)
			if err != nil {
				return nil, err
			}
			if q.special == pktDelim {
				break
			}
			if q.special != "" {
				return nil, gitBroken("a fetch answer whose section " + strconv.Quote(section) + " is followed by a pack")
			}
		}
	}
}

// sideBand is the reader of band 1 of a multiplexed pack.
type sideBand struct {
	r    io.Reader
	buf  []byte
	done bool
}

func (s *sideBand) Read(p []byte) (int, error) {
	for len(s.buf) == 0 {
		if s.done {
			return 0, io.EOF
		}
		q, err := readPkt(s.r)
		if err != nil {
			return 0, err
		}
		if q.special != "" {
			s.done = true
			continue
		}
		if len(q.payload) == 0 {
			return 0, gitBroken("an empty side-band packet")
		}
		switch q.payload[0] {
		case 1:
			s.buf = q.payload[1:]
		case 2:
		case 3:
			return 0, gitRefused(string(q.payload[1:]))
		default:
			return 0, gitBroken("a side band of 1, 2 or 3")
		}
	}
	n := copy(p, s.buf)
	s.buf = s.buf[n:]
	return n, nil
}

// hexOID is the hexadecimal form of a binary object id.
func hexOID(b []byte) string { return hex.EncodeToString(b) }
