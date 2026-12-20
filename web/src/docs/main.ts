// The documentation site's script (R-UI-050, Q-UI-1671), loaded by every page in its head: the scheme is set before the page is
// drawn, the rest once the document is parsed. No framework; every element it makes is built with textContent, as the site's
// CSP requires Trusted Types for every script sink.
import { wireCopyButtons } from './copy';
import { wireLegal } from './legal';
import { wireNav } from './nav';
import { wireSearch } from './search';
import { applyStoredScheme, currentScheme, labelToggle, toggleScheme, type SchemeStore } from './scheme';
import { wireToc } from './toc';
import { wireZoom } from './zoom';

function storage(): SchemeStore | undefined {
  try {
    return window.localStorage;
  } catch {
    return undefined;
  }
}

const root = document.documentElement;
const dark = window.matchMedia('(prefers-color-scheme: dark)');
applyStoredScheme(root, storage());

function ready(): void {
  const toggle = document.querySelector<HTMLButtonElement>('.scheme-toggle');
  if (toggle) {
    labelToggle(toggle, currentScheme(root, dark.matches));
    toggle.addEventListener('click', () => labelToggle(toggle, toggleScheme(root, storage(), dark.matches)));
    dark.addEventListener('change', () => labelToggle(toggle, currentScheme(root, dark.matches)));
  }
  wireNav(document);
  wireSearch(document);
  wireToc(document, window);
  wireCopyButtons(document, navigator.clipboard);
  wireZoom(document);
  wireLegal(document);
}

if (document.readyState === 'loading') document.addEventListener('DOMContentLoaded', ready);
else ready();
