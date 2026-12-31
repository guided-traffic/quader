import { Component, signal } from '@angular/core';
import { Router } from '@angular/router';
import { ExplainApi, PermissionExplanation } from '../../api/explain-api';
import { OwnershipApi } from '../../api/ownership-api';
import { FakeOwnershipApi, effective, holder } from '../../api/testing/fakes-ownership';
import { ApiError } from '../../api/problem';
import { FakeExplainApi, explainStep, sampleExplanation } from '../../api/testing/fakes-explain';
import { Notifier } from '../../core/notifier';
import { answerOf, expectAccessible, renderScreen, settle, text } from '../../testing/screen';
import { ExplainPage, whoOf } from './explain-page';
import { ExplainWhy } from './explain-why';
import { Explanation } from './explanation';
import { plainText as plainTextOf } from '../../shared/value-list';
import { explainRoute, explanationText, requestOf, stepSentence, summary } from './explanation-words';

/** The deny example of R-AUTHZ-024: alice may deploy through her group, the name belongs to team-pay. */
const denied = (): PermissionExplanation =>
  sampleExplanation({ principal: 'user:alice', repository: 'web/npm-internal', package: '@acme/frontend', actions: ['deploy'] });

@Component({
  selector: 'quader-explanation-host',
  imports: [Explanation],
  template: `<quader-explanation [answer]="answer()" [compact]="compact()" />`,
})
class Host {
  readonly answer = signal<PermissionExplanation>(denied());
  readonly compact = signal(false);
}

describe('The explanation (R-UI-028, R-AUTHZ-024)', () => {
  it('R-UI-028 the deny example names the decision with its reason code, the steps in evaluation order and the ownership step with its owners', async () => {
    const r = await renderScreen(Host);
    const root = r.root;
    expect(text(root.querySelector('.decision')!)).toContain('Denied deny.ownership 403');
    expect(text(root.querySelector('.summary')!)).toBe('The user alice cannot deploy @acme/frontend in web/npm-internal.');
    // A screen reader reads the steps as an ordered list, in the order the evaluator made them.
    const steps = [...root.querySelectorAll<HTMLElement>('ol.steps > li')];
    expect(steps.map((s) => s.dataset['check'])).toEqual(['principal', 'level', 'grant', 'ownership', 'shadowing']);
    const ownership = steps[3]!;
    expect(ownership.classList).toContain('decides');
    expect(text(ownership)).toContain('The name belongs to other owners:');
    expect(text(ownership)).toContain('Decides');
    expect(text(ownership.querySelector('[data-testid="explanation-owners"]')!)).toBe('group:team-pay');
    // Each source links the page that holds it, for a reader who may open it (the administrator's session).
    const grant = steps[2]!;
    expect(text(grant)).toContain('deploy is granted by 2 sources:');
    const links = [...grant.querySelectorAll('a')].map((a) => a.getAttribute('href'));
    expect(links).toEqual(['/projects/web/members', '/projects/web/policies/team-web-publish']);
    expect(text(root.querySelector('.facts')!)).toContain('None: the decision applies no exposure rule');
    await expectAccessible(root);
  });

  it('R-UI-028 the short form shows the deciding step and folds every check away', async () => {
    const r = await renderScreen(Host, { setup: () => undefined });
    r.fixture.componentInstance.compact.set(true);
    await settle(r.fixture);
    expect(r.root.querySelector('ol.steps')).toBeNull();
    const deciding = [...r.root.querySelectorAll('[data-testid="explanation-deciding"]')];
    expect(deciding.length).toBe(1);
    expect(text(deciding[0]!)).toContain('The name belongs to other owners:');
    (r.root.querySelector('quader-disclosure .inline-toggle') as HTMLButtonElement).click();
    await settle(r.fixture);
    expect(r.root.querySelectorAll('ol.steps > li').length).toBe(5);
  });

  it('R-UI-028 a conditional answer says that one job needs a token, whatever made it conditional', async () => {
    const r = await renderScreen(Host);
    r.fixture.componentInstance.answer.set({ ...denied(), conditional: true });
    await settle(r.fixture);
    expect(text(r.root.querySelector('[data-testid="explanation-conditional"]')!)).toBe(
      "Some of the mapping's jobs may hold it. The answer for one job needs one of its tokens.",
    );
  });

  it('R-UI-028 Copy as text and Copy as JSON put the whole answer on the clipboard', async () => {
    const r = await renderScreen(Host);
    const written: string[] = [];
    const clipboard = navigator.clipboard;
    Object.defineProperty(navigator, 'clipboard', { value: { writeText: async (v: string) => void written.push(v) }, configurable: true });
    try {
      const buttons = [...r.root.querySelectorAll<HTMLButtonElement>('.copy button')];
      buttons[0]!.click();
      await settle(r.fixture);
      buttons[1]!.click();
      await settle(r.fixture);
    } finally {
      Object.defineProperty(navigator, 'clipboard', { value: clipboard, configurable: true });
    }
    expect(written[0]).toContain('Denied · deny.ownership (403)');
    expect(written[0]).toContain('4. The name belongs to other owners: (ownership, deny, deny.ownership) [decides]');
    expect(written[0]).toContain('   - group:team-pay');
    expect(JSON.parse(written[1]!)).toEqual(denied());
    expect(r.get(Notifier)).toBeTruthy();
  });
});

