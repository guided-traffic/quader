package hfstub

import (
	"bytes"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"net/url"
	"path"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// The kinds a request is counted as (stubkit.Entry.Kind).
const (
	KindModelInfo    = "model-info"
	KindTree         = "tree"
	KindPathsInfo    = "paths-info"
	KindRefs         = "refs"
	KindXetToken     = "xet-read-token" //nolint:gosec // the name of a route, not a credential
	KindWhoami       = "whoami"
	KindResolve      = "resolve"
	KindResolveCache = "resolve-cache"
	KindCDN          = "cdn"
	KindOther        = "other"
)

// The answers the Hub gave on 2026-12-11 and 2027-01-02 to a request it refuses ([V-live]; Q-HF-33).
const (
	// MsgLogin is the 401 of an anonymous request for an unknown or private model, and of whoami-v2 without a token: no X-Error-Code.
	MsgLogin = "Invalid username or password."
	// MsgBadToken is the 401 of a credential the Hub does not know; huggingface_hub tells it from MsgLogin by this text.
	MsgBadToken = "Invalid credentials in Authorization header" //nolint:gosec // the Hub's error message, not a credential
	// MsgRepoNotFound is the 404 RepoNotFound of an unknown model or dataset to a known account.
	MsgRepoNotFound = "Repository not found"
	// MsgEntryNotFound is the 404 EntryNotFound of resolve for a path the commit lacks.
	MsgEntryNotFound = "Entry not found"
	// MsgInvalidLimit is the 400 of a tree's limit above the largest page; X-Error-Message writes its first character as "*".
	MsgInvalidLimit = "✖ Invalid limit for index tree pagination"
)

// casURL is the Xet CAS the stub's Xet signals name: a host that never resolves, so a client that followed a signal fails at once.
const casURL = "https://cas.hfstub.invalid"

const controlPrefix = "/-/stub/"

// route is what a request names, parsed once.
type route struct {
	kind   string
	class  string // the throttle's class
	bucket string // the rate limit's bucket; empty: the answer carries no RateLimit
	api    bool   // errors as JSON ({"error"}); else as text, as resolve answers them
	model  string // the package name: a model's ID, datasets/ and a dataset's ID
	rev    string
	path   string
	seg    []string // the CDN's path segments
	// legacy marks a file asked of a model by its former name of one segment, which resolve answers itself.
	legacy bool
}

// caller is who a request is to the Hub.
type caller int

const (
	anonymous caller = iota
	account
	invalidCredential
)

func (c caller) String() string { return [...]string{"anonymous", "account", "invalid"}[c] }

// ServeHTTP implements http.Handler.
func (s *Server) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	if strings.HasPrefix(r.URL.Path, controlPrefix) {
		s.serveControl(w, r)
		return
	}
	rt := s.route(r)
	cw, done := s.counter.Record(w, r, rt.kind)
	defer done()
	defer s.fl.Enter()()
	s.cfg.Logger.Info("request", "method", r.Method, "host", r.Host, "path", r.URL.EscapedPath(), "query", r.URL.RawQuery, "kind", rt.kind)
	if s.throttle.Gate(cw, r, rt.class, s.cfg.Now(), nil, func(w http.ResponseWriter, status int, t stubkit.Throttle) { s.writeThrottled(w, rt, status, t) }) {
		return
	}
	if s.Mode().Down {
		writeError(cw, rt.api, http.StatusServiceUnavailable, "", "the test upstream is down", "")
		return
	}
	who := s.caller(r)
	if rt.kind != KindCDN {
		s.rateHeaders(cw, rt.bucket, who)
	}
	allowed := []string{http.MethodGet, http.MethodHead}
	if rt.kind == KindPathsInfo {
		allowed = []string{http.MethodPost}
	}
	if !slices.Contains(allowed, r.Method) {
		cw.Header().Set("Allow", strings.Join(allowed, ", "))
		writeError(cw, rt.api, http.StatusMethodNotAllowed, "", "the test upstream serves reads only", "")
		return
	}
	if to := s.movedTo(rt.model); to != "" && rt.kind != KindResolveCache && who != invalidCredential {
		if rt.kind != KindResolve || strings.Contains(rt.model, "/") {
			if m, _ := s.lookup(to, rt.rev); m == nil || !s.refuseGated(cw, rt, m, who) {
				serveMoved(cw, r, rt.model, to)
			}
			return
		}
		rt.model, rt.legacy = to, true
	}
	switch rt.kind {
	case KindModelInfo:
		s.serveInfo(cw, r, rt, who)
	case KindTree:
		s.serveTree(cw, r, rt, who)
	case KindPathsInfo:
		s.servePathsInfo(cw, r, rt, who)
	case KindRefs:
		s.serveRefs(cw, r, rt, who)
	case KindXetToken:
		s.serveXetToken(cw, rt, who)
	case KindWhoami:
		s.serveWhoami(cw, who)
	case KindResolve:
		s.serveResolve(cw, r, rt, who)
	case KindResolveCache:
		s.serveResolveCache(cw, r, rt, who)
	case KindCDN:
		s.serveCDN(cw, r, rt)
	default:
		writeError(cw, true, http.StatusNotFound, "", "Not Found", "")
	}
}

