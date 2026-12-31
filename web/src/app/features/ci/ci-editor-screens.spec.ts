import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { describe, expect, it, vi } from 'vitest';
import { CiApi } from '../../api/ci-api';
import { PolicyApi } from '../../api/authz-api';
import { ApiError } from '../../api/problem';
import { SessionApi } from '../../api/session-api';
import { FakeSessionApi } from '../../api/testing/fakes';
import { FakeCiApi, sampleIssuance, sampleMapping } from '../../api/testing/fakes-ci';
import { Notifier } from '../../core/notifier';
import { RepositoriesApi } from '../../api/repositories-api';
import { FakeRepositoriesApi } from '../../api/testing/fakes-catalog';
import { answerOf, storedText, buttonByText, choosePrincipal, expectAccessible, holdCalls, holdPages, renderScreen, settle, text, type, typeInto } from '../../testing/screen';
import { ClaimTester, explainRepositoryOf, mappingRef } from './claim-tester';
import { MappingEditor } from './mapping-editor';
import { ProjectCi } from './project-ci';
import { projectEntries } from '../../core/navigation';
import { ProjectsApi } from '../../api/projects-api';
import { FakeProjectsApi } from '../../api/testing/fakes-projects';
import { SessionStore } from '../../core/session-store';

type Get = <A>(token: abstract new (...args: never[]) => A) => A;
const ci = (get: Get): FakeCiApi => get(CiApi) as FakeCiApi;

