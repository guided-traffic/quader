package testenv

import (
	"context"
	"fmt"
	"strings"
	"sync"
	"time"

	"github.com/jackc/pgx/v5"
)

// The loss of the stack's own connection to PostgreSQL. The connection is not opened again: every statement after a loss fails, and a
// poll that swallows the error waited blind until its deadline. The first statement that meets the loss fails the stack's test with
// the cause, and WaitFor ends at once (Q-ARCH-1541). A restart of PostgreSQL ends every connection of the instance, so it is a finding
// about the server and never hidden behind a new connection.

// lostAdmin holds why a stack's connection was lost, by the name of the stack's test: WaitFor knows the test, not the stack.
var lostAdmin sync.Map

// lostAdminOf returns why the connection of the stack of the test name, or of a test above it, was lost; empty while it stands.
func lostAdminOf(name string) string {
	for {
		if why, ok := lostAdmin.Load(name); ok {
			return why.(string) //nolint:forcetypeassert // seen stores strings only
		}
		i := strings.LastIndexByte(name, '/')
		if i < 0 {
			return ""
		}
		name = name[:i]
	}
}

// serverStart tells one run of the server's processes from the next: the start of the checkpointer, which a restart of the container and
// a restart after a crashed child both renew. pg_postmaster_start_time() stays the same after a crash.
func serverStart(ctx context.Context, conn *pgx.Conn) (start string, err error) {
	err = conn.QueryRow(ctx, `SELECT to_char(backend_start AT TIME ZONE 'UTC', 'YYYY-MM-DD HH24:MI:SS.MS "UTC"')
		FROM pg_stat_activity WHERE backend_type = 'checkpointer'`).Scan(&start)
	return start, err
}

// seen passes on the error of a statement on the stack's connection and, when the connection is lost, fails the stack's test with the
// cause: once, and once in each later test of an area whose tests share the stack. The caller holds adminMu.
func (s *stackState) seen(err error) error {
	if err == nil || s.adminDone || !s.admin.IsClosed() {
		return err
	}
	why, name := s.loss(err), s.owner.Name()
	if _, told := lostAdmin.LoadOrStore(name, why); !told {
		s.lostIn = append(s.lostIn, name)
		s.owner.Errorf("%s", why)
	}
	return err
}

// loss is why the stack's connection was lost, asked of the server once.
func (s *stackState) loss(err error) string {
	if s.lost == "" {
		cfg := s.admin.Config()
		cfg.Database = "postgres" // the stack's own database may be gone with the server
		s.lost = lossCause(err, s.serverStart, func(ctx context.Context) (string, error) {
			conn, err := pgx.ConnectConfig(ctx, cfg)
			if err != nil {
				return "", err
			}
			defer func() { _ = conn.Close(ctx) }()
			return serverStart(ctx, conn)
		})
	}
	return s.lost
}

// lossCause says why the connection that met err was lost: it asks the server, which refuses connections while it recovers, for up to
// ten seconds when it started, and compares the answer with before.
func lossCause(err error, before string, ask func(context.Context) (string, error)) string {
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	lost := fmt.Sprintf("the test's connection to PostgreSQL was lost (%v): ", err)
	for {
		now, askErr := ask(ctx)
		switch {
		case askErr == nil && now != before:
			return lost + "PostgreSQL restarted during the test, its processes run since " + now + " and not since " + before +
				"; every connection of the instance ended, and the log of the stack's PostgreSQL container says why"
		case askErr == nil:
			return lost + "PostgreSQL did not restart, its processes run since " + now + "; something ended this connection"
		}
		select {
		case <-ctx.Done():
			return lost + "PostgreSQL has not answered since: " + askErr.Error()
		case <-time.After(100 * time.Millisecond):
		}
	}
}

// closeAdmin closes conn at the end of the test that opened it. A failed test asks the connection first: a restart nobody's statement
// met is then still named beside the failure.
func (s *stackState) closeAdmin(conn *pgx.Conn) {
	s.adminMu.Lock()
	defer s.adminMu.Unlock()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	if conn == s.admin {
		if s.owner.Failed() && s.lost == "" {
			if err := conn.Ping(ctx); err != nil && conn.IsClosed() {
				s.owner.Errorf("%s", s.loss(err))
			}
		}
		s.adminDone = true
		for _, name := range s.lostIn {
			lostAdmin.Delete(name)
		}
	}
	_ = conn.Close(ctx)
}
