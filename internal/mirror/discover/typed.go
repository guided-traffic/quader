package discover

import (
	"net/url"
	"regexp"
	"strings"
)

// What a person types into the lookup of the tab Upstream (remote-curation.md R-CUR-029, Q-CUR-286): the name as the provider's page shows
// it, and as often the install command that page offers to copy or the page's own address. A format's lookup reads each of them as the
// name it holds ([LookupReader]). The command's and the page's part are the same for every format and read here ([Copied.Read]); the
// name's own forms (a version after it, a default namespace before it, the case the ecosystem folds) are the format's.
//
//	"docker pull nginx:1.27"              ─▶ Copied.Read ─▶ "nginx:1.27"         ─▶ the format ─▶ library/nginx, version 1.27
//	"https://pypi.org/project/requests/"  ─▶ Copied.Read ─▶ "requests"           ─▶ the format ─▶ requests
//	"helm install r prom/x --version 1.2" ─▶ Copied.Read ─▶ "prom/x", version 1.2 ─▶ the format ─▶ x, version 1.2

// Typed is the text of a lookup read as a package's name and the version it names.
type Typed struct {
	// Name is the package's name as the repository stores it: what the search guard is asked about and the upstream is asked for.
	Name string
	// Version is the version the text names beside the name ("" for none): an image's tag, a pinned requirement, a flag's value. The
	// lookup shows the versions it matches first (Q-CUR-288).
	Version string
}

// LookupReader is the reading of a lookup's text a format's catalogue implements (R-CUR-029, Q-CUR-286): the engine calls it before the
// search guard and before any request, so that the guard is asked about the name the upstream is asked for and a text of no shape reaches
// no upstream. A catalogue without it is handed the trimmed text.
type LookupReader interface {
	// ReadLookup reads text, trimmed and at most 1,024 bytes, at the upstream whose base URL is base: the name the repository stores and
	// the version the text names. A text of no shape the format reads is the format's shape error (formats.NameShapeError, validation_failed on /name).
	// Reading a name it answered answers the same name.
	ReadLookup(base *url.URL, text string) (Typed, error)
}

// Copied is how the install commands of a format and the pages of its providers' sites carry a package's name (Q-CUR-286).
type Copied struct {
	Commands []Command
	Pages    []SitePage
}

// Command is an install command a provider's page or a README shows.
type Command struct {
	// Words are the words that start it, as a shell splits them: "docker pull", "python -m pip install". A leading sudo, a shell prompt
	// ($, #, >, PS>, PM>) and a notebook's ! or % before the first word are passed over, and so is a flag between two of its words
	// ("dnf --enablerepo=crb install").
	Words string
	// Valued are its flags that take the next word as their value ("-c" of conda install); every other word that starts with "-" is a
	// flag of its own. A flag written --flag=value takes nothing more.
	Valued []string
	// VersionFlag is the flag whose value is the version (helm's "--version"); it takes the next word as Valued's flags do.
	VersionFlag string
	// Last takes the last argument as the name (helm install <release> <chart>); the first one otherwise.
	Last bool
}

// SitePage is a page of a provider's site whose address names a package.
type SitePage struct {
	// Pattern is matched against the address's host and path, "<host><path>": the host in lower case, the path unescaped, without a
	// query or a fragment. Its groups named name hold the name's parts, joined by Join ("/" where Join is empty); a group named version
	// holds the version.
	Pattern *regexp.Regexp
	Join    string
}

// Read reads a lookup's text as a person copies it: the address of one of the Pages, one of the Commands (the first of the commands
// joined by &&, ;, | or a line break that is one of them), or else the text itself, without the quotes around it. Name is what the
// format's name rule reads, which may still carry a version in the format's own way ("nginx:1.27", "requests==2.32.3"); Version is the
// version a page's address or a command's flag names. A command of the list without an argument reads as the empty name.
func (c Copied) Read(text string) Typed {
	text = unquote(strings.TrimSpace(text))
	if t, ok := c.page(text); ok {
		return t
	}
	for _, seg := range segments(text) {
		words := dropPrompt(shellFields(seg))
		for _, cmd := range c.Commands {
			arg, version, ok := cmd.read(words)
			if !ok {
				continue
			}
			if t, ok := c.page(arg); ok {
				if t.Version == "" {
					t.Version = version
				}
				return t
			}
			return Typed{Name: arg, Version: version}
		}
	}
	return Typed{Name: text}
}

// page reads text as the address of one of the pages.
func (c Copied) page(text string) (Typed, bool) {
	lower := strings.ToLower(text)
	if !strings.HasPrefix(lower, "https://") && !strings.HasPrefix(lower, "http://") {
		return Typed{}, false
	}
	u, err := url.Parse(text)
	if err != nil || u.Host == "" {
		return Typed{}, false
	}
	at := strings.ToLower(u.Hostname()) + u.Path
	for _, p := range c.Pages {
		m := p.Pattern.FindStringSubmatch(at)
		if m == nil {
			continue
		}
		var parts []string
		version := ""
		for i, n := range p.Pattern.SubexpNames() {
			switch {
			case n == "name" && m[i] != "":
				parts = append(parts, m[i])
			case n == "version":
				version = m[i]
			}
		}
		join := p.Join
		if join == "" {
			join = "/"
		}
		return Typed{Name: strings.Join(parts, join), Version: version}, true
	}
	return Typed{}, false
}