// route parses the request's path. Every segment is unescaped once, so a revision keeps an encoded "/" (refs%2Fpr%2F1,
// refs%2Fconvert%2Fparquet) and a tree path quoted as one segment (a%2Fb) is the path a/b. A dataset's paths are a model's with the
// type's folder: api/datasets/…, datasets/<id>/resolve/…, api/resolve-cache/datasets/….
func (s *Server) route(r *http.Request) route {
	if stubkit.HostName(r.Host) == s.cfg.CDNHost {
		return route{kind: KindCDN, class: ClassCDN, seg: strings.Split(strings.Trim(r.URL.Path, "/"), "/")}
	}
	raw := strings.Split(strings.TrimPrefix(r.URL.EscapedPath(), "/"), "/")
	seg := make([]string, len(raw))
	for i, p := range raw {
		u, err := url.PathUnescape(p)
		if err != nil {
			return route{kind: KindOther, class: ClassAPI, api: true}
		}
		seg[i] = u
	}
	rest := func(from int) string { return strings.Join(seg[from:], "/") }
	switch {
	case len(seg) >= 3 && seg[0] == "api" && typeFolder(seg[1]):
		id, tail := cutID(seg[2:])
		return apiRoute(seg[1], id, tail)
	case len(seg) >= 7 && seg[0] == "api" && seg[1] == "resolve-cache" && typeFolder(seg[2]):
		return route{kind: KindResolveCache, class: ClassResolvers, model: packageOf(seg[2], seg[3]+"/"+seg[4]), rev: seg[5], path: rest(6)}
	case seg[0] != "api":
		prefix, of := "", seg
		if seg[0] == "datasets" {
			prefix, of = datasetPrefix, seg[1:]
		}
		if id, tail := cutID(of); len(tail) >= 3 && tail[0] == "resolve" {
			return route{kind: KindResolve, class: ClassResolvers, bucket: ClassResolvers, model: prefix + id, rev: tail[1], path: strings.Join(tail[2:], "/")}
		}
	}
	api := route{class: ClassAPI, bucket: ClassAPI, api: true, kind: KindOther}
	if len(seg) == 2 && seg[0] == "api" && seg[1] == "whoami-v2" {
		api.kind = KindWhoami
	}
	return api
}

// cutID cuts the ID off the segments of a path that begins with one: a name of one segment where a word of the routes follows it or
// nothing does, else <org>/<name>.
func cutID(seg []string) (id string, tail []string) {
	switch {
	case len(seg) == 0:
		return "", nil
	case len(seg) == 1 || slices.Contains([]string{"resolve", "revision", "tree", "paths-info", "refs", "xet-read-token"}, seg[1]):
		return seg[0], seg[1:]
	}
	return seg[0] + "/" + seg[1], seg[2:]
}

// serveMoved answers a request by a former name as the Hub does: 307 to the same path and query under the current one. Two requests by a
// former name do not come here: one a gated repository refuses (refuseGated), and a file of a model whose former name has one segment,
// which resolve serves in place, with nothing that tells of the move but the Xet links of an LFS file.
func serveMoved(w http.ResponseWriter, r *http.Request, former, current string) {
	loc := strings.Replace(r.URL.EscapedPath(), "/"+former, "/"+current, 1)
	if r.URL.RawQuery != "" {
		loc += "?" + r.URL.RawQuery
	}
	h := w.Header()
	h.Set("Location", loc)
	h.Set("Vary", "Origin, Accept")
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusTemporaryRedirect)
	if r.Method != http.MethodHead {
		_, _ = fmt.Fprintf(w, "Temporary Redirect. Redirecting to %s", loc) //nolint:gosec // text/plain, a path of the stub's own names
	}
}

// typeFolder reports whether seg is the folder of a repository type below api/: models or datasets.
func typeFolder(seg string) bool { return seg == "models" || seg == "datasets" }

// packageOf is the package name of an ID below the type's folder.
func packageOf(folder, id string) string {
	if folder == "datasets" {
		return datasetPrefix + id
	}
	return id
}

// apiRoute parses the rest of api/<folder>/<id>/…: the info, a revision's info, the tree, paths-info, the refs or the Xet token.
func apiRoute(folder, id string, tail []string) route {
	api := route{class: ClassAPI, bucket: ClassAPI, api: true, kind: KindOther, model: packageOf(folder, id)}
	switch {
	case len(tail) == 0:
		api.kind, api.rev = KindModelInfo, DefaultBranch
	case len(tail) == 2 && tail[0] == "revision":
		api.kind, api.rev = KindModelInfo, tail[1]
	case len(tail) >= 2 && tail[0] == "tree":
		api.kind, api.rev, api.path = KindTree, tail[1], strings.Join(tail[2:], "/")
	case len(tail) == 2 && tail[0] == "paths-info":
		api.kind, api.rev = KindPathsInfo, tail[1]
	case len(tail) == 1 && tail[0] == "refs":
		api.kind = KindRefs
	case len(tail) == 2 && tail[0] == "xet-read-token":
		api.kind, api.rev = KindXetToken, tail[1]
	}
	return api
}

func (s *Server) caller(r *http.Request) caller {
	h := r.Header.Get("Authorization")
	switch {
	case h == "":
		return anonymous
	case subtle.ConstantTimeCompare([]byte(h), []byte("Bearer "+s.cfg.Token)) == 1:
		return account
	}
	return invalidCredential
}

