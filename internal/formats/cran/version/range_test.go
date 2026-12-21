package version

import (
	"errors"
	"testing"
)

// TestR_CRAN_025_Ranges: a range reads R's conditions without the name, with or without their parentheses and with free white space, holds
// a version that meets all of them in R's order (`1.0-2` equals `1.0.2`), writes itself back in the form it reads, and is refused with the
// part that breaks it. The base packages are R's own fourteen, by their names as written. Strings only, microseconds.
func TestR_CRAN_025_Ranges(t *testing.T) {
	for _, c := range []struct {
		in, text string
		holds    map[string]bool
	}{
		{">= 1.2", ">= 1.2", map[string]bool{"1.2": true, "1.2.0": true, "1.1.9": false, "10.0": true}},
		{"(>= 1.2), (< 2.0)", ">= 1.2, < 2.0", map[string]bool{"1.5": true, "2.0": false, "2.0-0": false, "1.1": false}},
		{"< 2.0, < 2.0", "< 2.0, < 2.0", map[string]bool{"1.9.9": true, "2.0": false}},
		{" ( == 1.0-2 ) ", "== 1.0-2", map[string]bool{"1.0.2": true, "1.0-2": true, "1.0.2.0": true, "1.0.3": false}},
		{">=4.1,,!= 4.2.0", ">= 4.1, != 4.2.0", map[string]bool{"4.2": false, "4.2.1": true, "4.0.5": false}},
		{"> 0.1-3", "> 0.1-3", map[string]bool{"0.1-4": true, "0.1.3": false}},
	} {
		r, err := ParseRange(c.in)
		if err != nil {
			t.Fatalf("ParseRange(%q): %v", c.in, err)
		}
		if r.String() != c.text {
			t.Errorf("ParseRange(%q).String() = %q, want %q", c.in, r.String(), c.text)
		}
		if back, err := ParseRange(r.String()); err != nil || back.String() != c.text {
			t.Errorf("%q does not read back: %v", r.String(), err)
		}
		for v, want := range c.holds {
			pv, err := Parse(v)
			if err != nil {
				t.Fatal(err)
			}
			if got := r.Holds(pv); got != want {
				t.Errorf("%q holds %s: %v, want %v", c.in, v, got, want)
			}
		}
	}
	for in, entry := range map[string]int{"": 0, " , ": 0, "1.0": 1, "=> 1.0": 1, ">= 1": 1, ">= 1.0, ~ 2.0": 2, "(>= 1.0": 1, ">= r56550": 1, "pkg (>= 1.0)": 1} {
		_, err := ParseRange(in)
		var e *Error
		if !errors.As(err, &e) || e.Entry != entry {
			t.Errorf("ParseRange(%q) = %v, want a refusal of part %d", in, err, entry)
		}
	}
	for name, base := range map[string]bool{"stats": true, "grDevices": true, "tcltk": true, "utils": true, "Stats": false, "Matrix": false, "R": false} {
		if BasePackage(name) != base {
			t.Errorf("BasePackage(%q) = %v", name, !base)
		}
	}
}

// TestR_CRAN_025_Uses: a dependency field is read into the packages it names, each once with the conditions of all its entries, the base
// packages marked, and R's own conditions apart; a field R refuses is refused. Strings only, microseconds.
func TestR_CRAN_025_Uses(t *testing.T) {
	uses, r, err := Uses("R (>= 4.1), methods, Rcpp (>= 1.0.7),\n  Rcpp (< 2.0), stats4, R (!= 4.2.0)")
	if err != nil {
		t.Fatal(err)
	}
	got := ""
	for _, u := range uses {
		got += u.Name + "[" + u.Range.String() + "]"
		if u.Base {
			got += "base"
		}
		got += ";"
	}
	if want := "methods[]base;Rcpp[>= 1.0.7, < 2.0];stats4[]base;"; got != want {
		t.Errorf("Uses = %s, want %s", got, want)
	}
	if r.String() != ">= 4.1, != 4.2.0" {
		t.Errorf("R's range = %q", r.String())
	}
	if uses, r, err := Uses("  "); err != nil || uses != nil || r != nil {
		t.Errorf("an empty field = %v, %v, %v", uses, r, err)
	}
	if _, _, err := Uses("Rcpp (>> 1.0)"); err == nil {
		t.Error("a field R refuses was read")
	}
}
