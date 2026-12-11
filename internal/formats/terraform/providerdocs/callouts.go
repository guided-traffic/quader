package providerdocs

import "strings"

// Callouts turns the registry's callouts into block quotes before a page is rendered (R-TF-023): a paragraph that starts with "->",
// "~>" or "!>" is a note or a warning on registry.terraform.io (the registry's provider documentation page), and CommonMark would show
// the sigil as text. Lines inside a fenced code block are left alone.
func Callouts(md string) string {
	lines := strings.Split(md, "\n")
	fence := ""
	paragraphStart := true
	for i, l := range lines {
		t := strings.TrimLeft(l, " ")
		switch {
		case fence != "":
			if strings.HasPrefix(t, fence) {
				fence = ""
			}
			continue
		case strings.HasPrefix(t, "```") || strings.HasPrefix(t, "~~~"):
			fence = t[:3]
			paragraphStart = false
			continue
		}
		if strings.TrimSpace(l) == "" {
			paragraphStart = true
			continue
		}
		if paragraphStart && len(l)-len(t) < 4 {
			for _, sigil := range [...]string{"->", "~>", "!>"} {
				if rest, ok := strings.CutPrefix(t, sigil); ok {
					lines[i] = ">" + rest
					break
				}
			}
		}
		paragraphStart = false
	}
	return strings.Join(lines, "\n")
}
