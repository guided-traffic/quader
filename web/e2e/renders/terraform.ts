import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import { Page, expect } from '@playwright/test';
import { Schema, amend, problem } from './answer';
import { locale } from './paths';
import { ui } from '../texts';
import { settleAct } from './settle';

/**
 * The screens of the Terraform format (formats/terraform.md R-TF-012, R-TF-013). The profile binds no host to the seeded repository
 * `modules`, so its page says that none is bound and its setup page shows the sentence of how one is bound; the walks `boundRepository`
 * and `boundSetup` show the pages as a bound host answers them: the repository's read with its `boundHost` (repositories-and-proxy.md
 * Q-REPO-533) and the snippets the API writes for one (internal/formats/terraform/setup.go, the expectations of
 * TestR_TF_012_TheSetupOfATerraformRepository), put into the real answers in the browser.
 */

type Snippet = Schema<'ClientSnippet'>;

/** The host a bound repository's snippets name: a host of its own on 443, as an operator binds one. */
export const boundHost = 'tf.nordwind-logistik.de';

/** The variable both clients read the host's token from: dots as "_", hyphens as "__" (formats.HostVariable). */
const tokenVariable = 'TF_TOKEN_tf_nordwind__logistik_de';

const token = (ref: string): Snippet['marks'] => [{ text: ref, kind: 'token' }];

/** The read of the seeded repository, whose answer a walk gives the bound host. */
const repositoryRead = /\/api\/v1\/projects\/[^/]+\/repositories\/modules(\?.*)?$/;

/** Answers the reads of the repository as the endpoint that binds {@link boundHost} to it answers them. */
async function bindHost(page: Page): Promise<void> {
  await page.route(repositoryRead, (route) => (route.request().method() === 'GET' ? amend<'Repository'>(route, { boundHost }) : route.fallback()));
}

/** The setup's answer as the API gives it for a bound host: the token per shell, the client's login and in the CLI configuration, the module and init. */
function bound(body: Schema<'ClientSetup'>): Schema<'ClientSetup'> {
  const c = body.client;
  const rc = c === 'tofu' ? '~/.tofurc' : '~/.terraformrc';
  const publish = body.snippets.filter((s) => s.tab === 'publish');
  const snippet = (id: string, tab: Snippet['tab'], language: Snippet['language'], content: string, marks: Snippet['marks'], fileName: string | null = null): Snippet => ({
    id,
    tab,
    fileName,
    // Both files the snippets name, main.tf and versions.tf, take a part (internal/formats/terraform/setup.go).
    partOfFile: fileName !== null,
    language,
    content,
    marks,
  });
  return {
    ...body,
    snippets: [
      snippet(`${c}.configure.token-env`, 'configure', 'shell', `export ${tokenVariable}="\${QUADER_TOKEN}"\n`, token('${QUADER_TOKEN}')),
      snippet(`${c}.configure.token-env-powershell`, 'configure', 'powershell', `$env:${tokenVariable} = "$env:QUADER_TOKEN"\n`, token('$env:QUADER_TOKEN')),
      snippet(`${c}.configure.token-env-cmd`, 'configure', 'cmd', `set ${tokenVariable}=%QUADER_TOKEN%\n`, token('%QUADER_TOKEN%')),
      snippet(`${c}.configure.login`, 'configure', 'shell', `${c} login ${boundHost}\n`, []),
      snippet(
        `${c}.configure.${c === 'tofu' ? 'tofurc' : 'terraformrc'}`,
        'configure',
        'shell',
        `touch ${rc} && chmod 600 ${rc}\ncat >>${rc} <<EOF\ncredentials "${boundHost}" {\n  token = "\${QUADER_TOKEN}"\n}\nEOF\n`,
        token('${QUADER_TOKEN}'),
      ),
      snippet(
        `${c}.install.module`,
        'install',
        'text',
        `module "network" {\n  source  = "${boundHost}/acme/network/aws"\n  version = "1.2.0"\n}\n`,
        [{ text: 'acme/network/aws', kind: 'value' }],
        'main.tf',
      ),
      snippet(
        `${c}.install.provider`,
        'install',
        'text',
        `terraform {\n  required_providers {\n    inventory = {\n      source  = "${boundHost}/acme/inventory"\n      version = "0.3.0"\n    }\n  }\n}\n`,
        [
          { text: 'inventory', kind: 'value' },
          { text: 'acme/inventory', kind: 'value' },
        ],
        'versions.tf',
      ),
      snippet(`${c}.install.init`, 'install', 'shell', `${c} init\n`, []),
      ...publish,
    ],
  };
}

