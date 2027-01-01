package ansible

import (
	"fmt"
	"net/http"
	"slices"
	"strconv"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
	"github.com/guided-traffic/quader/internal/formats"
	"github.com/guided-traffic/quader/internal/formats/ansible/ansibletest"
	"github.com/guided-traffic/quader/internal/formats/ansible/rows"
	"github.com/guided-traffic/quader/internal/formats/formattest"
	rc "github.com/guided-traffic/quader/internal/remotecuration"
	"github.com/guided-traffic/quader/internal/remotecuration/rules"
)

// roleLookups serves role lookups of a remote in mode onlyAllowed over an upstream whose role <n> is acme.role_<n>, and keeps the facts of the
// role documents it was asked for, as their fill does.
type roleLookups struct {
	t        *testing.T
	up       *formattest.MemRemote
	twin     *ansibletest.Store
	delivery []rules.Rule
	repo     int64
	seen     int
}

func newRoleLookups(t *testing.T, roles int, delivery ...rules.Rule) *roleLookups {
	l := &roleLookups{t: t, twin: &ansibletest.Store{}, delivery: delivery, up: &formattest.MemRemote{
		NegativeMisses: true, Refused: map[string]error{},
		Docs: map[string][]byte{
			RootDocument:       []byte(`{"available_versions":{"v3":"v3/","v1":"v1/"}}`),
			RoleLookupDocument: []byte(`{"count":1,"next":null,"previous":null,"results":[{"id":16,"url":"/api/v1/roles/16/","name":"x","username":"y"}]}`),
		},
	}}
	for n := 1; n <= roles; n++ {
		l.up.Docs[RoleDocumentPath(strconv.Itoa(n))] = fmt.Appendf(nil, `{"id":%d,"username":"Acme","name":"role-%d"}`, n, n)
	}
	return l
}

// find looks the role acme.<name> up and answers whether the lookup was sent, which roles were read by number for it, and the status.
func (l *roleLookups) find(name string) (sent bool, read []string, status int) {
	l.t.Helper()
	o := hostOptions()
	o.Class, o.Remote, o.Data = formats.Remote, l.up, l.twin
	o.Delivery = &formattest.DeliveryRules{Mode: rc.OnlyAllowed, Rules: l.delivery}
	h := formattest.NewHost(New(), o)
	l.repo = h.Ref().ID
	res, err := h.Serve(l.t.Context(), http.MethodGet, "v1/roles/", nil, false,
		func(r *http.Request) { r.URL.RawQuery = "owner__username=acme&name=" + name })
	if err != nil {
		l.t.Fatal(err)
	}
	asked := l.up.Asked()[l.seen:]
	l.seen += len(asked)
	for _, a := range asked {
		id, ok := strings.CutPrefix(a, "metadata "+dirRoles+"/")
		id, isRole := strings.CutSuffix(id, "/"+roleDocumentFile)
		switch {
		case a == "metadata "+RoleLookupDocument:
			sent = true
		case ok && isRole:
			read = append(read, id)
			if r, ok := roleFacts(l.up.Docs[RoleDocumentPath(id)]); ok {
				if err := l.twin.PutRoles(l.t.Context(), nil, l.repo, "", []rows.Role{r}); err != nil {
					l.t.Fatal(err)
				}
			}
		}
	}
	if found := strings.Contains(res.Body.String(), `"id":16`); found != sent {
		l.t.Errorf("%s: sent %v and answered %s", name, sent, res.Body)
	}
	slices.Sort(read)
	return sent, read, res.Code
}

func allowRole(n int) rules.Rule {
	return rules.Rule{Kind: rc.KindPackage, Name: RolePackage(strconv.Itoa(n)), Effect: rc.Allow}
}

