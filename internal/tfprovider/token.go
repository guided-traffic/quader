package tfprovider

import "strings"

// Where the token comes from (R-TFP-003), in this order.
const (
	sourceArgument = "the argument token"
	sourceQuader   = "QUADER_TOKEN"
)

// resolveToken returns the token and where it came from: the provider block's token, QUADER_TOKEN, then TF_TOKEN_<host> of
// the endpoint's host, the variable Terraform and OpenTofu read for a registry's credentials, so one variable serves
// `terraform init` and the provider (R-TFP-003). An empty token is no token.
func resolveToken(argument, host string, getenv func(string) string) (token, source string) {
	if argument != "" {
		return argument, sourceArgument
	}
	if v := getenv(sourceQuader); v != "" {
		return v, sourceQuader
	}
	if host == "" {
		return "", ""
	}
	name := tokenVariable(host)
	if v := getenv(name); v != "" {
		return v, name
	}
	return "", ""
}

// tokenVariable is the name of the CLI's credentials variable for a host: TF_TOKEN_ and the host with every "-" as "__" and
// every "." as "_" (https://developer.hashicorp.com/terraform/cli/config/config-file#environment-variable-credentials). The
// order matters: a "-" is replaced first, so the "_" a "." becomes is never doubled.
func tokenVariable(host string) string {
	return "TF_TOKEN_" + strings.ReplaceAll(strings.ReplaceAll(host, "-", "__"), ".", "_")
}
