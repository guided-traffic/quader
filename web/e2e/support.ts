import { readFileSync } from 'node:fs';
import { join } from 'node:path';
import AxeBuilder from '@axe-core/playwright';
import { APIRequestContext, Locator, expect, Page, Request, request, test as base } from '@playwright/test';

/** What a journey needs besides the page: the management API as the administrator, and the replicas seen. */
interface Fixtures {
  /** The management API with the administrator token: data is prepared and cleaned up here, not in the UI (INV-17). */
  admin: APIRequestContext;
  /** The `X-Quader-Replica` values of every response the page received; filled while the test runs. */
  replicas: Set<string>;
}

export const alicePassword = required('QUADER_E2E_ALICE_PASSWORD');
export const bobPassword = required('QUADER_E2E_BOB_PASSWORD');
export const breakGlassPassword = required('QUADER_E2E_BREAKGLASS_PASSWORD');

function required(name: string): string {
  const v = process.env[name];
  if (!v) throw new Error(`${name} is not set`);
  return v;
}

/**
 * The project the journeys create their repositories, policies and accounts in (R-REPO-001): every repository belongs
 * to a project and is addressed inside it (R-REPO-002). `global-setup.ts` creates it before the first journey.
 */
export const e2eProject = 'e2e';

/** `/api/v1/projects/<project>/repositories`: the collection in which a repository is created. */
export function repositories(project = e2eProject): string {
  return `/api/v1/projects/${project}/repositories`;
}

/** `/api/v1/projects/<project>/repositories/<key>`: one repository of the management API. */
export function repositoryApi(key: string, project = e2eProject): string {
  return `${repositories(project)}/${key}`;
}

/** The qualified name `<project>/<key>` that selectors, scopes and filters use outside a project. */
export function qualified(key: string, project = e2eProject): string {
  return `${project}/${key}`;
}

/**
 * A format's name as every screen shows it (R-UI-006): the `displayName` of `GET /api/v1/formats`, the source the page reads, so that a
 * journey follows a rename of the name (the key `generic` is no label; the exposure rule's select offered "(generic)" until the screens
 * named formats by their name).
 */
export async function formatName(api: APIRequestContext, key: string): Promise<string> {
  const answer = await api.get('/api/v1/formats');
  expect(answer.ok(), `GET /api/v1/formats: ${answer.status()}`).toBeTruthy();
  const formats = ((await answer.json()) as { formats?: { name: string; displayName: string }[] }).formats ?? [];
  return formats.find((f) => f.name === key)?.displayName ?? key;
}

const xlf: Record<'en' | 'de', string | null> = { en: null, de: null };
const ENTITIES: Record<string, string> = { '&amp;': '&', '&lt;': '<', '&gt;': '>', '&quot;': '"', '&apos;': "'" };

/**
 * A text of the pages by its message ID, from the source the pages take it from (Q-UI-1046): the source of the unit in
 * `src/locale/messages.xlf`, or with `'de'` its target in `messages.de.xlf`. A journey that names a link, a heading or a button this
 * way follows a change of the words without a search, which the screens' rounds of 2026-11-23 needed twice. `npm run lint` fails an
 * ID the files do not hold as a plain text, and one whose words in the code differ from messages.xlf (scripts/journey-texts-rule.mjs),
 * so the journey and the page say the same once the source is extracted. A text with a placeholder is not offered: the journey
 * writes its words.
 */
export function ui(id: string, locale: 'en' | 'de' = 'en'): string {
  const file = (xlf[locale] ??= readFileSync(join(__dirname, '..', 'src', 'locale', locale === 'de' ? 'messages.de.xlf' : 'messages.xlf'), 'utf8'));
  const start = file.indexOf(`<unit id="${id}">`);
  if (start < 0) throw new Error(`ui('${id}'): no unit of that ID in the ${locale} translation file`);
  const unit = file.slice(start, file.indexOf('</unit>', start));
  const part = locale === 'de' ? 'target' : 'source';
  const m = new RegExp(`<${part}>([\\s\\S]*?)</${part}>`).exec(unit);
  if (!m || m[1]!.includes('<')) throw new Error(`ui('${id}'): the ${part} is no plain text`);
  return m[1]!.replace(/&(amp|lt|gt|quot|apos);/g, (e) => ENTITIES[e]!);
}

/** A name that no earlier run used, so a rerun needs no cleanup to start. */
export function unique(prefix: string): string {
  return `${prefix}-${Date.now().toString(36)}`;
}

/**
 * `test` with two additions every journey wants. A CSP violation on any page fails the test (R-UI-047 security
 * tier), and the replicas that answered are collected so that a journey can assert that it was really scattered.
 */
