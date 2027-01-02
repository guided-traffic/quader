package errs

import (
	"errors"
	"fmt"
	"maps"
	"testing"
	"time"
)

// TestR_REPO_019_AnItemHeldBackIsAnsweredByTheCodeOrTheMark: a member's refusal holds its stored item back when it is 403
// populate_not_permitted or its format marked it (formats/go.md Q-GO-17100), also below a wrapper; the same code without the mark, a
// refusal by delivery rules and every other answer do not. The mark puts the refusal into neither list of the walk. Unit, microseconds.
func TestR_REPO_019_AnItemHeldBackIsAnsweredByTheCodeOrTheMark(t *testing.T) {
	marked := E(Forbidden, CodeGoNotVerified, "x", WithHeldBack())
	for _, c := range []struct {
		name string
		err  error
		want bool
	}{
		{"marked by its format", marked, true},
		{"marked, below a wrapper", fmt.Errorf("serve check: %w", marked), true},
		{"a fill the caller may not make", E(Forbidden, CodePopulateNotPermitted, "x"), true},
		{"the same code without the mark", E(Forbidden, CodeGoNotVerified, "x"), false},
		{"the delivery rules", E(Forbidden, CodeNotAllowedInRepository, "x"), false},
		{"a missing item", E(NotFound, CodeNotFound, "x"), false},
		{"no answer of a member", fmt.Errorf("x"), false},
		{"no error", nil, false},
	} {
		if got := IsHeldBack(c.err); got != c.want {
			t.Errorf("%s: IsHeldBack = %v, want %v", c.name, got, c.want)
		}
	}
	if IsMemberMiss(marked) || IsMemberFailure(marked) || IsRuleRefusal(marked) {
		t.Error("the mark puts the refusal into one of the walk's lists")
	}
}

// TestR_EP_018_AMembersAnswerIsWordedAsTheAddressedRepositorys: the kind, the code, Retry-After and the headers stay, the detail names the
// addressed repository and the code's title and not the member, and the member's error stays the cause; a 404, an error that is no answer
// and no error are returned as they are. Unit, microseconds.
func TestR_EP_018_AMembersAnswerIsWordedAsTheAddressedRepositorys(t *testing.T) {
	missing, foreign := E(NotFound, CodeNotFound, "it/hub holds no such file."), errors.New("it/hub: connection reset")
	for _, c := range []struct {
		name string
		err  error
		same bool
		want string
	}{
		{"a missing item", missing, true, ""},
		{"an error that is no answer", foreign, true, ""},
		{"no error", nil, true, ""},
		{
			"a refusal", E(Forbidden, CodeNotAllowedInRepository, "ui is not allowed in it/hub.", WithHeader("Cache-Control", "no-store"), WithForwardDetail("ui is not allowed.")),
			false, "it/all could not answer the request: not allowed in this repository.",
		},
		{
			"a failure", fmt.Errorf("walk: %w", E(UpstreamTimeout, CodeUpstreamTimeout, "The upstream of it/hub did not answer.", WithRetryAfter(3*time.Second))),
			false, "it/all could not answer the request: upstream timeout.",
		},
		{"a code without a title", E(Forbidden, "a_code_of_no_registry", "it/hub refused."), false, "it/all could not answer the request: forbidden."},
	} {
		got := AsAddressed(c.err, "it/all")
		if c.same {
			if got != c.err { //nolint:errorlint // the very error is returned
				t.Errorf("%s: %v, want it as it was", c.name, got)
			}
			continue
		}
		e, _ := As(got)
		was, _ := As(c.err)
		if e == nil || e.Kind != was.Kind || e.Code != was.Code || e.RetryAfter != was.RetryAfter || !maps.Equal(e.Headers, was.Headers) || e.Detail != c.want || !errors.Is(got, was) {
			t.Errorf("%s: %+v, want %q with the rest of the member's answer", c.name, e, c.want)
		}
	}
}

// TestR_REPO_019_AMemberThatCouldNotStoreIsAFailureOfTheWalk: the refusal of what a document the object store did not take names is a
// member's failure, whatever its code, also below a wrapper; the same codes without the mark (a project's quota) end the walk. Unit,
// microseconds.
func TestR_REPO_019_AMemberThatCouldNotStoreIsAFailureOfTheWalk(t *testing.T) {
	for _, c := range []struct {
		kind Kind
		code string
	}{{InsufficientStorage, CodeQuotaExceeded}, {Unavailable, CodeObjectStoreUnavail}} {
		marked := E(c.kind, c.code, "x", WithMemberFailure())
		if !IsMemberFailure(marked) || !IsMemberFailure(fmt.Errorf("gate: %w", marked)) || IsMemberMiss(marked) {
			t.Errorf("%s with the mark: failure %v, miss %v", c.code, IsMemberFailure(marked), IsMemberMiss(marked))
		}
		if IsMemberFailure(E(c.kind, c.code, "x")) {
			t.Errorf("%s without the mark is a member's failure", c.code)
		}
	}
}
