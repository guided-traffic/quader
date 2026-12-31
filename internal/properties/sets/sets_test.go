package sets

import (
	"testing"

	"github.com/guided-traffic/quader/internal/errs"
)

// TestR_STOR_021_AnAllowedValueHoldsNoDirectionMark: a set's choices are drawn by the browser as plain text, where no mark can show a
// bidirectional control; a free property's default is a value like any other and keeps it.
func TestR_STOR_021_AnAllowedValueHoldsNoDirectionMark(t *testing.T) {
	s := New(Options{})
	free := "\u0663\u0661\u200f/\u0661\u0662"
	in := Set{Name: "build", Properties: []Definition{
		{Property: "built.on", ValueType: TypeAny, Default: &free},
		{Property: "qa.status", ValueType: TypeSingle, Allowed: []string{"passed", "\u202edeliaf", "\u05e2\u05d1\u05e8"}},
	}}
	e, ok := errs.As(s.validate(in, true))
	if !ok || e.Code != errs.CodeValidation || len(e.Fields) != 1 {
		t.Fatalf("validate = %+v, want one refused field", e)
	}
	if f := e.Fields[0]; f.Pointer != "/properties/1/allowedValues/1" || f.Reason != errs.ReasonPlainText {
		t.Errorf("the refused field is %+v", f)
	}
	in.Properties[1].Allowed = []string{"passed", "\u05e2\u05d1\u05e8"}
	if err := s.validate(in, true); err != nil {
		t.Errorf("letters of a right-to-left script are refused: %v", err)
	}
}