/**
 * The setup page of the repository as a bound host answers it: Terraform, with the host as the repository's address; then OpenTofu;
 * then OpenTofu's explanation opened, whose token section names the client chosen (R-TF-012).
 */
export async function* boundSetup(page: Page): AsyncGenerator<string> {
  const url = '**/api/v1/projects/*/repositories/*/client-setup*';
  await page.route(url, (route) => (route.request().method() === 'GET' ? amend<'ClientSetup'>(route, bound) : route.fallback()));
  await bindHost(page);
  await page.reload();
  await expect(page.locator('main quader-setup-snippet pre', { hasText: tokenVariable }).first()).toBeVisible();
  yield 'terraform';
  // The client is a choice of the page (FORMAT_CLIENTS), its option the client's label.
  await page.locator('main select:has(option[value="tofu"])').selectOption('tofu');
  await expect(page.locator('main quader-setup-snippet pre', { hasText: 'tofu init' }).first()).toBeVisible();
  yield 'tofu';
  // Every folded section of the explanation opened, one click each in the page (a click by position could hit a heading the previous
  // section's opening moved).
  const folded = 'main quader-guide-view quader-disclosure button[aria-expanded="false"]';
  await page.$$eval(folded, (buttons) => buttons.forEach((b) => (b as HTMLButtonElement).click()));
  await expect(page.locator(folded)).toHaveCount(0);
  yield 'tofu-guide';
  await page.unroute(url);
  await page.unroute(repositoryRead);
}

/** The same page for a host whose endpoint does not offer the client's own login: the variable and the credentials block, no fold of a login (Q-TF-35560). */
export async function* boundSetupWithoutLogin(page: Page): AsyncGenerator<string> {
  const url = '**/api/v1/projects/*/repositories/*/client-setup*';
  await page.route(url, (route) =>
    route.request().method() === 'GET'
      ? amend<'ClientSetup'>(route, (body) => {
          const answer = bound(body);
          return { ...answer, snippets: answer.snippets.filter((s) => s.id !== `${answer.client}.configure.login`) };
        })
      : route.fallback(),
  );
  await bindHost(page);
  await page.reload();
  await expect(page.locator('main quader-setup-snippet pre', { hasText: tokenVariable }).first()).toBeVisible();
  yield '';
  await page.unroute(url);
  await page.unroute(repositoryRead);
}

/** The page of the repository: as the profile answers it, bound to no host, with its signing key; then as a bound host answers it. */
export async function* boundRepository(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main [data-testid="no-bound-host"]')).toBeVisible();
  await expect(page.locator('main [data-testid="terraform-key-table"]')).toBeVisible();
  yield '';
  await bindHost(page);
  await page.reload();
  await expect(page.locator('main [data-testid="bound-host"]')).toContainText(boundHost);
  yield 'bound';
  await page.unroute(repositoryRead);
}

/** The read of the seeded repository's signing keys, whose answer a walk gives a next key. */
const signingKeysRead = /\/api\/v1\/projects\/[^/]+\/repositories\/modules\/terraform\/signing-keys(\?.*)?$/;

/** The next key the walk adds: the fingerprint and the public key of the second RSA key of internal/openpgp/openpgptest. */
const nextFingerprint = 'A5500B73C5BFCB01FEC496F0F31B10CF819D2DA4';
const nextPublicKey = readFileSync(join(__dirname, '../../../internal/openpgp/openpgptest/testdata/rsa-3072-next.pub.asc'), 'utf8');

/**
 * Answers the keys' reads with a next key beside the seeded primary one, with `unsigned` versions left: an imported RSA key made 30 days
 * before the primary one, so that each row is named by a date of its own (R-UI-283). The primary key is shown as a P-256 key of ten days
 * ago, whenever the instance was seeded.
 */