export const test = base.extend<Fixtures>({
  admin: async ({ baseURL }, use) => {
    const ctx = await request.newContext({
      baseURL,
      ignoreHTTPSErrors: true,
      extraHTTPHeaders: { Authorization: `Bearer ${required('QUADER_E2E_ADMIN_TOKEN')}` },
    });
    await use(ctx);
    await ctx.dispose();
  },

  replicas: async ({ page }, use) => {
    const seen = new Set<string>();
    page.on('response', (r) => {
      const id = r.headers()['x-quader-replica'];
      if (id) seen.add(id);
    });
    await use(seen);
  },

  page: async ({ page }, use) => {
    const violations = await watchCsp(page);
    await use(page);
    expect(await violations(), 'securitypolicyviolation events').toEqual([]);
  },
});

/**
 * Collects the `securitypolicyviolation` events of every document the page loads (R-UI-047 security tier); the
 * returned function reads them. The `page` fixture asserts there are none; a second page of a journey (another
 * signed-in user) does the same with this function.
 */
export async function watchCsp(page: Page): Promise<() => Promise<string[]>> {
  const seen: string[] = [];
  await page.exposeFunction('quaderCspViolation', (text: string) => seen.push(text));
  await page.addInitScript(() => {
    document.addEventListener('securitypolicyviolation', (e) => {
      void (window as unknown as { quaderCspViolation(t: string): void }).quaderCspViolation(
        `${e.violatedDirective} blocked ${e.blockedURI} at ${e.sourceFile}:${e.lineNumber}`,
      );
    });
  });
  return async () => seen;
}

export { expect };

/**
 * Runs axe-core on the page as it is and fails on a violation of impact serious or critical. This is the browser
 * tier of Q-UI-11: `color-contrast` and the document-level rules (landmarks, `lang`, title) count here, which
 * the jsdom tier cannot evaluate.
 */
export async function expectAccessible(page: Page, screen: string): Promise<void> {
  // A dialog or a menu that is still fading in has a blended colour: wait for the transitions that end.
  await page.evaluate(() =>
    Promise.all(
      document
        .getAnimations()
        .filter((a) => a.effect?.getComputedTiming().iterations !== Infinity)
        .map((a) => a.finished.catch(() => undefined)),
    ),
  );
  const result = await new AxeBuilder({ page }).analyze();
  const bad = result.violations.filter((v) => v.impact === 'serious' || v.impact === 'critical');
  expect(
    bad.map(
      (v) =>
        `${v.impact} ${v.id}: ${v.help} (${v.nodes.length}) ${v.nodes
          .map((n) => {
            // a contrast violation names the colours axe measured
            const data = n.any.find((c) => c.id === 'color-contrast')?.data as { fgColor?: string; bgColor?: string; contrastRatio?: number } | undefined;
            return n.target.join(' ') + (data ? ` [${data.fgColor} on ${data.bgColor}, ${data.contrastRatio}]` : '');
          })
          .slice(0, 3)
          .join(' | ')}`,
    ),
    `axe on ${screen}`,
  ).toEqual([]);
}

/**
 * Signs in through the test IdP (alice or bob) and waits for the UI to show the session. The dev profile sets
 * `autoRedirect`, so the sign-in route leaves for the IdP's form at once; the sign-in screen itself is
 * checked in the journey of the local form, which suppresses the redirect.
 */
export async function signInWithKeycloak(page: Page, user: 'alice' | 'bob', password: string, ui = '/ui/en'): Promise<void> {
  await page.goto(`${ui}/login`);
  await page.locator('#username').fill(user);
  await page.locator('#password').fill(password);
  await page.locator('#kc-login').click();
  await expect(page.getByRole('button', { name: /User menu|Benutzermen/ })).toBeVisible();
}

/** The most one local sign-in waits for a replica that still holds a rotated break-glass password (R-AUTH-014): the 2 minutes a kubelet takes to deliver the Secret, and the replica that notices it. */
export const rotationWaitCapMs = 3 * 60_000;

/**
 * How long the answer of one login POST may take. The default of 15 s is the budget of a UI action; the answer of the
 * login is the server's: a hashed password check and its database writes on a cluster that the same run shares with
 * other legs, which has stood still for 10 s and more (Q-ARCH-469). It is the bound of a hang, not of a speed.
 */
export const loginAnswerMs = 60_000;

const isLoginPost = (r: { url(): string; method(): string }): boolean => r.url().endsWith('/auth/local/login') && r.method() === 'POST';

