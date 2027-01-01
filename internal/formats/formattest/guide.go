package formattest

import (
	"fmt"
	"regexp"
	"slices"
	"strings"

	"github.com/guided-traffic/quader/internal/formats"
)

// tokenShape is the shape of a token a client sends, in either spelling of R-AUTH-022.
var tokenShape = regexp.MustCompile(`qdr_(pat|sat|cit)_|hf_qdr(pat|sat|cit)`)

// guide is the guide half of check 8 (R-UI-049): a format with clients ships a
// guide that covers every class and client with the required topics, has the
// configure and install snippets the guide's page shows above its sections
// (R-API-070), and obeys the credential rule of the templates in the code a reader
// copies.
func (r *run) guide(tpls []formats.SetupTemplate) {
	secs := r.f.Guide()
	if len(r.d.Clients) == 0 {
		if len(secs) > 0 {
			r.failf("the format has a guide and no clients")
		}
		return
	}
	tabs := map[string]map[string]bool{}
	for _, t := range tpls {
		if tabs[t.Client] == nil {
			tabs[t.Client] = map[string]bool{}
		}
		tabs[t.Client][t.Section] = true
	}
	ids := map[string]bool{}
	for _, s := range secs {
		if ids[s.ID] {
			r.failf("guide section ID %q is used twice", s.ID)
		}
		ids[s.ID] = true
		r.guideSection(s)
	}
	for _, class := range r.d.Classes {
		for _, c := range r.d.Clients {
			r.guideCoverage(secs, class, c.ID)
		}
	}
	for _, c := range r.d.Clients {
		for _, section := range []string{formats.GuideConfigure, formats.GuideInstall} {
			if !tabs[c.ID][section] {
				r.failf("client %q has a guide and no %s snippets", c.ID, section)
			}
		}
	}
}

// guideSection checks one section's declaration and runs it over every variant of
// the data for each class and client it applies to.
func (r *run) guideSection(s formats.GuideSection) {
	switch {
	case s.ID == "":
		r.failf("a guide section of topic %q has no ID", s.Topic)
		return
	case !slices.Contains(formats.GuideTopics(), s.Topic):
		r.failf("guide section %q has topic %q", s.ID, s.Topic)
	case strings.TrimSpace(s.Title) == "":
		r.failf("guide section %q has no title", s.ID)
	}
	for _, c := range s.Classes {
		if !r.d.Supports(c) {
			r.failf("guide section %q is written for class %q, which the format does not support", s.ID, c)
		}
	}
	for _, id := range s.Clients {
		if !slices.ContainsFunc(r.d.Clients, func(c formats.Client) bool { return c.ID == id }) {
			r.failf("guide section %q is written for client %q, which the descriptor does not list", s.ID, id)
		}
	}
	for _, c := range r.d.Clients {
		for _, class := range r.d.Classes {
			if !s.AppliesTo(class, c.ID) {
				continue
			}
			for _, d := range r.guideVariants(class, c.ID) {
				if !r.guideText(s, d) {
					return
				}
			}
		}
	}
}

// guideText executes a section over one variant and applies the credential rule.
// It reports false after the first failure, so that one defect is named once and
// not once per variant.
func (r *run) guideText(s formats.GuideSection, d formats.GuideData) bool {
	out, err := formats.ExecuteGuide(s, d)
	switch {
	case err != nil:
		r.failf("guide section %q does not execute over GuideData: %v", s.ID, err)
		return false
	case strings.Contains(out, "<no value>"):
		r.failf("guide section %q renders %q for class %s, client %s", s.ID, "<no value>", d.Class, d.Client)
		return false
	case tokenShape.MatchString(out):
		r.failf("guide section %q holds the shape of a token", s.ID)
		return false
	}
	for _, code := range fencedCode(out) {
		for _, o := range append(append(formats.SetupTokenRefs(), d.TokenEnvVar), r.fx.OptionNames...) {
			code = strings.ReplaceAll(code, o, "")
		}
		if m := tokenText.FindString(code); m != "" {
			r.failf("guide section %q spells a credential in a code block (%q): a guide never receives a token, the user supplies it", s.ID, m)
			return false
		}
	}
	return true
}

// guideCoverage: every required topic has a section for the class and the client
// that says something in every variant.
func (r *run) guideCoverage(secs []formats.GuideSection, class formats.Class, client string) {
	for _, topic := range formats.RequiredGuideTopics() {
		var found bool
		for _, s := range secs {
			if s.Topic != topic || !s.AppliesTo(class, client) {
				continue
			}
			found = true
			for _, d := range r.guideVariants(class, client) {
				if out, err := formats.ExecuteGuide(s, d); err == nil && strings.TrimSpace(out) == "" {
					r.failf("guide section %q of the required topic %q says nothing for class %s, client %s (%s)", s.ID, topic, class, client, variantName(d))
				}
			}
		}
		if !found {
			r.failf("class %s, client %q: no guide section of topic %q", class, client, topic)
		}
	}
}

