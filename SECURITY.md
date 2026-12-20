# Security policy

## Reporting a vulnerability

Please do not report security vulnerabilities through public issues, discussions or pull requests.

Report them privately through GitHub's
[private vulnerability reporting](https://docs.github.com/en/code-security/security-advisories/guidance-on-reporting-and-writing-information-about-vulnerabilities/privately-reporting-a-security-vulnerability).
Open the repository's **Security** tab and choose **Report a vulnerability**. Include:

- the affected component, document and release (or commit hash);
- what an attacker gains, and under which preconditions;
- steps or a proof of concept that reproduce it;
- whether you plan to publish, and when.

The report stays visible only to you and the maintainers until an advisory is published. We
coordinate the fix and the disclosure with you and credit you in the advisory unless you prefer
otherwise.

Quader is pre-alpha: built and released, not yet stable. A flaw in the code, or in the specified
design under [docs/spec/](docs/spec/README.md) (for example a token, permission or federation flow
that can be abused as written), is a valid report. Send design flaws through the same private channel.

## Supported versions

Releases are cut from `main` alone (semantic-release, `0.x`, [.releaserc.json](.releaserc.json)); there
is no maintenance branch, so a fix ships in the next release and is not backported.

| Version | Supported |
|---|---|
| the newest `0.x` release | ✅ |
| any older release | ❌ |

## Known limitations

Gaps that are already known are documented as `H-<n>` items, each next to the mechanism that has
it. Start at [docs/security/](docs/security/README.md). An already documented item is not a new
report, unless you find a way to exploit it beyond what the item describes.
