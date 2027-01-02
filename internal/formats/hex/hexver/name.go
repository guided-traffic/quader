package hexver

import "fmt"

// The bounds of a name, hex.pm's validate_length(:name, min: 2) and validate_length(:name, count: :bytes, max: 63).
const (
	MinNameBytes = 2
	MaxNameBytes = 63
)

// ValidName reports a name by hex.pm's rule: 2 to 63 bytes, a lower-case letter, then lower-case letters, digits and "_", and no
// "_" at the end (the regular expressions \A[a-z][a-z0-9_]*\z and [^_]\z). The error says what is wrong.
func ValidName(name string) error {
	switch {
	case len(name) < MinNameBytes:
		return fmt.Errorf("%w: %q is shorter than %d bytes", ErrName, short(name), MinNameBytes)
	case len(name) > MaxNameBytes:
		return fmt.Errorf("%w: %q is longer than %d bytes", ErrName, short(name), MaxNameBytes)
	case name[0] < 'a' || name[0] > 'z':
		return fmt.Errorf("%w: %q does not begin with a lower-case letter", ErrName, short(name))
	case name[len(name)-1] == '_':
		return fmt.Errorf("%w: %q ends with an underscore", ErrName, short(name))
	}
	for i := 1; i < len(name); i++ {
		if c := name[i]; (c < 'a' || c > 'z') && (c < '0' || c > '9') && c != '_' {
			return fmt.Errorf("%w: %q holds a character other than a-z, 0-9 and _", ErrName, short(name))
		}
	}
	return nil
}

// ValidLegacyName reports a name that may stand in a route or in an upstream's registry (Q-HEX-53): 2 to 63 bytes, a lower-case
// letter, then letters of either case, digits and "_", a "_" at the end too. It is the shape of every name hex.pm listed on
// 2026-12-21: 23,930 of its 23,947 names meet [ValidName], the other 17 were published under an older rule ("addressBook", "yEnc",
// "wax_", "t__").
func ValidLegacyName(name string) error {
	switch {
	case len(name) < MinNameBytes || len(name) > MaxNameBytes:
		return fmt.Errorf("%w: %q is not %d to %d bytes", ErrName, short(name), MinNameBytes, MaxNameBytes)
	case name[0] < 'a' || name[0] > 'z':
		return fmt.Errorf("%w: %q does not begin with a lower-case letter", ErrName, short(name))
	}
	for i := 1; i < len(name); i++ {
		if c := name[i]; (c < 'a' || c > 'z') && (c < 'A' || c > 'Z') && (c < '0' || c > '9') && c != '_' {
			return fmt.Errorf("%w: %q holds a character other than letters, digits and _", ErrName, short(name))
		}
	}
	return nil
}

// MaxAppBytes bounds an OTP application's name: an atom holds at most 255 characters.
const MaxAppBytes = 255

// ValidApp reports the name of an OTP application a release or a requirement may state (R-HEX-003): 1 to 255 bytes, a letter, then
// letters, digits and "_", "-", "." and "@". It is wider than the name of a package, since Mix builds an application of any atom, and
// what it admits stands in a line of mix.exs or rebar.config as one word ([PlainApp]) or between quotes.
func ValidApp(app string) error {
	switch {
	case app == "" || len(app) > MaxAppBytes:
		return fmt.Errorf("%w: %q is not 1 to %d bytes", ErrApp, short(app), MaxAppBytes)
	case !letter(app[0]):
		return fmt.Errorf("%w: %q does not begin with a letter", ErrApp, short(app))
	}
	for i := 1; i < len(app); i++ {
		if c := app[i]; !word(c) && c != '-' && c != '.' && c != '@' {
			return fmt.Errorf(`%w: %q holds a character other than letters, digits, "_", "-", "." and "@"`, ErrApp, short(app))
		}
	}
	return nil
}

// PlainApp reports an application's name that Elixir and Erlang both read as an atom without quotes.
func PlainApp(app string) bool {
	if app == "" || app[0] < 'a' || app[0] > 'z' {
		return false
	}
	for i := 1; i < len(app); i++ {
		if !word(app[i]) {
			return false
		}
	}
	return true
}

func letter(c byte) bool { return 'a' <= c && c <= 'z' || 'A' <= c && c <= 'Z' }

func word(c byte) bool { return letter(c) || '0' <= c && c <= '9' || c == '_' }

// CheckNewName is the rule a publish applies to the name of a package (Q-HEX-52): [ValidName] and none of hex.pm's reserved
// names.
func CheckNewName(name string) error {
	if err := ValidName(name); err != nil {
		return err
	}
	if Reserved(name) {
		return fmt.Errorf("%w: %q is reserved: it names a part of Erlang/OTP, Elixir or a build tool, a Windows device or a "+
			"name hex.pm keeps", ErrName, name)
	}
	return nil
}

// Reserved reports one of hex.pm's reserved names: @reserved_names of lib/hexpm/repository/package.ex at 288b29d6f772, a case per
// group of it.
func Reserved(name string) bool {
	switch name {
	case "eex", "elixir", "elixirc", "ex_unit", "iex", "logger", "mix": // @elixir_names
	case "otp", "asn1", "common_test", "compiler", "crypto", "debugger", "dialyzer", "diameter", // @otp_names
		"edoc", "eldap", "erl_docgen", "erl_interface", "erts", "et", "eunit", "ftp", "hipe",
		"inets", "jinterface", "kernel", "megaco", "mnesia", "observer", "odbc", "os_mon",
		"parsetools", "public_key", "reltool", "runtime_tools", "sasl", "snmp", "ssh",
		"ssl", "stdlib", "syntax_tools", "toolbar", "tools", "typer", "wx", "xmerl":
	case "tftp", "httpc", "httpd": // @inets_names
	case "erlang", "to_erl", "run_erl", "escript", "erlc", "erl", "epmd", "ct_run", "rebar", "rebar3", // @tool_names, but for
		"hex", "hexpm", "mix_hex", "flock", "phx", "gleam": // typer and dialyzer, which @otp_names holds too
	case "net", "http", "net_http", "gen_http": // @app_names
	case "nul", "con", "prn", "aux", "com1", "com2", "com3", "com4", "com5", "com6", "com7", "com8", "com9", // @windows_names
		"lpt1", "lpt2", "lpt3", "lpt4", "lpt5", "lpt6", "lpt7", "lpt8", "lpt9":
	case "package", "organization", "www", "myapp", "lock", "locked", "all", "assets": // @generic_names
	case "api", "docs", "preview", "search", "staging", "stats", "static": // @subdomain_names
	default:
		return false
	}
	return true
}