async function withNextKey(page: Page, unsigned: number): Promise<void> {
  await page.unroute(signingKeysRead);
  await page.route(signingKeysRead, (route) =>
    route.request().method() === 'GET'
      ? amend<'TerraformSigningKeyList'>(route, (body) => {
          const seeded = body.keys.find((k) => k.state === 'primary');
          if (!seeded) return body;
          const made = Date.now() - 10 * 86_400_000;
          const primary: Schema<'TerraformSigningKey'> = { ...seeded, algorithm: 'ecdsa', bits: 256, keyCreatedAt: new Date(made).toISOString() };
          const next: Schema<'TerraformSigningKey'> = {
            ...primary,
            fingerprint: nextFingerprint,
            keyId: nextFingerprint.slice(24),
            publicKey: nextPublicKey,
            state: 'next',
            origin: 'imported',
            keyCreatedAt: new Date(made - 30 * 86_400_000).toISOString(),
            algorithm: 'rsa',
            bits: 3072,
            promotedAt: null,
            retiredAt: null,
            unsignedVersions: unsigned,
          };
          return { ...body, keys: [...body.keys.map((k) => (k === seeded ? primary : k)), next] };
        })
      : route.fallback(),
  );
}

/** Opens the folded section of the key rotation. */
async function openRotation(page: Page): Promise<void> {
  const section = page.locator('main [data-testid="terraform-rotation"]');
  await section.locator('button[aria-expanded="false"]').first().click();
  await expect(section.locator('button[aria-expanded="true"]').first()).toBeVisible();
}

/**
 * The key rotation of the repository as its administrator sees it (R-TF-021): the section folded, then opened with no next key, the
 * import form, a next key with provider versions left to sign (its public key opened), one that has signed every version, and the
 * promotion's confirmation.
 * The next key is put into the real answer in the browser; nothing is changed on the server.
 */
export async function* keyRotation(page: Page): AsyncGenerator<string> {
  const section = page.locator('main [data-testid="terraform-rotation"]');
  await expect(section).toBeVisible();
  yield '';
  await openRotation(page);
  await expect(section.locator('[data-testid="terraform-generate"]')).toBeVisible();
  yield 'open';
  await section.getByRole('button', { name: ui('terraform.keys.rotation.import', locale) }).click();
  await expect(section.locator('[data-testid="terraform-import"]')).toBeVisible();
  yield 'import';
  await withNextKey(page, 3);
  await page.reload();
  await openRotation(page);
  await expect(section.locator('[data-testid="terraform-resign"]')).toBeVisible();
  // The next key's armored public key opened, at the table's full width below it (Q-UI-2062).
  const publicKey = page.locator('main quader-public-keys button.inline-toggle').filter({ hasText: ui('terraform.key.state.next', locale) });
  // The opening section moves its keys: the press waits for it (Q-UI-2584).
  await settleAct(page);
  await publicKey.click();
  await expect(publicKey).toHaveAttribute('aria-expanded', 'true');
  yield 'next';
  await withNextKey(page, 0);
  await page.reload();
  await openRotation(page);
  await expect(section.locator('[data-testid="terraform-resign"]')).toHaveCount(0);
  yield 'signed';
  await section.locator('[data-testid="terraform-promote"]').click();
  await expect(page.getByRole('dialog')).toBeVisible();
  yield 'promote';
  await page.keyboard.press('Escape');
  await expect(page.getByRole('dialog')).toHaveCount(0);
  await page.unroute(signingKeysRead);
}

/**
 * The CI snippet of a mapping for the client Terraform (R-CI-027, formats/terraform.md R-TF-009): the section opened, Terraform chosen;
 * then the sentence in its place where no host can be named for the job (endpoints.md Q-EP-65420), answered in the browser: the profile's
 * quader has one endpoint, which serves every family.
 */
export async function* ciSnippetTerraform(page: Page): AsyncGenerator<string> {
  await page.getByRole('button', { name: ui('ci.editor.snippet', locale), exact: true }).click();
  await page.locator('#ci-m-snippet select').selectOption('terraform');
  await expect(page.locator('#ci-m-snippet pre.snippet')).toContainText('terraform init -input=false');
  yield 'terraform';
  const snippets = '**/api/v1/ci/issuers/*/snippets/**';
  await page.route(snippets, (route) =>
    problem(route, {
      type: 'about:blank',
      title: 'No host for a CI job',
      status: 409,
      code: 'ci_host_unknown',
      detail: 'No host that serves the token exchange and takes the token of a CI job can be named here.',
      requestId: '7c1f0b52d8a94e63',
    }),
  );
  await page.locator('#ci-m-snippet select').selectOption('npm');
  await expect(page.locator('#ci-m-snippet [data-testid="snippet-nowhere"]')).toBeVisible();
  yield 'nowhere';
  await page.unroute(snippets);
}

