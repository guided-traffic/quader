// Package hfstub is the counting test upstream of quader's remote Hugging Face repositories (formats/huggingface.md R-HF-017, R-HF-051):
// a stub of the Hub's read API for models and datasets and a second host for the CDN the Hub redirects an LFS file to. Its answers are
// those huggingface.co gave on 2026-12-11, 2026-12-19 and 2027-01-02 (Q-HF-33); where a defect of Quader would otherwise pass unseen
// it sends more than the Hub did: xetHash in the siblings of an info with blobs=true, X-Xet-Refresh-Route beside the Link of a redirect,
// and a CDN that refuses a request carrying a credential. The models and datasets are generated in code (corpus.go), every digest
// computed as git and Git LFS compute it, so every byte is the same on every run. It answers over TLS only, counts every request
// (test/stubkit) and fails on command (Mode, the throttle).
//
// Hosts, told apart by the Host header on one listener:
//
//	the Hub (every name that is not the CDN host)
//	  GET  /api/models/<org>/<name>[/revision/<rev>][?blobs=true]      the model info; sha is the commit; blobs adds blobId, size, lfs
//	                                                                   and xetHash to the siblings
//	  GET  /api/models/<org>/<name>/tree/<rev>[/<path>]                ?recursive, expand, limit, cursor: directories first, then files,
//	                                                                   PageSize entries a page, the next page in Link rel="next"
//	  POST /api/models/<org>/<name>/paths-info/<rev>                   form paths=…&paths=…[&expand=true]: the entries of those paths
//	  GET  /api/models/<org>/<name>/refs[?include_prs=1]               branches, tags and converts with their targetCommit
//	  GET  /api/models/<org>/<name>/xet-read-token/<rev>               a Xet token in X-Xet-* headers and as JSON
//	  GET  /api/whoami-v2                                              the account of Config.Token; 401 without it
//	  HEAD|GET /<org>/<name>/resolve/<rev>/<path>                      X-Repo-Commit, X-Linked-Etag, X-Linked-Size and
//	                                                                   a file in git: 307 to /api/resolve-cache/… on the same host;
//	                                                                   an LFS file: 302 to the CDN with X-Xet-Hash,
//	                                                                   X-Xet-Refresh-Route and Link rel="xet-auth", "xet-reconstruction-info"
//	  HEAD|GET /api/resolve-cache/models/<org>/<name>/<commit>/<path>  a file in git, ETag its git blob SHA-1, Range honoured
//	  … /api/datasets/<org>/<name>/…, /datasets/<org>/<name>/resolve/…, /api/resolve-cache/datasets/…
//	                                                                   a dataset's twins of the routes above: its info without
//	                                                                   pipeline_tag, with cardData; its refs name its convert refs,
//	                                                                   whose revision (refs%2Fconvert%2Fparquet) every route reads
//	  … every route above but resolve-cache and whoami-v2, by a former name of a model or a dataset (MovedModel, MovedDataset,
//	    Mode.Moved)                                                    307 to the same path and query under the current name
//	the CDN (Config.CDNHost)
//	  HEAD|GET /xet-bridge-us/<repo id>/<xet hash>?…&Expires=&Signature= an LFS file, ETag its Xet hash, Range honoured; 400 to a
//	                                                                   request with Authorization, 403 to a signature that does not match
//
// Access, as the Hub answers it: a request without Authorization is anonymous; "Bearer " + Config.Token is the account; any other
// credential answers 401 "Invalid credentials in Authorization header". An anonymous request for an unknown or private model answers 401
// "Invalid username or password." without X-Error-Code, for a private one as is expected of the Hub, not seen; the account's request for an
// unknown model 404 RepoNotFound. The files of ModelGated and DatasetGated but a card, and their refs, answer an anonymous request 401
// GatedRepo and the account 403 GatedRepo while Mode.Unaccepted names it, by a former name too; a file in git they do serve comes from
// resolve itself, without the redirect to resolve-cache. Their tree answers the same callers 200 with Masked in the place of every LFS
// file's SHA-256 and Xet hash; what paths-info and an info with blobs say there was not seen, and the stub masks nothing in them. A former name answers anyone 307, text/plain, "Temporary Redirect. Redirecting
// to <path>", its Location a relative reference with an absolute path (R-HF-002), but a file of a model by a former name of one segment,
// which resolve serves as the current name's. Every answer of the
// Hub but resolve-cache carries RateLimit and RateLimit-Policy of its bucket ("api" or "resolvers"); the throttle's mode
// ThrottleRateLimit answers 429 with RateLimit r=0 and the throttle's wait as t, as the Hub limits.
//
// Use it in a Go test through New and Start, or as a container (cmd/hfstub, Containerfile); a test reads what the upstream saw through
// Counts, moves a branch with MoveBranch and switches the failures with SetMode and SetThrottle, or over the control API (/-/stub/)
// when the stub runs in a container.
package hfstub

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"maps"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/guided-traffic/quader/test/stubkit"
)

