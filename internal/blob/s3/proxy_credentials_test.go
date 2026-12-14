package s3

import (
	"errors"
	"testing"
	"time"
)

// TestR_STOR_034_TheProxyCredentialFile: the file holds one line user:password (a colon in the password is kept), is read again
// once fileReread has passed so a rotated Secret applies, and a malformed or unreadable file fails the request instead of
// sending the proxy no credential.
func TestR_STOR_034_TheProxyCredentialFile(t *testing.T) {
	now := time.Unix(1_000_000, 0)
	content, readErr := "quader:pa:ss", error(nil)
	reads := 0
	p := &proxyCredentials{file: "/run/proxy", now: func() time.Time { return now }, read: func(string) (string, error) {
		reads++
		return content, readErr
	}}
	check := func(wantUser, wantPass string, wantErr bool) {
		t.Helper()
		user, pass, err := p.get()
		if (err != nil) != wantErr || user != wantUser || string(pass) != wantPass {
			t.Fatalf("got %q %q %v; want %q %q error=%v", user, pass, err, wantUser, wantPass, wantErr)
		}
	}
	check("quader", "pa:ss", false)
	content = "rotated:new"
	check("quader", "pa:ss", false) // within fileReread the file is not read again
	if reads != 1 {
		t.Fatalf("read %d times, want 1", reads)
	}
	now = now.Add(fileReread)
	check("rotated", "new", false)
	for _, bad := range []string{"no-colon", ":password-without-user", "a:b\nc:d"} {
		content = bad
		now = now.Add(fileReread)
		check("", "", true)
	}
	content, readErr = "", errors.New("gone")
	now = now.Add(fileReread)
	check("", "", true)
}