// quotas are the Hub's requests per five minutes by bucket, for an anonymous caller and a free account (huggingface.co/docs/hub/rate-limits).
var quotas = map[string][2]int{ClassAPI: {500, 1000}, ClassResolvers: {3000, 5000}}

const rateWindow = 5 * time.Minute

// rateHeaders writes the RateLimit fields the Hub sends with every answer: the requests left in the bucket's window and the seconds
// until it ends. The stub counts but never refuses by itself; the throttle refuses.
func (s *Server) rateHeaders(w http.ResponseWriter, bucket string, who caller) {
	if bucket == "" {
		return
	}
	q := quotas[bucket][0]
	if who == account {
		q = quotas[bucket][1]
	}
	now := s.cfg.Now()
	s.mu.Lock()
	if now.Sub(s.window) >= rateWindow {
		s.window, s.used = now, map[string]int{}
	}
	key := bucket + "/" + who.String()
	s.used[key]++
	left, end := max(q-s.used[key], 0), s.window.Add(rateWindow)
	s.mu.Unlock()
	w.Header().Set("RateLimit", fmt.Sprintf(`%q;r=%d;t=%d`, bucket, left, int(end.Sub(now).Seconds()+0.999)))
	w.Header().Set("RateLimit-Policy", fmt.Sprintf(`"fixed window";%q;q=%d;w=%d`, bucket, q, int(rateWindow.Seconds())))
}

// writeError answers in the Hub's shape: X-Error-Message always, X-Error-Code and X-Repo-Commit where given; an API route's body is
// {"error": msg} as JSON, resolve's the message as text.
func writeError(w http.ResponseWriter, api bool, status int, code, msg, commit string) {
	h := w.Header()
	h.Set("X-Error-Message", strings.ReplaceAll(msg, "✖", "*"))
	if code != "" {
		h.Set("X-Error-Code", code)
	}
	if commit != "" {
		h.Set("X-Repo-Commit", commit)
	}
	if api {
		body, _ := json.Marshal(map[string]string{"error": msg})
		h.Set("Content-Type", "application/json; charset=utf-8")
		w.WriteHeader(status)
		_, _ = w.Write(body)
		return
	}
	h.Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(status)
	_, _ = w.Write([]byte(msg)) //nolint:gosec // text/plain, and the message is the stub's own text
}

func challenge(w http.ResponseWriter) {
	w.Header().Set("WWW-Authenticate", `Bearer realm="Authentication required", charset="UTF-8"`)
}

// writeThrottled is the answer of a throttled request: in ThrottleRateLimit the Hub's RateLimit with r=0 and the throttle's wait as t.
func (s *Server) writeThrottled(w http.ResponseWriter, rt route, status int, t stubkit.Throttle) {
	if t.Mode == ThrottleRateLimit {
		bucket := cmpOr(rt.bucket, rt.class)
		w.Header().Set("RateLimit", fmt.Sprintf(`%q;r=0;t=%d`, bucket, t.RetryAfterSeconds))
		if q, ok := quotas[bucket]; ok {
			w.Header().Set("RateLimit-Policy", fmt.Sprintf(`"fixed window";%q;q=%d;w=%d`, bucket, q[0], int(rateWindow.Seconds())))
		}
	}
	writeError(w, rt.api, status, "", fmt.Sprintf("Too Many Requests: retry after %d seconds", t.RetryAfterSeconds), "")
}

func cmpOr(a, b string) string {
	if a != "" {
		return a
	}
	return b
}

// refuseGated writes the refusal of a gated repository to a caller that has not accepted its conditions and reports whether it did: on
// the routes of its files, its Xet token and its refs, whether the file exists or not; the infos, the tree and the card answer anyone.
func (s *Server) refuseGated(w http.ResponseWriter, rt route, m *model, who caller) bool {
	switch rt.kind {
	case KindResolve, KindResolveCache, KindXetToken, KindRefs:
	default:
		return false
	}
	switch {
	case rt.path == cardFile || !s.lacksAccess(m, who):
		return false
	case who == anonymous:
		challenge(w)
		writeError(w, rt.api, http.StatusUnauthorized, "GatedRepo",
			"Access to "+m.word()+" "+m.id+" is restricted. You must have access to it and be authenticated to access it. Please log in.", "")
		return true
	}
	writeError(w, rt.api, http.StatusForbidden, "GatedRepo",
		"Access to "+m.word()+" "+m.id+" is restricted and you are not in the authorized list. Visit https://huggingface.co/"+m.pkg()+" to ask for access.", "")
	return true
}

// lacksAccess reports whether m is gated and who has not accepted its conditions: an anonymous caller, and the account while
// Mode.Unaccepted names m.
func (s *Server) lacksAccess(m *model, who caller) bool {
	return m.gated && (who == anonymous || listed(s.Mode().Unaccepted, m.pkg()))
}

