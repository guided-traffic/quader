import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { DIALOG_DATA, DialogRef } from './ui/dialog';
import { AgentForms, AgentMarks, isSecretMember, lacks, openWhen, rowConfirmation } from './agent-fill';
import { ConfirmData, ConfirmDialog } from './confirm-dialog';
import { UNITS, agentFill, converted, fillDocument, fillFields, flag, guarded, joinOutcomes, lineList, oneOf, principals, refusedField, text, texts, unless, whole } from './agent-fill-map';

/** A form of the API's createProject, held as the forms of the registry hold theirs: a signal per field. */
@Component({ selector: 'quader-test-form', template: '' })
class MappedForm {
  readonly key = signal('');
  readonly displayName = signal('');
  readonly visibility = signal<'private' | 'internal' | 'public'>('private');
  readonly owners = signal<readonly string[]>([]);
  readonly opened = signal(false);
  readonly marks = agentFill('createProject', {
    visibility: oneOf(this.visibility, ['private', 'internal', 'public'] as const),
    key: text(this.key, { max: 32 }),
    displayName: this.displayName,
    owners: this.owners,
    description: text(signal(''), { open: () => this.opened.set(true) }),
  });
}

/** A form of an operation without a body: its input is the query. */
@Component({ selector: 'quader-test-query', template: '' })
class QueryForm {
  readonly path = signal('');
  readonly days = signal('30');
  readonly marks = agentFill('createFileLink', { path: this.path }, { values: () => ({ path: this.path().trim() }) });
  readonly days2 = whole(this.days, 1, 365);
}

/** The fields the map treats specially: a nested member, a field a choice turns off, a choice with a none, principals, a form of two operations. */
@Component({ selector: 'quader-test-special', template: '' })
class SpecialForm {
  readonly onlyNuget = signal(true);
  readonly reasons = signal<readonly string[]>([]);
  readonly alternate = signal('');
  readonly scheme = signal('');
  readonly owner = signal<readonly string[]>([]);
  readonly mode = signal('once');
  readonly locked = signal<string | null>(null);
  readonly deprecation = agentFill('setPackageDeprecation', {
    reasons: unless(() => (this.onlyNuget() ? null : 'Only a NuGet package names reasons.'), texts(this.reasons, { choices: ['Legacy', 'Other'] })),
    'alternatePackage.name': this.alternate,
  });
  readonly preferences = agentFill('updatePreferences', { scheme: oneOf(this.scheme, ['light', 'dark'], { none: '' }) });
  readonly owners = agentFill('addPackageOwner', { owner: principals(this.owner, ['user', 'service_account'], { single: true }) }, { closed: () => this.locked() });
  readonly download = agentFill(['startRemoteDownload', 'createRemoteDownloadSync'], {}, { chosen: (form) => this.mode.set(form) });
}

/** A form known only once an input is set (create or replace), with a secret of the API document, a guarded field and a read first. */
@Component({ selector: 'quader-test-late', template: '' })
class LateForm {
  readonly isNew = signal<boolean | null>(null);
  readonly description = signal('');
  readonly password = signal('');
  readonly saving = signal<string | null>(null);
  readonly read = signal(false);
  readonly lines = signal('');
  readonly marks = agentFill(
    () => (this.isNew() === null ? null : this.isNew() ? 'createProjectRepository' : 'updateRepository'),
    { description: guarded(text(this.description), () => this.saving()), 'remote.password': this.password },
    { ready: async () => this.read.set(true) },
  );
  readonly hosts = lineList(
    () => this.lines(),
    (t) => this.lines.set(t),
    (t) => t.split('\n').map((l) => l.trim()).filter((l) => l !== ''),
  );
}