// Default names and the account's token.
const (
	// HubLoopbackHost is the Hub's name when the stub listens on a loopback address.
	HubLoopbackHost = "hub.localhost"
	// DefaultCDNHost is the CDN's host name.
	DefaultCDNHost = "cdn.localhost"
	// DefaultToken is the read token of the stub's one Hub account, the token a remote repository sends.
	DefaultToken = "hf_quaderstubaccountreadtoken" //nolint:gosec // the stub's made-up account, the same in every test
	// Account is the name whoami-v2 answers for the account.
	Account = "quader-stub"
	// PageSize is how many entries a page of the tree holds when the request names no limit: small, so ModelPaged spans three pages; the
	// Hub's holds 1,000, and 50 with expand=true.
	PageSize = 4
	// MaxPageSize bounds a request's limit, MaxExpandedPageSize that of a request with expand=true, as the Hub does.
	MaxPageSize         = 1000
	MaxExpandedPageSize = 100
)

// Config configures a Server; the zero value serves the corpus without a control API.
type Config struct {
	// CDNHost is the CDN's host name (without port); empty means DefaultCDNHost. The listener's certificate has to carry it.
	CDNHost string
	// Token is the account's read token; empty means DefaultToken.
	Token string
	// ControlToken enables the control API under /-/stub/ for requests with this bearer token; empty: there is none.
	ControlToken string
	// Logger receives one line per request; nil discards.
	Logger *slog.Logger
	// Now is the stub's clock (the CDN's link expiry, the rate-limit window, the throttle); nil means time.Now.
	Now func() time.Time
}

// Mode holds the failure switches. A list names repositories by their package names ("<org>/<name>" of a model,
// "datasets/<org>/<name>" of a dataset) or, for Corrupt, files ("<package>/<path>").
type Mode struct {
	// Gone answers every route of the models as a model the Hub does not have: 401 to an anonymous request, 404 RepoNotFound to the
	// account's.
	Gone []string `json:"gone,omitempty"`
	// Unaccepted names gated models and datasets whose conditions the account has not accepted: their files answer the account 403 GatedRepo
	// and their tree has Masked for every digest.
	Unaccepted []string `json:"unaccepted,omitempty"`
	// Corrupt serves the files with their last byte changed, so their bytes no longer match the listing's digest.
	Corrupt []string `json:"corrupt,omitempty"`
	// Moved renames models and datasets, by package name from the former to the current one: the former name redirects as MovedModel
	// does, and a current name the corpus lacks is served as the repository of the former one, with its commits and files.
	Moved map[string]string `json:"moved,omitempty"`
	// Down answers 503 to every request but the control API's.
	Down bool `json:"down,omitempty"`
}

func (m Mode) clone() Mode {
	return Mode{
		Gone: slices.Clone(m.Gone), Unaccepted: slices.Clone(m.Unaccepted), Corrupt: slices.Clone(m.Corrupt), Moved: maps.Clone(m.Moved), Down: m.Down,
	}
}

