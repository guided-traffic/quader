import { Component, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { settle, text } from '../../testing/screen';
import { FormatMark } from '../format-icon';
import { OwnPicture } from './own-picture';
import { ProjectMark } from './project-mark';

@Component({
  imports: [FormatMark, OwnPicture, ProjectMark],
  template: `
    <quader-project-mark key="web" name="Web platform" [imageUrl]="url()" />
    <quader-project-mark class="arrow" key="upstream" />
    <quader-format-mark format="npm" name="npm" [imageUrl]="url()" />
    <quader-own-picture class="head" size="head" [url]="url()" />
    <quader-own-picture class="in-card" size="card" [url]="url()"><i>format</i></quader-own-picture>
  `,
})
class Host {
  readonly url = signal<string | null | undefined>(null);
}

describe('The own icon of a project and of a repository in its marks (R-UI-051)', () => {
  async function render(url: string | null = null) {
    await TestBed.configureTestingModule({ imports: [Host] }).compileComponents();
    const fixture = TestBed.createComponent(Host);
    const show = async (address: string | null) => {
      fixture.componentInstance.url.set(address);
      await settle(fixture);
    };
    await show(url);
    const root = fixture.nativeElement as HTMLElement;
    const one = (selector: string) => root.querySelector(selector) as HTMLElement;
    return { fixture, show, project: one('quader-project-mark'), arrow: one('.arrow'), format: one('quader-format-mark'), head: one('.head'), card: one('.in-card') };
  }

  it('R-UI-051 R-UI-102 a project without an icon shows its letter; with one the picture, light on a list, and no letter', async () => {
    const { show, project, arrow } = await render();
    expect(project.getAttribute('data-letter')).toBe('W');
    expect(project.querySelector('img')).toBeNull();
    await show('/api/v1/avatars/a1');
    const img = project.querySelector('img')!;
    expect(['src', 'alt', 'loading', 'decoding', 'width', 'height'].map((a) => img.getAttribute(a))).toEqual(['/api/v1/avatars/a1', '', 'lazy', 'async', '32', '32']);
    expect(project.hasAttribute('data-letter')).toBe(false);
    expect(project.getAttribute('aria-hidden')).toBe('true');
    expect(arrow.classList).toContain('upstream');
  });

  it('R-UI-051 R-UI-020 a repository\'s icon carries its format\'s as a badge; the mark keeps the format\'s name and tooltip', async () => {
    const { show, format } = await render();
    const mark = () => format.querySelector('[role="img"]') as HTMLElement;
    const label = mark().getAttribute('aria-label');
    expect(label).toBe('npm');
    expect(format.querySelector('.format-on-picture')).toBeNull();
    await show('/api/v1/avatars/b2');
    expect(mark().getAttribute('aria-label')).toBe(label);
    expect(mark().tabIndex).toBe(0);
    expect(format.querySelector('.quader-picture > img')?.getAttribute('src')).toBe('/api/v1/avatars/b2');
    expect(format.querySelectorAll('quader-format-icon')).toHaveLength(1);
    expect(format.querySelector('quader-format-icon')?.classList).toContain('format-on-picture');
  });

  it('R-UI-051 a picture that cannot be loaded gives way to what stands there without one, until the next picture', async () => {
    const { fixture, show, project, format, head, card } = await render('/api/v1/avatars/gone');
    expect(head.querySelector('img')).not.toBeNull();
    for (const mark of [project, format, head, card]) mark.querySelector('img')!.dispatchEvent(new Event('error'));
    await settle(fixture);
    expect(project.getAttribute('data-letter')).toBe('W');
    expect(format.querySelector('img[src*="avatars"], .format-on-picture')).toBeNull();
    expect(head.childElementCount).toBe(0);
    expect(text(card)).toBe('format');
    await show('/api/v1/avatars/a2');
    for (const mark of [project, format, head, card]) expect(mark.querySelector('img')?.getAttribute('src')).toBe('/api/v1/avatars/a2');
  });
});