describe('The words of an explanation', () => {
  it('R-AUTHZ-024 each step is a sentence of its codes: a token scope, a level for an external user, a CI template, a reservation', () => {
    const x = denied();
    const scope = explainStep({ check: 'scope', action: 'deploy', result: 'deny', reason: 'deny.scope' });
    expect(plainTextOf(stepSentence(scope, x))).toBe(
      "The token's scope does not admit deploy here: a scope is a ceiling over what its owner holds.",
    );
    const level = explainStep({ check: 'level', action: 'read', result: 'skip', level: 'internal' });
    expect(plainTextOf(stepSentence(level, { ...x, subject: { ...x.subject, internal: false } }))).toBe(
      'The level is internal: it admits internal users only, and this subject is external.',
    );
    // R-AUTHZ-030: a CI token is not internal for another reason than an external flag (Q-AUTHZ-268, Q-AUTHZ-430).
    expect(plainTextOf(stepSentence(level, { ...x, subject: { ...x.subject, kind: 'ci_mapping', internal: false } }))).toBe(
      'The level is internal: it admits internal subjects only, and this CI token is not one: its CI is public, or an external user wrote its mapping or started its job.',
    );
    const ci = explainStep({ check: 'grant', action: 'deploy', result: 'conditional' });
    expect(plainTextOf(stepSentence(ci, x))).toBe('deploy is granted only to a CI job whose claims render to this coordinate:');
    const reserved = explainStep({
      check: 'ownership',
      action: 'deploy',
      result: 'deny',
      ownership: { state: 'unclaimed', versions: false, verdict: 'not-owner', owners: [], reservation: { pattern: '@acme/*', owners: null } },
    });
    expect(plainTextOf(stepSentence(reserved, x))).toBe('The name lies under the reservation @acme/*, which other owners hold:');
    const hidden = { ...reserved, ownership: { ...reserved.ownership!, owners: null, reservation: null } };
    expect(plainTextOf(stepSentence(hidden, x))).toBe('The name is owned by others.');
  });

  it('R-AUTHZ-024 the endpoint the question was asked on: a package it hides, and a deployment target it does not name', async () => {
    const x = denied();
    const asked = explainStep({ check: 'exposure', action: 'deploy', result: 'deny', reason: 'deny.exposure', decides: true });
    const hides: PermissionExplanation = { ...x, reason: 'deny.exposure', status: 404, steps: [x.steps[0]!, asked] };
    expect(plainTextOf(stepSentence(asked, x))).toBe('The endpoint you ask on does not expose it.');
    expect(explanationText(hides)).toContain('Endpoint: the one you ask on.');
    const target = explainStep({ check: 'deploy-target', action: 'deploy', result: 'deny', reason: 'deny.no-grant', exposure: 'hidden', decides: true });
    expect(plainTextOf(stepSentence(target, x))).toBe('A write is decided on the deployment target, which this endpoint does not show.');
    expect(plainTextOf(stepSentence({ ...target, exposure: null }, x))).toBe('The virtual repository has no deployment target, so it takes no write.');

    const r = await renderScreen(Host);
    r.fixture.componentInstance.answer.set(hides);
    await settle(r.fixture);
    expect(text(r.root.querySelector('.facts')!)).toContain('EndpointThe one you ask on');
    r.fixture.componentInstance.answer.set({ ...x, reason: 'deny.no-grant', steps: [x.steps[0]!, target] });
    await settle(r.fixture);
    expect(text(r.root.querySelector('li.decides')!)).not.toContain('hidden');
    expect(text(r.root.querySelector('.facts')!)).toContain('None: the decision applies no exposure rule');
  });

  it('R-UI-003 the address carries the question, and only a complete one is asked', () => {
    expect(requestOf({ principal: 'user:alice', repository: 'web/npm', action: 'deploy', package: '@a/b' })).toEqual({
      principal: 'user:alice',
      repository: 'web/npm',
      actions: ['deploy'],
      package: '@a/b',
    });
    expect(requestOf({ token: 't-1', repository: 'web/npm', action: 'read', path: 'x/y.tgz', endpoint: 'external' })).toEqual({
      token: 't-1',
      repository: 'web/npm',
      actions: ['read'],
      path: 'x/y.tgz',
      endpoint: 'external',
    });
    expect(requestOf({ principal: 'user:alice', action: 'read' })).toBeNull();
    expect(requestOf({ principal: 'user:alice', repository: 'web/npm', action: 'write' })).toBeNull();
    expect(explainRoute({ token: 't-1', repository: undefined })).toEqual({ commands: ['/admin/permissions/explain'], queryParams: { token: 't-1' } });
    expect(whoOf({ principal: 'ci:gitlab/web/tags' })).toBe('mapping');
    expect(whoOf({ principal: 'anonymous' })).toBe('anonymous');
    expect(whoOf({ token: 't-1' })).toBe('token');
    expect(plainTextOf(summary(sampleExplanation({ token: 't-1', repository: 'web/npm', actions: ['read'] })))).toBe(
      'A token of priya can read web/npm.',
    );
    expect(explanationText(sampleExplanation({ token: 't-1', repository: 'web/npm', actions: ['read'] }))).toContain('Endpoint: none');
  });
});