// open finds the model and the commit of a request as the Hub lets the caller see them, or writes the refusal and reports false.
func (s *Server) open(w http.ResponseWriter, rt route, who caller) (*model, *Commit, bool) {
	if who == invalidCredential {
		challenge(w)
		writeError(w, rt.api, http.StatusUnauthorized, "", MsgBadToken, "")
		return nil, nil, false
	}
	m, c := s.lookup(rt.model, rt.rev)
	if m == nil || listed(s.Mode().Gone, m.pkg()) || m.private && who != account {
		if who == anonymous {
			challenge(w)
			writeError(w, rt.api, http.StatusUnauthorized, "", MsgLogin, "")
		} else {
			writeError(w, rt.api, http.StatusNotFound, "RepoNotFound", MsgRepoNotFound, "")
		}
		return nil, nil, false
	}
	if s.refuseGated(w, rt, m, who) {
		return nil, nil, false
	}
	if rt.kind != KindRefs && c == nil {
		writeError(w, rt.api, http.StatusNotFound, "RevisionNotFound", "Invalid rev id: "+rt.rev, "")
		return nil, nil, false
	}
	return m, c, true
}

func writeJSON(w http.ResponseWriter, v any) {
	body, err := json.Marshal(v)
	if err != nil {
		writeError(w, true, http.StatusInternalServerError, "", err.Error(), "")
		return
	}
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	w.Header().Set("Content-Length", strconv.Itoa(len(body)))
	_, _ = w.Write(body)
}

type sibling struct {
	RFilename string      `json:"rfilename"`
	BlobID    string      `json:"blobId,omitempty"`
	Size      *int64      `json:"size,omitempty"`
	LFS       *siblingLFS `json:"lfs,omitempty"`
	XetHash   string      `json:"xetHash,omitempty"`
}

type siblingLFS struct {
	SHA256      string `json:"sha256"`
	Size        int64  `json:"size"`
	PointerSize int    `json:"pointerSize"`
}

// modelInfo is the model info in the members and the order of the Hub's answer.
type modelInfo struct {
	ObjectID     string    `json:"_id"`
	ID           string    `json:"id"`
	Private      bool      `json:"private"`
	PipelineTag  string    `json:"pipeline_tag"`
	LibraryName  string    `json:"library_name"`
	Tags         []string  `json:"tags"`
	Downloads    int       `json:"downloads"`
	Likes        int       `json:"likes"`
	ModelID      string    `json:"modelId"`
	Author       string    `json:"author"`
	SHA          string    `json:"sha"`
	LastModified string    `json:"lastModified"`
	Gated        any       `json:"gated"`
	Disabled     bool      `json:"disabled"`
	Siblings     []sibling `json:"siblings"`
	Spaces       []string  `json:"spaces"`
	CreatedAt    string    `json:"createdAt"`
	UsedStorage  int64     `json:"usedStorage"`
}

// datasetInfo is a dataset info in the members and the order of the Hub's answer (api/datasets/stanfordnlp/imdb, 2026-12-19): no
// pipeline_tag, library_name or modelId; description and cardData at a commit that holds a card, which a convert ref's commit does not.
type datasetInfo struct {
	ObjectID     string         `json:"_id"`
	ID           string         `json:"id"`
	Author       string         `json:"author"`
	SHA          string         `json:"sha"`
	LastModified string         `json:"lastModified"`
	Private      bool           `json:"private"`
	Gated        any            `json:"gated"`
	Disabled     bool           `json:"disabled"`
	Tags         []string       `json:"tags"`
	Description  string         `json:"description,omitempty"`
	Downloads    int            `json:"downloads"`
	Likes        int            `json:"likes"`
	CardData     map[string]any `json:"cardData,omitempty"`
	Siblings     []sibling      `json:"siblings"`
	CreatedAt    string         `json:"createdAt"`
	UsedStorage  int64          `json:"usedStorage"`
}

const hubTime = "2006-01-02T15:04:05.000Z"

// cardFile is a repository's card, the README.md of its commit.
const cardFile = "README.md"

func (s *Server) serveInfo(w http.ResponseWriter, r *http.Request, rt route, who caller) {
	m, c, ok := s.open(w, rt, who)
	if !ok {
		return
	}
	blobs := strings.EqualFold(r.URL.Query().Get("blobs"), "true")
	siblings, used := []sibling{}, int64(0)
	for _, f := range c.Files {
		sib := sibling{RFilename: f.Path}
		if blobs {
			sib.BlobID, sib.Size = f.OID, &f.Size
			if f.LFS != nil {
				sib.LFS = &siblingLFS{SHA256: f.LFS.SHA256, Size: f.Size, PointerSize: f.LFS.PointerSize}
				sib.XetHash = f.LFS.XetHash
			}
		}
		siblings = append(siblings, sib)
		used += f.Size
	}
	author := strings.SplitN(m.id, "/", 2)[0]
	if m.dataset {
		info := datasetInfo{
			ObjectID: m.objectID, ID: m.id, Author: author, SHA: c.SHA, LastModified: c.Date.Format(hubTime), Private: m.private, Gated: false,
			Tags: m.tags, Siblings: siblings, CreatedAt: m.created.Format(hubTime), UsedStorage: used,
		}
		if m.gated {
			info.Gated = "auto"
		}
		if c.file(cardFile) != nil {
			info.Description, info.CardData = m.description, m.cardData
		}
		writeJSON(w, info)
		return
	}
	info := modelInfo{
		ObjectID: m.objectID, ID: m.id, Private: m.private, PipelineTag: "text-generation", LibraryName: m.library, Tags: m.tags,
		ModelID: m.id, Author: author, SHA: c.SHA, LastModified: c.Date.Format(hubTime), Gated: false,
		Spaces: []string{}, CreatedAt: m.created.Format(hubTime), Siblings: siblings, UsedStorage: used,
	}
	if m.gated {
		info.Gated = "manual"
	}
	writeJSON(w, info)
}