const b64url = (v: unknown): string =>
  btoa(JSON.stringify(v)).replace(/\+/g, '-').replace(/\//g, '_').replace(/(?<!=)=+$/, '');
const SIGNATURE = 'c2lnbmF0dXJlLW9mLXRoZS10b2tlbg';
const token = (claims: unknown): string => `${b64url({ alg: 'RS256', typ: 'JWT' })}.${b64url(claims)}.${SIGNATURE}`;

const valueArea = (root: HTMLElement): HTMLTextAreaElement => root.querySelector('textarea[id$="-value"]') as HTMLTextAreaElement;
const checkbox = (root: HTMLElement, label: string): HTMLInputElement =>
  [...root.querySelectorAll('quader-checkbox')].find((c) => text(c).startsWith(label))!.querySelector('input') as HTMLInputElement;
const picker = (root: HTMLElement, i = 0): HTMLElement => root.querySelectorAll('quader-ci-name-picker')[i] as HTMLElement;
const pickerField = (root: HTMLElement, i = 0): HTMLInputElement => picker(root, i).querySelector('input') as HTMLInputElement;
const suggestions = (root: HTMLElement, i = 0): string[] =>
  [...picker(root, i).querySelectorAll('datalist option')].map((o) => (o as HTMLOptionElement).value);
const chips = (root: HTMLElement, i = 0): string[] => [...picker(root, i).querySelectorAll('.chip span[translate]')].map((c) => text(c));
/** Takes a name from the picker's suggestions: the browser fills the field and reports a change. */
function pick(root: HTMLElement, name: string, i = 0): void {
  const field = pickerField(root, i);
  type(field, name);
  field.dispatchEvent(new Event('change', { bubbles: true }));
}

/** A caller without any capability that is Owner of `web` (Q-AUTHZ-207, Q-CI-26). */
function projectAdmin() {
  return (get: Get): void => {
    (get(SessionApi) as FakeSessionApi).meResult = {
      roles: [],
      capabilities: [],
      principals: ['user:alice'],
      projects: [{ key: 'web', role: 'owner' }],
    };
    (get(RepositoriesApi) as FakeRepositoriesApi).repositories.forEach((r) => (r.project = r.key === 'generic-local' ? 'web' : r.project));
  };
}

/**
 * A caller without any capability that is a Maintainer of `web` (R-CI-019, Q-CI-97); its own check holds `holds` per repository key,
 * read and deploy on generic-local and nothing on releases unless given.
 */
function projectMaintainer(holds: Record<string, readonly string[]> = { 'generic-local': ['read', 'deploy'] }) {
  return (get: Get): void => {
    const session = get(SessionApi) as FakeSessionApi;
    session.meResult = { roles: [], capabilities: [], principals: ['user:carol'], projects: [{ key: 'web', role: 'maintainer' }] };
    session.allow = (c) => (holds[c.repository.replace(/^web\//, '')] ?? []).includes(c.action);
    (get(RepositoriesApi) as FakeRepositoriesApi).repositories.forEach((r) => (r.project = r.key === 'generic-local' ? 'web' : r.project));
  };
}

async function fillMinimalNewMapping(root: HTMLElement, fixture: Parameters<typeof settle>[0], write: boolean): Promise<void> {
  typeInto(root, 'Name', 'team-b-release');
  type(valueArea(root), '4711');
  pick(root, 'team-web-publish');
  await settle(fixture);
  if (write) {
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    type(root.querySelector('textarea[name="repositories-0"]') as HTMLTextAreaElement, 'npm-internal');
    type(root.querySelector('textarea[name="include-0"]') as HTMLTextAreaElement, '@team-b/*');
    checkbox(root, 'deploy').click();
    await settle(fixture);
  }
}

describe('The mapping editor (R-UI-035, R-CI-009 to R-CI-013)', () => {
  it('R-UI-035 an existing mapping opens with its condition as a tree, its grants and its options', async () => {
    const { root } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    expect(text(root)).toContain('gitlab-com/team-a-release');
    expect(root.querySelectorAll('quader-ci-condition-node input[list="ci-claims"]')).toHaveLength(2);
    expect([...root.querySelectorAll('quader-ci-condition-node input[list="ci-claims"]')].map((i) => (i as HTMLInputElement).value)).toEqual(['namespace_id', 'ref_protected']);
    expect(text(root)).toContain('ci-read-internal');
    expect(root.querySelector<HTMLTextAreaElement>('textarea[name="repositories-0"]')!.value).toBe('npm-internal');
    expect(root.querySelector<HTMLInputElement>('input[name="maxTtlSeconds"]')!.value).toBe('1800');
    // R-CI-012: no option admits a fork's pipeline, so the options offer none.
    expect(text(root)).not.toContain('other projects');
    expect(text(root)).toContain('Reads as: namespace_id in [4711] and ref_protected = true');
    // The claim names of the issuer's CI system are offered as suggestions (R-CI-031).
    const options = [...root.querySelectorAll('datalist#ci-claims option')].map((o) => (o as HTMLOptionElement).value);
    for (const claim of ['project_id', 'namespace_id', 'project_path', 'namespace_path', 'ref', 'ref_type', 'ref_protected', 'environment', 'pipeline_source', 'user_login']) {
      expect(options).toContain(claim);
    }
    await expectAccessible(root);
  });

  it('R-UI-035 a new mapping starts at the next priority, in the tier of the issuer, and saves what the form shows', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    expect(root.querySelector<HTMLInputElement>('input[name="priority"]')!.value).toBe('110');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    await fillMinimalNewMapping(root, fixture, false);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const stored = ci(get).mappings.find((m) => m.name === 'team-b-release')!;
    expect(stored.match).toEqual({ all: [{ claim: 'project_id', in: ['4711'] }] });
    expect(stored.priority).toBe(110);
    expect(stored.grants.policies).toEqual(['team-web-publish']);
    expect(navigate).toHaveBeenCalledWith(['/admin/ci', 'gitlab-com', 'mappings', 'team-b-release'], expect.objectContaining({ replaceUrl: true }));
  });

  it('R-UI-035 the policy picker is one text field from the start: held and saying so while its list loads, then suggesting the names', async () => {
    let releasePolicies!: () => void;
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        releasePolicies = holdPages(g(PolicyApi), 'list');
      },
    });
    const policies = pickerField(root, 0);
    expect(root.querySelectorAll('quader-ci-name-picker select')).toHaveLength(0);
    expect(policies.disabled).toBe(true);
    expect(policies.getAttribute('aria-busy')).toBe('true');
    expect(policies.placeholder).toBe('Loading policies…');

    releasePolicies();
    await settle(fixture);
    expect(pickerField(root, 0)).toBe(policies);
    expect(policies.disabled).toBe(false);
    expect(policies.getAttribute('aria-busy')).toBeNull();
    expect(policies.placeholder).toBe('Add a policy');
    expect(policies.getAttribute('list')).toBe(picker(root, 0).querySelector('datalist')!.id);
    expect(suggestions(root, 0)).toEqual(['team-web-publish']);

    pick(root, 'team-web-publish');
    await settle(fixture);
    expect(chips(root)).toEqual(['team-web-publish']);
    expect(policies.value).toBe('');
    expect(suggestions(root)).toEqual([]);

    type(policies, 'not-yet-listed');
    policies.dispatchEvent(new Event('change', { bubbles: true }));
    await settle(fixture);
    expect(chips(root)).toEqual(['team-web-publish']);
    policies.dispatchEvent(new KeyboardEvent('keydown', { key: 'Enter', bubbles: true }));
    await settle(fixture);
    expect(chips(root)).toEqual(['team-web-publish', 'not-yet-listed']);
  });

  it('R-UI-035 R-UI-150 R-UI-152 the groups of a system mapping are chosen from the search and kept by name', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    expect(root.querySelector('quader-principal-field')).not.toBeNull();
    await choosePrincipal(fixture, root, 'Groups', 'leads', 'web-leads');
    expect(text(root.querySelector('quader-principal-field .chips')!)).toContain('web-leads');
  });

  it('R-UI-035 a policy list that cannot be read leaves the same field for typed names', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        (g(PolicyApi) as unknown as { list: () => () => Promise<never> }).list = () => () => Promise.reject(new ApiError(503, null, null));
      },
    });
    const field = pickerField(root);
    expect(field.disabled).toBe(false);
    expect(suggestions(root)).toEqual([]);
    type(field, 'team-web-publish');
    await settle(fixture);
    buttonByText(picker(root), 'Add').click();
    await settle(fixture);
    expect(chips(root)).toEqual(['team-web-publish']);
  });

  it('R-CI-011 a grant that writes without ref_protected = true shows the rule before the save and one click adds the condition', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, true);
    expect(text(root)).toContain('must require ref_protected = true');
    buttonByText(root, 'Require protected refs').click();
    await settle(fixture);
    expect(text(root)).not.toContain('must require ref_protected = true');
    expect(text(root)).toContain('ref_protected = true');
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(ci(get).mappings.find((m) => m.name === 'team-b-release')?.match).toEqual({
      all: [{ claim: 'project_id', in: ['4711'] }, { claim: 'ref_protected', equals: true }],
    });
  });

  it('R-CI-011 R-UI-044 the server refusal unprotected_write is shown next to the condition in clear words, and read with its control', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, true);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const errors = root.querySelectorAll('section[aria-labelledby="ci-m-condition"] .field-error');
    expect(errors).toHaveLength(1);
    expect(errors[0]!.closest('quader-ci-condition-builder')).not.toBeNull();
    expect(text(errors[0]!)).toContain('must require protected refs');
    // The top group's select Match is read with the sentence (R-UI-044).
    const match = root.querySelector('quader-ci-condition-builder .group-head select') as HTMLSelectElement;
    expect(match.getAttribute('aria-invalid')).toBe('true');
    expect(match.getAttribute('aria-describedby')).toBe(errors[0]!.id);
    // In the JSON view the builder is gone, and the sentence stands above the JSON, which is read with it.
    buttonByText(root, 'JSON').click();
    await settle(fixture);
    expect(text(root.querySelector('#ci-m-match-error')!)).toContain('must require protected refs');
    expect(root.querySelector('#ci-m-json')!.getAttribute('aria-describedby')).toBe('ci-m-match-error');
  });

  it('R-CI-011 allowing unprotected refs shows a visible warning and the save shows the warning the server returns', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, true);
    expect(root.querySelector('#ci-m-unprotected-warning')).toBeNull();
    checkbox(root, 'Allow unprotected refs').click();
    await settle(fixture);
    const warning = root.querySelector('#ci-m-unprotected-warning');
    expect(text(warning!)).toContain('Anyone who can push a branch');
    expect(warning!.querySelector('.material-icons')).toBeTruthy();
    // With the option the hint of the rule is gone: the choice is made knowingly.
    expect(text(root)).not.toContain('must require ref_protected = true');
    const navigate = vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const state = (navigate.mock.calls[0]![1] as { state: { warnings: { code: string }[] } }).state;
    expect(state.warnings.map((w) => w.code)).toEqual(expect.arrayContaining(['unprotected_refs_allowed', 'write_without_event_condition']));
  });

  it('R-CI-010 R-UI-214 the warnings of a replace are shown in the screen\'s words, not the server\'s detail', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    typeInto(root, 'Description', 'Changed text');
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    expect(ci(get).calls).toContain('replaceMapping system gitlab-com/team-a-release');
    expect(ci(get).ifMatch).toEqual(['"1"']);
    const warnings = text(root.querySelector('quader-ci-warnings')!);
    expect(warnings).toContain('Saved, with warnings');
    expect(warnings).toContain('The mapping writes without a condition on pipeline_source.');
    expect(warnings).not.toContain('Add a pipeline_source condition');
  });

  it('R-AUTHZ-045 a save whose inline grant reads a Debian repository by package says that its clients get no index', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' },
      setup: (get) => {
        ci(get).mappings = [sampleMapping({ grants: { policies: [], groups: [], inline: [{ repositories: ['deb-internal'], packages: { include: ['acme-*'] }, actions: ['read'] }] } })];
      },
    });
    typeInto(root, 'Description', 'Reads the Debian packages of acme');
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    const warnings = text(root.querySelector('quader-ci-warnings')!);
    expect(warnings).toContain('An inline grant reads a Debian, RPM or Alpine repository by package: APT, dnf and apk get no index of it');
    expect(warnings).toContain('/grants/inline/0/packages');
    expect(warnings).not.toContain('the grant narrows by package');
  });

  it('R-CI-013 explicit ownership none on a writing grant warns before the save (shared_ownership)', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    const owner = [...root.querySelectorAll('quader-select-field')].find((f) => text(f).includes('Ownership of package names'))!.querySelector('select') as HTMLSelectElement;
    type(owner, 'none');
    await settle(fixture);
    expect(text(root)).toContain('co-owns them (shared_ownership)');
  });

  it('R-CI-009 a priority that is taken shows next to the priority field', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, false);
    typeInto(root, 'Priority', '100');
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(text(root)).toContain('Another mapping of this tier has this priority');
  });

  it('R-CI-013 the 422 reasons of the grants appear under the grant they name', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, false);
    ci(get).failure = new ApiError(
      422,
      { code: 'validation_failed', errors: [{ pointer: '/grants/inline/0/actions', code: 'invalid_value', reason: 'refused', problem: 'action_not_allowed' }] },
      'r',
    );
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(text(root.querySelector('.inline-grant')!)).toContain('This principal cannot hold this action');
  });

  it('R-UI-044 a click that changes the grants or the condition is an edit: the form is unsaved and the refusal of what was changed leaves', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    const editor = fixture.componentInstance;
    const grants = (): string[] => [...root.querySelectorAll('section[aria-labelledby="ci-m-grants"] .field-error')].map((e) => text(e));
    const refuse = async (pointer: string, problem: string): Promise<void> => {
      ci(get).failure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer, code: 'invalid_value', reason: 'refused', problem }] }, 'r');
      await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    };

    // A policy's chip removed: the form knows it changed, and its refusal leaves.
    expect(editor.hasUnsavedChanges()).toBe(false);
    pick(root, 'team-web-publish');
    await settle(fixture);
    await refuse('/grants/policies/0', 'unknown_policy');
    expect(grants()).toEqual(['A policy of the list does not exist.']);
    (picker(root).querySelector('.chip-remove') as HTMLButtonElement).click();
    await settle(fixture);
    expect(editor.hasUnsavedChanges()).toBe(true);
    expect(grants()).toEqual([]);
    expect(root.querySelector('quader-error-summary .summary')).toBeNull();
    expect((buttonByText(root, 'Save mapping') as HTMLButtonElement).disabled).toBe(false);

    // The grants refused as a whole: adding an inline grant settles it.
    await refuse('/grants', 'empty_grant');
    expect(grants()).toEqual(['The mapping grants nothing. Add a policy, a group or an inline grant.']);
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    expect(grants()).toEqual([]);

    // A refused inline grant removed: its refusal goes with it and does not move to the grant that takes its place.
    await refuse('/grants/inline/0/actions', 'action_not_allowed');
    expect(grants()).toEqual(['This principal cannot hold this action.']);
    buttonByText(root, 'Remove grant').click();
    await settle(fixture);
    expect(grants()).toEqual([]);

    // A condition refused as a whole: the button that adds what it lacks corrects it.
    await refuse('/match', 'unprotected_write');
    const condition = (): Element | null => root.querySelector('section[aria-labelledby="ci-m-condition"] .field-error');
    expect(condition()).not.toBeNull();
    buttonByText(root, 'Add condition').click();
    await settle(fixture);
    expect(condition()).toBeNull();
  });

  it('R-CI-013 R-AUTHZ-005 a path pattern refused for a repository whose packages have no path says why at its field', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, false);
    ci(get).failure = new ApiError(
      422,
      {
        code: 'invalid_pattern',
        errors: [
          { pointer: '/grants/inline/0/paths/exclude/0', code: 'invalid_value', reason: 'pattern', detail: 'The path pattern "pool/**" cannot narrow web/apt.', repository: 'web/apt' },
        ],
      },
      'r',
    );
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    type(root.querySelector('select[name="kind-0"]') as HTMLSelectElement, 'paths');
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const grant = root.querySelector('.inline-grant')!;
    const exclude = [...grant.querySelectorAll('quader-text-field')].find((f) => text(f).startsWith('Exclude'))!;
    expect(text(exclude.querySelector('.field-error')!)).toBe(
      'A path pattern cannot narrow web/apt: its packages have no path of their own. Narrow it by package names instead, or leave the paths empty.',
    );
    // The row repeats no problem a field already shows.
    expect(grant.querySelectorAll('.field-error')).toHaveLength(1);
  });

  it('R-CI-010 an invalid condition reports its leaf where the server points', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, false);
    ci(get).failure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/match/all/0', code: 'invalid_value', reason: 'refused', problem: 'condition_invalid' }] }, 'r');
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const leaf = root.querySelector('[data-pointer="/match/all/0"]')!;
    expect(text(leaf)).toContain('The condition is not valid');
  });

  it('R-UI-041 the summary of a refused save names each problem by its field or section, never by its pointer', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, false);
    ci(get).failure = new ApiError(
      422,
      { code: 'validation_failed', errors: [{ pointer: '/priority', code: 'invalid_value', reason: 'refused', problem: 'priority_taken' }, { pointer: '/match/all/0', code: 'invalid_value', reason: 'refused', problem: 'condition_invalid' }] },
      'r',
    );
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const summary = text(root.querySelector('quader-error-summary')!);
    expect(summary).toContain('Priority: ');
    expect(summary).toContain('Condition');
    expect(summary).not.toContain('/match');
  });

  it('R-UI-035 the builder offers all, any and not, the operators and ignore case, and the JSON view shows and takes the same condition', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    buttonByText(root, 'Add negation').click();
    await settle(fixture);
    buttonByText(root, 'Add group').click();
    await settle(fixture);
    expect(root.querySelectorAll('quader-ci-condition-node .group')).toHaveLength(3);
    const operators = [...root.querySelectorAll('quader-ci-condition-node select')]
      .filter((s) => [...(s as HTMLSelectElement).options].some((o) => o.value === 'regex'))
      .map((s) => [...(s as HTMLSelectElement).options].map((o) => o.value));
    expect(operators[0]).toEqual(['equals', 'in', 'glob', 'regex', 'present']);
    buttonByText(root, 'JSON').click();
    await settle(fixture);
    const json = root.querySelector<HTMLTextAreaElement>('#ci-m-json')!;
    expect(JSON.parse(json.value)).toEqual({
      all: [{ claim: 'project_id', in: [] }, { not: { claim: '', equals: '' } }, { all: [{ claim: '', equals: '' }] }],
    });
    type(json, JSON.stringify({ all: [{ claim: 'project_id', equals: '4242', ignoreCase: true }] }));
    await settle(fixture);
    expect(text(root)).toContain('Reads as: project_id = 4242 (ignoring case)');
    expect(text(root)).toContain('"Ignore case" is set on project_id: a pin is compared exactly, so this condition does not count as a pin.');
    buttonByText(root, 'Builder').click();
    await settle(fixture);
    expect((root.querySelector('quader-ci-condition-node input[list="ci-claims"]') as HTMLInputElement).value).toBe('project_id');
    expect(root.querySelector<HTMLInputElement>('.fold input')!.checked).toBe(true);
  });

  it('R-UI-035 JSON that is not an object is flagged and blocks the save until it is valid', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com' } });
    await fillMinimalNewMapping(root, fixture, false);
    buttonByText(root, 'JSON').click();
    await settle(fixture);
    type(root.querySelector('#ci-m-json') as HTMLTextAreaElement, '[1, 2');
    await settle(fixture);
    expect(text(root)).toContain('This is not a JSON object');
    expect((buttonByText(root, 'Create mapping') as HTMLButtonElement).disabled).toBe(true);
    expect((buttonByText(root, 'Builder') as HTMLButtonElement).getAttribute('aria-pressed')).toBe('false');
    expect(ci(get).calls).toEqual([]);
  });

  it('R-UI-035 a caller with ci:read only sees the mapping and cannot change it, and is told which permission is missing', async () => {
    const { root } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' }, capabilities: ['ci:read'] });
    expect(text(root)).toContain('Read only: changing this needs the permission ci:write');
    expect(root.querySelector('button[type="submit"]')).toBeNull();
    expect(root.querySelector('fieldset.plain')!.hasAttribute('disabled')).toBe(true);
    expect(root.querySelector('quader-ci-condition-node button')).toBeNull();
  });

  it('R-UI-035 "Test with claims" opens the tester for the stored mapping, and says so when the form has unsaved changes', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    const link = buttonByText(root, 'Test with claims') as HTMLAnchorElement;
    expect(link.getAttribute('href')).toBe('/admin/ci/gitlab-com/test?mapping=team-a-release');
    expect(text(root)).not.toContain('Save your changes first');
    typeInto(root, 'Description', 'edited');
    await settle(fixture);
    expect(text(root)).toContain('Save your changes first to test them');
  });

  it('R-UI-035 "CI snippet" shows the snippet text of the chosen client with a copy button', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    ci(get).snippets.set('gitlab-com/team-a-release/npm', 'id_tokens:\n  QUADER_ID_TOKEN:\n    aud: https://quader.example.com\nnpm-line');
    ci(get).snippets.set('gitlab-com/team-a-release/nuget', 'id_tokens:\n  QUADER_ID_TOKEN:\nnuget-line');
    await answerOf(fixture, () => buttonByText(root, 'CI snippet').click());
    expect(root.querySelector('pre.snippet')!.textContent).toContain('npm-line');
    expect(root.querySelector('quader-copy-button button')!.getAttribute('aria-label')).toBe('Copy the snippet');
    const writeText = vi.fn().mockResolvedValue(undefined);
    Object.defineProperty(navigator, 'clipboard', { value: { writeText }, configurable: true });
    (root.querySelector('quader-copy-button button') as HTMLButtonElement).click();
    await settle(fixture);
    expect(writeText).toHaveBeenCalledWith(expect.stringContaining('npm-line'));
    await answerOf(fixture, () => type([...root.querySelectorAll('quader-select-field')].find((f) => text(f).includes('Package client'))!.querySelector('select') as HTMLSelectElement, 'nuget'));
    expect(root.querySelector('pre.snippet')!.textContent).toContain('nuget-line');
    await expectAccessible(root);
  });

  it('R-EP-005 R-UI-035 where no host takes the job, one sentence stands in the snippet\'s place', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    vi.spyOn(ci(get), 'snippet').mockRejectedValue(new ApiError(409, { code: 'ci_host_unknown', detail: '' }, null));
    await answerOf(fixture, () => buttonByText(root, 'CI snippet').click());
    const card = root.querySelector('#ci-m-snippet')!;
    expect(card.querySelector('pre.snippet')).toBeNull();
    expect(text(card.querySelector('[data-testid="snippet-nowhere"]')!)).toBe(
      "No host that takes a CI job's token and serves what this job needs can be named here. Ask an administrator which host CI jobs use.",
    );
    expect(card.querySelector('quader-error-notice')).toBeNull();
    await expectAccessible(root);
  });

  it.each([
    ['a text', (): Promise<string> => Promise.resolve('npm-line')],
    ['a failure', (): Promise<string> => Promise.reject(new Error('late'))],
  ])('R-UI-035 "CI snippet" keeps the chosen client when the answer for the client before arrives last: %s', async (_, late) => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    let answer!: () => void;
    const held = new Promise<void>((resolve) => (answer = resolve)).then(late);
    vi.spyOn(ci(get), 'snippet').mockImplementation((_issuer, _mapping, format) => (format === 'npm' ? held : Promise.resolve('terraform-line')));
    buttonByText(root, 'CI snippet').click();
    await settle(fixture);
    type(root.querySelector('#ci-m-snippet select') as HTMLSelectElement, 'terraform');
    await settle(fixture);
    expect(root.querySelector('pre.snippet')!.textContent).toBe('terraform-line');
    answer();
    await settle(fixture);
    expect(root.querySelector('pre.snippet')?.textContent).toBe('terraform-line');
    expect(root.querySelector('#ci-m-snippet quader-error-notice')).toBeNull();
  });

  it('R-UI-217 "CI snippet" shows the spinner while the snippet of a newly chosen client loads, never the text or the copy button of the client before', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    const answers: Partial<Record<string, () => void>> = {};
    vi.spyOn(ci(get), 'snippet').mockImplementation(
      (_issuer, _mapping, format) => new Promise((resolve) => (answers[format] = () => resolve(`${format}-line`))),
    );
    const card = (): HTMLElement => root.querySelector('#ci-m-snippet') as HTMLElement;
    const loading = (): string[] => [...card().querySelectorAll('quader-loading')].map((l) => text(l));
    buttonByText(root, 'CI snippet').click();
    await settle(fixture);
    expect(loading()).toEqual(['Loading the CI snippet.']);
    answers['npm']!();
    await settle(fixture);
    expect(loading()).toEqual([]);
    expect(card().querySelector('pre.snippet')!.textContent).toBe('npm-line');
    type(card().querySelector('select') as HTMLSelectElement, 'terraform');
    await settle(fixture);
    expect(loading()).toEqual(['Loading the CI snippet.']);
    expect(card().querySelector('pre.snippet, quader-copy-button')).toBeNull();
    answers['terraform']!();
    await settle(fixture);
    expect(loading()).toEqual([]);
    expect(card().querySelector('pre.snippet')!.textContent).toBe('terraform-line');
  });

  it('R-UI-035 a stale replace opens the conflict dialog instead of overwriting', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    ci(get).mappings = ci(get).mappings.map((m) => ({ ...m, version: 2 }));
    typeInto(root, 'Description', 'mine');
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    expect(document.querySelector('quader-conflict-dialog')).toBeTruthy();
  });

  it('R-CI-002 R-UI-042 "Overwrite" keeps the narrowing another administrator made in between and replaces only what the user changed', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    // Another administrator removes the write action `deploy` and moves the priority after the form was opened.
    ci(get).mappings = ci(get).mappings.map((m) => ({
      ...m,
      version: 2,
      priority: 150,
      grants: { ...m.grants, inline: [{ ...m.grants.inline![0]!, actions: ['read' as const] }] },
    }));
    typeInto(root, 'Description', 'mine');
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    expect(document.querySelector('quader-conflict-dialog')).toBeTruthy();
    await answerOf(fixture, () => (buttonByText(document.body, 'Overwrite') as HTMLButtonElement).click());
    const stored = ci(get).mappings[0]!;
    expect(stored.description).toBe('mine');
    expect(stored.grants.inline![0]!.actions).toEqual(['read']);
    expect(stored.priority).toBe(150);
    expect(ci(get).ifMatch).toEqual(['"1"', '"2"']);
  });
});

