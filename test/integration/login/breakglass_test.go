//go:build integration

package login

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/guided-traffic/quader/internal/audit"
	"github.com/guided-traffic/quader/internal/auth/session"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

const (
	bgPassword = "break-glass-dev-password-1"
	bgRotated  = "break-glass-rotated-password-2"
)

// breakGlassEnv is an environment whose replicas run the break-glass account
// with a plaintext password file.
func breakGlassEnv(t *testing.T, replicas int, mut func(*config.AuthBreakGlass)) (*env, config.Auth, string) {
	t.Helper()
	return breakGlassOn(t, newEnv(t), replicas, mut)
}

// breakGlassOn starts the replicas of e with the break-glass account on a plaintext password file.
func breakGlassOn(t *testing.T, e *env, replicas int, mut func(*config.AuthBreakGlass)) (*env, config.Auth, string) {
	t.Helper()
	auth := e.defaultAuth()
	pwFile := filepath.Join(t.TempDir(), "password")
	writeFile(t, pwFile, bgPassword+"\n")
	auth.BreakGlass.Enabled, auth.BreakGlass.PasswordFile = true, pwFile
	if mut != nil {
		mut(&auth.BreakGlass)
	}
	e.start(replicas, auth)
	return e, auth, pwFile
}

func (b *browser) localLogin(user, password string) (answer, string) {
	b.t.Helper()
	body, _ := json.Marshal(map[string]string{"username": user, "password": password})
	return b.post("/auth/local/login", string(body), nil)
}

