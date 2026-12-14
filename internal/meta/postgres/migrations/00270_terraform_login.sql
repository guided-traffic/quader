-- quader:phase expand
--
-- terraform login and tofu login (identity-and-authentication.md R-AUTH-036, "Terraform's login"; formats/terraform.md R-TF-009): the
-- third kind of command-line login, the authorization code grant with PKCE (RFC 6749 §4.1, RFC 7636) and a loopback redirect. A pending
-- row of the kind terraform keeps what the authorization request named: the loopback redirect_uri the approval sends the browser back to,
-- the S256 code_challenge the exchange checks the code_verifier against, the client's state the redirect echoes, and the host the client
-- logs in to, which the approval page names. poll_secret_sha256 holds a random value no one knows until the approval replaces it with the
-- SHA-256 of the authorization code it issues (Q-AUTH-689).
--
-- The token the exchange mints is a personal access token of created_via 'terraform-login', without a description as the tokens of the
-- other command-line logins (Q-AUTH-688, api-and-ui.md Q-UI-2133).
ALTER TABLE cli_login
    DROP CONSTRAINT cli_login_client_kind_check,
    ADD CONSTRAINT cli_login_client_kind_check CHECK (client_kind IN ('npm', 'device', 'terraform')),
    ADD COLUMN redirect_uri   text,
    ADD COLUMN code_challenge text,
    ADD COLUMN oauth_state    text,
    ADD COLUMN login_host     text,
    ADD CONSTRAINT cli_login_terraform_check CHECK (client_kind <> 'terraform'
                                                    OR (redirect_uri IS NOT NULL AND code_challenge IS NOT NULL
                                                        AND oauth_state IS NOT NULL AND login_host IS NOT NULL));

ALTER TABLE api_token
    DROP CONSTRAINT api_token_created_via_check,
    ADD CONSTRAINT api_token_created_via_check CHECK (created_via IN ('ui', 'api', 'npm-web-login', 'device-login', 'terraform-login',
                                                                      'admin-cli', 'rotation', 'ci-exchange', 'configuration', 'upload')),
    DROP CONSTRAINT api_token_description_check,
    ADD CONSTRAINT api_token_description_check CHECK (char_length(description) <= 1024
                                                      AND (char_length(description) >= 1
                                                           OR created_via IN ('upload', 'configuration', 'npm-web-login',
                                                                              'device-login', 'terraform-login')));