describe('The mapping editor keeps a draft across a re-authentication (R-UI-042)', () => {
  const reauth = (): ApiError => new ApiError(401, { code: 'reauthentication_required' }, 'r');

  it('R-UI-042 a save that needs a recent sign-in keeps the entries, and the editor opened again after it shows them', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    typeInto(root, 'Description', 'drafted');
    await settle(fixture);
    ci(get).failure = reauth();
    await answerOf(fixture, () => buttonByText(root, 'Save mapping').click());
    expect(ci(get).ifMatch).toEqual([]);
    fixture.destroy();
    const again = TestBed.createComponent(MappingEditor);
    again.componentRef.setInput('issuer', 'gitlab-com');
    again.componentRef.setInput('mapping', 'team-a-release');
    await settle(again);
    const root2 = again.nativeElement as HTMLElement;
    expect(root2.querySelector<HTMLInputElement>('input[name="description"]')!.value).toBe('drafted');
    expect(TestBed.inject(Notifier).notices().map((n) => n.text)).toContain('Your entries were restored. Save the mapping again.');
    // The draft is taken once: a third opening shows the stored mapping.
    again.destroy();
    const third = TestBed.createComponent(MappingEditor);
    third.componentRef.setInput('issuer', 'gitlab-com');
    third.componentRef.setInput('mapping', 'team-a-release');
    await settle(third);
    expect((third.nativeElement as HTMLElement).querySelector<HTMLInputElement>('input[name="description"]')!.value).toBe('Protected tags of team-a publish');
  });
});

