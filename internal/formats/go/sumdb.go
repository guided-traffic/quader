package gomod

import (
	"context"
	"errors"
	"fmt"
	"strings"
	"sync"
	"time"

	"golang.org/x/mod/sumdb"
	"golang.org/x/mod/sumdb/note"
	"golang.org/x/mod/sumdb/tlog"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/go/rows"
	"github.com/guided-traffic/quader/internal/observability"
)

// The lookup of a version in a remote's checksum database (formats/go.md R-GO-012, Q-GO-12): x/mod's sumdb.Client, whose operations
// read the database by the remote's pass-through queries (RemoteFetcher.Query: the remote's egress rules, its circuit, its metrics and
// the per-replica cache of queries), keep the newest verified tree head of each database in one row of the data port (compare and swap,
// H-3388) and its tiles in the replica's cache. The client checks the signed note and proves the record and every newer tree head
// in the log before it answers; a lookup that cannot is a failure, never a version stored unproven. It checks the note with one key, a
// known name's oldest; the name's further keys are checked on the lookup's answer before the client sees it, and every tree head comes
// out of such an answer (Q-GO-860).
//
//	lookup(module, version) ─▶ Client.Lookup(module, version), (module, version/go.mod)
//	  ReadRemote("/lookup/<emodule>@<ever>", "/tile/…")  ─▶ Query sumdb/<name>/…, kept an hour per replica; a lookup's note
//	                                                       opened with each further key
//	  ReadConfig("key")                                 ─▶ the verifier key of go.checksumDatabase
//	  ReadConfig("<name>/latest"), WriteConfig          ─▶ SumHead, SwapSumHead
//	  ReadCache, WriteCache of "<name>/tile/…"          ─▶ SumTiles (16 MiB per replica)

// sumdbPrefix begins every path of the checksum database below a repository's URL: `sumdb/<name>/…`, as the go command asks a proxy for
// it (R-GO-014). A module path's first element holds a dot, so no module path begins so.
const sumdbPrefix = "sumdb/"

// The periods a database's answers are kept per replica (R-GO-014): its latest tree head a minute, as sum.golang.org's cache-control
// says five; a lookup and a tile, which never change, the engine's bound of an hour.
const (
	sumLatestTTL = time.Minute
	sumTTL       = time.Hour
)

// errNotCached is ReadCache's answer for a file the replica does not keep: x/mod reads it as a file that does not exist.
var errNotCached = errors.New("go: not in the replica's cache of the checksum database")

// lookup looks a canonical version of a module up in the database (R-GO-012) and returns the record to keep: SumVerified with the two
// h1: lines the log proves, or SumAbsent when the database answered 404 or 410. Any other failure is an error: a database that cannot be
// read answers 502 upstream_error, a note whose signature fails or a log that forks 502 upstream_integrity_mismatch. formats.ErrOffline
// passes as it came: the caller may not contact the upstream.
func lookup(ctx context.Context, rq *formats.Request, st SumDB, db database, module, v string) (rows.SumRecord, error) {
	ops := &sumOps{ctx: ctx, rq: rq, st: st, db: db, module: module}
	cl := sumdb.NewClient(ops)
	zip, err := cl.Lookup(module, v)
	var mod []string
	if err == nil {
		mod, err = cl.Lookup(module, v+"/go.mod")
	}
	if err != nil {
		return rows.SumRecord{}, ops.failure(module, v, err)
	}
	zipHash, ok1 := sumLine(zip, module, v)
	modHash, ok2 := sumLine(mod, module, v+"/go.mod")
	if !ok1 || !ok2 {
		return rows.SumRecord{}, errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The checksum database "+db.Name+"'s record of "+module+" "+v+
			" holds no h1: line of the version's files and of its go.mod.")
	}
	return rows.SumRecord{State: rows.SumVerified, ZipHash: zipHash, ModHash: modHash, Database: db.Name}, nil
}

// sumLine reads the one go.sum line `<module> <version> h1:<hash>` among lines and returns its hash.
func sumLine(lines []string, module, v string) (string, bool) {
	if len(lines) != 1 {
		return "", false
	}
	f := strings.Fields(lines[0])
	if len(f) != 3 || f[0] != module || f[1] != v || !strings.HasPrefix(f[2], "h1:") {
		return "", false
	}
	return f[2], true
}

// sumOps are the operations of one lookup's sumdb.Client. x/mod passes no context, so the lookup's is kept here; a client lives for one
// lookup, so what its reads met is kept here too.
type sumOps struct {
	ctx    context.Context
	rq     *formats.Request
	st     SumDB
	db     database
	module string

	mu sync.Mutex
	// absent says that the database answered 404 or 410 for the lookup itself.
	absent bool
	// last is the last failure of a read of the database or of the store, the cause of a lookup that failed.
	last error
	// unsigned is why the note of the lookup's answer does not verify against a further key of the database's name.
	unsigned error
	// security is the report of a misbehaving database: a note whose tree forks from the one recorded.
	security string
}

var _ sumdb.ClientOps = (*sumOps)(nil)

// ReadRemote reads a path of the database through the remote (`/lookup/…`, `/tile/…`); a lookup's answer passes only when its note
// carries a valid signature of every further key.
func (o *sumOps) ReadRemote(p string) ([]byte, error) {
	res, err := o.rq.Host.Remote().Query(o.ctx, o.rq, formats.Query{Path: formats.Path{Path: sumdbPrefix + o.db.Name + p}, TTL: sumTTL, Package: o.module})
	if err != nil {
		o.mu.Lock()
		if strings.HasPrefix(p, "/lookup/") && errs.KindOf(err) == errs.NotFound {
			o.absent = true
		}
		o.last = err
		o.mu.Unlock()
		return nil, err
	}
	if strings.HasPrefix(p, "/lookup/") {
		if err := o.checkFurther(res.Body); err != nil {
			return nil, err
		}
	}
	return res.Body, nil
}

