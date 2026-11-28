# Quader manual

The manual for the people who use Quader and the people who run it. The binary embeds these pages and the UI shows
them under **Documentation** in the top bar, so the manual of an installation always matches the version it runs.
Readers on GitHub can browse the same files here.

## Get started

1. [Getting started](get-started/getting-started.md)
2. [Search](get-started/search.md)

## Use

1. [Repositories](use/repositories.md)
2. [Packages](use/packages.md)
3. [Personal access tokens](use/access-tokens.md)
4. [Your usage and download limits](use/usage-and-limits.md)
5. [GitLab CI pipelines](use/gitlab-ci-pipelines.md)

## Formats

1. [Connecting a package client](formats/client-setup.md)
2. [Container images with Docker and Podman](formats/container-images.md)
3. [Container image repositories](formats/container-repositories.md)
4. [Debian packages with APT](formats/apt-packages.md)
5. [Debian (APT) repositories](formats/apt-repositories.md)
6. [Ansible collections and roles with ansible-galaxy](formats/ansible-collections.md)
7. [Ansible Galaxy repositories](formats/ansible-repositories.md)
8. [Browsing and transferring files](formats/files.md)

## Security and compliance

1. [Vulnerabilities](security/vulnerabilities.md)
2. [Security dashboard](security/security-dashboard.md)
3. [Signatures](security/signatures.md)
4. [Signatures](security/signature-settings.md)
5. [Curating a remote repository](security/remote-curation.md)
6. [Advisory sources](security/vulnerability-sources.md)

## Administer

1. [Projects and delegated administration](administer/projects.md)
2. [Permissions](administer/permissions.md)
3. [Sign-in and identities](administer/sign-in-and-identity.md)
4. [Managing tokens](administer/tokens.md)
5. [GitLab CI federation](administer/gitlab-ci.md)
6. [Managing repositories](administer/repositories.md)
7. [Upstream registries](administer/upstream-registries.md)
8. [Importing from another registry](administer/import.md)
9. [Download limits and usage](administer/download-limits.md)
10. [Download links](administer/download-links.md)
11. [Admin dashboard](administer/dashboard.md)

## Bastion

1. [The Quader Bastion](bastion/bastion.md)
2. [Browsing a Bastion](bastion/browsing-a-bastion.md)

## Install and operate

1. [How Quader runs](operate/overview.md)
2. [Installation](operate/installation.md)
3. [Configuration](operate/configuration.md)
4. [TLS and certificates](operate/tls-and-certificates.md)
5. [Endpoints and exposure rules](operate/endpoints.md)
6. [Storage](operate/storage.md)
7. [Upgrades](operate/upgrades.md)
8. [Monitoring and operations](operate/operations.md)
9. [Backup and restore](operate/backup-and-restore.md)
10. [Runbook](operate/runbook.md)
11. [Errors and troubleshooting](operate/troubleshooting.md)
12. [Known limitations](operate/limitations.md)

The order of these lists is the order of the manual in the UI; a test in
[internal/manual](../../internal/manual/) fails when this page and the embedded contents disagree.

## Writing a page

The pages are rendered on the server by the README renderer (goldmark with GitHub-flavoured Markdown, then the
sanitizer allowlist) and shown in the UI. That sets a few rules:

- **Title and summary.** A page starts with one `# Title` line, then one paragraph of plain text (no links, no code)
  that says what the page is for. The UI shows the title as the page heading and in the contents, and the summary on
  the overview. Below that, use `##` and `###` headings only.
- **Links between pages** are relative Markdown links to the `.md` file, with an optional fragment in GitHub's
  heading-slug form: `[tokens](access-tokens.md#create-a-token)`, `[endpoints](../operate/endpoints.md)`. The server
  turns them into links of the help area; a link to a page or heading that does not exist fails the manual's test.
- **No links into the rest of the repository** (specification, developer pages), because the UI does not serve them.
  The exceptions are the exhaustive configuration and Helm reference in the root README and the release notes, linked
  by their absolute GitHub addresses. Links to upstream documentation (npm, Helm, PostgreSQL, RFCs) are absolute.
- **No images and no raw HTML** other than `<details>` and `<summary>` for long reference blocks.
- **English**, present tense, second person for instructions. UI labels in bold as the English UI shows them
  (**Admin area › Endpoints**). Values in configuration snippets are marked `# default` or `# example`.
- **Only what is built.** Every statement is checked against the code of this version. A feature that does not exist
  yet is not described as if it did; [Known limitations](operate/limitations.md) lists what is missing.
