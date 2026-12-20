package conantest

import (
	"encoding/json"
	"sort"
)

// What ConanCenter answers (formats/conan.md R-CONAN-017, its live answers), for the stubs of an upstream: times with milliseconds and
// +0000, references with @_/_, binaries with their settings, options and requirements beside their conaninfo.txt, a 404 of its own form.

// Dated is a revision with its time as ConanCenter writes it.
type Dated struct {
	Revision string `json:"revision"`
	Time     string `json:"time"`
}

// NotFoundJSON is the body of ConanCenter's 404.
const NotFoundJSON = `{"errors": [{"status": 404, "message": "Not Found"}]}`

// LatestJSON is the answer latest.
func LatestJSON(d Dated) []byte { return encode(d) }

// RevisionsJSON is the answer revisions, the newest first as the caller gives them.
func RevisionsJSON(ds ...Dated) []byte { return encode(map[string]any{"revisions": ds}) }

// FilesJSON is the answer files of a revision.
func FilesJSON(r Revision) []byte {
	files := map[string]struct{}{}
	for _, f := range r.Files {
		files[f.Name] = struct{}{}
	}
	return encode(map[string]any{"files": files})
}

// BinariesJSON is the binary search of a recipe revision.
func BinariesJSON(bs ...Revision) []byte {
	type entry struct {
		Settings map[string]string `json:"settings"`
		Options  map[string]string `json:"options"`
		Content  string            `json:"content"`
		Requires []string          `json:"requires"`
	}
	out := map[string]entry{}
	for _, b := range bs {
		out[b.PkgID] = entry{
			Settings: map[string]string{"arch": "x86_64"}, Options: map[string]string{}, Content: string(b.File("conaninfo.txt").Data),
			Requires: []string{},
		}
	}
	return encode(out)
}

// ResultsJSON is the recipe search over references as Conan writes them: name/version[@user[/channel]].
func ResultsJSON(references ...string) []byte {
	out := make([]string, 0, len(references))
	for _, s := range references {
		r := Ref(s)
		user, channel := r.User, r.Channel
		if user == "" {
			user = "_"
		}
		if channel == "" {
			channel = "_"
		}
		out = append(out, r.Name+"/"+r.Version+"@"+user+"/"+channel)
	}
	sort.Strings(out)
	return encode(map[string]any{"results": out})
}

func encode(v any) []byte {
	b, err := json.Marshal(v)
	if err != nil {
		panic(err) // texts and maps of texts always encode
	}
	return b
}
