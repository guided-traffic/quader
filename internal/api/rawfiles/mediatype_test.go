package rawfiles

import (
	"net/http/httptest"
	"testing"
)

// TestR_GENERIC_017_AFormsTypeIsNoFilesType: wget and PowerShell put the type of a form on a body they were not given a type for;
// such a deploy stores none.
func TestR_GENERIC_017_AFormsTypeIsNoFilesType(t *testing.T) {
	for _, v := range []string{"application/x-www-form-urlencoded", "Application/X-WWW-Form-Urlencoded; charset=utf-8"} {
		r := httptest.NewRequest("PUT", "/files/it/r/a", nil)
		r.Header.Set("Content-Type", v)
		if got, err := mediaType(r); err != nil || got != "" {
			t.Errorf("mediaType(%q) = %q, %v", v, got, err)
		}
	}
}

func TestR_STOR_007_TheStoredMediaTypeIsParsedAndNormalised(t *testing.T) {
	for _, c := range []struct {
		in, want string
		ok       bool
	}{
		{"", "", true},
		{"application/octet-stream", "", true}, // names no type: the table's for the name is stored (Q-OPS-487)
		{"Text/HTML; Charset=UTF-8", "text/html; charset=UTF-8", true},
		{`text/plain; name="a b"`, `text/plain; name="a b"`, true},
		{"not a media type", "", false},
		{"text/html; <script>", "", false},
		{"text/html;;", "", false},
	} {
		t.Run("R-STOR-007 "+c.in, func(t *testing.T) {
			r := httptest.NewRequest("PUT", "/files/it/r/a", nil)
			r.Header.Set("Content-Type", c.in)
			got, err := mediaType(r)
			if c.ok != (err == nil) || got != c.want {
				t.Fatalf("mediaType(%q) = %q, %v", c.in, got, err)
			}
		})
	}
}
