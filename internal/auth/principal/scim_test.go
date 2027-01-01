package principal

import (
	"context"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_AUTH_039_AnExternalIDTheDatabaseDoesNotHoldIsRefused: every write of a user or a group refuses an externalId above 1,024 bytes, or
// with U+0000, before its transaction (the manager here has no database); one of 1,024 bytes passes. Unit, microseconds, kilobytes.
func TestR_AUTH_039_AnExternalIDTheDatabaseDoesNotHoldIsRefused(t *testing.T) {
	m, ctx := NewManager(ManagerOptions{}), context.Background()
	name := "team-web"
	for what, id := range map[string]string{"1,025 bytes": strings.Repeat("a", MaxExternalIDBytes+1), "U+0000": "a\x00b"} {
		for write, do := range map[string]func() error{
			"create a user": func() error {
				_, err := m.SCIMCreateUser(ctx, Caller{SCIM: true}, SCIMUser{UserName: "bob", ExternalID: id}, PendingIdentity{})
				return err
			},
			"change a user": func() error {
				_, err := m.SCIMUpdateUser(ctx, Caller{SCIM: true}, NewID(), SCIMUser{UserName: "bob", ExternalID: id})
				return err
			},
			"create a group": func() error {
				_, err := m.SCIMCreateGroup(ctx, Caller{SCIM: true}, name, id, nil)
				return err
			},
			"change a group": func() error {
				_, err := m.SCIMUpdateGroup(ctx, Caller{SCIM: true}, NewID(), &name, &id, SCIMMembers{})
				return err
			},
		} {
			if e, ok := errs.As(do()); !ok || e.Kind != errs.Invalid || e.Code != errs.CodeValidation || len(e.Fields) != 1 || e.Fields[0].Pointer != "/externalId" ||
				!strings.Contains(e.Detail, "externalId") {
				t.Errorf("%s, %s: %v", write, what, e)
			}
		}
	}
	if err := checkExternalID(strings.Repeat("a", MaxExternalIDBytes)); err != nil {
		t.Errorf("1,024 bytes: %v", err)
	}
}
