package main

import (
	"fmt"

	"github.com/guided-traffic/quader/internal/auth/token"
)

// The SCIM command (R-AUTH-039, Q-AUTH-661): a value for the connector's declared token, the Bastion's token generate pattern.

const scimUsage = "usage: quader admin scim token generate"

// scimCmd is quader admin scim token generate.
func scimCmd(args []string, s streams) error {
	if len(args) < 2 || args[0] != "token" || args[1] != "generate" {
		return usageError{scimUsage}
	}
	return scimTokenGenerate(args[2:], s)
}

// scimTokenGenerate prints a new value in the format Quader issues for a service-account token (qdr_sat_, 57 characters with its
// checksum), for the Secret auth.scim.token_file reads. It reads no configuration and opens no database; quader migrate stores its
// hash at the next rollout, and the identity provider is given the same value.
func scimTokenGenerate(args []string, s streams) error {
	if len(args) > 0 {
		return usageError{scimUsage}
	}
	v, err := token.Generate(token.TypeSAT)
	if err != nil {
		return err
	}
	_, err = fmt.Fprintln(s.stdout, v)
	return err
}