func TestR_AUTH_014_BreakGlass(t *testing.T) {
	e, _, _ := breakGlassEnv(t, 3, nil)

	t.Run("R-AUTH-014 the local form signs in with 204 and the session cookies; the session is break-glass on every replica", func(t *testing.T) {
		e := e.at(t)
		b := e.browser()
		resp, body := b.localLogin("admin", bgPassword)
		if resp.StatusCode != http.StatusNoContent || b.cookie(session.CookieSession) == "" || b.cookie(session.CookieCSRF) == "" {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		for range 3 {
			if code, m := b.whoami(); code != 200 || m["kind"] != "break_glass" || m["name"] != "admin" {
				t.Fatalf("whoami %d %v", code, m)
			}
		}
		evs := e.audit.events(audit.EventAuthBreakGlassLogin)
		// R-AUTH-041: a sign-in with the break-glass account is recorded as a warning, never as a success.
		if len(evs) != 1 || evs[0].Outcome != audit.Warning || evs[0].Actor.Kind != "break_glass" {
			t.Fatalf("events %+v", evs)
		}
		// R-OPS-016: its sign-out names the local administrator, not a user without a name.
		again := e.browser()
		if resp, body := again.localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
		if resp, body := again.post("/auth/logout", "", nil); resp.StatusCode != http.StatusOK {
			t.Fatalf("logout: %d %s", resp.StatusCode, body)
		}
		if out := e.audit.events(audit.EventAuthLogout); len(out) != 1 || out[0].Actor.Kind != "break_glass" || out[0].Actor.Name != "admin" {
			t.Fatalf("events %+v", out)
		}
	})

	t.Run("R-AUTH-014 no session of the local administrator is written for another method, and none of its method for a user", func(t *testing.T) {
		e := e.at(t)
		ctx := context.Background()
		var bg, user string
		if err := e.admin.QueryRow(ctx, `SELECT principal_id::text FROM app_user WHERE is_break_glass`).Scan(&bg); err != nil {
			t.Fatal(err)
		}
		if err := e.admin.QueryRow(ctx, `INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), 'user', 'nina') RETURNING id::text`).Scan(&user); err != nil {
			t.Fatal(err)
		}
		if _, err := e.admin.Exec(ctx, `INSERT INTO app_user (principal_id, origin) VALUES ($1::uuid, 'admin')`, user); err != nil {
			t.Fatal(err)
		}
		for _, n := range []session.NewSession{{PrincipalID: bg, ProviderID: "corp"}, {PrincipalID: user, BreakGlass: true}} {
			if _, err := e.replicas[0].sessions.Create(ctx, n); !errors.Is(err, session.ErrOtherMethod) {
				t.Errorf("Create(%+v): %v", n, err)
			}
		}
	})

	t.Run("R-AUTH-014 R-AUTH-012 a local login from another origin is refused", func(t *testing.T) {
		e := e.at(t)
		b := e.browser()
		body, _ := json.Marshal(map[string]string{"username": "admin", "password": bgPassword})
		resp, _ := b.post("/auth/local/login", string(body), map[string]string{"Origin": "https://evil.test"})
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("%d", resp.StatusCode)
		}
	})

	t.Run("R-AUTH-020 a service account name with its token as password gets 401 invalid_credentials", func(t *testing.T) {
		e := e.at(t)
		resp, body := e.browser().localLogin("sa:ci-bot", "qdr_sat_0000000000000000000000000000000000000000000000000")
		if resp.StatusCode != http.StatusUnauthorized || !strings.Contains(body, "invalid_credentials") {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
	})

	t.Run("R-AUTH-038 five wrong passwords across replicas lock the account on all; the right one then gets 429", func(t *testing.T) {
		e := e.at(t)
		// The failure above counts too.
		for i := range 4 {
			resp, body := e.browser().localLogin("admin", "wrong-password-"+strconv.Itoa(i))
			if resp.StatusCode != http.StatusUnauthorized {
				t.Fatalf("attempt %d: %d %s", i, resp.StatusCode, body)
			}
		}
		for range 3 {
			resp, body := e.browser().localLogin("admin", bgPassword)
			if resp.StatusCode != http.StatusTooManyRequests || !strings.Contains(body, "break_glass_locked") || resp.Header.Get("Retry-After") == "" {
				t.Fatalf("locked: %d %s", resp.StatusCode, body)
			}
		}
		if evs := e.audit.events(audit.EventAuthBreakGlassLocked); len(evs) != 1 || evs[0].Outcome != audit.Warning {
			t.Fatalf("auth.breakglass.locked events = %+v, want one warning", evs)
		}
	})

	bin := testenv.QuaderBinary(t)
	cfgEnv := adminEnvFor(t, e)

	t.Run("R-AUTH-015 quader admin break-glass status shows the lock and the live sessions", func(t *testing.T) {
		code, out, errOut := runQuader(t, bin, cfgEnv, "admin", "break-glass", "status")
		var st struct {
			Enabled      bool    `json:"enabled"`
			LockedUntil  *string `json:"lockedUntil"`
			LiveSessions int64   `json:"liveSessions"`
		}
		if code != 0 || json.Unmarshal([]byte(out), &st) != nil || st.LockedUntil == nil || st.LiveSessions != 1 {
			t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
		}
	})

	t.Run("R-AUTH-015 quader admin break-glass unlock clears the lock at once on every replica", func(t *testing.T) {
		e := e.at(t)
		if code, out, errOut := runQuader(t, bin, cfgEnv, "admin", "break-glass", "unlock"); code != 0 || !strings.Contains(out, "unlocked") {
			t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
		}
		for range 3 {
			if resp, body := e.browser().localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
				t.Fatalf("after unlock: %d %s", resp.StatusCode, body)
			}
		}
	})

	t.Run("R-AUTH-015 break-glass end-sessions ends every break-glass session on every replica", func(t *testing.T) {
		e := e.at(t)
		b := e.browser()
		if resp, _ := b.localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
			t.Fatal("login")
		}
		if code, out, errOut := runQuader(t, bin, cfgEnv, "admin", "break-glass", "end-sessions"); code != 0 {
			t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
		}
		if !eventually(t, 2*time.Second, func() bool {
			for range 3 {
				if code, _ := b.whoami(); code != http.StatusUnauthorized {
					return false
				}
			}
			return true
		}) {
			t.Fatal("a break-glass session survived end-sessions")
		}
		var n int
		if err := connect(t, e.cfg.Name).QueryRow(context.Background(),
			`SELECT count(*) FROM `+schemaName+`.audit_event WHERE action = $1 AND details->>'reason' = 'revoked'`, audit.EventAuthSessionEnded).Scan(&n); err != nil || n == 0 {
			t.Fatalf("auth.session.ended events with reason revoked: %d, %v", n, err)
		}
	})

	t.Run("R-AUTH-015 sessions end --all ends every session in batches", func(t *testing.T) {
		e := e.at(t)
		b := e.browser()
		b.mustLogin("corp")
		if code, out, errOut := runQuader(t, bin, cfgEnv, "admin", "sessions", "end", "--all"); code != 0 || !strings.Contains(out, "sessions ended") {
			t.Fatalf("exit %d\n%s\n%s", code, out, errOut)
		}
		if !eventually(t, 2*time.Second, func() bool { code, _ := b.whoami(); return code == http.StatusUnauthorized }) {
			t.Fatal("the session survived")
		}
	})
}

