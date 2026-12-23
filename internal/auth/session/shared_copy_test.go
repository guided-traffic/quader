package session

import (
	"context"
	"errors"
	"reflect"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"

	"github.com/guided-traffic/quader/internal/cache"
	"github.com/guided-traffic/quader/internal/config"
	"github.com/guided-traffic/quader/internal/meta/postgres/q"
)

// keyRow is a row of a local administrator session opened with the security key; every column that an entry keeps is set, also the
// provider, which such a session does not have.
func keyRow(key string) q.SessionBySecretRow {
	return q.SessionBySecretRow{
		ID: "s1", PrincipalID: "p1", PrincipalName: "admin", PrincipalKind: "user", PrincipalStatus: "active", IsBreakGlass: true,
		AuthMethod: MethodBreakGlass, ProviderID: "none", BreakGlassKey: key, PasswordCurrent: true, CsrfSha256: []byte("csrf"),
		AuthenticatedAt: pgtype.Timestamptz{Time: time.Unix(1, 0), Valid: true}, IdleS: 900, AbsoluteLeftS: 3600,
	}
}

// TestR_AUTH_023_ASharedLookupKeepsEveryFieldOfTheSession: the copy a request of a shared lookup gets says what the row says. A field
// added to the entry without its column in [entryFrom] fails here as well. Unit, microseconds.
func TestR_AUTH_023_ASharedLookupKeepsEveryFieldOfTheSession(t *testing.T) {
	e, err := entryFrom(keyRow("safe-a"), time.Now())
	if err != nil {
		t.Fatal(err)
	}
	var same func(path string, a, b reflect.Value)
	same = func(path string, a, b reflect.Value) {
		for i := range a.NumField() {
			f := a.Type().Field(i)
			switch {
			case f.Name == "mu":
			case f.Anonymous:
				same(path+f.Name+".", a.Field(i), b.Field(i))
			case a.Field(i).IsZero():
				t.Errorf("%s%s: entryFrom leaves it empty", path, f.Name)
			case b.Field(i).IsZero():
				t.Errorf("%s%s: the copy lost it", path, f.Name)
			}
		}
	}
	c := e.copyForRequest()
	same("", reflect.ValueOf(e).Elem(), reflect.ValueOf(c).Elem())
	if !reflect.DeepEqual(e, c) {
		t.Error("the copy differs from the entry")
	}
}

type staleGate struct{}

func (staleGate) FreshWithin(time.Duration) bool { return false }

// TestR_AUTH_048_ASessionOfASecurityKeyIsJudgedAlikeOnEveryPath: a replica gives a local administrator session the same answer from its
// cache and from the shared read of the row, which serves every request while the change log is not fresh and a [Store.Peek] that
// misses the cache. Unit, microseconds, no database.
func TestR_AUTH_048_ASessionOfASecurityKeyIsJudgedAlikeOnEveryPath(t *testing.T) {
	paths := []struct {
		name   string
		gate   Freshness
		cached bool
		ask    func(*Store, context.Context, string) (Info, error)
	}{
		{"validate from the cache", freshGate{}, true, (*Store).Validate},
		{"validate while the change log is not fresh", staleGate{}, false, (*Store).Validate},
		{"peek from the cache", freshGate{}, true, (*Store).Peek},
		{"peek that misses the cache", freshGate{}, false, (*Store).Peek},
	}
	for _, c := range []struct {
		name     string
		key      string
		declared []string
		live     bool
	}{
		{"a declared key is admitted and named", "safe-a", []string{"safe-a", "safe-b"}, true},
		{"a key no longer declared is refused", "safe-a", []string{"safe-b"}, false},
		{"a key no longer declared is refused when none is", "safe-a", nil, false},
		{"the password alone is refused while a key is declared", "", []string{"safe-a"}, false},
		{"the password alone is admitted when no key is declared", "", nil, true},
	} {
		for _, p := range paths {
			t.Run("R-AUTH-048 "+c.name+": "+p.name, func(t *testing.T) {
				reg, err := cache.NewRegistry(nil, nil)
				if err != nil {
					t.Fatal(err)
				}
				e, err := entryFrom(keyRow(c.key), time.Now())
				if err != nil {
					t.Fatal(err)
				}
				s := &Store{
					flights: map[string]*flight{}, keys: map[string]bool{},
					o: Options{RevocationBound: time.Minute, Fresh: p.gate, BreakGlass: config.AuthBreakGlass{Enabled: true}},
				}
				for _, k := range c.declared {
					s.keys[k] = true
				}
				s.cache = registerCache(reg, time.Minute, 10)
				secret, reads := NewSecret(), 0
				if p.cached {
					s.cache.Set(string(Hash(secret)), e)
				}
				s.fillHook = func(context.Context, string) (*entry, error) { reads++; return e, nil }
				info, err := p.ask(s, context.Background(), secret)
				if p.cached != (reads == 0) {
					t.Fatalf("%d reads of the row", reads)
				}
				if !c.live {
					if !errors.Is(err, ErrInvalid) {
						t.Fatalf("answered %+v, err %v; want ErrInvalid", info, err)
					}
					return
				}
				if err != nil || info.BreakGlassKey != c.key {
					t.Fatalf("key %q, err %v; want the session with key %q", info.BreakGlassKey, err, c.key)
				}
			})
		}
	}
}
