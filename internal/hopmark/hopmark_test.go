package hopmark

import (
	"context"
	"slices"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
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
	t.Run("R-REPO-025 more than MaxHops marks are too many", func(t *testing.T) {
		many := strings.Repeat("1.1 "+string(b)+", ", MaxHops+5)
		if got := Parse([]string{many}); len(got) != MaxHops+1 || !TooMany(got) {
			t.Fatalf("%d marks, too many %v", len(got), TooMany(got))
		}
		if TooMany(make([]Mark, MaxHops)) {
			t.Fatal("MaxHops marks are not too many")
		}
		if e := TooManyError(); e.Code != errs.CodeUpstreamLoop || e.Kind != errs.UpstreamFailed {
			t.Fatalf("%v", e)
		}
	})
	t.Run("R-REPO-025 Refuse refuses a request whose client request carries the own mark, and no other", func(t *testing.T) {
		var s Self
		s.Set(a)
		back := WithReceived(context.Background(), []Mark{b, a})
		if ee, ok := errs.As(s.Refuse(back)); !ok || ee.Code != errs.CodeUpstreamLoop || ee.Kind != errs.UpstreamFailed {
			t.Fatalf("Refuse = %v", s.Refuse(back))
		}
		if err := s.Refuse(WithReceived(context.Background(), []Mark{b})); err != nil {
			t.Fatalf("another installation's mark: %v", err)
		}
		if err := s.Refuse(context.Background()); err != nil {
			t.Fatalf("no mark: %v", err)
		}
		var none *Self
		if (&Self{}).Refuse(back) != nil || none.Refuse(back) != nil {
			t.Fatal("refused without a mark of its own")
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
		if v := Join(Received(ctx)); v != "1.1 "+string(b) || Join(nil) != "" {
			t.Fatalf("Join = %q, of no marks %q", v, Join(nil))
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
