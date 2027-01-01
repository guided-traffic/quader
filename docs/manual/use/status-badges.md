# Show a package's state on another site

Put a public package's vulnerabilities, malware scan and signature on another page, such as a project's README on GitHub, always current.

![The panel Badge of a NuGet package: the three badges, and the Markdown of each with its copy button](../shots/package-badge.light.webp)

## Copy a badge

1. Open the package's page, or a version's page for the badges of that version.
2. Select **Badge**. The panel shows the three badges as they are now.
3. Choose **Markdown** for a README or **HTML** for a web page, and copy the line of each badge you want.
4. Paste it into the page. Each picture links to the package's page.

**Badge** is offered only where a badge answers someone who is not signed in: a package in a public repository that this installation
shows to anyone. The panel is not shown for anything else.

## Which address the snippet names

| The repository is | The snippet names |
|---|---|
| Distributed by a Bastion with its web interface on | The Bastion's host, the address another site reaches; with several hosts, choose one under **Host** |
| On this installation only, or on Bastions without a web interface | This installation's address |
| Read on a Bastion's own pages | That Bastion |

Where several such repositories hold the package, choose one under **Repository**: a badge says the state in that repository.

## What a badge says

| Badge | Says |
|---|---|
| Vulnerabilities | The grade and the count that decides it, such as `B · 4 Medium`; `N/A · Not scanned` for a format that is not scanned |
| Malware scan | **Checked**, **Checked · recheck overdue**, **Malware**, **Not checkable**, **Unchecked** or **Released**: the badge's label names the subject, so its words are shorter than a list's ("No malware", "Malware found") |
| Signature | **Verified · public**, **Verified · internal**, **Signed · signer not trusted**, **Signed · signer blocked**, **Signed · expired**, **Invalid signature** or **No signature** |

- The colour of the right half follows the state: green is good, amber and orange ask for attention, red is bad, grey says neither.
- A badge of a package follows its newest version; a badge of a version stays with that version.
- A package that is not public, or no longer exists, reads **not found**.
- Where an installation has several addresses that show different versions, a badge says what a visitor of its own address sees.
- Another site may show a badge up to five minutes old, and **not found** up to a minute.
- A signature's end date shows in a badge within about an hour after it has passed.
- A Bastion that has not reached the installation for longer than its limit shows no green: a grade S, A or B reads **N/A · Not checked**,
  and a clean scan reads **Checked** on grey.