// TestR_AUTH_014_ARotationARunningReplicaNotices: a running replica sees its file change and records the new password, which ends
// the session of the old one (Q-AUTH-610). No rotation hold follows: that replica signs in with the new password at once, and a
// replica that has not looked at its file yet refuses with Retry-After check_interval, and its settings status says superseded,
// until it has. Two replicas with the management API, two 30-byte password files.
func TestR_AUTH_014_ARotationARunningReplicaNotices(t *testing.T) {
	e, _, pwFile := breakGlassOn(t, apiEnv(t, nil), 2, nil)
	a, other := e.replicas[0], e.replicas[1]
	open := e.browser()
	if resp, body := open.localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("login: %d %s", resp.StatusCode, body)
	}
	fresh := e.browser()
	// passwordStatus is the settings status of the break-glass password as replica i answers it, read with fresh's session.
	passwordStatus := func(i int) string {
		t.Helper()
		e.next.Store(uint64(i))
		resp, body := fresh.get(e.baseURL + "/api/v1/settings/auth")
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("GET /api/v1/settings/auth on replica %d: %d %s", i, resp.StatusCode, body)
		}
		bg, _ := jsonOf(t, body)["status"].(map[string]any)["breakGlass"].(map[string]any)
		s, _ := bg["passwordStatus"].(string)
		return s
	}

	t.Run("R-AUTH-014 the replica that notices the rotation signs in with the new password at once and the earlier session ends on every replica", func(t *testing.T) {
		fresh := fresh.at(t)
		open := open.at(t)
		time.Sleep(10 * time.Millisecond)
		writeFile(t, pwFile, bgRotated+"\n")
		if err := a.login.BreakGlass().CheckRotation(context.Background()); err != nil {
			t.Fatal(err)
		}
		e.next.Store(0)
		if resp, body := fresh.localLogin("admin", bgRotated); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("new password on the replica that noticed: %d %s; a rotation must not hold the sign-in back", resp.StatusCode, body)
		}
		if !eventually(t, 2*time.Second, func() bool {
			for i := range 2 {
				e.next.Store(uint64(i))
				if code, _ := open.whoami(); code != http.StatusUnauthorized {
					return false
				}
			}
			return true
		}) {
			t.Fatal("the session opened with the old password survived the rotation")
		}
	})

	t.Run("R-AUTH-014 R-AUTH-040 the replica that has not looked at its file refuses with Retry-After check_interval and says superseded until it has; then only the new password works", func(t *testing.T) {
		e := e.at(t)
		if s0, s1 := passwordStatus(0), passwordStatus(1); s0 != "ok" || s1 != "superseded" {
			t.Fatalf("passwordStatus: replica with the new file %q, replica with the old file %q; want ok and superseded", s0, s1)
		}
		for _, pw := range []string{bgPassword, bgRotated} {
			e.next.Store(1)
			resp, body := e.browser().localLogin("admin", pw)
			if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "break_glass_rotating") || resp.Header.Get("Retry-After") != "3600" {
				t.Fatalf("%d %s (Retry-After %q, want check_interval)", resp.StatusCode, body, resp.Header.Get("Retry-After"))
			}
		}
		if err := other.login.BreakGlass().CheckRotation(context.Background()); err != nil {
			t.Fatal(err)
		}
		if s := passwordStatus(1); s != "ok" {
			t.Fatalf("passwordStatus after the replica read the new file: %q, want ok", s)
		}
		e.next.Store(1)
		if resp, body := e.browser().localLogin("admin", bgRotated); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("new password: %d %s", resp.StatusCode, body)
		}
		e.next.Store(1)
		if resp, body := e.browser().localLogin("admin", bgPassword); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("old password: %d %s", resp.StatusCode, body)
		}
	})
}

