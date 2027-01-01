import { Component, Input, signal } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { Title } from '@angular/platform-browser';
import { RouterStateSnapshot } from '@angular/router';
import { appConfig } from '../app.config';
import { bastionConfig } from '../../bastion/app.config';
import { Tooltip } from '../shared/ui/tooltip';
import { settle } from '../testing/screen';
import { provideShownText } from './shown-text';
import { QuaderTitleStrategy } from './title-strategy';

const NAME = 'a\u202eb';
const SHOWN = 'a[RLO]b';

@Component({ selector: 'quader-shown-child', template: `<em>{{ name }}</em>` })
class Child {
  @Input() name = '';
}

@Component({
  imports: [Child, Tooltip],
  template: `
    <p class="element">{{ name() }}</p>
    @for (k of [name(), 'plain']; track $index) {<span class="loop">{{ k }}</span>}
    <quader-shown-child [name]="name()" />
    <p class="unit" i18n="@@shown-text.spec:the unit of a test">Used by {{ name() }}.</p>
    <span class="attribute" [attr.title]="name()" [attr.aria-label]="name()" [attr.data-name]="name()"></span>
    <span class="property" [title]="name()" [ariaLabel]="name()" role="img"></span>
    <img class="picture" src="data:," [alt]="name()" />
    <input [value]="name()" [placeholder]="name()" aria-label="Name" />
    <a [href]="'/packages/' + name()">open</a>
    <div class="html" [innerHTML]="name()"></div>
    <button type="button" [quaderTooltip]="name()">Info</button>
  `,
})
class Screen {
  readonly name = signal(NAME);
}

describe('provideShownText (R-UI-14180)', () => {
  it('R-UI-14180 every text the application writes shows a direction control as its sign; links, fields and rendered HTML keep the name', async () => {
    TestBed.configureTestingModule({ providers: [provideShownText()] });
    const fixture = TestBed.createComponent(Screen);
    const root = fixture.nativeElement as HTMLElement;
    document.body.append(root);
    await settle(fixture);
    const one = <E extends Element = HTMLElement>(selector: string): E => root.querySelector<E>(selector)!;
    const shows = (name: string): void => {
      expect(one('.element').textContent).toBe(name);
      expect([...root.querySelectorAll('.loop')].map((e) => e.textContent)).toEqual([name, 'plain']);
      expect(one('em').textContent).toBe(name);
      expect(one('.unit').textContent).toBe(`Used by ${name}.`);
      expect(one('.attribute').getAttribute('title')).toBe(name);
      expect(one('.attribute').getAttribute('aria-label')).toBe(name);
      expect(one('.property').title).toBe(name);
      expect(one<HTMLInputElement>('input').placeholder).toBe(name);
      expect(one<HTMLImageElement>('.picture').alt).toBe(name);
      const described = one('button').getAttribute('aria-describedby')!;
      expect(document.getElementById(described)?.textContent).toBe(name);
    };
    shows(SHOWN);

    // What a link opens, a field holds and a script reads is the name itself.
    expect(one('a').getAttribute('href')).toBe(`/packages/${NAME}`);
    expect(one<HTMLInputElement>('input').value).toBe(NAME);
    expect(one('.attribute').getAttribute('data-name')).toBe(NAME);
    expect(one('.html').textContent).toBe(NAME);

    // A later value of the same node.
    fixture.componentInstance.name.set('c\u2066d');
    await settle(fixture);
    shows('c[LRI]d');
    root.remove();
  });

  it('R-UI-14180 a second application of the hook changes nothing more, and a component made twice has one', async () => {
    TestBed.configureTestingModule({ providers: [provideShownText(), provideShownText()] });
    for (let i = 0; i < 2; i++) {
      const fixture = TestBed.createComponent(Child);
      fixture.componentRef.setInput('name', NAME);
      await settle(fixture);
      expect((fixture.nativeElement as HTMLElement).textContent).toBe(SHOWN);
    }
  });

  it("R-UI-14180 the tab's title shows the sign", () => {
    TestBed.configureTestingModule({});
    const strategy = TestBed.inject(QuaderTitleStrategy);
    vi.spyOn(strategy, 'buildTitle').mockReturnValue(NAME);
    strategy.updateTitle({} as RouterStateSnapshot);
    expect(TestBed.inject(Title).getTitle()).toBe(`${SHOWN} – Quader`);
  });

  it('R-UI-14180 both applications hold the provider', () => {
    const hook = (provideShownText() as unknown as { ɵproviders: { provide: unknown; useValue: unknown }[] }).ɵproviders[0]!;
    for (const config of [appConfig, bastionConfig]) {
      const held = config.providers.flatMap((p) => (p as { ɵproviders?: { useValue?: unknown }[] }).ɵproviders ?? []);
      expect(held.some((p) => p.useValue === hook.useValue)).toBe(true);
    }
  });
});
