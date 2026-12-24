import { Page, expect } from '@playwright/test';
import { Schema, amend, answer } from './answer';
import { answerPicker, githubProvider, openStep, takeOption } from './ci-picker';
import { ciIssuer, githubIssuer, kinds, mainProject, privateIssuer } from './seed';
import { settleAct } from './settle';

/*
 * The provisioning pipelines (R-CI-040): the pipelines whose CI token administers the installation. The seed holds no choice (a choice
 * needs a pinned condition of a picked repository, which only a provider's answers give), so the walk answers the list in the browser
 * with what an installation of a mid-sized company holds: its infrastructure repository's deployment job at GitHub, of all
 * configuration; a long-named one of a list of projects, disabled; a GitLab project's branch without an environment, of two projects;
 * and the company's own GitLab of one. The dialog picks at GitHub through the picker's answers of ci-picker.ts, and its save is
 * answered in the browser with the server's warning, so that the render database keeps no choice another screen would show.
 */

const HOUR = 3_600_000;
const iso = (msFromNow: number): string => new Date(Date.now() + msFromNow).toISOString().replace(/\.\d{3}Z$/, 'Z');

/** A provisioning choice as the server answers it: the parts that differ per row, the rest a choice the dialog wrote. */
function choice(c: Pick<Schema<'CiMapping'>, 'name' | 'issuer' | 'match' | 'labels' | 'provisioning'> & Partial<Schema<'CiMapping'>>): Schema<'CiMapping'> {
  return {
    description: '',
    priority: 10,
    enabled: true,
    grants: {},
    maxTtlSeconds: 900,
    options: { allowUnprotectedRefs: false },
    tier: 'provisioning',
    version: 2,
    unconfirmedProtection: null,
    createdBy: `user:${kinds.admin}`,
    createdAt: iso(-30 * 24 * HOUR),
    updatedAt: iso(-3 * 24 * HOUR),
    lastExchangeAt: null,
    ...c,
  };
}

const choices: Schema<'CiMapping'>[] = [
  choice({
    name: 'infra-terraform-production',
    issuer: githubIssuer,
    match: {
      all: [
        { claim: 'repository_id', equals: '659921004' },
        { claim: 'ref', equals: 'refs/heads/main' },
        { claim: 'ref_protected', equals: true },
        { claim: 'environment', equals: 'production' },
      ],
    },
    labels: { '659921004': 'acme-corp/infra-terraform' },
    provisioning: { projects: 'all' },
    grants: { inline: [{ repositories: ['platform/terraform-providers'], packages: { include: ['**'] }, actions: ['read'] }] },
    lastExchangeAt: iso(-2 * HOUR),
  }),
  choice({
    name: 'platform-landing-zones-eu',
    issuer: githubIssuer,
    priority: 20,
    enabled: false,
    match: {
      all: [
        { claim: 'repository_id', equals: '702119977' },
        { claim: 'ref', equals: 'refs/heads/release/2026.12-landing-zones' },
        { claim: 'ref_protected', equals: true },
        { claim: 'environment', equals: 'production-eu-central-1-approval-required' },
      ],
    },
    labels: { '702119977': 'acme-corp/platform-infrastructure-landing-zones-eu-central' },
    provisioning: { projects: ['platform-shared-services', 'landing-zone-*', 'team-payments-*', 'team-checkout-*', 'observability-stack'] },
    lastExchangeAt: iso(-26 * 24 * HOUR),
  }),
  choice({
    name: 'customer-portal-main',
    issuer: ciIssuer,
    match: {
      all: [
        { claim: 'project_id', equals: '4711' },
        { claim: 'ref', equals: 'main' },
        { claim: 'ref_protected', equals: true },
      ],
    },
    labels: { '4711': 'acme/customer-portal/web-frontend' },
    provisioning: { projects: ['customer-portal', 'team-*'] },
  }),
  choice({
    name: 'quader-config',
    issuer: privateIssuer,
    match: {
      all: [
        { claim: 'project_id', equals: '318' },
        { claim: 'ref', equals: 'main' },
        { claim: 'ref_protected', equals: true },
        { claim: 'environment', equals: 'quader' },
      ],
    },
    labels: { '318': 'platform/quader-config' },
    provisioning: { projects: ['build-*'] },
    lastExchangeAt: iso(-20 * 60_000),
  }),
];

/**
 * The job of the first choice as the server writes it for a GitHub issuer (R-TFP-012): the render database holds no choice, so the
 * walk answers its snippet in the browser with the text of internal/ci for this choice.
 */