// TestR_AUTH_014_ARotationNoRunningReplicaNotices: a rollout replaces the replica of the old Secret before it looks at its file
// (Q-AUTH-610). The replica that starts with the new file records it, which ends the session of the old password; a replica that
// still mounts the old file refuses the local login, also one that starts later.
// Two to three replicas, two 30-byte password files.
func TestR_AUTH_014_ARotationNoRunningReplicaNotices(t *testing.T) {
	e, auth, _ := breakGlassEnv(t, 1, nil)
	old := e.browser()
	if resp, body := old.localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("login: %d %s", resp.StatusCode, body)
	}
	rotated := auth
	rotated.BreakGlass.PasswordFile = filepath.Join(t.TempDir(), "password")
	writeFile(t, rotated.BreakGlass.PasswordFile, bgRotated+"\n")
	e.addReplica("web-rotated", rotated) // the second replica; the first never looks at its file again (check_interval 1 h)

	t.Run("R-AUTH-014 the replica that starts with the new file ends the session of the old password on every replica", func(t *testing.T) {
		old := old.at(t)
		if !eventually(t, 2*time.Second, func() bool {
			for i := range 2 {
				e.next.Store(uint64(i))
				if code, _ := old.whoami(); code != http.StatusUnauthorized {
					return false
				}
			}
			return true
		}) {
			t.Fatal("the session opened with the old password survived the rollout")
		}
		var reason string
		if err := e.admin.QueryRow(context.Background(),
			`SELECT end_reason FROM ui_session WHERE auth_method = 'break_glass' AND break_glass_generation = 1`).Scan(&reason); err != nil || reason != session.EndPasswordChanged {
			t.Fatalf("end reason %q, %v", reason, err)
		}
	})

	t.Run("R-AUTH-014 the replica with the old file refuses the local login with 503 break_glass_rotating", func(t *testing.T) {
		e := e.at(t)
		for _, pw := range []string{bgPassword, bgRotated} {
			e.next.Store(0)
			resp, body := e.browser().localLogin("admin", pw)
			if resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "break_glass_rotating") || resp.Header.Get("Retry-After") != "3600" {
				t.Fatalf("%d %s (Retry-After %q, want check_interval)", resp.StatusCode, body, resp.Header.Get("Retry-After"))
			}
		}
	})

	fresh := e.browser()
	t.Run("R-AUTH-014 the replica with the new file signs in with the new password only", func(t *testing.T) {
		e := e.at(t)
		fresh := fresh.at(t)
		e.next.Store(1)
		if resp, body := fresh.localLogin("admin", bgRotated); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("new password: %d %s", resp.StatusCode, body)
		}
		e.next.Store(1)
		if resp, body := e.browser().localLogin("admin", bgPassword); resp.StatusCode != http.StatusUnauthorized {
			t.Fatalf("old password: %d %s", resp.StatusCode, body)
		}
	})

	t.Run("R-AUTH-014 a replica that starts later with the old file refuses too and ends nothing; the new session holds on every replica", func(t *testing.T) {
		e := e.at(t)
		fresh := fresh.at(t)
		e.addReplica("web-late", auth) // the third replica, on a node whose kubelet still delivers the old Secret
		e.next.Store(2)
		if resp, body := e.browser().localLogin("admin", bgPassword); resp.StatusCode != http.StatusServiceUnavailable || !strings.Contains(body, "break_glass_rotating") {
			t.Fatalf("late replica: %d %s", resp.StatusCode, body)
		}
		for i := range 3 {
			e.next.Store(uint64(i))
			if code, m := fresh.whoami(); code != http.StatusOK || m["kind"] != "break_glass" {
				t.Fatalf("replica %d: whoami %d %v", i, code, m)
			}
		}
		var n, newest int64
		if err := e.admin.QueryRow(context.Background(), `SELECT count(*), max(generation) FROM break_glass_password`).Scan(&n, &newest); err != nil || n != 2 || newest != 2 {
			t.Fatalf("recorded passwords %d, newest %d, %v", n, newest, err)
		}
	})
}

