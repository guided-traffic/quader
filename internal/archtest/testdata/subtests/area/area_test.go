//go:build integration

package area

import (
	"testing"

	"example.test/fix/harness"
)

type env struct {
	t  *testing.T
	st *harness.Stack
}

func (e *env) at(t *testing.T) *env { return &env{t: t, st: e.st.For(t)} }

// do reaches the test through the stack.
func (e *env) do() { e.st.Do() }

// client is a value bound to e's test.
func (e *env) client() *env { return e }

func TestArea(t *testing.T) {
	st := harness.New(t)
	e := &env{t: t, st: st}
	t.Run("parent-bound", func(t *testing.T) {
		e.do()          // named: e.do
		st.Do()         // named: st.Do
		e.client().do() // named: e.do
		f := e.do       // named: e.do
		f()
		st.Name()   // reads no test
		st.Start(t) // reports against t
		mine := harness.New(t)
		mine.Do() // made inside
	})
	t.Run("views", func(t *testing.T) {
		e := e.at(t)
		st := st.For(t)
		e.do()
		st.Do()
		t.Run("nested", func(t *testing.T) {
			e.do() // named: the outer subtest's view
		})
	})
	e.do() // the test's own
}
