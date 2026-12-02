package hopmark

import (
	"context"
	"slices"
	"strings"
	"testing"
)

// R-REPO-025: the loop mark of a remote's upstream requests. Unit tier, microseconds, no data.
func TestR_REPO_025_TheLoopMark(t *testing.T) {
	a, b := Of("incarnation-a"), Of("incarnation-b")
	t.Run("R-REPO-025 the mark is a pseudonym of the incarnation: the same for every replica, another for a restored copy", func(t *testing.T) {
		if a != Of("incarnation-a") || a == b || !a.valid() || !strings.HasPrefix(string(a), "quader-") || strings.Contains(string(a), "incarnation") {
			t.Fatalf("marks %q %q", a, b)
		}
	})
	t.Run("R-REPO-025 Parse reads the marks among the entries of Via and skips another intermediary's", func(t *testing.T) {
		got := Parse([]string{"1.1 ingress, 1.1 " + string(a) + " (comment)", "HTTP/1.1 quader-NOTHEX0000000000, 1.0 " + string(b)})
		if !slices.Equal(got, []Mark{a, b}) {
			t.Fatalf("Parse = %v", got)
		}
	})
	t.Run("R-REPO-025 a request is a loop when it carries the own mark or more than MaxHops marks", func(t *testing.T) {
		if !Loops([]Mark{b, a}, a) || Loops([]Mark{b}, a) || Loops(nil, a) {
			t.Fatal("own mark")
		}
		many := strings.Repeat("1.1 "+string(b)+", ", MaxHops+5)
		if got := Parse([]string{many}); len(got) != MaxHops+1 || !Loops(got, a) {
			t.Fatalf("%d marks, loop %v", len(got), Loops(got, a))
		}
		if Loops(make([]Mark, MaxHops), "") {
			t.Fatal("MaxHops marks are no loop")
		}
	})
	t.Run("R-REPO-025 an upstream request passes the received marks on before its own", func(t *testing.T) {
		ctx := WithReceived(context.Background(), []Mark{b})
		if v := Value(Received(ctx), a); v != "1.1 "+string(b)+", 1.1 "+string(a) {
			t.Fatalf("Value = %q", v)
		}
		if !slices.Equal(Parse([]string{Value(Received(ctx), a)}), []Mark{b, a}) {
			t.Fatal("the value does not read back")
		}
		if Received(context.Background()) != nil || WithReceived(context.Background(), nil) != context.Background() {
			t.Fatal("no marks")
		}
	})
	t.Run("R-REPO-025 a replica holds no mark until it read its incarnation", func(t *testing.T) {
		var s Self
		var none *Self
		if s.Get() != "" || none.Get() != "" {
			t.Fatal("a mark before Set")
		}
		s.Set(a)
		none.Set(a)
		if s.Get() != a {
			t.Fatal("Set")
		}
	})
}