describe('The mapping editor of a project (R-CI-019)', () => {
  const inputs = { project: 'web', issuer: 'gitlab-com' };

  it('R-CI-009 names the mapping within the project without a prefix, offers the project repositories and policies, and offers no groups', async () => {
    const { root } = await renderScreen(MappingEditor, { inputs, capabilities: [], setup: projectAdmin() });
    expect(root.querySelector<HTMLInputElement>('input[name="name"]')!.value).toBe('');
    expect(text(root)).toContain('Unique within the project web and cannot be changed later.');
    expect(text(root)).toContain('Only the permission policies of this project can be named. Groups are global');
    expect(text(root)).not.toContain('Add a group');
    expect(pickerField(root).disabled).toBe(false);
    expect(suggestions(root)).not.toContain('team-web-publish');
  });

  it('R-UI-035 without an issuer in the address, the issuer select is held while the issuers load and then starts at "Choose an issuer"', async () => {
    let release!: () => void;
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        projectAdmin()(g);
        release = holdCalls(g(CiApi), 'projectIssuers');
      },
    });
    const select = root.querySelector('select[name="issuer"]') as HTMLSelectElement;
    expect(select.disabled).toBe(true);
    expect([...select.options].map((o) => text(o))).toEqual(['Loading issuers…']);
    release();
    await settle(fixture);
    expect(root.querySelector('select[name="issuer"]')).toBe(select);
    expect(select.disabled).toBe(false);
    expect(text(select.options[0]!)).toBe('Choose an issuer');
    expect(select.value).toBe('');
  });

  it('R-UI-035 saves through the project route, never sends groups, and keeps the project repositories as the quick choices', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs, capabilities: [], setup: projectAdmin() });
    ci(get).projectPolicies['web'] = ['web-read'];
    typeInto(root, 'Name', 'web-publish');
    type(valueArea(root), '4242');
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    expect(text(root.querySelector('.quick')!)).toContain('generic-local');
    expect(text(root.querySelector('.quick')!)).toContain('@any');
    type(root.querySelector('textarea[name="include-0"]') as HTMLTextAreaElement, '@web/*');
    vi.spyOn(TestBed.inject(Router), 'navigate').mockResolvedValue(true);
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(ci(get).calls).toEqual(['createMapping web gitlab-com/web-publish']);
    const stored = ci(get).mappings.find((m) => m.name === 'web-publish')!;
    expect(stored.tier).toBe('project:web');
    expect(stored.grants.groups).toBeUndefined();
    expect(stored.grants.inline?.[0]?.repositories).toEqual(['generic-local']);
  });

  it('R-UI-035 the reasons of the project bounds are explained next to the member', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs, capabilities: [], setup: projectAdmin() });
    typeInto(root, 'Name', 'publish');
    type(valueArea(root), '4242');
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    type(root.querySelector('textarea[name="repositories-0"]') as HTMLTextAreaElement, 'npm-internal');
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(text(root.querySelector('.inline-grant')!)).toContain('does not belong to this project');
    ci(get).failure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/grants/policies/0', code: 'invalid_value', reason: 'refused', problem: 'policy_outside_project' }] }, 'r');
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(text(root)).toContain("can carry only the project's own policies");
    ci(get).failure = new ApiError(422, { code: 'validation_failed', errors: [{ pointer: '/grants/groups', code: 'invalid_value', reason: 'refused', problem: 'groups_not_allowed_in_project' }] }, 'r');
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    expect(text(root)).toContain('cannot carry groups');
  });

  it('R-UI-035 a project Owner is offered the CI snippet and reads it through the project route', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, {
      inputs: { project: 'web', issuer: 'gitlab-com', mapping: 'web-x' },
      capabilities: [],
      setup: (g) => {
        projectAdmin()(g);
        ci(g).mappings = [sampleMapping({ name: 'web-x', tier: 'project:web' })];
        ci(g).snippets.set('gitlab-com/web-x/npm', 'project-npm-line');
      },
    });
    await answerOf(fixture, () => buttonByText(root, 'CI snippet').click());
    expect(root.querySelector('pre.snippet')!.textContent).toContain('project-npm-line');
    expect(ci(get).calls).toContain('snippet web gitlab-com/web-x');
  });
});

