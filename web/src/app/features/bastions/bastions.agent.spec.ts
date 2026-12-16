import { TestBed } from '@angular/core/testing';
import { Router } from '@angular/router';
import { describe, expect, it } from 'vitest';
import { BastionsApi } from '../../api/bastions-api';
import { FakeBastionsApi } from '../../api/testing/fakes-bastions';
import { AgentForms } from '../../shared/agent-fill';
import { renderScreen, settle } from '../../testing/screen';
import { BastionList } from './bastion-list';

describe("The Bastion page takes the assistant's fill (R-AGENT-011, R-AGENT-014)", () => {
  it('R-AGENT-011 a page of several cards asks which Bastion is meant', async () => {
    await renderScreen(BastionList);
    const outcome = TestBed.inject(AgentForms).target('updateBastion')!.fill({ limits: { throughput: { bytesPerSecond: 5_000_000 } } });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused[0]!.reason).toContain('/admin/bastions/{name}');
  });

  it("R-AGENT-011 the one card takes the throughput in bytes a second, opens, refuses what has a button of its own, and saves nothing", async () => {
    const { fixture, root, get } = await renderScreen(BastionList, { capabilities: ['endpoints:read', 'endpoints:write', 'limits:read', 'limits:write'], setup: (g) => void (g(BastionsApi) as FakeBastionsApi).bastions.splice(1) });
    const fake = get(BastionsApi) as FakeBastionsApi;
    const calls = fake.calls.length;
    const forms = TestBed.inject(AgentForms);
    const outcome = forms.target('updateBastion')!.fill({ limits: { throughput: { bytesPerSecond: 5_000_000 } }, disabled: true });
    await settle(fixture);
    expect(outcome.set).toEqual(['limits.throughput.bytesPerSecond']);
    expect(outcome.refused).toEqual([{ member: 'disabled', reason: 'The card has its own buttons Disable… and Enable: tell the user to press the one needed.' }]);
    expect(forms.target('updateBastion')!.values()).toMatchObject({ 'limits.throughput.bytesPerSecond': 5_000_000 });
    expect(root.querySelectorAll('quader-agent-mark.on').length).toBe(1);
    const odd = forms.target('updateBastion')!.fill({ limits: { throughput: { bytesPerSecond: 1500 } } });
    expect(odd.refused[0]!.reason).toContain('holds exactly in whole MB/s, or null for none');
    // Null is unlimited: the field is emptied, and reads back as null.
    expect(forms.target('updateBastion')!.fill({ limits: { throughput: { bytesPerSecond: null } } }).set).toEqual(['limits.throughput.bytesPerSecond']);
    expect(forms.target('updateBastion')!.values()).toMatchObject({ 'limits.throughput.bytesPerSecond': null });
    expect(fake.calls.slice(calls).filter((c) => !c.startsWith('list') && !c.startsWith('get') && !c.startsWith('connections'))).toEqual([]);
  });

  it('R-AGENT-011 Allow takes no member: the Bastion and the project are the path, and the note names the field the user chooses in', async () => {
    await renderScreen(BastionList);
    const target = TestBed.inject(AgentForms).target('allowBastionProject');
    expect(target).toBeDefined();
    const outcome = target!.fill({ project: 'web' });
    expect(outcome.set).toEqual([]);
    expect(outcome.refused.map((r) => r.member)).toEqual(['project']);
    expect(outcome.note).toContain('press Allow');
  });

  it('R-AGENT-011 on a page of several cards the fill reaches the card the fragment names, and an unknown fragment asks which Bastion is meant', async () => {
    const { fixture, get } = await renderScreen(BastionList, { capabilities: ['endpoints:read', 'endpoints:write', 'limits:read', 'limits:write'] });
    const forms = TestBed.inject(AgentForms);
    await get(Router).navigateByUrl('/admin/bastions#bastion-standby');
    const outcome = forms.target('updateBastion')!.fill({ limits: { throughput: { bytesPerSecond: 7_000_000 } } });
    await settle(fixture);
    expect(outcome.set).toEqual(['limits.throughput.bytesPerSecond']);
    const standby = [...fixture.nativeElement.querySelectorAll('quader-bastion-card')].find((c: Element) => c.querySelector('[data-testid="bastion-name"]')?.textContent?.trim() === 'standby') as HTMLElement;
    expect(standby.querySelector<HTMLInputElement>('input[name="throughput"]')!.value).toBe('7');
    expect(standby.querySelectorAll('quader-agent-mark.on').length).toBe(1);
    expect(fixture.nativeElement.querySelectorAll('quader-agent-mark.on').length).toBe(1);
    await get(Router).navigateByUrl('/admin/bastions#bastion-nowhere');
    const unknown = forms.target('updateBastion')!.fill({ limits: { throughput: { bytesPerSecond: 7_000_000 } } });
    expect(unknown.set).toEqual([]);
    expect(unknown.refused[0]!.reason).toContain('/admin/bastions/{name}');
  });
});