describe('A form takes the assistant\'s fill from a map of its signals (R-AGENT-011, R-AGENT-014)', () => {
  it('R-AGENT-011 a nested member, a field turned off, a choice of none, a principal, a closed form and the operation a fill chooses', () => {
    const fixture = TestBed.createComponent(SpecialForm);
    const form = fixture.componentInstance;
    const forms = TestBed.inject(AgentForms);
    const deprecation = forms.target('setPackageDeprecation')!;
    expect(deprecation.fill({ reasons: ['Legacy'], alternatePackage: { name: 'left-pad', range: '*' } })).toEqual({
      set: ['reasons', 'alternatePackage.name'],
      refused: [{ member: 'alternatePackage.range', reason: 'The form has no field for alternatePackage.range.' }],
    });
    expect(form.alternate()).toBe('left-pad');
    form.onlyNuget.set(false);
    expect(deprecation.fill({ reasons: ['Other'] }).refused).toEqual([{ member: 'reasons', reason: 'Only a NuGet package names reasons.' }]);

    expect(forms.target('updatePreferences')!.fill({ scheme: null }).set).toEqual(['scheme']);
    expect(form.scheme()).toBe('');
    expect(forms.target('updatePreferences')!.values()).toEqual({ scheme: null });

    const owners = forms.target('addPackageOwner')!;
    expect(owners.fill({ owner: 'sa:ci-bot' }).set).toEqual(['owner']);
    expect(form.owner()).toEqual(['sa:ci-bot']);
    expect(owners.fill({ owner: 'group:web' }).refused[0]?.reason).toBe('owner takes one reference, user:<name> or sa:<name>.');
    form.locked.set('Only a manager adds an owner.');
    expect(owners.fill({ owner: 'user:alice' }).refused).toEqual([{ member: 'owner', reason: 'Only a manager adds an owner.' }]);

    forms.target('createRemoteDownloadSync')!.fill({});
    expect(form.mode()).toBe('createRemoteDownloadSync');
    forms.target('startRemoteDownload')!.fill({});
    expect(form.mode()).toBe('startRemoteDownload');
  });

  it('R-AGENT-014 sets the members in the map\'s order, marks them, refuses a misfit and an unknown member with reasons', () => {
    const fixture = TestBed.createComponent(MappedForm);
    const form = fixture.componentInstance;
    const target = TestBed.inject(AgentForms).target('createProject')!;
    const outcome = target.fill({
      key: 'web',
      displayName: 42,
      owners: ['user:alice'],
      description: 'The web team',
      visibility: 'internal',
      color: 'blue',
      upstreamPassword: 'never',
    });
    fixture.detectChanges();
    expect(outcome.set).toEqual(['visibility', 'key', 'owners', 'description']);
    expect(outcome.refused).toEqual([
      { member: 'displayName', reason: 'displayName takes a text.' },
      { member: 'color', reason: 'The form has no field for color.' },
      // Named like a secret, but the API document marks no such member: the form has no field for it, nothing more.
      { member: 'upstreamPassword', reason: 'The form has no field for upstreamPassword.' },
    ]);
    expect(form.key()).toBe('web');
    expect(form.opened()).toBe(true);
    expect([...form.marks.marked()]).toEqual(['visibility', 'key', 'owners', 'description']);
    expect(target.values()).toEqual({ visibility: 'internal', key: 'web', displayName: '', owners: ['user:alice'], description: 'The web team' });

    form.key.set('www');
    fixture.detectChanges();
    expect(form.marks.has('key')).toBe(false);
    expect(form.marks.has('owners')).toBe(true);
    expect(target.fill({ key: 'a'.repeat(33), visibility: 'everyone' }).refused.map((r) => r.reason)).toEqual([
      'visibility takes one of private, internal, public.',
      'key takes a text of at most 32 characters.',
    ]);
  });

  it('R-AGENT-011 a form without a body maps its query; its values are the form\'s own; a number held as digits', () => {
    const fixture = TestBed.createComponent(QueryForm);
    const target = TestBed.inject(AgentForms).target('createFileLink')!;
    expect(target.fill({ path: ' tools/a.msi ' }).set).toEqual(['path']);
    expect(target.values()).toEqual({ path: 'tools/a.msi' });
    const days = fixture.componentInstance.days2;
    expect(days.write(400)).toBe('a whole number from 1 to 365');
    expect(days.write(7)).toBeNull();
    expect(fixture.componentInstance.days()).toBe('7');
    expect(days.read()).toBe(7);
    fixture.destroy();
    expect(TestBed.inject(AgentForms).target('createFileLink')).toBeNull();
  });

  it('R-AGENT-011 a form known later registers once it gives an id and again under a new one; it reads first; a guarded field', async () => {
    const fixture = TestBed.createComponent(LateForm);
    const form = fixture.componentInstance;
    const forms = TestBed.inject(AgentForms);
    TestBed.tick();
    expect(forms.target('createProjectRepository')).toBeNull();
    expect(forms.target('updateRepository')).toBeNull();

    form.isNew.set(true);
    TestBed.tick();
    const create = forms.target('createProjectRepository')!;
    await create.ready?.();
    expect(form.read()).toBe(true);
    expect(create.fill({ description: 'd', remote: { password: 'p', url: 'u' } })).toEqual({
      set: ['description'],
      refused: [
        { member: 'remote.password', reason: 'A secret is never set by the assistant: the user types it.' },
        { member: 'remote.url', reason: 'The form has no field for remote.url.' },
      ],
    });
    expect(form.password()).toBe('');

    form.isNew.set(false);
    TestBed.tick();
    expect(forms.target('createProjectRepository')).toBeNull();
    const update = forms.target('updateRepository')!;
    form.saving.set('no value while the repository is being saved');
    expect(update.fill({ description: 'e' }).refused).toEqual([{ member: 'description', reason: 'description takes no value while the repository is being saved.' }]);
    fixture.destroy();
    expect(forms.target('updateRepository')).toBeNull();
  });

  it('R-AGENT-005 a secret is what the API document marks, not what a name sounds like; a list held as lines', () => {
    expect(isSecretMember('updateRepository', 'remote.password')).toBe(true);
    expect(isSecretMember('updateRepository', 'remote')).toBe(true);
    expect(isSecretMember('updateRepository', 'remote.headers')).toBe(true);
    expect(isSecretMember('updateRepository', 'remote.url')).toBe(false);
    expect(isSecretMember('createProjectRepository', 'remote.sources.s3.secretAccessKey')).toBe(true);
    expect(isSecretMember('explainPermissions', 'token')).toBe(false);

    const marks = TestBed.runInInjectionContext(() => new AgentMarks());
    const token = signal('');
    expect(fillFields({ token: 'tok_1', password: 'x' }, { form: 'explainPermissions', fields: { token: text(token) }, marks })).toEqual({
      set: ['token'],
      refused: [{ member: 'password', reason: 'The form has no field for password.' }],
    });
    expect(token()).toBe('tok_1');
    expect(marks.has('token')).toBe(true);

    const fixture = TestBed.createComponent(LateForm);
    const hosts = fixture.componentInstance.hosts;
    expect(hosts.write(['a.example', 'b.example'])).toBeNull();
    expect(fixture.componentInstance.lines()).toBe('a.example\nb.example');
    expect(hosts.read()).toEqual(['a.example', 'b.example']);
    expect(hosts.write('a.example')).toBe('a list of texts');
  });

  it('R-AGENT-005 a secret is never written, and the form\'s own reason for it reaches the model before the secret sentence', () => {
    const marks = TestBed.runInInjectionContext(() => new AgentMarks());
    const description = signal('');
    const specific = 'The account goes with the address only where it moves its hosts: the save asks the user for it.';
    expect(
      fillFields(
        { description: 'd', remote: { password: 'p' } },
        { form: 'updateRepository', fields: { description: text(description) }, marks, missing: (m) => (m === 'remote' ? specific : null) },
      ),
    ).toEqual({ set: ['description'], refused: [{ member: 'remote', reason: specific }] });
    // Without a reason of the form's own, the secret sentence; a refusedField says its own; a field that would take it is never written.
    expect(fillFields({ remote: { password: 'p' } }, { form: 'updateRepository', fields: {}, marks }).refused[0]?.reason).toBe(
      'A secret is never set by the assistant: the user types it.',
    );
    expect(
      fillFields({ remote: 'x' }, { form: 'updateRepository', fields: { remote: refusedField('The remote is set in a dialog of its own.') }, marks }).refused,
    ).toEqual([{ member: 'remote', reason: 'The remote is set in a dialog of its own.' }]);
    const remote = signal('');
    const outcome = fillFields({ remote: 'x' }, { form: 'updateRepository', fields: { remote: text(remote) }, marks });
    expect(outcome).toEqual({ set: [], refused: [{ member: 'remote', reason: 'A secret is never set by the assistant: the user types it.' }] });
    expect(remote()).toBe('');
    let doc: Record<string, unknown> = { remote: { password: '' } };
    const byDocument = fillDocument(
      { remote: { password: 'p' } },
      { form: 'updateRepository', doc: () => doc, apply: (next) => (doc = { ...next }), marks, refuse: (m) => (m === 'remote.password' ? 'The password is typed in the remote\'s dialog.' : null) },
    );
    expect(byDocument.refused).toEqual([{ member: 'remote.password', reason: 'The password is typed in the remote\'s dialog.' }]);
    expect((doc['remote'] as { password: string }).password).toBe('');
  });

  it('R-AGENT-011 a converted field takes null where empty means unlimited, and only the decimals its unit allows', () => {
    const mbs = signal('200');
    const throughput = converted(mbs, UNITS.megabytesPerSecond, 1_000_000, 100_000_000_000, { none: '' });
    expect(throughput.read()).toBe(200_000_000);
    expect(throughput.write(null)).toBeNull();
    expect(mbs()).toBe('');
    expect(throughput.read()).toBeNull();
    expect(throughput.write(1_500_000)).toBe(
      'a whole number from 1000000 to 100000000000 as the API counts it that the field holds exactly in whole MB/s, or null for none',
    );
    expect(throughput.write(3_000_000)).toBeNull();
    expect(mbs()).toBe('3');
    expect(converted(signal(''), UNITS.days, 60, 86_400).write(null)).toContain('days with at most 3 decimals');
  });

  it('R-AGENT-011 a merge patch through the form\'s document: a leaf taken is marked, one the model changed is refused, a secret never set', () => {
    const marks = TestBed.runInInjectionContext(() => new AgentMarks());
    // A draft that holds an hour of minutes only: 90 becomes 60, as the form's fields would hold it.
    let doc: Record<string, unknown> = { description: '', remote: { url: 'https://a.example', password: '' }, cache: { minutes: 0 } };
    const outcome = fillDocument(
      { description: 'd', remote: { url: 'https://b.example', password: 'p' }, cache: { minutes: 90 }, key: 'x' },
      {
        form: 'updateRepository',
        doc: () => doc,
        apply: (next) => {
          const minutes = (next['cache'] as { minutes: number }).minutes;
          doc = { ...next, cache: { minutes: Math.min(minutes, 60) } };
        },
        marks,
        refuse: (m) => (m === 'key' ? 'The key cannot be changed.' : null),
      },
    );
    expect(outcome.set).toEqual(['description', 'remote.url']);
    expect(outcome.refused).toEqual([
      { member: 'remote.password', reason: 'A secret is never set by the assistant: the user types it.' },
      { member: 'key', reason: 'The key cannot be changed.' },
      { member: 'cache.minutes', reason: 'The form did not take 90 for cache.minutes: it holds 60, the value its fields offer here.' },
    ]);
    expect((doc['remote'] as { password: string }).password).toBe('');
    expect([...marks.marked()]).toEqual(['description', 'remote.url']);
    const closed = fillDocument({ description: 'e' }, { form: 'updateRepository', doc: () => doc, apply: () => undefined, marks, closed: () => lacks('repositories:write') });
    expect(closed.refused[0]?.reason).toContain('lacks the permission repositories:write');
  });

  it('R-AGENT-011 units, choices read at the fill, fields by a map, a form in sections, an opener that answers a reason', () => {
    const days = signal('');
    const life = converted(days, UNITS.days, 3_600, () => 30 * 86_400);
    expect(life.write(43_200)).toBeNull();
    expect(days()).toBe('0.5');
    expect(life.read()).toBe(43_200);
    expect(life.write(31 * 86_400)).toBe('a whole number from 3600 to 2592000 as the API counts it that the field holds exactly in days with at most 3 decimals');
    const mib = signal('');
    expect(converted(mib, UNITS.mebibytes, 0, 1_048_576_000).write(104_857_600)).toBeNull();
    expect(mib()).toBe('100');
    expect(converted(signal(''), UNITS.mebibytes, 0, 1_048_576_000).write(1)).toContain('MiB with at most 3 decimals');

    const profiles = signal<readonly string[]>([]);
    const profile = signal('');
    const choice = oneOf(profile, () => profiles());
    expect(choice.write('nightly')).toBe('a value once the form has read its choices');
    profiles.set(['nightly', 'daytime']);
    expect(choice.write('nightly')).toBeNull();

    const marks = TestBed.runInInjectionContext(() => new AgentMarks());
    const on = signal(false);
    const cycle = signal('');
    const page = fillFields({ onlyChecked: true, rescan: { cycleHours: 1 } }, { form: 'updateMalwareSettings', fields: new Map([['onlyChecked', flag(on)]]), marks, missing: () => null });
    const section = fillFields({ rescan: { cycleHours: 48 } }, { form: 'updateMalwareSettings', fields: new Map([['rescan.cycleHours', whole(cycle, 1, 8760)]]), marks });
    expect(joinOutcomes(page, section, { set: [], refused: [], note: 'n' })).toEqual({
      set: ['onlyChecked', 'rescan.cycleHours'],
      refused: [{ member: 'rescan', reason: 'The form has no field for rescan.' }],
      note: 'n',
    });
    marks.clear('rescan.cycleHours');
    expect([...marks.marked()]).toEqual(['onlyChecked']);

    let opened = 0;
    const allowed = signal(false);
    const opener = openWhen(() => opened++, () => (allowed() ? null : lacks('settings:write')));
    expect(opener()).toContain('settings:write');
    allowed.set(true);
    expect(opener()).toBeUndefined();
    expect(opened).toBe(1);
  });
});

