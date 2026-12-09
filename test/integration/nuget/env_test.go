//go:build integration

package nuget

import (
	"testing"

	"github.com/guided-traffic/quader/test/integration/testenv"
)

// feedBase is the response base URL of the default endpoint of a test replica (server.base_url
// of the stack: plain HTTP).
const feedBase = "http://" + testenv.DefaultHost

// env is one installation with a NuGet and a generic repository and no replica.
type env struct {
	st *testenv.Stack
}

func newEnv(t *testing.T) *env {
	t.Helper()
	st := testenv.NewStack(t, testenv.StackOptions{Name: "nuget"})
	st.Repository("nuget-local", "local", "nuget", "{}")
	st.Repository("gen-local", "local", "generic", "{}")
	return &env{st: st}
}
