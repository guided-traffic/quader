package page

import (
	"encoding/xml"
	"os"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"testing"
)

// bastionFavicon is the Bastion's favicon as web/scripts/brand-logo.mjs writes it from MARKS.bastion, the one source of the tower.
const bastionFavicon = "../../../../web/src/bastion/public/favicon.svg"

// TestR_BAS_123_TheRefusalPageDrawsTheBastionsMarkAsTheGeneratorWritesIt: the refusal page's bar draws the Bastion's tower with the
// stones, the coloured merlon and the two colours of each scheme the generator writes into the Bastion's favicon, and names it
// "Bastion" with "by Quader" beneath it in spaced capitals, lower case in the markup (Q-UI-1617). Reads one file of under a kilobyte; milliseconds.
func TestR_BAS_123_TheRefusalPageDrawsTheBastionsMarkAsTheGeneratorWritesIt(t *testing.T) {
	src, err := os.ReadFile(bastionFavicon)
	if err != nil {
		t.Fatal(err)
	}
	var svg struct {
		Style string `xml:"style"`
		Rects []struct {
			Class string `xml:"class,attr"`
			X     string `xml:"x,attr"`
			Y     string `xml:"y,attr"`
			W     string `xml:"width,attr"`
			H     string `xml:"height,attr"`
		} `xml:"rect"`
	}
	if err := xml.Unmarshal(src, &svg); err != nil {
		t.Fatal(err)
	}
	var stones [][4]int
	var colored [][4]int
	for _, r := range svg.Rects {
		var box [4]int
		for i, v := range []string{r.X, r.Y, r.W, r.H} {
			if box[i], err = strconv.Atoi(v); err != nil {
				t.Fatalf("rect %+v: %v", r, err)
			}
		}
		if r.Class == "c" {
			colored = append(colored, box)
		} else {
			stones = append(stones, box)
		}
	}
	if !slices.Equal(stones, markStones()) || len(colored) != 1 || colored[0] != markColored() {
		t.Errorf("the page's tower is %v with %v, the generator's %v with %v", markStones(), markColored(), stones, colored)
	}

	// The favicon's style: the light scheme's stone and coloured fill, then the dark scheme's under prefers-color-scheme.
	fills := regexp.MustCompile(`\.s\{fill:(#[0-9a-f]{6})\}\.c\{fill:(#[0-9a-f]{6})\}`).FindAllStringSubmatch(svg.Style, -1)
	for theme := range refusalPalettes() {
		light, dark, ok := strings.Cut(refusalCSS(theme), "@media (prefers-color-scheme:dark)")
		if len(fills) != 2 || !ok {
			t.Fatalf("style %q, css %q", svg.Style, refusalCSS(theme))
		}
		for _, c := range []struct{ css, stone, accent string }{{light, fills[0][1], fills[0][2]}, {dark, fills[1][1], fills[1][2]}} {
			if !strings.Contains(c.css, "--stone:"+c.stone) || !strings.Contains(c.css, "--accent:"+c.accent) {
				t.Errorf("%s: the page's colours differ from the generator's %s and %s:\n%s", theme, c.stone, c.accent, c.css)
			}
		}
	}

	page := string(NewRenderer().RefusalPage(Refusal{Locale: "en", Seconds: 2}, "n0nce"))
	if !strings.Contains(page, `<rect class="accent" x="24" y="4" width="16" height="16" rx="1.5"></rect>`) ||
		!strings.Contains(page, `<span class="name"><span translate="no">Bastion</span> <span class="by" translate="no">by Quader</span></span>`) ||
		!strings.Contains(refusalRules, "letter-spacing:.12em;line-height:.8125rem;text-transform:uppercase}") {
		t.Errorf("the bar names no Bastion by Quader or draws no tower:\n%s", page)
	}
}

// The stylesheets that hold the two themes' tokens: Cold's with every form, Warm's colours over them (api-and-ui.md R-UI-293).
const (
	coldTokens = "../../../../web/src/styles/_tokens.scss"
	warmTokens = "../../../../web/src/styles/_theme-warm.scss"
)

// TestR_BAS_128_TheRefusalPageTakesTheInstallationsThemeAsTheShellDrawsIt (api-and-ui.md R-UI-294): each theme's colours of the
// refusal page are the shell's tokens of that theme, the light and the dark value of each; the page names its theme in its root element
// and draws it, and a theme this build does not know is the factory theme, Warm. Reads two stylesheets of a few kilobytes; milliseconds.
func TestR_BAS_128_TheRefusalPageTakesTheInstallationsThemeAsTheShellDrawsIt(t *testing.T) {
	token := func(file, name string) [2]string {
		t.Helper()
		src, err := os.ReadFile(file)
		if err != nil {
			t.Fatal(err)
		}
		m := regexp.MustCompile(`(?m)^\s*--quader-` + name + `:\s*light-dark\((#[0-9a-f]{6}),\s*(#[0-9a-f]{6})\);`).FindSubmatch(src)
		if m == nil {
			t.Fatalf("%s holds no light-dark pair of --quader-%s", file, name)
		}
		return [2]string{string(m[1]), string(m[2])}
	}
	files := map[string]string{"cold": coldTokens, "warm": warmTokens}
	if len(refusalPalettes()) != len(files) {
		t.Fatalf("the page knows the themes %v", refusalPalettes())
	}
	for theme, p := range refusalPalettes() {
		for _, c := range []struct {
			name string
			got  [2]string
		}{
			{"surface", p.bg},
			{"on-surface", p.fg},
			{"nav-bg", p.nav},
			{"nav-fg", p.navfg},
			{"nav-fg-muted", p.navmuted},
			{"text-muted", p.muted},
			{"heading", p.heading},
		} {
			if want := token(files[theme], c.name); c.got != want {
				t.Errorf("%s: the page's --quader-%s is %v, the shell's %v", theme, c.name, c.got, want)
			}
		}
	}
	for _, c := range []struct{ theme, want string }{{"cold", "cold"}, {"warm", "warm"}, {"", "warm"}, {"dark", "warm"}} {
		page := string(NewRenderer().RefusalPage(Refusal{Locale: "de", Seconds: 2, Theme: c.theme}, "n0nce"))
		if !strings.Contains(page, `<html lang="de" data-theme="`+c.want+`">`) || !strings.Contains(page, "--nav:"+refusalPalettes()[c.want].nav[0]+";") {
			t.Errorf("%q: the page is not drawn in %s:\n%s", c.theme, c.want, page)
		}
	}
}