// Server is the stub. It is safe for concurrent use.
type Server struct {
	cfg      Config
	counter  stubkit.Counter
	fl       stubkit.InflightCounter
	throttle stubkit.Throttler

	mu     sync.Mutex
	mode   Mode
	models map[string]*model
	cut    chan struct{}  // closed: the answers of LargeFile are cut now; nil: they never wait (HoldCut)
	window time.Time      // the start of the rate-limit window
	used   map[string]int // requests per bucket and caller in the window
}

// ErrUnknown reports a model, a branch or a revision the stub does not have.
var ErrUnknown = errors.New("no such model or revision")

// New creates a Server.
func New(cfg Config) (*Server, error) {
	if cfg.CDNHost == "" {
		cfg.CDNHost = DefaultCDNHost
	}
	cfg.CDNHost = strings.ToLower(cfg.CDNHost)
	if cfg.Token == "" {
		cfg.Token = DefaultToken
	}
	if cfg.Logger == nil {
		cfg.Logger = slog.New(slog.DiscardHandler)
	}
	if cfg.Now == nil {
		cfg.Now = time.Now
	}
	s := &Server{cfg: cfg}
	s.resetAllLocked()
	return s, nil
}

func (s *Server) resetAllLocked() {
	s.mode = Mode{}
	s.models = defaultCorpus()
	s.cut = nil
	s.throttle.Clear()
	s.resetCountsLocked()
}

func (s *Server) resetCountsLocked() {
	s.counter.Reset()
	s.fl.Reset()
	s.window, s.used = s.cfg.Now(), map[string]int{}
}

// Counts returns a snapshot of the request counters. The control API is not counted.
func (s *Server) Counts() stubkit.Counts { return s.counter.Snapshot() }

// Inflight returns the requests open now, their maximum since the last reset and their number.
func (s *Server) Inflight() stubkit.Inflight { return s.fl.Read() }

// Reset zeroes the request counters and starts a new rate-limit window; the mode, the throttle and the corpus stay.
func (s *Server) Reset() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetCountsLocked()
}

// ResetAll returns the stub to its start: counters zero, no switch, no throttle, the corpus as generated.
func (s *Server) ResetAll() {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.resetAllLocked()
}

// SetMode replaces the switches.
func (s *Server) SetMode(m Mode) {
	s.mu.Lock()
	defer s.mu.Unlock()
	s.mode = m.clone()
}

// HoldCut makes an answer of LargeFile stand still once its LargeStream bytes are sent, and be cut only when release is called: a test
// reads those bytes first and does not depend on how soon the cut overtakes them. release may be called more than once.
func (s *Server) HoldCut() (release func()) {
	cut := make(chan struct{})
	s.mu.Lock()
	defer s.mu.Unlock()
	s.cut = cut
	return sync.OnceFunc(func() { close(cut) })
}

// awaitCut waits until an answer of LargeFile may be cut, or its client has gone.
func (s *Server) awaitCut(ctx context.Context) {
	s.mu.Lock()
	cut := s.cut
	s.mu.Unlock()
	if cut == nil {
		return
	}
	select {
	case <-cut:
	case <-ctx.Done():
	}
}

// Mode returns the switches.
func (s *Server) Mode() Mode {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.mode.clone()
}

// MoveBranch makes the upstream push a commit to a branch of a model or a dataset, named by its package name: the next generation of its
// files (config.json or README.md changes, the weights and the data stay), whose parent is the newest commit. It returns the new commit's
// SHA; tags, convert refs and older commits stay.
func (s *Server) MoveBranch(id, branch string) (string, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[id]
	if m == nil {
		return "", fmt.Errorf("model %s: %w", id, ErrUnknown)
	}
	if _, ok := m.branches[branch]; !ok {
		return "", fmt.Errorf("branch %s of %s: %w", branch, id, ErrUnknown)
	}
	i := m.commit(fmt.Sprintf("Update %s", branch))
	m.branches[branch] = i
	return m.commits[i].SHA, nil
}

