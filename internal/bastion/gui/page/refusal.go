package page

import (
	"bytes"
	"html/template"
	"strconv"
)

// Refusal is the page a visitor reads when the class gui refuses a page's address (R-BAS-123, P9b's open point 3): the Bastion's
// shape (the bar with the Bastion's mark and name, a heading, the sentence, the footer), drawn by the document alone, since every file of the
// application would be refused as well: its styles carry the page's nonce, it runs no script, and it loads itself again after the
// wait (a refresh, which no policy of the page forbids and which needs no script).
type Refusal struct {
	Locale string
	// Seconds is the wait of Retry-After, whole seconds, at least one.
	Seconds int64
	// Blocked is a refusal of an address on the block list (R-BAS-037) rather than one over the class's rate.
	Blocked bool
	// Unavailable is the page of a disabled Bastion (R-BAS-133): "Not available", as an outage reads.
	Unavailable bool
	// Legal are the footer's links: the imprint and the privacy notice that have a text.
	Legal []Link
	// Theme is the installation's theme (api-and-ui.md R-UI-294), "cold" or "warm"; any other value is the factory theme, Warm.
	Theme string
}

// The stones of the Bastion's mark, the tower, on its 64 grid (Q-UI-1617): the plain ones and the coloured merlon, as
// web/scripts/brand-logo.mjs writes them (MARKS.bastion); a unit test holds them equal to its web/src/bastion/public/favicon.svg.
func markStones() [][4]int {
	return [][4]int{{4, 4, 12, 16}, {48, 4, 12, 16}, {4, 24, 24, 16}, {32, 24, 28, 16}, {12, 44, 24, 16}, {40, 44, 12, 16}}
}

func markColored() [4]int { return [4]int{24, 4, 16, 16} }

// refusalPalette is one theme's colours of the page, each the token of the shell it stands for (api-and-ui.md R-UI-293): the surface
// (--quader-surface), its text (--quader-on-surface), the bar (--quader-nav-bg, --quader-nav-fg, --quader-nav-fg-muted), the muted text
// (--quader-text-muted) and the heading (--quader-heading), each as its light and its dark value. A unit test holds them equal to
// _tokens.scss (Cold) and _theme-warm.scss (Warm).
type refusalPalette struct {
	bg, fg, nav, navfg, navmuted, muted, heading [2]string
}

// refusalPalettes are the two themes' colours; a theme this build does not know takes the factory theme's, Warm's.
func refusalPalettes() map[string]refusalPalette {
	return map[string]refusalPalette{
		"cold": {
			bg: [2]string{"#ffffff", "#18171d"}, fg: [2]string{"#3a383f", "#ececef"}, nav: [2]string{"#ececef", "#28272d"},
			navfg: [2]string{"#3a383f", "#ececef"}, navmuted: [2]string{"#626168", "#bfbfc3"}, muted: [2]string{"#626168", "#bfbfc3"},
			heading: [2]string{"#18171d", "#ffffff"},
		},
		"warm": {
			bg: [2]string{"#ffffff", "#1b1917"}, fg: [2]string{"#4a4a4a", "#ece7e3"}, nav: [2]string{"#f5f1f0", "#23201e"},
			navfg: [2]string{"#4a4a4a", "#ece7e3"}, navmuted: [2]string{"#616161", "#c4bcb6"}, muted: [2]string{"#6a6a6a", "#c4bcb6"},
			heading: [2]string{"#161616", "#fbf8f6"},
		},
	}
}

// refusalFactoryTheme is the theme of a page whose theme this build does not know (api-and-ui.md R-UI-294).
const refusalFactoryTheme = "warm"

// The mark's two colours in each scheme, the same in every theme: the generator's (the same unit test holds them equal).
var (
	markStone  = [2]string{"#28272d", "#ececef"}
	markAccent = [2]string{"#b4690e", "#e9a13b"}
)

// refusalCSS is the shell's look in a few rules (web/src/styles/_tokens.scss and _shell.scss) in the colours of the theme: the bar's
// and the surface's colours in both schemes, the system's font, the lockup's "Bastion" in the bar's Bold with "by Quader" beneath it
// small, spaced, in capitals and in the bar's muted tone (--quader-nav-fg-muted), the heading of the not-ready page, the muted footer.
func refusalCSS(theme string) string {
	p, ok := refusalPalettes()[theme]
	if !ok {
		p = refusalPalettes()[refusalFactoryTheme]
	}
	vars := func(i int) string {
		return "--bg:" + p.bg[i] + ";--fg:" + p.fg[i] + ";--nav:" + p.nav[i] + ";--navfg:" + p.navfg[i] + ";--navmuted:" + p.navmuted[i] +
			";--muted:" + p.muted[i] + ";--heading:" + p.heading[i] + ";--stone:" + markStone[i] + ";--accent:" + markAccent[i]
	}
	return `:root{color-scheme:light dark;` + vars(0) + `}` +
		`@media (prefers-color-scheme:dark){:root{` + vars(1) + `}}` + refusalRules
}

