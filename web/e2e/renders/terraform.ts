import { Page, expect } from '@playwright/test';
import { Schema, amend } from './answer';
import { locale } from './paths';
import { ui } from '../texts';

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

/** The setup's answer as the API gives it for a bound host: the token per shell and in the CLI configuration, the module and init. */
function bound(body: Schema<'ClientSetup'>): Schema<'ClientSetup'> {
  const c = body.client;
  const rc = c === 'tofu' ? '~/.tofurc' : '~/.terraformrc';
  const publish = body.snippets.filter((s) => s.tab === 'publish');
  const snippet = (id: string, tab: Snippet['tab'], language: Snippet['language'], content: string, marks: Snippet['marks'], fileName: string | null = null): Snippet => ({
    id,
    tab,
    fileName,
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

/** The CI snippet of a mapping for the client Terraform (R-CI-027, formats/terraform.md R-TF-009): the section opened, Terraform chosen. */
export async function* ciSnippetTerraform(page: Page): AsyncGenerator<string> {
  await page.getByRole('button', { name: ui('ci.editor.snippet', locale), exact: true }).click();
  await page.locator('#ci-m-snippet select').selectOption('terraform');
  await expect(page.locator('#ci-m-snippet pre.snippet')).toContainText('terraform init -input=false');
  yield 'terraform';
}
