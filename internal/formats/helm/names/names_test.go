package names

import (
	"errors"
	"strings"
	"testing"
)

// TestR_HELM_003_NamesAreWhatHelmCreateAccepts: the grammar's edges (250 and 251 characters, `.`, `..`, a slash, a space, an underscore)
// and the case confusion. Unit, strings only.
func TestR_HELM_003_NamesAreWhatHelmCreateAccepts(t *testing.T) {
	for _, in := range []string{
		"a", "ingress-gateway", "ingress_nginx", "cert-manager", "kube.state.metrics", "Foo", "0", "...", ".a", "a.",
		strings.Repeat("a", MaxLength),
	} {
		if err := Check(in); err != nil {
			t.Errorf("Check(%q) = %v, want nil", in, err)
		}
	}
	for _, in := range []string{
		"", strings.Repeat("a", MaxLength+1), ".", "..", "a/b", "a b", "a+b", "a:b", "café", "a\x00", "a\u202eb",
	} {
		if err := Check(in); !errors.Is(err, ErrInvalid) {
			t.Errorf("Check(%q) = %v, want ErrInvalid", in, err)
		}
	}
}

// TestR_HELM_003_ANameThatDiffersOnlyByCaseIsAConfusion: `Foo` beside `foo` is a confusion, one name is not, and two names that differ
// in more than case are two charts. Unit, strings only.
func TestR_HELM_003_ANameThatDiffersOnlyByCaseIsAConfusion(t *testing.T) {
	for _, c := range []struct {
		name, held string
		want       bool
	}{
		{"Foo", "foo", true},
		{"INGRESS-gateway", "ingress-gateway", true},
		{"foo", "foo", false},
		{"foo", "foo2", false},
		{"foo-bar", "foo_bar", false},
	} {
		if got := Confused(c.name, c.held); got != c.want {
			t.Errorf("Confused(%q, %q) = %v, want %v", c.name, c.held, got, c.want)
		}
	}
	if Fold("Ingress-Gateway") != Fold("ingress-GATEWAY") {
		t.Error("Fold differs for names that differ only by case")
	}
}