type treeEntry struct {
	Type       string      `json:"type"`
	OID        string      `json:"oid"`
	Size       int64       `json:"size"`
	LFS        *treeLFS    `json:"lfs,omitempty"`
	XetHash    string      `json:"xetHash,omitempty"`
	Path       string      `json:"path"`
	LastCommit *lastCommit `json:"lastCommit,omitempty"`
}

type treeLFS struct {
	OID         string `json:"oid"`
	Size        int64  `json:"size"`
	PointerSize int    `json:"pointerSize"`
}

type lastCommit struct {
	ID    string `json:"id"`
	Title string `json:"title"`
	Date  string `json:"date"`
}

func fileEntry(f File) treeEntry {
	e := treeEntry{Type: "file", OID: f.OID, Size: f.Size, Path: f.Path}
	if f.LFS != nil {
		e.LFS = &treeLFS{OID: f.LFS.SHA256, Size: f.Size, PointerSize: f.LFS.PointerSize}
		e.XetHash = f.LFS.XetHash
	}
	return e
}

// Masked is what the Hub's tree holds in the place of an LFS file's SHA-256 and Xet hash for a caller without access to a gated model or
// dataset, seen on 2027-01-02: 64 asterisks. The git object ids, the sizes and the paths are the real ones.
const Masked = "****************************************************************"

// mask puts Masked in the place of the digests of the LFS files among entries.
func mask(entries []treeEntry) {
	for i := range entries {
		if e := &entries[i]; e.LFS != nil {
			lfs := *e.LFS
			lfs.OID = Masked
			e.LFS, e.XetHash = &lfs, Masked
		}
	}
}

func dirEntry(d Dir) treeEntry { return treeEntry{Type: "directory", OID: d.OID, Path: d.Path} }

// listing is the tree below dir ("" is the root) as the Hub lists it: the directories, then the files, each sorted by path; with
// recursive every entry below dir, else its children. A dir that names a file lists that file; found is false for a path the commit
// lacks.
func listing(c *Commit, dir string, recursive bool) (entries []treeEntry, found bool) {
	if dir != "" {
		if f := c.file(dir); f != nil {
			return []treeEntry{fileEntry(*f)}, true
		}
		if c.dir(dir) == nil {
			return nil, false
		}
	}
	below := func(p string) bool {
		rest, ok := strings.CutPrefix(p, dir+"/")
		if dir == "" {
			rest, ok = p, true
		}
		return ok && (recursive || !strings.Contains(rest, "/"))
	}
	for _, d := range c.Dirs {
		if below(d.Path) {
			entries = append(entries, dirEntry(d))
		}
	}
	for _, f := range c.Files {
		if below(f.Path) {
			entries = append(entries, fileEntry(f))
		}
	}
	return entries, true
}

// withLastCommit adds the commit that last changed each entry, as the Hub does for expand=true.
func (s *Server) withLastCommit(m *model, c *Commit, entries []treeEntry) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range entries {
		lc := m.lastCommit(c, entries[i].Path, entries[i].OID)
		entries[i].LastCommit = &lastCommit{ID: lc.SHA, Title: lc.Title, Date: lc.Date.Format(hubTime)}
	}
}

// treeCursor is what the cursor of a tree page names: the last entry before the page, and the git tree of the folder that is listed.
type treeCursor struct {
	FileName string `json:"file_name"`
	TreeOID  string `json:"tree_oid"`
}

// encodeCursor writes a cursor in the Hub's form: base64 of "<base64 of the treeCursor>:<entries listed so far>".
func encodeCursor(c treeCursor, listed int) string {
	doc, _ := json.Marshal(c)
	return base64.StdEncoding.EncodeToString(fmt.Appendf(nil, "%s:%d", base64.StdEncoding.EncodeToString(doc), listed))
}

// decodeCursor returns the offset of the page a cursor starts: it must name the folder's tree and the entry before that offset.
func decodeCursor(cursor, treeOID string, entries []treeEntry) (int, bool) {
	outer, err := base64.StdEncoding.DecodeString(cursor)
	if err != nil {
		return 0, false
	}
	i := bytes.LastIndexByte(outer, ':')
	if i < 0 {
		return 0, false
	}
	offset, err := strconv.Atoi(string(outer[i+1:]))
	if err != nil || offset < 1 || offset > len(entries) {
		return 0, false
	}
	inner, err := base64.StdEncoding.DecodeString(string(outer[:i]))
	if err != nil {
		return 0, false
	}
	var c treeCursor
	if json.Unmarshal(inner, &c) != nil || c.TreeOID != treeOID || entries[offset-1].Path != c.FileName {
		return 0, false
	}
	return offset, true
}