func TestR_AUTH_014_DisabledAccount(t *testing.T) {
	e, auth, _ := breakGlassEnv(t, 1, nil)
	b := e.browser()
	if resp, body := b.localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
		t.Fatalf("login: %d %s", resp.StatusCode, body)
	}
	t.Run("R-AUTH-014 a replica with the account disabled rejects a break-glass session another replica opened and ends it", func(t *testing.T) {
		e := e.at(t)
		b := b.at(t)
		disabled := auth
		disabled.BreakGlass.Enabled = false
		// A replica of the rollout of enabled: false; its start ends the remaining sessions.
		e.addReplica("web-disabled", disabled)
		for range 2 {
			if code, _ := b.whoami(); code != http.StatusUnauthorized {
				t.Fatalf("break-glass session accepted: %d", code)
			}
		}
		var live int
		if err := e.admin.QueryRow(context.Background(), `SELECT count(*) FROM ui_session WHERE auth_method = 'break_glass' AND ended_at IS NULL`).Scan(&live); err != nil || live != 0 {
			t.Fatalf("live break-glass sessions %d, %v", live, err)
		}
	})
	t.Run("R-AUTH-014 a session a still-enabled replica opens during the rollout is ended on its next request to an updated one", func(t *testing.T) {
		e := e.at(t)
		late := e.browser()
		e.next.Store(0) // the enabled replica answers the login
		if resp, body := late.localLogin("admin", bgPassword); resp.StatusCode != http.StatusNoContent {
			t.Fatalf("login on the enabled replica: %d %s", resp.StatusCode, body)
		}
		e.next.Store(1) // the disabled replica answers whoami
		if code, _ := late.whoami(); code != http.StatusUnauthorized {
			t.Fatalf("the disabled replica accepted the session: %d", code)
		}
		e.next.Store(0)
		if code, _ := late.whoami(); code != http.StatusUnauthorized {
			t.Fatalf("the session was not ended: %d", code)
		}
	})

	t.Run("R-AUTH-014 the local login of a disabled replica answers 403 local_login_disabled", func(t *testing.T) {
		e := e.at(t)
		e.next.Store(1) // the disabled replica is the second
		resp, body := e.browser().localLogin("admin", bgPassword)
		if resp.StatusCode != http.StatusForbidden || !strings.Contains(body, "local_login_disabled") {
			t.Fatalf("%d %s", resp.StatusCode, body)
		}
	})
}

// adminEnvFor is the environment of a quader admin command against the test's
// database: the pod's configuration, here as variables.
func adminEnvFor(t *testing.T, e *env) []string {
	t.Helper()
	return []string{
		"QUADER_DATABASE_HOST=" + e.cfg.Host, "QUADER_DATABASE_PORT=" + strconv.Itoa(e.cfg.Port), "QUADER_DATABASE_NAME=" + e.cfg.Name,
		"QUADER_DATABASE_USERNAME_FILE=" + e.cfg.UsernameFile, "QUADER_DATABASE_PASSWORD_FILE=" + e.cfg.PasswordFile,
		"QUADER_DATABASE_SSL_MODE=verify-full", "QUADER_DATABASE_SSL_ROOT_CERT_FILE=" + testenv.CAFile(t),
		"QUADER_DATABASE_PREFLIGHT_ALLOW_SUPERUSER=true", "QUADER_LOG_LEVEL=warn",
	}
}

func runQuader(t *testing.T, bin string, env []string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	return runQuaderStdin(t, bin, env, "", args...)
}

// runQuaderStdin is runQuader with standard input.
func runQuaderStdin(t *testing.T, bin string, env []string, stdin string, args ...string) (code int, stdout, stderr string) {
	t.Helper()
	ctx, cancel := context.WithTimeout(context.Background(), 60*time.Second)
	defer cancel()
	cmd := exec.CommandContext(ctx, bin, args...)
	cmd.Env = testenv.ChildEnv(env...)
	cmd.Stdin = strings.NewReader(stdin)
	var o, e bytes.Buffer
	cmd.Stdout, cmd.Stderr = &o, &e
	err := cmd.Run()
	if ee, ok := err.(*exec.ExitError); ok { //nolint:errorlint // exec returns it unwrapped
		code = ee.ExitCode()
	} else if err != nil {
		t.Fatal(err)
	}
	return code, o.String(), e.String()
}

// TestR_AUTH_014_EveryStartNamesTheLocalAdministrator: the display name of the account is the product's name for it, written again
// by every replica that starts, so a row written under an earlier name reads the current one after an upgrade. One replica, then a
// second; one row.
func TestR_AUTH_014_EveryStartNamesTheLocalAdministrator(t *testing.T) {
	e, auth, _ := breakGlassEnv(t, 1, nil)
	ctx := context.Background()
	if _, err := e.admin.Exec(ctx, `UPDATE app_user SET display_name = 'Break-glass administrator' WHERE is_break_glass`); err != nil {
		t.Fatal(err)
	}
	e.addReplica("web-upgraded", auth)
	var name, fold string
	if err := e.admin.QueryRow(ctx, `SELECT display_name, coalesce(display_fold, '') FROM app_user WHERE is_break_glass`).Scan(&name, &fold); err != nil ||
		name != "Local administrator" || fold != "local administrator" {
		t.Fatalf("display name %q, folded %q, %v; want Local administrator", name, fold, err)
	}
}
