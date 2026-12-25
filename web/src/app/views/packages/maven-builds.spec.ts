import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { expectAccessible, settle, text } from '../../testing/screen';
import { MavenBuildsBlock } from './maven-builds';
import { MavenBuild } from './maven-facts';

const build = (number: number, uploader: string): MavenBuild => ({
  build: `20261210.1715${number}-${number}`,
  number,
  builtAt: '2026-12-10T17:15:00Z',
  storedAt: '2026-12-10T17:15:02Z',
  size: 13_000,
  uploader,
});

describe('Earlier builds of a snapshot version', () => {
  @Component({
    imports: [MavenBuildsBlock],
    template: `<quader-maven-builds [builds]="builds()" [count]="builds().length" version="4.3-SNAPSHOT" />`,
  })
  class Host {
    readonly builds = signal<readonly MavenBuild[]>([]);
  }

  async function render(list: MavenBuild[]): Promise<HTMLElement> {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.builds.set(list);
    await settle(fixture);
    return fixture.nativeElement as HTMLElement;
  }

  const headings = (root: HTMLElement): string[] => [...root.querySelectorAll('thead th')].map((h) => text(h));

  it('R-MVN-009 names who deployed each build, and a build of nobody as having none', async () => {
    const root = await render([build(11, 'priya'), build(10, '')]);
    expect(headings(root)).toEqual(['Build', 'Size', 'Deployed by']);
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(text(rows[0]!.querySelectorAll('td')[1]!)).toBe('priya');
    expect(rows[1]!.querySelectorAll('td')[1]!.querySelector('quader-no-value')).not.toBeNull();
  });

  it('R-MVN-009 leaves the column out when the answer names nobody, as for a caller from outside', async () => {
    const root = await render([build(11, ''), build(10, '')]);
    expect(headings(root)).toEqual(['Build', 'Size']);
    expect(root.querySelectorAll('tbody tr')).toHaveLength(2);
    expect(root.querySelectorAll('tbody td')).toHaveLength(2);
    await expectAccessible(root);
  });
});
