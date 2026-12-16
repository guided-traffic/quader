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

// use calls a parent-bound method of the env it is handed; via hands it on.
func use(e *env)   { e.do() }
func via(e *env)   { use(e) }
func named(e *env) { e.st.Name() } // reads no test
func rebinds(t *testing.T, e *env) { // takes its own view first
	e = e.at(t)
	e.do()
}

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
		mine.Do()         // made inside
		use(e)            // named: use(e)
		via(e)            // named: via(e)
		harness.Use(st)   // named: Use(st)
		named(e)          // reads no test
		rebinds(t, e)     // takes its view
		harness.Use(mine) // made inside
	})
	t.Run("views", func(t *testing.T) {
		e := e.at(t)
		st := st.For(t)
		e.do()
		st.Do()
		use(e)
		harness.Use(st)
		t.Run("nested", func(t *testing.T) {
			e.do() // named: the outer subtest's view
		})
	})
	e.do() // the test's own
}