const githubJob = [
  "# Quader: CI snippet for the provisioning choice \"infra-terraform-production\" of the CI issuer \"github-acme\" (terraform), a GitHub Actions workflow.",
  "# It holds no secret. The ID token and the CI token exist only inside the job; the CI token is revoked as its last step.",
  "name: provision",
  "on:",
  "  push:",
  "    branches: [\"main\"]",
  "permissions:",
  "  id-token: write",
  "  contents: read",
  "env:",
  "  QUADER_URL: \"https://quader.acme.example\"",
  "jobs:",
  "  provision:",
  "    runs-on: ubuntu-latest",
  "    environment: \"production\"   # the choice pins it; the ID token names it",
  "    if: github.ref_protected   # the mapping requires a protected ref",
  "    steps:",
  "      - uses: actions/checkout@v5   # example",
  "      - uses: hashicorp/setup-terraform@v3   # example",
  "      - name: Exchange the GitHub ID token for a Quader token",
  "        run: |",
  "          id_token=\"$(curl -sS -H \"Authorization: bearer ${ACTIONS_ID_TOKEN_REQUEST_TOKEN}\" \\",
  "            \"${ACTIONS_ID_TOKEN_REQUEST_URL}&audience=https%3A%2F%2Fquader.acme.example\" | jq -er .value)\"",
  "          response=\"$(printf '%s' \"$id_token\" | curl -sS --retry 3 \\",
  "            --data-urlencode 'grant_type=urn:ietf:params:oauth:grant-type:token-exchange' \\",
  "            --data-urlencode 'subject_token_type=urn:ietf:params:oauth:token-type:id_token' \\",
  "            --data-urlencode 'subject_token@-' \\",
  "            --data-urlencode 'scope=admin read' \\",
  "            --data-urlencode 'ttl=900' \\",
  "            \"$QUADER_URL/api/v1/auth/oidc/token\")\"",
  "          QUADER_TOKEN=\"$(printf '%s' \"$response\" | jq -er '.access_token // empty')\" \\",
  "            || { printf '%s\\n' \"$response\" | jq '{error, error_description, reason, requestId}' >&2; exit 1; }",
  "          echo \"::add-mask::${QUADER_TOKEN}\"",
  "          echo \"QUADER_TOKEN=${QUADER_TOKEN}\" >> \"$GITHUB_ENV\"",
  "      - name: Provision Quader with Terraform",
  "        env:   # the state bucket's keys, secrets of these names",
  "          AWS_ACCESS_KEY_ID: ${{ secrets.AWS_ACCESS_KEY_ID }}",
  "          AWS_SECRET_ACCESS_KEY: ${{ secrets.AWS_SECRET_ACCESS_KEY }}",
  "        run: |",
  "          export QUADER_ENDPOINT=\"$QUADER_URL\"",
  "          export TF_TOKEN_terraform_acme_example=\"$QUADER_TOKEN\"",
  "          # The state lives in an s3 bucket beside Quader. Put this block into backend.tf of the configuration, replace the two",
  "          # placeholders and give the bucket's keys as AWS_ACCESS_KEY_ID and AWS_SECRET_ACCESS_KEY, masked variables of the CI system:",
  "          #",
  "          #   terraform {",
  "          #     backend \"s3\" {",
  "          #       bucket                      = \"<state-bucket>\"",
  "          #       key                         = \"quader/terraform.tfstate\"",
  "          #       region                      = \"us-east-1\"   # example",
  "          #       endpoints                   = { s3 = \"<object-store-url>\" }",
  "          #       use_path_style              = true",
  "          #       use_lockfile                = true",
  "          #       skip_credentials_validation = true",
  "          #       skip_region_validation      = true",
  "          #       skip_requesting_account_id  = true",
  "          #     }",
  "          #   }",
  "          terraform init -input=false",
  "          terraform plan -input=false -out=quader.tfplan",
  "          terraform apply -input=false quader.tfplan",
  "      - name: Revoke the Quader token",
  "        if: always() && env.QUADER_TOKEN != ''",
  "        run: |",
  "          printf 'Authorization: Bearer %s\\n' \"$QUADER_TOKEN\" | curl -sS -X DELETE -H @- \"$QUADER_URL/api/v1/tokens/current\"",
].join('\n') + '\n';

const dialog = (page: Page) => page.locator('quader-ci-provisioning-dialog');
const picker = (page: Page) => page.locator('quader-ci-pipeline-picker');

/** Waits for the dialogs' opening animations, so that a picture shows the dialog where it stands. */
async function settled(page: Page): Promise<void> {
  await page.evaluate(() => Promise.all(document.getAnimations().map((a) => a.finished.catch(() => undefined))));
}

/**
 * The page as the seed opens it, without a choice; the list with its four choices; the first choice's job opened; the dialog as it opens, of several issuers; the GitHub issuer's pick of a branch without an
 * environment, with the warning before the save and the suggested name; More settings opened with a choice of projects; and the save's
 * answer with the server's warning.
 */
