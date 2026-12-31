import { clearTranslations, loadTranslations } from '@angular/localize';
import { onTestFinished } from 'vitest';
import { LimitsApi } from '../../api/limits-api';
import { FakeLimitsApi, sampleInstanceRules } from '../../api/testing/fakes-limits';
import { germanTranslations } from '../../testing/german';
import { renderScreen, settle, text } from '../../testing/screen';
import { LimitRules } from './limit-rules';

const overlay = (): HTMLElement => document.querySelector('.cdk-overlay-container') as HTMLElement;

// A file of its own: a dialog that was opened in German keeps its German template for the tests after it.
describe('The rules of the download limits in German (R-UI-179)', () => {
  it('R-UI-179 the note of a built-in rule reads in the reader\'s language until somebody changes it, and a save that leaves it stores what was stored', async () => {
    const shipped: Record<string, string> = {
      administrator: 'Administrators are unlimited.',
      user: 'Signed-in users.',
      technicalToken: 'Technical tokens.',
      ci: 'CI projects.',
      anonymous: 'Our mirror of the internet.',
    };
    loadTranslations(germanTranslations());
    onTestFinished(() => clearTranslations());
    const { fixture, root, get } = await renderScreen(LimitRules, {
      inputs: { place: { kind: 'instance' }, canWrite: true },
      setup: (g) => {
        const api = g(LimitsApi) as FakeLimitsApi;
        const own = { ...sampleInstanceRules().find((r) => r.id === 'r-v6')!, note: 'Signed-in users.' };
        api.rulesByPlace.set('instance', [...sampleInstanceRules().flatMap((r) => (r.who.kind === 'every' ? [{ ...r, note: shipped[r.who.callerKind]! }] : [])), own]);
      },
    });
    const notes = [...root.querySelectorAll('.rule-note')].map((n) => [text(n), n.getAttribute('translate')]);
    expect(notes.sort()).toEqual([
      ['Administratoren sind unbegrenzt.', null],
      ['Angemeldete Benutzer.', null],
      ['CI-Projekte.', null],
      ['Our mirror of the internet.', 'no'],
      ['Signed-in users.', 'no'],
      ['Technische Tokens.', null],
    ]);
    const row = [...root.querySelectorAll('tbody tr')].find((r) => text(r).includes('Angemeldete Benutzer.'))!;
    row.querySelector<HTMLButtonElement>('th button.link')!.click();
    await settle(fixture);
    const dialog = overlay().querySelector('quader-limit-rule-dialog') as HTMLElement;
    expect(dialog.querySelector<HTMLInputElement>('input[name="note"]')!.value).toBe('Angemeldete Benutzer.');
    dialog.querySelector<HTMLButtonElement>('button[type="submit"]')!.click();
    await settle(fixture);
    const saved = (get(LimitsApi) as FakeLimitsApi).rulesByPlace.get('instance')!.find((r) => r.who.kind === 'every' && r.who.callerKind === 'user')!;
    expect(saved.note).toBe('Signed-in users.');
  });
});