// checkFurther opens the tree note of a lookup's answer with each further key alone: note.Open takes a note one known key signed, so a
// list of them would pass with one signature. An answer that is no record is the client's own error and keeps its answer.
func (o *sumOps) checkFurther(answer []byte) error {
	if len(o.db.Further) == 0 {
		return nil
	}
	_, _, tree, err := tlog.ParseRecord(answer)
	if err != nil {
		return err
	}
	for _, v := range o.db.Further {
		if _, err := note.Open(tree, note.VerifierList(v)); err != nil {
			err = fmt.Errorf("the tree note's signature of the key %s+%08x: %w", v.Name(), v.KeyHash(), err)
			o.mu.Lock()
			o.unsigned = err
			o.mu.Unlock()
			return err
		}
	}
	return nil
}

// ReadConfig reads the verifier key and the database's newest verified tree head.
func (o *sumOps) ReadConfig(file string) ([]byte, error) {
	switch file {
	case "key":
		return []byte(o.db.Key), nil
	case o.db.Name + "/latest":
		b, err := o.st.SumHead(o.ctx, o.db.Key)
		if err != nil {
			o.fail(err)
		}
		return b, err
	}
	return nil, errs.E(errs.Internal, errs.CodeInternal, "go: the checksum database's client asked for the configuration file "+file)
}

// WriteConfig swaps the database's tree head for a newer one the client proved.
func (o *sumOps) WriteConfig(file string, old, next []byte) error {
	if file != o.db.Name+"/latest" {
		return errs.E(errs.Internal, errs.CodeInternal, "go: the checksum database's client wrote the configuration file "+file)
	}
	ok, err := o.st.SwapSumHead(o.ctx, o.db.Key, old, next)
	switch {
	case err != nil:
		o.fail(err)
		return err
	case !ok:
		return sumdb.ErrWriteConflict
	}
	return nil
}

// ReadCache reads a tile the replica keeps; a lookup is never kept, since its record is the version's row.
func (o *sumOps) ReadCache(file string) ([]byte, error) {
	if key, ok := o.tileKey(file); ok {
		if b, ok := o.st.SumTiles().Get(key); ok {
			return b, nil
		}
	}
	return nil, errNotCached
}

// WriteCache keeps a tile the client proved.
func (o *sumOps) WriteCache(file string, data []byte) {
	if key, ok := o.tileKey(file); ok {
		o.st.SumTiles().Put(key, data)
	}
}

// tileKey is the cache's key of a tile file `<name>/tile/…`: the verifier key and the tile's path, so that two databases of one name
// never share a tile.
func (o *sumOps) tileKey(file string) (string, bool) {
	rest, ok := strings.CutPrefix(file, o.db.Name+"/tile/")
	if !ok {
		return "", false
	}
	return o.db.Key + "\x00tile/" + rest, true
}

// Log passes the client's notes to the debug log.
func (o *sumOps) Log(msg string) {
	observability.LoggerFrom(o.ctx).Debug("go: checksum database client", "database", o.db.Name, "message", msg)
}

// SecurityError keeps the report of a misbehaving database; the lookup answers it as an integrity failure and the log keeps the proof.
func (o *sumOps) SecurityError(msg string) {
	o.mu.Lock()
	o.security = msg
	o.mu.Unlock()
	observability.LoggerFrom(o.ctx).Error("go: the checksum database misbehaves", "database", o.db.Name, "module", o.module, "report", msg)
}

func (o *sumOps) fail(err error) {
	o.mu.Lock()
	o.last = err
	o.mu.Unlock()
}

// failure is the answer of a lookup that failed: the database's absence as SumAbsent's error, a misbehaving database or a note that does
// not verify as an integrity failure, a read the remote could not make as its own error.
func (o *sumOps) failure(module, v string, err error) error {
	o.mu.Lock()
	absent, last, unsigned, security := o.absent, o.last, o.unsigned, o.security
	o.mu.Unlock()
	unproven := func(cause error) error {
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The checksum database "+o.db.Name+"'s answer for "+module+" "+v+
			" does not verify against its key or its log; the version is not served.", errs.WithCause(cause))
	}
	switch {
	case absent:
		return errSumAbsent
	case security != "" || errors.Is(err, sumdb.ErrSecurity):
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamIntegrityMismatch, "The checksum database "+o.db.Name+" contradicts the log it signed before; "+
			module+" "+v+" is not served.")
	case unsigned != nil:
		return unproven(unsigned)
	case errors.Is(last, formats.ErrOffline):
		return formats.ErrOffline
	case last != nil:
		if e, ok := errs.As(last); ok && e.Kind != errs.NotFound {
			return errs.E(e.Kind, e.Code, "The checksum database "+o.db.Name+" cannot be read for "+module+" "+v+": "+e.Detail, errs.WithCause(last))
		}
		return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The checksum database "+o.db.Name+" cannot be read for "+module+" "+v+".", errs.WithCause(err))
	case strings.Contains(err.Error(), "verifying") || strings.Contains(err.Error(), "reading tree note") || strings.Contains(err.Error(), "authenticate"):
		return unproven(err)
	}
	return errs.E(errs.UpstreamFailed, errs.CodeUpstreamError, "The checksum database "+o.db.Name+"'s answer for "+module+" "+v+" is not readable.", errs.WithCause(err))
}

// errSumAbsent is the lookup's answer for a version the database does not hold.
var errSumAbsent = errors.New("go: the checksum database does not hold the version")
