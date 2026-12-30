package testenv

import (
	"context"
	"fmt"

	"github.com/jackc/pgx/v5"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/internal/auth/token"
)

// The seed writes rows straight into the installation's database, before the
// first replica starts, so that every replica builds its first grant index and
// snapshot with them. It writes what the production code stores (a token as the
// SHA-256 of its value, never the value, R-AUTH-022), so the requests of a test
// meet the real authentication stage and the real decision point; nothing here
// stands in for either.

// Person is a principal the seed created.
type Person struct {
	ID   string
	Name string
	Kind string // user, service_account or group
}

func (s *Stack) principal(kind, name string) Person {
	s.tb.Helper()
	id := s.Text("INSERT INTO principal (id, kind, name) VALUES (gen_random_uuid(), $1, $2) RETURNING id::text", kind, name)
	switch kind {
	case "user":
		s.Exec("INSERT INTO app_user (principal_id, origin) VALUES ($1::uuid, 'admin')", id)
	case "service_account":
		s.Exec("INSERT INTO service_account (principal_id) VALUES ($1::uuid)", id)
	case "group":
		s.Exec("INSERT INTO user_group (principal_id, origin) VALUES ($1::uuid, 'admin')", id)
	}
	return Person{ID: id, Name: name, Kind: kind}
}

// User creates a user and, for each name in groups, a member of that group (the
// group is created on first use).
func (s *Stack) User(name string, groups ...string) Person {
	s.tb.Helper()
	p := s.principal("user", name)
	for _, g := range groups {
		gid := s.Text("SELECT COALESCE((SELECT id::text FROM principal WHERE kind = 'group' AND name = $1), '')", g)
		if gid == "" {
			gid = s.principal("group", g).ID
		}
		s.Exec("INSERT INTO group_membership (group_id, member_id, source) VALUES ($1::uuid, $2::uuid, 'manual')", gid, p.ID)
	}
	return p
}

// ServiceAccount creates a service account.
func (s *Stack) ServiceAccount(name string) Person {
	s.tb.Helper()
	return s.principal("service_account", name)
}

// Bind gives a principal a built-in role (admin, security-admin, auditor,
// repository-admin, webhook-admin).
func (s *Stack) Bind(role string, p Person) {
	s.tb.Helper()
	s.Exec("INSERT INTO authz_role_binding (role, principal_id) VALUES ($1, $2::uuid)", role, p.ID)
}

// Token mints a token of the principal's kind (a PAT for a user, a SAT for a
// service account) with a scope and returns its value, the way token.Service
// stores one. A PAT expires in 30 days, beyond the expiry notice's period (auth.tokens.expiry_notice, 168 h): the task
// token-expiry-notice, which a new stack's first scheduler tick enqueues, finds no token to announce and holds no token's row
// while a test runs or its replica stops. A SAT does not expire. It and its technical token are written in one transaction, as the
// product writes them: the task token-cleanup deletes a technical token that has no secret.
func (s *Stack) Token(p Person, sc scope.Scope) string {
	s.tb.Helper()
	typ := token.TypePAT
	if p.Kind == "service_account" {
		typ = token.TypeSAT
	}
	raw, err := token.Generate(typ)
	if err != nil {
		s.tb.Fatal(err)
	}
	h := token.Hash(raw)
	expires := "now() + interval '30 days'"
	if typ == token.TypeSAT {
		expires = "NULL"
	}
	s.inTx(func(ctx context.Context, tx pgx.Tx) error {
		var technical *string
		if typ == token.TypeSAT {
			// Every service-account token is a secret of a technical token (R-AUTH-045): each minted one gets its own.
			if err := tx.QueryRow(ctx, `INSERT INTO technical_token (id, service_account_id, name)
				VALUES (gen_random_uuid(), $1::uuid, 'test-' || substr(md5(random()::text), 1, 12)) RETURNING id::text`, p.ID).Scan(&technical); err != nil {
				return fmt.Errorf("the technical token: %w", err)
			}
		}
		if _, err := tx.Exec(ctx, `INSERT INTO api_token (id, type, secret_sha256, hint, principal_id, description, scope, created_via, expires_at, technical_token_id)
			VALUES (gen_random_uuid(), $1, $2, $3, $4::uuid, 'test', $5::text::jsonb, 'admin-cli', `+expires+`, $6::text::uuid)`,
			string(typ), h[:], token.Hint(raw), p.ID, string(sc.Marshal()), technical); err != nil {
			return fmt.Errorf("the token of %s: %w", p.Name, err)
		}
		return nil
	})
	return raw
}

