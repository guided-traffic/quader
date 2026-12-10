import { Page, expect } from '@playwright/test';
import { Schema, amend } from './answer';
import { locale } from './paths';
import { ui } from '../texts';

/**
 * The screens of the Terraform format (formats/terraform.md R-TF-012, R-TF-013). The profile binds no host to the seeded repository
 * `modules`, so its setup page shows the sentence of how one is bound; the walk `boundSetup` shows the page as a bound host answers it,
 * the snippets the API writes for one (internal/formats/terraform/setup.go, the expectations of TestR_TF_012_TheSetupOfATerraformRepository)
 * put into the real answer in the browser.
 */

type Snippet = Schema<'ClientSnippet'>;

/** The host a bound repository's snippets name: a host of its own on 443, as an operator binds one. */
export const boundHost = 'tf.nordwind-logistik.de';

/** The variable both clients read the host's token from: dots as "_", hyphens as "__" (formats.HostVariable). */
const tokenVariable = 'TF_TOKEN_tf_nordwind__logistik_de';

const token = (ref: string): Snippet['marks'] => [{ text: ref, kind: 'token' }];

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
      snippet(`${c}.install.init`, 'install', 'shell', `${c} init\n`, []),
      ...publish,
    ],
  };
}

/** The setup page of the repository as a bound host answers it: Terraform, then OpenTofu. */
export async function* boundSetup(page: Page): AsyncGenerator<string> {
  const url = '**/api/v1/projects/*/repositories/*/client-setup*';
  await page.route(url, (route) => (route.request().method() === 'GET' ? amend<'ClientSetup'>(route, bound) : route.fallback()));
  await page.reload();
  await expect(page.locator('main quader-setup-snippet pre', { hasText: tokenVariable }).first()).toBeVisible();
  yield 'terraform';
  // The client is a choice of the page (FORMAT_CLIENTS), its option the client's label.
  await page.locator('main select:has(option[value="tofu"])').selectOption('tofu');
  await expect(page.locator('main quader-setup-snippet pre', { hasText: 'tofu init' }).first()).toBeVisible();
  yield 'tofu';
  await page.unroute(url);
}

/** The CI snippet of a mapping for the client Terraform (R-CI-027, formats/terraform.md R-TF-009): the section opened, Terraform chosen. */
export async function* ciSnippetTerraform(page: Page): AsyncGenerator<string> {
  await page.getByRole('button', { name: ui('ci.editor.snippet', locale), exact: true }).click();
  await page.locator('#ci-m-snippet select').selectOption('terraform');
  await expect(page.locator('#ci-m-snippet pre.snippet')).toContainText('terraform init -input=false');
  yield 'terraform';
}
