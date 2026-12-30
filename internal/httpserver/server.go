package httpserver

import (
	"context"
	"errors"
	"fmt"
	"io"
	"log"
	"log/slog"
	"net"
	"net/http"
	"sync"
	"sync/atomic"
	"time"
)

// DefaultCommitGrace is how long a request whose body has arrived completely may
// run on after the shutdown deadline (R-ARCH-024 step 5): it is storing and
// committing an upload, and cutting it between the commit and the status line
// would turn the client's retry into a conflict. The 5 s margin of the pod's
// grace period carries it, so it stays below that.
const DefaultCommitGrace = 4 * time.Second

// Transfer directions of quader_http_transfers_cut_total{direction}.
const (
	DirectionDownload = "download"
	DirectionUpload   = "upload"
)

// ServerConfig configures one listener.
type ServerConfig struct {
	// Name is "client" or "ops"; it appears in logs and errors.
	Name string
	// Addr is the listen address (server.listen, server.ops_listen). A missing
	// host binds every interface on IPv4 and IPv6.
	Addr    string
	Handler http.Handler
	// TLS serves the listener over TLS (R-ARCH-035); nil means plain HTTP.
	// Serve runs its reloader until the listener stops accepting.
	TLS *ListenerTLS
	Log *slog.Logger
	// ErrorLog receives net/http's own lines about a connection (a broken TLS handshake, an accept error); nil writes them to Log
	// at WARN. The Bastion's client listener writes a broken handshake at DEBUG without the peer's address (bastion.md R-BAS-042, Q-OPS-493).
	ErrorLog *log.Logger

	ReadHeaderTimeout time.Duration
	IdleTimeout       time.Duration
	MaxHeaderBytes    int
	// MaxConnections is the most connections the listener holds open at once (Q-ARCH-1081); at the cap Accept waits until
	// one closes. A client listener gets ConnectionCap of its in-flight limit; zero is no cap (the ops listener, a scanner's).
	MaxConnections int
	// Budget bounds the connections of every client listener of the process together (Q-ARCH-40690); nil is no such bound. A listener
	// without a cap does not draw on it.
	Budget *ConnectionBudget
	// SendBuffer is the SO_SNDBUF of every accepted connection
	// (server.send_buffer); zero leaves the kernel's autotuning. It bounds what
	// the kernel holds of a response its client does not read (Q-ARCH-500).
	SendBuffer int
	// StallTimeout moves the read and write deadlines forward after every
	// successful chunk (server.transfer_stall_timeout); zero disables it.
	// http.Server.ReadTimeout and WriteTimeout stay 0, because they would cut long
	// transfers (R-ARCH-005).
	StallTimeout time.Duration

	// CommitGrace overrides DefaultCommitGrace.
	CommitGrace time.Duration
	// OnTransferCut is called once per request cut at the shutdown deadline, with
	// the direction (quader_http_transfers_cut_total).
	OnTransferCut func(direction string)
}

// Server is one HTTP listener with the lifecycle of R-ARCH-024: Bind, Serve,
// Shutdown.
type Server struct {
	cfg ServerConfig
	srv *http.Server
	ln  net.Listener

	mu     sync.Mutex
	active map[*activeRequest]struct{}
	// flushing holds the requests that have returned from their handler but whose
	// response net/http has not yet written: the connection turns idle or closes
	// once it has. Cutting a committing one before that would lose the answer of a
	// commit that went through; any other is a cut request like one whose handler
	// runs (Q-ARCH-150080). An HTTP/1 request is held under its connection, which
	// its next state change removes. An HTTP/2 handler runs on its own goroutine
	// and the connection serves other streams, so nothing says when a response is
	// out: a committing request is held under itself, released after h2FlushWindow
	// (CR2-2), and another one is not held.
	flushing map[any]*activeRequest
	// phase is where the shutdown is; lingering holds the connections that closed
	// while it was draining with bytes the peer has not acknowledged (linger.go).
	phase     atomic.Int32
	lingering map[*lingerConn]*held
	// heldConns and heldBytes count what the shutdown held open (for the log).
	heldConns, heldBytes int
	heldSince            time.Time
	// queue reads a connection's send queue (readQueue) and stall ends a hold that
	// makes no progress (lingerStall); a test replaces both.
	queue func(*net.TCPConn) (sendQueue, bool)
	stall time.Duration
	// idle holds the idle connections, oldest first; capWake tells the connection cap that one turned idle (conncap.go).
	idle    idleConns
	capWake func()
}