export async function* provisioningRows(page: Page): AsyncGenerator<string> {
  await expect(page.locator('main quader-ci-provisioning-list [data-testid="provisioning-choose"]')).toBeEnabled();
  yield '';

  await page.route('**/api/v1/ci/provisioning', (route) => answer<'CiProvisioningList'>(route, { items: choices }));
  // The render database holds no provider connection; the GitHub issuer's picker browses with the one ci-picker.ts answers.
  await page.route('**/api/v1/ci/issuers', (route) =>
    route.request().method() !== 'GET'
      ? route.fallback()
      : amend<'CiIssuerList'>(route, (b) => ({ items: b.items.map((i) => (i.name === githubIssuer ? { ...i, browseProvider: githubProvider.name } : i)) })),
  );
  await answerPicker(page, { provider: githubProvider });
  await page.reload();
  await expect(page.locator('main quader-ci-provisioning-list tbody tr:not(.expansion)')).toHaveCount(choices.length);
  yield 'rows';

  await page.route(`**/api/v1/ci/issuers/${githubIssuer}/snippets/github-actions**`, (route) =>
    // answer-untyped: the snippet is text/yaml, which no schema of the API describes as JSON.
    route.fulfill({ status: 200, contentType: 'text/yaml; charset=utf-8', body: githubJob }),
  );
  const toggle = page.locator('main [data-testid="provisioning-job-toggle"]').first();
  await toggle.click();
  await expect(page.locator('main [data-testid="provisioning-job"] quader-code-window')).toBeVisible();
  await settled(page);
  yield 'job';
  await toggle.click();
  await expect(page.locator('main [data-testid="provisioning-job"]')).toHaveCount(0);

  await page.locator('main [data-testid="provisioning-choose"]').click();
  await expect(dialog(page)).toBeVisible();
  await settled(page);
  yield 'dialog';

  await dialog(page).locator('select[name="issuer"]').selectOption(githubIssuer);
  await dialog(page).locator('[data-testid="provisioning-pick"]').click();
  await expect(picker(page)).toBeVisible();
  await settled(page);
  await openStep(page, 0);
  await takeOption(page, 'acme-corp');
  await openStep(page, 1, 'infra');
  await takeOption(page, 'acme-corp/infra-terraform');
  await openStep(page, 2);
  await takeOption(page, 'main'); // walk-words: the branch's name, not a word of the pages
  await picker(page).locator('button.btn-confirm').click();
  await expect(picker(page)).toHaveCount(0);
  await expect(dialog(page).locator('[data-testid="provisioning-picked"]')).toBeVisible();
  yield 'picked';

  await dialog(page).locator('input[name="provisioning-scope"][value="projects"]').check();
  await dialog(page).locator('textarea[name="provisioning-projects"]').fill('platform-*\nteam-payments'); // walk-words: project keys, not words of the pages
  // The choice's opening fields move More settings: its press waits for them (Q-UI-2584).
  await settleAct(page);
  await dialog(page).locator('quader-disclosure button[aria-expanded]').click();
  await expect(dialog(page).locator('input[name="provisioning-name"]')).toBeVisible();
  yield 'more';

  await page.route(`**/api/v1/ci/issuers/${githubIssuer}/provisioning/*`, async (route) => {
    if (route.request().method() !== 'PUT') return route.fallback();
    const input = route.request().postDataJSON() as Schema<'CiMappingInput'>;
    await answer<'CiMapping'>(
      route,
      {
        ...choice({ name: input.name, issuer: githubIssuer, match: input.match, labels: input.labels ?? {}, provisioning: input.provisioning ?? { projects: 'all' } }),
        warnings: [
          {
            code: 'provisioning_without_environment',
            names: ['environment'],
            detail: 'the choice pins no environment: every job of the branch provisions when it asks for admin',
          },
        ],
      },
      { status: 201, headers: { ETag: '"1"' } },
    );
  });
  await dialog(page).locator('button[type="submit"]').click();
  await expect(dialog(page).locator('[data-testid="provisioning-saved"]')).toBeVisible();
  yield 'saved';
}

/** The main project's choices (R-CI-041): its infrastructure repository's deployment job, and an older one whose Owner left. */
const projectChoices: Schema<'CiMapping'>[] = [
  choice({
    name: 'web-frontend-infra-production',
    issuer: githubIssuer,
    tier: `project:${mainProject}`,
    match: {
      all: [
        { claim: 'repository_id', equals: '659921555' },
        { claim: 'ref', equals: 'refs/heads/main' },
        { claim: 'ref_protected', equals: true },
        { claim: 'environment', equals: 'production' },
      ],
    },
    labels: { '659921555': 'acme-corp/web-frontend-infrastructure' },
    provisioning: { projects: [mainProject] },
    grants: { inline: [{ repositories: ['terraform-modules'], packages: { include: ['**'] }, actions: ['read'] }] },
    lastExchangeAt: iso(-3 * HOUR),
    chosenBy: { name: kinds.power, owner: true },
  }),
  choice({
    name: 'web-frontend-staging-members',
    issuer: githubIssuer,
    tier: `project:${mainProject}`,
    priority: 20,
    match: {
      all: [
        { claim: 'repository_id', equals: '659921777' },
        { claim: 'ref', equals: 'refs/heads/release/2026.11-staging-environments' },
        { claim: 'ref_protected', equals: true },
      ],
    },
    labels: { '659921777': 'acme-corp/web-frontend-staging-environments-and-members' },
    provisioning: { projects: [mainProject] },
    lastExchangeAt: iso(-40 * 24 * HOUR),
    chosenBy: { name: 'maximilian.oberhausen-schwarzenberg', owner: false },
  }),
];

