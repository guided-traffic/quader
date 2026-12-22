import { CdkMenu, CdkMenuItem, CdkMenuTrigger } from '@angular/cdk/menu';
import { Component } from '@angular/core';
import { TestBed } from '@angular/core/testing';
import { settle } from '../testing/screen';
import { provideMenuTriggerPress } from './menu-trigger-press';

@Component({
  imports: [CdkMenu, CdkMenuItem, CdkMenuTrigger],
  template: `
    <button type="button" [cdkMenuTriggerFor]="menu"><span>Language</span></button>
    <ng-template #menu><div cdkMenu><button type="button" cdkMenuItem>English</button></div></ng-template>
  `,
})
class MenuScreen {}

describe('provideMenuTriggerPress (R-UI-227, R-UI-002)', () => {
  it('R-UI-227 a second click on the button of an open menu closes it where a press takes the focus from the page', async () => {
    TestBed.configureTestingModule({ providers: [provideMenuTriggerPress()] });
    const fixture = TestBed.createComponent(MenuScreen);
    document.body.append(fixture.nativeElement as HTMLElement);
    await settle(fixture);
    const button = (fixture.nativeElement as HTMLElement).querySelector('button')!;
    // Safari's click: the press takes the focus from what holds it unless the page prevented that, and gives the button none.
    const click = async (): Promise<void> => {
      const press = new MouseEvent('mousedown', { bubbles: true, cancelable: true });
      button.querySelector('span')!.dispatchEvent(press);
      if (!press.defaultPrevented && document.activeElement instanceof HTMLElement) document.activeElement.blur();
      await new Promise((done) => setTimeout(done, 20));
      button.click();
      await settle(fixture);
    };

    await click();
    expect(button.getAttribute('aria-expanded')).toBe('true');
    expect(document.activeElement?.textContent).toBe('English');

    await click();
    expect(button.getAttribute('aria-expanded')).toBe('false');
    expect(document.activeElement).toBe(button);
    (fixture.nativeElement as HTMLElement).remove();
  });
});