// DeleteTag makes the upstream delete a tag of a model or a dataset, named by its package name: the refs no longer list it and the
// revision is unknown, as the Hub answers for a deleted name; the commit it named stays.
func (s *Server) DeleteTag(id, tag string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[id]
	if m == nil {
		return fmt.Errorf("model %s: %w", id, ErrUnknown)
	}
	if _, ok := m.refTags[tag]; !ok {
		return fmt.Errorf("tag %s of %s: %w", tag, id, ErrUnknown)
	}
	delete(m.refTags, tag)
	return nil
}

// Commit returns the commit a revision of a model or a dataset, named by its package name, names (a branch, a tag, a convert ref or a
// SHA), with its files as the stub serves them.
func (s *Server) Commit(id, rev string) (Commit, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[id]
	if m == nil {
		return Commit{}, fmt.Errorf("model %s: %w", id, ErrUnknown)
	}
	c := m.resolve(rev)
	if c == nil {
		return Commit{}, fmt.Errorf("revision %s of %s: %w", rev, id, ErrUnknown)
	}
	return *c, nil
}

// ModelState is what /-/stub/models says of a model or a dataset; ID is its package name.
type ModelState struct {
	ID       string            `json:"id"`
	Private  bool              `json:"private,omitempty"`
	Gated    bool              `json:"gated,omitempty"`
	Branches map[string]string `json:"branches"`
	Tags     map[string]string `json:"tags,omitempty"`
	// Converts are a dataset's convert refs by their revision (refs/convert/parquet).
	Converts map[string]string `json:"converts,omitempty"`
	Commits  []Commit          `json:"commits"`
}

// Models returns the corpus as it stands: every model, then every dataset, with its refs and commits, oldest first.
func (s *Server) Models() []ModelState {
	s.mu.Lock()
	defer s.mu.Unlock()
	out := make([]ModelState, 0, len(modelNames)+len(datasetNames))
	for _, id := range slices.Concat(modelNames, datasetNames) {
		m := s.models[id]
		st := ModelState{ID: id, Private: m.private, Gated: m.gated, Branches: map[string]string{}, Tags: map[string]string{}, Converts: map[string]string{}}
		for n, i := range m.branches {
			st.Branches[n] = m.commits[i].SHA
		}
		for n, i := range m.refTags {
			st.Tags[n] = m.commits[i].SHA
		}
		for n, i := range m.converts {
			st.Converts[convertPrefix+n] = m.commits[i].SHA
		}
		for _, c := range m.commits {
			st.Commits = append(st.Commits, *c)
		}
		out = append(out, st)
	}
	return out
}

// movedTo is the current name of a model or a dataset the request names by a former one, by package name; "" for every other name.
func (s *Server) movedTo(id string) string {
	s.mu.Lock()
	defer s.mu.Unlock()
	if to := s.mode.Moved[id]; to != "" {
		return to
	}
	return movedNames[id]
}

// renamed is the repository Mode.Moved gave the name id, with that name; nil for a name it gave none. The caller holds the lock.
func (s *Server) renamed(id string) *model {
	for former, to := range s.mode.Moved {
		if m := s.models[former]; to == id && m != nil {
			c := *m
			c.id = strings.TrimPrefix(id, datasetPrefix)
			return &c
		}
	}
	return nil
}

// lookup returns a model and the commit a revision names, under the lock; a nil commit means the revision is unknown.
func (s *Server) lookup(id, rev string) (*model, *Commit) {
	s.mu.Lock()
	defer s.mu.Unlock()
	m := s.models[id]
	if m == nil {
		m = s.renamed(id)
	}
	if m == nil {
		return nil, nil
	}
	return m, m.resolve(rev)
}

// listed reports whether a list of Mode names the entry.
func listed(list []string, name string) bool { return slices.Contains(list, name) }
