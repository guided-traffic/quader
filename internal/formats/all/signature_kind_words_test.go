package all

import (
	"os"
	"regexp"
	"strings"
	"testing"

	"github.com/guided-traffic/quader/internal/formats"
)

// TestR_SIG_009_EveryKindTheSentenceNamesHasItsWords: the details of an artifact without a signature list the kinds of its format that
// count for the badge ("Signatures this format knows: …", R-SIG-009), by the descriptor's English names. Each such kind (role publisher
// or provenance) of every registered format has its words in `kindNames` of web/src/app/views/signatures/signature-words.ts, whose
// English is the name word for word, and a German target in messages.de.xlf, so that a German page names no kind in English. A kind a
// format adds or renames, and an entry no format declares any more, fail here. Milliseconds, the two files only.
func TestR_SIG_009_EveryKindTheSentenceNamesHasItsWords(t *testing.T) {
	src, err := os.ReadFile("../../../web/src/app/views/signatures/signature-words.ts")
	if err != nil {
		t.Fatal(err)
	}
	entry := regexp.MustCompile("(?m)^\\s*'([^']+)': \\$localize`:@@(sig\\.kind-name\\.[^:]+):([^`]*)`,$")
	units := map[string]string{} // name -> unit id
	for _, m := range entry.FindAllStringSubmatch(string(src), -1) {
		if m[1] != m[3] {
			t.Errorf("the entry %q says %q in English", m[1], m[3])
		}
		units[m[1]] = m[2]
	}
	german := germanUnits(t)
	declared := map[string]bool{}
	for _, f := range formats.List() {
		a := f.Signatures()
		if a == nil {
			continue
		}
		for _, k := range a.Declaration().Kinds {
			if k.Role != formats.SignatureRolePublisher && k.Role != formats.SignatureRoleProvenance {
				continue
			}
			declared[k.Name] = true
			id, ok := units[k.Name]
			if !ok {
				t.Errorf("%s: the kind %q has no words in signature-words.ts", f.Descriptor().ID, k.Name)
				continue
			}
			if strings.TrimSpace(german[id]) == "" {
				t.Errorf("%s: messages.de.xlf has no German words for the kind %q (%s)", f.Descriptor().ID, k.Name, id)
			}
		}
	}
	for name := range units {
		if !declared[name] {
			t.Errorf("signature-words.ts words the kind %q, which no registered format declares with a role the sentence lists", name)
		}
	}
}
