import { DOCUMENT } from '@angular/common';
import { EnvironmentProviders, inject, provideEnvironmentInitializer } from '@angular/core';

/** The class the CDK gives the button of a menu. */
const TRIGGER = '.cdk-menu-trigger';

/**
 * A second click on the button of an open menu closes the menu in Safari too (Q-UI-2606). A menu closes when the focus leaves it and its
 * button. A press on a button focuses the button in Chromium and Firefox, and takes the focus from the page in Safari: the menu closed
 * with the press, and the click that followed opened it again. The press of an open menu's button focuses the button everywhere.
 */
export function provideMenuTriggerPress(): EnvironmentProviders {
  return provideEnvironmentInitializer(() => {
    inject(DOCUMENT).addEventListener('mousedown', focusOpenTrigger);
  });
}

function focusOpenTrigger(e: MouseEvent): void {
  const trigger = e.target instanceof Element ? e.target.closest<HTMLElement>(TRIGGER) : null;
  if (trigger?.getAttribute('aria-expanded') !== 'true') return;
  // Safari's own act on the press would take the focus away again.
  e.preventDefault();
  trigger.focus({ preventScroll: true });
}
