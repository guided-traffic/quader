import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { expectAccessible, settle, text } from '../../testing/screen';
import { EarlierImage, EarlierImagesBlock, earlierImagesOf } from './earlier-images';

const digest = (n: number): string => `sha256:${n.toString(16).padStart(64, '0')}`;

/**
 * The n newest earlier images of a tag, an hour apart from two hours before now, the first one still named by another tag. The times
 * follow the clock: a row's wording ("3 hours ago", "yesterday") is the relative time's, so a fixed date would change it by the day.
 */
function images(n: number): EarlierImage[] {
  const newest = Date.now() - 2 * 3_600_000;
  return Array.from({ length: n }, (_, i) => ({
    replacedAt: new Date(newest - i * 3_600_000).toISOString(),
    replacedBy: i % 2 === 0 ? 'mover' : '',
    digest: digest(i + 1),
    size: i === 2 ? null : 1_048_576 + i,
    platforms: i === 1 ? [] : ['linux/amd64', 'linux/arm64'],
    morePlatforms: i === 2 ? 40 : 0,
    keptUntil: i === 0 ? null : '2027-03-12T12:00:00Z',
  }));
}

describe('Earlier images of this tag', () => {
  @Component({
    imports: [EarlierImagesBlock],
    template: `<quader-earlier-images [images]="images()" [count]="count()" name="team/app" repository="web/oci-local" />`,
  })
  class Host {
    readonly images = signal<readonly EarlierImage[]>([]);
    readonly count = signal(0);
  }

  async function render(list: EarlierImage[], count = list.length) {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    fixture.componentInstance.images.set(list);
    fixture.componentInstance.count.set(count);
    await settle(fixture);
    return { fixture, root: fixture.nativeElement as HTMLElement };
  }

  it('R-OCI-058 reads the earlier images of the metadata and none of a tag never moved', () => {
    expect(earlierImagesOf({ digest: digest(9) })).toBeNull();
    expect(earlierImagesOf({ earlier: [], earlierCount: 0 })).toBeNull();
    const got = earlierImagesOf({
      earlier: [
        { replacedAt: '2026-12-12T12:00:00Z', replacedBy: 'mover', digest: digest(1), size: 42, platforms: ['linux/amd64'], platformsMore: 3, keptUntil: '2027-03-12T12:00:00Z' },
        { replacedAt: '2026-12-11T12:00:00Z', digest: digest(2), platforms: [] },
        { digest: digest(3) },
      ],
      earlierCount: 150,
    });
    expect(got?.count).toBe(150);
    expect(got?.images).toEqual([
      { replacedAt: '2026-12-12T12:00:00Z', replacedBy: 'mover', digest: digest(1), size: 42, platforms: ['linux/amd64'], morePlatforms: 3, keptUntil: '2027-03-12T12:00:00Z' },
      { replacedAt: '2026-12-11T12:00:00Z', replacedBy: '', digest: digest(2), size: null, platforms: [], morePlatforms: 0, keptUntil: null },
    ]);
  });

  it('R-OCI-058 R-UI-283 a row is named by when the tag moved and by whom, with size, platforms and how long it is kept; no digest names it', async () => {
    const { root } = await render(images(3));
    const rows = [...root.querySelectorAll('tbody tr')];
    expect(rows).toHaveLength(3);
    const [first, second, third] = rows as [Element, Element, Element];
    expect(text(first.querySelector('th .replaced')!)).toMatch(/^Replaced .+ by mover$/);
    expect(text(second.querySelector('th .replaced')!)).toMatch(/^Replaced .+ ago$/);
    expect(text(first)).toContain('1.0 MiB');
    expect(text(first)).toContain('linux/amd64, linux/arm64');
    expect(text(first)).not.toContain('more');
    expect(text(third)).toContain('linux/amd64, linux/arm64 and 40 more');
    expect(text(first)).toContain('while another tag names it');
    expect(text(second)).toMatch(/until \S+/);
    expect(second.querySelector('quader-no-value')).not.toBeNull(); // no platform known
    expect(text(root)).not.toContain('sha256:');
    // The digest and the pull stand behind the row's details button (R-UI-256).
    expect(first.querySelector('th button[aria-label^="Digest of the image replaced"]')).not.toBeNull();
    expect(root.querySelector('[data-testid="earlier-all"]')).toBeNull();
    await expectAccessible(root);
  });

  it('R-OCI-058 R-UI-175 the details button stands beside its row\'s text in one flex row, so a full line never leaves it alone', async () => {
    const { root } = await render(images(2));
    for (const th of root.querySelectorAll('tbody th')) {
      const line = th.querySelector<HTMLElement>('.replaced-line')!;
      expect(getComputedStyle(line).display).toBe('flex');
      expect([...line.children].map((c) => c.className)).toEqual(['replaced', 'details']);
      expect(getComputedStyle(line.querySelector('.details')!).flexShrink).toBe('0');
    }
  });

  it('R-OCI-058 R-UI-215 ten rows, then Show all grows the page to every row the page carries and says how many there are', async () => {
    const { fixture, root } = await render(images(100), 150);
    expect(root.querySelectorAll('tbody tr')).toHaveLength(10);
    const all = root.querySelector<HTMLButtonElement>('[data-testid="earlier-all"]')!;
    expect(text(all)).toBe('Show the 100 newest of 150');
    all.click();
    await settle(fixture);
    expect(root.querySelectorAll('tbody tr')).toHaveLength(100);
    expect(root.querySelector('[data-testid="earlier-all"]')).toBeNull();
    expect(text(root)).toContain('The 100 newest of 150 are listed.');
  });

  it('R-OCI-058 R-UI-215 with every image on the page, Show all names their number', async () => {
    const { root } = await render(images(12));
    expect(text(root.querySelector('[data-testid="earlier-all"]')!)).toBe('Show all 12');
  });
});
