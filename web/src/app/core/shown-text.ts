import { EnvironmentProviders, Renderer2, RendererFactory2, inject, provideEnvironmentInitializer } from '@angular/core';
import { shownText } from '../shared/direction-marks';

/** The attributes and properties a browser shows or a screen reader speaks. */
const SHOWN_NAMES: ReadonlySet<string> = new Set([
  'title',
  'alt',
  'placeholder',
  'label',
  'aria-label',
  'ariaLabel',
  'aria-description',
  'ariaDescription',
  'aria-valuetext',
  'ariaValueText',
  'textContent',
  'innerText',
]);

/** The renderers the hook stands in: a factory hands one renderer to many components. */
const hooked = new WeakSet<Renderer2>();

/**
 * Every text the application writes into a page is written as `shownText` shows it (R-UI-14180), whatever format, field or component it
 * comes from: the hook stands where Angular writes a text, a later value of it and a shown attribute. What is no shown text keeps the
 * characters it has: a link's address, a field's value, rendered HTML (`[innerHTML]`, whose renderer has its own rule, R-UI-008) and
 * every value of the code, so what a control copies or opens is the name itself. A text written past the renderer is the lint rule's
 * (scripts/shown-text-rule.mjs).
 */
export function provideShownText(): EnvironmentProviders {
  return provideEnvironmentInitializer(hookRenderers);
}

function hookRenderers(): void {
  const factory = inject(RendererFactory2);
  const create = factory.createRenderer.bind(factory);
  factory.createRenderer = (element, type) => hook(create(element, type));
}

function hook(renderer: Renderer2): Renderer2 {
  if (hooked.has(renderer)) return renderer;
  hooked.add(renderer);
  const createText = renderer.createText.bind(renderer);
  const setValue = renderer.setValue.bind(renderer);
  const setAttribute = renderer.setAttribute.bind(renderer);
  const setProperty = renderer.setProperty.bind(renderer);
  renderer.createText = (value: string) => createText(shown(value));
  renderer.setValue = (node: unknown, value: string) => setValue(node, shown(value));
  renderer.setAttribute = (el: unknown, name: string, value: string, namespace?: string | null) =>
    setAttribute(el, name, SHOWN_NAMES.has(name) ? shown(value) : value, namespace);
  renderer.setProperty = (el: unknown, name: string, value: unknown) => setProperty(el, name, SHOWN_NAMES.has(name) ? shown(value) : value);
  return renderer;
}

/** A binding may hold no text (`null` for none). */
function shown<T>(value: T): T | string {
  return typeof value === 'string' ? shownText(value) : value;
}