describe("A Maintainer's editor of the project's mappings (R-CI-019)", () => {
  const inputs = { project: 'web', issuer: 'gitlab-com' };

  it('R-CI-019 offers only the repositories and the actions the Maintainer holds itself, from its own check, and no @any', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs, capabilities: [], setup: projectMaintainer() });
    expect(root.querySelector('[data-testid="ci-own-rights"]')).not.toBeNull();
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    const quick = text(root.querySelector('.quick')!);
    expect(quick).toContain('generic-local');
    expect(quick).not.toContain('releases');
    expect(quick).not.toContain('@any');
    const actions = [...root.querySelectorAll('.actions-set quader-checkbox')].map((c) => text(c));
    expect(actions).toEqual(['read', 'deploy']);
    expect(text(root)).toContain('One key per line of a repository you hold the actions on.');
    // One call of its own check asks every inline action on every repository of the project.
    const asked = (get(SessionApi) as FakeSessionApi).checkCalls.flat();
    expect(asked).toContainEqual({ repository: 'web/releases', action: 'overwrite' });
    expect(asked).toHaveLength(2 * 5);
    await expectAccessible(root);
  });

  it('R-CI-019 an action the stored mapping holds stays offered to the Maintainer, so its save never drops it unseen', async () => {
    const { root } = await renderScreen(MappingEditor, {
      inputs: { ...inputs, mapping: 'web-x' },
      capabilities: [],
      setup: (g) => {
        projectMaintainer()(g);
        ci(g).mappings = [
          sampleMapping({
            name: 'web-x',
            tier: 'project:web',
            project: 'web',
            grants: { inline: [{ repositories: ['generic-local'], packages: { include: ['*'] }, actions: ['read', 'deploy', 'overwrite'] }] },
          }),
        ];
      },
    });
    const actions = [...root.querySelectorAll('.actions-set quader-checkbox')].map((c) => text(c));
    expect(actions).toEqual(['read', 'deploy', 'overwrite']);
    expect(checkbox(root, 'overwrite').checked).toBe(true);
  });

  it('R-CI-019 a Maintainer who holds read on every repository is offered @any', async () => {
    const { root, fixture } = await renderScreen(MappingEditor, {
      inputs,
      capabilities: [],
      setup: projectMaintainer({ 'generic-local': ['read', 'deploy'], releases: ['read'] }),
    });
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    expect(text(root.querySelector('.quick')!)).toContain('@any');
  });

  it('R-CI-019 a 403 outside_own_rights says at each member why it is beyond the Maintainer\'s own rights', async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs, capabilities: [], setup: projectMaintainer() });
    typeInto(root, 'Name', 'web-publish');
    type(valueArea(root), '4242');
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    ci(get).failure = new ApiError(
      403,
      {
        code: 'outside_own_rights',
        errors: [
          { pointer: '/grants/inline/0/repositories/0', code: 'invalid_value', reason: 'refused', problem: 'outside_own_rights', detail: 'a pattern, a class or a template may reach a repository you do not hold deploy on' },
          { pointer: '/grants/inline/0/actions/1', code: 'invalid_value', reason: 'refused', problem: 'outside_own_rights', detail: 'you do not hold "deploy" on releases' },
        ],
      },
      'r',
    );
    await answerOf(fixture, () => buttonByText(root, 'Create mapping').click());
    const grant = text(root.querySelector('.inline-grant')!);
    expect(grant).toContain('A pattern, @any or a template may reach a repository you do not hold these actions on.');
    expect(grant).toContain('You do not hold this action yourself on every repository of the grant.');
    expect(text(root.querySelector('quader-error-summary')!)).toContain('A mapping you write grants only what you hold.');
  });

  it("R-CI-019 an Owner's editor is not bounded: every repository, every action and @any, and no own check", async () => {
    const { root, fixture, get } = await renderScreen(MappingEditor, { inputs, capabilities: [], setup: projectAdmin() });
    expect(root.querySelector('[data-testid="ci-own-rights"]')).toBeNull();
    buttonByText(root, 'Add inline grant').click();
    await settle(fixture);
    expect(text(root.querySelector('.quick')!)).toContain('@any');
    expect(root.querySelectorAll('.actions-set quader-checkbox')).toHaveLength(5);
    expect((get(SessionApi) as FakeSessionApi).checkCalls).toEqual([]);
  });
});