// h2FlushWindow is how long a committing HTTP/2 request counts as flushing after
// its handler returned: the time the serve loop needs to put the response
// frames on the wire.
const h2FlushWindow = 250 * time.Millisecond

// activeRequest is one request between its first and its last byte.
type activeRequest struct {
	// conn is the connection of an HTTP/1 request, nil for another. hijacked says that its handler took the connection over, whose
	// states the server no longer sees; the server's mutex guards it.
	conn     net.Conn
	hijacked bool
	hasBody  bool
	bodyDone atomic.Bool
	// committing is set by BeginCommit: the handler announced that it stores or
	// commits now.
	committing atomic.Bool
}

// inCommit reports whether the request is past the point where cutting it
// would leave the client unsure of the outcome: the handler said so through
// BeginCommit, or, as the fallback, the whole body has arrived.
func (a *activeRequest) inCommit() bool {
	return a.committing.Load() || (a.hasBody && a.bodyDone.Load())
}

type (
	ctxKeyActive struct{}
	ctxKeyConn   struct{}
)

// connState drops a connection from the flushing set once its response is out, and keeps the idle connections in the order
// they turned idle on a listener with a connection cap, which closes the oldest of them (Q-ARCH-1081).
func (s *Server) connState(c net.Conn, st http.ConnState) {
	capped := s.capWake != nil
	s.mu.Lock()
	switch st {
	case http.StateIdle:
		delete(s.flushing, c)
		if capped {
			s.idle.add(c)
		}
	case http.StateClosed, http.StateHijacked:
		delete(s.flushing, c)
		s.idle.remove(c)
		if st == http.StateHijacked {
			for a := range s.active { // the handler that takes it over runs
				a.hijacked = a.hijacked || a.conn == c
			}
		}
	case http.StateActive:
		s.idle.remove(c)
	}
	s.mu.Unlock()
	if st == http.StateIdle && capped {
		s.capWake()
	}
}

// BeginCommit marks the request of ctx as committing: from now on the shutdown
// lets it run past the deadline for the commit grace instead of cutting it
// (R-ARCH-024 step 5). A handler calls it right before the step that must not be
// interrupted, such as the metadata commit of an upload. Without the call the
// arrival of the complete request body is the signal. Outside a request it does
// nothing.
func BeginCommit(ctx context.Context) {
	if a, ok := ctx.Value(ctxKeyActive{}).(*activeRequest); ok {
		a.committing.Store(true)
	}
}

func (a *activeRequest) direction() string {
	if a.hasBody {
		return DirectionUpload
	}
	return DirectionDownload
}

// NewServer prepares a listener; nothing is bound yet.
func NewServer(cfg ServerConfig) (*Server, error) {
	if cfg.Log == nil {
		cfg.Log = slog.New(slog.DiscardHandler)
	}
	if cfg.CommitGrace == 0 {
		cfg.CommitGrace = DefaultCommitGrace
	}
	errLog := cfg.ErrorLog
	if errLog == nil {
		errLog = slog.NewLogLogger(cfg.Log.Handler(), slog.LevelWarn)
	}
	s := &Server{
		cfg: cfg, active: map[*activeRequest]struct{}{}, flushing: map[any]*activeRequest{}, lingering: map[*lingerConn]*held{},
		queue: readQueue, stall: lingerStall,
	}
	s.srv = &http.Server{
		Handler:           s.track(cfg.Handler),
		ReadHeaderTimeout: cfg.ReadHeaderTimeout,
		IdleTimeout:       cfg.IdleTimeout,
		MaxHeaderBytes:    cfg.MaxHeaderBytes,
		ErrorLog:          cfg.TLS.countRefusals(errLog),
		ConnContext: func(ctx context.Context, c net.Conn) context.Context {
			return context.WithValue(ctx, ctxKeyConn{}, c)
		},
		ConnState: s.connState,
	}
	if d := cfg.StallTimeout; d > 0 {
		// The deadline of a stream ends the stream alone (stallWriter); a connection that takes no byte is closed after the same time.
		s.srv.HTTP2 = &http.HTTP2Config{WriteByteTimeout: d}
	}
	if cfg.TLS != nil {
		s.srv.TLSConfig = cfg.TLS.base
	}
	return s, nil
}