// read reads the words of a command line: ok when they start with the command's words, and then its argument and the version its flag
// names.
func (cmd Command) read(words []string) (arg, version string, ok bool) {
	want := strings.Fields(cmd.Words)
	if len(want) == 0 || len(words) < len(want) || !strings.EqualFold(words[0], want[0]) {
		return "", "", false
	}
	// A global flag may stand between the words: dnf --enablerepo=crb install, zypper -n install.
	j := 1
	for _, w := range want[1:] {
		for j < len(words) && !strings.EqualFold(words[j], w) && len(words[j]) > 1 && words[j][0] == '-' {
			if !strings.Contains(words[j], "=") && cmd.valued(words[j]) {
				j++
			}
			j++
		}
		if j >= len(words) || !strings.EqualFold(words[j], w) {
			return "", "", false
		}
		j++
	}
	var args []string
	rest := words[j:]
	for i := 0; i < len(rest); i++ {
		w := rest[i]
		if w == "--" {
			args = append(args, rest[i+1:]...)
			break
		}
		if len(w) < 2 || w[0] != '-' {
			args = append(args, w)
			continue
		}
		flag, value, inline := strings.Cut(w, "=")
		if !cmd.valued(flag) {
			continue
		}
		if !inline {
			if i+1 >= len(rest) {
				break
			}
			i++
			value = rest[i]
		}
		if flag == cmd.VersionFlag {
			version = value
		}
	}
	switch {
	case len(args) == 0:
		return "", version, true
	case cmd.Last:
		return args[len(args)-1], version, true
	}
	return args[0], version, true
}

// valued reports whether flag takes the next word as its value.
func (cmd Command) valued(flag string) bool {
	if flag == cmd.VersionFlag && flag != "" {
		return true
	}
	for _, v := range cmd.Valued {
		if strings.EqualFold(flag, v) {
			return true
		}
	}
	return false
}

// segments are the commands of a line, split at &&, ||, ;, | and line breaks.
func segments(text string) []string {
	return strings.FieldsFunc(strings.NewReplacer("&&", "\n", "||", "\n", ";", "\n", "|", "\n").Replace(text), func(r rune) bool {
		return r == '\n' || r == '\r'
	})
}

// shellFields splits a command line as a shell does, without expansions: words at white space, a quoted part ('…' or "…") kept whole
// without its quotes, a backslash escaping the next character outside single quotes.
func shellFields(s string) []string {
	var out []string
	var b strings.Builder
	in, quote, escaped := false, rune(0), false
	for _, r := range s {
		switch {
		case escaped:
			b.WriteRune(r)
			escaped, in = false, true
		case r == '\\' && quote != '\'':
			escaped = true
		case quote != 0 && r == quote:
			quote = 0
		case quote != 0:
			b.WriteRune(r)
		case r == '\'' || r == '"':
			quote, in = r, true
		case r == ' ' || r == '\t':
			if in {
				out = append(out, b.String())
				b.Reset()
				in = false
			}
		default:
			b.WriteRune(r)
			in = true
		}
	}
	if in {
		out = append(out, b.String())
	}
	return out
}

// dropPrompt passes over what stands before a command a page shows: a shell's prompt, sudo, and the ! or % of a notebook's cell.
func dropPrompt(words []string) []string {
	for len(words) > 0 {
		switch strings.ToLower(words[0]) {
		case "$", "#", ">", "%", "ps>", "pm>", "sudo":
			words = words[1:]
			continue
		}
		break
	}
	if len(words) > 0 && len(words[0]) > 1 && (words[0][0] == '!' || words[0][0] == '%') {
		words = append([]string{words[0][1:]}, words[1:]...)
	}
	return words
}

// unquote takes the quotes or backticks off a text that stands whole between them.
func unquote(s string) string {
	for len(s) >= 2 {
		f, l := s[0], s[len(s)-1]
		if f != l || (f != '"' && f != '\'' && f != '`') {
			break
		}
		s = strings.TrimSpace(s[1 : len(s)-1])
	}
	return s
}

// Pinned is the version a text pins, for the lookup to show first: the text without a leading "=", as it is typed otherwise, "" for a
// range or a wildcard ("^4.17", ">=1.0, <2", "1.*"), which match no version's text.
func Pinned(v string) string {
	v = strings.TrimLeft(strings.TrimSpace(v), "=")
	if v == "" || strings.ContainsAny(v, "^~<>*|,! \t") {
		return ""
	}
	return v
}