func (s *Server) serveTree(w http.ResponseWriter, r *http.Request, rt route, who caller) {
	m, c, ok := s.open(w, rt, who)
	if !ok {
		return
	}
	q := r.URL.Query()
	recursive, expand := strings.EqualFold(q.Get("recursive"), "true"), strings.EqualFold(q.Get("expand"), "true")
	entries, found := listing(c, rt.path, recursive)
	if !found {
		writeError(w, true, http.StatusNotFound, "EntryNotFound", fmt.Sprintf("%s does not exist on %q", rt.path, rt.rev), "")
		return
	}
	limit, most := PageSize, MaxPageSize
	if expand {
		most = MaxExpandedPageSize
	}
	if v := q.Get("limit"); v != "" {
		n, err := strconv.Atoi(v)
		if err != nil || n < 1 || n > most {
			writeError(w, true, http.StatusBadRequest, "", MsgInvalidLimit, "")
			return
		}
		limit = n
	}
	treeOID := c.Tree
	if d := c.dir(rt.path); d != nil {
		treeOID = d.OID
	}
	offset := 0
	if cur := q.Get("cursor"); cur != "" {
		if offset, ok = decodeCursor(cur, treeOID, entries); !ok {
			writeError(w, true, http.StatusBadRequest, "", "Invalid cursor", "")
			return
		}
	}
	end := min(offset+limit, len(entries))
	out := slices.Clone(entries[offset:end])
	if end < len(entries) {
		next := url.QueryEscape(encodeCursor(treeCursor{FileName: out[len(out)-1].Path, TreeOID: treeOID}, end))
		w.Header().Set("Link", fmt.Sprintf(`<https://%s%s?expand=%t&recursive=%t&limit=%d&cursor=%s>; rel="next"`,
			r.Host, r.URL.EscapedPath(), expand, recursive, limit, next))
	}
	if expand {
		s.withLastCommit(m, c, out)
	}
	if s.lacksAccess(m, who) {
		mask(out)
	}
	if out == nil {
		out = []treeEntry{}
	}
	writeJSON(w, out)
}

// maxForm bounds the body of paths-info.
const maxForm = 1 << 20

func (s *Server) servePathsInfo(w http.ResponseWriter, r *http.Request, rt route, who caller) {
	m, c, ok := s.open(w, rt, who)
	if !ok {
		return
	}
	r.Body = http.MaxBytesReader(w, r.Body, maxForm)
	if err := r.ParseForm(); err != nil {
		writeError(w, true, http.StatusBadRequest, "", "Invalid form: "+err.Error(), "")
		return
	}
	out := []treeEntry{}
	for _, p := range r.PostForm["paths"] {
		p = strings.Trim(p, "/")
		if f := c.file(p); f != nil {
			out = append(out, fileEntry(*f))
		} else if d := c.dir(p); d != nil {
			out = append(out, dirEntry(*d))
		}
	}
	if strings.EqualFold(r.PostForm.Get("expand"), "true") {
		s.withLastCommit(m, c, out)
	}
	writeJSON(w, out)
}

type gitRef struct {
	Name         string `json:"name"`
	Ref          string `json:"ref"`
	TargetCommit string `json:"targetCommit"`
}

func (s *Server) serveRefs(w http.ResponseWriter, r *http.Request, rt route, who caller) {
	m, _, ok := s.open(w, rt, who)
	if !ok {
		return
	}
	refs := func(names map[string]int, kind string) []gitRef {
		out := []gitRef{}
		s.mu.Lock()
		defer s.mu.Unlock()
		for n, i := range names {
			out = append(out, gitRef{Name: n, Ref: "refs/" + kind + "/" + n, TargetCommit: m.commits[i].SHA})
		}
		slices.SortFunc(out, func(a, b gitRef) int { return strings.Compare(a.Name, b.Name) })
		return out
	}
	doc := struct {
		Tags         []gitRef  `json:"tags"`
		Branches     []gitRef  `json:"branches"`
		Converts     []gitRef  `json:"converts"`
		PullRequests *[]gitRef `json:"pullRequests,omitempty"`
	}{Tags: refs(m.refTags, "tags"), Branches: refs(m.branches, "heads"), Converts: refs(m.converts, "convert")}
	if r.URL.Query().Get("include_prs") != "" {
		doc.PullRequests = &[]gitRef{}
	}
	writeJSON(w, doc)
}

func (s *Server) serveXetToken(w http.ResponseWriter, rt route, who caller) {
	if _, _, ok := s.open(w, rt, who); !ok {
		return
	}
	exp := s.cfg.Now().Add(time.Hour).Unix()
	token := "xet_hfstub_" + strconv.FormatInt(exp, 10)
	h := w.Header()
	h.Set("X-Xet-Cas-Url", casURL)
	h.Set("X-Xet-Access-Token", token)
	h.Set("X-Xet-Token-Expiration", strconv.FormatInt(exp, 10))
	writeJSON(w, map[string]any{"accessToken": token, "exp": exp, "casUrl": casURL})
}

func (s *Server) serveWhoami(w http.ResponseWriter, who caller) {
	switch who {
	case anonymous:
		challenge(w)
		writeError(w, true, http.StatusUnauthorized, "", MsgLogin, "")
	case invalidCredential:
		challenge(w)
		writeError(w, true, http.StatusUnauthorized, "", MsgBadToken, "")
	default:
		writeJSON(w, map[string]any{
			"type": "user", "id": "68a0c0ffee0000000000beef", "name": Account, "fullname": "Quader test upstream", "isPro": false,
			"orgs": []any{}, "auth": map[string]any{"type": "access_token", "accessToken": map[string]string{"displayName": "hfstub", "role": "read"}},
		})
	}
}