// Bind opens the listening socket. After it returns, connections queue in the
// kernel; Serve starts accepting them.
func (s *Server) Bind() error {
	ln, err := (&net.ListenConfig{}).Listen(context.Background(), "tcp", s.cfg.Addr)
	if err != nil {
		return fmt.Errorf("%s listener: %w", s.cfg.Name, err)
	}
	s.ln = &lingerListener{Listener: ln, s: s}
	if n := s.cfg.MaxConnections; n > 0 {
		cl := newCapListener(s.ln, n, s.cfg.Budget, s.cfg.Name, s.cfg.Log, s.closeOldestIdle)
		s.capWake, s.ln = cl.turnedIdle, cl
	}
	return nil
}

// Addr returns the bound address; nil before Bind.
func (s *Server) Addr() net.Addr {
	if s.ln == nil {
		return nil
	}
	return s.ln.Addr()
}

// MaxConnections returns the listener's connection cap; zero is none.
func (s *Server) MaxConnections() int { return s.cfg.MaxConnections }

// Serve accepts connections until Shutdown or Close. A normal stop returns nil.
func (s *Server) Serve() error {
	if s.ln == nil {
		return fmt.Errorf("%s listener: Serve before Bind", s.cfg.Name)
	}
	var err error
	if s.cfg.TLS != nil {
		// The reloader runs while the listener accepts: after Shutdown starts no
		// new handshake happens, and the open connections keep what they have.
		ctx, cancel := context.WithCancel(context.Background())
		done := make(chan struct{})
		go func() {
			defer close(done)
			s.cfg.TLS.Run(ctx)
		}()
		err = s.srv.ServeTLS(s.ln, "", "")
		cancel()
		<-done // CR2-9: nothing outlives Serve
	} else {
		err = s.srv.Serve(s.ln)
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// OnShutdown registers a function that runs when Shutdown starts, before it
// waits for connections to become idle. A long-lived stream ends itself here,
// because Shutdown never ends one (R-ARCH-024 step 3).
func (s *Server) OnShutdown(f func()) { s.srv.RegisterOnShutdown(f) }

// Active returns the number of requests in flight.
func (s *Server) Active() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	return len(s.active)
}

// ErrCut is wrapped by the error Shutdown returns when requests were still
// running at the deadline, or their answers were not yet written, and were cut.
var ErrCut = errors.New("requests cut at the shutdown deadline")

// Shutdown stops accepting, closes idle connections, sends GOAWAY on HTTP/2 and
// waits for in-flight requests until ctx ends. At the deadline it cuts what is
// still running by closing the connections (Q-ARCH-18), with one exception: a
// request that is committing (BeginCommit, or whose body has arrived completely)
// runs on for at most CommitGrace and never past the commitBy of ShutdownBy. The
// cut requests are counted through OnTransferCut, over HTTP/1 also one whose
// handler has returned and whose last bytes are not yet written. The error is nil
// when everything finished in time.
func (s *Server) Shutdown(ctx context.Context) error {
	by := time.Now().Add(s.cfg.CommitGrace)
	if d, ok := ctx.Deadline(); ok {
		by = d.Add(s.cfg.CommitGrace)
	}
	return s.ShutdownBy(ctx, by)
}

// ShutdownBy is Shutdown with an absolute bound for the commit grace: requests
// that are committing at the deadline of ctx run on until commitBy at most, and
// never longer than CommitGrace after the deadline. The caller derives commitBy
// from the one exit deadline of the process, so the grace cannot push the exit
// past the kubelet's kill.
//
// Over HTTP/2 a request counts as finished when its handler has returned: the
// server does not learn when the last frame of a stream is out, and a request
// held for a time would count answers that arrived whole (Q-ARCH-150080).
func (s *Server) ShutdownBy(ctx context.Context, commitBy time.Time) error {
	s.phase.Store(int32(phaseDraining))
	err := s.srv.Shutdown(ctx)
	if err == nil {
		s.lingerOut(commitBy)
		return nil
	}
	s.waitCommits(commitBy)
	// From here every connection that closes is reset: the peer of a cut transfer
	// learns of the end now, not when its own timeout fires.
	s.phase.Store(int32(phaseCutting))
	cut := s.cutAll()
	_ = s.srv.Close()
	s.lingerOut(commitBy)
	if cut == 0 {
		return nil
	}
	return fmt.Errorf("%s listener: %d request(s) cut: %w: %w", s.cfg.Name, cut, ErrCut, err)
}

// lingerOut holds the connections that closed with a send queue while their peers
// take the bytes, at most until by, and logs how each hold ended (linger.go).
func (s *Server) lingerOut(by time.Time) {
	ends := s.flushLingering(by)
	s.mu.Lock()
	conns, bytes, since := s.heldConns, s.heldBytes, s.heldSince
	s.mu.Unlock()
	if conns > 0 {
		s.cfg.Log.Info("connections held open until the peer acknowledged their last bytes",
			"connections", conns, "unacknowledged_bytes", bytes, "waited", time.Since(since).Round(time.Millisecond).String(),
			"acknowledged", ends.acknowledged, "closed_by_peer", ends.closedByPeer,
			"reset_stalled", ends.stalled, "reset_at_bound", ends.atBound)
	}
}

// Close closes the listener and every connection at once.
func (s *Server) Close() error { return s.srv.Close() }

// waitCommits gives committing requests until the earlier of commitBy and
// CommitGrace from now.
func (s *Server) waitCommits(commitBy time.Time) {
	deadline := time.Now().Add(s.cfg.CommitGrace)
	if commitBy.Before(deadline) {
		deadline = commitBy
	}
	for time.Now().Before(deadline) {
		if !s.anyCommitting() {
			return
		}
		time.Sleep(10 * time.Millisecond)
	}
}

func (s *Server) anyCommitting() bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for a := range s.active {
		if a.inCommit() {
			return true
		}
	}
	for _, a := range s.flushing {
		if a.inCommit() {
			return true
		}
	}
	return false
}