describe('The claim tester (R-UI-036, R-CI-019)', () => {
  const claimsArea = (root: HTMLElement): HTMLTextAreaElement => root.querySelector('#ci-t-claims') as HTMLTextAreaElement;
  const future = Math.floor(Date.now() / 1000) + 3600;

  it('R-UI-036 a pasted ID token becomes its pretty-printed claims at once, the token is discarded and only the claims are sent', async () => {
    const { root, fixture, get } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    const claims = { iss: 'https://gitlab.example.com', namespace_id: '4711', ref_protected: 'true', ref: 'main', exp: future };
    const jwt = token(claims);
    type(claimsArea(root), jwt);
    await settle(fixture);
    // The textarea no longer holds the token: not the signature, not the header.
    expect(claimsArea(root).value).toBe(JSON.stringify(claims, null, 2));
    expect(claimsArea(root).value).not.toContain(SIGNATURE);
    expect(text(root)).toContain('decoded in your browser and discarded');
    expect(text(root)).toContain('Only its claims are used');
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    const sent = ci(get).evaluations;
    expect(sent).toHaveLength(1);
    expect(sent[0]!.project).toBeNull();
    expect(Object.keys(sent[0]!.request).sort()).toEqual(['claims']);
    expect(sent[0]!.request.claims).toEqual(claims);
    const wire = JSON.stringify(sent[0]);
    expect(wire).not.toContain(SIGNATURE);
    expect(wire).not.toContain(jwt);
  });

  it('R-UI-036 a token whose exp lies in the future says it is still a valid credential, one that has expired does not', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    type(claimsArea(root), token({ ref: 'main', exp: future }));
    await settle(fixture);
    expect(text(root.querySelector('#ci-t-token-valid')!)).toContain('still a valid credential');
    type(claimsArea(root), token({ ref: 'main', exp: 1000 }));
    await settle(fixture);
    expect(root.querySelector('#ci-t-token-valid')).toBeNull();
    expect(text(root)).toContain('decoded in your browser');
  });

  it('R-UI-036 typed JSON is kept as typed, and input that is neither JSON nor a token is explained', async () => {
    const { root, fixture, get } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    type(claimsArea(root), '{"ref":"main"}');
    await settle(fixture);
    expect(claimsArea(root).value).toBe('{"ref":"main"}');
    expect(root.querySelector('#ci-t-token-note')).toBeNull();
    type(claimsArea(root), 'hello');
    buttonByText(root, 'Evaluate').click();
    await settle(fixture);
    expect(text(root.querySelector('#ci-t-error')!)).toContain('neither a JSON object nor an ID token');
    type(claimsArea(root), '');
    buttonByText(root, 'Evaluate').click();
    await settle(fixture);
    expect(text(root.querySelector('#ci-t-error')!)).toContain('Enter the claims');
    expect(ci(get).evaluations).toEqual([]);
  });

  it('R-UI-036 the sample can be edited in a form view of the top-level claims, and the JSON stays in step in both directions', async () => {
    const { root, fixture, get } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    type(claimsArea(root), '{"ref":"main","ref_protected":"true","iat":1700000000,"extra":{"a":1}}');
    await settle(fixture);
    buttonByText(root, 'Form').click();
    await settle(fixture);
    expect(root.querySelector('#ci-t-claims')).toBeNull();
    const keys = (): string[] => [...root.querySelectorAll<HTMLInputElement>('input[name^="claim-key-"]')].map((i) => i.value);
    expect(keys()).toEqual(['ref', 'ref_protected', 'iat', 'extra']);
    const valueOf = (key: string): HTMLInputElement =>
      root.querySelectorAll<HTMLInputElement>('input[name^="claim-value-"]')[keys().indexOf(key)]!;
    expect(valueOf('iat').value).toBe('1700000000');
    expect(valueOf('extra').value).toBe('{"a":1}');
    type(valueOf('ref'), 'release');
    type(valueOf('iat'), '1700000500');
    await settle(fixture);
    buttonByText(root, 'Add claim').click();
    await settle(fixture);
    const rows = root.querySelectorAll<HTMLInputElement>('input[name^="claim-key-"]');
    type(rows[rows.length - 1]!, 'environment');
    type(root.querySelectorAll<HTMLInputElement>('input[name^="claim-value-"]')[rows.length - 1]!, 'production');
    await settle(fixture);
    buttonByText(root, 'JSON').click();
    await settle(fixture);
    // A value keeps the type it had: the number stays a number, the object an object, the new claim is text.
    expect(JSON.parse(claimsArea(root).value)).toEqual({
      ref: 'release',
      ref_protected: 'true',
      iat: 1700000500,
      extra: { a: 1 },
      environment: 'production',
    });
    // Evaluating from the form view sends the same claims.
    buttonByText(root, 'Form').click();
    await settle(fixture);
    type(valueOf('ref'), 'v2');
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(ci(get).evaluations.at(-1)!.request.claims['ref']).toBe('v2');
    await expectAccessible(root);
  });

  it('R-UI-036 the form view is not offered over JSON that is not an object, and says what to fix', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    type(claimsArea(root), '{"ref": ');
    buttonByText(root, 'Form').click();
    await settle(fixture);
    expect(claimsArea(root)).toBeTruthy();
    expect(text(root)).toContain('Fix the JSON first');
  });

  it('R-UI-036 "Insert sample claims" fills a realistic payload with the issuer and audience of the issuer', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    buttonByText(root, 'Insert sample claims').click();
    await settle(fixture);
    const claims = JSON.parse(claimsArea(root).value) as Record<string, unknown>;
    expect(claims['iss']).toBe('https://gitlab.example.com');
    expect(claims['aud']).toBe('https://quader.example.com');
    expect(claims['sub']).toBe('project_path:team-a/app:ref_type:branch:ref:main');
    for (const k of ['namespace_id', 'namespace_path', 'project_id', 'project_path', 'ref', 'ref_type', 'ref_protected', 'pipeline_source', 'environment', 'user_login', 'job_id', 'iat', 'nbf', 'exp']) {
      expect(claims, k).toHaveProperty(k);
    }
  });

  it('R-UI-036 Evaluate shows the matched mapping, each condition with expected and actual value and a mark of icon and text, and the resolved grants', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, {
      inputs: { issuer: 'gitlab-com' },
      setup: (g) => {
        ci(g).mappings = [
          sampleMapping({
            grants: { inline: [{ repositories: ['npm-internal'], packages: { include: ['@{{ namespace_path | slug }}/*'] }, actions: ['read', 'deploy'], ownership: 'bind_project' }] },
          }),
        ];
      },
    });
    buttonByText(root, 'Insert sample claims').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    const result = text(root.querySelector('#ci-t-result')!.parentElement!);
    expect(result).toContain('Matched: team-a-release');
    expect(result).toContain('namespace_id in');
    expect(result).toContain('Passed');
    // Templates are resolved with the claims.
    expect(result).toContain('read, deploy: npm-internal · @team-a/*');
    expect(result).toContain('qdr_cit_');
    expect(result).toContain('15 minutes');
    expect(root.querySelector('table.data caption')!.textContent).toContain('team-a-release');
    await expectAccessible(root);
  });

  it('R-UI-036 changing ref_protected to false switches the result to no match and marks that condition', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    buttonByText(root, 'Insert sample claims').click();
    await settle(fixture);
    const claims = JSON.parse(claimsArea(root).value) as Record<string, unknown>;
    type(claimsArea(root), JSON.stringify({ ...claims, ref_protected: 'false' }, null, 2));
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(text(root)).toContain('No mapping matches; the exchange would fail.');
    expect(text(root.querySelector('[data-testid="ci-test-failure"]')!)).toBe('No mapping of the issuer matches these claims.');
    expect(text(root.querySelector('[data-testid="technical-details"]')!)).toContain('no_matching_mapping');
    const failed = root.querySelector('tr.failed')!;
    expect(text(failed)).toContain('ref_protected');
    expect(text(failed)).toContain('true');
    expect(text(failed)).toContain('false');
    // The mark is an icon and text, not colour alone.
    expect(text(failed)).toContain('Failed');
    expect(failed.querySelector('.material-icons')!.textContent).toBe('cancel');
    expect(text(root)).toContain('Did not match');
    await expectAccessible(root);
  });

  it('R-CI-019 R-UI-214 the dry run\'s warnings are said in the screen\'s words under a heading of the dry run, never "Saved"', async () => {
    const { root, fixture, get } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    const evaluate = ci(get).evaluate.bind(ci(get));
    ci(get).evaluate = async (...args) => ({
      ...(await evaluate(...args)),
      warnings: [{ code: 'scope_policy_grants_not_checked', pointer: '/scope', names: ['delete:it/npm-internal'], detail: 'the API sentence' }],
    });
    buttonByText(root, 'Insert sample claims').click();
    await settle(fixture);
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    const warnings = text(root.querySelector('quader-ci-warnings')!);
    expect(warnings).toContain('Warnings of the dry run');
    expect(warnings).not.toContain('Saved');
    expect(warnings).toContain('The scope asks for delete:it/npm-internal, which only a listed policy or group can give');
    expect(warnings).not.toContain('the API sentence');
  });

  it('R-UI-036 an absent claim is shown as absent', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    type(claimsArea(root), '{"iss":"x"}');
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(text(root.querySelector('tr.failed')!)).toContain('(absent)');
  });

  it('R-UI-036 the claims are never put into browser storage and are gone when the route is left', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com' } });
    const secretClaim = 'sentinel-project-path-1f3a9';
    type(claimsArea(root), JSON.stringify({ project_path: secretClaim }));
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(storedText()).not.toContain(secretClaim);
    expect(document.cookie).not.toContain(secretClaim);
    fixture.destroy();
    expect(storedText()).not.toContain(secretClaim);
    expect(fixture.nativeElement.textContent).not.toContain(secretClaim);
  });

  it('R-UI-036 opened from a mapping the claims start out matching it and its candidate is marked', async () => {
    const { root, fixture } = await renderScreen(ClaimTester, { inputs: { issuer: 'gitlab-com', mapping: 'team-a-release' } });
    expect((JSON.parse(claimsArea(root).value) as Record<string, string>)['namespace_id']).toBe('4711');
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(text(root)).toContain('The mapping you came from');
    expect(text(root)).toContain('Matched: team-a-release');
  });

  it('R-UI-036 a project\'s tester holds the issuer select while the issuers load, then asks for a choice', async () => {
    let release!: () => void;
    const { root, fixture } = await renderScreen(ClaimTester, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        projectAdmin()(g);
        release = holdCalls(g(CiApi), 'projectIssuers');
      },
    });
    const select = root.querySelector('quader-select-field select') as HTMLSelectElement;
    expect(select.disabled).toBe(true);
    expect([...select.options].map((o) => text(o))).toEqual(['Loading issuers…']);
    release();
    await settle(fixture);
    expect(root.querySelector('quader-select-field select')).toBe(select);
    expect(select.disabled).toBe(false);
    expect(text(select.options[0]!)).toBe('Choose an issuer');
    expect(select.value).toBe('');
  });

  it('R-UI-036 a project\'s tester asks for an issuer and evaluates over the project tier only', async () => {
    const { root, fixture, get } = await renderScreen(ClaimTester, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        projectAdmin()(g);
        ci(g).mappings = [sampleMapping({ name: 'web-x', tier: 'project:web' }), sampleMapping({ name: 'system-only', tier: 'system', priority: 5 })];
      },
    });
    type(root.querySelector('quader-select-field select') as HTMLSelectElement, 'gitlab-com');
    await settle(fixture);
    type(claimsArea(root), JSON.stringify({ namespace_id: '4711', ref_protected: 'true' }));
    await answerOf(fixture, () => buttonByText(root, 'Evaluate').click());
    expect(ci(get).evaluations[0]!.project).toBe('web');
    const names = [...root.querySelectorAll('.candidate-head strong')].map((n) => text(n));
    expect(names).toEqual(['web-x']);
  });

});

