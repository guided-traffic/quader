package huggingface

import (
	_ "embed" // the settings schema
	"encoding/json"
	"regexp"
	"strings"
	"unicode/utf8"
)

// settingsSchema is the JSON Schema 2020-12 of the huggingface member of a repository document (R-HF-012). The repository service
// validates the member against it when a document is written, and GET /api/v1/formats serves it to the create form.
//
//go:embed settings.schema.json
var settingsSchema []byte

// DefaultDownloadFiles is the value in the field of huggingface.downloadFiles (Q-HF-12): what from_pretrained reads of a safetensors
// model at its top level.
func DefaultDownloadFiles() []string {
	return []string{"*.json", "*.safetensors", "*.txt", "*.model", "*.jinja"}
}

// settings are the members of the huggingface section of a repository document.
type settings struct {
	// DownloadFiles are the patterns of the files a probe of a model's information downloads ahead (R-HF-012); a dataset's reads none
	// (R-HF-044).
	DownloadFiles []string
}

// settingsOf reads the member, with the defaults for what it leaves out. The member was validated against the schema when it was
// written, so a member that does not parse is read as the defaults.
func settingsOf(raw json.RawMessage) settings {
	s := settings{DownloadFiles: DefaultDownloadFiles()}
	if len(raw) == 0 {
		return s
	}
	var doc struct {
		DownloadFiles *[]string `json:"downloadFiles"`
	}
	if json.Unmarshal(raw, &doc) == nil && doc.DownloadFiles != nil {
		s.DownloadFiles = *doc.DownloadFiles
	}
	return s
}

// fileMatcher matches the file paths of a commit against the patterns of downloadFiles (R-HF-012): "*" matches within a segment, "**"
// across segments, every other character itself. A pattern without "/" matches a file at the top level only, as from_pretrained reads
// it (*.json is config.json, not onnx/config.json). The patterns are compiled to one regular expression, whose matching time is linear
// in the path whatever the stars.
type fileMatcher struct{ re *regexp.Regexp }

// newFileMatcher compiles the patterns; nil matches nothing.
func newFileMatcher(patterns []string) fileMatcher {
	if len(patterns) == 0 {
		return fileMatcher{}
	}
	alts := make([]string, 0, len(patterns))
	for _, p := range patterns {
		alts = append(alts, globExpr(p))
	}
	re, err := regexp.Compile(`^(?:` + strings.Join(alts, "|") + `)$`)
	if err != nil { // cannot happen: every literal is quoted
		return fileMatcher{}
	}
	return fileMatcher{re: re}
}

// Match reports whether a file path matches one of the patterns.
func (m fileMatcher) Match(path string) bool { return m.re != nil && m.re.MatchString(path) }

// globExpr is the regular expression of one pattern.
func globExpr(p string) string {
	var b strings.Builder
	for i := 0; i < len(p); {
		switch {
		case strings.HasPrefix(p[i:], "**/"):
			b.WriteString(`(?:.*/)?`)
			i += 3
		case strings.HasPrefix(p[i:], "**"):
			b.WriteString(`.*`)
			i += 2
		case p[i] == '*':
			b.WriteString(`[^/]*`)
			i++
		default:
			r, n := utf8.DecodeRuneInString(p[i:])
			b.WriteString(regexp.QuoteMeta(string(r)))
			i += n
		}
	}
	return b.String()
}
