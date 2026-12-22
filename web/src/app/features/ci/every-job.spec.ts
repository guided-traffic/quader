import { describe, expect, it } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { FakeCiApi, sampleIssuer, sampleMapping } from '../../api/testing/fakes-ci';
import { answerOf, buttonByText, expectAccessible, renderScreen, settle, text, type } from '../../testing/screen';
import { ApiError } from '../../api/problem';
import { everyJobInput, everyJobNotice, everyJobReads } from './every-job';
import { IssuerDetail } from './issuer-detail';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;
const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

/** An every-job mapping as the API stores it, reading upstream/* and through a group the screen does not edit. */
function stored(): ReturnType<typeof sampleMapping> {
  return sampleMapping({
    name: 'every-job',
    tier: 'every-job',
    priority: 1,
    match: { everyJob: true },
    grants: {
      policies: ['ci-read-internal'],
      groups: ['ci-readers'],
      inline: [{ repositories: ['upstream/*'], packages: { include: ['**'] }, actions: ['read'], ownership: 'none' }],
    },
    version: 3,
  });
}

describe('What every job of an issuer reads (R-CI-039, R-UI-035)', () => {
  it('R-CI-039 off on a private issuer; "Let every job read" offers upstream/* and creates it without an ETag', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com' } });
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="every-job-off"]')!)).toBe('Only jobs that a mapping matches receive a token.');
    buttonByText(root, 'Let every job read').click();
    await settle(fixture);
    const area = root.querySelector('textarea[name="every-job-repositories"]') as HTMLTextAreaElement;
    expect(area.value).toBe('upstream/*');
    type(area, 'upstream/*\nmirrors/npm-proxy');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save').click());
    const api = ci(get);
    expect(api.calls).toContain('putEveryJob gitlab-com');
    expect(api.ifMatch).toEqual([]);
    const saved = api.mappings.find((m) => m.tier === 'every-job')!;
    expect(saved.match).toEqual({ everyJob: true });
    expect(saved.grants.inline).toEqual([{ repositories: ['upstream/*', 'mirrors/npm-proxy'], packages: { include: ['**'] }, actions: ['read'] }]);
    const on = text(root.querySelector('[data-testid="every-job-on"]')!);
    expect(on).toContain('Every valid job of this issuer receives a token that reads:');
    // In words: the repositories one per line, no grant syntax (`read:`, `· **`).
    const reads = root.querySelector('[data-testid="every-job-reads"]')!;
    expect([...reads.querySelectorAll('dt')].map((d) => text(d))).toEqual(['Repositories']);
    expect([...reads.querySelectorAll('li')].map((l) => text(l))).toEqual(['upstream/*', 'mirrors/npm-proxy']);
    expect(text(root)).not.toContain('read:');
    expect(text(root)).not.toContain('**');
    expect(text(root)).toContain("Like every token of your organization's own CI, it also reads every repository whose visibility is internal");
    await expectAccessible(root);
  });

  it('R-CI-039 on: the mapping list leaves it out, Edit keeps its groups and replaces with the loaded ETag, Stop deletes it', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        ci(g).mappings = [...ci(g).mappings, stored()];
      },
    });
    await settle(fixture);
    const reads = root.querySelector('[data-testid="every-job-reads"]')!;
    expect([...reads.querySelectorAll('dt')].map((d) => text(d))).toEqual(['Repositories', 'Policies', 'Groups']);
    expect([...reads.querySelectorAll('dd')].map((d) => text(d))).toEqual(['upstream/*', 'ci-read-internal', 'ci-readers']);
    expect([...root.querySelectorAll('tbody tr th')].map((r) => text(r))).toEqual(['team-a-release']);
    buttonByText(root, 'Edit').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save').click());
    const api = ci(get);
    expect(api.ifMatch).toEqual(['"3"']);
    expect(api.mappings.find((m) => m.tier === 'every-job')!.grants.groups).toEqual(['ci-readers']);

    buttonByText(root, 'Stop').click();
    await settle(fixture);
    const ask = overlay().querySelector('quader-confirm-dialog') as HTMLElement;
    expect(text(ask)).toContain('From then on only jobs that a mapping matches receive a token.');
    await answerOf(fixture, () => buttonByText(ask, 'Stop').click());
    expect(api.calls).toContain('deleteEveryJob gitlab-com');
    expect(root.querySelector('[data-testid="every-job-off"]')).toBeTruthy();
  });

  it('R-UI-044 a grant refused as a whole leaves on an edit of either part, a refused policy once its chip is removed', async () => {
    const { root, fixture } = await renderScreen(IssuerDetail, { inputs: { issuer: 'gitlab-com' } });
    await settle(fixture);
    buttonByText(root, 'Let every job read').click();
    await settle(fixture);
    const area = root.querySelector('textarea[name="every-job-repositories"]') as HTMLTextAreaElement;
    const picker = root.querySelector('quader-ci-name-picker') as HTMLElement;
    const pickerError = (): string | null => picker.querySelector('.field-error')?.textContent?.trim() ?? null;
    // The form's own words (Q-UI-2563): it offers repositories and policies, not the groups and inline grants of the code's sentence.
    const empty = 'Every job would read nothing. Name a repository or a policy.';
    const unknown = 'A policy of the list does not exist.';

    // Nothing to read: refused at /grants, said at the policies; typing a repository corrects it.
    type(area, '');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save').click());
    expect(pickerError()).toBe(empty);
    // Said at the field, so no notice repeats it.
    expect(root.querySelector('quader-ci-every-job form quader-error-notice')).toBeNull();
    type(area, 'upstream/*');
    await settle(fixture);
    expect(pickerError()).toBeNull();

    // Again, corrected by adding a policy in the picker: an edit of the other part.
    type(area, '');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Save').click());
    expect(pickerError()).toBe(empty);
    type(picker.querySelector('input') as HTMLInputElement, 'nope');
    await settle(fixture);
    buttonByText(picker, 'Add').click();
    await settle(fixture);
    expect(pickerError()).toBeNull();

    // An unknown policy is refused at /grants/policies/0: removing its chip, a click that types nothing, settles it.
    await answerOf(fixture, () => buttonByText(root, 'Save').click());
    expect(pickerError()).toBe(unknown);
    (picker.querySelector('.chip-remove') as HTMLButtonElement).click();
    await settle(fixture);
    expect(pickerError()).toBeNull();
  });

  it('R-UI-044 the form shows no notice for a refusal it says at its fields, also once corrected, and one for any other', () => {
    const refusedAt = (...pointers: string[]): ApiError =>
      new ApiError(422, { code: 'validation_failed', errors: pointers.map((pointer) => ({ pointer, code: 'invalid_value', reason: 'refused', problem: 'x' })) }, 'r');
    const atFields = refusedAt('/grants', '/grants/policies/0', '/grants/inline/0/repositories/1');
    expect(everyJobNotice(atFields)).toBeNull();
    atFields.settle('/grants');
    expect(everyJobNotice(atFields)).toBeNull();
    const group = refusedAt('/grants/groups/0');
    expect(everyJobNotice(group)).toBe(group);
    const conflict = new ApiError(412, { code: 'precondition_failed' }, 'r');
    expect(everyJobNotice(conflict)).toBe(conflict);
    expect(everyJobNotice(null)).toBeNull();
  });

  it('R-CI-039 a public issuer says why and points to the mappings below, where one pins one group', async () => {
    const { root, fixture, get } = await renderScreen(IssuerDetail, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        ci(g).issuers = [sampleIssuer({ publicIssuer: true, mappingCount: 1 })];
      },
    });
    await settle(fixture);
    expect(text(root.querySelector('[data-testid="every-job-public"]')!)).toContain('This issuer is public');
    expect(text(root.querySelector('[data-testid="every-job-public"]')!)).toContain('here “every job” would be every job of every account at this CI service');
    expect(root.querySelectorAll('a[href="/admin/ci/gitlab-com/mappings/new"]').length).toBe(1);
    expect(ci(get).calls.filter((c) => c.includes('EveryJob'))).toEqual([]);
  });

  it('R-CI-039 a reader sees what every job reads and cannot change it', async () => {
    const { root, fixture } = await renderScreen(IssuerDetail, {
      inputs: { issuer: 'gitlab-com' },
      capabilities: ['ci:read'],
      setup: (g) => {
        ci(g).mappings = [...ci(g).mappings, stored()];
      },
    });
    await settle(fixture);
    expect((buttonByText(root, 'Edit') as HTMLButtonElement).disabled).toBe(true);
    expect((buttonByText(root, 'Stop') as HTMLButtonElement).disabled).toBe(true);
    expect(text(root)).toContain('Read only: changing this needs the permission ci:write');
  });

  it('R-CI-039 the body from the form keeps what only the API set: groups, further grants, paths', () => {
    const m = stored();
    const withPaths = { ...m, grants: { ...m.grants, inline: [{ repositories: ['generic-local'], paths: { include: ['tools/**'] }, actions: ['read' as const] }, ...m.grants.inline!] } };
    const body = everyJobInput(withPaths, ['generic-local', 'upstream/*'], []);
    expect(body.match).toEqual({ everyJob: true });
    expect(body.grants.groups).toEqual(['ci-readers']);
    expect(body.grants.policies).toEqual([]);
    expect(body.grants.inline).toEqual([
      { repositories: ['generic-local', 'upstream/*'], paths: { include: ['tools/**'] }, actions: ['read'] },
      m.grants.inline![0],
    ]);
    expect(everyJobInput(null, [], ['ci-read-internal']).grants).toEqual({ policies: ['ci-read-internal'], groups: [], inline: [] });
  });

  it('R-CI-039 a grant the API narrowed says to what, and a repository named twice stands once', () => {
    const reads = everyJobReads({
      policies: ['ci-read-internal'],
      inline: [
        { repositories: ['upstream/*'], packages: { include: ['**'] }, actions: ['read'] },
        { repositories: ['upstream/*'], packages: { include: [] }, actions: ['read'] },
        { repositories: ['web/npm-internal'], packages: { include: ['@acme/*'], exclude: ['@acme/secret'] }, actions: ['read'] },
        { repositories: ['generic-local'], paths: { include: ['tools/**'] }, actions: ['read'] },
      ],
    });
    expect(reads.repositories).toEqual([
      { repository: 'upstream/*', narrowed: '' },
      { repository: 'web/npm-internal', narrowed: 'only the packages @acme/*, except the packages @acme/secret' },
      { repository: 'generic-local', narrowed: 'only the paths tools/**' },
    ]);
    expect(reads.policies).toEqual(['ci-read-internal']);
    expect(reads.groups).toEqual([]);
  });
});