// TestR_ANS_020_ALookupIsSentForAnAllowedRoleAlone: a remote in mode onlyAllowed whose rules allow roles by their numbers sends its upstream
// the lookup of an allowed role's owner and name, folded as a rule reads them, and no other. It learns the name from the role's document,
// read by its number once per metadata period, and keeps it while the upstream cannot be asked; a number the upstream does not have allows no
// name. A pattern over roles sends every lookup. Unit, documents of 50 bytes, milliseconds.
func TestR_ANS_020_ALookupIsSentForAnAllowedRoleAlone(t *testing.T) {
	check := func(t *testing.T, l *roleLookups, name string, sent bool, read ...string) {
		t.Helper()
		if gotSent, gotRead, status := l.find(name); gotSent != sent || !slices.Equal(gotRead, read) || status != http.StatusOK {
			t.Errorf("%s: sent %v after reading the roles %v, %d; want sent %v after %v, 200", name, gotSent, gotRead, status, sent, read)
		}
	}
	t.Run("R-ANS-020 a name is learned by its number", func(t *testing.T) {
		l := newRoleLookups(t, 20, allowRole(16), allowRole(7))
		check(t, l, "role-3", false, "16", "7")
		check(t, l, "role-16", true)
		check(t, l, "Role_7", true)
		check(t, l, "role-3", false)
		l.twin.OutdateRoles()
		check(t, l, "role-3", false, "16", "7")
	})
	t.Run("R-ANS-020 the role last known by the name is read first and serves while the upstream cannot be asked", func(t *testing.T) {
		l := newRoleLookups(t, 20, allowRole(16))
		check(t, l, "role-16", true, "16")
		l.twin.OutdateRoles()
		l.up.Docs[RoleDocumentPath("16")] = []byte(`{"id":16,"username":"acme","name":"renamed"}`)
		check(t, l, "role-16", false, "16")
		check(t, l, "renamed", true)
		l.twin.OutdateRoles()
		l.up.Refused[RoleDocumentPath("16")] = errs.E(errs.Unavailable, errs.CodeUnavailable, "The upstream cannot be asked.")
		check(t, l, "renamed", true, "16")
		l.twin.OutdateRoles()
		if sent, _, status := l.find("role-3"); sent || status != http.StatusServiceUnavailable {
			t.Errorf("a name of no role known, while a role cannot be read: sent %v, %d; want the failure and nothing sent", sent, status)
		}
	})
	t.Run("R-ANS-020 a number the upstream does not have allows no name", func(t *testing.T) {
		l := newRoleLookups(t, 20, allowRole(99), allowRole(16))
		check(t, l, "role-99", false, "16", "99")
	})
	t.Run("R-ANS-020 a number that another rule refuses is neither read nor allowed", func(t *testing.T) {
		l := newRoleLookups(t, 20, rules.Rule{Kind: rc.KindSection, Pattern: "role/16", Effect: rc.Allow}, rules.Rule{Kind: rc.KindSection, Pattern: "role/**", Effect: rc.Block})
		check(t, l, "role-3", false)
		check(t, l, "role-16", false)
	})
	t.Run("R-ANS-020 a pattern allows every lookup", func(t *testing.T) {
		l := newRoleLookups(t, 20, allowRole(16), rules.Rule{Kind: rc.KindSection, Pattern: "role/1*", Effect: rc.Allow})
		check(t, l, "role-3", true)
	})
}

// TestR_ANS_020_ALookupReadsABoundedNumberOfRoles: one lookup reads at most 64 documents of allowed roles; a name none of them bears is not
// sent, and the next lookup reads the rest. Unit, 100 documents of 50 bytes, milliseconds.
func TestR_ANS_020_ALookupReadsABoundedNumberOfRoles(t *testing.T) {
	const roles = 100
	allowed := make([]rules.Rule, roles)
	for i := range allowed {
		allowed[i] = allowRole(i + 1)
	}
	l := newRoleLookups(t, roles, allowed...)
	if sent, read, _ := l.find("absent"); sent || len(read) != maxRoleNamesRead {
		t.Fatalf("the first lookup: sent %v after %d roles, want not sent after %d", sent, len(read), maxRoleNamesRead)
	}
	if sent, read, _ := l.find("absent"); sent || len(read) != roles-maxRoleNamesRead {
		t.Fatalf("the second lookup: sent %v after %d roles, want not sent after the other %d", sent, len(read), roles-maxRoleNamesRead)
	}
	if sent, read, _ := l.find("role-100"); !sent || len(read) != 0 {
		t.Errorf("a lookup of an allowed role once all are read: sent %v after %d roles, want sent after none", sent, len(read))
	}
}