/**
 * Submits the local sign-in form with `submit` (the click on its button) and waits out a break-glass rotation: after
 * the operator rotated `quader-break-glass`, a replica whose file still holds the replaced password answers the local
 * login `503 break_glass_rotating` with a `Retry-After` until its kubelet delivers the new one (R-AUTH-014,
 * Q-AUTH-610). A long-lived dev cluster meets that window once a day; the sign-in then waits for the Retry-After and
 * submits again, for at most `rotationWaitCapMs` in total (Q-AUTH-194). Any other answer, 503 or not, ends the wait and is left to the
 * journey's own assertion. The test's timeout grows by the time waited, so that the wait is not charged to the journey.
 * A login POST that gets no answer within `loginAnswerMs` fails with whether the request left the browser at all, so
 * that a form which did not submit is told from a server that did not answer.
 */
export async function submitLocalForm(page: Page, submit: () => Promise<void>): Promise<void> {
  let waited = 0;
  let sent = 0;
  const onRequest = (r: Request): void => {
    if (isLoginPost(r)) sent++;
  };
  page.on('request', onRequest);
  try {
    for (;;) {
      const sentBefore = sent;
      const answered = page.waitForResponse((r) => isLoginPost(r.request()), { timeout: loginAnswerMs });
      answered.catch(() => undefined); // reported below, at the await; a rejection while the click runs is not unhandled
      await submit();
      let res;
      try {
        res = await answered;
      } catch (e) {
        throw new Error(
          sent > sentBefore
            ? `the login POST was sent and got no answer within ${loginAnswerMs / 1000} s`
            : `the click did not send a login POST within ${loginAnswerMs / 1000} s (the form did not submit)`,
          { cause: e },
        );
      }
      if (res.status() !== 503 || ((await res.json().catch(() => ({}))) as { code?: string }).code !== 'break_glass_rotating') return;
      const retryAfter = Number(res.headers()['retry-after']);
      const wait = (Number.isFinite(retryAfter) && retryAfter >= 1 ? retryAfter : 1) * 1000 + 1000;
      if (waited + wait > rotationWaitCapMs) {
        throw new Error(`the break-glass login is still refused for a rotation (503 break_glass_rotating) after ${waited / 1000} s, limit ${rotationWaitCapMs / 1000} s`);
      }
      console.log(`break-glass rotation (R-AUTH-014): waiting ${wait / 1000} s for the Retry-After, ${waited / 1000} s waited so far`);
      test.info().setTimeout(test.info().timeout + wait);
      await page.waitForTimeout(wait);
      waited += wait;
    }
  } finally {
    page.off('request', onRequest);
  }
}

/** Signs in as the break-glass administrator with the local form and waits for the session. */
export async function signInLocal(page: Page, ui = '/ui/en'): Promise<void> {
  await page.goto(`${ui}/login?auto_sign_in=false`);
  await page.getByLabel(/Username|Benutzername/).fill('admin');
  await page.getByLabel(/Password|Passwort/).fill(breakGlassPassword);
  await submitLocalForm(page, () => page.locator('form.local button[type=submit]').click());
  await expect(page.locator('.user-name')).toHaveText('admin');
}

/** Signs out through the user menu; the IdP ends its session and sends the browser back to the signed-out page. */
export async function signOut(page: Page): Promise<void> {
  await page.getByRole('button', { name: /User menu|Benutzermenü/ }).click();
  await page.getByRole('menuitem', { name: /Sign out|Abmelden/ }).click();
}

/**
 * Opens the filter drawer of a list screen (Q-UI-420), if it is closed, and returns it: a dialog named **Filters** over the page,
 * whose filters stand open, one under the other.
 */
export async function openFilters(page: Page): Promise<Locator> {
  const drawer = page.getByRole('dialog', { name: 'Filters' });
  if (!(await drawer.isVisible())) await page.getByRole('button', { name: /^Filters/ }).first().click();
  await expect(drawer).toBeVisible();
  return drawer;
}

/** Applies the open filter drawer with its **Apply filters** button; the drawer closes. */
export async function applyFilters(page: Page): Promise<void> {
  const drawer = page.getByRole('dialog', { name: 'Filters' });
  await drawer.getByRole('button', { name: 'Apply filters' }).click();
  await expect(drawer).toBeHidden();
}

/**
 * Names a principal in the shared principal field labelled `label` (R-UI-150), as a person does: types `search` into the
 * combobox and clicks the match whose row names `match` (a name, a username or a group's name). Nobody types a reference.
 */
export async function choosePrincipal(scope: Page | Locator, label: string, search: string, match: string | RegExp): Promise<void> {
  await scope.getByRole('combobox', { name: label, exact: true }).fill(search);
  await scope.getByRole('option', { name: match }).first().click();
}

