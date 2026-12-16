import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { describe, expect, it } from 'vitest';
import { DIALOG_DATA, DialogRef } from './ui/dialog';
import { AgentForms, rowConfirmation } from './agent-fill';
import { ConfirmData, ConfirmDialog } from './confirm-dialog';
import { agentFill, oneOf, text, whole } from './agent-fill-map';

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

describe('A form takes the assistant\'s fill from a map of its signals (R-AGENT-011, R-AGENT-014)', () => {
  it('R-AGENT-014 sets the members in the map\'s order, marks them, refuses a misfit, an unknown and a secret member with reasons', () => {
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
      { member: 'upstreamPassword', reason: 'A secret is never set by the assistant: the user types it.' },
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