// refusalRules are the page's rules, the same in every theme.
const refusalRules = `html,body{block-size:100%}` +
	`body{margin:0;display:flex;flex-direction:column;background:var(--bg);color:var(--fg);` +
	`font:400 .875rem/1.5 system-ui,-apple-system,'Segoe UI',Roboto,'Noto Sans',Ubuntu,sans-serif}` +
	`header{flex:none;display:flex;align-items:center;block-size:3rem;padding-inline:12px 8px;background:var(--nav);color:var(--navfg)}` +
	`.product{display:inline-flex;align-items:center;gap:10px;padding:4px 8px;color:inherit;font-size:1.125rem;font-weight:700;` +
	`text-decoration:none}.name{display:flex;flex-direction:column;align-items:flex-start}.name>span{line-height:1.25rem}` +
	`.name>.by{color:var(--navmuted);font-size:.59375rem;font-weight:600;letter-spacing:.12em;line-height:.8125rem;text-transform:uppercase}` +
	`.product svg{block-size:2rem;inline-size:2rem}.stone{fill:var(--stone)}.accent{fill:var(--accent)}` +
	`main{flex:1 0 auto;display:flex;flex-direction:column;padding:24px 32px}` +
	`h1{margin:0 0 16px;color:var(--heading);font-size:1.375rem;font-weight:400;line-height:1.75rem}p{margin:0 0 16px}` +
	`.muted{color:var(--muted)}` +
	`footer{margin-block-start:auto}footer ul{display:flex;flex-wrap:wrap;justify-content:center;gap:4px 20px;margin:0;padding:32px 0 0;list-style:none;` +
	`font-size:.75rem;line-height:1rem}` +
	`footer a{color:var(--muted);text-decoration:none}footer a:hover{text-decoration:underline}` +
	`@media (max-width:37.49rem){main{padding:16px}}`

const refusalTemplate = `<!doctype html>` +
	`<html lang="{{.Locale}}" data-theme="{{.Theme}}"><head><meta charset="utf-8">` +
	`<meta name="viewport" content="width=device-width, initial-scale=1">` +
	`<meta name="robots" content="noindex">` +
	`<meta http-equiv="refresh" content="{{.Seconds}}">` +
	`<title>{{.Title}}</title>` +
	`<style nonce="{{.Nonce}}">{{.CSS}}</style></head>` +
	`<body><header><a class="product" href="/ui/{{.Locale}}/">` +
	`<svg viewBox="0 0 64 64" aria-hidden="true" focusable="false">` +
	`{{range .Stones}}<rect class="stone" x="{{index . 0}}" y="{{index . 1}}" width="{{index . 2}}" height="{{index . 3}}" rx="1.5"></rect>{{end}}` +
	`<rect class="accent" x="{{index .Colored 0}}" y="{{index .Colored 1}}" width="{{index .Colored 2}}" height="{{index .Colored 3}}" rx="1.5"></rect>` +
	`</svg><span class="name"><span translate="no">Bastion</span> <span class="by" translate="no">by Quader</span></span></a></header>` +
	`<main><h1>{{.Heading}}</h1><p>{{.Text}}</p><p class="muted">{{.Again}}</p>` +
	`{{if .Legal}}<footer><ul>{{range .Legal}}<li><a href="{{.Href}}">{{.Text}}</a></li>{{end}}</ul></footer>{{end}}` +
	`</main></body></html>`

// themeOf is the theme the page shows: t where this build knows it, else the factory theme.
func themeOf(t string) string {
	if _, ok := refusalPalettes()[t]; ok {
		return t
	}
	return refusalFactoryTheme
}

// RefusalPage writes the page of a refusal with the nonce of its policy.
func (rd *Renderer) RefusalPage(r Refusal, nonce string) []byte {
	t := TextsOf(r.Locale)
	secs := max(r.Seconds, 1)
	heading, text := t.TooManyHeading, t.TooManyText(secs)
	switch {
	case r.Unavailable:
		heading, text = t.UnavailableHeading, t.UnavailableText
	case r.Blocked:
		text = t.BlockedText(secs)
	}
	var b bytes.Buffer
	err := rd.refusal.Execute(&b, struct {
		Locale, Theme, Seconds, Title, Nonce, Heading, Text, Again string
		CSS                                                        template.CSS
		Stones                                                     [][4]int
		Colored                                                    [4]int
		Legal                                                      []Link
	}{
		r.Locale, themeOf(r.Theme), strconv.FormatInt(secs, 10), FullTitle(heading), nonce, heading, text, t.Again,
		template.CSS(refusalCSS(r.Theme)), markStones(), markColored(), r.Legal, //nolint:gosec // the package's own constant rules
	})
	if err != nil {
		panic(err) // the template and its data are this package's own
	}
	return b.Bytes()
}
