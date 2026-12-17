//go:build integration

package repokeys

import (
	"net/http"
	"regexp"
	"sort"
	"strings"
	"testing"
	"time"

	v1 "github.com/guided-traffic/quader/internal/api/v1"
	"github.com/guided-traffic/quader/internal/api/v1/apitest"
	"github.com/guided-traffic/quader/internal/openpgp"
)

// TestR_DEB_016_NoReadOfTheAPIAnswersAnImportedPrivateKey: the administrator imports a Debian signing key with its private part (R-DEB-016)
// and then asks every GET of the API document whose path names only the project, the repository and the key's fingerprint, the
// repository's and the key's own reads among them. No answer holds a line of the private key's armor; the key's reads answer its
// public key. One replica, one generated key, answers of a few KiB; about 5 s.
func TestR_DEB_016_NoReadOfTheAPIAnswersAnImportedPrivateKey(t *testing.T) {
	e := newEnv(t)
	const repo = "apt-walk"
	e.localRepo(repo)
	secret, publicArmor, _, err := openpgp.Generate("quader test", time.Now().Add(-time.Hour))
	if err != nil {
		t.Fatal(err)
	}
	private := string(secret)
	a := e.call("admin", "POST", keysPath(repo), map[string]any{"privateKey": private})
	if a.Status != http.StatusCreated {
		t.Fatalf("import: %d %s", a.Status, a.Body)
	}
	print := fp(a.JSON(t))

	// The armor's body lines of 40 characters and more: each is a run of the secret key's base64. Lines the public key's armor holds
	// too may be answered, so only the others count.
	var lines []string
	for _, l := range strings.Split(private, "\n") {
		l = strings.TrimSpace(l)
		if len(l) >= 40 && !strings.HasPrefix(l, "-----") && !strings.HasPrefix(l, "=") {
			lines = append(lines, l)
		}
	}
	var secretLines []string
	for _, l := range lines {
		if !strings.Contains(string(publicArmor), l) {
			secretLines = append(secretLines, l)
		}
	}
	if len(secretLines) == 0 {
		t.Fatal("the armor has no line of its own beside the public key")
	}

	doc, err := apitest.LoadDocument(v1.EmbeddedYAML())
	if err != nil {
		t.Fatal(err)
	}
	params := map[string]string{"projectKey": project, "repoKey": repo, "fingerprint": print}
	param := regexp.MustCompile(`\{([^}]+)\}`)
	var paths []string
	for p, item := range doc.Paths.Map() {
		if item.Get == nil {
			continue
		}
		ok := true
		path := param.ReplaceAllStringFunc(p, func(m string) string {
			v, known := params[m[1:len(m)-1]]
			ok = ok && known
			return v
		})
		if ok {
			paths = append(paths, path)
		}
	}
	sort.Strings(paths)
	if len(paths) < 100 || !containsAll(paths, keysPath(repo), "/api/v1/projects/"+project+"/repositories/"+repo) {
		t.Fatalf("%d paths walked, the key's and the repository's reads among them? %v", len(paths), paths)
	}
	for _, p := range paths {
		got := e.call("admin", "GET", p, nil)
		for _, l := range secretLines {
			if strings.Contains(string(got.Body), l) {
				t.Errorf("GET %s (%d) answers a line of the private key", p, got.Status)
				break
			}
		}
	}
}

func containsAll(have []string, want ...string) bool {
	for _, w := range want {
		found := false
		for _, h := range have {
			found = found || h == w
		}
		if !found {
			return false
		}
	}
	return true
}
