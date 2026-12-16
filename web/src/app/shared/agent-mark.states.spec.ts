import { Component } from '@angular/core';
import { describe, expect, it } from 'vitest';
import { expectState, openInPage, until } from '../testing/states';
import { AgentMark } from './agent-fill';
import { TextField } from './access/fields';

/**
 * Two placements of a mark no form of AG-12a's directories has: a mark right under a section's heading (a card's grants, as the CI
 * mapping editor holds it), and a field component whose container leaves 56 px between its items (44 px before the mark, which takes back the field's own room below it), more than any form leaves.
 */
@Component({
  selector: 'quader-agent-mark-placements',
  imports: [AgentMark, TextField],
  template: `
    <section class="card" data-testid="grants">
      <h2>Grants</h2>
      <quader-agent-mark [on]="true" />
      <p class="muted">A matching job receives the union of its policies, groups and inline grants.</p>
    </section>
    <div class="wide-gap" style="display: flex; flex-direction: column; gap: 56px">
      <quader-text-field width="name" label="Description" name="description" value="Pushes the nightly build" />
      <quader-agent-mark [on]="true" />
      <quader-text-field width="name" label="Owner" name="owner" value="" />
    </div>
  `,
})
class MarkPlacements {}

describe('where a mark stands (R-AGENT-014)', () => {
  it('R-AGENT-014 a mark under a heading bars its section; a mark after a large gap reaches the field exactly', async () => {
    await expectState('agent-mark-placements', async () => {
      const fixture = await openInPage(MarkPlacements);
      const host = fixture.nativeElement as HTMLElement;
      const card = host.querySelector<HTMLElement>('[data-testid="grants"]')!;
      expect(getComputedStyle(card).boxShadow).toContain('inset');
      expect(getComputedStyle(card.querySelector('h2')!).borderInlineStartWidth).toBe('0px');
      const mark = host.querySelector<HTMLElement>('.wide-gap quader-agent-mark')!;
      await until(() => mark.style.getPropertyValue('--agent-mark-reach') !== '', 'the reach');
      const field = mark.previousElementSibling!.getBoundingClientRect();
      const before = getComputedStyle(mark, '::before');
      expect(parseFloat(before.height)).toBeCloseTo(mark.getBoundingClientRect().top - field.bottom, 0);
      expect(parseFloat(before.height)).toBeGreaterThan(32);
    });
  });
});