/** The version of a provider the walk {@link upstreamSignature} gives a remote's covering document. */
const coveredVersion = '0.3.0';

/**
 * The tab **Signatures** of a provider version as a remote of a public registry answers it (R-TF-016, signatures.md Q-SIG-499): the
 * registry's `SHA256SUMS` stands as the document that covers the zips, with the registry's signature by a key no anchor holds. The seed
 * fetches nothing from a registry, so the first repository of the seeded provider's real answer gets the covering document in the
 * browser; nothing is changed on the server.
 */
export async function* upstreamSignature(page: Page): AsyncGenerator<string> {
  const report = `**/api/v1/packages/*/versions/${coveredVersion}/signatures`;
  const sums = `terraform-provider-inventory_${coveredVersion}_SHA256SUMS`;
  const location = `mirror/registry.terraform.io/acme/inventory/${coveredVersion}/${sums}`;
  const received = new Date(Date.now() - 3 * 86_400_000).toISOString();
  const signature: Schema<'SignatureEntry'> = {
    id: 9301,
    role: 'registry',
    scheme: 'openpgp',
    state: 'valid',
    reason: null,
    trust: { state: 'untrusted', anchors: [], block: null, computedAt: received, stale: false },
    signer: 'Acme Release Signing <security@acme.example>',
    fingerprint: '34365D9472D7468F3B7D2F1A1C0D3F8E5B2A7C41',
    algorithm: 'RSA 4096',
    hashAlgorithm: 'SHA-512',
    keyIds: ['1C0D3F8E5B2A7C41'],
    claimedAt: received,
    receivedAt: received,
    log: [],
    timestamps: [],
    type: 'openpgp',
    subject: 'c4'.repeat(32),
    repository: 'platform/terraform-registry',
    source: 'release',
    location: `${location}.sig`,
    attachments: [{ repository: 'platform/terraform-registry', source: 'release', location: `${location}.sig` }],
    mediaType: 'application/pgp-signature',
    size: 566,
    original: `/api/v1/signatures/objects/${'5d'.repeat(32)}`,
  };
  const covering: Schema<'SignatureCovering'> = { release: location, suite: sums, state: 'untrusted', untrustedReason: 'signer_unknown', signatures: [signature] };
  await page.route(report, (route) =>
    route.request().method() === 'GET'
      ? amend<'SignatureVersionReport'>(route, (b) => ({ ...b, repositories: b.repositories.map((r, i) => (i === 0 ? { ...r, covering: [covering] } : r)) }))
      : route.fallback(),
  );
  await page.reload();
  await expect(page.locator('main [data-testid="signature-covering"]')).toBeVisible();
  yield '';
  await page.unroute(report);
}

/**
 * The tab **Documentation** of a provider version as a remote of the OpenTofu Registry answers it (R-TF-024): the set taken from the
 * registry with the licence the registry names, then a set fetched in part, whose notice says how many of the listed pages Quader holds.
 * The seed fetches nothing from a registry, so the seeded set's real index gets the source, the licence and the count in the browser;
 * nothing is changed on the server.
 */
