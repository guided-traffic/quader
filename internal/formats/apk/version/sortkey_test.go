package version

import (
	"bufio"
	"bytes"
	"os"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats/versionkey"
)

// TestR_APK_005_TheSortKeyOrdersAsCompare: over every two versions of testdata/order.txt (the 200 pairs of apk-tools' answers, about
// 330 versions) the stored key orders as Compare wherever Compare is not zero, and two different strings have different keys; a string
// outside the grammar is no version. Unit, milliseconds.
func TestR_APK_005_TheSortKeyOrdersAsCompare(t *testing.T) {
	f, err := os.Open("testdata/order.txt")
	if err != nil {
		t.Fatal(err)
	}
	defer func() { _ = f.Close() }()
	seen := map[string]bool{}
	var vs []string
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		fields := strings.Fields(sc.Text())
		for _, v := range []string{fields[0], fields[2]} {
			if !seen[v] {
				seen[v] = true
				vs = append(vs, v)
			}
		}
	}
	vs = append(vs, "1.01", "1.1", "1.001", "1.0", "1.00", "01.2", "1.2", "1.2_rc", "1.2_rc0", "1.2~ab", "1.2~b-r1", "1.2a_p1")
	for _, a := range vs {
		ka := SortKey(a)
		if ka[0] != versionkey.Version {
			t.Fatalf("%q is a version, its key is of the class %d", a, ka[0])
		}
		for _, b := range vs {
			kb := SortKey(b)
			c, d := Compare(a, b), bytes.Compare(ka, kb)
			switch {
			case c != 0 && sign(d) != c:
				t.Errorf("Compare(%q, %q) = %d, the keys %d", a, b, c, d)
			case a != b && d == 0:
				t.Errorf("%q and %q have one key", a, b)
			}
		}
	}
	if k := SortKey("1.0-r"); k[0] != versionkey.NotVersion {
		t.Errorf("1.0-r is no version, its key is of the class %d", k[0])
	}
}

func sign(n int) int {
	switch {
	case n < 0:
		return -1
	case n > 0:
		return 1
	}
	return 0
}