// cutAll counts the requests that are about to be cut: those whose handler runs, and those of an HTTP/1 connection that still writes the
// end of their answer.
func (s *Server) cutAll() int {
	s.mu.Lock()
	defer s.mu.Unlock()
	cut := 0
	count := func(a *activeRequest) {
		cut++
		if s.cfg.OnTransferCut != nil {
			s.cfg.OnTransferCut(a.direction())
		}
	}
	for a := range s.active {
		count(a)
	}
	for _, a := range s.flushing {
		if a.conn != nil {
			count(a)
		}
	}
	return cut
}

// track is the outermost handler: it registers the request for the shutdown
// accounting and implements the stall deadlines of R-ARCH-005.
func (s *Server) track(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		a := &activeRequest{hasBody: r.Body != nil && r.Body != http.NoBody && r.ContentLength != 0}
		if r.ProtoMajor < 2 {
			a.conn, _ = r.Context().Value(ctxKeyConn{}).(net.Conn)
		}
		r = r.WithContext(context.WithValue(r.Context(), ctxKeyActive{}, a))
		s.mu.Lock()
		s.active[a] = struct{}{}
		s.mu.Unlock()
		defer func() {
			s.mu.Lock()
			s.holdFlushing(r.Context(), a)
			delete(s.active, a)
			s.mu.Unlock()
		}()

		extend, release := func() {}, func() {}
		if d := s.cfg.StallTimeout; d > 0 {
			rc := http.NewResponseController(w)
			extend = func() {
				t := time.Now().Add(d)
				_ = rc.SetReadDeadline(t)
				_ = rc.SetWriteDeadline(t)
			}
			// The deadlines only bound a peer that stops moving bytes. While the server works
			// without moving any (an upload's commit after the last body byte, an upstream fetch
			// before the first response byte) no deadline may run: net/http watches the
			// connection in the background once the body is complete, and a read deadline that
			// expires there cancels the request context (F-91). Over HTTP/2 the write deadline is a
			// running timer of the stream that resets it when it fires, so the release clears both;
			// stallWriter arms a fresh write deadline before every write.
			release = func() {
				_ = rc.SetReadDeadline(time.Time{})
				_ = rc.SetWriteDeadline(time.Time{})
			}
			if a.hasBody {
				extend() // waiting for the first body chunk
			}
			// net/http resets the read deadline itself before it reads the next request, and
			// it relies on ours while it drains an unread body after the handler returned.
			// What net/http still has buffered when the handler returns (a whole small response,
			// the last kilobytes of a large one) is written after this deferred call, so the
			// write deadline is armed for it instead of cleared: a client that never reads is
			// cut after one stall timeout, not held for as long as its kernel answers probes.
			defer func() { _ = rc.SetWriteDeadline(time.Now().Add(d)) }()
		}
		raw := r.Body
		if a.hasBody {
			r.Body = &trackedBody{ReadCloser: r.Body, a: a, extend: extend, release: release}
		}
		sw := &stallWriter{ResponseWriter: w, stall: s.cfg.StallTimeout}
		next.ServeHTTP(sw, r)
		if a.hasBody && !a.bodyDone.Load() {
			settleUnreadBody(sw, r, raw)
		}
	})
}