export async function* fetchedProviderDocs(page: Page): AsyncGenerator<string> {
  const index = `**/api/v1/packages/*/versions/${coveredVersion}/provider-docs`;
  const fetched = (listed: (pages: number) => number, fetchStopped = false) => (b: Schema<'TerraformProviderDocIndex'>): Schema<'TerraformProviderDocIndex'> => ({
    ...b,
    source: 'registry',
    listed: listed(b.pages),
    fetchStopped,
    license: 'MPL-2.0',
    licenseUrl: `https://github.com/acme/terraform-provider-inventory/blob/v${coveredVersion}/LICENSE`,
  });
  await page.route(index, (route) => (route.request().method() === 'GET' ? amend<'TerraformProviderDocIndex'>(route, fetched((n) => n)) : route.fallback()));
  await page.reload();
  await expect(page.locator('main [data-testid="tfdocs-license"]')).toBeVisible();
  yield '';
  await page.unroute(index);
  await page.route(index, (route) => (route.request().method() === 'GET' ? amend<'TerraformProviderDocIndex'>(route, fetched((n) => n + 1_236)) : route.fallback()));
  await page.reload();
  await expect(page.locator('main [data-testid="tfdocs-partial"]')).toBeVisible();
  yield 'partial';
  await page.unroute(index);
  // A set whose fetch stopped (Q-TF-118): it says it stays incomplete.
  await page.route(index, (route) => (route.request().method() === 'GET' ? amend<'TerraformProviderDocIndex'>(route, fetched((n) => n + 1_236, true)) : route.fallback()));
  await page.reload();
  await expect(page.locator('main [data-testid="tfdocs-stopped"]')).toBeVisible();
  yield 'stopped';
  await page.unroute(index);
}

/**
 * The settings of a remote that keeps its three source keys (R-TF-017, Q-REPO-740, Q-TF-120), at **Access to module sources**: as they
 * open; while the URL differs from the stored one, each stored key asked for again; then, with the stored URL and Amazon S3 added to the
 * further hosts, the save the server refuses at the S3 key. The seed stores no key, so the read of the repository and the refusal are
 * answered in the browser and nothing is saved.
 */
export async function* storedSourceKeys(page: Page): AsyncGenerator<string> {
  const item = (url: URL): boolean => /^\/api\/v1\/projects\/[^/]+\/repositories\/terraform-registry$/.test(url.pathname);
  const detail =
    'the write changes where the stored credential goes (an extra host that can be Amazon S3, *.s3.*.amazonaws.com): give the value again, or remove it';
  await page.route(item, (route) => {
    switch (route.request().method()) {
      case 'GET':
        return amend<'Repository'>(route, (repo) => ({
          ...repo,
          remote: {
            ...repo.remote!,
            sources: {
              ssh: {
                privateKey: { set: true },
                knownHosts: 'git.nordwind-logistik.de ssh-ed25519 AAAAC3NzaC1lZDI1NTE5AAAAIOMqqnkVzrm0SdG6UOoqKLsabgH5C9okWi0dh2l9GKJl',
                allowedRepositories: ['git.nordwind-logistik.de/plattform', 'git.nordwind-logistik.de/netz/module-vpc'],
              },
              s3: { accessKeyId: 'AKID' + 'EXAMPLE', secretAccessKey: { set: true }, allowedBuckets: ['nordwind-terraform-module'] },
              gcs: { serviceAccountKey: { set: true }, allowedBuckets: [] },
            },
          },
        }));
      case 'PATCH':
        return problem(route, {
          type: '/api/v1/problems/secret_value_required',
          title: 'Secret value required',
          status: 422,
          code: 'secret_value_required',
          detail,
          errors: [{ pointer: '/remote/sources/s3/secretAccessKey', code: 'invalid_value', reason: 'value_needed', detail }],
        });
      default:
        return route.fallback();
    }
  });
  await page.reload();
  const url = page.locator('main #f-remote-url');
  await expect(url).toBeVisible();
  await settleAct(page);
  await page.locator('main quader-upstream-settings quader-disclosure.upstream-details button.inline-toggle').click();
  const sources = page.locator('main quader-source-access');
  const asked = sources.locator('[data-testid="source-key-asked"]');
  await expect(sources).toBeVisible();
  await settleAct(page);
  await expect(asked).toHaveCount(0);
  yield 'source-keys-stored';
  const before = await url.inputValue();
  await url.fill('https://terraform.example-company.com/');
  await expect(asked).toHaveCount(3);
  await sources.scrollIntoViewIfNeeded();
  yield 'source-keys-address-changed';
  await url.fill(before);
  await expect(asked).toHaveCount(0);
  await page.locator('main quader-source-hosts').getByRole('button', { name: 'Amazon S3', exact: true }).click();
  await page.locator('main form').filter({ has: page.locator('quader-upstream-settings') }).locator('button[type="submit"]').click();
  await expect(sources.locator('.field-error')).toHaveCount(1);
  yield 'source-keys-refused';
  await page.unroute(item);
}