describe('A confirmation takes a fill that sets nothing (R-AGENT-011)', () => {
  it('R-AGENT-011 the open confirmation answers with the note and refuses every member; a row\'s confirmation answers its opener\'s reason', () => {
    const data: ConfirmData = { agentForm: ['deleteRepository'], title: 'Delete?', lines: [], confirmLabel: 'Delete', typeToConfirm: 'web' };
    TestBed.configureTestingModule({
      providers: [
        { provide: DIALOG_DATA, useValue: data },
        { provide: DialogRef, useValue: { close: () => undefined } },
      ],
    });
    TestBed.createComponent(ConfirmDialog);
    const forms = TestBed.inject(AgentForms);
    const outcome = forms.target('deleteRepository')!.fill({ detach: true });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused[0]?.member).toBe('detach');
    expect(outcome.note).toContain('confirms it with its button');
    expect(forms.target('none')).toBeNull();

    const destroyed = { onDestroy: () => () => undefined } as unknown as import('@angular/core').DestroyRef;
    forms.registerOpener('deleteRemoteDownloadSync', () => rowConfirmation('download sync'), destroyed);
    expect(forms.open('deleteRemoteDownloadSync')).toContain('Each download sync has its own button');
    expect(forms.open('deleteItem')).toBe(false);
  });
});