describe('Explain access in the admin area (R-UI-028)', () => {
  it('R-UI-028 the page asks the question its address carries and shows the answer; a new question goes into the address', async () => {
    const r = await renderScreen(ExplainPage, {
      setup: async (get) => {
        await get(Router).navigateByUrl('/admin/permissions/explain?principal=user:alice&repository=web/npm-internal&package=@acme/frontend&action=deploy');
      },
    });
    const fake = r.get(ExplainApi) as FakeExplainApi;
    expect(fake.asked).toEqual([{ principal: 'user:alice', repository: 'web/npm-internal', package: '@acme/frontend', actions: ['deploy'] }]);
    expect(text(r.root.querySelector('.decision')!)).toContain('Denied');
    // The person is shown as the person field's chip, never as typed principal syntax.
    expect(text(r.root.querySelector('quader-principal-field .chip-name')!)).toBe('alice');

    const router = r.get(Router);
    const action = r.root.querySelector<HTMLSelectElement>('select[name="action"]')!;
    action.value = 'read';
    action.dispatchEvent(new Event('change'));
    await answerOf(r.fixture, () => r.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.click());
    expect(router.url).toContain('action=read');
    expect(fake.asked.at(-1)).toEqual({ principal: 'user:alice', repository: 'web/npm-internal', package: '@acme/frontend', actions: ['read'] });
    expect(text(r.root.querySelector('.decision')!)).toContain('Allowed');
    await expectAccessible(r.root);
  });

  it('R-UI-028 a question without a subject or a repository asks nothing and says what is missing', async () => {
    const r = await renderScreen(ExplainPage);
    const fake = r.get(ExplainApi) as FakeExplainApi;
    r.root.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await settle(r.fixture);
    expect(text(r.root)).toContain('Choose who to explain.');
    expect(fake.asked).toEqual([]);
  });

  it('R-UI-028 a repository without anyone to explain lists who holds which permission there, each row explaining that principal; an answer folds the list', async () => {
    const r = await renderScreen(ExplainPage, {
      setup: async (get) => {
        const own = get(OwnershipApi) as FakeOwnershipApi;
        own.reads.set(
          'web/files|path:releases/app.zip',
          effective('web/files', [
            holder('user:lea', { actions: ['read', 'manage', 'deploy'], sources: [{ kind: 'role', project: 'web', role: 'maintainer' }] }),
            holder('group:team-web', { actions: ['read'], sources: [{ kind: 'policy', name: 'web-readers' }] }),
          ], { format: 'generic', visibility: 'internal' }),
        );
        await get(Router).navigateByUrl('/admin/permissions/explain?repository=web/files&path=releases/app.zip&action=read');
      },
    });
    await settle(r.fixture);
    const own = r.get(OwnershipApi) as FakeOwnershipApi;
    expect((r.get(ExplainApi) as FakeExplainApi).asked).toEqual([]);
    expect(own.effectiveReads).toEqual(['web/files|path:releases/app.zip']);
    const section = r.root.querySelector('[data-testid="holders-section"]')!;
    expect(section.querySelector('button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('true');
    expect(text(section.querySelector('[data-testid="holders-level"]')!)).toContain('every signed-in internal user reads it');
    const rows = [...section.querySelectorAll('tbody tr')];
    expect(rows.map((tr) => text(tr.querySelector('td.granted')!))).toEqual(['read, deploy, manage', 'read']);
    expect(text(rows[1]!)).toContain('Policy web-readers');
    const explain = rows[0]!.querySelector<HTMLAnchorElement>('[data-testid="holder-explain"]')!;
    expect(explain.getAttribute('aria-label')).toBe('Explain the access of lea');
    expect(Object.fromEntries(new URL(explain.href).searchParams)).toEqual({
      principal: 'user:lea',
      repository: 'web/files',
      path: 'releases/app.zip',
      action: 'read',
    });
    await expectAccessible(r.root);

    // The row's Explain asks: the answer stands first, the list is a closed detail below it.
    await r.get(Router).navigateByUrl(explain.getAttribute('href')!);
    await settle(r.fixture);
    expect((r.get(ExplainApi) as FakeExplainApi).asked.at(-1)).toEqual({ principal: 'user:lea', repository: 'web/files', path: 'releases/app.zip', actions: ['read'] });
    expect(r.root.querySelector('[data-testid="holders-section"] button[aria-expanded]')!.getAttribute('aria-expanded')).toBe('false');
  });

  it('R-UI-216 a refused question shows everything its answer carried', async () => {
    const r = await renderScreen(ExplainPage, {
      setup: async (get) => {
        (get(ExplainApi) as FakeExplainApi).explain = async () => {
          throw new ApiError(403, { code: 'forbidden', detail: 'You need policies:read and identities:read.' }, 'req-9');
        };
        await get(Router).navigateByUrl('/admin/permissions/explain?principal=user:alice&repository=web/npm&action=read');
      },
    });
    const notice = r.root.querySelector('quader-error-notice')!;
    expect(text(notice)).toContain('req-9');
    expect(text(notice)).toContain('You need policies:read and identities:read.');
  });
});

@Component({
  selector: 'quader-why-host',
  imports: [ExplainWhy],
  template: `<quader-explain-why [question]="question" />`,
})
class WhyHost {
  readonly question = { repository: 'web/npm-internal', package: '@acme/frontend', actions: ['deploy' as const] };
}

describe('Why? for oneself (R-UI-028)', () => {
  it('R-UI-028 asks for the caller itself only when opened, then shows the short explanation', async () => {
    const r = await renderScreen(WhyHost);
    const fake = r.get(ExplainApi) as FakeExplainApi;
    expect(fake.asked).toEqual([]);
    await answerOf(r.fixture, () => (r.root.querySelector('quader-disclosure .inline-toggle') as HTMLButtonElement).click());
    expect(fake.asked).toEqual([{ repository: 'web/npm-internal', package: '@acme/frontend', actions: ['deploy'] }]);
    expect(r.root.querySelector('[data-testid="explanation-deciding"]')).not.toBeNull();
    await expectAccessible(r.root);
  });
});