// Repository inserts a repository row into the default project [DefaultProject]. A key of the form
// "<project>/<key>" names another project, created on first use. cfg is the JSON settings document ("{}"
// for the defaults). The row bypasses the repository service: it is for the state a test starts from,
// not for what it tests; a test of the service goes through the management API.
func (s *Stack) Repository(key, class, format, cfg string) {
	s.tb.Helper()
	project, k := splitName(key)
	s.RepositoryIn(project, k, class, format, cfg)
}

// RepositoryIn inserts a repository row into the project, which is created when it does not exist.
func (s *Stack) RepositoryIn(project, key, class, format, cfg string) {
	s.tb.Helper()
	if cfg == "" {
		cfg = "{}"
	}
	s.Project(project)
	s.Exec("INSERT INTO repositories (key, class, format, config, project_id) SELECT $1, $2, $3, $4::text::jsonb, id FROM project WHERE key = $5",
		key, class, format, cfg, project)
}

// Project creates the project (display name equal to the key) unless it exists. The stack's seed
// creates [DefaultProject]; every repository belongs to a project (Q-AUTHZ-206).
func (s *Stack) Project(key string) {
	s.tb.Helper()
	s.Exec("INSERT INTO project (id, key, display_name) VALUES (gen_random_uuid(), $1, $1) ON CONFLICT (key) DO NOTHING", key)
}

// Member makes a user or group a member of the project with the role (reader, developer, maintainer or
// owner); the project is created when it does not exist.
func (s *Stack) Member(project string, p Person, role string) {
	s.tb.Helper()
	s.Project(project)
	s.Exec("INSERT INTO project_member (project_id, principal_id, role) SELECT id, $2::uuid, $3 FROM project WHERE key = $1", project, p.ID, role)
}

// Policy creates a global permission policy that grants actions on the repositories
// named by key (a bare key of the default project, or "<project>/<key>") to the principals.
//
// It fails the test on what would make the policy select nothing: no repository, or a key that names no repository (a bare key
// of a repository of another project, a call before the repository exists). Until 2026-11-23 such a key inserted no selector
// without a word, and a test that expected a refusal could pass for that reason alone. A policy without actions or members is
// one a CI mapping grants through (ci, limits) and stays allowed.
func (s *Stack) Policy(name string, actions []string, repositories []string, members ...Person) {
	s.tb.Helper()
	if len(repositories) == 0 {
		s.tb.Fatalf("policy %s names no repository; a policy without a selector grants nothing", name)
	}
	id := s.Text("INSERT INTO authz_policy (id, name) VALUES (gen_random_uuid(), $1) RETURNING id::text", name)
	for i, key := range repositories {
		project, k := splitName(key)
		n := s.Number(`WITH ins AS (INSERT INTO authz_policy_selector (policy_id, ordinal, kind, repository_id)
			SELECT $1::uuid, $2, 'key', r.id FROM repositories r JOIN project p ON p.id = r.project_id WHERE p.key = $3 AND r.key = $4
			RETURNING 1) SELECT count(*) FROM ins`, id, i, project, k)
		if n != 1 {
			s.tb.Fatalf("policy %s: no repository %s in the project %s (the key %q); create it first, or name its project", name, k, project, key)
		}
	}
	for _, m := range members {
		s.Exec("INSERT INTO authz_policy_entry (policy_id, principal_id, actions) VALUES ($1::uuid, $2::uuid, $3)", id, m.ID, actions)
	}
}
