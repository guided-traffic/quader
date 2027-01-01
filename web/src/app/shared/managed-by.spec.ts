import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { expectAccessible, settle, text } from '../testing/screen';
import { ManagedBy, lostAny, managedConfirmLine, mappingRestricted, roleLowered, visibilityLowered, withManagedLine } from './managed-by';
import { ManagedByNote } from './ui/managed-by-note';

const BY: ManagedBy = { principal: 'ci:gitlab-main/provisioning:platform', lastWrite: new Date(Date.now() - 3 * 3_600_000).toISOString() };

describe('Managed by a pipeline (R-TFP-013)', () => {
  it('R-TFP-013 a role or a level that goes down restricts, one that goes up or stays does not', () => {
    expect(roleLowered('owner', 'maintainer')).toBe(true);
    expect(roleLowered('developer', 'reader')).toBe(true);
    expect(roleLowered('reader', 'owner')).toBe(false);
    expect(roleLowered('maintainer', 'maintainer')).toBe(false);
    expect(visibilityLowered('public', 'internal')).toBe(true);
    expect(visibilityLowered('internal', 'private')).toBe(true);
    expect(visibilityLowered('private', 'public')).toBe(false);
    expect(visibilityLowered('internal', 'internal')).toBe(false);
  });

  it('R-TFP-013 a mapping save restricts when it switches off, changes its conditions, shortens its tokens or loses a grant', () => {
    const match = { all: [{ claim: 'project_id', equals: '1234' }] };
    const grants = { policies: ['read', 'deploy'], inline: [{ repositories: ['npm'], actions: ['read'] }] };
    const stored = { enabled: true, match, grants, maxTtlSeconds: 3600 };
    expect(mappingRestricted(stored, { ...stored })).toBe(false);
    expect(mappingRestricted(stored, { ...stored, grants: { ...grants, policies: ['deploy', 'read'] } })).toBe(false);
    expect(mappingRestricted(stored, { ...stored, grants: { ...grants, policies: ['read', 'deploy', 'more'] } })).toBe(false);
    expect(mappingRestricted(stored, { ...stored, maxTtlSeconds: 7200 })).toBe(false);
    expect(mappingRestricted(stored, { ...stored, enabled: false })).toBe(true);
    expect(mappingRestricted(stored, { ...stored, match: { all: [...match.all, { claim: 'ref', equals: 'main' }] } })).toBe(true);
    expect(mappingRestricted(stored, { ...stored, maxTtlSeconds: 600 })).toBe(true);
    expect(mappingRestricted(stored, { ...stored, grants: { ...grants, policies: ['read'] } })).toBe(true);
    expect(mappingRestricted(stored, { ...stored, grants: { policies: grants.policies, inline: [] } })).toBe(true);
    expect(mappingRestricted({ ...stored, maxTtlSeconds: null }, { ...stored, maxTtlSeconds: 600 })).toBe(true);
    expect(lostAny(undefined, { a: 1 })).toBe(false);
  });

  it('R-TFP-013 the confirmation names the pipeline by its choice, the principal its detail, and says its next run gives the access back; an unmarked object adds nothing', () => {
    const line = managedConfirmLine(BY);
    expect(line.parts.map((p) => (p.value === undefined ? p.text : p.value + p.stop)).join('')).toBe(
      'This is managed by the pipeline platform. Its next run writes back what its code declares, so access taken away here comes back unless its code changes too.',
    );
    // The whole principal is the name's detail (Q-UI-2063), as on the notice.
    expect(line.parts.find((p) => p.value !== undefined)).toEqual({
      value: 'platform',
      stop: '.',
      detail: {
        label: 'Provisioning pipeline',
        value: 'ci:gitlab-main/provisioning:platform',
        opens: 'Provisioning pipeline platform, details',
        copyLabel: 'Copy the principal',
      },
    });
    expect(withManagedLine(['Removed at once.'], null)).toEqual(['Removed at once.']);
    expect(withManagedLine(['Removed at once.'], BY)).toEqual(['Removed at once.', line]);
  });

  it('R-TFP-013 the notice is one line with the pipeline\'s name and the time of its last write, the whole principal its detail, nothing for an unmarked object', async () => {
    @Component({ imports: [ManagedByNote], template: `<quader-managed-by-note [by]="by()" />` })
    class Host {
      readonly by = signal<ManagedBy | null>(BY);
    }
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    await settle(fixture);
    const root = fixture.nativeElement as HTMLElement;
    const note = root.querySelector('[data-testid="managed-by-note"]') as HTMLElement;
    expect(note.getAttribute('role')).toBe('note');
    // The choice's name; the principal stays whole for the details (Q-UI-2063): in the line it broke inside a word at 390 px.
    expect(text(note)).toContain('Managed by platform');
    expect(text(note)).not.toContain('ci:gitlab-main');
    expect(text(note)).toContain('its next run undoes a change made here');
    const choice = note.querySelector<HTMLButtonElement>('button.choice')!;
    expect(choice.getAttribute('aria-label')).toBe('Provisioning pipeline platform, details');
    choice.focus();
    await settle(fixture);
    const card = document.querySelector('quader-detail-popover-panel')!;
    expect(text(card)).toContain('ci:gitlab-main/provisioning:platform');
    expect(card.querySelector('quader-copy-button button')?.getAttribute('aria-label')).toBe('Copy the principal');
    choice.dispatchEvent(new KeyboardEvent('keydown', { key: 'Escape', bubbles: true }));
    await settle(fixture);
    expect(text(note)).toMatch(/made here\s*written\s3\shours ago/);
    expect(note.querySelector('time')?.getAttribute('datetime')).toBe(BY.lastWrite);
    await expectAccessible(root);
    fixture.componentInstance.by.set(null);
    await settle(fixture);
    expect(root.querySelector('[data-testid="managed-by-note"]')).toBeNull();
  });
});
