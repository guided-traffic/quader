import { ɵComponentDef as ComponentDef } from '@angular/core';
import { ɵDomRendererFactory2 as DomRendererFactory } from '@angular/platform-browser';

type Def = Pick<ComponentDef<unknown>, 'tView'>;
type Localize = typeof $localize & { [BUILT]?: Set<Def> };

/** On `$localize`, which the spec files of a worker share (`isolate: false`). */
const BUILT = Symbol.for('quader.built-templates');

/**
 * Drops the template Angular keeps of every component drawn so far whenever a test loads or clears translations, so that each one is
 * built afresh in the language of the texts. A template keeps the texts `$localize` gave it when it was first built, and the tests of
 * a worker share it, whatever their files: TestBed resets only what a test imports, not what the screen opens (a dialog, a route, a
 * child). A dialog opened in German then stood in German in an English test after it. Each component is noted when Angular asks for
 * its renderer, however it was created.
 */
export function freshTemplatesPerLanguage(): void {
  const localize = $localize as Localize;
  if (localize[BUILT]) return;
  const built = (localize[BUILT] = new Set<Def>());

  const proto = DomRendererFactory.prototype;
  const createRenderer = proto.createRenderer;
  proto.createRenderer = function (...args) {
    const type = args[1];
    if (type && 'tView' in type) built.add(type as unknown as Def);
    return createRenderer.apply(this, args);
  };

  // What `loadTranslations` sets and `clearTranslations` unsets.
  let translate = localize.translate;
  Object.defineProperty(localize, 'translate', {
    configurable: true,
    enumerable: true,
    get: () => translate,
    set: (next: typeof translate) => {
      translate = next;
      for (const def of built) def.tView = null;
      built.clear();
    },
  });
}