// holdFlushing keeps a request that is about to return in the flushing set until
// its response is out. A request whose context is already done lost its client
// (closed connection, reset stream): no response will be delivered. A connection
// its handler took over is no longer the server's. The caller holds s.mu.
func (s *Server) holdFlushing(ctx context.Context, a *activeRequest) {
	switch {
	case ctx.Err() != nil:
	case a.conn != nil:
		if !a.hijacked {
			s.flushing[a.conn] = a
		}
	case a.inCommit():
		s.flushing[a] = a
		time.AfterFunc(h2FlushWindow, func() {
			s.mu.Lock()
			delete(s.flushing, a)
			s.mu.Unlock()
		})
	}
}

// trackedBody notes the end of the request body, moves the stall deadlines after
// every chunk and releases the read deadline when the body is complete.
type trackedBody struct {
	io.ReadCloser
	a       *activeRequest
	extend  func()
	release func()
}

func (b *trackedBody) Read(p []byte) (int, error) {
	n, err := b.ReadCloser.Read(p)
	if n > 0 {
		b.extend()
	}
	if errors.Is(err, io.EOF) {
		b.a.bodyDone.Store(true)
		b.release()
	}
	return n, err
}

// stallWriter bounds each write to the client and nothing between two writes: it arms the write deadline before a write and clears it
// once the bytes were taken. Over HTTP/2 the deadline is a running timer of the stream, which would end a response whose next bytes the
// server is still waiting for. What net/http keeps of a write goes out with the next one or with the handler's return, both armed.
type stallWriter struct {
	http.ResponseWriter
	stall time.Duration // the server's bound for a write, zero for none
	own   time.Time     // the deadline the handler set for its next write, zero for none
}

// SetWriteDeadline implements the method of http.ResponseController: the deadline counts for the next write, where it is earlier than the
// server's own.
func (w *stallWriter) SetWriteDeadline(t time.Time) error {
	w.own = t
	return nil
}

// arm sets the deadline of the write that follows and returns what clears it.
func (w *stallWriter) arm() (taken func()) {
	until := w.own
	w.own = time.Time{}
	if w.stall > 0 {
		if t := time.Now().Add(w.stall); until.IsZero() || t.Before(until) {
			until = t
		}
	}
	if until.IsZero() {
		return func() {}
	}
	rc := http.NewResponseController(w.ResponseWriter)
	_ = rc.SetWriteDeadline(until)
	return func() { _ = rc.SetWriteDeadline(time.Time{}) }
}

func (w *stallWriter) Write(p []byte) (int, error) {
	taken := w.arm()
	n, err := w.ResponseWriter.Write(p)
	if err == nil {
		taken()
	}
	return n, err
}

// Flush implements http.Flusher.
func (w *stallWriter) Flush() { _ = w.FlushError() }

// FlushError implements the method of http.ResponseController.
func (w *stallWriter) FlushError() error {
	taken := w.arm()
	err := http.NewResponseController(w.ResponseWriter).Flush()
	if err == nil {
		taken()
	}
	return err
}

// Unwrap returns the wrapped writer for http.ResponseController.
func (w *stallWriter) Unwrap() http.ResponseWriter { return w.ResponseWriter }
