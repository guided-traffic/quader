package config

import (
	"net/url"
	"regexp"
	"slices"
	"strings"
	"time"
)

// UI is the ui section: what the admin UI and the package screens read from the
// server (R-UI-008, R-API-030). The languages themselves are the build's ([Locales]), no configuration.
type UI struct {
	DefaultLocale string        `yaml:"default_locale" default:"" doc:"The installation's language (R-UI-001): en or de, for a visitor whose browser names no language Quader has. Before it come a signed-in reader's saved language and the languages of the browser (Accept-Language), first served first. Empty (the default) is English. It holds for every page whose address names no language, the page of a failed sign-in, and the web interface of every Bastion, which receives it with its configuration."`
	DefaultTheme  string        `yaml:"default_theme" default:"" doc:"The installation's theme (R-UI-294): cold or warm, the colours of every page whose reader chose no theme of their own and of every page without a signed-in reader (the sign-in page, error pages, the pages of every Bastion). Empty (the default) declares nothing: the administrator's setting applies (Settings, General), warm until changed. A theme declared here wins over it and is read-only in the UI, the API and the Terraform provider. A reader's own choice in their preferences wins over both."`
	Readme        UIReadme      `yaml:"readme"`
	ClientSetup   UIClientSetup `yaml:"client_setup"`
	Deploy        UIDeploy      `yaml:"deploy"`
	Legal         UILegal       `yaml:"legal"`
}

// Locales are the languages of the web interface (R-UI-045), each a build of its own: the values ui.default_locale takes.
func Locales() []string { return []string{FactoryLocale, "de"} }

// FactoryLocale is the language of a visitor nothing is known about: neither the browser nor ui.default_locale names one (the owner,
// 2026-12-22: "oder wenn wir gar nichts wissen, dann immer englisch").
const FactoryLocale = "en"

// InstallationLocale is the language ui.default_locale declares, else [FactoryLocale].
func (u *UI) InstallationLocale() string {
	if u.DefaultLocale != "" {
		return u.DefaultLocale
	}
	return FactoryLocale
}

// Themes answers the themes of the UI (R-UI-293) in the order the screens offer them: Cold, Quader's look before the themes, and
// Warm. A theme sets the colours and nothing else. ui.default_theme, the installation's theme of the API (internal/sysstate) and
// the preferences' theme (R-API-021) take these values.
func Themes() []string { return []string{"cold", "warm"} }

// FactoryTheme is the installation's theme while neither the configuration nor an administrator set one (R-UI-294; the owner,
// 2026-12-20: "Warm wird der neue Default, wenn ein Admin nichts einstellt."). The public documentation site, which has no
// installation, shows it too (internal/docsite).
const FactoryTheme = "warm"

// LegalMaxBytes is the largest Markdown source of one legal page in one language (R-UI-225): 64 KiB.
const LegalMaxBytes = 64 << 10

// UILegal is the imprint and the privacy notice the installation serves itself (R-UI-225, ADR-302): Markdown of the operator's,
// rendered at start under the sanitizer of the README renderer. The same section is the Bastion's ui.legal (R-BAS-100). The operator
// answers for what the texts say; the values are configuration, never a Secret, and a change is a rollout.
type UILegal struct {
	Imprint UILegalText `yaml:"imprint" doc:"The imprint (Impressum): who operates this installation and how to reach them."`
	Privacy UILegalText `yaml:"privacy" doc:"The privacy notice (Datenschutzhinweise): what this installation records about its visitors and why."`
}

// UILegalText is one legal page in the two languages of the interface. A language without its own text shows the other one's,
// marked with its language; a page with neither has no link and no address (R-UI-225).
type UILegalText struct {
	En string `yaml:"en" default:"" validate:"max=65536" doc:"Markdown, at most 64 KiB; empty: the German text stands in, or the page does not exist."`
	De string `yaml:"de" default:"" validate:"max=65536" doc:"Markdown, at most 64 KiB; empty: the English text stands in, or the page does not exist."`
}

// UIDeploy bounds the UI's uploads (R-UI-012, R-API-025).
type UIDeploy struct {
	MaxUploadBytes ByteSize `yaml:"max_upload_bytes" default:"100MiB" validate:"min=0" doc:"Largest file the UI uploads through the content route of a repository; a larger PUT is answered 413 before the body is read, and the deploy dialog refuses it before it starts. 0 is unlimited. Token clients upload through /files/ and are not bound by it (R-API-025, Q-UI-106)."`
}

// UIReadme bounds and shapes the README rendering (R-UI-008).
type UIReadme struct {
	MaxSourceBytes       ByteSize `yaml:"max_source_bytes" default:"512KiB" validate:"min=1KiB,max=16MiB" doc:"Largest README source that is rendered; a longer one is cut and the answer says so."`
	ExternalImageOrigins []string `yaml:"external_image_origins" default:"[]" doc:"Exact https origins (https://host[:port], no path, no wildcard) whose images a README may show. Every other external image is shown as a link. The same list becomes the img-src of the UI's Content-Security-Policy."`
}

