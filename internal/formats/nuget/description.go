package nuget

import (
	"encoding/json"
	"strings"

	"github.com/guided-traffic/quader/internal/formats/nuget/rows"
)

// A Chocolatey package's description is Markdown (formats/nuget.md Q-NUGET-254): Chocolatey's own pages render it, and its packages
// write headings, lists and links in it. Quader shows it as the package's README, rendered by the README renderer under its policy for
// untrusted markup (api-and-ui.md R-UI-008), and in a line (a list's row, a search hit, a page's heading) the .nuspec's summary, else
// the description's first paragraph of prose. The descriptions of nuget.org and the PowerShell Gallery are plain text and stay as written.
//
//	Chocolatey (rows.IsChocolatey)   README: the embedded README, else the description   line: summary, else the first paragraph
//	every other package              README: the embedded README                         line: description, else summary

// chocolateyLine is the line a Chocolatey package's description is shown as: the summary where there is one, else the description's
// first paragraph of prose.
func chocolateyLine(summary, description string) string {
	if s := strings.TrimSpace(summary); s != "" {
		return s
	}
	return firstParagraph(description)
}

// firstParagraph is the first paragraph of prose of a Markdown text, its lines joined by a space: the first run of lines that are not
// blank and whose first line opens no other block (a heading, a list, a quote, a fence, a table, HTML, a rule or indented code). Its
// inline marks stay as written. "" for a text without one.
func firstParagraph(md string) string {
	var lines []string
	fence := ""
	for _, l := range strings.Split(strings.ReplaceAll(md, "\r\n", "\n"), "\n") {
		t := strings.TrimSpace(l)
		if fence != "" {
			if strings.HasPrefix(t, fence) {
				fence = "" // the fence's code is no prose
			}
			continue
		}
		if len(lines) == 0 && (strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~")) {
			fence = t[:3]
			continue
		}
		switch {
		case t == "" && len(lines) > 0:
			return strings.Join(lines, " ")
		case t == "":
		case len(lines) == 0 && opensBlock(l):
		case len(lines) > 0 && (opensBlock(l) || underline(t)):
			return strings.Join(lines, " ")
		default:
			lines = append(lines, t)
		}
	}
	return strings.Join(lines, " ")
}

// opensBlock says that a line opens a block other than a paragraph.
func opensBlock(line string) bool {
	if strings.HasPrefix(line, "    ") || strings.HasPrefix(line, "\t") {
		return true // indented code
	}
	t := strings.TrimSpace(line)
	for _, p := range []string{"#", ">", "|", "<", "```", "~~~", "- ", "* ", "+ "} {
		if strings.HasPrefix(t, p) {
			return true
		}
	}
	if t == "-" || t == "*" || t == "+" || underline(t) {
		return true
	}
	digits := len(t) - len(strings.TrimLeft(t, "0123456789"))
	return digits > 0 && digits <= 9 && len(t) > digits && (t[digits] == '.' || t[digits] == ')') &&
		(len(t) == digits+1 || t[digits+1] == ' ')
}

// underline says that a line is a rule or a heading's underline: three or more of one of - * _ =, spaces between them allowed.
func underline(t string) bool {
	s := strings.ReplaceAll(t, " ", "")
	if len(s) < 3 {
		return false
	}
	return strings.Trim(s, string(s[0])) == "" && strings.ContainsRune("-*_=", rune(s[0]))
}

// chocolateyEntry says whether a feed entry carried as a catalog entry marks a Chocolatey package: one of the five addresses of its
// .nuspec, by the rule of a stored version (rows.IsChocolatey).
func chocolateyEntry(e map[string]json.RawMessage) bool {
	raw, err := json.Marshal(e)
	return err == nil && rows.IsChocolatey(raw)
}
