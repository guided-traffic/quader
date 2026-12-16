//go:build integration

package limits

import (
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/auth/scope"
	"github.com/guided-traffic/quader/test/integration/testenv"
)

// TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser: the explanation of a user or a technical token is resolved on its
// administrator role and its groups, which an Owner may not read of anyone. So an Owner explains itself, and another subject only where
// its project's usage already shows the rule that applies to it (usage at the project's repositories in the last 24 hours, R-LIM-034);
// an administrator who never called the project's repositories answers as a name nobody holds, without the role. One replica, one
// download of 64 KiB, about two seconds.
func TestR_LIM_035_AnOwnersExplanationTellsNoRoleOfAnotherUser(t *testing.T) {
	var owner string
	e := newEnvWith(t, envOptions{seed: func(st *testenv.Stack) {
		o := st.User("olivia")
		st.Member(testenv.DefaultProject, o, "owner")
		// An Owner administers its project through a session or a token with admin true (R-AUTHZ-026).
		owner = st.Token(o, scope.Scope{Inherit: true, Admin: true})
		// ines holds the role admin, is no member of the project and never called its repositories.
		st.Bind("admin", st.User("ines"))
	}})
	explain := func(subject string) testenv.Answer {
		return e.st.Do(e.r, "GET", "/api/v1/limits/explain?subject="+subject+"&repository="+testenv.DefaultProject+"/"+rFiles, owner, nil)
	}

	t.Run("R-LIM-035 an administrator without usage in the project answers as an unknown name", func(t *testing.T) {
		admin, unknown := explain("user/ines"), explain("user/nobody-has-this-name")
		if admin.Status != 404 || unknown.Status != 404 {
			t.Fatalf("the Owner's explanation of an administrator: %d %s; of an unknown name: %d", admin.Status, admin.Body, unknown.Status)
		}
		if strings.Contains(string(admin.Body), "administrator") || admin.JSON(t)["detail"] != unknown.JSON(t)["detail"] {
			t.Fatalf("the refusal tells the administrator apart from an unknown name: %s / %s", admin.Body, unknown.Body)
		}
	})
	t.Run("R-LIM-035 an Owner explains itself", func(t *testing.T) {
		if a := explain("user/olivia"); a.Status != 200 {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
	t.Run("R-LIM-035 an Owner explains a user its project's usage shows", func(t *testing.T) {
		e := e.at(t)
		if a := e.st.Do(e.r, "GET", e.filePath, e.reader, nil); a.Status != 200 {
			t.Fatalf("the reader's download: %d", a.Status)
		}
		e.awaitRows(t, "the reader's download", `SELECT count(*) FROM usage_bucket WHERE subject_ref = $1`, e.readerPrincipl)
		if a := explain("user/reader"); a.Status != 200 || a.JSON(t)["administrator"] != false {
			t.Fatalf("%d %s", a.Status, a.Body)
		}
	})
}