const projectSection = (page: Page) => page.locator('main quader-ci-project-provisioning');

/**
 * The pipelines that administer the main project (R-CI-041), a section of the project's CI page: empty as the seed holds none; two
 * choices answered in the browser, one whose Owner is no longer one; the first choice's job opened on the project's route; the dialog
 * of the project, without a choice of what it administers; and the GitHub pick. The issuers available to the project are answered with
 * the GitHub issuer and its picker's connection, the save is never sent, so the render database keeps no choice.
 */
export async function* projectProvisioningRows(page: Page): AsyncGenerator<string> {
  await expect(projectSection(page).locator('[data-testid="project-provisioning-choose"]')).toBeVisible();
  yield '';

  await page.route(`**/api/v1/projects/${mainProject}/ci/provisioning`, (route) => answer<'CiProvisioningList'>(route, { items: projectChoices }));
  await page.route(`**/api/v1/projects/${mainProject}/ci/issuers`, (route) =>
    route.request().method() !== 'GET'
      ? route.fallback()
      : answer<'CiIssuerChoiceList'>(route, {
          items: [
            {
              name: githubIssuer,
              kind: 'github',
              issuer: 'https://token.actions.githubusercontent.com',
              publicIssuer: true,
              pinClaims: ['repository_id', 'repository_owner_id', 'enterprise_id'],
              browseProvider: githubProvider.name,
            },
          ],
        }),
  );
  // The seed's GitHub issuer is not available to projects, so the server would refuse the project's pick: the walk answers it
  // with the condition of R-CI-038 for what it picks (repository, protected branch).
  await page.route(`**/api/v1/projects/${mainProject}/ci/issuers/${githubIssuer}/conditions:from-pick`, (route) =>
    answer<'CiPickCondition'>(route, {
      match: {
        all: [
          { claim: 'repository_id', equals: '659921004' },
          { claim: 'ref', equals: 'refs/heads/main' },
          { claim: 'ref_protected', equals: true },
        ],
      },
      labels: { '659921004': 'acme-corp/infra-terraform' },
    }),
  );
  await answerPicker(page, { provider: githubProvider });
  await page.reload();
  await expect(projectSection(page).locator('tbody tr:not(.expansion)')).toHaveCount(projectChoices.length);
  await projectSection(page).scrollIntoViewIfNeeded();
  yield 'rows';

  await page.route(`**/api/v1/projects/${mainProject}/ci/issuers/${githubIssuer}/snippets/github-actions**`, (route) =>
    // answer-untyped: the snippet is text/yaml, which no schema of the API describes as JSON.
    route.fulfill({ status: 200, contentType: 'text/yaml; charset=utf-8', body: githubJob }),
  );
  const toggle = projectSection(page).locator('[data-testid="project-provisioning-job-toggle"]').first();
  await toggle.click();
  await expect(projectSection(page).locator('[data-testid="project-provisioning-job"] quader-code-window')).toBeVisible();
  await settled(page);
  yield 'job';
  await toggle.click();
  await expect(projectSection(page).locator('[data-testid="project-provisioning-job"]')).toHaveCount(0);

  await projectSection(page).locator('[data-testid="project-provisioning-choose"]').click();
  await expect(dialog(page)).toBeVisible();
  await expect(dialog(page).locator('[data-testid="provisioning-project-line"]')).toBeVisible();
  await settled(page);
  yield 'dialog';

  await dialog(page).locator('[data-testid="provisioning-pick"]').click();
  await expect(picker(page)).toBeVisible();
  await settled(page);
  await openStep(page, 0);
  await takeOption(page, 'acme-corp');
  await openStep(page, 1, 'infra');
  await takeOption(page, 'acme-corp/infra-terraform');
  await openStep(page, 2);
  await takeOption(page, 'main'); // walk-words: the branch's name, not a word of the pages
  await picker(page).locator('button.btn-confirm').click();
  await expect(picker(page)).toHaveCount(0);
  await expect(dialog(page).locator('[data-testid="provisioning-picked"]')).toBeVisible();
  yield 'picked';
}