describe('The CI identity of a project (R-UI-035)', () => {
  it('R-UI-035 shows the issuers read-only, the project mappings with the project editor, the dry run and the project issuances', async () => {
    const { root, fixture } = await renderScreen(ProjectCi, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        projectAdmin()(g);
        ci(g).mappings = [sampleMapping({ name: 'web-x', tier: 'project:web' }), sampleMapping({ name: 'system-only', tier: 'system', priority: 5 })];
        ci(g).issuances = [sampleIssuance({ mappingNames: ['web-x'] }), sampleIssuance({ tokenId: '55555555-5555-4555-8555-555555555555', mappingNames: ['system-only'] })];
      },
    });
    await settle(fixture);
    const sections = [...root.querySelectorAll('section.card')];
    expect(sections).toHaveLength(4);
    // The issuers are a read-only choice: no create, no edit.
    expect(text(sections[0]!)).toContain('gitlab-com');
    expect(text(sections[0]!)).toContain('https://gitlab.example.com');
    expect(sections[0]!.querySelector('a, button:not(.help-sign)')).toBeNull();
    // Only the project's mappings, with the project's routes.
    expect(text(sections[1]!)).toContain('web-x');
    expect(text(sections[1]!)).not.toContain('system-only');
    expect(sections[1]!.querySelector('a[href="/projects/web/ci/mappings/web-x?issuer=gitlab-com"]')).toBeTruthy();
    expect(sections[1]!.querySelector('a[href="/projects/web/ci/mappings/new"]')).toBeTruthy();
    // The pipelines that administer the project stand between the mappings and the tokens (R-CI-041).
    expect(sections[2]!.querySelector('quader-ci-project-provisioning')).not.toBeNull();
    // Only the tokens of the project's mappings, and no bulk revoke.
    expect([...sections[3]!.querySelectorAll('tbody tr')]).toHaveLength(1);
    expect(sections[3]!.textContent).not.toContain('Revoke matching tokens');
    // "Test with claims" stands once, beside the mappings it tests.
    expect(root.querySelectorAll('a[href="/projects/web/ci/test"]').length).toBe(1);
    expect(root.querySelector('a[href="/projects/web/ci/test"]')!.closest('quader-ci-mapping-list')).toBeTruthy();
    await expectAccessible(root);
  });

  it('R-CI-019 a Maintainer of the project writes its mappings, and the list names who created each one', async () => {
    const { root, fixture } = await renderScreen(ProjectCi, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        projectMaintainer()(g);
        ci(g).mappings = [
          sampleMapping({ name: 'web-x', tier: 'project:web', project: 'web', createdBy: 'user:carol' }),
          sampleMapping({ name: 'web-y', tier: 'project:web', project: 'web', priority: 200, createdBy: 'user:alice' }),
          sampleMapping({ name: 'web-z', tier: 'project:web', project: 'web', priority: 300, createdBy: 'break_glass:admin' }),
        ];
        (g(ProjectsApi) as FakeProjectsApi).memberLists['web'] = [
          { project: 'web', principal: 'user:carol', kind: 'user', name: 'carol', id: '00000000-0000-4000-8000-00000000c4a0', displayName: 'Carol Meyer', avatarUrl: null, role: 'maintainer' },
        ];
      },
    });
    await settle(fixture);
    const list = root.querySelector('quader-ci-mapping-list')!;
    expect(list.querySelector('a[href="/projects/web/ci/mappings/new"]')).toBeTruthy();
    const names = [...list.querySelectorAll('tbody tr th')].map((th) => text(th));
    // A person as everywhere: its display name from the project's members and its username, never `user:…`.
    expect(names[0]).toContain('Created by');
    expect(names[0]).toContain('Carol Meyer');
    expect(names[0]).toContain('@carol');
    expect(names[0]).not.toContain('user:');
    expect(list.querySelector('tbody tr th quader-principal-line quader-avatar')).not.toBeNull();
    expect(names[1]).toContain('@alice');
    expect(names[2]).toContain('Local administrator');
    expect(names[2]).not.toContain('break_glass');
    await expectAccessible(root);
  });

  it('R-CI-035 with no CI system available to projects the screen says so, "New mapping" is unavailable and a kept mapping reads suspended', async () => {
    const { root, fixture } = await renderScreen(ProjectCi, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => {
        projectAdmin()(g);
        ci(g).issuers = ci(g).issuers.map((i) => ({ ...i, availableToProjects: false }));
        ci(g).mappings = [sampleMapping({ name: 'web-x', tier: 'project:web', project: 'web', suspended: true })];
      },
    });
    await settle(fixture);
    const sections = [...root.querySelectorAll('section.card')];
    expect(text(sections[0]!)).toContain('No CI system is available to projects yet. Ask an administrator of Quader.');
    expect(sections[1]!.querySelector('a[href="/projects/web/ci/mappings/new"]')).toBeNull();
    const add = buttonByText(sections[1]!, 'New mapping') as HTMLButtonElement;
    expect(add.disabled).toBe(true);
    expect(document.getElementById(add.getAttribute('aria-describedby')!)!.textContent).toContain(
      'A mapping needs a CI system that is available to projects.',
    );
    expect(text(sections[1]!.querySelector('tbody tr th')!)).toContain('Suspended');
    await expectAccessible(root);
  });

  it('R-AUTHZ-026 an external Owner reads, tests and deletes the mappings, writes none, and reads why in the list and the editor', async () => {
    const external = (g: Get): void => {
      projectAdmin()(g);
      const session = g(SessionApi) as FakeSessionApi;
      session.meResult = { ...(session.meResult as object), capabilities: [], internal: false };
      ci(g).mappings = [sampleMapping({ name: 'web-x', tier: 'project:web', project: 'web' })];
    };
    const { root, fixture } = await renderScreen(ProjectCi, { inputs: { project: 'web' }, capabilities: [], setup: external });
    await settle(fixture);
    const list = root.querySelector('quader-ci-mapping-list') as HTMLElement;
    const add = buttonByText(list, 'New mapping') as HTMLButtonElement;
    expect(add.disabled).toBe(true);
    expect(document.getElementById(add.getAttribute('aria-describedby')!)!.textContent).toContain('As an external user you write no CI mappings');
    await expectAccessible(root);

    const editor = await renderScreen(MappingEditor, { inputs: { project: 'web', issuer: 'gitlab-com', mapping: 'web-x' }, capabilities: [], setup: external });
    await settle(editor.fixture);
    expect(text(editor.root)).toContain('As an external user you write no CI mappings');
    expect(editor.root.querySelector<HTMLFieldSetElement>('fieldset.plain')!.disabled).toBe(true);
    expect(text(editor.root)).not.toContain('Save mapping');
    expect(text(editor.root)).toContain('Test with claims');
  });
});