// UIClientSetup shapes the snippets of the client setup (R-API-030).
type UIClientSetup struct {
	TokenEnvVar string        `yaml:"token_env_var" default:"QUADER_TOKEN" validate:"max=64" doc:"Name of the environment variable that snippets with credentials=env read the token from."`
	TokenTTL    time.Duration `yaml:"token_ttl" default:"720h" validate:"min=1m" doc:"Lifetime the setup dialog asks for when it creates a token; at most auth.tokens.pat.max_ttl."`
}

var envVarName = regexp.MustCompile(`^[A-Za-z_][A-Za-z0-9_]*$`)

// Validate checks the language, the theme, the image origins and the variable name. An origin is exactly
// https://host[:port]: the list feeds the Content-Security-Policy, so a path, a
// wildcard or a second directive in an entry would widen it (R-UI-008).
func (u *UI) Validate(r *Report) {
	for _, o := range u.Readme.ExternalImageOrigins {
		if err := validateImageOrigin(o); err != nil {
			r.Add("readme.external_image_origins", "%q: %v", o, err)
		}
	}
	if u.DefaultLocale != "" && !slices.Contains(Locales(), u.DefaultLocale) {
		r.Add("default_locale", "%q is no language of the web interface: %s, or empty for English", u.DefaultLocale, strings.Join(Locales(), ", "))
	}
	if u.DefaultTheme != "" && !slices.Contains(Themes(), u.DefaultTheme) {
		r.Add("default_theme", "%q is no theme: cold, warm, or empty for the administrator's setting", u.DefaultTheme)
	}
	if !envVarName.MatchString(u.ClientSetup.TokenEnvVar) {
		r.Add("client_setup.token_env_var", "%q is not an environment variable name ([A-Za-z_][A-Za-z0-9_]*)", u.ClientSetup.TokenEnvVar)
	}
}

func validateImageOrigin(s string) error {
	if strings.ContainsAny(s, "*; ,'\"\r\n") {
		return errString("contains a character that is not allowed in an origin")
	}
	u, err := url.Parse(s)
	if err != nil {
		return err
	}
	if u.Scheme != "https" || u.Host == "" || u.Hostname() == "" || u.User != nil || u.Path != "" || u.RawQuery != "" || u.Fragment != "" || u.Opaque != "" {
		return errString("must be an https origin of the form https://host[:port]")
	}
	return nil
}

type errString string

func (e errString) Error() string { return string(e) }

// validateUICoupling checks the client setup's token lifetime against the ceiling
// of personal tokens: the dialog creates a personal token.
func (c *Config) validateUICoupling(r *Report) {
	// An api replica spools the UI's uploads and nothing else that upload.max_size bounds: the limit of the content route, or
	// upload.max_size where that is 0 (unlimited), has to fit its spool (R-HA-029, Q-UI-106). The chart holds the same bound at render time.
	if r.Role() == RoleAPI {
		limit := c.UI.Deploy.MaxUploadBytes
		if limit == 0 {
			limit = c.Storage.Upload.MaxSize
		}
		if limit > c.Storage.Spool.MaxBytes {
			r.Add("ui.deploy.max_upload_bytes", "(%s, or storage.upload.max_size where it is 0) must not exceed storage.spool.max_bytes (%s): the UI's uploads are spooled", limit, c.Storage.Spool.MaxBytes)
		}
	}
	if c.UI.ClientSetup.TokenTTL > c.Auth.Tokens.PAT.MaxTTL {
		r.Add("ui.client_setup.token_ttl", "(%s) must not exceed auth.tokens.pat.max_ttl (%s)", c.UI.ClientSetup.TokenTTL, c.Auth.Tokens.PAT.MaxTTL)
	}
	// An image of quader's own origin would make the viewer's browser send authenticated
	// requests to package or file endpoints (R-AUTHZ-008): the list may not name one.
	own := map[string]bool{}
	for _, b := range append([]string{c.Server.BaseURL}, c.Server.AdditionalBaseURLs...) {
		own[originOfURL(b)] = true
	}
	for _, e := range c.Server.Endpoints {
		own[originOfURL(e.BaseURL)] = true
	}
	delete(own, "")
	for _, o := range c.UI.Readme.ExternalImageOrigins {
		if own[originOfURL(o)] {
			r.Add("ui.readme.external_image_origins", "%q is an origin of this installation: a README image from it could make a viewer's browser send authenticated requests to Quader (R-AUTHZ-008)", o)
		}
	}
}

// originOfURL is scheme://host[:port] in lower case with a default port dropped, "" for
// text that is no URL with a host.
func originOfURL(s string) string {
	u, err := url.Parse(s)
	if err != nil || u.Host == "" {
		return ""
	}
	host, port := strings.ToLower(u.Hostname()), u.Port()
	if (u.Scheme == "https" && port == "443") || (u.Scheme == "http" && port == "80") {
		port = ""
	}
	if port != "" {
		host += ":" + port
	}
	return strings.ToLower(u.Scheme) + "://" + host
}