// body is the bytes the stub serves of a file: Mode.Corrupt changes the last one.
func (s *Server) body(m *model, f *File) []byte {
	if !listed(s.Mode().Corrupt, m.pkg()+"/"+f.Path) || len(f.Body) == 0 {
		return f.Body
	}
	b := slices.Clone(f.Body)
	b[len(b)-1] ^= 0xff
	return b
}

// escapePath escapes each segment of a path for a URL.
func escapePath(p string) string {
	seg := strings.Split(p, "/")
	for i := range seg {
		seg[i] = url.PathEscape(seg[i])
	}
	return strings.Join(seg, "/")
}

// serveResolve answers HEAD and GET of resolve as the Hub does: a file in git by a 307 to resolve-cache on the same host, an LFS file
// by a 302 to the CDN with every Xet signal; both with X-Repo-Commit and the file's identity and size in X-Linked-*. A file in git of a
// gated repository, its card included, and of a model asked by a former name of one segment is served in place: 200 with its ETag and
// X-Linked-Size, without X-Linked-Etag.
func (s *Server) serveResolve(w http.ResponseWriter, r *http.Request, rt route, who caller) {
	m, c, ok := s.open(w, rt, who)
	if !ok {
		return
	}
	h := w.Header()
	f := c.file(rt.path)
	if f == nil {
		h.Set("Accept-Ranges", "bytes")
		writeError(w, false, http.StatusNotFound, "EntryNotFound", MsgEntryNotFound, c.SHA)
		return
	}
	h.Set("X-Repo-Commit", c.SHA)
	h.Set("Accept-Ranges", "bytes")
	h.Set("X-Linked-Size", strconv.FormatInt(f.Size, 10))
	h.Set("Content-Type", "text/plain; charset=utf-8")
	if f.LFS == nil && (m.gated || rt.legacy) {
		s.serveGitFile(w, r, m, f)
		return
	}
	h.Set("X-Linked-Etag", strconv.Quote(f.ETag()))
	var status int
	var loc string
	if f.LFS == nil {
		status = http.StatusTemporaryRedirect
		loc = "/api/resolve-cache/" + m.kind() + "/" + m.id + "/" + c.SHA + "/" + escapePath(f.Path) + "?" +
			url.QueryEscape("/"+m.pkg()+"/resolve/"+rt.rev+"/"+f.Path) + "=&etag=" + url.QueryEscape(strconv.Quote(f.OID))
	} else {
		status = http.StatusFound
		loc = s.cdnURL(r.Host, m, f)
		tokenRoute := "https://" + r.Host + "/api/" + m.kind() + "/" + m.id + "/xet-read-token/" + c.SHA
		h.Set("Cache-Control", "no-store")
		h.Set("X-Xet-Hash", f.LFS.XetHash)
		h.Set("X-Xet-Refresh-Route", tokenRoute)
		h.Set("Link", fmt.Sprintf(`<%s>; rel="xet-auth", <%s/v1/reconstructions/%s>; rel="xet-reconstruction-info"`, tokenRoute, casURL, f.LFS.XetHash))
	}
	h.Set("Location", loc)
	w.WriteHeader(status)
	if r.Method != http.MethodHead {
		_, _ = fmt.Fprintf(w, "%s. Redirecting to %s", http.StatusText(status), loc) //nolint:gosec // text/plain, a URL of the stub's own making
	}
}

// serveResolveCache serves a file in git by its commit, as the target of resolve's 307.
func (s *Server) serveResolveCache(w http.ResponseWriter, r *http.Request, rt route, who caller) {
	m, c, ok := s.open(w, rt, who)
	if !ok {
		return
	}
	f := c.file(rt.path)
	if f == nil || f.LFS != nil || !strings.EqualFold(rt.rev, c.SHA) {
		writeError(w, false, http.StatusNotFound, "EntryNotFound", MsgEntryNotFound, c.SHA)
		return
	}
	h := w.Header()
	h.Set("Content-Type", "text/plain; charset=utf-8")
	h.Set("X-Repo-Commit", c.SHA)
	h.Set("Accept-Ranges", "bytes")
	s.serveGitFile(w, r, m, f)
}

// serveGitFile writes the bytes of a file in git, its ETag the git blob SHA-1, a Range honoured.
func (s *Server) serveGitFile(w http.ResponseWriter, r *http.Request, m *model, f *File) {
	h := w.Header()
	h.Set("ETag", strconv.Quote(f.OID))
	h.Set("Content-Disposition", disposition(f.Path))
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(s.body(m, f)))
}

func disposition(p string) string {
	name := path.Base(p)
	return fmt.Sprintf(`inline; filename*=UTF-8''%s; filename=%q;`, url.PathEscape(name), name)
}

// linkLife is how long a CDN link the stub hands out is valid, as the Hub's are.
const linkLife = time.Hour