describe('The project sidebar links to the CI identity (R-UI-035, R-UI-002)', () => {
  const offered = (get: Get): boolean =>
    projectEntries('web', get(SessionStore))
      .flatMap((e) => (e.kind === 'group' ? e.items : [e]))
      .some((i) => i.route === '/projects/web/ci');

  it('R-UI-035 an Owner and a Maintainer of the project and a holder of ci:read are offered it, others are not', async () => {
    const admin = await renderScreen(ProjectCi, { inputs: { project: 'web' }, capabilities: [], setup: projectAdmin() });
    expect(offered(admin.get)).toBe(true);
    const maintainer = await renderScreen(ProjectCi, { inputs: { project: 'web' }, capabilities: [], setup: projectMaintainer() });
    expect(offered(maintainer.get)).toBe(true);
    const developer = await renderScreen(ProjectCi, {
      inputs: { project: 'web' },
      capabilities: [],
      setup: (g) => ((g(SessionApi) as FakeSessionApi).meResult = { roles: [], capabilities: [], projects: [{ key: 'web', role: 'developer' }] }),
    });
    expect(offered(developer.get)).toBe(false);
    const auditor = await renderScreen(ProjectCi, { inputs: { project: 'web' }, capabilities: ['projects:read', 'ci:read'] });
    expect(offered(auditor.get)).toBe(true);
    const other = await renderScreen(ProjectCi, { inputs: { project: 'web' }, capabilities: ['projects:read'] });
    expect(offered(other.get)).toBe(false);
  });
});

describe('The claim tester leads into Explain access (R-UI-036, R-UI-028)', () => {
  const claims = { namespace_id: '4711', ref_protected: true, ref: 'main' };

  it('R-UI-036 a matched mapping offers Explain access with the mapping as principal and a repository of its grants, to a reader who may explain only', async () => {
    const evaluated = async (capabilities?: readonly string[]) => {
      const r = await renderScreen(ClaimTester, {
        inputs: { issuer: 'gitlab-com' },
        capabilities,
        setup: (get) => {
          const fake = ci(get);
          const m = sampleMapping();
          fake.mappings = [{ ...m, grants: { ...m.grants, inline: [{ ...m.grants.inline![0]!, repositories: ['web/npm-*', 'web/npm-internal'] }] } }];
        },
      });
      type(r.root.querySelector('#ci-t-claims') as HTMLTextAreaElement, JSON.stringify(claims));
      await answerOf(r.fixture, () => buttonByText(r.root, 'Evaluate').click());
      return r;
    };
    const admin = await evaluated();
    const link = admin.root.querySelector<HTMLAnchorElement>('[data-testid="ci-test-explain"]')!;
    expect(Object.fromEntries(new URL(link.href).searchParams)).toEqual({
      principal: 'ci:gitlab-com/team-a-release',
      repository: 'web/npm-internal',
      action: 'read',
    });
    await expectAccessible(admin.root);
    // A holder of ci:read alone may not name a principal in the explainer (Q-AUTHZ-401).
    const operator = await evaluated(['ci:read', 'ci:write']);
    expect(operator.root.querySelector('.candidate')).not.toBeNull();
    expect(operator.root.querySelector('[data-testid="ci-test-explain"]')).toBeNull();
  });

  it('R-UI-036 the reference names the tier of the mapping, and a project tier names its bare key with the project', () => {
    expect(mappingRef('gitlab-com', { tier: 'system', mapping: 'release' })).toBe('ci:gitlab-com/release');
    expect(mappingRef('gitlab-com', { tier: 'project:web', mapping: 'tags' })).toBe('ci:gitlab-com/web/tags');
    expect(mappingRef('gitlab-com', { tier: 'delegation:d-1', mapping: 'tags' })).toBe('ci:gitlab-com/delegation:d-1/tags');
    const grants = (repositories: string[]) => ({ grants: { inline: [{ repositories, packages: { include: ['*'] }, actions: ['read' as const] }] } });
    expect(explainRepositoryOf(grants(['@any-local:npm', 'npm-internal']), 'project:web')).toBe('web/npm-internal');
    expect(explainRepositoryOf(grants(['npm-internal']), 'system')).toBeNull();
    expect(explainRepositoryOf(grants(['*/npm-remote']), 'system')).toBeNull();
    expect(explainRepositoryOf({}, 'system')).toBeNull();
  });
});