// guideVariants is the data a section is run over for a class and a client: a named
// repository and the format's guide, a reader who may publish and one who may not,
// signed in and anonymous, on an endpoint with and without exposure rules.
func (r *run) guideVariants(class formats.Class, client string) []formats.GuideData {
	var out []formats.GuideData
	for _, key := range []string{"main", ""} {
		project := ""
		if key != "" {
			project = "it"
		}
		registry := DefaultBaseURL + strings.NewReplacer("{project}", "main", "{key}", key).Replace(r.d.ProtocolBasePath)
		if key == "" {
			registry = DefaultBaseURL + strings.NewReplacer("{project}", formats.GuideProjectPlaceholder, "{key}", formats.GuideRepositoryPlaceholder).Replace(r.d.ProtocolBasePath)
		}
		targets := []string{""}
		if key != "" && class != formats.Remote {
			targets = append(targets, key)
		}
		for _, target := range targets {
			for _, anonymous := range []bool{false, true} {
				for _, rules := range []bool{false, true} {
					out = append(out, formats.GuideData{
						SetupData: formats.SetupData{
							RegistryURL: registry, ImagePrefix: imagePrefix(r.d, registry), Repository: key, Project: project, Key: key, Endpoint: "default",
							RequiresAuth: !anonymous, Anonymous: anonymous,
						},
						Class: class, Client: client, PublishTarget: target,
						ExposureRules: rules, TokenEnvVar: "QUADER_TOKEN",
					})
				}
			}
		}
		if key != "" {
			// A signed-in reader of a repository that a client certificate reads on an endpoint of its own (R-EP-010 item 5): the guide's
			// variant with a client certificate (formats/clamav.md R-CLAMAV-006).
			cert := out[len(out)-1]
			cert.Anonymous, cert.ExposureRules, cert.PublishTarget, cert.RequiresAuth = false, false, "", true
			cert.CertificateURLs = []string{"https://certificates.quader.test" + strings.TrimSuffix(strings.TrimPrefix(registry, DefaultBaseURL), "/")}
			out = append(out, cert)
			if class == formats.Local {
				// A signed-in reader of a local repository whose project has a virtual repository of the format the reader may read: the
				// guide names it as the one address for everything else (api-and-ui.md Q-UI-2194).
				pv := cert
				pv.CertificateURLs, pv.ProjectVirtual = nil, "it/all"
				out = append(out, pv)
			}
			// The same readers of a repository the endpoint binds to a host (SetupData.BoundHost), on the scheme's port and with one.
			n := len(out)
			for _, host := range boundHosts()[1:] {
				for _, d := range out[:n] {
					if d.Repository == key {
						d.BoundHost = host
						out = append(out, d)
					}
				}
			}
		}
	}
	for _, d := range out { // the same where the endpoint offers the client's own login (SetupData.CodeLogin)
		d.CodeLogin = true
		out = append(out, d)
	}
	return out
}

func variantName(d formats.GuideData) string {
	return fmt.Sprintf("repository %q, publish target %q, anonymous %v, exposure rules %v, certificate addresses %d, bound host %q, project virtual %q, login %v", d.Repository, d.PublishTarget, d.Anonymous, d.ExposureRules, len(d.CertificateURLs), d.BoundHost, d.ProjectVirtual, d.CodeLogin)
}

var fence = regexp.MustCompile("^\\s*(```|~~~)")

// fencedCode returns the fenced code blocks of a Markdown text: what a reader
// copies into a file or a shell.
func fencedCode(md string) []string {
	var out []string
	var cur []string
	in := false
	for line := range strings.SplitSeq(md, "\n") {
		if fence.MatchString(line) {
			if in {
				out = append(out, strings.Join(cur, "\n"))
				cur = nil
			}
			in = !in
			continue
		}
		if in {
			cur = append(cur, line)
		}
	}
	if in {
		out = append(out, strings.Join(cur, "\n"))
	}
	return out
}

// imagePrefix is SetupData.ImagePrefix of the registry URL: the host and the path below "/v2" for the registry-root
// format, "" for every other.
func imagePrefix(d formats.Descriptor, registry string) string {
	if !d.RegistryRoot {
		return ""
	}
	rest := strings.TrimPrefix(registry, DefaultBaseURL)
	return strings.TrimPrefix(DefaultBaseURL, "https://") + strings.TrimSuffix(strings.TrimPrefix(rest, "/v2"), "/")
}