// cdnURL is the signed link of an LFS file on the CDN, in the form of the Hub's Xet bridge, on the port the request came in on.
func (s *Server) cdnURL(requestHost string, m *model, f *File) string {
	p := "/xet-bridge-us/" + m.objectID + "/" + f.LFS.XetHash
	exp := s.cfg.Now().Add(linkLife).Unix()
	return "https://" + withPort(s.cfg.CDNHost, requestHost) + p + "?X-Xet-Cas-Uid=public&response-content-disposition=" +
		url.QueryEscape(disposition(f.Path)) + "&response-content-type=application%2Foctet-stream&Expires=" + strconv.FormatInt(exp, 10) +
		"&Signature=" + signature(p, exp) + "&Key-Pair-Id=HFSTUB"
}

func signature(p string, exp int64) string {
	sum := sha256.Sum256(fmt.Appendf(nil, "hfstub cdn\n%s\n%d", p, exp))
	return hex.EncodeToString(sum[:16])
}

// writeXML is the CDN's error shape, an object store's.
func writeXML(w http.ResponseWriter, status int, code, msg string) {
	w.Header().Set("Content-Type", "application/xml")
	w.WriteHeader(status)
	_, _ = fmt.Fprintf(w, "<Error><Code>%s</Code><Message>%s</Message></Error>", code, msg)
}

// serveCDN serves an LFS file by its link. A request that carries Authorization is refused, as an object store refuses a second way
// of authentication beside the signed link: a credential that reached the CDN fails the fill instead of passing unseen.
func (s *Server) serveCDN(w http.ResponseWriter, r *http.Request, rt route) {
	if r.Header.Get("Authorization") != "" {
		writeXML(w, http.StatusBadRequest, "InvalidArgument", "Only one auth mechanism allowed; the signed link or the Authorization header")
		return
	}
	if len(rt.seg) != 3 || rt.seg[0] != "xet-bridge-us" {
		writeXML(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		return
	}
	exp, err := strconv.ParseInt(r.URL.Query().Get("Expires"), 10, 64)
	if err != nil || subtle.ConstantTimeCompare([]byte(r.URL.Query().Get("Signature")), []byte(signature(r.URL.Path, exp))) != 1 {
		writeXML(w, http.StatusForbidden, "AccessDenied", "The signature of the link does not match.")
		return
	}
	if s.cfg.Now().Unix() > exp {
		writeXML(w, http.StatusForbidden, "AccessDenied", "Request has expired")
		return
	}
	m, f := s.byXet(rt.seg[1], rt.seg[2])
	if f == nil {
		writeXML(w, http.StatusNotFound, "NoSuchKey", "The specified key does not exist.")
		return
	}
	h := w.Header()
	h.Set("Content-Type", "application/octet-stream")
	h.Set("Accept-Ranges", "bytes")
	h.Set("ETag", strconv.Quote(f.LFS.XetHash))
	h.Set("Content-Disposition", disposition(f.Path))
	if int64(len(f.Body)) < f.Size {
		s.serveCut(w, r, f.Size, s.body(m, f))
		return
	}
	http.ServeContent(w, r, "", time.Time{}, bytes.NewReader(s.body(m, f)))
}

// byXet finds an LFS file of any commit by its model's object id and its Xet hash.
func (s *Server) byXet(objectID, xet string) (*model, *File) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, m := range s.models {
		if m.objectID != objectID {
			continue
		}
		for _, c := range m.commits {
			for i := range c.Files {
				if f := &c.Files[i]; f.LFS != nil && f.LFS.XetHash == xet {
					return m, f
				}
			}
		}
	}
	return nil, nil
}

// serveCut answers a file that declares size bytes and of which only body exists: the status and lengths of the whole file (or of the
// range asked for), the bytes of body the range covers, then the connection is cut (HoldCut says when), unless the range ends inside body.
func (s *Server) serveCut(w http.ResponseWriter, r *http.Request, size int64, body []byte) {
	start, end := int64(0), size-1
	status := http.StatusOK
	if rg := r.Header.Get("Range"); rg != "" {
		a, b, ok := strings.Cut(strings.TrimPrefix(rg, "bytes="), "-")
		first, err1 := strconv.ParseInt(a, 10, 64)
		last, err2 := strconv.ParseInt(b, 10, 64)
		if b == "" {
			last, err2 = size-1, nil
		}
		if !strings.HasPrefix(rg, "bytes=") || !ok || err1 != nil || err2 != nil || first > last || first >= size {
			w.Header().Set("Content-Range", fmt.Sprintf("bytes */%d", size))
			w.WriteHeader(http.StatusRequestedRangeNotSatisfiable)
			return
		}
		start, end, status = first, min(last, size-1), http.StatusPartialContent
		w.Header().Set("Content-Range", fmt.Sprintf("bytes %d-%d/%d", start, end, size))
	}
	w.Header().Set("Content-Length", strconv.FormatInt(end-start+1, 10))
	w.WriteHeader(status)
	if r.Method == http.MethodHead {
		return
	}
	if start < int64(len(body)) {
		_, _ = w.Write(body[start:min(int64(len(body)), end+1)])
	}
	if end < int64(len(body)) {
		return
	}
	_ = http.NewResponseController(w).Flush()
	s.awaitCut(r.Context())
	panic(http.ErrAbortHandler) // the rest of the declared length never comes
}

// withPort is host with the port of the Host header the request came with, if it had one.
func withPort(host, requestHost string) string {
	if _, port, err := net.SplitHostPort(requestHost); err == nil && port != "" {
		return net.JoinHostPort(host, port)
	}
	return host
}
